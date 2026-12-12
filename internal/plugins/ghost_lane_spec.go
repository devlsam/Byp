package plugins

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"changeme/internal/sysutil"
)

const (
	GhostLanePluginID      = "ghost-lane"
	GhostLaneDriverVersion = "1.3.0.0"

	// Mandatory signed Windows kernel driver identifiers matching the signed INF/CAT/SYS package.
	driverFileBase     = "mullvad-split-tunnel"
	driverServiceName  = "mullvad-split-tunnel"
	driverHardwareID   = `ROOT\mullvad-split-tunnel`
	driverInstanceID   = `ROOT\mullvad-split-tunnel\0000`
	driverBinaryCommit = "5b6f46cde692acb77ee74b37b9fd3f1678c45a52"
	legacyPluginFolder = "mullvad-split-tunnel"
)

var (
	driverFileExts    = []string{"inf", "cat", "sys"}
	legacyMigrateOnce sync.Once
)

type ghostLaneArchSpec struct {
	Triplet string
	Hashes  map[string]string
}

var ghostLaneArchSpecs = map[string]ghostLaneArchSpec{
	"amd64": {
		Triplet: "x86_64-pc-windows-msvc",
		Hashes: map[string]string{
			"sys": "EM8lu8/lH9Zjof7IipjpuFjzpXlYm7LsSWtm5P3RsgE=",
			"inf": "PdWQXl+5jWGpQqM+jJpboHw6LeHk8xnh/sPlTfZZFgg=",
			"cat": "xZmSagMn164GtTT0zQOdswOS4Yl7udA+T+w2MXRKTm0=",
		},
	},
	"arm64": {
		Triplet: "aarch64-pc-windows-msvc",
		Hashes: map[string]string{
			"sys": "avizv+WqCV1Sdhh1WMfH06PgwXSzRAbNbEs/jm/6ZTQ=",
			"inf": "C/2wROQFNdq76zYgtlXBVjcUs6bzIx00kslyxujepvE=",
			"cat": "w9J2NnOeuqfd42nREzR96D4+IXO4pRK7iGPRGxSN584=",
		},
	},
}

// GhostLanePluginStatus describes the full local, kernel-service, and TUN state of the Ghost Lane plugin.
type GhostLanePluginStatus struct {
	Version         string `json:"version"`
	Arch            string `json:"arch"`
	InstallDir      string `json:"installDir"`
	Downloaded      bool   `json:"downloaded"`
	Verified        bool   `json:"verified"`
	Installed       bool   `json:"installed"`
	ServiceState    string `json:"serviceState"` // "missing" | "stopped" | "running" | "starting" | "stopping" | "conflict" | "unknown"
	ServiceImageOk  bool   `json:"serviceImageOk"`
	ConflictMessage string `json:"conflictMessage"`
	DriverAvailable int32  `json:"driverAvailable"` // 1 = ready, 0 = absent, -1 = error, -2 = connected
	DriverMessage   string `json:"driverMessage"`
	DllSupported    bool   `json:"dllSupported"`
	Enabled         bool   `json:"enabled"`
	ActiveInTun     bool   `json:"activeInTun"`
	Connected       bool   `json:"connected"`
	IsElevated      bool   `json:"isElevated"`
	NeedsRestart    bool   `json:"needsRestart"`
	LastError       string `json:"lastError"`
}

// SCMDriverState represents the inspected Windows Service Control Manager state for Ghost Lane.
type SCMDriverState struct {
	Installed       bool
	ServiceState    string
	ServiceImageOk  bool
	ConflictMessage string
	LastError       string
}

// GhostLaneSystemState captures local staged package and SCM driver service state without TUN coupling.
type GhostLaneSystemState struct {
	InstallDir      string
	Downloaded      bool
	Verified        bool
	Installed       bool
	ServiceState    string
	ServiceImageOk  bool
	ConflictMessage string
	LastError       string
}

// PluginProgressEvent reports progress for plugin download/driver lifecycle operations.
type PluginProgressEvent struct {
	PluginID string `json:"pluginId"`
	Stage    string `json:"stage"`
	Message  string `json:"message"`
	Percent  int    `json:"percent"`
}

// IsProcessElevated returns true if the current Windows process holds administrator privileges.
func IsProcessElevated() bool {
	return sysutil.IsProcessElevated()
}

// RelaunchAsAdmin launches an elevated instance of the current executable via ShellExecuteW("runas").
func RelaunchAsAdmin() error {
	return sysutil.RelaunchAsAdmin()
}

func windowsSystemRoot() string {
	if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
		return sysRoot
	}
	return `C:\Windows`
}

func pluginsRootDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		cfg, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		base = cfg
	}
	return filepath.Join(base, "Byp", "plugins"), nil
}

func migrateLegacyPluginDirOnce(pluginsRoot string) {
	legacyMigrateOnce.Do(func() {
		oldDir := filepath.Join(pluginsRoot, legacyPluginFolder)
		newDir := filepath.Join(pluginsRoot, GhostLanePluginID)
		if _, err := os.Stat(newDir); err == nil {
			return
		}
		if _, err := os.Stat(oldDir); err != nil {
			return
		}
		_ = os.Rename(oldDir, newDir)
	})
}

// GhostLanePluginDir returns the persistent directory where verified Ghost Lane driver files are stored.
func GhostLanePluginDir() (string, error) {
	pluginsRoot, err := pluginsRootDir()
	if err != nil {
		return "", err
	}
	migrateLegacyPluginDirOnce(pluginsRoot)
	dir := filepath.Join(pluginsRoot, GhostLanePluginID, GhostLaneDriverVersion)
	return filepath.Abs(dir)
}

// DeleteGhostLaneDownloadedFiles removes the staged Ghost Lane plugin files on disk.
func DeleteGhostLaneDownloadedFiles() error {
	pluginsRoot, err := pluginsRootDir()
	if err != nil {
		return err
	}
	errMain := os.RemoveAll(filepath.Join(pluginsRoot, GhostLanePluginID))
	errLegacy := os.RemoveAll(filepath.Join(pluginsRoot, legacyPluginFolder))
	return errors.Join(errMain, errLegacy)
}

func currentGhostLaneArchSpec() (ghostLaneArchSpec, error) {
	spec, ok := ghostLaneArchSpecs[runtime.GOARCH]
	if !ok {
		return ghostLaneArchSpec{}, fmt.Errorf("Ghost Lane split-tunnel driver requires 64-bit Windows (amd64 or arm64), found %s", runtime.GOARCH)
	}
	return spec, nil
}

func decodeBase64Hash(b64 string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	if len(raw) != sha256.Size {
		return nil, fmt.Errorf("invalid SHA-256 hash length: %d", len(raw))
	}
	return raw, nil
}

func fileMatchesSHA256(path string, expectedB64 string) (exists bool, match bool, err error) {
	expected, err := decodeBase64Hash(expectedB64)
	if err != nil {
		return false, false, err
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, nil
		}
		return false, false, err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return true, false, err
	}
	return true, bytes.Equal(h.Sum(nil), expected), nil
}

func verifyDownloadedDriverFiles(dir string, spec ghostLaneArchSpec) (downloaded bool, verified bool, err error) {
	allPresent := true
	allVerified := true
	for _, ext := range driverFileExts {
		target := filepath.Join(dir, driverFileBase+"."+ext)
		exists, match, ferr := fileMatchesSHA256(target, spec.Hashes[ext])
		if ferr != nil {
			return false, false, ferr
		}
		if !exists {
			allPresent = false
			allVerified = false
		} else if !match {
			allVerified = false
		}
	}
	return allPresent, allPresent && allVerified, nil
}

func emitProgress(cb func(PluginProgressEvent), stage, msg string, pct int) {
	if cb != nil {
		cb(PluginProgressEvent{
			PluginID: GhostLanePluginID,
			Stage:    stage,
			Message:  msg,
			Percent:  pct,
		})
	}
}

func requireAdminError(action string) error {
	return fmt.Errorf("Administrator privileges are required to %s the Ghost Lane kernel driver. Please restart BYP as Administrator", action)
}

