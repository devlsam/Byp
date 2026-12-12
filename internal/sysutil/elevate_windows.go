package sysutil

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// IsProcessElevated returns true if the current Windows process holds administrator privileges.
func IsProcessElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// RelaunchAsAdmin launches an elevated instance of the current executable via ShellExecuteW("runas").
func RelaunchAsAdmin() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return fmt.Errorf("encode verb: %w", err)
	}
	file, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return fmt.Errorf("encode executable path: %w", err)
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(exePath))
	if err != nil {
		return fmt.Errorf("encode working directory: %w", err)
	}
	return windows.ShellExecute(0, verb, file, nil, dir, windows.SW_SHOWNORMAL)
}

