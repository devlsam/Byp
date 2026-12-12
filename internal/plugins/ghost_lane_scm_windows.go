package plugins

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	errInvalidServiceControl        = windows.Errno(1052)
	scManagerEnum            uint32 = windows.SC_MANAGER_CONNECT | windows.SC_MANAGER_ENUMERATE_SERVICE
	serviceQueryOnly         uint32 = windows.SERVICE_QUERY_CONFIG | windows.SERVICE_QUERY_STATUS
)

func resolveDriverImagePath(raw string) string {
	cleaned := strings.TrimSpace(strings.Trim(raw, `"`))
	if cleaned == "" {
		return ""
	}
	if strings.HasPrefix(cleaned, `\??\`) {
		cleaned = cleaned[4:]
	}
	sysRoot := windowsSystemRoot()
	if len(cleaned) >= len(`\SystemRoot\`) && strings.EqualFold(cleaned[:len(`\SystemRoot\`)], `\SystemRoot\`) {
		cleaned = cleaned[len(`\SystemRoot\`):]
	}
	if !filepath.IsAbs(cleaned) {
		cleaned = filepath.Join(sysRoot, cleaned)
	}
	return filepath.Clean(cleaned)
}

func querySCMServiceConfig(svcHandle windows.Handle) (*windows.QUERY_SERVICE_CONFIG, error) {
	var needed uint32
	_ = windows.QueryServiceConfig(svcHandle, nil, 0, &needed)
	if needed == 0 {
		needed = 4096
	}
	buf := make([]byte, needed)
	cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
	if err := windows.QueryServiceConfig(svcHandle, cfg, uint32(len(buf)), &needed); err != nil {
		return nil, err
	}
	return cfg, nil
}

func querySCMServiceStatus(svcHandle windows.Handle) (windows.SERVICE_STATUS_PROCESS, error) {
	var st windows.SERVICE_STATUS_PROCESS
	var needed uint32
	err := windows.QueryServiceStatusEx(
		svcHandle,
		windows.SC_STATUS_PROCESS_INFO,
		(*byte)(unsafe.Pointer(&st)),
		uint32(unsafe.Sizeof(st)),
		&needed,
	)
	return st, err
}

func serviceStateString(state uint32) string {
	switch state {
	case windows.SERVICE_STOPPED:
		return "stopped"
	case windows.SERVICE_START_PENDING:
		return "starting"
	case windows.SERVICE_STOP_PENDING:
		return "stopping"
	case windows.SERVICE_RUNNING:
		return "running"
	default:
		return "unknown"
	}
}

func enumerateDriverServices(scm windows.Handle) ([]string, error) {
	var bytesNeeded, returned uint32
	var buf []byte
	for {
		var p *byte
		if len(buf) > 0 {
			p = &buf[0]
		}
		err := windows.EnumServicesStatusEx(
			scm,
			windows.SC_ENUM_PROCESS_INFO,
			windows.SERVICE_DRIVER,
			windows.SERVICE_STATE_ALL,
			p,
			uint32(len(buf)),
			&bytesNeeded,
			&returned,
			nil,
			nil,
		)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_MORE_DATA) || bytesNeeded <= uint32(len(buf)) {
			return nil, err
		}
		buf = make([]byte, bytesNeeded)
	}
	if returned == 0 {
		return nil, nil
	}
	entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), int(returned))
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, windows.UTF16PtrToString(e.ServiceName))
	}
	return names, nil
}

func findConflictingDriver(scm windows.Handle) (string, error) {
	names, err := enumerateDriverServices(scm)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		if strings.EqualFold(name, driverServiceName) {
			continue
		}
		namePtr, err := windows.UTF16PtrFromString(name)
		if err != nil {
			continue
		}
		h, err := windows.OpenService(scm, namePtr, windows.SERVICE_QUERY_CONFIG)
		if err != nil {
			continue
		}
		cfg, qerr := querySCMServiceConfig(h)
		_ = windows.CloseServiceHandle(h)
		if qerr == nil && cfg != nil && cfg.BinaryPathName != nil {
			binPath := strings.ToLower(windows.UTF16PtrToString(cfg.BinaryPathName))
			if strings.Contains(binPath, driverFileBase+".sys") {
				return fmt.Sprintf("Another external split-tunnel driver service ('%s') is registered. Exit conflicting VPN apps before using Ghost Lane.", name), nil
			}
		}
	}
	return "", nil
}

func inspectSCMDriver(spec ghostLaneArchSpec) SCMDriverState {
	scm, err := windows.OpenSCManager(nil, nil, scManagerEnum)
	if err != nil {
		return SCMDriverState{
			ServiceState: "unknown",
			LastError:    fmt.Sprintf("OpenSCManager failed: %v", err),
		}
	}
	defer windows.CloseServiceHandle(scm)

	conflict, confErr := findConflictingDriver(scm)
	svcNamePtr, err := windows.UTF16PtrFromString(driverServiceName)
	if err != nil {
		return SCMDriverState{
			ServiceState:    "unknown",
			ConflictMessage: conflict,
			LastError:       err.Error(),
		}
	}

	svcHandle, err := windows.OpenService(scm, svcNamePtr, serviceQueryOnly)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			if conflict != "" {
				return SCMDriverState{
					ServiceState:    "conflict",
					ConflictMessage: conflict,
					LastError:       conflict,
				}
			}
			var warn string
			if confErr != nil {
				warn = fmt.Sprintf("EnumServicesStatusEx failed: %v", confErr)
			}
			return SCMDriverState{
				ServiceState: "missing",
				LastError:    warn,
			}
		}
		return SCMDriverState{
			ServiceState:    "unknown",
			ConflictMessage: conflict,
			LastError:       fmt.Sprintf("OpenService(%s) failed: %v", driverServiceName, err),
		}
	}
	defer windows.CloseServiceHandle(svcHandle)

	st, err := querySCMServiceStatus(svcHandle)
	if err != nil {
		return SCMDriverState{
			Installed:       true,
			ServiceState:    "unknown",
			ConflictMessage: conflict,
			LastError:       fmt.Sprintf("QueryServiceStatusEx failed: %v", err),
		}
	}
	state := serviceStateString(st.CurrentState)
	var lastErr string
	if confErr != nil {
		lastErr = fmt.Sprintf("EnumServicesStatusEx failed: %v", confErr)
	}

	imageOK := false
	cfg, cfgErr := querySCMServiceConfig(svcHandle)
	if cfgErr != nil && lastErr == "" {
		lastErr = fmt.Sprintf("QueryServiceConfig failed: %v", cfgErr)
	} else if cfg != nil && cfg.BinaryPathName != nil {
		imgPath := resolveDriverImagePath(windows.UTF16PtrToString(cfg.BinaryPathName))
		if imgPath != "" {
			_, match, herr := fileMatchesSHA256(imgPath, spec.Hashes["sys"])
			if herr != nil && lastErr == "" {
				lastErr = fmt.Sprintf("Driver hash check failed: %v", herr)
			} else {
				imageOK = match
			}
		}
	}
	if conflict != "" {
		state = "conflict"
	}

	return SCMDriverState{
		Installed:       true,
		ServiceState:    state,
		ServiceImageOk:  imageOK,
		ConflictMessage: conflict,
		LastError:       lastErr,
	}
}

func waitForDriverServiceState(svcHandle windows.Handle, targetState uint32, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		st, err := querySCMServiceStatus(svcHandle)
		if err != nil {
			return err
		}
		if st.CurrentState == targetState {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for service '%s' to reach state %s (current: %s)",
				driverServiceName, serviceStateString(targetState), serviceStateString(st.CurrentState))
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func startDriverServiceAndWait(spec ghostLaneArchSpec, waitReady func(time.Duration), checkConflict bool) error {
	scmAccess := uint32(windows.SC_MANAGER_CONNECT)
	if checkConflict {
		scmAccess = scManagerEnum
	}
	scm, err := windows.OpenSCManager(nil, nil, scmAccess)
	if err != nil {
		return fmt.Errorf("OpenSCManager failed: %w", err)
	}
	defer windows.CloseServiceHandle(scm)

	if checkConflict {
		if conflict, err := findConflictingDriver(scm); err == nil && conflict != "" {
			return errors.New(conflict)
		}
	}

	svcNamePtr, err := windows.UTF16PtrFromString(driverServiceName)
	if err != nil {
		return err
	}
	svcHandle, err := windows.OpenService(scm, svcNamePtr, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_QUERY_STATUS|windows.SERVICE_START)
	if err != nil {
		return fmt.Errorf("OpenService(%s) failed: %w", driverServiceName, err)
	}
	defer windows.CloseServiceHandle(svcHandle)

	cfg, err := querySCMServiceConfig(svcHandle)
	if err != nil || cfg == nil || cfg.BinaryPathName == nil {
		return fmt.Errorf("failed to query service binary path for '%s': %v", driverServiceName, err)
	}
	imgPath := resolveDriverImagePath(windows.UTF16PtrToString(cfg.BinaryPathName))
	exists, match, err := fileMatchesSHA256(imgPath, spec.Hashes["sys"])
	if err != nil {
		return fmt.Errorf("failed to hash installed driver '%s': %w", imgPath, err)
	}
	if !exists || !match {
		return fmt.Errorf("installed Ghost Lane driver (%s) differs from verified %s package", imgPath, GhostLaneDriverVersion)
	}

	st, err := querySCMServiceStatus(svcHandle)
	if err != nil {
		return err
	}
	if st.CurrentState == windows.SERVICE_RUNNING {
		return nil
	}
	if st.CurrentState == windows.SERVICE_STOPPED {
		_, _ = setGhostLaneRootDevicesState(dicsEnable)
		if st2, qerr := querySCMServiceStatus(svcHandle); qerr == nil {
			if st2.CurrentState == windows.SERVICE_RUNNING {
				return nil
			}
			st = st2
		}
		if st.CurrentState == windows.SERVICE_STOPPED {
			if err := windows.StartService(svcHandle, 0, nil); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
				return fmt.Errorf("StartService(%s) failed: %w", driverServiceName, err)
			}
		}
	}
	if err := waitForDriverServiceState(svcHandle, windows.SERVICE_RUNNING, 10*time.Second); err != nil {
		return err
	}
	if waitReady != nil {
		waitReady(2 * time.Second)
	}
	return nil
}

func isServiceStoppingOrStopped(svcHandle windows.Handle) bool {
	cur, err := querySCMServiceStatus(svcHandle)
	if err != nil {
		return false
	}
	return cur.CurrentState == windows.SERVICE_STOPPED || cur.CurrentState == windows.SERVICE_STOP_PENDING
}

func stopDriverServiceWithTimeout(timeout time.Duration) error {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return fmt.Errorf("OpenSCManager failed: %w", err)
	}
	defer windows.CloseServiceHandle(scm)

	svcNamePtr, err := windows.UTF16PtrFromString(driverServiceName)
	if err != nil {
		return err
	}
	svcHandle, err := windows.OpenService(scm, svcNamePtr, windows.SERVICE_QUERY_STATUS|windows.SERVICE_STOP)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		return fmt.Errorf("OpenService(%s) failed: %w", driverServiceName, err)
	}
	defer windows.CloseServiceHandle(svcHandle)

	st, err := querySCMServiceStatus(svcHandle)
	if err != nil {
		return err
	}
	if st.CurrentState == windows.SERVICE_STOPPED {
		return nil
	}

	if st.CurrentState != windows.SERVICE_STOP_PENDING {
		var status windows.SERVICE_STATUS
		stopErr := windows.ControlService(svcHandle, windows.SERVICE_CONTROL_STOP, &status)

		// A PnP-associated non-PnP KMDF root devnode rejects SCM STOP (1052);
		// progressively disable and then remove root devnodes before retrying SCM STOP.
		fallbackSteps := []func() error{
			func() error {
				_, err := setGhostLaneRootDevicesState(dicsDisable)
				return err
			},
			func() error {
				_, err := removeGhostLaneRootDevices()
				return err
			},
		}
		var stepErrs []error
		for _, step := range fallbackSteps {
			if stopErr == nil || !errors.Is(stopErr, errInvalidServiceControl) {
				break
			}
			if stepErr := step(); stepErr != nil {
				stepErrs = append(stepErrs, stepErr)
			}
			if isServiceStoppingOrStopped(svcHandle) {
				stopErr = nil
				break
			}
			stopErr = windows.ControlService(svcHandle, windows.SERVICE_CONTROL_STOP, &status)
		}

		if stopErr != nil && !isServiceStoppingOrStopped(svcHandle) {
			if len(stepErrs) > 0 {
				return fmt.Errorf("ControlService(STOP) failed for '%s': %w (fallback errors: %w)", driverServiceName, stopErr, errors.Join(stepErrs...))
			}
			return fmt.Errorf("ControlService(STOP) failed for '%s': %w", driverServiceName, stopErr)
		}
	}

	return waitForDriverServiceState(svcHandle, windows.SERVICE_STOPPED, timeout)
}

func deleteDriverService() error {
	stopErr := stopDriverServiceWithTimeout(10 * time.Second)

	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return errors.Join(stopErr, fmt.Errorf("OpenSCManager failed: %w", err))
	}
	defer windows.CloseServiceHandle(scm)

	svcNamePtr, err := windows.UTF16PtrFromString(driverServiceName)
	if err != nil {
		return errors.Join(stopErr, err)
	}
	svcHandle, err := windows.OpenService(scm, svcNamePtr, windows.SERVICE_QUERY_STATUS|windows.SERVICE_STOP|windows.DELETE)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return stopErr
		}
		return errors.Join(stopErr, fmt.Errorf("OpenService(%s) failed: %w", driverServiceName, err))
	}
	defer windows.CloseServiceHandle(svcHandle)

	if err := windows.DeleteService(svcHandle); err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return errors.Join(stopErr, fmt.Errorf("DeleteService(%s) failed: %w", driverServiceName, err))
	}
	return stopErr
}

