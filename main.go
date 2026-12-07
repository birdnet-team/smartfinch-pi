package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/audio"
	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/i18n"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
	"github.com/birdnet-team/smartfinch-pi/internal/update"
	"github.com/birdnet-team/smartfinch-pi/internal/web"
)

// version is set at build time (-ldflags "-X main.version=...", see
// Dockerfile); "dev" for local builds.
var version = "dev"

// releaseRepo is the GitHub repository the update from the UI looks in
// (F-39); deploy/release/package.sh sets it like the version, so a fork's
// releases update from the fork.
var releaseRepo = update.DefaultRepo

func main() {
	// smartfinch-update.service runs this binary to swap in an update (F-39).
	if len(os.Args) > 1 && os.Args[1] == "apply-update" {
		os.Exit(runApplyUpdate())
	}
	// smartfinch-reset.service runs this at boot when a reset file lies on
	// the boot partition (F-72).
	if len(os.Args) > 1 && os.Args[1] == "reset-protection" {
		os.Exit(runResetProtection())
	}
	os.Exit(run())
}

// configPath is the config file of the app and of reset-protection.
func configPath() string {
	return envAny("data/smartfinch-config.json", "SMARTFINCH_CONFIG", "SMARTFINCH_CONFIG_PATH")
}

// run wires and serves the application until SIGINT/SIGTERM, then shuts down
// gracefully. It returns the process exit code; living in its own function
// lets the deferred cleanups (manager stop = final SQLite flush, adapter
// close) actually run, which os.Exit/log.Fatal in main would skip.
func run() int {
	logger := log.New(os.Stdout, "smartfinch: ", log.LstdFlags|log.LUTC)
	cfgPath := configPath()
	// One or more addresses, e.g. ":80,:8080" on the Pi (smartfinch.service).
	addrs := listenAddrs(envAny(":8080", "SMARTFINCH_ADDR", "SMARTFINCH_HTTP_ADDR"))

	store := config.NewStore(cfgPath)
	adapter := system.NewAdapter(logger, time.Now().UTC())
	defer adapter.Close()
	// Same variable as the watchdog script; also lets a safe-mode preview
	// show notices from a sample file (F-83).
	adapter.SetWiFiWatchdogEvents(os.Getenv("SMARTFINCH_WIFI_WATCHDOG_EVENTS"))
	// Device notices (F-83) live next to the config: crash and power-loss
	// detection by a marker removed on clean shutdown (deferred first, so it
	// runs last), plus a monitor for under-voltage, heat and the clock.
	dataDir := filepath.Dir(cfgPath)
	notices := system.OpenNoticeLog(filepath.Join(dataDir, "notices.json"), logger)
	adapter.SetNoticeLog(notices)
	defer system.RecordPreviousRun(notices, filepath.Join(dataDir, "running"), system.BootID())()
	adapter.StartDeviceMonitor(notices)

	// A device that was never set up gets a hotspot SSID of its own and the
	// name set in the Raspberry Pi Imager (F-71). Before the hotspot
	// bootstrap below, which broadcasts the SSID.
	osHostname, serial := adapter.DeviceIdentity()
	if cfg, err := store.Load(); err == nil && cfg.SeedNewDevice(osHostname, serial) {
		cfg, err := store.Save(func(c *config.Config) error {
			c.SeedNewDevice(osHostname, serial)
			return nil
		})
		if err != nil {
			logger.Printf("new device defaults not saved: %v", err)
		} else {
			logger.Printf("new device: hotspot SSID %q, device name %q", cfg.Network.Hotspot.SSID, cfg.Device.Hostname)
		}
	}

	// Analysis backend selection (modular, replaceable via environment):
	//  1. in-process TFLite (only in cgo builds with a model present)
	//  2. SMARTFINCH_BIRDNET_CMD external CLI (explicit override)
	//  3. local HTTP sidecar service (default, see deploy/birdnet/)
	var runner birdnet.Runner
	tfliteRunner, err := birdnet.NewTFLiteRunner(logger, "")
	if err != nil {
		logger.Printf("info: in-process TFLite runner unavailable: %v", err)
	}
	if tfliteRunner != nil && tfliteRunner.Configured() {
		runner = tfliteRunner
		defer tfliteRunner.Close()
		logger.Printf("info: using in-process TFLite runner")
	} else {
		runner = birdnet.NewRunnerFromEnv(logger)
		if httpRunner, ok := runner.(*birdnet.HTTPRunner); ok {
			probeCtx, cancelProbe := context.WithTimeout(context.Background(), 3*time.Second)
			if httpRunner.Reachable(probeCtx) {
				logger.Printf("info: BirdNET sidecar is reachable")
			} else {
				logger.Printf("warning: BirdNET sidecar is not reachable; analysis will fail until birdnet-server.service is running (see documentation/deployment.md)")
			}
			cancelProbe()
		} else {
			logger.Printf("info: using external BirdNET command runner (SMARTFINCH_BIRDNET_CMD)")
		}
	}

	birdnetManager := birdnet.NewManager(
		logger,
		adapter.Mode(),
		func() (string, bool) {
			status := adapter.AudioStatus()
			if status.ActiveSource == nil {
				return "", false
			}
			return status.ActiveSource.Device, status.HasMicrophone
		},
		func() birdnet.RuntimeConfig {
			runtime := birdnet.DefaultRuntimeConfig()
			cfg, err := store.Load()
			if err != nil {
				return runtime
			}
			runtime.Enabled = cfg.Runtime.AnalysisEnabled
			runtime.RecordSeconds = cfg.Runtime.RecordSeconds
			runtime.PauseSeconds = cfg.Runtime.PauseSeconds
			runtime.MinConfidence = cfg.Runtime.ConfidenceThreshold
			runtime.RetainAudio = cfg.Runtime.RetainAudio
			runtime.AudioMaxClips = cfg.Runtime.AudioMaxClips
			runtime.AudioMinFreePercent = cfg.Runtime.AudioMinFreePercent
			runtime.AudioMaxAgeHours = cfg.Runtime.AudioRetentionDays * 24
			runtime.CleanupStrategy = cfg.Runtime.AudioCleanupStrategy
			runtime.OverlapSeconds = cfg.Runtime.OverlapSeconds
			runtime.Groups = birdnet.GroupFilterFromConfig(cfg.Runtime)
			runtime.RepeatCooldownSeconds = cfg.Runtime.RepeatCooldownSeconds
			runtime.Range = birdnet.RangeFilterFromConfig(cfg.Runtime)
			runtime.Species = birdnet.SpeciesFilterFromConfig(cfg.Runtime)
			return runtime
		},
		runner,
		&audio.ALSARecorder{},
	)

	// Initialize detection persister (SQLite database in data/)
	dbPath := envAny("data/smartfinch.db", "SMARTFINCH_DB", "SMARTFINCH_DB_PATH")
	var persister birdnet.DetectionPersister
	sqliteStore, err := birdnet.NewSQLiteStore(logger, dbPath)
	if err != nil {
		logger.Printf("warning: failed to initialize SQLite store: %v", err)
		persister = &birdnet.NoOpPersister{}
	} else {
		persister = sqliteStore
		// Out-of-range birds stored earlier are hidden from the display (F-32).
		birdnetManager.SetRangeView(sqliteStore)
		// Species lists (F-26): hide excluded species before the ring is seeded.
		if cfg, err := store.Load(); err == nil {
			sqliteStore.SetSpeciesView(birdnet.SpeciesFilterFromConfig(cfg.Runtime))
		}
		// Restore recent history so the dashboard is not empty after restart.
		if recent, err := sqliteStore.RecentDetections(128); err != nil {
			logger.Printf("warning: failed to load recent detections: %v", err)
		} else if len(recent) > 0 {
			for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
				recent[i], recent[j] = recent[j], recent[i]
			}
			birdnetManager.SeedDetections(recent)
			logger.Printf("info: restored %d recent detections from database", len(recent))
		}
	}
	birdnetManager.SetPersister(persister)
	birdnetManager.SetNoticeFunc(notices.Report)
	if sqliteStore != nil {
		sqliteStore.SetNoticeFunc(notices.Report)
	}

	// Initialize i18n translator
	translator := i18n.New(logger)

	birdnetManager.Start()
	defer birdnetManager.Stop()

	server := web.NewServerWithBirdNET(store, adapter, logger, birdnetManager)
	server.SetTranslator(translator)
	server.SetVersion(version)
	// Update from the UI (F-39): contacts the release server only when asked.
	updater, err := update.New(update.Options{
		Current: version,
		Repo:    releaseRepo,
		Dir:     updateDir(),
		Trigger: adapter,
		Logger:  logger,
		OnFailure: func(version, code string) {
			notices.Report(system.NoticeError, "update_download_failed", map[string]string{"version": version, "code": code}, 0)
		},
	})
	if err != nil {
		logger.Printf("warning: update from the UI unavailable: %v", err)
	} else {
		server.SetUpdater(updater)
		// A swap the update unit rolled back or never finished (F-83).
		if last := updater.Status().Last; last.Problem() != "" {
			notices.AddOnce(system.Notice{At: last.StartedAt, Level: system.NoticeError, Code: last.Problem(), Params: map[string]string{
				"from": last.From, "to": last.To, "started": last.StartedAt.UTC().Format(time.RFC3339),
			}})
		}
	}
	// Species names per language (F-31) from the BirdNET label files; on the
	// Pi the sidecar's model/labels directory (see smartfinch.service).
	server.SetSpeciesNames(birdnet.NewSpeciesNames(
		envAny("data/BirdNET_v2.4_tflite_fp16/labels", "SMARTFINCH_SPECIES_LABELS_DIR"), logger))
	// Live updates (F-33): new detections are pushed to every open /events
	// stream; the callback never blocks the worker (drop-on-slow-consumer).
	birdnetManager.SetDetectionListener(server.PublishDetection)

	// Wire detection read/delete storage and the spectrogram renderer (the
	// BirdNET sidecar) so the dashboard can serve paginated lists, statistics,
	// audio, spectrograms, and per-detection actions. sqliteStore is nil when
	// the database failed to open; the API then degrades to empty results.
	if sqliteStore != nil {
		server.SetDetectionStore(sqliteStore)
		server.SetWeatherStore(sqliteStore)
	}
	spectroDir := envAny("data/clips/.spectrograms", "SMARTFINCH_SPECTROGRAM_DIR")
	server.SetSpectrogrammer(birdnet.NewHTTPRunnerFromEnv(logger), spectroDir)
	// Cached spectrograms of evicted clips used to stay on the card forever:
	// prune leftovers now and after every eviction by the janitor.
	birdnetManager.SetEvictionListener(server.PruneSpectrogramCache)
	server.PruneSpectrogramCache()

	if cfg, err := store.Load(); err == nil && !cfg.Network.Hotspot.PasswordConfigured {
		// 30 s: a hotspot that was up is started again after the rewrite.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if err := adapter.ConfigureHotspot(ctx, cfg.Network.Hotspot, ""); err != nil {
			logger.Printf("hotspot bootstrap failed: %v", err)
		}
		cancel()
	}
	// NetworkManager never starts the hotspot itself: the supervisor starts
	// it when no WLAN is connected and leaves it for a saved WLAN (F-02).
	adapter.StartHotspotReturn(system.HotspotReturnInterval(logger), store.Load)
	// Second .local name next to the hostname (F-55).
	if cfg, err := store.Load(); err == nil {
		adapter.SetWebName(cfg.Device.WebName)
	}

	logger.Printf("version: %s", version)
	logger.Printf("config path: %s", cfgPath)
	logger.Printf("system adapter mode: %s", adapter.Mode())
	// systemd stops the service with SIGTERM. Shutting down in order — HTTP
	// server first, then (deferred) the BirdNET manager, whose Stop flushes
	// the batched SQLite writes — keeps the last ≤10 s of detections that a
	// hard exit used to drop on every restart or deploy.
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	// Request contexts derive from baseCtx; cancelling it when shutdown begins
	// ends the long-lived SSE streams (/events), which Shutdown would
	// otherwise wait on until its timeout.
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	listeners, urlPort := openListeners(addrs, logger)
	if len(listeners) == 0 {
		logger.Printf("no HTTP address could be opened (%s)", strings.Join(addrs, ", "))
		return 1
	}
	// Port 80 served: addresses and QR codes without ":8080" (F-55).
	server.SetURLPort(urlPort)
	httpServer := &http.Server{
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
	}
	httpServer.RegisterOnShutdown(cancelBase)

	serveErr := make(chan error, len(listeners))
	for _, ln := range listeners {
		go func(ln net.Listener) { serveErr <- httpServer.Serve(ln) }(ln)
		logger.Printf("server listening on %s", ln.Addr())
	}

	exitCode := 0
	select {
	case <-ctx.Done():
		logger.Printf("shutdown requested, stopping")
	case err := <-serveErr:
		logger.Printf("http server failed: %v", err)
		exitCode = 1
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Printf("http shutdown: %v", err)
	}
	return exitCode
}

// runApplyUpdate is "smartfinch apply-update", run as root by
// smartfinch-update.service: install the staged binary, restart the app
// service, roll back if the new version does not answer /healthz (F-39).
func runApplyUpdate() int {
	logger := log.New(os.Stdout, "smartfinch-update: ", log.LstdFlags|log.LUTC)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	_, err := update.Apply(ctx, update.ApplyOptions{
		Dir: updateDir(),
		Restart: func(ctx context.Context) error {
			return system.RestartService(ctx, system.AppUnit)
		},
		Logger: logger,
	})
	if err != nil {
		logger.Printf("update failed: %v", err)
		return 1
	}
	return 0
}

// runResetProtection is "smartfinch reset-protection", run as root by
// smartfinch-reset.service before the app starts: it removes the reset file
// from the boot partition and switches the settings protection off (F-72).
// The file goes first; if it cannot be removed, the protection stays, else
// every start would reset a newly set password.
func runResetProtection() int {
	logger := log.New(os.Stdout, "smartfinch-reset: ", log.LstdFlags|log.LUTC)
	found, err := system.ConsumeResetFiles(system.BootDirs)
	if err != nil {
		logger.Printf("reset file %v not removed, settings protection unchanged: %v", found, err)
		return 1
	}
	if len(found) == 0 {
		logger.Printf("no reset file on the boot partition")
		return 0
	}
	if _, err := config.NewStore(configPath()).Save(func(c *config.Config) error {
		c.Device.DisableProtection()
		return nil
	}); err != nil {
		logger.Printf("reset file %v removed, but switching off the settings protection failed: %v", found, err)
		return 1
	}
	logger.Printf("reset file %v found and removed: settings protection switched off, password deleted", found)
	return 0
}

// updateDir is where the service stages a download for the update unit; both
// units set the same SMARTFINCH_UPDATE_DIR.
func updateDir() string {
	return envAny("data/update", "SMARTFINCH_UPDATE_DIR")
}

// listenAddrs splits a comma-separated list of listen addresses.
func listenAddrs(raw string) []string {
	var addrs []string
	for _, a := range strings.Split(raw, ",") {
		if a = strings.TrimSpace(a); a != "" {
			addrs = append(addrs, a)
		}
	}
	return addrs
}

// openListeners opens every address. One that fails (port in use, port 80
// without privileges in a dev run) is logged and left out, so the app stays
// reachable on the others. The returned port is the one the app shows in
// addresses: 80 if it is served, else that of the first listener.
func openListeners(addrs []string, logger *log.Logger) ([]net.Listener, int) {
	var listeners []net.Listener
	var ports []int
	for _, addr := range addrs {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			logger.Printf("warning: cannot listen on %s: %v", addr, err)
			continue
		}
		listeners = append(listeners, ln)
		if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
			ports = append(ports, tcp.Port)
		}
	}
	return listeners, preferredURLPort(ports)
}

// preferredURLPort picks 80 if present, else the first port (0 if none).
func preferredURLPort(ports []int) int {
	for _, p := range ports {
		if p == 80 {
			return 80
		}
	}
	if len(ports) == 0 {
		return 0
	}
	return ports[0]
}

func envAny(fallback string, keys ...string) string {
	for _, key := range keys {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return fallback
}
