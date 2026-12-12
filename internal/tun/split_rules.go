package tun

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func normalizeSplitMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "whitelist", "include":
		return "whitelist"
	case "blacklist", "exclude":
		return "blacklist"
	default:
		return "all"
	}
}

func zeltunSplitModeByte(mode string) uint8 {
	switch normalizeSplitMode(mode) {
	case "whitelist":
		return ZeltunModeInclude
	case "blacklist":
		return ZeltunModeExclude
	default:
		return ZeltunModeGlobal
	}
}

// formatZeltunApps marshals application rules for Zeltun's Wintun or Ghost Lane backends.
// Native Exclude requires existing absolute .exe paths separated by semicolons.
func formatZeltunApps(mode uint8, apps []string, ghostLaneNativeExclude bool) (string, []string, error) {
	if mode == ZeltunModeGlobal {
		return "", nil, nil
	}

	seen := make(map[string]struct{}, len(apps))
	var valid []string
	var skipped []string
	nonEmptyCount := 0

	for _, raw := range apps {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		nonEmptyCount++

		if ghostLaneNativeExclude && mode == ZeltunModeExclude {
			if !filepath.IsAbs(trimmed) || !strings.EqualFold(filepath.Ext(trimmed), ".exe") {
				skipped = append(skipped, trimmed)
				continue
			}
			info, err := os.Stat(trimmed)
			if err != nil || info.IsDir() {
				skipped = append(skipped, trimmed)
				continue
			}
		}

		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		valid = append(valid, trimmed)
	}

	if ghostLaneNativeExclude && mode == ZeltunModeExclude {
		if nonEmptyCount > 0 && len(valid) == 0 {
			return "", skipped, fmt.Errorf("Ghost Lane native Exclude requires existing absolute .exe paths (invalid: %s)", strings.Join(skipped, ", "))
		}
		return strings.Join(valid, ";"), skipped, nil
	}

	return strings.Join(valid, ","), skipped, nil
}

func isValidGhostLanePath(p string) bool {
	if !filepath.IsAbs(p) || !strings.EqualFold(filepath.Ext(p), ".exe") {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func deduplicateTrimmedApps(apps []string) []string {
	if len(apps) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(apps))
	out := make([]string, 0, len(apps))
	for _, raw := range apps {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

// formatHybridSplitRules formats simultaneous Wintun userspace rules (comma-separated)
// and Ghost Lane kernel exclude paths (semicolon-separated existing absolute .exe paths).
func formatHybridSplitRules(mode uint8, userspaceApps, ghostLaneApps []string, strictGhostPaths bool) (userspaceFormatted string, ghostFormatted string, skippedGhost []string, err error) {
	if mode != ZeltunModeGlobal {
		userspaceFormatted = strings.Join(deduplicateTrimmedApps(userspaceApps), ",")
	}

	seenGhost := make(map[string]struct{}, len(ghostLaneApps))
	validGhost := make([]string, 0, len(ghostLaneApps))
	hasNonEmptyGhost := false

	for _, raw := range ghostLaneApps {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		hasNonEmptyGhost = true
		if !isValidGhostLanePath(trimmed) {
			skippedGhost = append(skippedGhost, trimmed)
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seenGhost[key]; dup {
			continue
		}
		seenGhost[key] = struct{}{}
		validGhost = append(validGhost, trimmed)
	}

	if mode == ZeltunModeInclude && hasNonEmptyGhost {
		return "", "", skippedGhost, fmt.Errorf("Ghost Lane Direct cannot be used when default system route is Direct (Include mode)")
	}
	if strictGhostPaths && len(skippedGhost) > 0 {
		return "", "", skippedGhost, fmt.Errorf("Ghost Lane Direct requires existing absolute .exe paths (invalid: %s)", strings.Join(skippedGhost, ", "))
	}

	return userspaceFormatted, strings.Join(validGhost, ";"), skippedGhost, nil
}

// effectiveWintunRules merges Ghost Lane Direct rules into userspace Direct (blacklist)
// rules when running on Wintun or tun2socks so Ghost Lane apps fall back cleanly.
func effectiveWintunRules(mode string, userspaceApps, ghostLaneApps []string) (string, []string) {
	norm := normalizeSplitMode(mode)
	if norm == "whitelist" {
		return "whitelist", slices.Clone(userspaceApps)
	}
	cleanGhost := deduplicateTrimmedApps(ghostLaneApps)
	if len(cleanGhost) == 0 {
		return norm, slices.Clone(userspaceApps)
	}
	combined := make([]string, 0, len(userspaceApps)+len(cleanGhost))
	combined = append(combined, userspaceApps...)
	combined = append(combined, cleanGhost...)
	return "blacklist", deduplicateTrimmedApps(combined)
}

