package main

import (
	"context"
	"fmt"
	"time"

	"changeme/internal/plugins"
	"changeme/internal/storage"
	"changeme/internal/telemetry"
	"changeme/internal/tun"
)

func (a *AppService) emitPluginProgress(ev plugins.PluginProgressEvent) {
	if a.app != nil {
		a.app.Event.Emit("plugin:progress", ev)
	}
}

func (a *AppService) pluginErrorResult(action string, enabled bool, err error) (plugins.GhostLanePluginStatus, error) {
	a.onAppError("plugin", action, err, telemetry.ErrorContext{Component: "plugins"})
	status := a.tunMgr.InspectGhostLanePlugin(enabled)
	status.LastError = err.Error()
	return status, err
}

func (a *AppService) activeProxyURLForDownload(settings storage.Settings) string {
	if !a.connected {
		return ""
	}
	if a.activeMode == "upstream" {
		host, port := normalizedUpstream(settings)
		return fmt.Sprintf("socks5://%s:%d", host, port)
	}
	httpPort := settings.HttpPort
	if httpPort <= 0 || httpPort > 65535 {
		httpPort = 10809
	}
	return fmt.Sprintf("http://127.0.0.1:%d", httpPort)
}

// switchActiveTunBackendLocked performs a serialized Stop -> settle -> Xray refresh -> Start on the TUN interface.
// Caller must hold a.mu.
func (a *AppService) switchActiveTunBackendLocked(settings storage.Settings) error {
	tunEngine := tunOptionsFromSettings(settings).Engine
	reportErr := func(err error) {
		a.onAppError("tun", "switch_backend", err, telemetry.ErrorContext{
			Mode:      a.activeMode,
			TunEngine: tunEngine,
		})
	}

	if err := a.tunMgr.Stop(); err != nil {
		a.log("Warning: failed to stop TUN during backend switch: %v", err)
		reportErr(err)
		return err
	}

	// Allow Windows NDIS/Wintun (BYP-TUN) and WFP teardown to finish cleanly before recreating the adapter.
	time.Sleep(300 * time.Millisecond)

	clearDisconnected := func() {
		if a.watchCancel != nil {
			a.watchCancel()
			a.watchCancel = nil
		}
		a.emitDisconnectedStateLocked()
	}

	socksHost, socksPort := "127.0.0.1", settings.SocksPort
	serverHost := ""
	if a.activeMode == "upstream" {
		socksHost, socksPort = normalizedUpstream(settings)
	} else if p := a.store.GetProfile(a.activeProfileID); p != nil {
		_ = a.xrayMgr.Stop()

		var bindIP string
		if adapterInfo, err := a.tunMgr.GetPhysicalAdapterInfo(); err == nil && adapterInfo.LanIP != nil && !adapterInfo.LanIP.IsUnspecified() {
			bindIP = adapterInfo.LanIP.String()
		}
		fullConfig, egressServer, err := a.buildProfileConfig(p, bindIP)
		if err != nil {
			a.log("Failed to rebuild Xray config during backend switch: %v", err)
			reportErr(err)
			clearDisconnected()
			return err
		}
		serverHost = egressServer
		if err := a.xrayMgr.Start(fullConfig); err != nil {
			a.log("Failed to restart Xray during backend switch: %v", err)
			reportErr(err)
			clearDisconnected()
			return err
		}
	}

	driverApps := effectiveSplitDriverApps(settings)
	ghostLaneApps := effectiveSplitGhostLaneApps(settings)
	if err := a.tunMgr.StartWithUpstream(serverHost, socksHost, socksPort, settings.SplitTunnelMode, driverApps, ghostLaneApps, settings.PrimaryDNS, settings.SecondaryDNS); err != nil {
		a.log("Failed to restart TUN after backend switch: %v", err)
		reportErr(err)
		if a.activeMode != "upstream" {
			_ = a.xrayMgr.Stop()
		}
		clearDisconnected()
		return err
	}

	activeBackend := a.tunMgr.ActiveZeltunBackend()
	a.activeBackendSnapshot = activeBackend
	if a.app != nil {
		a.app.Event.Emit("vpn:status", VpnStatusEvent{
			Connected:        true,
			ActiveProfileID:  a.activeProfileID,
			ActiveMode:       a.activeMode,
			ActiveTunBackend: activeBackend,
		})
	}
	return nil
}

func (a *AppService) fallbackToWintunBeforeDriverChangeLocked(action, verb string, settings storage.Settings) error {
	if !(a.connected && isTunMode(a.activeMode) && a.tunMgr.IsRunning() && a.tunMgr.ActiveZeltunBackend() == tun.ZeltunBackendGhostLane) {
		return nil
	}
	a.log("Switching active TUN to Wintun before %s Ghost Lane driver...", verb)
	opts := tunOptionsFromSettings(settings)
	tempOpts := opts
	tempOpts.UseGhostLane = false
	a.tunMgr.SetZeltunOptions(tempOpts)
	if err := a.switchActiveTunBackendLocked(settings); err != nil {
		a.onAppError("plugin", action, err, telemetry.ErrorContext{Component: "plugins"})
		a.tunMgr.SetZeltunOptions(opts)
		return err
	}
	return nil
}

// GetGhostLanePluginStatus inspects local files, Windows SCM service state, and Zeltun DLL availability.
func (a *AppService) GetGhostLanePluginStatus() plugins.GhostLanePluginStatus {
	a.mu.RLock()
	settings := a.store.GetSettings()
	a.mu.RUnlock()
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled)
}

// DownloadGhostLanePlugin downloads and SHA-256 verifies the pinned Ghost Lane driver files.
func (a *AppService) DownloadGhostLanePlugin() (plugins.GhostLanePluginStatus, error) {
	a.mu.RLock()
	settings := a.store.GetSettings()
	proxyURL := a.activeProxyURLForDownload(settings)
	ctx := a.ctx
	a.mu.RUnlock()

	if ctx == nil {
		ctx = context.Background()
	}

	a.log("Downloading Ghost Lane split-tunnel driver v%s (proxy=%v)...", plugins.GhostLaneDriverVersion, proxyURL != "")
	dir, err := plugins.DownloadGhostLaneDriverFiles(ctx, proxyURL, a.emitPluginProgress)
	if err != nil {
		a.log("Ghost Lane driver download failed: %v", err)
		return a.pluginErrorResult("plugin_download", settings.GhostLanePluginEnabled, err)
	}
	a.log("Ghost Lane driver files verified and staged at %s", dir)
	return a.GetGhostLanePluginStatus(), nil
}

// InstallGhostLanePlugin installs and starts the signed Ghost Lane kernel driver via native Go Win32 FFI.
func (a *AppService) InstallGhostLanePlugin() (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	needsRestart, err := plugins.InstallGhostLaneDriver(a.emitPluginProgress, tun.WaitGhostLaneDriverReady)
	if err != nil {
		a.log("Ghost Lane driver install failed: %v", err)
		return a.pluginErrorResult("plugin_install", settings.GhostLanePluginEnabled, err)
	}

	settings.GhostLanePluginEnabled = true
	if err := a.store.UpdateSettings(settings); err != nil {
		return a.pluginErrorResult("plugin_install", settings.GhostLanePluginEnabled, err)
	}
	opts := tunOptionsFromSettings(settings)
	a.tunMgr.SetZeltunOptions(opts)

	if !needsRestart && a.connected && isTunMode(a.activeMode) && opts.Engine == tun.EngineZeltun && a.tunMgr.IsRunning() {
		a.log("Ghost Lane driver installed & loaded; switching active TUN to Ghost Lane...")
		if err := a.switchActiveTunBackendLocked(settings); err != nil {
			return a.pluginErrorResult("plugin_install", settings.GhostLanePluginEnabled, err)
		}
	}

	status := a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled)
	status.NeedsRestart = needsRestart
	a.log("Ghost Lane split-tunnel driver installed (needsRestart=%v)", needsRestart)
	return status, nil
}

// LoadGhostLanePlugin starts the installed Ghost Lane kernel driver service and switches TUN onto it if active & enabled.
func (a *AppService) LoadGhostLanePlugin() (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	if err := plugins.LoadGhostLaneDriver(tun.WaitGhostLaneDriverReady); err != nil {
		a.log("Failed to load Ghost Lane driver: %v", err)
		return a.pluginErrorResult("plugin_load", settings.GhostLanePluginEnabled, err)
	}

	opts := tunOptionsFromSettings(settings)
	a.tunMgr.SetZeltunOptions(opts)
	if settings.GhostLanePluginEnabled && a.connected && isTunMode(a.activeMode) && opts.Engine == tun.EngineZeltun && a.tunMgr.IsRunning() && a.tunMgr.ActiveZeltunBackend() != tun.ZeltunBackendGhostLane {
		a.log("Ghost Lane driver loaded; switching active TUN onto Ghost Lane...")
		if err := a.switchActiveTunBackendLocked(settings); err != nil {
			return a.pluginErrorResult("plugin_load", settings.GhostLanePluginEnabled, err)
		}
	}

	a.log("Ghost Lane kernel driver loaded and running")
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled), nil
}

// UnloadGhostLanePlugin safely switches any active Ghost Lane TUN session to Wintun and stops the kernel driver service.
func (a *AppService) UnloadGhostLanePlugin() (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	opts := tunOptionsFromSettings(settings)

	if err := a.fallbackToWintunBeforeDriverChangeLocked("plugin_unload", "unloading", settings); err != nil {
		status := a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled)
		status.LastError = err.Error()
		return status, err
	}
	a.tunMgr.SetZeltunOptions(opts)

	if err := plugins.UnloadGhostLaneDriver(func() { _ = tun.ResetGhostLaneIfReady() }); err != nil {
		a.log("Failed to unload Ghost Lane driver: %v", err)
		return a.pluginErrorResult("plugin_unload", settings.GhostLanePluginEnabled, err)
	}

	a.log("Ghost Lane kernel driver unloaded (stopped)")
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled), nil
}

// SetGhostLanePluginEnabled enables or disables Ghost Lane usage in TUN and seamlessly switches active sessions.
func (a *AppService) SetGhostLanePluginEnabled(enabled bool) (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	oldEnabled := settings.GhostLanePluginEnabled
	settings.GhostLanePluginEnabled = enabled
	if err := a.store.UpdateSettings(settings); err != nil {
		return a.pluginErrorResult("plugin_toggle", oldEnabled, err)
	}

	opts := tunOptionsFromSettings(settings)
	a.tunMgr.SetZeltunOptions(opts)

	if oldEnabled != enabled && a.connected && isTunMode(a.activeMode) && opts.Engine == tun.EngineZeltun && a.tunMgr.IsRunning() {
		a.log("Ghost Lane plugin toggled (%v); switching active TUN backend...", enabled)
		if err := a.switchActiveTunBackendLocked(settings); err != nil {
			return a.pluginErrorResult("plugin_toggle", settings.GhostLanePluginEnabled, err)
		}
	}

	a.log("Ghost Lane plugin enabled=%v", enabled)
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled), nil
}

// UninstallGhostLanePlugin switches active Ghost Lane TUN to Wintun, deletes the SCM service, PnP root device, OEM INF, and files.
func (a *AppService) UninstallGhostLanePlugin() (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	if err := a.fallbackToWintunBeforeDriverChangeLocked("plugin_uninstall", "uninstalling", settings); err != nil {
		status := a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled)
		status.LastError = err.Error()
		return status, err
	}

	settings.GhostLanePluginEnabled = false
	_ = a.store.UpdateSettings(settings)
	a.tunMgr.SetZeltunOptions(tunOptionsFromSettings(settings))

	if err := plugins.UninstallGhostLaneDriver(func() { _ = tun.ResetGhostLaneIfReady() }); err != nil {
		a.log("Failed to uninstall Ghost Lane driver: %v", err)
		return a.pluginErrorResult("plugin_uninstall", settings.GhostLanePluginEnabled, err)
	}

	a.log("Ghost Lane split-tunnel driver completely uninstalled")
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled), nil
}

// DeleteGhostLanePluginFiles removes staged driver files when not installed.
func (a *AppService) DeleteGhostLanePluginFiles() (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	if err := plugins.DeleteGhostLaneDownloadedFiles(); err != nil {
		return a.pluginErrorResult("plugin_delete", settings.GhostLanePluginEnabled, err)
	}
	a.log("Deleted staged Ghost Lane driver files")
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled), nil
}

// RecoverGhostLanePlugin calls zeltun_recover_ghost_lane() while disconnected to clean up abandoned WFP sublayers.
func (a *AppService) RecoverGhostLanePlugin() (plugins.GhostLanePluginStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	if a.connected || a.tunMgr.IsRunning() {
		err := fmt.Errorf("disconnect VPN before recovering abandoned Ghost Lane session")
		status := a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled)
		status.LastError = err.Error()
		return status, err
	}

	if err := a.tunMgr.RecoverGhostLane(); err != nil {
		a.log("Ghost Lane recovery failed: %v", err)
		return a.pluginErrorResult("plugin_recover", settings.GhostLanePluginEnabled, err)
	}

	a.log("Abandoned Ghost Lane split-tunnel state recovered cleanly")
	return a.tunMgr.InspectGhostLanePlugin(settings.GhostLanePluginEnabled), nil
}

// RestartAsAdmin launches an elevated BYP instance via UAC and exits the current process.
func (a *AppService) RestartAsAdmin() error {
	if err := plugins.RelaunchAsAdmin(); err != nil {
		return err
	}
	a.Quit()
	return nil
}
