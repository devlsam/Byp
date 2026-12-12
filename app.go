package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"changeme/internal/core"
	"changeme/internal/storage"
	"changeme/internal/sysproxy"
	"changeme/internal/telemetry"
	"changeme/internal/tun"
)

const xrayAPIPort = 10807

// AppService provides the primary backend services exposed to the Wails v3 frontend.
type AppService struct {
	ctx                   context.Context
	mu                    sync.RWMutex
	store                 *storage.Store
	storeErr              error
	xrayMgr               *core.XrayManager
	tunMgr                *tun.TunManager
	telemetry             *telemetry.Service
	connected             bool
	connGen               uint64
	connectedAt           time.Time
	activeProfileID       string
	activeMode            string
	activeProtocol        string
	activeTunEngine       string
	activeBackendSnapshot string
	app                   *application.App
	watchCtx              context.Context
	watchCancel           context.CancelFunc
	updaterMu             sync.Mutex
	updaterCancel         context.CancelFunc
	updaterHours          int
	logMu                 sync.Mutex
	logEntries            []LogEntry
	logSeq                uint64
	logHooked             bool
	trayMu                sync.Mutex
	systemTray            *application.SystemTray
	trayIconIdle          []byte
	trayIconConnected     []byte
	trayInitialized       bool
	lastTrayConnected     bool
	windowExpanded        bool
}

// NewAppService initializes a new AppService with storage and engine managers.
func NewAppService() *AppService {
	store, err := storage.NewStore()
	if err != nil {
		log.Printf("[App] Storage initialization warning: %v", err)
	}
	windowExpanded := true
	if store != nil {
		windowExpanded = store.GetSettings().WindowExpanded
	}
	svc := &AppService{
		store:          store,
		storeErr:       err,
		xrayMgr:        core.NewXrayManager(),
		tunMgr:         tun.NewTunManager(),
		windowExpanded: windowExpanded,
	}
	svc.initTelemetry()
	return svc
}

func (a *AppService) isConnected() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.connected
}

// ServiceStartup initializes the service upon Wails application startup.
func (a *AppService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	a.ctx = ctx
	a.app = application.Get()
	a.initLogCapture()
	a.log("Application started (Wails v3)")
	if a.storeErr != nil {
		a.log("Warning: storage loaded with error (existing config preserved): %v", a.storeErr)
	}
	if a.store == nil {
		return fmt.Errorf("storage unavailable: %w", a.storeErr)
	}

	sysproxy.RegisterCleanupHandler()
	_ = sysproxy.ClearProxy()
	_ = a.tunMgr.CleanupStaleRoutes()

	initialSettings := a.store.GetSettings()
	a.tunMgr.SetZeltunOptions(tunOptionsFromSettings(initialSettings))
	if initialSettings.AutoStart && a.app != nil && a.app.Autostart != nil {
		_ = a.app.Autostart.Enable()
	}

	go a.listenForKillSignals()
	go a.statsLoop()
	if a.telemetry != nil {
		a.telemetry.Start()
	}
	a.syncPeriodicUpdateChecker(initialSettings.AutoCheckUpdates, initialSettings.AutoCheckUpdateHours)
	return nil
}

// ServiceShutdown performs graceful cleanup of proxy and TUN routes upon exit.
func (a *AppService) ServiceShutdown() error {
	a.log("Shutting down - cleaning up proxies and TUN routes")
	a.syncPeriodicUpdateChecker(false, 0)
	_ = a.Disconnect()
	if err := a.tunMgr.SleepGhostLaneDriverOnExit(); err != nil {
		a.log("Warning: failed to unload Ghost Lane driver on exit: %v", err)
	}
	if a.telemetry != nil {
		a.telemetry.Shutdown()
	}
	if a.store != nil {
		_ = a.store.Flush()
	}
	return nil
}

func (a *AppService) listenForKillSignals() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(c)

	select {
	case <-c:
		_ = a.Disconnect()
		_ = sysproxy.ClearProxy()
		_ = a.tunMgr.CleanupStaleRoutes()
		_ = a.tunMgr.SleepGhostLaneDriverOnExit()
	case <-a.ctx.Done():
		return
	}
}

func (a *AppService) log(format string, args ...any) {
	raw := fmt.Sprintf(format, args...)
	a.appendLogEntry("", "", raw)
	msg := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), raw)
	if a.app != nil {
		a.app.Event.Emit("log:new", msg)
	}
}

func (a *AppService) statsLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	var lastTraffic core.TrafficStats
	var lastTunStats tun.ZeltunStats
	hasLastTun := false
	lastDailyCheck := time.Now()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			isConnected := a.isConnected()

			if a.telemetry != nil && time.Since(lastDailyCheck) >= time.Minute {
				lastDailyCheck = time.Now()
				a.telemetry.CheckDailyActive(isConnected)
			}

			if !isConnected {
				lastTraffic = core.TrafficStats{}
				hasLastTun = false
				continue
			}

			// Drain native Zeltun log ring buffer into both stderr and structured developer logs.
			for _, msg := range a.tunMgr.PollZeltunLogs() {
				fmt.Fprintf(os.Stderr, "[Zeltun] %s\n", msg)
				a.appendLogEntry("ZELTUN", "", msg)
			}

			// Don't query gRPC or wake up WebView2 JS thread if window is hidden in tray.
			if a.app != nil {
				if w, ok := a.app.Window.GetByName("main"); ok && !w.IsVisible() {
					continue
				}
			}

			if stats, err := a.xrayMgr.QueryTrafficStats(xrayAPIPort); err == nil && a.app != nil {
				if stats != lastTraffic {
					lastTraffic = stats
					a.app.Event.Emit("traffic:update", stats)
				}
			}
			if tunStats, ok := a.tunMgr.GetZeltunStats(); ok && a.app != nil {
				if !hasLastTun || tunStats != lastTunStats {
					lastTunStats = tunStats
					hasLastTun = true
					a.app.Event.Emit("tun:stats", tunStats)
				}
			}
		}
	}
}
