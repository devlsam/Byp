package tun

import (
	"fmt"
	"log"
	"net"
	"slices"
	"sync"
)

// TunManager coordinates Windows TUN lifecycle across Zeltun (Wintun / Ghost Lane) and legacy tun2socks.
// Lock hierarchy: opMu (lifecycle & config mutations) -> stateMu (fast state reads/commits).
type TunManager struct {
	opMu    sync.Mutex
	stateMu sync.RWMutex

	running              bool
	activeEngine         string
	activeZeltunBackend  string
	activeUpstreamTarget string
	addedRoutes          []string
	activeGateway        string
	physicalLanIP        net.IP
	physicalIfIndex      int
	splitMode            string
	splitApps            []string
	ghostLaneApps        []string
	zeltunOpts           ZeltunOptions
}

func NewTunManager() *TunManager {
	return &TunManager{
		addedRoutes:   []string{},
		splitMode:     "all",
		splitApps:     []string{},
		ghostLaneApps: []string{},
		zeltunOpts:    DefaultZeltunOptions(),
	}
}

func (t *TunManager) IsRunning() bool {
	t.stateMu.RLock()
	defer t.stateMu.RUnlock()
	return t.running
}

// ActiveZeltunBackend returns the currently active Zeltun TUN backend ("wintun", "ghost_lane", or "").
func (t *TunManager) ActiveZeltunBackend() string {
	t.stateMu.RLock()
	defer t.stateMu.RUnlock()
	if !t.running || t.activeEngine != EngineZeltun {
		return ZeltunBackendNone
	}
	return t.activeZeltunBackend
}

func (t *TunManager) clearActiveStateLocked() {
	t.stateMu.Lock()
	t.activeEngine = ""
	t.activeZeltunBackend = ""
	t.activeUpstreamTarget = ""
	t.running = false
	t.stateMu.Unlock()
}

// GetPhysicalAdapterInfo retrieves the physical default gateway, LAN IP, and interface index.
func (t *TunManager) GetPhysicalAdapterInfo() (PhysicalAdapterInfo, error) {
	return t.getPhysicalAdapterInfo()
}

// SetZeltunOptions stores TUN engine options and applies live updates when Zeltun is active.
func (t *TunManager) SetZeltunOptions(opts ZeltunOptions) {
	opts = opts.Normalize()

	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.Lock()
	t.zeltunOpts = opts
	runningZeltun := t.running && t.activeEngine == EngineZeltun
	t.stateMu.Unlock()

	if runningZeltun {
		if z, err := getZeltunBridge(); err == nil {
			if setErr := z.SetOptions(opts); setErr != nil {
				log.Printf("[TUN] Live SetOptions failed: %v", setErr)
			}
		}
	}
}

// UpdateDNS applies Primary/Secondary DNS resolvers dynamically to the running TUN core.
func (t *TunManager) UpdateDNS(primary, secondary string) {
	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	runningZeltun := t.running && t.activeEngine == EngineZeltun
	nrpt := t.zeltunOpts.EnableNrpt
	t.stateMu.RUnlock()

	if runningZeltun {
		if z, err := getZeltunBridge(); err == nil {
			if setErr := z.SetDNS(primary, secondary, nrpt); setErr != nil {
				log.Printf("[TUN] Live SetDNS failed: %v", setErr)
			}
		}
	}
}

// UpdateSplitConfig updates split tunneling rules dynamically and returns any native validation/apply error.
func (t *TunManager) UpdateSplitConfig(mode string, apps []string, ghostLaneApps []string) error {
	appsCopy := slices.Clone(apps)
	ghostCopy := slices.Clone(ghostLaneApps)

	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	running := t.running
	engine := t.activeEngine
	backend := t.activeZeltunBackend
	lanIP := t.physicalLanIP
	ifIdx := t.physicalIfIndex
	t.stateMu.RUnlock()

	if running && engine == EngineZeltun {
		z, err := getZeltunBridge()
		if err != nil {
			return err
		}
		if backend == ZeltunBackendGhostLane {
			if err := z.SetSplitRulesEx(mode, appsCopy, ghostCopy, true, true); err != nil {
				return err
			}
		} else {
			effMode, effApps := effectiveWintunRules(mode, appsCopy, ghostCopy)
			if err := z.SetSplitRulesEx(effMode, effApps, nil, false, false); err != nil {
				return err
			}
		}
	}

	t.stateMu.Lock()
	t.splitMode = mode
	t.splitApps = appsCopy
	t.ghostLaneApps = ghostCopy
	t.stateMu.Unlock()

	if running && engine != EngineZeltun {
		effMode, effApps := effectiveWintunRules(mode, appsCopy, ghostCopy)
		ClearPortCache()
		SetGlobalSplitConfig(effMode, effApps, lanIP, ifIdx)
	}
	return nil
}

// UpdatePhysicalAdapter updates routing and binding when the physical interface changes.
func (t *TunManager) UpdatePhysicalAdapter(newGateway string, newLanIP net.IP, newIfIndex int) {
	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	running := t.running
	engine := t.activeEngine
	routes := slices.Clone(t.addedRoutes)
	splitMode := t.splitMode
	splitApps := slices.Clone(t.splitApps)
	ghostLaneApps := slices.Clone(t.ghostLaneApps)
	t.stateMu.RUnlock()

	if !running {
		return
	}

	if engine == EngineZeltun {
		t.stateMu.Lock()
		t.activeGateway = newGateway
		t.physicalLanIP = newLanIP
		t.physicalIfIndex = newIfIndex
		t.stateMu.Unlock()

		if z, err := getZeltunBridge(); err == nil {
			lanStr := ""
			if newLanIP != nil {
				lanStr = newLanIP.String()
			}
			if uErr := z.UpdatePhysicalIf(newIfIndex, newGateway, lanStr); uErr != nil {
				log.Printf("[TUN] UpdatePhysicalIf failed: %v", uErr)
			}
		}
		return
	}

	for _, sIP := range routes {
		_ = silentCommand("route", "delete", sIP).Run()
	}

	t.stateMu.Lock()
	t.activeGateway = newGateway
	t.physicalLanIP = newLanIP
	t.physicalIfIndex = newIfIndex
	t.stateMu.Unlock()

	for _, sIP := range routes {
		_ = silentCommand("route", "add", sIP, "mask", "255.255.255.255", newGateway, "metric", "1").Run()
	}

	effMode, effApps := effectiveWintunRules(splitMode, splitApps, ghostLaneApps)
	SetGlobalSplitConfig(effMode, effApps, newLanIP, newIfIndex)
	ClearPortCache()
}

// StartWithUpstream activates the TUN interface targeting any configured SOCKS5 host:port.
func (t *TunManager) StartWithUpstream(serverHost, socksHost string, socksPort int, splitMode string, splitApps, ghostLaneApps []string, dnsPrimary, dnsSecondary string) error {
	return t.StartWithUpstreamOptions(serverHost, socksHost, socksPort, splitMode, splitApps, ghostLaneApps, dnsPrimary, dnsSecondary, 0)
}

// StartWithUpstreamOptions activates the TUN interface with optional Ghost Lane startup flags.
func (t *TunManager) StartWithUpstreamOptions(serverHost, socksHost string, socksPort int, splitMode string, splitApps, ghostLaneApps []string, dnsPrimary, dnsSecondary string, ghostLaneFlags uint32) error {
	appsCopy := slices.Clone(splitApps)
	ghostCopy := slices.Clone(ghostLaneApps)

	resolvedSocksIP, socksTarget, socksIsPublic, err := ResolveUpstreamTarget(socksHost, socksPort)
	if err != nil {
		return err
	}

	if err := t.EnsureWintunDLL(); err != nil {
		return err
	}

	serverIPs := resolveServerIPs(serverHost)
	if socksIsPublic {
		serverIPs = appendUniqueString(serverIPs, resolvedSocksIP)
	}

	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	opts := t.zeltunOpts.Normalize()
	wasRunning := t.running
	activeEngine := t.activeEngine
	activeBackend := t.activeZeltunBackend
	activeTarget := t.activeUpstreamTarget
	t.stateMu.RUnlock()

	if wasRunning {
		if activeEngine == EngineZeltun && opts.Engine == EngineZeltun && activeTarget == socksTarget && ghostLaneFlags == 0 {
			if ok, err := t.tryHotReconfigureZeltunLocked(activeBackend, serverIPs, opts, splitMode, appsCopy, ghostCopy, dnsPrimary, dnsSecondary); ok {
				return err
			}
		}
		if err := t.stopLocked(); err != nil {
			return err
		}
	}

	adapterInfo, err := t.getPhysicalAdapterInfo()
	if err != nil {
		return fmt.Errorf("cannot activate TUN mode: physical network gateway not detected: %w", err)
	}
	if adapterInfo.Gateway == "" {
		return fmt.Errorf("cannot activate TUN mode: physical network gateway is empty")
	}

	if opts.Engine == EngineZeltun {
		if adapterInfo.InterfaceIndex <= 0 {
			return fmt.Errorf("cannot activate Zeltun TUN: failed to resolve physical interface index")
		}
		return t.startZeltunLocked(adapterInfo, socksTarget, serverIPs, opts, splitMode, appsCopy, ghostCopy, dnsPrimary, dnsSecondary, ghostLaneFlags)
	}

	effMode, effApps := effectiveWintunRules(splitMode, appsCopy, ghostCopy)
	if err := t.startTun2SocksLocked(adapterInfo, socksTarget, serverIPs, opts, effMode, effApps, dnsPrimary, dnsSecondary); err != nil {
		return err
	}
	t.stateMu.Lock()
	t.splitMode = splitMode
	t.splitApps = appsCopy
	t.ghostLaneApps = ghostCopy
	t.stateMu.Unlock()
	return nil
}

// Stop deactivates TUN mode, clears routing table entries, and stops the active TUN engine.
func (t *TunManager) Stop() error {
	t.opMu.Lock()
	defer t.opMu.Unlock()
	return t.stopLocked()
}

func (t *TunManager) stopLocked() error {
	t.stateMu.RLock()
	running := t.running
	engine := t.activeEngine
	backend := t.activeZeltunBackend
	routes := slices.Clone(t.addedRoutes)
	t.stateMu.RUnlock()

	if !running {
		return nil
	}

	if engine == EngineZeltun {
		return t.stopZeltunLocked(backend == ZeltunBackendGhostLane)
	}
	return t.stopTun2SocksLocked(routes)
}

// CleanupStaleRoutes cleans up any orphaned TUN routes from previous abrupt shutdowns or crashes.
func (t *TunManager) CleanupStaleRoutes() error {
	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	running := t.running
	t.stateMu.RUnlock()
	if running {
		return fmt.Errorf("cannot clean up stale routes while TUN is active")
	}

	if z, err := getZeltunBridge(); err == nil {
		z.CleanupStale(TunInterfaceName, TunGateway)
		if z.SupportsGhostLane() {
			if code, _, _ := z.GhostLaneAvailable(); code == 1 {
				_ = z.RecoverGhostLane()
			}
		}
	}
	deleteLegacyTunRoutes()
	return nil
}

