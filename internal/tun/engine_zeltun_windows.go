package tun

import (
	"fmt"
	"slices"

	"changeme/internal/plugins"
)

func applyZeltunBypassIPs(z *zeltunBridge, serverIPs []string) error {
	if err := z.ClearBypassIPs(); err != nil {
		return err
	}
	for _, ip := range serverIPs {
		if err := z.AddBypassIP(ip); err != nil {
			return err
		}
	}
	return nil
}

func (t *TunManager) tryHotReconfigureZeltunLocked(
	activeBackend string,
	serverIPs []string,
	opts ZeltunOptions,
	splitMode string,
	splitApps []string,
	ghostLaneApps []string,
	dnsPrimary, dnsSecondary string,
) (bool, error) {
	z, err := getZeltunBridge()
	if err != nil {
		return false, nil
	}
	backendMatches := (!opts.UseGhostLane && activeBackend == ZeltunBackendWintun) ||
		(opts.UseGhostLane && activeBackend == ZeltunBackendGhostLane)
	if !backendMatches {
		return false, nil
	}

	if err := applyZeltunBypassIPs(z, serverIPs); err != nil {
		return true, err
	}
	if err := z.SetDNS(dnsPrimary, dnsSecondary, opts.EnableNrpt); err != nil {
		return true, err
	}
	if err := z.SetOptions(opts); err != nil {
		return true, err
	}
	if activeBackend == ZeltunBackendGhostLane {
		if err := z.SetSplitRulesEx(splitMode, splitApps, ghostLaneApps, true, true); err != nil {
			return true, err
		}
	} else {
		effMode, effApps := effectiveWintunRules(splitMode, splitApps, ghostLaneApps)
		if err := z.SetSplitRulesEx(effMode, effApps, nil, false, false); err != nil {
			return true, err
		}
	}

	t.stateMu.Lock()
	t.splitMode = splitMode
	t.splitApps = slices.Clone(splitApps)
	t.ghostLaneApps = slices.Clone(ghostLaneApps)
	t.stateMu.Unlock()
	return true, nil
}

func startZeltunWintunBackend(z *zeltunBridge, socksTarget string, ifIdx uint32, opts ZeltunOptions, splitMode string, splitApps, ghostLaneApps []string) (string, error) {
	effMode, effApps := effectiveWintunRules(splitMode, splitApps, ghostLaneApps)
	if err := z.SetSplitRulesEx(effMode, effApps, nil, false, false); err != nil {
		return "", err
	}
	if err := z.Start(socksTarget, ifIdx, opts.RingMB); err != nil {
		return "", err
	}
	return ZeltunBackendWintun, nil
}

func startZeltunGhostLaneBackend(z *zeltunBridge, socksTarget string, ifIdx uint32, opts ZeltunOptions, splitMode string, splitApps, ghostLaneApps []string, flags uint32) error {
	if z.SupportsSplitRulesEx() {
		ghostForStart := ghostLaneApps
		if zeltunSplitModeByte(splitMode) == ZeltunModeInclude {
			ghostForStart = nil
		}
		if err := z.SetSplitRulesEx(splitMode, splitApps, ghostForStart, true, false); err != nil {
			return err
		}
		return z.StartGhostLaneArmed(socksTarget, ifIdx, opts.RingMB, flags)
	}
	if len(deduplicateTrimmedApps(ghostLaneApps)) > 0 && zeltunSplitModeByte(splitMode) != ZeltunModeInclude {
		return z.StartGhostLane(socksTarget, ifIdx, opts.RingMB, "blacklist", ghostLaneApps, flags)
	}
	return z.StartGhostLane(socksTarget, ifIdx, opts.RingMB, splitMode, splitApps, flags)
}

func (t *TunManager) startZeltunLocked(
	adapterInfo PhysicalAdapterInfo,
	socksTarget string,
	serverIPs []string,
	opts ZeltunOptions,
	splitMode string,
	splitApps []string,
	ghostLaneApps []string,
	dnsPrimary, dnsSecondary string,
	ghostLaneFlags uint32,
) error {
	z, err := getZeltunBridge()
	if err != nil {
		return err
	}
	if err := applyZeltunBypassIPs(z, serverIPs); err != nil {
		return err
	}
	lanStr := ""
	if adapterInfo.LanIP != nil {
		lanStr = adapterInfo.LanIP.String()
	}
	if err := z.UpdatePhysicalIf(adapterInfo.InterfaceIndex, adapterInfo.Gateway, lanStr); err != nil {
		return err
	}
	if err := z.ConfigureAdapter(TunInterfaceName, TunIP, TunGateway, opts.MTU); err != nil {
		return err
	}
	if err := z.SetDNS(dnsPrimary, dnsSecondary, opts.EnableNrpt); err != nil {
		return err
	}
	if err := z.SetOptions(opts); err != nil {
		return err
	}

	var chosenBackend string
	ifIdx := uint32(adapterInfo.InterfaceIndex)

	if ghostLaneFlags&ZeltunGhostLaneRecoverAbandoned != 0 {
		if err := startZeltunGhostLaneBackend(z, socksTarget, ifIdx, opts, splitMode, splitApps, ghostLaneApps, ghostLaneFlags); err != nil {
			return err
		}
		chosenBackend = ZeltunBackendGhostLane
	} else if opts.UseGhostLane && z.SupportsGhostLane() {
		code, lastErr, probeErr := z.GhostLaneAvailable()
		if code == 0 {
			if wakeErr := plugins.EnsureGhostLaneDriverLoaded(WaitGhostLaneDriverReady); wakeErr == nil {
				code, lastErr, probeErr = z.GhostLaneAvailable()
			}
		}
		switch code {
		case 1:
			if err := startZeltunGhostLaneBackend(z, socksTarget, ifIdx, opts, splitMode, splitApps, ghostLaneApps, ghostLaneFlags|ZeltunGhostLaneRecoverAbandoned); err != nil {
				return err
			}
			chosenBackend = ZeltunBackendGhostLane
		case 0:
			chosenBackend, err = startZeltunWintunBackend(z, socksTarget, ifIdx, opts, splitMode, splitApps, ghostLaneApps)
			if err != nil {
				return err
			}
		default:
			if probeErr != nil {
				return probeErr
			}
			return fmt.Errorf("zeltun_ghost_lane_available failed: %s", lastErr)
		}
	} else {
		chosenBackend, err = startZeltunWintunBackend(z, socksTarget, ifIdx, opts, splitMode, splitApps, ghostLaneApps)
		if err != nil {
			return err
		}
	}

	t.stateMu.Lock()
	t.activeGateway = adapterInfo.Gateway
	t.physicalLanIP = adapterInfo.LanIP
	t.physicalIfIndex = adapterInfo.InterfaceIndex
	t.splitMode = splitMode
	t.splitApps = slices.Clone(splitApps)
	t.ghostLaneApps = slices.Clone(ghostLaneApps)
	t.activeEngine = EngineZeltun
	t.activeZeltunBackend = chosenBackend
	t.activeUpstreamTarget = socksTarget
	t.running = true
	t.stateMu.Unlock()
	return nil
}

func (t *TunManager) stopZeltunLocked(wasGhostLane bool) error {
	z, err := getZeltunBridge()
	if err != nil {
		return fmt.Errorf("failed to resolve zeltun bridge for stop: %w", err)
	}
	stopErr := z.Stop()
	if stopErr != nil {
		st, statsErr := z.GetStatsEx()
		if statsErr != nil {
			return fmt.Errorf("%w (running state uncertain: %v)", stopErr, statsErr)
		}
		if st.IsRunning != 0 {
			return stopErr
		}
		// Zeltun reports not running despite cleanup error: clear local state and surface error.
		if wasGhostLane {
			_ = z.RecoverGhostLane()
		}
		t.clearActiveStateLocked()
		return stopErr
	}
	t.clearActiveStateLocked()
	return nil
}

// PollZeltunLogs drains buffered log lines emitted by the native Zeltun core.
func (t *TunManager) PollZeltunLogs() []string {
	t.stateMu.RLock()
	isZeltun := t.activeEngine == EngineZeltun
	t.stateMu.RUnlock()
	if !isZeltun {
		return nil
	}
	z, err := getZeltunBridge()
	if err != nil {
		return nil
	}
	var out []string
	for range 32 {
		_, msg, ok := z.PollLog()
		if !ok {
			break
		}
		out = append(out, msg)
	}
	return out
}

// GetZeltunStats retrieves extended telemetry from the native Zeltun core.
func (t *TunManager) GetZeltunStats() (ZeltunStats, bool) {
	t.stateMu.RLock()
	runningZeltun := t.running && t.activeEngine == EngineZeltun
	t.stateMu.RUnlock()
	if !runningZeltun {
		return ZeltunStats{}, false
	}
	z, err := getZeltunBridge()
	if err != nil {
		return ZeltunStats{}, false
	}
	st, err := z.GetStatsEx()
	if err != nil {
		return ZeltunStats{}, false
	}
	return st, true
}

