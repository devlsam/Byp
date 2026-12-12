package main

import (
	"fmt"
	"slices"

	"changeme/internal/core"
	"changeme/internal/storage"
	"changeme/internal/telemetry"
	"changeme/internal/tun"
)

// GetSettings returns the current app settings.
func (a *AppService) GetSettings() storage.Settings {
	return a.store.GetSettings()
}

// tunOptionsFromSettings maps persisted storage.Settings into typed tun.ZeltunOptions.
func tunOptionsFromSettings(s storage.Settings) tun.ZeltunOptions {
	engine := s.TunEngine
	if engine != tun.EngineTun2Socks && engine != tun.EngineZeltun {
		engine = tun.EngineZeltun
	}
	return tun.ZeltunOptions{
		Engine:         engine,
		MTU:            s.TunMTU,
		BlockQuic:      s.ZeltunBlockQuic,
		MssClamp:       s.ZeltunMssClamp,
		TcpMss:         s.ZeltunTcpMss,
		SniSniff:       s.ZeltunSniSniff,
		BypassLan:      s.ZeltunBypassLan,
		GamingQos:      s.ZeltunGamingQos,
		CleanDns:       s.ZeltunCleanDns,
		StrictAntiLeak: s.ZeltunStrictLeak,
		EnableNrpt:     s.ZeltunEnableNrpt,
		BlockIpv6:      s.ZeltunBlockIpv6,
		UdpTimeoutSec:  s.ZeltunUdpTimeoutSec,
		RingMB:         s.ZeltunRingMB,
		UseGhostLane:   s.GhostLanePluginEnabled,
	}.Normalize()
}

// effectiveSplitDriverApps resolves the active driver rule list while preserving
// explicit empty lists managed by the visual flow router (e.g. whitelist with 0 VPN apps).
func effectiveSplitDriverApps(s storage.Settings) []string {
	if s.SplitTunnelMode == "all" {
		return nil
	}
	if len(s.SplitDriverApps) > 0 {
		return s.SplitDriverApps
	}
	if s.SplitAppRoutes != "" || s.SplitSystemGateway != "" {
		return nil
	}
	return s.SplitTunnelApps
}

// effectiveSplitGhostLaneApps resolves active Ghost Lane kernel direct paths.
func effectiveSplitGhostLaneApps(s storage.Settings) []string {
	if s.SplitTunnelMode == "whitelist" {
		return nil
	}
	return s.SplitGhostLaneApps
}

// GetTunStats returns live extended statistics from the active native Zeltun TUN core.
func (a *AppService) GetTunStats() tun.ZeltunStats {
	st, ok := a.tunMgr.GetZeltunStats()
	if !ok {
		return tun.ZeltunStats{}
	}
	return st
}

// SaveSettings updates app settings and synchronizes autostart, DNS, Zeltun options, and split rules.
func (a *AppService) SaveSettings(settings storage.Settings) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings.TunConfigured = true
	settings.TunConfigVersion = 2
	settings.AutoCheckUpdatesConfigured = true
	settings.AutoCheckUpdateHours = storage.NormalizeUpdateCheckHours(settings.AutoCheckUpdateHours)
	settings.WindowExpanded = a.windowExpanded
	settings.WindowExpandedConfigured = true
	oldSettings := a.store.GetSettings()
	upHost, upPort := normalizedUpstream(settings)
	settings.UpstreamHost = upHost
	settings.UpstreamPort = upPort

	upstreamChanged := oldSettings.UpstreamHost != settings.UpstreamHost || oldSettings.UpstreamPort != settings.UpstreamPort
	if a.connected && a.activeMode == "upstream" && upstreamChanged {
		probe := tun.TestUpstreamProxy(upHost, upPort)
		if !probe.Reachable || !probe.SocksReady {
			err := fmt.Errorf("upstream proxy %s:%d check failed: %s", upHost, upPort, probe.Message)
			a.onAppError("settings", "settings_save", err, telemetry.ErrorContext{Mode: a.activeMode, Component: "settings"})
			return err
		}
	}

	if err := a.store.UpdateSettings(settings); err != nil {
		a.onAppError("settings", "settings_save", err, telemetry.ErrorContext{Component: "settings"})
		return err
	}

	if oldSettings.AnalyticsEnabled != settings.AnalyticsEnabled && a.telemetry != nil {
		a.telemetry.SetAnalyticsEnabled(settings.AnalyticsEnabled)
	}

	opts := tunOptionsFromSettings(settings)
	if tunOptionsFromSettings(oldSettings) != opts {
		a.tunMgr.SetZeltunOptions(opts)
	}

	driverApps := effectiveSplitDriverApps(settings)
	oldDriverApps := effectiveSplitDriverApps(oldSettings)
	ghostLaneApps := effectiveSplitGhostLaneApps(settings)
	oldGhostLaneApps := effectiveSplitGhostLaneApps(oldSettings)
	tunStructuralChange := oldSettings.TunEngine != settings.TunEngine ||
		oldSettings.TunMTU != settings.TunMTU ||
		oldSettings.ZeltunRingMB != settings.ZeltunRingMB ||
		oldSettings.GhostLanePluginEnabled != settings.GhostLanePluginEnabled ||
		(a.activeMode == "upstream" && upstreamChanged)

	// Apply live split rules immediately when not about to perform a full TUN restart below.
	if !(a.connected && isTunMode(a.activeMode) && tunStructuralChange && a.tunMgr.IsRunning()) {
		if oldSettings.SplitTunnelMode != settings.SplitTunnelMode ||
			!slices.Equal(oldDriverApps, driverApps) ||
			!slices.Equal(oldGhostLaneApps, ghostLaneApps) {
			if err := a.tunMgr.UpdateSplitConfig(settings.SplitTunnelMode, driverApps, ghostLaneApps); err != nil {
				a.onAppError("settings", "settings_save", err, telemetry.ErrorContext{Mode: a.activeMode, TunEngine: opts.Engine, Component: "settings"})
				_ = a.store.UpdateSettings(oldSettings)
				return err
			}
		}
	}

	dnsChanged := oldSettings.PrimaryDNS != settings.PrimaryDNS ||
		oldSettings.SecondaryDNS != settings.SecondaryDNS ||
		oldSettings.ZeltunEnableNrpt != settings.ZeltunEnableNrpt
	if dnsChanged {
		a.tunMgr.UpdateDNS(settings.PrimaryDNS, settings.SecondaryDNS)
	}

	// Reload TUN adapter seamlessly (Stop -> Start while keeping SOCKS5 listener alive) if engine, MTU, ring buffer, plugin state, or upstream changed.
	if a.connected && isTunMode(a.activeMode) && tunStructuralChange && a.tunMgr.IsRunning() {
		a.log("TUN structural settings changed (%s, MTU=%d, GhostLaneEnabled=%v); reloading TUN adapter...", opts.Engine, opts.MTU, settings.GhostLanePluginEnabled)
		if err := a.switchActiveTunBackendLocked(settings); err != nil {
			a.onAppError("settings", "settings_save", err, telemetry.ErrorContext{Mode: a.activeMode, TunEngine: opts.Engine, Component: "settings"})
			return err
		}
	}

	if oldSettings.AutoStart != settings.AutoStart && a.app != nil && a.app.Autostart != nil {
		if settings.AutoStart {
			_ = a.app.Autostart.Enable()
		} else {
			_ = a.app.Autostart.Disable()
		}
	}

	if oldSettings.AutoCheckUpdates != settings.AutoCheckUpdates ||
		oldSettings.AutoCheckUpdateHours != settings.AutoCheckUpdateHours {
		a.syncPeriodicUpdateChecker(settings.AutoCheckUpdates, settings.AutoCheckUpdateHours)
	}

	a.log("Settings updated (Engine=%s, GhostLanePlugin=%v, AutoStart=%v, AutoCheckUpdates=%v/%dh, DNS=%s)", opts.Engine, settings.GhostLanePluginEnabled, settings.AutoStart, settings.AutoCheckUpdates, settings.AutoCheckUpdateHours, settings.PrimaryDNS)
	return nil
}

// SetAutoStart configures whether the client starts on Windows boot.
func (a *AppService) SetAutoStart(enable bool) error {
	settings := a.store.GetSettings()
	settings.AutoStart = enable
	return a.SaveSettings(settings)
}

// GetConfigJSON returns the formatted Xray JSON configuration for inspection.
func (a *AppService) GetConfigJSON(profileID string) (string, error) {
	profile := a.store.GetProfile(profileID)
	if profile == nil {
		return "", fmt.Errorf("profile not found: %s", profileID)
	}

	settings := a.store.GetSettings()
	return core.MergeCompleteConfig(profile.OutboundJSON, core.ConfigMergerOptions{
		SocksPort: settings.SocksPort,
		HttpPort:  settings.HttpPort,
		ApiPort:   xrayAPIPort,
	})
}

// GetRunningApps lists active user-facing applications for Split Tunneling selection.
func (a *AppService) GetRunningApps() ([]tun.ProcessAppInfo, error) {
	return tun.GetRunningProcesses()
}

// ResolveAppExecutable resolves a bare exe name (e.g. "Discord.exe") to its full installed path.
func (a *AppService) ResolveAppExecutable(nameOrPath string) string {
	return tun.ResolveAppExecutablePath(nameOrPath)
}

// SelectAppExecutable opens a native Windows file dialog to choose an application executable.
func (a *AppService) SelectAppExecutable() (string, error) {
	if a.app == nil || a.app.Dialog == nil {
		return "", fmt.Errorf("dialog manager not available")
	}
	dialog := a.app.Dialog.OpenFile()
	dialog.SetTitle("Select Application Executable (.exe)")
	dialog.AddFilter("Applications (*.exe)", "*.exe")
	return dialog.PromptForSingleSelection()
}

// SaveSplitTunnelConfig saves split tunneling mode and per-app routing rules.
func (a *AppService) SaveSplitTunnelConfig(mode string, apps []string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	oldSettings := settings
	settings.SplitTunnelMode = mode
	settings.SplitDriverApps = apps
	if len(settings.SplitTunnelApps) == 0 && len(apps) > 0 {
		settings.SplitTunnelApps = apps
	}
	if err := a.tunMgr.UpdateSplitConfig(mode, apps, effectiveSplitGhostLaneApps(settings)); err != nil {
		return err
	}
	if err := a.store.UpdateSettings(settings); err != nil {
		_ = a.tunMgr.UpdateSplitConfig(oldSettings.SplitTunnelMode, effectiveSplitDriverApps(oldSettings), effectiveSplitGhostLaneApps(oldSettings))
		return err
	}

	a.log("Split Tunneling updated: mode=%s, %d active app(s) configured", mode, len(apps))
	return nil
}
