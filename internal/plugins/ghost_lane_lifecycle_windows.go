package plugins

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func readFileSmall(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 512<<10))
}

// InstallGhostLaneDriver verifies staged files, installs the PnP root device + INF via Win32 FFI, and starts the kernel service.
func InstallGhostLaneDriver(onProgress func(PluginProgressEvent), waitReady func(time.Duration)) (bool, error) {
	if !IsProcessElevated() {
		return false, requireAdminError("install")
	}
	spec, err := currentGhostLaneArchSpec()
	if err != nil {
		return false, err
	}
	dir, err := GhostLanePluginDir()
	if err != nil {
		return false, err
	}
	downloaded, verified, err := verifyDownloadedDriverFiles(dir, spec)
	if err != nil {
		return false, err
	}
	if !downloaded || !verified {
		return false, errors.New("Ghost Lane driver files are missing or failed SHA-256 verification; please download them first")
	}

	scmState := inspectSCMDriver(spec)
	if scmState.ConflictMessage != "" {
		return false, errors.New(scmState.ConflictMessage)
	}
	if !scmState.Installed && scmState.ServiceState == "unknown" && scmState.LastError != "" {
		return false, errors.New(scmState.LastError)
	}

	emitProgress(onProgress, "installing", "Registering Ghost Lane root PnP device and signed driver...", 45)
	if !scmState.Installed || !scmState.ServiceImageOk {
		infPath := filepath.Join(dir, driverFileBase+".inf")
		needsRestart, err := installRootPnPDeviceAndBind(infPath)
		if err != nil {
			emitProgress(onProgress, "error", err.Error(), 0)
			return false, err
		}
		if needsRestart {
			emitProgress(onProgress, "done", "Windows requested a restart to complete driver installation", 100)
			return true, nil
		}
	}

	emitProgress(onProgress, "loading", "Starting Ghost Lane kernel driver service...", 80)
	if err := startDriverServiceAndWait(spec, waitReady, false); err != nil {
		emitProgress(onProgress, "error", err.Error(), 0)
		return false, err
	}

	emitProgress(onProgress, "done", fmt.Sprintf("Ghost Lane split-tunnel driver %s is installed and running", GhostLaneDriverVersion), 100)
	return false, nil
}

// LoadGhostLaneDriver starts the installed Ghost Lane kernel service via Windows SCM.
func LoadGhostLaneDriver(waitReady func(time.Duration)) error {
	if !IsProcessElevated() {
		return requireAdminError("load")
	}
	spec, err := currentGhostLaneArchSpec()
	if err != nil {
		return err
	}
	return startDriverServiceAndWait(spec, waitReady, true)
}

// UnloadGhostLaneDriver stops the Ghost Lane kernel service via Windows SCM without uninstalling files.
func UnloadGhostLaneDriver(resetBeforeStop func()) error {
	if !IsProcessElevated() {
		return requireAdminError("unload")
	}
	if resetBeforeStop != nil {
		resetBeforeStop()
	}
	return stopDriverServiceWithTimeout(10 * time.Second)
}

// EnsureGhostLaneDriverLoaded wakes the verified BYP Ghost Lane driver service if installed and currently stopped.
func EnsureGhostLaneDriverLoaded(waitReady func(time.Duration)) error {
	if !IsProcessElevated() {
		return nil
	}
	spec, err := currentGhostLaneArchSpec()
	if err != nil {
		return err
	}
	scmState := inspectSCMDriver(spec)
	if scmState.Installed && scmState.ServiceState == "stopped" && scmState.ServiceImageOk && scmState.ConflictMessage == "" {
		return startDriverServiceAndWait(spec, waitReady, false)
	}
	return nil
}

// SleepGhostLaneDriverOnExit resets and unloads the BYP Ghost Lane driver service on app exit.
func SleepGhostLaneDriverOnExit(isTunRunning bool, resetIfReady func() bool) error {
	if isTunRunning || !IsProcessElevated() {
		return nil
	}
	spec, err := currentGhostLaneArchSpec()
	if err != nil {
		return nil
	}
	scmState := inspectSCMDriver(spec)
	if !scmState.Installed || scmState.ServiceState != "running" || !scmState.ServiceImageOk || scmState.ConflictMessage != "" {
		return nil
	}
	if resetIfReady != nil && !resetIfReady() {
		return nil
	}
	return stopDriverServiceWithTimeout(3 * time.Second)
}

// UninstallGhostLaneDriver removes the PnP root device, stops and deletes the SCM service, cleans Driver Store OEM INF, and removes downloaded files.
func UninstallGhostLaneDriver(resetBeforeUninstall func()) error {
	if !IsProcessElevated() {
		return requireAdminError("uninstall")
	}
	if resetBeforeUninstall != nil {
		resetBeforeUninstall()
	}

	// Execute all cleanup stages best-effort so an earlier error does not leave stale driver/files behind.
	var errs []error
	if _, err := removeGhostLaneRootDevices(); err != nil {
		errs = append(errs, err)
	}
	if err := deleteDriverService(); err != nil {
		errs = append(errs, err)
	}
	if err := uninstallMatchingOEMInfFiles(); err != nil {
		errs = append(errs, err)
	}
	if err := DeleteGhostLaneDownloadedFiles(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// InspectGhostLaneSystemState collects local file and Windows SCM kernel service state for Ghost Lane.
func InspectGhostLaneSystemState() GhostLaneSystemState {
	state := GhostLaneSystemState{
		ServiceState: "missing",
	}
	if dir, err := GhostLanePluginDir(); err == nil {
		state.InstallDir = dir
	}

	spec, specErr := currentGhostLaneArchSpec()
	if specErr != nil {
		state.LastError = specErr.Error()
		return state
	}

	if state.InstallDir != "" {
		dl, ver, verr := verifyDownloadedDriverFiles(state.InstallDir, spec)
		state.Downloaded = dl
		state.Verified = ver
		if verr != nil && state.LastError == "" {
			state.LastError = verr.Error()
		}
	}

	scmState := inspectSCMDriver(spec)
	state.Installed = scmState.Installed
	state.ServiceState = scmState.ServiceState
	state.ServiceImageOk = scmState.ServiceImageOk
	state.ConflictMessage = scmState.ConflictMessage
	if scmState.LastError != "" && state.LastError == "" {
		state.LastError = scmState.LastError
	}
	return state
}

