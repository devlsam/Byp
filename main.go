package main

import (
	"embed"
	"log"
	"net"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"

	"changeme/internal/sysutil"
	"changeme/internal/tun"
)

//go:embed all:frontend/dist
var assets embed.FS

// AppVersion is the version of the application, dynamic via ldflags during release build
var AppVersion = "2.0.0"

//go:embed build/appicon.png
var appIcon []byte

func main() {
	// 1. Immediately ensure embedded wintun.dll is available and loaded into Windows DLL search paths
	_ = tun.EnsureWintunDLL()

	// 2. Configure runtime memory tuning
	debug.SetMemoryLimit(160 * 1024 * 1024)
	debug.SetGCPercent(80)

	appService := NewAppService()

	var mainWindow *application.WebviewWindow

	// 3. Configure Single-Instance / Anti-Duplicate: prevents running multiple concurrent instances
	app := application.New(application.Options{
		Name:        "BYP Client",
		Description: "Production V2Ray/VPN Desktop Client",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(appService),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.byp.client.single-instance",
			ExitCode: 0,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if mainWindow != nil {
					wasHidden := !mainWindow.IsVisible()
					mainWindow.Show()
					mainWindow.Restore()
					mainWindow.Focus()
					if wasHidden {
						appService.onWindowRestoredFromTray("second_instance")
					}
				}
			},
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	// Custom HTTP client for updater: No blanket timeout on body streaming to prevent
	// premature cancellation when downloading large binaries (~44MB) on standard connections.
	updaterHTTPClient := &http.Client{
		Timeout: 0,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	// Configure Auto-Updater backed by GitHub Releases public API.
	// Periodic background checks (CheckAndInstall popup window) are driven by AppService
	// according to settings.AutoCheckUpdates and settings.AutoCheckUpdateHours.
	ghProvider, err := github.New(github.Config{
		Repository: "devlsam/Byp",
		Prerelease: false,
		HTTPClient: updaterHTTPClient,
	})
	if err == nil {
		_ = app.Updater.Init(updater.Config{
			CurrentVersion: AppVersion,
			Providers:      []updater.Provider{ghProvider},
		})
	} else {
		log.Printf("Failed to initialize GitHub updater: %v", err)
	}

	initW, initH := compactWindowWidth, compactWindowHeight
	if appService.GetWindowExpanded() {
		initW, initH = expandedWindowWidth, expandedWindowHeight
	}
	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "BYP Client",
		Width:            initW,
		Height:           initH,
		MinWidth:         initW,
		MinHeight:        initH,
		MaxWidth:         initW,
		MaxHeight:        initH,
		Frameless:        true,
		DisableResize:    true,
		BackgroundColour: application.NewRGB(15, 17, 21),
		URL:              "/",
	})

	// Hide window to system tray when user attempts to close
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		mainWindow.Hide()
	})

	// Reclaim memory pages once asynchronously when window is hidden to tray
	mainWindow.OnWindowEvent(events.Common.WindowHide, func(e *application.WindowEvent) {
		appService.onWindowHidden()
		go sysutil.TrimProcessMemory()
	})

	// Setup System Tray
	systemTray := app.SystemTray.New()
	appService.attachSystemTray(systemTray, appIcon)

	trayMenu := app.NewMenu()
	trayMenu.Add("Show BYP Client").OnClick(func(ctx *application.Context) {
		wasHidden := !mainWindow.IsVisible()
		mainWindow.Show()
		mainWindow.Focus()
		if wasHidden {
			appService.onWindowRestoredFromTray("tray")
		}
	})
	trayMenu.Add("Performance Mode").OnClick(func(ctx *application.Context) {
		mainWindow.Hide()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Connect").OnClick(func(ctx *application.Context) {
		_ = appService.ConnectDefault()
	})
	trayMenu.Add("Disconnect").OnClick(func(ctx *application.Context) {
		_ = appService.Disconnect()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Reset Network").OnClick(func(ctx *application.Context) {
		_ = appService.ResetNetwork()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Quit").OnClick(func(ctx *application.Context) {
		_ = appService.Disconnect()
		_ = appService.tunMgr.SleepGhostLaneDriverOnExit()
		app.Quit()
	})

	systemTray.SetMenu(trayMenu)

	// Left click on tray icon toggles Show / Hide
	systemTray.OnClick(func() {
		if mainWindow.IsVisible() {
			mainWindow.Hide()
		} else {
			mainWindow.Show()
			mainWindow.Focus()
			appService.onWindowRestoredFromTray("tray")
		}
	})

	systemTray.OnDoubleClick(func() {
		wasHidden := !mainWindow.IsVisible()
		mainWindow.Show()
		mainWindow.Focus()
		if wasHidden {
			appService.onWindowRestoredFromTray("tray")
		}
	})

	err = app.Run()
	if err != nil {
		log.Fatal(err)
	}
}
