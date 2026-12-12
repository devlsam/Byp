package tun

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func cleanValidExePath(candidate string) string {
	trimmed := strings.TrimSpace(strings.Trim(strings.TrimSpace(candidate), `"`))
	if trimmed == "" {
		return ""
	}
	trimmed = os.ExpandEnv(trimmed)
	if isValidGhostLanePath(trimmed) {
		return filepath.Clean(trimmed)
	}
	return ""
}

func resolveFromAppPathsRegistry(exeName string) string {
	subKeys := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + exeName},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + exeName},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\` + exeName},
	}
	for _, sk := range subKeys {
		k, err := registry.OpenKey(sk.root, sk.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		val, _, err := k.GetStringValue("")
		_ = k.Close()
		if err != nil {
			continue
		}
		if resolved := cleanValidExePath(val); resolved != "" {
			return resolved
		}
	}
	return ""
}

func resolveKnownPresetPath(lowerExe string) string {
	localAppData := os.Getenv("LOCALAPPDATA")
	appData := os.Getenv("APPDATA")
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")

	switch lowerExe {
	case "discord.exe":
		if localAppData != "" {
			if matches, err := filepath.Glob(filepath.Join(localAppData, "Discord", "app-*", "Discord.exe")); err == nil && len(matches) > 0 {
				slices.SortFunc(matches, func(a, b string) int {
					return strings.Compare(b, a)
				})
				for _, m := range matches {
					if resolved := cleanValidExePath(m); resolved != "" {
						return resolved
					}
				}
			}
		}
	case "telegram.exe":
		candidates := []string{
			filepath.Join(appData, "Telegram Desktop", "Telegram.exe"),
			filepath.Join(localAppData, "Telegram Desktop", "Telegram.exe"),
			filepath.Join(programFiles, "Telegram Desktop", "Telegram.exe"),
			filepath.Join(programFilesX86, "Telegram Desktop", "Telegram.exe"),
		}
		for _, c := range candidates {
			if resolved := cleanValidExePath(c); resolved != "" {
				return resolved
			}
		}
	case "chrome.exe":
		candidates := []string{
			filepath.Join(programFiles, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(programFilesX86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(localAppData, "Google", "Chrome", "Application", "chrome.exe"),
		}
		for _, c := range candidates {
			if resolved := cleanValidExePath(c); resolved != "" {
				return resolved
			}
		}
	case "steam.exe":
		if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
			if v, _, err := k.GetStringValue("SteamExe"); err == nil {
				if resolved := cleanValidExePath(v); resolved != "" {
					_ = k.Close()
					return resolved
				}
			}
			if dir, _, err := k.GetStringValue("SteamPath"); err == nil && dir != "" {
				if resolved := cleanValidExePath(filepath.Join(dir, "steam.exe")); resolved != "" {
					_ = k.Close()
					return resolved
				}
			}
			_ = k.Close()
		}
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, registry.QUERY_VALUE); err == nil {
			if dir, _, err := k.GetStringValue("InstallPath"); err == nil && dir != "" {
				if resolved := cleanValidExePath(filepath.Join(dir, "steam.exe")); resolved != "" {
					_ = k.Close()
					return resolved
				}
			}
			_ = k.Close()
		}
		candidates := []string{
			filepath.Join(programFilesX86, "Steam", "steam.exe"),
			filepath.Join(programFiles, "Steam", "steam.exe"),
			`C:\Program Files (x86)\Steam\steam.exe`,
			`C:\Program Files\Steam\steam.exe`,
			`D:\Steam\steam.exe`,
			`E:\Steam\steam.exe`,
		}
		for _, c := range candidates {
			if resolved := cleanValidExePath(c); resolved != "" {
				return resolved
			}
		}
	}
	return ""
}

func resolveFromMuiCacheRegistry(exeName string) string {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Classes\Local Settings\Software\Microsoft\Windows\Shell\MuiCache`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer func() { _ = k.Close() }()

	names, err := k.ReadValueNames(-1)
	if err != nil || len(names) == 0 {
		return ""
	}

	var matches []string
	for _, rawName := range names {
		candidate := strings.TrimSuffix(rawName, ".FriendlyAppName")
		candidate = strings.TrimSuffix(candidate, ".ApplicationCompany")
		if candidate == "" || !strings.EqualFold(filepath.Base(candidate), exeName) {
			continue
		}
		if resolved := cleanValidExePath(candidate); resolved != "" {
			matches = append(matches, resolved)
		}
	}
	if len(matches) == 0 {
		return ""
	}
	slices.SortFunc(matches, func(a, b string) int {
		return strings.Compare(strings.ToLower(b), strings.ToLower(a))
	})
	return matches[0]
}

// ResolveAppExecutablePath resolves a bare executable name or hint path to an existing
// absolute .exe path on Windows for Ghost Lane kernel split-tunnel rules.
func ResolveAppExecutablePath(nameOrPath string) string {
	trimmed := strings.TrimSpace(strings.Trim(strings.TrimSpace(nameOrPath), `"`))
	if trimmed == "" {
		return ""
	}
	if isValidGhostLanePath(trimmed) {
		return filepath.Clean(trimmed)
	}

	exeName := filepath.Base(trimmed)
	if exeName == "" || exeName == "." || exeName == string(filepath.Separator) {
		return ""
	}
	if !strings.EqualFold(filepath.Ext(exeName), ".exe") {
		exeName += ".exe"
	}

	// 1. Live running processes
	if procs, err := GetRunningProcesses(); err == nil {
		for _, p := range procs {
			if strings.EqualFold(p.Name, exeName) {
				if resolved := cleanValidExePath(p.Path); resolved != "" {
					return resolved
				}
			}
		}
	}

	// 2. Windows Registry App Paths
	if resolved := resolveFromAppPathsRegistry(exeName); resolved != "" {
		return resolved
	}

	// 3. Common install directories for popular presets
	if resolved := resolveKnownPresetPath(strings.ToLower(exeName)); resolved != "" {
		return resolved
	}

	// 4. Windows Shell MuiCache history
	if resolved := resolveFromMuiCacheRegistry(exeName); resolved != "" {
		return resolved
	}

	// 5. System PATH lookup
	if lp, err := exec.LookPath(exeName); err == nil {
		if resolved := cleanValidExePath(lp); resolved != "" {
			return resolved
		}
	}

	return ""
}

