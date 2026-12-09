package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/i18n"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
	"github.com/birdnet-team/smartfinch-pi/internal/update"
)

type Server struct {
	store        *config.Store
	adapter      *system.Adapter
	logger       *log.Logger
	birdnet      *birdnet.Manager
	translator   *i18n.Translator
	sessions     *sessionStore
	detectionHub *detectionHub

	version string // build version (main.version), shown in the settings

	detections birdnet.DetectionRepository
	weather    birdnet.WeatherRepository
	names      *birdnet.SpeciesNames // species names per language (F-31)
	spectro    Spectrogrammer
	spectroDir string

	urlPort int            // port of the shown addresses (SetURLPort, discovery.go)
	portal  *portalClients // hotspot clients done with the captive portal (F-02)

	updater *update.Manager // update from the UI (F-39); nil: endpoints answer 503
}

// Spectrogrammer renders a PNG spectrogram for an audio clip. Implemented by
// the BirdNET sidecar client.
type Spectrogrammer interface {
	Spectrogram(ctx context.Context, wavPath string, startSec, endSec float64) ([]byte, error)
}

// SetDetectionStore wires the read/delete side of detection storage so the API
// can serve paginated lists, statistics, and per-detection media/actions.
func (s *Server) SetDetectionStore(repo birdnet.DetectionRepository) {
	s.detections = repo
}

// SetSpectrogrammer wires the spectrogram renderer and the on-disk PNG cache
// directory used to avoid regenerating spectrograms on every request.
func (s *Server) SetSpectrogrammer(sp Spectrogrammer, cacheDir string) {
	s.spectro = sp
	s.spectroDir = cacheDir
}

type stateResponse struct {
	SetupMode bool `json:"setupMode"`
	// Restricted is always false here; see restrictedState (F-72).
	Restricted  bool          `json:"restricted"`
	Config      publicConfig  `json:"config"`
	Status      system.Status `json:"status"`
	AdapterMode string        `json:"adapterMode"`
	ConfigPath  string        `json:"configPath"`
	Version     string        `json:"version"`
}

type publicConfig struct {
	SetupCompleted bool          `json:"setupCompleted"`
	Device         publicDevice  `json:"device"`
	Network        publicNetwork `json:"network"`
	Runtime        publicRuntime `json:"runtime"`
	UI             publicUI      `json:"ui"`
}

// publicUI drives the client shell: language selection, the set of visible
// pages, and the active preset (F-45). Navigation and hash router are
// data-driven from visiblePages. Exception (lockout protection): the client
// keeps the settings page reachable via direct URL even when hidden from the
// menu — otherwise the display preset could never be changed back. Its real
// protection is the settings password (F-41).
type publicUI struct {
	Language     string       `json:"language"`
	VisiblePages []string     `json:"visiblePages"`
	Preset       publicPreset `json:"preset"`
	// SpeciesLanguage and FormatRegion are the settings as stored ("" =
	// follow the UI language, F-31/F-49); SpeciesNames tells per language
	// whether its label file is installed.
	SpeciesLanguage string          `json:"speciesLanguage"`
	FormatRegion    string          `json:"formatRegion"`
	SpeciesNames    map[string]bool `json:"speciesNames"`
}

type publicPreset struct {
	Name          string          `json:"name"`
	SchemaVersion int             `json:"schemaVersion"`
	VisiblePages  []string        `json:"visiblePages"`
	Flags         map[string]bool `json:"flags"`
}

func publicPresetFrom(p config.PresetConfig) publicPreset {
	flags := make(map[string]bool, len(p.Flags))
	for k, v := range p.Flags {
		flags[k] = v
	}
	pages := make([]string, len(p.VisiblePages))
	copy(pages, p.VisiblePages)
	return publicPreset{
		Name:          p.Name,
		SchemaVersion: p.SchemaVersion,
		VisiblePages:  pages,
		Flags:         flags,
	}
}

// visiblePagesFor returns the pages the active preset exposes (F-45).
func visiblePagesFor(cfg config.Config) []string {
	pages := make([]string, len(cfg.Preset.VisiblePages))
	copy(pages, cfg.Preset.VisiblePages)
	return pages
}

type publicDevice struct {
	Hostname        string `json:"hostname"`
	CurrentHostname string `json:"currentHostname"`
	// WebName is the configured second .local name ("" = hostname, F-55).
	WebName string `json:"webName"`
	// LocalURL is the address to show and link: the web name while it is
	// announced, else the hostname. HostnameURL always names the hostname,
	// HotspotURL the device in its own hotspot, IPURL its primary IPv4 address
	// ("" without one): the address QR code uses it, because many phones
	// cannot resolve .local names. RouterURL names the device's name in the
	// router's DNS once a lookup confirmed it ("" without one): it needs no
	// mDNS and survives a new IP address. HTTPPort is the port of all five
	// (80: no port in the URL).
	LocalURL    string `json:"localUrl"`
	HostnameURL string `json:"hostnameUrl"`
	HotspotURL  string `json:"hotspotUrl"`
	IPURL       string `json:"ipUrl"`
	RouterURL   string `json:"routerUrl"`
	HTTPPort    int    `json:"httpPort"`
}

type publicNetwork struct {
	SSID               string              `json:"ssid"`
	Hidden             bool                `json:"hidden"`
	Priority           int                 `json:"priority"`
	PasswordConfigured bool                `json:"passwordConfigured"`
	LastTestStatus     string              `json:"lastTestStatus"`
	LastTestMessage    string              `json:"lastTestMessage"`
	LastTestAt         time.Time           `json:"lastTestAt,omitempty"`
	LastIPAddress      string              `json:"lastIpAddress,omitempty"`
	Hotspot            publicHotspot       `json:"hotspot"`
	Profiles           []publicWiFiProfile `json:"profiles"`
}

type publicHotspot struct {
	Priority           int       `json:"priority"`
	SSID               string    `json:"ssid"`
	PasswordConfigured bool      `json:"passwordConfigured"`
	LastApplyStatus    string    `json:"lastApplyStatus"`
	LastApplyMessage   string    `json:"lastApplyMessage"`
	LastApplyAt        time.Time `json:"lastApplyAt,omitempty"`
}

type publicWiFiProfile struct {
	Name               string    `json:"name,omitempty"`
	File               string    `json:"file,omitempty"`
	SSID               string    `json:"ssid"`
	Hidden             bool      `json:"hidden"`
	Priority           int       `json:"priority"`
	PasswordConfigured bool      `json:"passwordConfigured"`
	LastTestStatus     string    `json:"lastTestStatus"`
	LastTestMessage    string    `json:"lastTestMessage"`
	LastTestAt         time.Time `json:"lastTestAt,omitempty"`
	LastIPAddress      string    `json:"lastIpAddress,omitempty"`
}

type publicRuntime struct {
	AnalysisEnabled      bool   `json:"analysisEnabled"`
	RetainAudio          bool   `json:"retainAudio"`
	AudioRetentionDays   int    `json:"audioRetentionDays"`
	AudioMaxClips        int    `json:"audioMaxClips"`
	AudioMinFreePercent  int    `json:"audioMinFreePercent"`
	AudioCleanupStrategy string `json:"audioCleanupStrategy"`
	Location             string `json:"location"`
	// Latitude/Longitude are null while no coordinates are set (F-32).
	Latitude       *float64 `json:"latitude"`
	Longitude      *float64 `json:"longitude"`
	HasCoordinates bool     `json:"hasCoordinates"`
	WeatherEnabled bool     `json:"weatherEnabled"`
	// The analysis area's values (F-72) share their shape with the
	// restricted state.
	AnalysisRuntime
}

func NewServer(store *config.Store, adapter *system.Adapter, logger *log.Logger) *Server {
	return NewServerWithBirdNET(store, adapter, logger, nil)
}

func NewServerWithBirdNET(store *config.Store, adapter *system.Adapter, logger *log.Logger, birdnetManager *birdnet.Manager) *Server {
	return &Server{
		store:        store,
		adapter:      adapter,
		logger:       logger,
		birdnet:      birdnetManager,
		sessions:     newSessionStore(),
		detectionHub: newDetectionHub(),
		portal:       newPortalClients(),
	}
}

func (s *Server) SetTranslator(translator *i18n.Translator) {
	s.translator = translator
}

// SetVersion sets the build version reported by /healthz and /api/state.
func (s *Server) SetVersion(v string) {
	s.version = v
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	stylesFS, err := fs.Sub(styleAssets, "static/styles")
	if err != nil {
		panic("embedded styles not found: " + err.Error())
	}
	iconsFS, err := fs.Sub(styleAssets, "static/icons")
	if err != nil {
		panic("embedded icons not found: " + err.Error())
	}
	appFS, err := fs.Sub(appAssets, "static/app")
	if err != nil {
		panic("embedded app assets not found: " + err.Error())
	}
	mux.HandleFunc("/", s.handleApp)
	mux.HandleFunc("/setup", s.handleApp)
	mux.Handle("/styles/", http.StripPrefix("/styles/", fontHeaders(http.FileServer(http.FS(stylesFS)))))
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.FS(iconsFS))))
	mux.Handle("/app/", http.StripPrefix("/app/", http.FileServer(http.FS(appFS))))
	mux.HandleFunc("/manifest.webmanifest", s.handleManifest)
	mux.HandleFunc("/service-worker.js", s.handleServiceWorker)
	mux.HandleFunc("/icon.svg", s.handleIcon)
	// Access per route (F-41, F-72). With a settings password on:
	//   - open: display pages and their data, the event stream, i18n, auth,
	//     the captive portal; /api/state and the BirdNET status/health answer
	//     every caller but leave out what the caller may not see (stateFor);
	//   - requireArea: open without a session if the protection level opens
	//     one of the named areas, else 401 like below;
	//   - requireSettingsAuth: always behind the password, reads included.
	// With protection off everything is open; http.CrossOriginProtection
	// (below) still rejects cross-site writes.
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/events", s.handleEvents)
	mux.HandleFunc("/api/state", s.handleState)
	mux.HandleFunc("/api/wifi/scan", s.requireSettingsAuth(s.handleWiFiScan))
	mux.HandleFunc("/api/audio/sources", s.requireArea(s.handleAudioSources, config.AreaDeviceCheck))
	mux.HandleFunc("/api/audio/status", s.requireArea(s.handleAudioStatus, config.AreaDeviceCheck))
	mux.HandleFunc("POST /api/audio/test", s.requireArea(s.handleAudioTest, config.AreaDeviceCheck))
	mux.HandleFunc("/api/birdnet/detections", s.handleBirdNETDetections)
	mux.HandleFunc("/api/birdnet/status", s.handleBirdNETStatus)
	mux.HandleFunc("/api/birdnet/health", s.handleBirdNETHealth)
	mux.HandleFunc("/api/birdnet/logs", s.requireSettingsAuth(s.handleBirdNETLogs))
	mux.HandleFunc("GET /api/birdnet/expected-species", s.requireArea(s.handleExpectedSpecies, config.AreaAnalysis))
	// Detection data, media, and per-detection actions (method+wildcard
	// routes). Listening and spectrograms belong to the display pages.
	mux.HandleFunc("GET /api/detections", s.handleDetections)
	mux.HandleFunc("GET /api/detections/recent", s.handleRecentDetections)
	mux.HandleFunc("GET /api/detections/{id}/audio", s.handleDetectionAudio)
	mux.HandleFunc("GET /api/detections/{id}/spectrogram", s.handleDetectionSpectrogram)
	// Deleting is a write of its own area, so a public device can keep the
	// recordings safe while others let visitors tidy up.
	mux.HandleFunc("GET /api/detections/excluded", s.requireArea(s.handleExcludedDetections, config.AreaAnalysis, config.AreaDetectionDelete))
	mux.HandleFunc("DELETE /api/detections/excluded", s.requireArea(s.handleDeleteExcludedDetections, config.AreaDetectionDelete))
	// Species lists (F-26).
	mux.HandleFunc("GET /api/species-lists", s.requireArea(s.handleSpeciesListsGet, config.AreaAnalysis))
	mux.HandleFunc("POST /api/species-lists", s.requireArea(s.handleSpeciesListsUpdate, config.AreaAnalysis))
	mux.HandleFunc("GET /api/species-lists/export", s.requireArea(s.handleSpeciesListsExport, config.AreaAnalysis))
	mux.HandleFunc("GET /api/species-lists/catalog", s.requireArea(s.handleSpeciesCatalog, config.AreaAnalysis))
	mux.HandleFunc("POST /api/species-lists/resolve", s.requireArea(s.handleSpeciesResolve, config.AreaAnalysis))
	mux.HandleFunc("DELETE /api/species-lists/hidden", s.requireArea(s.handleSpeciesListsHiddenDelete, config.AreaDetectionDelete))
	mux.HandleFunc("PUT /api/species-lists/{list}/{name}", s.requireArea(s.handleSpeciesListEntryPut, config.AreaAnalysis))
	mux.HandleFunc("DELETE /api/species-lists/{list}/{name}", s.requireArea(s.handleSpeciesListEntryDelete, config.AreaAnalysis))
	mux.HandleFunc("DELETE /api/detections/{id}", s.requireArea(s.handleDeleteDetection, config.AreaDetectionDelete))
	mux.HandleFunc("DELETE /api/detections/{id}/audio", s.requireArea(s.handleDeleteDetectionAudio, config.AreaDetectionDelete))
	mux.HandleFunc("GET /api/species", s.handleSpecies)
	mux.HandleFunc("GET /api/species/{key}", s.handleSpeciesDetail)
	mux.HandleFunc("GET /api/species/{key}/detections", s.handleSpeciesDetections)
	mux.HandleFunc("GET /api/statistics", s.handleStatistics)
	mux.HandleFunc("GET /api/statistics/species-activity", s.handleSpeciesActivity)
	mux.HandleFunc("GET /api/statistics/records", s.handleRecords)
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("GET /api/weather", s.handleWeatherList)
	mux.HandleFunc("PUT /api/weather/{date}", s.requireArea(s.handleWeatherPut, config.AreaWeather))
	mux.HandleFunc("DELETE /api/weather/{date}", s.requireArea(s.handleWeatherDelete, config.AreaWeather))
	mux.HandleFunc("POST /api/analysis/start", s.requireArea(s.handleAnalysisControl, config.AreaAnalysis))
	mux.HandleFunc("POST /api/analysis/stop", s.requireArea(s.handleAnalysisControl, config.AreaAnalysis))
	mux.HandleFunc("POST /api/analysis/restart", s.requireArea(s.handleAnalysisControl, config.AreaAnalysis))
	mux.HandleFunc("POST /api/settings/analysis", s.requireArea(s.handleAnalysisSettings, config.AreaAnalysis))
	mux.HandleFunc("/api/setup/device", s.requireSettingsAuth(s.handleSetupDevice))
	mux.HandleFunc("POST /api/setup/web-name", s.requireSettingsAuth(s.handleSetupWebName))
	mux.HandleFunc("/api/setup/hotspot", s.requireSettingsAuth(s.handleSetupHotspot))
	mux.HandleFunc("GET /api/setup/hotspot/credentials", s.requireSettingsAuth(s.handleHotspotCredentials))
	mux.HandleFunc("/api/setup/network", s.requireSettingsAuth(s.handleSetupNetwork))
	mux.HandleFunc("/api/setup/network/priorities", s.requireSettingsAuth(s.handleSetupNetworkPriorities))
	mux.HandleFunc("/api/setup/complete", s.requireSettingsAuth(s.handleSetupComplete))
	mux.HandleFunc("/api/setup/reset", s.requireSettingsAuth(s.handleSetupReset))
	mux.HandleFunc("/api/settings/runtime", s.requireSettingsAuth(s.handleRuntimeSettings))
	mux.HandleFunc("/api/settings/language", s.requireSettingsAuth(s.handleLanguageSettings))
	mux.HandleFunc("/api/settings/password", s.requireSettingsAuth(s.handleSettingsPassword))
	mux.HandleFunc("POST /api/settings/protection", s.requireSettingsAuth(s.handleProtectionSettings))
	mux.HandleFunc("GET /api/presets", s.requireSettingsAuth(s.handlePresetList))
	mux.HandleFunc("POST /api/settings/preset", s.requireSettingsAuth(s.handlePresetSettings))
	mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("/api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("/api/i18n", s.handleI18n)
	mux.HandleFunc("GET /api/system/time", s.requireSettingsAuth(s.handleSystemTimeGet))
	mux.HandleFunc("POST /api/system/time", s.requireSettingsAuth(s.handleSystemTimeSet))
	mux.HandleFunc("POST /api/system/reboot", s.requireSettingsAuth(s.handleSystemPower(system.PowerReboot)))
	mux.HandleFunc("POST /api/system/shutdown", s.requireSettingsAuth(s.handleSystemPower(system.PowerShutdown)))
	mux.HandleFunc("POST /api/system/identify", s.requireSettingsAuth(s.handleSystemIdentify))
	mux.HandleFunc("GET /api/system/notices", s.requireArea(s.handleSystemNotices, config.AreaDeviceCheck))
	mux.HandleFunc("GET /api/system/report", s.requireArea(s.handleSystemReport, config.AreaDeviceCheck))
	// Update from the UI (F-39): the check contacts the release server, so
	// it is a protected POST like the install itself.
	mux.HandleFunc("GET /api/system/update", s.requireSettingsAuth(s.handleUpdateStatus))
	mux.HandleFunc("POST /api/system/update/check", s.requireSettingsAuth(s.handleUpdateCheck))
	mux.HandleFunc("POST /api/system/update/install", s.requireSettingsAuth(s.handleUpdateInstall))
	// "Unlock the normal browser" in the hotspot's captive portal (F-02):
	// open, it only changes how this client's connectivity checks are answered.
	mux.HandleFunc("GET /api/portal", s.handlePortal)
	mux.HandleFunc("POST /api/portal/accept", s.handlePortalAccept)
	mux.HandleFunc("/api/", s.handleUnknownAPI)

	for _, path := range captivePortalPaths {
		mux.HandleFunc(path, s.handleCaptivePortal)
	}
	// Cross-site request forgery guard for every state-changing request:
	// browsers mark cross-origin POST/DELETE via Sec-Fetch-Site/Origin, and
	// those are rejected with 403. Without it, any web page opened on the
	// same network could reset or reconfigure the device while the settings
	// password is off (the default) — "simple" text/plain POSTs need no
	// preflight. Same-origin UI requests and non-browser clients pass.
	// The captive portal comes first: in the hotspot, a check of another
	// site is redirected to the app whatever its method (F-02).
	return s.captivePortal(http.NewCrossOriginProtection().Handler(s.trackActivity(mux)))
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	if r.URL.Path != "/" && r.URL.Path != "/setup" {
		if !cfg.SetupCompleted {
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		http.NotFound(w, r)
		return
	}

	// The setup wizard (setupShellHTML + app/setup.js) serves onboarding only. Once setup is
	// complete the navigation-based app (appShellHTML) is the single UI —
	// network and device settings live there — so /setup leads back to it
	// instead of the former second dashboard.
	if cfg.SetupCompleted && r.URL.Path == "/setup" {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	// Light/dark (F-57) and font choice (F-82) of this browser; no cookie =
	// device setting and default fonts.
	look := appearanceFrom(r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if cfg.SetupCompleted {
		_, _ = w.Write([]byte(shellHTML(appShellHTML, look)))
		return
	}
	_, _ = w.Write([]byte(shellHTML(setupShellHTML, look)))
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	_, _ = w.Write([]byte(manifestJSON))
}

func (s *Server) handleServiceWorker(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write([]byte(serviceWorkerJS))
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	http.Redirect(w, r, "/icons/app-icon.svg", http.StatusMovedPermanently)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.version})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

func (s *Server) handleWiFiScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	networks, err := s.adapter.ScanWiFi(ctx, cfg.Network.SSID)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	filtered := networks[:0]
	for _, network := range networks {
		if strings.EqualFold(network.SSID, cfg.Network.Hotspot.SSID) {
			continue
		}
		filtered = append(filtered, network)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"adapterMode": s.adapter.Mode(),
		"networks":    filtered,
	})
}

func (s *Server) handleAudioSources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	sources := s.adapter.AudioStatus().Sources
	s.writeJSON(w, http.StatusOK, map[string]any{
		"sources": sources,
	})
}

func (s *Server) handleAudioStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	status := s.adapter.AudioStatus()
	s.writeJSON(w, http.StatusOK, status)
}

// handleAudioTest runs the microphone level test (F-35). The measurement is
// returned as structured 200 JSON even for "busy"/"no microphone", because
// those are legitimate meter results the client localizes — not request
// failures. Protected: repeated tests interfere with the capture cycle.
func (s *Server) handleAudioTest(w http.ResponseWriter, r *http.Request) {
	if s.birdnet == nil {
		s.writeError(w, http.StatusServiceUnavailable, "analysis manager unavailable")
		return
	}
	level, err := s.birdnet.TestCapture(2)
	switch {
	case errors.Is(err, birdnet.ErrCaptureBusy):
		s.writeJSON(w, http.StatusOK, map[string]any{"status": "busy"})
		return
	case errors.Is(err, birdnet.ErrNoMicrophone):
		s.writeJSON(w, http.StatusOK, map[string]any{"status": "no_microphone"})
		return
	case err != nil:
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"rms":        level.RMS,
		"samples":    level.Samples,
		"source":     level.Source,
		"sourceId":   level.SourceID,
		"capturedAt": level.CapturedAt,
		"simulated":  level.Simulated,
		"verdict":    birdnet.LevelVerdict(level.RMS),
	})
}

func (s *Server) handleBirdNETDetections(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.birdnet == nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"detections": []birdnet.Detection{}})
		return
	}
	// Manager returns detections oldest-first; the UI expects newest-first.
	detections := s.birdnet.Detections()
	// The ring may hold detections from before a species was excluded by
	// the species lists (F-26); without the config it is served unfiltered.
	if cfg, err := s.store.Load(); err == nil {
		if filter := birdnet.SpeciesFilterFromConfig(cfg.Runtime); filter.Active() {
			kept := make([]birdnet.Detection, 0, len(detections))
			for _, d := range detections {
				if filter.Verdict(d.ScientificName) == "" {
					kept = append(kept, d)
				}
			}
			detections = kept
		}
	}
	for i, j := 0, len(detections)-1; i < j; i, j = i+1, j-1 {
		detections[i], detections[j] = detections[j], detections[i]
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"detections": localizeDetections(s.speciesNameTable(), detections)})
}

func (s *Server) handleBirdNETStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	// Without the device check or the analysis area, visitors only see
	// whether the analysis runs (header chip, overview; F-72).
	if !s.accessFor(r, cfg).allows(statusDetailAreas...) {
		s.writeJSON(w, http.StatusOK, restrictedBirdNETStatus(cfg))
		return
	}
	if s.birdnet == nil {
		s.writeJSON(w, http.StatusOK, birdnet.WorkerStatus{})
		return
	}
	// The worker adopts analysis_enabled on its next loop (up to a few
	// seconds later). Report the configured switch so the UI never shows
	// "paused" right after the analysis was started (or vice versa).
	status := s.birdnet.Status()
	status.Enabled = cfg.Runtime.AnalysisEnabled
	status.RangeFilter = s.birdnet.RangeFilterStatus(birdnet.RangeFilterFromConfig(cfg.Runtime), time.Now())
	status.Storage = s.birdnet.Storage()
	status.SpeciesLists = &birdnet.SpeciesListsStatus{
		Mode:  cfg.Runtime.SpeciesLists.Mode,
		Allow: len(cfg.Runtime.SpeciesLists.Allow),
		Block: len(cfg.Runtime.SpeciesLists.Block),
	}
	s.writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleBirdNETHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	health := birdnet.Health{}
	if s.birdnet != nil {
		health = s.birdnet.Health()
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	// Visitors see the coarse state (running, starting, error, no
	// microphone) but not the error text (F-72).
	if !s.accessFor(r, cfg).allows(statusDetailAreas...) {
		s.writeJSON(w, http.StatusOK, map[string]any{
			"ready":            health.Ready,
			"runnerConfigured": health.RunnerConfigured,
			"microphoneReady":  health.MicrophoneReady,
			"hasError":         health.LastError != "",
			"restricted":       true,
		})
		return
	}
	s.writeJSON(w, http.StatusOK, health)
}

func (s *Server) handleSetupDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		LocalName string `json:"localName"`
		Hostname  string `json:"hostname"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}

	localName := strings.TrimSpace(req.LocalName)
	if localName == "" {
		localName = strings.TrimSpace(req.Hostname)
	}
	hostname := config.NormalizeHostname(localName)
	if err := config.ValidateHostname(hostname); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	current, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// During onboarding the name is only stored and applied by
	// /api/setup/complete (ApplyOnboarding), so the wizard keeps working
	// under the address it was opened with. Afterwards (settings page) it
	// is applied right away — before saving, so config and OS never diverge.
	if current.SetupCompleted {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := s.adapter.SetHostname(ctx, hostname); err != nil {
			s.writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}

	// The settings password is deliberately left untouched: renaming the
	// device must never switch the protection off.
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		cfg.Device.Hostname = hostname
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

func (s *Server) handleSetupHotspot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		SSID            string `json:"ssid"`
		Password        string `json:"password"`
		PasswordConfirm string `json:"passwordConfirm"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	req.SSID = strings.TrimSpace(req.SSID)
	if err := config.ValidateWiFiSSID(req.SSID); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Password != req.PasswordConfirm {
		s.writeError(w, http.StatusBadRequest, "hotspot passwords do not match")
		return
	}
	if err := config.ValidateSecret(req.Password, true); err != nil {
		s.writeError(w, http.StatusBadRequest, "hotspot password: "+err.Error())
		return
	}

	cfg, err := s.store.Save(func(cfg *config.Config) error {
		cfg.Network.Hotspot.SSID = req.SSID
		cfg.Network.Hotspot.PasswordConfigured = req.Password != ""
		cfg.Network.Hotspot.LastApplyStatus = "pending"
		cfg.Network.Hotspot.LastApplyMessage = "Hotspot settings were saved."
		cfg.Network.Hotspot.LastApplyAt = time.Now().UTC()
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	applyErr := s.adapter.ConfigureHotspot(ctx, cfg.Network.Hotspot, req.Password)
	cfg, saveErr := s.store.Save(func(cfg *config.Config) error {
		cfg.Network.Hotspot.LastApplyAt = time.Now().UTC()
		if applyErr != nil {
			cfg.Network.Hotspot.LastApplyStatus = "failed"
			cfg.Network.Hotspot.LastApplyMessage = applyErr.Error()
			return nil
		}
		cfg.Network.Hotspot.LastApplyStatus = "ok"
		cfg.Network.Hotspot.LastApplyMessage = "Hotspot settings were applied or queued."
		return nil
	})
	if saveErr != nil {
		s.writeError(w, http.StatusInternalServerError, saveErr.Error())
		return
	}
	if applyErr != nil {
		s.writeError(w, http.StatusBadGateway, applyErr.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

func (s *Server) handleSetupNetwork(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
		Hidden   bool   `json:"hidden"`
		Priority int    `json:"priority"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}

	req.SSID = strings.TrimSpace(req.SSID)
	if err := config.ValidateWiFiSSID(req.SSID); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Password != "" && len(req.Password) < 8 {
		s.writeError(w, http.StatusBadRequest, "WLAN password must be empty or at least 8 characters")
		return
	}
	currentCfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Priority == 0 {
		req.Priority = existingOrNextPriority(currentCfg.Network.Profiles, req.SSID)
	}
	if req.Priority < 1 || req.Priority > 10 {
		s.writeError(w, http.StatusBadRequest, "priority must be between 1 and 10")
		return
	}
	checkCfg := currentCfg
	existingPasswordConfigured := false
	for _, profile := range checkCfg.Network.Profiles {
		if strings.EqualFold(profile.SSID, req.SSID) {
			existingPasswordConfigured = profile.PasswordConfigured
			break
		}
	}
	if err := config.UpsertWiFiProfile(&checkCfg, config.WiFiProfile{
		SSID:               req.SSID,
		Hidden:             req.Hidden,
		Priority:           req.Priority,
		PasswordConfigured: req.Password != "" || existingPasswordConfigured,
	}); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	result, err := s.adapter.TestWiFi(ctx, system.WiFiCredentials{
		SSID:     req.SSID,
		Password: req.Password,
		Hidden:   req.Hidden,
		Priority: req.Priority,
	})
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if !result.OK {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": result.Message,
			"test":  result,
		})
		return
	}

	cfg, err := s.store.Save(func(cfg *config.Config) error {
		existingPasswordConfigured := false
		for _, profile := range cfg.Network.Profiles {
			if strings.EqualFold(profile.SSID, req.SSID) {
				existingPasswordConfigured = profile.PasswordConfigured
				break
			}
		}
		return config.UpsertWiFiProfile(cfg, config.WiFiProfile{
			SSID:               req.SSID,
			Hidden:             req.Hidden,
			Priority:           req.Priority,
			PasswordConfigured: req.Password != "" || existingPasswordConfigured,
			LastTestStatus:     result.Status,
			LastTestMessage:    result.Message,
			LastTestAt:         time.Now().UTC(),
			LastIPAddress:      result.IPAddress,
		})
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// After the setup a WLAN saved from the hotspot is tried right away; in
	// the wizard only on completion, which would otherwise lose its visitor.
	if cfg.SetupCompleted {
		s.adapter.TriggerHotspotReturn()
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"state": s.stateFor(r, cfg),
		"test":  result,
	})
}

func (s *Server) handleSetupNetworkPriorities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Order                        []string `json:"order"`
		HotspotPriority              int      `json:"hotspotPriority"`
		ConfirmHotspotPriorityChange bool     `json:"confirmHotspotPriorityChange"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if len(req.Order) == 0 {
		s.writeError(w, http.StatusBadRequest, "at least one WLAN profile is required")
		return
	}
	if len(req.Order) > 10 {
		s.writeError(w, http.StatusBadRequest, "at most 10 WLAN profiles can be prioritized")
		return
	}
	if req.HotspotPriority < 0 || req.HotspotPriority > 10 {
		s.writeError(w, http.StatusBadRequest, "hotspot priority must be between 0 and 10")
		return
	}
	if req.HotspotPriority > 0 && !req.ConfirmHotspotPriorityChange {
		s.writeError(w, http.StatusBadRequest, "hotspot priority above 0 must be confirmed")
		return
	}

	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	visible := mergeWiFiProfiles(s.systemWiFiProfiles(r.Context(), cfg), cfg.Network.Profiles)
	bySSID := make(map[string]config.WiFiProfile, len(visible))
	for _, profile := range visible {
		bySSID[strings.ToLower(strings.TrimSpace(profile.SSID))] = profile
	}

	seen := map[string]struct{}{}
	profiles := make([]config.WiFiProfile, 0, len(req.Order))
	for i, rawSSID := range req.Order {
		ssid := strings.TrimSpace(rawSSID)
		key := strings.ToLower(ssid)
		if ssid == "" {
			s.writeError(w, http.StatusBadRequest, "WLAN name is required")
			return
		}
		if _, exists := seen[key]; exists {
			s.writeError(w, http.StatusBadRequest, "duplicate WLAN in priority list: "+ssid)
			return
		}
		seen[key] = struct{}{}
		profile, exists := bySSID[key]
		if !exists {
			s.writeError(w, http.StatusBadRequest, "unknown WLAN profile: "+ssid)
			return
		}
		profile.SSID = ssid
		profile.Priority = 10 - i
		if profile.Priority < 1 {
			s.writeError(w, http.StatusBadRequest, "too many WLAN profiles for unique priorities")
			return
		}
		profiles = append(profiles, profile)
	}
	if err := config.ValidateWiFiPriorities(profiles); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	// NetworkManager first: if it refuses the order, the config keeps the one
	// the Pi actually connects in (the UI shows the config's priorities).
	priorities := make([]system.WiFiPriority, 0, len(profiles))
	for _, profile := range profiles {
		priorities = append(priorities, system.WiFiPriority{SSID: profile.SSID, Priority: profile.Priority})
	}
	if err := s.adapter.SetWiFiPriorities(ctx, priorities); err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	cfg, err = s.store.Save(func(cfg *config.Config) error {
		cfg.Network.Profiles = profiles
		cfg.Network.Hotspot.Priority = req.HotspotPriority
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := s.adapter.SetHotspotPriority(ctx, req.HotspotPriority); err != nil {
		cfg, _ = s.store.Save(func(cfg *config.Config) error {
			cfg.Network.Hotspot.LastApplyStatus = "failed"
			cfg.Network.Hotspot.LastApplyMessage = err.Error()
			cfg.Network.Hotspot.LastApplyAt = time.Now().UTC()
			return nil
		})
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	cfg, err = s.store.Save(func(cfg *config.Config) error {
		cfg.Network.Hotspot.LastApplyStatus = "ok"
		cfg.Network.Hotspot.LastApplyMessage = "Hotspot priority was updated."
		cfg.Network.Hotspot.LastApplyAt = time.Now().UTC()
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// startAnalysis (optional): the wizard's last step offers to switch the
	// bird detection on, so a finished setup actually records something.
	var req struct {
		StartAnalysis bool `json:"startAnalysis"`
	}
	if !s.readOptionalJSON(w, r, &req) {
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := config.ValidateHostname(cfg.Device.Hostname); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.adapter.ApplyOnboarding(ctx, cfg); err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	cfg, err = s.store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = true
		if req.StartAnalysis {
			cfg.Runtime.AnalysisEnabled = true
		}
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// The wizard ran in the hotspot: join the saved WLAN now (F-02).
	s.adapter.TriggerHotspotReturn()
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

func (s *Server) handleSetupReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = false
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

func (s *Server) handleRuntimeSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		// AnalysisEnabled is optional: nil keeps the current state. The
		// settings form must not carry it — a stale copy from page load
		// silently stopped an analysis started in the meantime. Start/stop
		// goes through /api/analysis/*.
		AnalysisEnabled     *bool   `json:"analysisEnabled"`
		RecordSeconds       int     `json:"recordSeconds"`
		PauseSeconds        int     `json:"pauseSeconds"`
		ConfidenceThreshold float64 `json:"confidenceThreshold"`
		RetainAudio         bool    `json:"retainAudio"`
		// Optional since 0 means "no cap": an omitted field must not
		// silently lift a cap (nil keeps the stored value).
		AudioRetentionDays   *int    `json:"audioRetentionDays"`
		AudioMaxClips        *int    `json:"audioMaxClips"`
		AudioCleanupStrategy string  `json:"audioCleanupStrategy"`
		OverlapSeconds       float64 `json:"overlapSeconds"`
		Location             string  `json:"location"`
		// Optional like analysisEnabled: nil keeps the stored value, so
		// older clients cannot reset them by omission.
		IncludeMammals        *bool `json:"includeMammals"`
		IncludeInsects        *bool `json:"includeInsects"`
		IncludeAmphibians     *bool `json:"includeAmphibians"`
		RepeatCooldownSeconds *int  `json:"repeatCooldownSeconds"`
		AudioMinFreePercent   *int  `json:"audioMinFreePercent"`
		// Coordinates (F-32) come as a pair; nil keeps the stored pair,
		// clearCoordinates removes it.
		Latitude              *float64 `json:"latitude"`
		Longitude             *float64 `json:"longitude"`
		ClearCoordinates      bool     `json:"clearCoordinates"`
		RangeFilterEnabled    *bool    `json:"rangeFilterEnabled"`
		RangeFilterThreshold  *float64 `json:"rangeFilterThreshold"`
		RangeFilterHideStored *bool    `json:"rangeFilterHideStored"`
		WeatherEnabled        *bool    `json:"weatherEnabled"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if (req.Latitude == nil) != (req.Longitude == nil) {
		s.writeError(w, http.StatusBadRequest, "latitude and longitude must be given together")
		return
	}
	if req.Latitude != nil {
		if err := config.ValidateCoordinates(*req.Latitude, *req.Longitude); err != nil {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	// The analysis share of the fields; record, pause, confidence and
	// overlap are required here, the others optional.
	analysis := analysisPatch{
		RecordSeconds:         &req.RecordSeconds,
		PauseSeconds:          &req.PauseSeconds,
		ConfidenceThreshold:   &req.ConfidenceThreshold,
		OverlapSeconds:        &req.OverlapSeconds,
		IncludeMammals:        req.IncludeMammals,
		IncludeInsects:        req.IncludeInsects,
		IncludeAmphibians:     req.IncludeAmphibians,
		RepeatCooldownSeconds: req.RepeatCooldownSeconds,
		RangeFilterEnabled:    req.RangeFilterEnabled,
		RangeFilterThreshold:  req.RangeFilterThreshold,
		RangeFilterHideStored: req.RangeFilterHideStored,
	}
	if err := analysis.validate(); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.AudioMinFreePercent != nil && (*req.AudioMinFreePercent < 5 || *req.AudioMinFreePercent > 50) {
		s.writeError(w, http.StatusBadRequest, "free-space reserve must be between 5 and 50 percent")
		return
	}
	if req.AudioRetentionDays != nil && (*req.AudioRetentionDays < 0 || *req.AudioRetentionDays > 365) {
		s.writeError(w, http.StatusBadRequest, "audio retention days must be between 0 and 365")
		return
	}
	if req.AudioMaxClips != nil && (*req.AudioMaxClips < 0 || *req.AudioMaxClips > 100000) {
		s.writeError(w, http.StatusBadRequest, "audio max clips must be between 0 and 100000")
		return
	}
	if len(req.Location) > 120 {
		s.writeError(w, http.StatusBadRequest, "location must be at most 120 characters")
		return
	}
	if req.AudioCleanupStrategy != "" && req.AudioCleanupStrategy != "oldest" && req.AudioCleanupStrategy != "lowest_confidence" {
		s.writeError(w, http.StatusBadRequest, "audio cleanup strategy must be 'oldest' or 'lowest_confidence'")
		return
	}

	cfg, err := s.store.Save(func(cfg *config.Config) error {
		if req.AnalysisEnabled != nil {
			cfg.Runtime.AnalysisEnabled = *req.AnalysisEnabled
		}
		analysis.apply(&cfg.Runtime)
		cfg.Runtime.RetainAudio = req.RetainAudio
		setIfPresent(&cfg.Runtime.AudioRetentionDays, req.AudioRetentionDays)
		setIfPresent(&cfg.Runtime.AudioMaxClips, req.AudioMaxClips)
		cfg.Runtime.AudioCleanupStrategy = req.AudioCleanupStrategy
		cfg.Runtime.Location = strings.TrimSpace(req.Location)
		setIfPresent(&cfg.Runtime.AudioMinFreePercent, req.AudioMinFreePercent)
		if req.ClearCoordinates {
			cfg.Runtime.ClearCoordinates()
		} else if req.Latitude != nil {
			cfg.Runtime.SetCoordinates(*req.Latitude, *req.Longitude)
		}
		setIfPresent(&cfg.Runtime.WeatherEnabled, req.WeatherEnabled)
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// New caps or reserve take effect now, not on the janitor's next tick.
	s.refreshStorage()
	// Load the range model's species list for new coordinates right away,
	// so the settings show whether the filter works (not after the next bird).
	if s.birdnet != nil {
		go s.birdnet.RefreshRangeFilter(birdnet.RangeFilterFromConfig(cfg.Runtime))
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

// handleExpectedSpecies serves the range model's species list for the
// station's coordinates and the current week (F-32): the settings' list
// tester and a "what can we hear this week" list. ?threshold= tries another
// minimum probability without saving it.
func (s *Server) handleExpectedSpecies(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	rangeCfg := birdnet.RangeFilterFromConfig(cfg.Runtime)
	if !rangeCfg.HasCoordinates {
		s.writeJSON(w, http.StatusConflict, map[string]any{"error": "station coordinates are not set", "code": "no_location"})
		return
	}
	threshold := rangeCfg.Threshold
	if raw := r.URL.Query().Get("threshold"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v < config.MinRangeFilterThreshold || v > config.MaxRangeFilterThreshold {
			s.writeError(w, http.StatusBadRequest, "threshold must be between 0.01 and 0.99")
			return
		}
		threshold = v
	}
	if s.birdnet == nil {
		s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": birdnet.ErrRangeModelUnavailable.Error(), "code": "range_model_unavailable"})
		return
	}
	week, species, err := s.birdnet.ExpectedSpecies(r.Context(), rangeCfg, threshold)
	if errors.Is(err, birdnet.ErrRangeModelUnavailable) {
		s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error(), "code": "range_model_unavailable"})
		return
	}
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	// Join with the stored species: which expected ones the station already
	// heard, and which stored birds the list does not expect (the filter
	// drops them from now on, at least in this week).
	type expectedEntry struct {
		birdnet.ExpectedSpecies
		Detections int `json:"detections"`
	}
	stored := map[string]birdnet.SpeciesCount{}
	if s.repoReady() {
		// Hidden detections count too: this list explains what the filter does.
		all, err := s.detections.StoredSpecies()
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, sp := range all {
			stored[sp.ScientificName] = sp
		}
	}
	names := s.speciesNameTable()
	entries := make([]expectedEntry, 0, len(species))
	expected := make(map[string]bool, len(species))
	for _, sp := range species {
		expected[sp.ScientificName] = true
		sp.CommonName = names.Name(sp.ScientificName, sp.CommonName)
		entries = append(entries, expectedEntry{ExpectedSpecies: sp, Detections: stored[sp.ScientificName].Count})
	}
	notExpected := []birdnet.SpeciesCount{}
	for sci, sp := range stored {
		if sci != "" && !expected[sci] && birdnet.ClassifyTaxon(sci) == birdnet.GroupBird {
			sp.CommonName = names.Name(sci, sp.CommonName)
			notExpected = append(notExpected, sp)
		}
	}
	sort.Slice(notExpected, func(i, j int) bool { return notExpected[i].Count > notExpected[j].Count })

	s.writeJSON(w, http.StatusOK, map[string]any{
		"latitude":    rangeCfg.Latitude,
		"longitude":   rangeCfg.Longitude,
		"week":        week,
		"threshold":   threshold,
		"species":     entries,
		"notExpected": notExpected,
	})
}

// handleI18n serves the translation bundle for the client (F-30). The
// language comes from the device config; an explicit ?lang= query overrides
// it (used by the settings page for previews). formatRegion ("de"/"us") is
// the unit and format profile in effect (F-49). Response shape:
// {language, languages, formatRegion, strings}.
func (s *Server) handleI18n(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	lang := config.NormalizeUILanguage(cfg.Device.UILanguage)
	if override := r.URL.Query().Get("lang"); override != "" {
		lang = config.NormalizeUILanguage(override)
	}

	bundle := map[string]string{}
	if s.translator != nil {
		bundle = s.translator.GetAll(lang)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"language":     lang,
		"languages":    config.SupportedUILanguages,
		"formatRegion": cfg.Device.EffectiveFormatRegion(),
		"strings":      bundle,
	})
}

// handleLanguageSettings persists the device-wide UI language (F-30) and,
// when sent, the species-name language (F-31) and the format region (F-49);
// "" for either means "follow the UI language". Omitted fields keep their
// value (the setup wizard only sends the language).
func (s *Server) handleLanguageSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Language        string  `json:"language"`
		SpeciesLanguage *string `json:"speciesLanguage"`
		FormatRegion    *string `json:"formatRegion"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	normalized := config.NormalizeUILanguage(req.Language)
	if !strings.EqualFold(normalized, strings.TrimSpace(req.Language)) {
		s.writeError(w, http.StatusBadRequest, "unsupported language: "+req.Language)
		return
	}
	if v := req.SpeciesLanguage; v != nil && !strings.EqualFold(config.NormalizeSpeciesLanguage(*v), strings.TrimSpace(*v)) {
		s.writeError(w, http.StatusBadRequest, "unsupported species language: "+*v)
		return
	}
	if v := req.FormatRegion; v != nil && !strings.EqualFold(config.NormalizeFormatRegion(*v), strings.TrimSpace(*v)) {
		s.writeError(w, http.StatusBadRequest, "unsupported format region: "+*v)
		return
	}
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		cfg.Device.UILanguage = normalized
		if req.SpeciesLanguage != nil {
			cfg.Device.SpeciesLanguage = config.NormalizeSpeciesLanguage(*req.SpeciesLanguage)
		}
		if req.FormatRegion != nil {
			cfg.Device.FormatRegion = config.NormalizeFormatRegion(*req.FormatRegion)
		}
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

// handlePresetList returns the shipped presets (F-45) plus the active one so
// the settings page can render the selection. Open read.
func (s *Server) handlePresetList(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	builtins := config.BuiltinPresets()
	presets := make([]publicPreset, 0, len(builtins))
	for _, p := range builtins {
		presets = append(presets, publicPresetFrom(p))
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": config.CurrentPresetSchemaVersion,
		"presets":       presets,
		"active":        publicPresetFrom(cfg.Preset),
	})
}

// handlePresetSettings applies a preset (F-45). Body: {"name": "<builtin>"}
// applies a shipped preset; a full object {"name", "visiblePages", "flags",
// "schemaVersion"} applies a custom preset (also the import path for F-46).
// Presets from a NEWER schema are rejected with a clear error code the
// client localizes — never silently part-imported.
func (s *Server) handlePresetSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string          `json:"name"`
		SchemaVersion int             `json:"schemaVersion"`
		VisiblePages  []string        `json:"visiblePages"`
		Flags         map[string]bool `json:"flags"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if req.SchemaVersion > config.CurrentPresetSchemaVersion {
		s.writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": fmt.Sprintf("preset requires schema version %d, this device supports %d",
				req.SchemaVersion, config.CurrentPresetSchemaVersion),
			"code": "preset_too_new",
		})
		return
	}

	preset, isBuiltin := config.BuiltinPreset(req.Name)
	if !isBuiltin {
		if strings.TrimSpace(req.Name) == "" {
			s.writeError(w, http.StatusBadRequest, "preset name is required")
			return
		}
		if len(req.VisiblePages) == 0 && len(req.Flags) == 0 {
			s.writeError(w, http.StatusBadRequest, "unknown preset: "+req.Name)
			return
		}
		preset = config.PresetConfig{
			SchemaVersion: req.SchemaVersion,
			Name:          req.Name,
			VisiblePages:  req.VisiblePages,
			Flags:         req.Flags,
		}
		config.NormalizePreset(&preset)
	}

	cfg, err := s.store.Save(func(cfg *config.Config) error {
		cfg.Preset = preset
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

// handleSystemTimeGet reports the Pi clock, timezone, and NTP sync state
// (F-37). Open read: clients need it to decide whether to offer a time sync.
func (s *Server) handleSystemTimeGet(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, s.adapter.TimeStatus(r.Context()))
}

// handleSystemTimeSet sets the OS clock from the client's time (F-37): the
// Pi has no RTC, so after an offline power cycle the phone/laptop is the
// only reliable time source. Refused with 409 while NTP is synchronized.
func (s *Server) handleSystemTimeSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EpochMs int64 `json:"epochMs"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	target := time.UnixMilli(req.EpochMs).UTC()
	// Plausibility window: reject obviously broken client clocks instead of
	// wrecking all timestamps on the device.
	if target.Year() < 2024 || target.Year() > 2100 {
		s.writeError(w, http.StatusBadRequest, "implausible time value")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.adapter.SetSystemTime(ctx, target); err != nil {
		if errors.Is(err, system.ErrNTPActive) {
			s.writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.adapter.TimeStatus(r.Context()))
}

// handleSystemPower reboots or powers off the device (F-40). The action runs
// shortly after the 202 response; "simulated" tells the UI that safe mode
// did nothing. 409 while another power action is already pending.
func (s *Server) handleSystemPower(action system.PowerAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		simulated, err := s.adapter.SchedulePower(action)
		if err != nil {
			if errors.Is(err, system.ErrPowerActionPending) {
				s.writeError(w, http.StatusConflict, err.Error())
				return
			}
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.writeJSON(w, http.StatusAccepted, map[string]any{"action": action, "simulated": simulated})
	}
}

// handleSystemIdentify lets the green activity LED blink (F-74), so the
// device can be told apart from others on the table. "simulated" tells the
// UI that safe mode did nothing; 501 when the board has no activity LED.
func (s *Server) handleSystemIdentify(w http.ResponseWriter, r *http.Request) {
	simulated, err := s.adapter.Identify()
	if err != nil {
		if errors.Is(err, system.ErrNoActivityLED) {
			s.writeError(w, http.StatusNotImplemented, err.Error())
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"seconds":   int(system.IdentifyDuration / time.Second),
		"simulated": simulated,
	})
}

// handleSystemNotices lists what the device ran into that testers should
// report back, e.g. the WLAN watchdog reassociating (F-83); repeats come as
// one group with count and times.
func (s *Server) handleSystemNotices(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{"notices": system.GroupNotices(s.adapter.Notices())})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeError(w, http.StatusInternalServerError, "streaming is not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	send := func() bool {
		cfg, err := s.store.Load()
		if err != nil {
			s.logger.Printf("event state load failed: %v", err)
			return false
		}
		// The system status names networks and addresses: only for full
		// access (F-72); everyone else gets a keep-alive comment.
		if !s.accessFor(r, cfg).full() {
			_, _ = fmt.Fprint(w, ": ok\n\n")
			flusher.Flush()
			return true
		}
		payload, err := json.Marshal(s.adapter.Status(r.Context(), cfg))
		if err != nil {
			return false
		}
		_, _ = fmt.Fprintf(w, "event: status\ndata: %s\n\n", payload)
		flusher.Flush()
		return true
	}

	// Live detections (F-33): every open stream also receives new detections
	// as they happen, pushed by the BirdNET manager via PublishDetection.
	detections, unsubscribe := s.detectionHub.subscribe()
	defer unsubscribe()

	if !send() {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if !send() {
				return
			}
		case d := <-detections:
			// Resolved per stream, not in PublishDetection: the worker's
			// callback must not read the config (F-31).
			payload, err := json.Marshal(localizeDetection(s.speciesNameTable(), d))
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: detection\ndata: %s\n\n", payload)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) handleCaptivePortal(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if cfg.SetupCompleted {
		writeOnline(w, r, "/")
		return
	}
	http.Redirect(w, r, "/setup", http.StatusFound)
}

func (s *Server) handleUnknownAPI(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, http.StatusNotFound, "unknown API endpoint")
}

func (s *Server) stateFrom(ctx context.Context, cfg config.Config) stateResponse {
	status := s.adapter.Status(ctx, cfg)
	systemProfiles := s.systemWiFiProfiles(ctx, cfg)
	public := publicFromConfig(cfg, systemProfiles)
	public.Device = s.devicePublic(cfg, status)
	public.UI.SpeciesNames = s.speciesNamesAvailable()
	return stateResponse{
		SetupMode:   !cfg.SetupCompleted,
		Config:      public,
		Status:      status,
		AdapterMode: s.adapter.Mode(),
		ConfigPath:  s.store.Path(),
		Version:     s.version,
	}
}

func (s *Server) systemWiFiProfiles(ctx context.Context, cfg config.Config) []config.WiFiProfile {
	profileCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	systemProfiles, err := s.adapter.SavedWiFiProfiles(profileCtx, cfg.Network.Hotspot.SSID)
	if err != nil {
		s.logger.Printf("read system WLAN profiles failed: %v", err)
		return nil
	}
	profiles := make([]config.WiFiProfile, 0, len(systemProfiles))
	for _, profile := range systemProfiles {
		profiles = append(profiles, config.WiFiProfile{
			Name:               profile.Name,
			File:               profile.File,
			SSID:               profile.SSID,
			Hidden:             profile.Hidden,
			Priority:           profile.Priority,
			PasswordConfigured: profile.PasswordConfigured,
			LastTestStatus:     "system",
			LastTestMessage:    "Vorhandenes Raspberry-Pi-WLAN-Profil",
		})
	}
	return profiles
}

// publicFromConfig leaves Device empty; stateFrom fills it (devicePublic),
// because the addresses depend on the running system.
func publicFromConfig(cfg config.Config, systemProfiles []config.WiFiProfile) publicConfig {
	profiles := mergeWiFiProfiles(systemProfiles, cfg.Network.Profiles)
	_, _, hasCoords := cfg.Runtime.Coordinates()
	return publicConfig{
		SetupCompleted: cfg.SetupCompleted,
		Network: publicNetwork{
			SSID:               cfg.Network.SSID,
			Hidden:             cfg.Network.Hidden,
			Priority:           cfg.Network.Priority,
			PasswordConfigured: cfg.Network.PasswordConfigured,
			LastTestStatus:     cfg.Network.LastTestStatus,
			LastTestMessage:    cfg.Network.LastTestMessage,
			LastTestAt:         cfg.Network.LastTestAt,
			LastIPAddress:      cfg.Network.LastIPAddress,
			Hotspot: publicHotspot{
				Priority:           cfg.Network.Hotspot.Priority,
				SSID:               cfg.Network.Hotspot.SSID,
				PasswordConfigured: cfg.Network.Hotspot.PasswordConfigured,
				LastApplyStatus:    cfg.Network.Hotspot.LastApplyStatus,
				LastApplyMessage:   cfg.Network.Hotspot.LastApplyMessage,
				LastApplyAt:        cfg.Network.Hotspot.LastApplyAt,
			},
			Profiles: publicProfiles(profiles),
		},
		Runtime: publicRuntime{
			AnalysisEnabled:      cfg.Runtime.AnalysisEnabled,
			RetainAudio:          cfg.Runtime.RetainAudio,
			AudioRetentionDays:   cfg.Runtime.AudioRetentionDays,
			AudioMaxClips:        cfg.Runtime.AudioMaxClips,
			AudioMinFreePercent:  cfg.Runtime.AudioMinFreePercent,
			AudioCleanupStrategy: cfg.Runtime.AudioCleanupStrategy,
			Location:             cfg.Runtime.Location,
			Latitude:             cfg.Runtime.Latitude,
			Longitude:            cfg.Runtime.Longitude,
			HasCoordinates:       hasCoords,
			WeatherEnabled:       cfg.Runtime.WeatherEnabled,
			AnalysisRuntime:      analysisRuntimeFrom(cfg.Runtime),
		},
		UI: publicUIFrom(cfg),
	}
}

// publicUIFrom builds the UI part shared by the full and the restricted
// state; the caller adds SpeciesNames.
func publicUIFrom(cfg config.Config) publicUI {
	return publicUI{
		Language:        config.NormalizeUILanguage(cfg.Device.UILanguage),
		VisiblePages:    visiblePagesFor(cfg),
		Preset:          publicPresetFrom(cfg.Preset),
		SpeciesLanguage: config.NormalizeSpeciesLanguage(cfg.Device.SpeciesLanguage),
		FormatRegion:    config.NormalizeFormatRegion(cfg.Device.FormatRegion),
	}
}

func mergeWiFiProfiles(groups ...[]config.WiFiProfile) []config.WiFiProfile {
	bySSID := map[string]config.WiFiProfile{}
	order := []string{}
	for _, group := range groups {
		for _, profile := range group {
			profile.Name = strings.TrimSpace(profile.Name)
			profile.File = strings.TrimSpace(profile.File)
			ssid := strings.TrimSpace(profile.SSID)
			if ssid == "" {
				continue
			}
			key := strings.ToLower(ssid)
			if existing, exists := bySSID[key]; exists {
				if profile.Name == "" {
					profile.Name = existing.Name
				}
				if profile.File == "" {
					profile.File = existing.File
				}
			} else {
				order = append(order, key)
			}
			profile.SSID = ssid
			bySSID[key] = profile
		}
	}

	profiles := make([]config.WiFiProfile, 0, len(bySSID))
	for _, key := range order {
		profiles = append(profiles, bySSID[key])
	}
	sort.SliceStable(profiles, func(i, j int) bool {
		if profiles[i].Priority == profiles[j].Priority {
			return profiles[i].SSID < profiles[j].SSID
		}
		return profiles[i].Priority > profiles[j].Priority
	})
	return profiles
}

func existingOrNextPriority(profiles []config.WiFiProfile, ssid string) int {
	ssid = strings.TrimSpace(ssid)
	used := map[int]struct{}{}
	for _, profile := range profiles {
		if strings.EqualFold(strings.TrimSpace(profile.SSID), ssid) && profile.Priority >= 1 && profile.Priority <= 10 {
			return profile.Priority
		}
		if profile.Priority >= 1 && profile.Priority <= 10 {
			used[profile.Priority] = struct{}{}
		}
	}
	for priority := 10; priority >= 1; priority-- {
		if _, exists := used[priority]; !exists {
			return priority
		}
	}
	return 1
}

func publicProfiles(profiles []config.WiFiProfile) []publicWiFiProfile {
	out := make([]publicWiFiProfile, 0, len(profiles))
	for _, profile := range profiles {
		out = append(out, publicWiFiProfile{
			Name:               profile.Name,
			File:               profile.File,
			SSID:               profile.SSID,
			Hidden:             profile.Hidden,
			Priority:           profile.Priority,
			PasswordConfigured: profile.PasswordConfigured,
			LastTestStatus:     profile.LastTestStatus,
			LastTestMessage:    profile.LastTestMessage,
			LastTestAt:         profile.LastTestAt,
			LastIPAddress:      profile.LastIPAddress,
		})
	}
	return out
}

func (s *Server) readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

// setIfPresent assigns an optional request field (nil = keep the stored value).
func setIfPresent[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

// readOptionalJSON is readJSON for endpoints whose body may be empty: an
// empty body leaves dst untouched instead of failing with "EOF".
func (s *Server) readOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		s.writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) writeError(w http.ResponseWriter, status int, message string) {
	s.writeJSON(w, status, map[string]string{"error": message})
}
