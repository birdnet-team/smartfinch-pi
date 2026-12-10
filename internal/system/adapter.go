package system

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/audio"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

type WiFiNetwork struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
	Known    bool   `json:"known"`
}

type WiFiCredentials struct {
	SSID     string
	Password string
	Hidden   bool
	Priority int
}

type SavedWiFiProfile struct {
	Name               string
	File               string
	SSID               string
	Hidden             bool
	Priority           int
	PasswordConfigured bool
}

type ConnectionTestResult struct {
	OK        bool   `json:"ok"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	IPAddress string `json:"ipAddress,omitempty"`
}

type Status struct {
	AdapterMode    string   `json:"adapterMode"`
	SetupMode      bool     `json:"setupMode"`
	Hostname       string   `json:"hostname"`
	ConfiguredSSID string   `json:"configuredSsid"`
	ConnectedSSID  string   `json:"connectedSsid"`
	IPAddresses    []string `json:"ipAddresses"`
	// PrimaryIP is the IPv4 address of IPAddresses the device is reached at
	// (primaryIPv4); "" without an address (F-55).
	PrimaryIP     string   `json:"primaryIp"`
	UptimeSeconds int64    `json:"uptimeSeconds"`
	GoOS          string   `json:"goos"`
	GoArch        string   `json:"goarch"`
	CPUs          int      `json:"cpus"`
	MemoryAllocMB uint64   `json:"memoryAllocMb"`
	TemperatureC  *float64 `json:"temperatureC,omitempty"`
	// WebName is the announcement of the second .local name (F-55).
	WebName WebNameStatus `json:"webName"`
	// RouterName is the device's name in the router's DNS, confirmed by a
	// lookup ("smartfinch-pi.fritz.box"); "" without one (F-55).
	RouterName  string       `json:"routerName"`
	AudioStatus audio.Status `json:"audioStatus"`
	StartedAt   time.Time    `json:"startedAt"`
}

type Adapter struct {
	mode         string
	started      time.Time
	logger       *log.Logger
	audioManager *audio.Manager

	// connectedSSID is probed via external commands (iwgetid/nmcli); cache it
	// briefly so the SSE status loop does not spawn processes every tick.
	ssidMu        sync.Mutex
	ssidValue     string
	ssidCheckedAt time.Time

	// Simulated clock offset for safe mode (see time.go): lets the time-set
	// flow run in tests without touching the host clock.
	timeMu         sync.Mutex
	safeTimeOffset time.Duration

	// Simulated hostname for safe mode (see hostname.go).
	hostMu       sync.Mutex
	safeHostname string

	// Reboot/shutdown already scheduled in real mode (see power.go).
	powerMu      sync.Mutex
	powerPending PowerAction

	// Activity LED while "identify device" blinks it (see identify.go).
	identifier identifier

	// Hotspot supervisor (see hotspot_return.go); both nil if it does not
	// run. hotspotMu guards them against triggers from HTTP handlers.
	hotspotMu         sync.Mutex
	hotspotReturn     *hotspotReturn
	stopHotspotReturn func()

	// Second .local name (see webname.go). webName and stopWebName are nil
	// until real mode announces a name.
	webNameMu   sync.Mutex
	webNameWant string
	webName     *webNameAnnouncer
	stopWebName func()

	// Name in the router's DNS (see routername.go).
	routerName *routerNameCache

	// Event file of the WLAN watchdog for the device notices (see
	// notices.go); empty = default in real mode, none in safe mode.
	noticesMu      sync.Mutex
	watchdogEvents string
	noticeLog      *NoticeLog

	// Device monitor (see devicemonitor.go); nil until real mode starts it.
	stopDeviceMonitor func()
	throttleSrc       throttleSource
}

// ssidCacheTTL bounds how stale the cached SSID may get.
const ssidCacheTTL = 15 * time.Second

const networkManagerSystemConnectionsDir = "/etc/NetworkManager/system-connections"

const hotspotConnectionName = "hotspot"

func NewAdapter(logger *log.Logger, started time.Time) *Adapter {
	return NewAdapterWithMode(logger, started, os.Getenv("SMARTFINCH_SYSTEM_MODE"))
}

func NewAdapterWithMode(logger *log.Logger, started time.Time, requestedMode string) *Adapter {
	mode := strings.ToLower(strings.TrimSpace(requestedMode))
	if mode != "real" {
		mode = "safe"
	}
	if mode == "real" && runtime.GOOS != "linux" {
		logger.Printf("real system mode requested on %s; falling back to safe mode", runtime.GOOS)
		mode = "safe"
	}
	a := &Adapter{
		mode:       mode,
		started:    started,
		logger:     logger,
		routerName: newRouterNameCache(),
	}
	a.audioManager = audio.NewManager(logger)
	return a
}

func (a *Adapter) Mode() string {
	return a.mode
}

// Close releases adapter-owned resources, stopping background monitors.
func (a *Adapter) Close() {
	a.hotspotMu.Lock()
	stop := a.stopHotspotReturn
	a.hotspotReturn, a.stopHotspotReturn = nil, nil
	a.hotspotMu.Unlock()
	if stop != nil {
		stop()
	}
	a.closeWebName()
	if a.stopDeviceMonitor != nil {
		a.stopDeviceMonitor()
		a.stopDeviceMonitor = nil
	}
	if a.audioManager != nil {
		a.audioManager.Stop()
	}
	// The LED would otherwise stay in its blink state until the next boot.
	a.identifier.stop()
}

func (a *Adapter) ScanWiFi(ctx context.Context, configuredSSID string) ([]WiFiNetwork, error) {
	if a.mode == "real" {
		return a.scanWiFiReal(ctx)
	}
	return mockNetworks(configuredSSID), nil
}

func (a *Adapter) AudioSources() []audio.Source {
	return a.audioManager.Sources()
}

func (a *Adapter) AudioStatus() audio.Status {
	return a.audioManager.Status()
}

func (a *Adapter) SavedWiFiProfiles(ctx context.Context, hotspotSSID string) ([]SavedWiFiProfile, error) {
	if runtime.GOOS != "linux" {
		return nil, nil
	}
	profiles, err := networkManagerWiFiProfiles(ctx)
	if currentSSID := connectedSSID(ctx); currentSSID != "" &&
		!strings.EqualFold(currentSSID, hotspotSSID) &&
		!savedWiFiProfileExists(profiles, currentSSID) {
		profiles = append(profiles, SavedWiFiProfile{
			Name:               "Aktuelle Verbindung",
			SSID:               currentSSID,
			Priority:           1,
			PasswordConfigured: true,
		})
	}
	if len(profiles) == 0 && err != nil {
		return nil, err
	}
	filtered := profiles[:0]
	for _, profile := range profiles {
		if isHotspotProfile(profile, hotspotSSID) {
			continue
		}
		filtered = append(filtered, profile)
	}
	return filtered, nil
}

// networkManagerWiFiProfiles merges the WLAN profiles from NetworkManager's
// connection files and from nmcli. The error names every source that failed;
// the profiles of the other source are returned anyway.
func networkManagerWiFiProfiles(ctx context.Context) ([]SavedWiFiProfile, error) {
	var groups [][]SavedWiFiProfile
	var errors []string

	fileProfiles, fileErr := savedWiFiProfilesFromFiles(networkManagerSystemConnectionsDir)
	if fileErr != nil {
		errors = append(errors, fileErr.Error())
	} else {
		groups = append(groups, fileProfiles)
	}

	// nmcli returns the profiles it could read along with an error for the
	// others.
	nmcliProfiles, nmcliErr := savedWiFiProfilesReal(ctx)
	if nmcliErr != nil {
		errors = append(errors, nmcliErr.Error())
	}
	groups = append(groups, nmcliProfiles)

	profiles := mergeSavedWiFiProfiles(groups...)
	if len(errors) > 0 {
		return profiles, fmt.Errorf("%s", strings.Join(errors, "; "))
	}
	return profiles, nil
}

func (a *Adapter) TestWiFi(ctx context.Context, credentials WiFiCredentials) (ConnectionTestResult, error) {
	credentials.SSID = strings.TrimSpace(credentials.SSID)
	if credentials.SSID == "" {
		return ConnectionTestResult{
			OK:      false,
			Status:  "failed",
			Message: "WLAN name is required.",
		}, nil
	}
	if credentials.Priority < 1 || credentials.Priority > 10 {
		return ConnectionTestResult{
			OK:      false,
			Status:  "failed",
			Message: "Priority must be between 1 and 10.",
		}, nil
	}

	if a.mode != "real" {
		return ConnectionTestResult{
			OK:      true,
			Status:  "ok",
			Message: "WLAN-Profil wurde gespeichert. Safe mode: Es wurde keine Betriebssystem-Aenderung vorgenommen.",
		}, nil
	}
	return a.saveWiFiProfileReal(ctx, credentials)
}

func (a *Adapter) ConfigureHotspot(ctx context.Context, hotspot config.HotspotConfig, password string) error {
	hotspot.SSID = strings.TrimSpace(hotspot.SSID)
	if err := config.ValidateWiFiSSID(hotspot.SSID); err != nil {
		return err
	}
	hotspot.Priority = normalizeHotspotPriority(hotspot.Priority)
	if a.mode != "real" {
		a.logger.Printf("safe mode: hotspot profile %q was not changed", hotspot.SSID)
		return nil
	}
	return a.configureHotspotReal(ctx, hotspot, password)
}

func (a *Adapter) SetHotspotPriority(ctx context.Context, priority int) error {
	priority = normalizeHotspotPriority(priority)
	if a.mode != "real" {
		a.logger.Printf("safe mode: hotspot autoconnect priority was not changed")
		return nil
	}
	out, err := exec.CommandContext(
		ctx,
		"nmcli",
		"connection",
		"modify",
		hotspotConnectionName,
		"connection.autoconnect-priority",
		strconv.Itoa(priority),
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("set hotspot priority: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// WiFiPriority is the autoconnect priority NetworkManager gets for a WLAN.
type WiFiPriority struct {
	SSID     string
	Priority int
}

// SetWiFiPriorities writes the WLAN order to NetworkManager, the only place
// that decides which network the Pi joins: before, a new order reached the
// config alone, and NetworkManager kept connecting in the old one.
func (a *Adapter) SetWiFiPriorities(ctx context.Context, priorities []WiFiPriority) error {
	if a.mode != "real" {
		a.logger.Printf("safe mode: WLAN autoconnect priorities were not changed (%s)", formatWiFiPriorities(priorities))
		return nil
	}
	connections, err := nmWiFiConnections(ctx)
	if err != nil {
		return err
	}
	for _, args := range wifiPriorityCommands(connections, priorities) {
		if out, err := exec.CommandContext(ctx, "nmcli", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("set WLAN priority: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// wifiPriorityCommands returns one "connection modify" per client profile of
// each listed SSID, so a second profile of the same network (Imager's
// "preconfigured" next to one named after the SSID) cannot keep the old
// priority. An SSID without a NetworkManager profile has nothing to change.
func wifiPriorityCommands(connections []nmWiFiConnection, priorities []WiFiPriority) [][]string {
	var commands [][]string
	for _, priority := range priorities {
		for _, connection := range connections {
			if !isClientConnectionFor(connection, priority.SSID) {
				continue
			}
			commands = append(commands, []string{
				"connection", "modify", "uuid", connection.UUID,
				"connection.autoconnect-priority", strconv.Itoa(priority.Priority),
			})
		}
	}
	return commands
}

func formatWiFiPriorities(priorities []WiFiPriority) string {
	parts := make([]string, 0, len(priorities))
	for _, priority := range priorities {
		parts = append(parts, fmt.Sprintf("%q=%d", priority.SSID, priority.Priority))
	}
	return strings.Join(parts, ", ")
}

// ApplyOnboarding applies what the setup wizard collected: the device name
// (hostname, simulated in safe mode) and, for an open hotspot, its profile.
func (a *Adapter) ApplyOnboarding(ctx context.Context, cfg config.Config) error {
	if err := a.SetHostname(ctx, cfg.Device.Hostname); err != nil {
		return err
	}
	if a.mode != "real" {
		a.logger.Printf("safe mode: onboarding completed without changing NetworkManager")
		return nil
	}
	if !cfg.Network.Hotspot.PasswordConfigured {
		if err := a.ConfigureHotspot(ctx, cfg.Network.Hotspot, ""); err != nil {
			return err
		}
	}
	return nil
}

func (a *Adapter) Status(ctx context.Context, cfg config.Config) Status {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	hostname := a.Hostname()
	if hostname == "" {
		hostname = cfg.Device.Hostname
	}

	// The radio is the truth: in real mode an empty probe means "not
	// connected" — falling back to the configured SSID made the settings page
	// claim a connection that did not exist. Only safe mode (no radio)
	// simulates being on the preferred WLAN.
	statusCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	connected := ""
	if a.mode == "real" {
		connected = a.cachedConnectedSSID(statusCtx)
	} else {
		connected = cfg.Network.SSID
	}

	ips := localIPAddresses()
	primary := primaryIPv4(interfaceIPv4(wifiInterface()), ips)
	return Status{
		AdapterMode:    a.mode,
		SetupMode:      !cfg.SetupCompleted,
		Hostname:       hostname,
		ConfiguredSSID: cfg.Network.SSID,
		ConnectedSSID:  connected,
		IPAddresses:    ips,
		PrimaryIP:      primary,
		UptimeSeconds:  int64(time.Since(a.started).Seconds()),
		GoOS:           runtime.GOOS,
		GoArch:         runtime.GOARCH,
		CPUs:           runtime.NumCPU(),
		MemoryAllocMB:  mem.Alloc / 1024 / 1024,
		TemperatureC:   readTemperatureC(),
		WebName:        a.WebNameStatus(),
		RouterName:     a.RouterName(hostname, primary),
		AudioStatus:    a.audioManager.Status(),
		StartedAt:      a.started,
	}
}

func (a *Adapter) scanWiFiReal(ctx context.Context) ([]WiFiNetwork, error) {
	cmd := exec.CommandContext(
		ctx,
		"nmcli",
		"-t",
		"--escape",
		"yes",
		"-f",
		"SSID,SIGNAL,SECURITY",
		"device",
		"wifi",
		"list",
		"--rescan",
		"yes",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("scan wifi: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return parseNMCLIWiFi(string(out)), nil
}

func (a *Adapter) saveWiFiProfileReal(ctx context.Context, credentials WiFiCredentials) (ConnectionTestResult, error) {
	if err := a.ensureWiFiConnection(ctx, credentials); err != nil {
		return ConnectionTestResult{
			OK:      false,
			Status:  "failed",
			Message: err.Error(),
		}, nil
	}

	return ConnectionTestResult{
		OK:        true,
		Status:    "ok",
		Message:   "WLAN-Profil wurde gespeichert.",
		IPAddress: firstLocalIP(),
	}, nil
}

// nmWiFiConnection is a NetworkManager WLAN connection, as far as saving a
// client profile needs it.
type nmWiFiConnection struct {
	UUID string
	Name string
	SSID string
	// Mode is 802-11-wireless.mode; empty means infrastructure (client).
	Mode string
}

func (a *Adapter) ensureWiFiConnection(ctx context.Context, credentials WiFiCredentials) error {
	connections, err := nmWiFiConnections(ctx)
	if err != nil {
		return err
	}
	for _, args := range wifiProfileCommands(connections, credentials, wifiInterface()) {
		// The arguments carry the password: the error names the action only.
		if out, err := exec.CommandContext(ctx, "nmcli", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("save WLAN profile: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// wifiProfileCommands returns the nmcli calls that save credentials. Every
// client connection of the network is updated, whatever its name: Raspberry
// Pi Imager names its profile "preconfigured", and looking the profile up by
// a name equal to the SSID only added a second one next to it. NetworkManager
// then fell back to the untouched profile, so a changed password never took
// effect. Only a network without a connection gets a new one.
func wifiProfileCommands(connections []nmWiFiConnection, credentials WiFiCredentials, iface string) [][]string {
	settings := []string{
		"connection.autoconnect", "yes",
		"connection.autoconnect-priority", strconv.Itoa(credentials.Priority),
		"802-11-wireless.hidden", nmYesNo(credentials.Hidden),
	}
	if credentials.Password != "" {
		settings = append(settings, "wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.psk", credentials.Password)
	}

	var commands [][]string
	for _, connection := range connections {
		if !isClientConnectionFor(connection, credentials.SSID) {
			continue
		}
		args := []string{"connection", "modify", "uuid", connection.UUID, "802-11-wireless.ssid", credentials.SSID}
		commands = append(commands, append(args, settings...))
	}
	if len(commands) > 0 {
		return commands
	}
	args := []string{"connection", "add", "type", "wifi", "ifname", iface, "con-name", credentials.SSID, "ssid", credentials.SSID}
	return [][]string{append(args, settings...)}
}

// isClientConnectionFor reports whether connection is a client profile of the
// network: same SSID, or named after it (the profiles this app creates). The
// hotspot never is, even if it broadcasts the same name.
func isClientConnectionFor(connection nmWiFiConnection, ssid string) bool {
	if connection.UUID == "" || strings.EqualFold(connection.Name, hotspotConnectionName) {
		return false
	}
	if connection.Mode != "" && connection.Mode != "infrastructure" {
		return false
	}
	return connection.SSID == ssid || connection.Name == ssid
}

// nmWiFiConnections lists NetworkManager's WLAN connections with SSID and
// mode. Unreadable details are an error: skipping the connection could add a
// duplicate profile next to it.
func nmWiFiConnections(ctx context.Context) ([]nmWiFiConnection, error) {
	out, err := exec.CommandContext(ctx, "nmcli", "-t", "--escape", "yes", "-f", "NAME,UUID,TYPE", "connection", "show").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("list WLAN profiles: %w: %s", err, strings.TrimSpace(string(out)))
	}
	connections := parseNMWiFiConnectionList(string(out))
	for i := range connections {
		details, err := exec.CommandContext(
			ctx,
			"nmcli",
			"-t",
			"--escape",
			"yes",
			"-f",
			"802-11-wireless.ssid,802-11-wireless.mode",
			"connection",
			"show",
			"uuid",
			connections[i].UUID,
		).CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("read WLAN profile %s: %w: %s", connections[i].Name, err, strings.TrimSpace(string(details)))
		}
		values := parseNMCLIFields(string(details))
		connections[i].SSID = values["802-11-wireless.ssid"]
		if mode := values["802-11-wireless.mode"]; mode != "--" {
			connections[i].Mode = mode
		}
	}
	return connections, nil
}

// parseNMWiFiConnectionList reads "nmcli -t --escape yes -f NAME,UUID,TYPE
// connection show" and keeps the WLAN connections.
func parseNMWiFiConnectionList(out string) []nmWiFiConnection {
	var connections []nmWiFiConnection
	for _, line := range strings.Split(out, "\n") {
		parts := splitEscaped(strings.TrimSpace(line), ':', 3)
		if len(parts) != 3 {
			continue
		}
		name, uuid, typ := parts[0], strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		if name == "" || uuid == "" || (typ != "wifi" && typ != "802-11-wireless") {
			continue
		}
		connections = append(connections, nmWiFiConnection{UUID: uuid, Name: name})
	}
	return connections
}

// parseNMCLIFields reads "nmcli -t --escape yes -f <fields> connection show
// <id>": one "field:value" line per field.
func parseNMCLIFields(out string) map[string]string {
	values := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		parts := splitEscaped(strings.TrimSpace(line), ':', 2)
		if len(parts) != 2 {
			continue
		}
		values[parts[0]] = strings.TrimSpace(parts[1])
	}
	return values
}

func nmYesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func (a *Adapter) configureHotspotReal(ctx context.Context, hotspot config.HotspotConfig, password string) error {
	ops := nmHotspotOps{iface: wifiInterface()}
	// The profile has autoconnect off: a hotspot that was up must be started
	// again below, or devices in the hotspot (the wizard saving its password)
	// would lose the Pi until the supervisor notices.
	active, _ := ops.activeConnection(ctx)
	wasActive := active == hotspotConnectionName
	// Disconnect and remove existing hotspot connection to avoid modification conflicts
	exec.CommandContext(ctx, "nmcli", "connection", "down", hotspotConnectionName).Run() // ignore error if not active
	if out, err := exec.CommandContext(ctx, "nmcli", "connection", "delete", hotspotConnectionName).CombinedOutput(); err != nil {
		a.logger.Printf("failed to remove existing hotspot connection (may not exist): %v: %s", err, strings.TrimSpace(string(out)))
	}
	fileName := hotspotConnectionFile(ctx)
	uuid, err := newUUID()
	if err != nil {
		return fmt.Errorf("create hotspot uuid: %w", err)
	}
	content := renderHotspotNMConnection(
		hotspotConnectionName,
		uuid,
		wifiInterface(),
		hotspot.SSID,
		password,
		hotspot.Priority,
	)
	if err := writeNetworkManagerConnectionFile(fileName, content); err != nil {
		return fmt.Errorf("write hotspot profile: %w", err)
	}
	if out, err := exec.CommandContext(ctx, "nmcli", "connection", "reload").CombinedOutput(); err != nil {
		return fmt.Errorf("reload NetworkManager connections: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if wasActive {
		if err := ops.activate(ctx, hotspotConnectionName); err != nil {
			return fmt.Errorf("restart hotspot: %w", err)
		}
	}
	return nil
}

func hotspotConnectionFile(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "nmcli", "-g", "connection.filename", "connection", "show", hotspotConnectionName).CombinedOutput()
	if err == nil {
		fileName := strings.TrimSpace(string(out))
		if fileName != "" && isPathInDir(fileName, networkManagerSystemConnectionsDir) {
			return fileName
		}
	}
	return filepath.Join(networkManagerSystemConnectionsDir, hotspotConnectionName+".nmconnection")
}

func renderHotspotNMConnection(name, uuid, iface, ssid, password string, priority int) string {
	priority = normalizeHotspotPriority(priority)
	var b strings.Builder
	b.WriteString("[connection]\n")
	b.WriteString("id=" + nmKeyfileValue(name) + "\n")
	b.WriteString("uuid=" + nmKeyfileValue(uuid) + "\n")
	b.WriteString("type=wifi\n")
	b.WriteString("interface-name=" + nmKeyfileValue(iface) + "\n")
	// The app starts the hotspot itself (hotspot_return.go). NetworkManager
	// may autoconnect an access point at any moment, but a saved WLAN only
	// once a scan has seen it: with autoconnect on, the hotspot won the race
	// at every boot and the Pi never joined its WLAN. The priority stays for
	// the app's own comparison with the saved WLANs.
	b.WriteString("autoconnect=false\n")
	b.WriteString("autoconnect-priority=" + strconv.Itoa(priority) + "\n\n")
	b.WriteString("[802-11-wireless]\n")
	b.WriteString("mode=ap\n")
	b.WriteString("ssid=" + nmKeyfileValue(ssid) + "\n")
	b.WriteString("band=bg\n\n")
	// An open hotspot has no security section: key-mgmt=none is static WEP
	// in NetworkManager and needs a wep-key0 that no secret agent supplies
	// on a headless device, so the hotspot never came up.
	if password != "" {
		b.WriteString("[802-11-wireless-security]\n")
		b.WriteString("key-mgmt=wpa-psk\n")
		b.WriteString("proto=rsn\n")
		b.WriteString("pairwise=ccmp\n")
		b.WriteString("group=ccmp\n")
		b.WriteString("psk=" + nmKeyfileValue(password) + "\n\n")
	}
	// The address is NetworkManager's default for shared mode, pinned so the
	// captive portal DNS drop-in and the web server agree on it.
	b.WriteString("[ipv4]\n")
	b.WriteString("address1=" + HotspotAddress + "/" + strconv.Itoa(hotspotPrefixLength) + "\n")
	b.WriteString("method=shared\n\n")
	b.WriteString("[ipv6]\n")
	b.WriteString("method=disabled\n")
	return b.String()
}

func writeNetworkManagerConnectionFile(fileName, content string) error {
	dir := filepath.Dir(fileName)
	temp, err := os.CreateTemp(dir, ".smartfinch-*.nmconnection")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() {
		_ = os.Remove(tempName)
	}()

	if _, err := temp.WriteString(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chown(tempName, 0, 0); err != nil {
		return err
	}
	if err := os.Rename(tempName, fileName); err != nil {
		return err
	}
	if err := os.Chmod(fileName, 0o600); err != nil {
		return err
	}
	if err := os.Chown(fileName, 0, 0); err != nil {
		return err
	}
	return nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func nmKeyfileValue(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "")
	return value
}

func wifiInterface() string {
	if iface := strings.TrimSpace(os.Getenv("SMARTFINCH_WIFI_IFACE")); iface != "" {
		return iface
	}
	return "wlan0"
}

func normalizeHotspotPriority(priority int) int {
	if priority < 0 {
		return 0
	}
	if priority > 10 {
		return 10
	}
	return priority
}

func isPathInDir(path, dir string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil {
		return false
	}
	return rel != "." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && rel != ".."
}

func savedWiFiProfilesReal(ctx context.Context) ([]SavedWiFiProfile, error) {
	out, err := exec.CommandContext(ctx, "nmcli", "-t", "--escape", "yes", "-f", "NAME,TYPE", "connection", "show").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("list WLAN profiles: %w: %s", err, strings.TrimSpace(string(out)))
	}

	var profiles []SavedWiFiProfile
	var readErrors []string
	for _, line := range strings.Split(string(out), "\n") {
		parts := splitEscaped(strings.TrimSpace(line), ':', 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		typ := strings.TrimSpace(parts[1])
		if name == "" || (typ != "wifi" && typ != "802-11-wireless") {
			continue
		}
		profile, err := savedWiFiProfileDetails(ctx, name)
		if err != nil {
			// Reported, not skipped silently: a profile that cannot be read
			// is missing from the list and from the hotspot supervisor.
			readErrors = append(readErrors, err.Error())
			continue
		}
		profiles = append(profiles, profile)
	}

	sortSavedWiFiProfiles(profiles)
	if len(readErrors) > 0 {
		return profiles, fmt.Errorf("%s", strings.Join(readErrors, "; "))
	}
	return profiles, nil
}

// savedWiFiProfileFields are the properties savedWiFiProfileDetails reads.
// "-f" takes only canonical setting names: an alias such as "wifi-sec" is
// accepted by "connection modify" but rejected here ("invalid field"), which
// failed every profile and hid all WLANs that have no file in
// /etc/NetworkManager/system-connections, such as the netplan profile Raspberry
// Pi Imager creates through cloud-init on Trixie.
var savedWiFiProfileFields = []string{
	"connection.autoconnect-priority",
	"connection.filename",
	"802-11-wireless.ssid",
	"802-11-wireless.hidden",
	"802-11-wireless-security.key-mgmt",
}

func savedWiFiProfileDetails(ctx context.Context, name string) (SavedWiFiProfile, error) {
	out, err := exec.CommandContext(
		ctx,
		"nmcli",
		"-t",
		"--escape",
		"yes",
		"-f",
		strings.Join(savedWiFiProfileFields, ","),
		"connection",
		"show",
		name,
	).CombinedOutput()
	if err != nil {
		return SavedWiFiProfile{}, fmt.Errorf("read WLAN profile %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return savedWiFiProfileFromFields(name, parseNMCLIFields(string(out))), nil
}

// savedWiFiProfileFromFields builds a profile from the savedWiFiProfileFields
// values of the connection called name.
func savedWiFiProfileFromFields(name string, values map[string]string) SavedWiFiProfile {
	ssid := values["802-11-wireless.ssid"]
	if ssid == "" {
		ssid = name
	}
	fileName := ""
	if rawFileName := strings.TrimSpace(values["connection.filename"]); rawFileName != "" {
		fileName = filepath.Base(rawFileName)
	}
	priority, _ := strconv.Atoi(values["connection.autoconnect-priority"])
	if priority < 1 {
		priority = 1
	}
	if priority > 10 {
		priority = 10
	}

	keyMgmt := strings.TrimSpace(values["802-11-wireless-security.key-mgmt"])
	return SavedWiFiProfile{
		Name:               name,
		File:               fileName,
		SSID:               ssid,
		Hidden:             values["802-11-wireless.hidden"] == "yes",
		Priority:           priority,
		PasswordConfigured: keyMgmt != "" && keyMgmt != "--",
	}
}

func savedWiFiProfilesFromFiles(dir string) ([]SavedWiFiProfile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list NetworkManager connection files: %w", err)
	}

	var profiles []SavedWiFiProfile
	var readErrors []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".nmconnection") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			readErrors = append(readErrors, fmt.Sprintf("read NetworkManager connection file %s: %v", entry.Name(), err))
			continue
		}
		profile, ok := parseNMConnectionProfile(entry.Name(), data)
		if !ok {
			continue
		}
		profiles = append(profiles, profile)
	}

	sortSavedWiFiProfiles(profiles)
	if len(profiles) == 0 && len(readErrors) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(readErrors, "; "))
	}
	return profiles, nil
}

func parseNMConnectionProfile(fileName string, data []byte) (SavedWiFiProfile, bool) {
	sections := map[string]map[string]string{}
	section := ""
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")))
			if sections[section] == nil {
				sections[section] = map[string]string{}
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || section == "" {
			continue
		}
		sections[section][strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}

	connection := sections["connection"]
	wifi := sectionValues(sections, "wifi", "802-11-wireless")
	security := sectionValues(sections, "wifi-security", "802-11-wireless-security")
	connectionType := strings.ToLower(strings.TrimSpace(connection["type"]))
	if connectionType != "" && connectionType != "wifi" && connectionType != "802-11-wireless" {
		return SavedWiFiProfile{}, false
	}
	if connectionType == "" && len(wifi) == 0 {
		return SavedWiFiProfile{}, false
	}

	name := strings.TrimSpace(connection["id"])
	if name == "" {
		name = strings.TrimSuffix(fileName, filepath.Ext(fileName))
	}
	ssid := strings.TrimSpace(wifi["ssid"])
	if ssid == "" {
		ssid = name
	}
	priority, _ := strconv.Atoi(strings.TrimSpace(connection["autoconnect-priority"]))
	keyMgmt := strings.ToLower(strings.TrimSpace(security["key-mgmt"]))

	return SavedWiFiProfile{
		Name:               name,
		File:               fileName,
		SSID:               ssid,
		Hidden:             truthyNMValue(wifi["hidden"]),
		Priority:           priority,
		PasswordConfigured: keyMgmt != "" && keyMgmt != "none",
	}, true
}

func sectionValues(sections map[string]map[string]string, names ...string) map[string]string {
	for _, name := range names {
		if values := sections[name]; len(values) > 0 {
			return values
		}
	}
	return map[string]string{}
}

func mergeSavedWiFiProfiles(groups ...[]SavedWiFiProfile) []SavedWiFiProfile {
	byKey := map[string]SavedWiFiProfile{}
	order := []string{}
	for _, group := range groups {
		for _, profile := range group {
			profile.Name = strings.TrimSpace(profile.Name)
			profile.File = strings.TrimSpace(profile.File)
			profile.SSID = strings.TrimSpace(profile.SSID)
			if profile.Name == "" && profile.SSID == "" && profile.File == "" {
				continue
			}
			key := strings.ToLower(profile.Name)
			if key == "" {
				key = strings.ToLower(profile.SSID)
			}
			if key == "" {
				key = strings.ToLower(profile.File)
			}
			if existing, exists := byKey[key]; exists {
				byKey[key] = mergeSavedWiFiProfile(existing, profile)
				continue
			}
			byKey[key] = profile
			order = append(order, key)
		}
	}

	profiles := make([]SavedWiFiProfile, 0, len(byKey))
	for _, key := range order {
		profiles = append(profiles, byKey[key])
	}
	sortSavedWiFiProfiles(profiles)
	return profiles
}

func mergeSavedWiFiProfile(existing, incoming SavedWiFiProfile) SavedWiFiProfile {
	if existing.Name == "" {
		existing.Name = incoming.Name
	}
	if existing.File == "" {
		existing.File = incoming.File
	}
	if existing.SSID == "" {
		existing.SSID = incoming.SSID
	}
	existing.Hidden = existing.Hidden || incoming.Hidden
	existing.PasswordConfigured = existing.PasswordConfigured || incoming.PasswordConfigured
	if existing.Priority == 0 {
		existing.Priority = incoming.Priority
	}
	return existing
}

func sortSavedWiFiProfiles(profiles []SavedWiFiProfile) {
	sort.SliceStable(profiles, func(i, j int) bool {
		if profiles[i].Priority == profiles[j].Priority {
			left := strings.ToLower(profiles[i].SSID)
			right := strings.ToLower(profiles[j].SSID)
			if left == right {
				return strings.ToLower(profiles[i].Name) < strings.ToLower(profiles[j].Name)
			}
			return left < right
		}
		return profiles[i].Priority > profiles[j].Priority
	})
}

func isHotspotProfile(profile SavedWiFiProfile, hotspotSSID string) bool {
	fileName := strings.TrimSuffix(profile.File, filepath.Ext(profile.File))
	return strings.EqualFold(profile.Name, "hotspot") ||
		strings.EqualFold(fileName, "hotspot") ||
		(strings.TrimSpace(hotspotSSID) != "" && strings.EqualFold(profile.SSID, hotspotSSID))
}

func savedWiFiProfileExists(profiles []SavedWiFiProfile, ssid string) bool {
	ssid = strings.TrimSpace(ssid)
	for _, profile := range profiles {
		if strings.EqualFold(profile.SSID, ssid) {
			return true
		}
	}
	return false
}

func truthyNMValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "ja", "y":
		return true
	default:
		return false
	}
}

func parseNMCLIWiFi(out string) []WiFiNetwork {
	bySSID := map[string]WiFiNetwork{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := splitEscaped(line, ':', 3)
		if len(parts) < 3 {
			continue
		}
		ssid := strings.TrimSpace(parts[0])
		if ssid == "" {
			continue
		}
		signal, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		security := strings.TrimSpace(parts[2])
		if security == "" {
			security = "open"
		}
		current, exists := bySSID[ssid]
		if !exists || signal > current.Signal {
			bySSID[ssid] = WiFiNetwork{
				SSID:     ssid,
				Signal:   signal,
				Security: security,
			}
		}
	}

	networks := make([]WiFiNetwork, 0, len(bySSID))
	for _, network := range bySSID {
		networks = append(networks, network)
	}
	sort.Slice(networks, func(i, j int) bool {
		if networks[i].Signal == networks[j].Signal {
			return networks[i].SSID < networks[j].SSID
		}
		return networks[i].Signal > networks[j].Signal
	})
	return networks
}

func splitEscaped(s string, sep rune, limit int) []string {
	parts := make([]string, 0, limit)
	var b strings.Builder
	escaped := false

	for _, r := range s {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == sep && (limit == 0 || len(parts) < limit-1) {
			parts = append(parts, b.String())
			b.Reset()
			continue
		}
		b.WriteRune(r)
	}
	parts = append(parts, b.String())
	return parts
}

func (a *Adapter) cachedConnectedSSID(ctx context.Context) string {
	a.ssidMu.Lock()
	defer a.ssidMu.Unlock()
	if time.Since(a.ssidCheckedAt) < ssidCacheTTL {
		return a.ssidValue
	}
	a.ssidValue = connectedSSID(ctx)
	a.ssidCheckedAt = time.Now()
	return a.ssidValue
}

func connectedSSID(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "iwgetid", "-r").CombinedOutput()
	if err == nil {
		if ssid := strings.TrimSpace(string(out)); ssid != "" {
			return ssid
		}
	}
	out, err = exec.CommandContext(ctx, "nmcli", "-t", "--escape", "yes", "-f", "ACTIVE,SSID", "device", "wifi").CombinedOutput()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			parts := splitEscaped(strings.TrimSpace(line), ':', 2)
			if len(parts) == 2 && truthyNMValue(parts[0]) {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return ""
}

func mockNetworks(configuredSSID string) []WiFiNetwork {
	networks := []WiFiNetwork{
		{SSID: "Home-WiFi", Signal: 88, Security: "WPA2"},
		{SSID: "Garden-Net", Signal: 71, Security: "WPA2"},
		{SSID: "Workshop", Signal: 47, Security: "WPA2"},
	}
	if configuredSSID != "" {
		networks = append([]WiFiNetwork{{
			SSID:     configuredSSID,
			Signal:   92,
			Security: "configured",
			Known:    true,
		}}, networks...)
	}
	return networks
}

func localIPAddresses() []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var ips []string
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip == nil || ip.IsLoopback() {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				ips = append(ips, v4.String())
			}
		}
	}
	sort.Strings(ips)
	return ips
}

func firstLocalIP() string {
	ips := localIPAddresses()
	if len(ips) == 0 {
		return ""
	}
	return ips[0]
}

func readTemperatureC() *float64 {
	data, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp")
	if err != nil {
		return nil
	}
	raw := strings.TrimSpace(string(data))
	milli, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil
	}
	value := milli / 1000
	return &value
}
