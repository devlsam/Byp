package telemetry

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

const (
	maxPropStringRunes = 200
	maxPropsJSONBytes  = 2048
)

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// allowedPropsByEvent defines the strict allowlist of permitted property keys per event.
// Any key not listed here is stripped before queuing or transmission.
var allowedPropsByEvent = map[string]map[string]struct{}{
	"app_first_opened": {},
	"session_started": {
		"entry":     {},
		"n":         {},
		"prev_fg_s": {},
	},
	"app_opened": {
		"source": {},
	},
	"app_updated": {
		"from_version": {},
		"to_version":   {},
	},
	"vpn_connected": {
		"mode":        {},
		"tun_engine":  {},
		"tun_backend": {},
		"protocol":    {},
		"split_mode":  {},
	},
	"vpn_disconnected": {
		"mode":        {},
		"tun_engine":  {},
		"tun_backend": {},
		"duration_s":  {},
	},
	"vpn_failed": {
		"mode":           {},
		"tun_engine":     {},
		"error_category": {},
	},
	"daily_active": {
		"connected":      {},
		"window_visible": {},
	},
	"app_error": {
		"area":        {},
		"action":      {},
		"error_code":  {},
		"fingerprint": {},
		"win32_code":  {},
		"http_status": {},
		"mode":        {},
		"tun_engine":  {},
		"tun_backend": {},
		"component":   {},
		"elevated":    {},
		"recovered":   {},
	},
}

func isAllowedEventName(name string) bool {
	_, ok := allowedPropsByEvent[name]
	return ok
}

func isValidUUID(s string) bool {
	return uuidRegex.MatchString(s)
}

func newUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func truncateRunes(s string, maxRunes int) string {
	if len(s) <= maxRunes {
		return s
	}
	count := 0
	for idx := range s {
		if count == maxRunes {
			return s[:idx]
		}
		count++
	}
	return s
}

// SanitizeProps filters event properties against the event's strict allowlist and
// enforces Hush flat-primitive, key-format, string-length, and byte-size limits.
func SanitizeProps(eventName string, props map[string]any) map[string]any {
	allowlist, known := allowedPropsByEvent[eventName]
	if !known || len(allowlist) == 0 || len(props) == 0 {
		return nil
	}

	out := make(map[string]any, len(props))
	for k, raw := range props {
		if _, ok := allowlist[k]; !ok {
			continue
		}
		switch v := raw.(type) {
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				continue
			}
			out[k] = truncateRunes(trimmed, maxPropStringRunes)
		case bool:
			out[k] = v
		case int:
			out[k] = v
		case int8:
			out[k] = int(v)
		case int16:
			out[k] = int(v)
		case int32:
			out[k] = int(v)
		case int64:
			out[k] = v
		case uint:
			out[k] = v
		case uint8:
			out[k] = uint(v)
		case uint16:
			out[k] = uint(v)
		case uint32:
			out[k] = uint(v)
		case uint64:
			out[k] = v
		case float32:
			if !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) {
				out[k] = float64(v)
			}
		case float64:
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				out[k] = v
			}
		}
	}

	if len(out) == 0 {
		return nil
	}

	encoded, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	for len(encoded) > maxPropsJSONBytes && len(out) > 0 {
		dropKey := pickDeterministicDropKey(out)
		delete(out, dropKey)
		encoded, err = json.Marshal(out)
		if err != nil {
			return nil
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func pickDeterministicDropKey(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	bestKey := keys[len(keys)-1]
	bestLen := -1
	for _, k := range keys {
		if str, ok := m[k].(string); ok && len(str) > bestLen {
			bestLen = len(str)
			bestKey = k
		}
	}
	return bestKey
}

// SanitizeVPNErrorCategory maps a connection error into a closed, privacy-safe category string
// so IPs, server hostnames, file paths, and raw error details are never transmitted.
func SanitizeVPNErrorCategory(err error) string {
	if err == nil {
		return "unknown"
	}
	return classifyVPNErrorCategory(strings.ToLower(err.Error()))
}

func classifyVPNErrorCategory(msg string) string {
	switch {
	case containsAny(msg, "canceled", "cancelled"):
		return "cancelled"
	case strings.Contains(msg, "profile not found"):
		return "profile_missing"
	case containsAny(msg, "build configuration", "marshal"):
		return "config_build"
	case strings.Contains(msg, "upstream proxy") || (strings.Contains(msg, "socks5") && strings.Contains(msg, "unreachable")):
		return "upstream_unreachable"
	case containsAny(msg, "physical network gateway", "default gateway"):
		return "tun_gateway"
	case containsAny(msg, "ghost_lane_available", "ghost lane split-tunnel driver", "mullvad_available", "mullvad split-tunnel driver"):
		return "ghost_lane_probe"
	case containsAny(msg, "start_ghost_lane", "recover_ghost_lane", "ghost lane", "start_mullvad", "mullvad"):
		return "ghost_lane_start"
	case containsAny(msg, "administrator", "access is denied", "privilege"):
		return "tun_privilege"
	case strings.Contains(msg, "system proxy"):
		return "sysproxy"
	case containsAny(msg, "xray", "libxray"):
		return "core_start"
	case hasWord(msg, "tun") || containsAny(msg, "wintun", "zeltun"):
		return "tun_start"
	default:
		return "unknown"
	}
}
