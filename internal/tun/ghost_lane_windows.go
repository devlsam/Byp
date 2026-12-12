package tun

import (
	"fmt"
	"runtime"
	"time"

	"changeme/internal/plugins"
)

// WaitGhostLaneDriverReady polls zeltun_ghost_lane_available() until the kernel device becomes responsive or timeout expires.
func WaitGhostLaneDriverReady(timeout time.Duration) {
	z, err := getZeltunBridge()
	if err != nil || !z.SupportsGhostLane() {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if code, _, _ := z.GhostLaneAvailable(); code == 1 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ResetGhostLaneIfReady calls zeltun_recover_ghost_lane() if the Ghost Lane kernel device is currently available.
func ResetGhostLaneIfReady() bool {
	z, err := getZeltunBridge()
	if err != nil || !z.SupportsGhostLane() {
		return false
	}
	if code, _, _ := z.GhostLaneAvailable(); code != 1 {
		return false
	}
	_ = z.RecoverGhostLane()
	return true
}

// ProbeGhostLane checks Ghost Lane driver availability safely without touching a live active session.
func (t *TunManager) ProbeGhostLane() GhostLaneProbeResult {
	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	running := t.running
	activeGhostLane := running && t.activeEngine == EngineZeltun && t.activeZeltunBackend == ZeltunBackendGhostLane
	t.stateMu.RUnlock()

	z, err := getZeltunBridge()
	if err != nil {
		return GhostLaneProbeResult{
			Supported: false,
			Code:      -1,
			Available: false,
			Message:   err.Error(),
			Active:    activeGhostLane,
			Connected: running,
		}
	}

	if running {
		msg := "TUN connected (Wintun)"
		if activeGhostLane {
			msg = "TUN connected (Ghost Lane active)"
		}
		return GhostLaneProbeResult{
			Supported: z.SupportsGhostLane(),
			Code:      -2,
			Available: activeGhostLane,
			Message:   msg,
			Active:    activeGhostLane,
			Connected: true,
		}
	}

	code, msg, _ := z.GhostLaneAvailable()
	return GhostLaneProbeResult{
		Supported: z.SupportsGhostLane(),
		Code:      code,
		Available: code == 1,
		Message:   msg,
		Active:    false,
		Connected: false,
	}
}

// RecoverGhostLane resets abandoned Zeltun Ghost Lane state while disconnected.
func (t *TunManager) RecoverGhostLane() error {
	t.opMu.Lock()
	defer t.opMu.Unlock()

	t.stateMu.RLock()
	running := t.running
	t.stateMu.RUnlock()
	if running {
		return fmt.Errorf("cannot recover abandoned Ghost Lane state while TUN is running")
	}

	z, err := getZeltunBridge()
	if err != nil {
		return err
	}
	return z.RecoverGhostLane()
}

// SleepGhostLaneDriverOnExit resets and unloads the BYP Ghost Lane driver service on app exit.
func (t *TunManager) SleepGhostLaneDriverOnExit() error {
	return plugins.SleepGhostLaneDriverOnExit(t.IsRunning(), ResetGhostLaneIfReady)
}

// InspectGhostLanePlugin collects the full local file, SCM kernel service, and Zeltun DLL probe state.
func (t *TunManager) InspectGhostLanePlugin(enabled bool) plugins.GhostLanePluginStatus {
	sysState := plugins.InspectGhostLaneSystemState()
	probe := t.ProbeGhostLane()

	status := plugins.GhostLanePluginStatus{
		Version:         plugins.GhostLaneDriverVersion,
		Arch:            runtime.GOARCH,
		InstallDir:      sysState.InstallDir,
		Downloaded:      sysState.Downloaded,
		Verified:        sysState.Verified,
		Installed:       sysState.Installed,
		ServiceState:    sysState.ServiceState,
		ServiceImageOk:  sysState.ServiceImageOk,
		ConflictMessage: sysState.ConflictMessage,
		DllSupported:    probe.Supported,
		DriverAvailable: probe.Code,
		DriverMessage:   probe.Message,
		Enabled:         enabled,
		ActiveInTun:     probe.Active,
		Connected:       probe.Connected,
		IsElevated:      plugins.IsProcessElevated(),
		LastError:       sysState.LastError,
	}
	if probe.Code == -1 && probe.Message != "" && status.LastError == "" {
		status.LastError = probe.Message
	}
	return status
}

