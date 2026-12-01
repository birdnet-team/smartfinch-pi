package audio

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Source represents an audio input source
type Source interface {
	Name() string
	Device() string
	Available() bool
	Active() bool
	Type() string
}

// USBAudioSource represents a USB microphone
type USBAudioSource struct {
	name      string
	device    string
	available bool
	active    bool
}

func (s *USBAudioSource) Name() string    { return s.name }
func (s *USBAudioSource) Device() string  { return s.device }
func (s *USBAudioSource) Available() bool { return s.available }
func (s *USBAudioSource) Active() bool    { return s.active }
func (s *USBAudioSource) Type() string    { return "usb" }

// Manager handles audio source detection and management
type Manager struct {
	logger     *log.Logger
	sources    []Source
	active     Source
	lastUpdate time.Time
	mu         sync.RWMutex
	stopCh     chan struct{}
	stopOnce   sync.Once
}

var readALSACardsFile = func(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// Status represents the current audio system status
type Status struct {
	Sources       []SourceStatus `json:"sources"`
	ActiveSource  *SourceStatus  `json:"activeSource,omitempty"`
	HasMicrophone bool           `json:"hasMicrophone"`
	LastUpdated   time.Time      `json:"lastUpdated"`
	Error         string         `json:"error,omitempty"`
}

// SourceStatus is the JSON-serializable version of Source
type SourceStatus struct {
	Name      string `json:"name"`
	Device    string `json:"device"`
	Available bool   `json:"available"`
	Active    bool   `json:"active"`
	Type      string `json:"type"`
}

// NewManager creates a new audio manager
func NewManager(logger *log.Logger) *Manager {
	m := &Manager{
		logger: logger,
		stopCh: make(chan struct{}),
	}
	go m.monitorLoop()
	return m
}

// Stop stops the monitoring loop. Safe to call multiple times.
func (m *Manager) Stop() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
}

// Status returns the current audio status
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()

	status := Status{
		Sources:       make([]SourceStatus, len(m.sources)),
		LastUpdated:   m.lastUpdate,
		HasMicrophone: false,
	}

	for i, src := range m.sources {
		status.Sources[i] = SourceStatus{
			Name:      src.Name(),
			Device:    src.Device(),
			Available: src.Available(),
			Active:    src.Active(),
			Type:      src.Type(),
		}
		if src.Available() && src.Type() == "usb" {
			status.HasMicrophone = true
		}
		if src.Active() {
			active := status.Sources[i]
			status.ActiveSource = &active
		}
	}

	return status
}

// Sources returns all detected sources
func (m *Manager) Sources() []Source {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Source(nil), m.sources...)
}

// monitorLoop periodically scans for audio devices
func (m *Manager) monitorLoop() {
	m.scanDevices()

	ticker := time.NewTicker(5 * time.Second) // Poll every 5 seconds for low overhead
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.scanDevices()
		case <-m.stopCh:
			return
		}
	}
}

// scanDevices scans /proc/asound for USB audio devices
func (m *Manager) scanDevices() {
	sources, err := scanALSACards()
	if err != nil {
		m.logger.Printf("audio scan error: %v", err)
		m.mu.Lock()
		m.sources = nil
		m.lastUpdate = time.Now()
		m.mu.Unlock()
		return
	}

	m.mu.Lock()
	activeDevice := ""
	if m.active != nil {
		activeDevice = m.active.Device()
	}
	if activeDevice == "" {
		for _, src := range sources {
			if src.Available() && src.Type() == "usb" {
				activeDevice = src.Device()
				break
			}
		}
	}
	m.active = nil
	for _, src := range sources {
		usb, ok := src.(*USBAudioSource)
		if !ok {
			continue
		}
		usb.active = usb.available && usb.device == activeDevice
		if usb.active {
			m.active = src
		}
	}
	m.sources = sources
	m.lastUpdate = time.Now()

	m.mu.Unlock()
}

// scanALSACards parses /proc/asound/cards for audio devices
func scanALSACards() ([]Source, error) {
	data, err := readALSACardsFile("/proc/asound/cards")
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No ALSA devices
		}
		return nil, fmt.Errorf("read /proc/asound/cards: %w", err)
	}
	return parseALSACards(string(data)), nil
}

func parseALSACards(data string) []Source {
	var sources []Source
	scanner := bufio.NewScanner(strings.NewReader(data))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] < '0' || line[0] > '9' {
			continue
		}
		// Parse card line like: "0 [Device ]: USB-Audio - USB Microphone"
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		headFields := strings.Fields(parts[0])
		if len(headFields) == 0 {
			continue
		}
		cardNum, err := strconv.Atoi(headFields[0])
		if err != nil {
			continue
		}

		desc := strings.TrimSpace(parts[1])
		if !strings.Contains(strings.ToUpper(desc), "USB") {
			continue
		}
		name := desc
		if idx := strings.Index(desc, " - "); idx > 0 {
			name = strings.TrimSpace(desc[idx+3:])
		}
		sources = append(sources, &USBAudioSource{
			name:      name,
			device:    fmt.Sprintf("hw:%d,0", cardNum),
			available: true,
			active:    false,
		})
	}

	return sources
}
