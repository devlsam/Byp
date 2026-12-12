package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"changeme/internal/core"
	"changeme/internal/storage"
	"changeme/internal/sysproxy"
	"changeme/internal/sysutil"
	"changeme/internal/telemetry"
	"changeme/internal/tun"
)

func isTunMode(mode string) bool {
	return mode == "tun" || mode == "upstream"
}

func normalizedUpstream(s storage.Settings) (string, int) {
	host := strings.TrimSpace(s.UpstreamHost)
	if host == "" {
		host = "127.0.0.1"
	}
	port := s.UpstreamPort
	if port <= 0 || port > 65535 {
		port = 10808
	}
	return host, port
}

// TestUpstreamProxy checks reachability and SOCKS5 readiness for an external upstream proxy target.
func (a *AppService) TestUpstreamProxy(host string, port int) tun.UpstreamTestResult {
	return tun.TestUpstreamProxy(host, port)
}

// resolveServerIPv4 resolves a server hostname or IP to an IPv4 string.
func resolveServerIPv4(host string) string {
	trimmed := strings.Trim(strings.TrimSpace(host), "[]")
	if trimmed == "" {
		return ""
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4.String()
		}
		return ip.String()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", trimmed)
	if err != nil {
		return ""
	}
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4.String()
		}
	}
	return ""
}

// resolveProfileChain resolves chained dialerProxy profiles from storage (cycle-safe, max depth 5)
// and returns the chain outbounds slice, resolved hop IPs for anti-loop DNS, and final egress server host.
func (a *AppService) resolveProfileChain(profile *storage.Profile) ([]map[string]any, map[string]string, string) {
	extraHostIPs := make(map[string]string)
	var chainOutbounds []map[string]any

	if profile == nil {
		return nil, extraHostIPs, ""
	}

	visited := map[string]bool{profile.ID: true}
	curChainID := profile.ChainProfileID
	for depth := 0; depth < 5 && curChainID != ""; depth++ {
		if visited[curChainID] {
			a.log("Warning: cycle detected in profile chain at %s", curChainID)
			break
		}
		visited[curChainID] = true
		hopProf := a.store.GetProfile(curChainID)
		if hopProf == nil {
			break
		}
		primary, _, _, err := core.ExtractPrimaryOutbound(hopProf.OutboundJSON)
		if err != nil || primary == nil {
			break
		}
		chainOutbounds = append(chainOutbounds, primary)
		if hopProf.Server != "" {
			if ip := resolveServerIPv4(hopProf.Server); ip != "" {
				extraHostIPs[hopProf.Server] = ip
			}
		}
		curChainID = hopProf.ChainProfileID
	}

	if _, allObs, _, err := core.ExtractPrimaryOutbound(profile.OutboundJSON); err == nil && len(allObs) > 1 {
		for _, ob := range allObs {
			if host, _ := core.ExtractOutboundEndpoint(ob); host != "" && host != profile.Server {
				if ip := resolveServerIPv4(host); ip != "" {
					extraHostIPs[host] = ip
				}
			}
		}
	}

	egressServer := core.ResolveEgressHost(profile.OutboundJSON, chainOutbounds, profile.Server)
	return chainOutbounds, extraHostIPs, egressServer
}

// buildProfileConfig generates the complete Xray configuration for a given profile and returns its resolved egress server.
func (a *AppService) buildProfileConfig(profile *storage.Profile, bindIP string) (string, string, error) {
	settings := a.store.GetSettings()
	var dnsServers []string
	if settings.PrimaryDNS != "" {
		dnsServers = append(dnsServers, settings.PrimaryDNS)
	}
	if settings.SecondaryDNS != "" {
		dnsServers = append(dnsServers, settings.SecondaryDNS)
	}

	chainOutbounds, extraHostIPs, egressServer := a.resolveProfileChain(profile)
	cfgJSON, err := core.MergeCompleteConfig(profile.OutboundJSON, core.ConfigMergerOptions{
		SocksPort:      settings.SocksPort,
		HttpPort:       settings.HttpPort,
		ApiPort:        xrayAPIPort,
		DnsServers:     dnsServers,
		BindIP:         bindIP,
		ServerDomain:   profile.Server,
		ServerIP:       resolveServerIPv4(profile.Server),
		ExtraHostIPs:   extraHostIPs,
		ChainOutbounds: chainOutbounds,
	})
	return cfgJSON, egressServer, err
}

func (a *AppService) emitDisconnectedStateLocked() {
	a.connected = false
	a.connGen++
	a.connectedAt = time.Time{}
	a.activeProfileID = ""
	a.activeProtocol = ""
	a.activeTunEngine = ""
	a.activeBackendSnapshot = ""

	if a.app != nil {
		a.app.Event.Emit("vpn:status", VpnStatusEvent{
			Connected:        false,
			ActiveProfileID:  "",
			ActiveMode:       a.activeMode,
			ActiveTunBackend: "",
		})
		a.app.Event.Emit("connection:ping", ConnectionPingEvent{Ping: -1, Host: ""})
		a.app.Event.Emit("traffic:update", core.TrafficStats{})
		a.app.Event.Emit("tun:stats", tun.ZeltunStats{})
	}
	a.scheduleTraySync()
}

// Connect connects to the designated profile or external upstream proxy using the specified mode ("tun", "upstream", "proxy", or "core").
func (a *AppService) Connect(profileID string, mode string) error {
	return a.connectWithFlags(profileID, mode, 0)
}

// ConnectWithGhostLaneRecovery connects in TUN/upstream mode passing ZELTUN_GHOST_LANE_RECOVER_ABANDONED.
func (a *AppService) ConnectWithGhostLaneRecovery(profileID string, mode string) error {
	return a.connectWithFlags(profileID, mode, tun.ZeltunGhostLaneRecoverAbandoned)
}

func (a *AppService) connectWithFlags(profileID string, mode string, ghostLaneFlags uint32) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	settings := a.store.GetSettings()
	if mode == "" {
		mode = settings.Mode
	}
	if mode == "" {
		mode = "proxy"
	}

	tunEngine := ""
	if isTunMode(mode) {
		tunEngine = tunOptionsFromSettings(settings).Engine
	}

	var (
		profile  *storage.Profile
		protocol = "upstream"
		err      error
	)

	if mode == "upstream" {
		err = a.connectUpstreamLocked(settings, tunEngine, ghostLaneFlags)
		if err != nil {
			a.onVPNFailed(mode, tunEngine, err)
			return err
		}
		profileID = ""
	} else {
		profile = a.store.GetProfile(profileID)
		if profile == nil {
			err = fmt.Errorf("profile not found: %s", profileID)
			a.onVPNFailed(mode, tunEngine, err)
			return err
		}
		protocol = profile.Protocol
		if err = a.connectXrayProfileLocked(profile, mode, ghostLaneFlags, settings); err != nil {
			a.onVPNFailed(mode, tunEngine, err)
			return err
		}
	}

	activeBackend := a.tunMgr.ActiveZeltunBackend()
	a.connected = true
	a.connGen++
	gen := a.connGen
	a.connectedAt = time.Now()
	a.activeProfileID = profileID
	a.activeMode = mode
	a.activeProtocol = protocol
	a.activeTunEngine = tunEngine
	a.activeBackendSnapshot = activeBackend

	a.onVPNConnected(mode, tunEngine, activeBackend, protocol, settings.SplitTunnelMode)

	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	if isTunMode(mode) {
		a.watchCtx, a.watchCancel = context.WithCancel(context.Background())
		go a.startNetworkWatcher(a.watchCtx, profileID)
	}

	if profileID != "" {
		settings.SelectedProfileID = profileID
	}
	settings.Mode = mode
	_ = a.store.UpdateSettings(settings)

	if a.app != nil {
		a.app.Event.Emit("vpn:status", VpnStatusEvent{
			Connected:        true,
			ActiveProfileID:  profileID,
			ActiveMode:       mode,
			ActiveTunBackend: activeBackend,
		})
	}
	a.scheduleTraySync()

	a.schedulePostConnectPing(gen, a.ctx)

	return nil
}

func (a *AppService) connectUpstreamLocked(settings storage.Settings, tunEngine string, ghostLaneFlags uint32) error {
	upHost, upPort := normalizedUpstream(settings)
	a.log("Checking upstream SOCKS5 proxy at %s:%d...", upHost, upPort)
	probe := tun.TestUpstreamProxy(upHost, upPort)
	if !probe.Reachable || !probe.SocksReady {
		a.log("Upstream proxy check failed (%s:%d): %s", upHost, upPort, probe.Message)
		return fmt.Errorf("upstream proxy %s:%d unreachable: %s", upHost, upPort, probe.Message)
	}
	a.log("Upstream SOCKS5 verified (%s:%d, %d ms). Activating TUN service...", probe.ResolvedIP, upPort, probe.LatencyMs)

	_ = sysproxy.ClearProxy()
	if err := a.tunMgr.Stop(); err != nil {
		a.log("Warning: failed to stop previous TUN session: %v", err)
		return err
	}
	_ = a.xrayMgr.Stop()

	opts := tunOptionsFromSettings(settings)
	a.tunMgr.SetZeltunOptions(opts)
	a.log("Activating Upstream TUN Mode [%s, MTU=%d -> %s:%d] with DNS (%s / %s)...",
		opts.Engine, opts.MTU, probe.ResolvedIP, upPort, settings.PrimaryDNS, settings.SecondaryDNS)
	splitApps := effectiveSplitDriverApps(settings)
	ghostLaneApps := effectiveSplitGhostLaneApps(settings)
	if err := a.tunMgr.StartWithUpstreamOptions("", probe.ResolvedIP, upPort, settings.SplitTunnelMode, splitApps, ghostLaneApps, settings.PrimaryDNS, settings.SecondaryDNS, ghostLaneFlags); err != nil {
		a.log("Failed to activate Upstream TUN mode: %v", err)
		return fmt.Errorf("upstream TUN mode failed (run as Administrator): %w", err)
	}
	a.log("Windows Upstream TUN Mode activated cleanly (backend=%s)", a.tunMgr.ActiveZeltunBackend())
	return nil
}

func (a *AppService) connectXrayProfileLocked(profile *storage.Profile, mode string, ghostLaneFlags uint32, settings storage.Settings) error {
	a.log("Generating Xray configuration for profile '%s' (%s)", profile.Name, profile.Protocol)

	var bindIP string
	if mode == "tun" {
		if adapterInfo, err := a.tunMgr.GetPhysicalAdapterInfo(); err == nil && adapterInfo.LanIP != nil && !adapterInfo.LanIP.IsUnspecified() {
			bindIP = adapterInfo.LanIP.String()
			a.log("Binding Xray outbounds to physical adapter IP: %s", bindIP)
		}
	}

	fullConfig, egressServer, err := a.buildProfileConfig(profile, bindIP)
	if err != nil {
		a.log("Configuration build error: %v", err)
		return fmt.Errorf("failed to build configuration: %w", err)
	}

	a.log("Starting embedded Xray instance via libxray...")
	if err := a.xrayMgr.Start(fullConfig); err != nil {
		a.log("Failed to start Xray: %v", err)
		return err
	}
	a.log("Xray core running on 127.0.0.1:%d (SOCKS) & 127.0.0.1:%d (HTTP)", settings.SocksPort, settings.HttpPort)

	switch mode {
	case "proxy":
		_ = a.tunMgr.Stop()
		a.log("Setting Windows System Proxy to 127.0.0.1:%d...", settings.HttpPort)
		if err := sysproxy.SetProxy(settings.HttpPort); err != nil {
			a.log("Warning: Failed to set system proxy: %v", err)
			_ = a.xrayMgr.Stop()
			return err
		}
		a.log("Windows System Proxy activated successfully")

	case "tun":
		_ = sysproxy.ClearProxy()
		opts := tunOptionsFromSettings(settings)
		a.tunMgr.SetZeltunOptions(opts)
		a.log("Activating Windows TUN Mode [%s, MTU=%d] with DNS (%s / %s)...", opts.Engine, opts.MTU, settings.PrimaryDNS, settings.SecondaryDNS)
		splitApps := effectiveSplitDriverApps(settings)
		ghostLaneApps := effectiveSplitGhostLaneApps(settings)
		if err := a.tunMgr.StartWithUpstreamOptions(egressServer, "127.0.0.1", settings.SocksPort, settings.SplitTunnelMode, splitApps, ghostLaneApps, settings.PrimaryDNS, settings.SecondaryDNS, ghostLaneFlags); err != nil {
			a.log("Failed to activate TUN mode: %v", err)
			_ = a.xrayMgr.Stop()
			return fmt.Errorf("TUN mode failed (run as Administrator): %w", err)
		}
		a.log("Windows TUN Mode activated successfully (backend=%s)", a.tunMgr.ActiveZeltunBackend())

	case "core":
		_ = sysproxy.ClearProxy()
		_ = a.tunMgr.Stop()
		a.log("Core Only mode active: SOCKS5 127.0.0.1:%d, HTTP 127.0.0.1:%d", settings.SocksPort, settings.HttpPort)
	}
	return nil
}

func (a *AppService) schedulePostConnectPing(gen uint64, appCtx context.Context) {
	if appCtx == nil {
		appCtx = context.Background()
	}
	go func() {
		timer := time.NewTimer(450 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-appCtx.Done():
			return
		case <-timer.C:
		}

		a.mu.RLock()
		stillSame := a.connected && a.connGen == gen
		a.mu.RUnlock()
		if !stillSame {
			return
		}

		ev, err := a.PingConnection()
		if err != nil || ev.Ping <= 0 {
			return
		}
		a.log("Live connection latency (%s): %d ms", ev.Host, ev.Ping)
	}()
}

// Disconnect stops active proxy/TUN routing and terminates the embedded core engine.
func (a *AppService) Disconnect() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.connected && !a.xrayMgr.IsRunning() && !a.tunMgr.IsRunning() {
		return nil
	}

	wasConnected := a.connected
	prevMode := a.activeMode
	prevEngine := a.activeTunEngine
	prevBackend := a.activeBackendSnapshot
	prevConnectedAt := a.connectedAt

	a.log("Disconnecting...")

	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}

	_ = sysproxy.ClearProxy()
	tunErr := a.tunMgr.Stop()
	if tunErr != nil {
		a.log("Warning during TUN stop: %v", tunErr)
	}

	if a.tunMgr.IsRunning() {
		a.connected = true
		if a.app != nil {
			a.app.Event.Emit("vpn:status", VpnStatusEvent{
				Connected:        true,
				ActiveProfileID:  a.activeProfileID,
				ActiveMode:       a.activeMode,
				ActiveTunBackend: a.tunMgr.ActiveZeltunBackend(),
			})
		}
		a.scheduleTraySync()
		errToReport := tunErr
		if errToReport == nil {
			errToReport = fmt.Errorf("tunnel remained active after stop")
		}
		a.onAppError("vpn", "disconnect", errToReport, telemetry.ErrorContext{
			Mode:       prevMode,
			TunEngine:  prevEngine,
			TunBackend: prevBackend,
		})
		return errToReport
	}

	_ = a.xrayMgr.Stop()

	a.emitDisconnectedStateLocked()
	a.log("Disconnected successfully")

	if wasConnected {
		dur := 0
		if !prevConnectedAt.IsZero() {
			dur = int(time.Since(prevConnectedAt).Seconds())
		}
		a.onVPNDisconnected(prevMode, prevEngine, prevBackend, dur)
	}

	sysutil.TrimGoMemory()
	return tunErr
}

// ResetNetwork clears Windows system proxy settings, flushes virtual TUN routes, and stops core engines.
func (a *AppService) ResetNetwork() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.log("Resetting network: clearing system proxy and routing table...")

	wasConnected := a.connected
	prevMode := a.activeMode
	prevEngine := a.activeTunEngine
	prevBackend := a.activeBackendSnapshot
	prevConnectedAt := a.connectedAt

	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}

	_ = sysproxy.ClearProxy()
	tunErr := a.tunMgr.Stop()
	_ = a.tunMgr.CleanupStaleRoutes()
	_ = a.xrayMgr.Stop()

	a.emitDisconnectedStateLocked()

	if wasConnected {
		dur := 0
		if !prevConnectedAt.IsZero() {
			dur = int(time.Since(prevConnectedAt).Seconds())
		}
		a.onVPNDisconnected(prevMode, prevEngine, prevBackend, dur)
	}
	if tunErr != nil {
		a.onAppError("vpn", "reset_network", tunErr, telemetry.ErrorContext{
			Mode: prevMode,
		})
	}
	a.log("Network settings reset to clean direct connection")
	return tunErr
}

// ConnectDefault connects using the selected profile or the first available profile in storage.
func (a *AppService) ConnectDefault() error {
	a.mu.Lock()
	if a.connected {
		a.mu.Unlock()
		return nil
	}
	settings := a.store.GetSettings()
	targetID := settings.SelectedProfileID
	if targetID == "" {
		profiles := a.store.GetProfiles()
		if len(profiles) > 0 {
			targetID = profiles[0].ID
		}
	}
	a.mu.Unlock()

	mode := settings.Mode
	if mode == "" {
		mode = "tun"
	}
	if mode != "upstream" && targetID == "" {
		return fmt.Errorf("no profile available to connect")
	}
	return a.Connect(targetID, mode)
}
