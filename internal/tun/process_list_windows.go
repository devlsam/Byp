package tun

import (
	"sort"
	"strings"

	"golang.org/x/sys/windows"

	"changeme/internal/sysutil"
)

type ProcessAppInfo struct {
	PID  uint32 `json:"pid"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func GetRunningProcesses() ([]ProcessAppInfo, error) {
	byNameIdx := make(map[string]int)
	var apps []ProcessAppInfo

	if err := sysutil.WalkProcesses(func(entry windows.ProcessEntry32) bool {
		pid := entry.ProcessID
		name := windows.UTF16ToString(entry.ExeFile[:])
		lowerName := strings.ToLower(name)
		if pid <= 4 || !strings.HasSuffix(lowerName, ".exe") || isSystemProcess(lowerName) {
			return true
		}

		fullPath, _ := getProcessImage(pid)
		resolvedPath := fullPath
		if resolvedPath == "" {
			resolvedPath = name
		}

		if existingIdx, exists := byNameIdx[lowerName]; exists {
			// Replace an unresolved bare name entry if a later PID resolves to a full path.
			if apps[existingIdx].Path == apps[existingIdx].Name && fullPath != "" {
				apps[existingIdx] = ProcessAppInfo{
					PID:  pid,
					Name: name,
					Path: fullPath,
				}
			}
			return true
		}

		byNameIdx[lowerName] = len(apps)
		apps = append(apps, ProcessAppInfo{
			PID:  pid,
			Name: name,
			Path: resolvedPath,
		})
		return true
	}); err != nil {
		return nil, err
	}

	sort.Slice(apps, func(i, j int) bool {
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})

	return apps, nil
}

func isSystemProcess(name string) bool {
	switch name {
	case "smss.exe", "csrss.exe", "wininit.exe", "services.exe", "lsass.exe",
		"fontdrvhost.exe", "winlogon.exe", "dwm.exe", "sihost.exe",
		"taskhostw.exe", "runtimebroker.exe", "svchost.exe", "explorer.exe":
		return true
	default:
		return false
	}
}

