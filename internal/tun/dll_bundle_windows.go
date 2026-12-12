package tun

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
)

//go:embed assets/wintun.dll
var wintunBytes []byte

//go:embed assets/zeltun.dll
var zeltunBytes []byte

var (
	dllBundleOnce sync.Once
	dllBundlePath string
	dllBundleErr  error
)

func writeEmbeddedIfChanged(path string, embedded []byte) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if existing, err := os.ReadFile(absPath); err == nil && bytes.Equal(existing, embedded) {
		return nil
	}
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(dir, filepath.Base(absPath)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(embedded); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, absPath); err != nil {
		if rmErr := os.Remove(absPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return err
		}
		if err2 := os.Rename(tmpPath, absPath); err2 != nil {
			return err2
		}
	}
	cleanup = false
	return nil
}

func dllBundleCandidateDirs() []string {
	var dirs []string
	seen := make(map[string]struct{})
	addDir := func(d string) {
		if d == "" {
			return
		}
		abs, err := filepath.Abs(d)
		if err != nil {
			return
		}
		key := strings.ToLower(abs)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		dirs = append(dirs, abs)
	}

	if exePath, err := os.Executable(); err == nil {
		addDir(filepath.Dir(exePath))
	}
	if cwd, err := os.Getwd(); err == nil {
		addDir(cwd)
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		addDir(filepath.Join(localAppData, "Byp"))
	}
	return dirs
}

// EnsureZeltunBundle extracts matching wintun.dll and zeltun.dll into the same directory,
// registers that directory for DLL search, and returns the absolute path to zeltun.dll.
func EnsureZeltunBundle() (string, error) {
	dllBundleOnce.Do(func() {
		var lastErr error
		for _, dir := range dllBundleCandidateDirs() {
			wintunPath := filepath.Join(dir, "wintun.dll")
			zeltunPath := filepath.Join(dir, "zeltun.dll")
			if err := writeEmbeddedIfChanged(wintunPath, wintunBytes); err != nil {
				lastErr = err
				continue
			}
			if err := writeEmbeddedIfChanged(zeltunPath, zeltunBytes); err != nil {
				lastErr = err
				continue
			}
			if err := windows.SetDllDirectory(dir); err != nil {
				lastErr = fmt.Errorf("SetDllDirectory(%s): %w", dir, err)
				continue
			}
			dllBundlePath = zeltunPath
			return
		}
		if lastErr != nil {
			dllBundleErr = fmt.Errorf("failed to extract embedded Zeltun/Wintun DLL bundle: %w", lastErr)
		} else {
			dllBundleErr = fmt.Errorf("failed to extract embedded Zeltun/Wintun DLL bundle to any suitable path")
		}
	})
	return dllBundlePath, dllBundleErr
}

// EnsureWintunDLL ensures that the embedded wintun.dll (paired with zeltun.dll) is extracted and loadable.
func EnsureWintunDLL() error {
	_, err := EnsureZeltunBundle()
	return err
}

// EnsureZeltunDLL ensures that zeltun.dll and matching wintun.dll are extracted cleanly and returns zeltun.dll's absolute path.
func EnsureZeltunDLL() (string, error) {
	return EnsureZeltunBundle()
}

// EnsureWintunDLL method wrapper for TunManager.
func (t *TunManager) EnsureWintunDLL() error {
	return EnsureWintunDLL()
}

