package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
)

var (
	allowedErrorAreas = map[string]struct{}{
		"vpn":          {},
		"tun":          {},
		"plugin":       {},
		"profile":      {},
		"subscription": {},
		"updater":      {},
		"settings":     {},
		"ui":           {},
		"runtime":      {},
		"unknown":      {},
	}

	allowedErrorActions = map[string]struct{}{
		"connect":             {},
		"disconnect":          {},
		"switch_backend":      {},
		"reset_network":       {},
		"plugin_download":     {},
		"plugin_install":      {},
		"plugin_load":         {},
		"plugin_unload":       {},
		"plugin_uninstall":    {},
		"plugin_delete":       {},
		"plugin_recover":      {},
		"plugin_toggle":       {},
		"import_clipboard":    {},
		"sub_add":             {},
		"sub_update":          {},
		"profile_save":        {},
		"profile_build":       {},
		"settings_save":       {},
		"update_check":        {},
		"update_install":      {},
		"ui_render":           {},
		"window_error":        {},
		"unhandled_rejection": {},
		"unknown":             {},
	}

	allowedErrorComponents = map[string]struct{}{
		"app":          {},
		"connect":      {},
		"configs":      {},
		"split":        {},
		"socks":        {},
		"tun_settings": {},
		"plugins":      {},
		"settings":     {},
		"window":       {},
		"unknown":      {},
	}

	allowedModes = map[string]struct{}{
		"proxy":    {},
		"tun":      {},
		"upstream": {},
		"core":     {},
	}

	allowedTunEngines = map[string]struct{}{
		"zeltun":    {},
		"tun2socks": {},
		"none":      {},
	}

	allowedTunBackends = map[string]struct{}{
		"wintun":     {},
		"ghost_lane": {},
		"singbox":    {},
		"none":       {},
	}

	win32LabeledRegex    = regexp.MustCompile(`(?i)(?:win32|errno|error\s*code|exit\s*code)\s*[:=#]?\s*(\d{1,5})\b`)
	win32ParenRegex      = regexp.MustCompile(`(?i)(?:win32|service|driver|controlservice|scm|setupapi|device).*?\((\d{1,5})\)`)
	httpStatusRegex      = regexp.MustCompile(`(?i)(?:http|status)\s*[:=]?\s*([45]\d{2})\b`)
	proxyURIRegex        = regexp.MustCompile(`\b(?:vless|vmess|trojan|ss|ssr|hysteria2?|tuic|wireguard|wg)://\S+`)
	generalURLRegex      = regexp.MustCompile(`\b(?:https?|socks5?|wss?|ftp)://\S+`)
	windowsUserPathRegex = regexp.MustCompile(`(?:[a-z]:\\|\\\\)users\\[^\\"'<>|,;)\]]+(?:\\[^\s"'<>|,;)\]]+)*`)
	windowsPathRegex     = regexp.MustCompile(`(?:[a-z]:\\|\\\\)[^\s"'<>|,;)\]]+`)
	unixUserPathRegex    = regexp.MustCompile(`/(?:users|home|var|tmp|etc|opt)/[^\s"'<>|,;)\]]+`)
	emailRegex           = regexp.MustCompile(`[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	scrubUUIDRegex       = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	keyValSecretRegex    = regexp.MustCompile(`(?:\b(?:token|key|password|passwd|pass|secret|auth|bearer|pbk|sid|sni|host|server|user|username)\s*[:=]\s*\S+|\bbearer\s+\S+)`)
	macRegex             = regexp.MustCompile(`(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}`)
	ipv4Regex            = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b`)
	ipv6Regex            = regexp.MustCompile(`(?:\[(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}\]|(?:[0-9a-f]{1,4}:){3,7}[0-9a-f]{1,4}|(?:[0-9a-f]{1,4}:){1,6}:(?:[0-9a-f]{1,4}:){0,5}[0-9a-f]{1,4})(?::\d{1,5})?`)
	quotedStrRegex       = regexp.MustCompile(`"[^"]*"|\B'[^'\r\n]*'\B`)
	pureHexBlobRegex     = regexp.MustCompile(`\b[0-9a-f]{16,}\b`)
	mixedBlobRegex       = regexp.MustCompile(`\b[a-z0-9+/=_-]{16,}\b`)
	domainHostRegex      = regexp.MustCompile(`\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}(?::\d{1,5})?\b`)
	standaloneNumRegex   = regexp.MustCompile(`\b\d+\b`)
	multiSpaceRegex      = regexp.MustCompile(`\s+`)
)

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func isWordChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
}

func hasWord(s, word string) bool {
	if word == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(s[offset:], word)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(word)
		leftOK := start == 0 || !isWordChar(s[start-1])
		rightOK := end == len(s) || !isWordChar(s[end])
		if leftOK && rightOK {
			return true
		}
		offset = start + 1
	}
}

func normalizeAllowlist(val string, allow map[string]struct{}, fallback string) string {
	v := strings.ToLower(strings.TrimSpace(val))
	if _, ok := allow[v]; ok {
		return v
	}
	return fallback
}

func normalizeErrorArea(area string) string {
	return normalizeAllowlist(area, allowedErrorAreas, "unknown")
}

func normalizeErrorAction(action string) string {
	return normalizeAllowlist(action, allowedErrorActions, "unknown")
}

func normalizeErrorComponent(comp string) string {
	return normalizeAllowlist(comp, allowedErrorComponents, "")
}

func normalizeMode(mode string) string {
	return normalizeAllowlist(mode, allowedModes, "")
}

func normalizeTunEngine(engine string) string {
	return normalizeAllowlist(engine, allowedTunEngines, "")
}

func normalizeTunBackend(backend string) string {
	return normalizeAllowlist(backend, allowedTunBackends, "")
}

// ClassifyErrorCode maps raw error text into a closed, privacy-safe category enum.
func ClassifyErrorCode(raw string) string {
	msg := strings.ToLower(strings.TrimSpace(raw))
	if msg == "" {
		return "unknown"
	}
	win32 := ExtractSafeWin32Code(raw)
	switch {
	case containsAny(msg, "canceled", "cancelled", "context canceled"):
		return "cancelled"
	case containsAny(msg, "timeout", "deadline exceeded", "timed out"):
		return "timeout"
	case containsAny(msg, "no such host", "lookup ") || (strings.Contains(msg, "dns") && strings.Contains(msg, "fail")):
		return "dns_failed"
	case containsAny(msg, "connection refused", "actively refused"):
		return "connection_refused"
	case containsAny(msg, "connection reset", "broken pipe") || hasWord(msg, "eof"):
		return "connection_reset"
	case hasWord(msg, "tls") || containsAny(msg, "x509", "certificate"):
		return "tls_error"
	case containsAny(msg, "network is unreachable", "no route to host", "offline"):
		return "network_unreachable"
	case containsAny(msg, "sha-256", "sha256", "checksum", "digest"):
		return "checksum_mismatch"
	case containsAny(msg, "administrator", "access is denied", "privilege", "elevation"):
		return "privilege_denied"
	case win32 == 1052 || win32 == 1062 || containsAny(msg, "controlservice", "service control"):
		return "service_control"
	case containsAny(msg, "conflict", "already running", "sublayer", "recover_ghost_lane", "recover_mullvad"):
		return "driver_conflict"
	case strings.Contains(msg, "not installed") || (strings.Contains(msg, "missing") && strings.Contains(msg, "driver")):
		return "driver_missing"
	case containsAny(msg, "ghost_lane_available", "mullvad_available") || (strings.Contains(msg, "split-tunnel driver") && strings.Contains(msg, "probe")):
		return "driver_probe"
	case containsAny(msg, "start_ghost_lane", "start_mullvad") || (strings.Contains(msg, "load") && strings.Contains(msg, "driver")):
		return "driver_start"
	case (strings.Contains(msg, "unload") && containsAny(msg, "driver", "ghost", "service")) || (strings.Contains(msg, "stop") && strings.Contains(msg, "driver")):
		return "driver_stop"
	case containsAny(msg, "physical network gateway", "default gateway"):
		return "tun_gateway"
	case strings.Contains(msg, "upstream proxy") || (strings.Contains(msg, "socks5") && strings.Contains(msg, "unreachable")):
		return "upstream_unreachable"
	case containsAny(msg, "system proxy", "wininet"):
		return "sysproxy_error"
	case containsAny(msg, "xray", "libxray"):
		return "core_start"
	case strings.Contains(msg, "profile not found"):
		return "profile_missing"
	case containsAny(msg, "parse", "unmarshal", "marshal", "build configuration", "invalid json"):
		return "config_parse"
	case hasWord(msg, "tun") || containsAny(msg, "wintun", "zeltun", "ndis"):
		return "tun_adapter"
	case containsAny(msg, "updater", "update failed") || (strings.Contains(msg, "release") && containsAny(msg, "github", "update", "asset", "tag")):
		return "updater_error"
	case containsAny(msg, "writefile", "readfile", "permission denied", "rename"):
		return "storage_io"
	case containsAny(msg, "typeerror", "referenceerror", "syntaxerror", "render_error", "chunkloaderror"):
		return "ui_runtime"
	default:
		if code := ExtractSafeHTTPStatus(msg); code >= 500 {
			return "http_5xx"
		} else if code >= 400 {
			return "http_4xx"
		}
		return "unknown"
	}
}

// ExtractSafeWin32Code returns a bounded Win32 error code (1..65535) if clearly labeled in raw text.
func ExtractSafeWin32Code(raw string) int {
	if raw == "" {
		return 0
	}
	if m := win32LabeledRegex.FindStringSubmatch(raw); len(m) == 2 {
		if code, err := strconv.Atoi(m[1]); err == nil && code >= 1 && code <= 65535 {
			return code
		}
	}
	if m := win32ParenRegex.FindStringSubmatch(raw); len(m) == 2 {
		if code, err := strconv.Atoi(m[1]); err == nil && code >= 1 && code <= 65535 {
			return code
		}
	}
	return 0
}

// ExtractSafeHTTPStatus returns a bounded HTTP error status code (400..599) if clearly labeled in raw text.
func ExtractSafeHTTPStatus(raw string) int {
	if raw == "" {
		return 0
	}
	if m := httpStatusRegex.FindStringSubmatch(raw); len(m) == 2 {
		if code, err := strconv.Atoi(m[1]); err == nil && code >= 400 && code <= 599 {
			return code
		}
	}
	return 0
}

// ScrubErrorForFingerprint removes all IPs, URLs, file paths, hostnames, emails, UUIDs,
// MAC addresses, secrets, quoted strings, and numbers from an error message BEFORE hashing.
func ScrubErrorForFingerprint(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	s = proxyURIRegex.ReplaceAllString(s, " <proxy_uri> ")
	s = generalURLRegex.ReplaceAllString(s, " <url> ")
	s = windowsUserPathRegex.ReplaceAllString(s, " <path> ")
	s = windowsPathRegex.ReplaceAllString(s, " <path> ")
	s = unixUserPathRegex.ReplaceAllString(s, " <path> ")
	s = emailRegex.ReplaceAllString(s, " <email> ")
	s = scrubUUIDRegex.ReplaceAllString(s, " <uuid> ")
	s = keyValSecretRegex.ReplaceAllString(s, " <secret> ")
	s = macRegex.ReplaceAllString(s, " <mac> ")
	s = ipv4Regex.ReplaceAllString(s, " <ip> ")
	s = ipv6Regex.ReplaceAllString(s, " <ip> ")
	s = quotedStrRegex.ReplaceAllString(s, " <str> ")
	s = pureHexBlobRegex.ReplaceAllString(s, " <blob> ")
	s = mixedBlobRegex.ReplaceAllStringFunc(s, func(tok string) string {
		hasDigit := false
		hasSpecial := false
		for i := 0; i < len(tok); i++ {
			c := tok[i]
			if c >= '0' && c <= '9' {
				hasDigit = true
			}
			if c == '+' || c == '/' || c == '=' || c == '_' {
				hasSpecial = true
			}
		}
		if hasDigit || hasSpecial {
			return " <blob> "
		}
		return tok
	})
	s = domainHostRegex.ReplaceAllString(s, " <host> ")
	s = standaloneNumRegex.ReplaceAllString(s, " <num> ")
	s = multiSpaceRegex.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// HashErrorFingerprint returns a 16-hex-char one-way SHA-256 fingerprint computed only
// AFTER scrubbing all PII and user-specific identifiers from the error text.
func HashErrorFingerprint(area, action, errorCode, raw string) string {
	scrubbed := ScrubErrorForFingerprint(raw)
	sum := sha256.Sum256([]byte("byp-err-v1:" + area + "|" + action + "|" + errorCode + "|" + scrubbed))
	return hex.EncodeToString(sum[:8])
}

// BuildSanitizedErrorProps builds a strictly allowlisted app_error property map.
// No raw error text, paths, IPs, domains, or credentials ever survive into the output map.
func BuildSanitizedErrorProps(area, action, rawErr string, ctx ErrorContext) map[string]any {
	normArea := normalizeErrorArea(area)
	normAction := normalizeErrorAction(action)
	errCode := ClassifyErrorCode(rawErr)
	fp := HashErrorFingerprint(normArea, normAction, errCode, rawErr)

	props := map[string]any{
		"area":        normArea,
		"action":      normAction,
		"error_code":  errCode,
		"fingerprint": fp,
	}

	win32Code := ctx.Win32Code
	if win32Code <= 0 || win32Code > 65535 {
		win32Code = ExtractSafeWin32Code(rawErr)
	}
	if win32Code >= 1 && win32Code <= 65535 {
		props["win32_code"] = win32Code
	}

	httpStatus := ctx.HTTPStatus
	if httpStatus < 400 || httpStatus > 599 {
		httpStatus = ExtractSafeHTTPStatus(rawErr)
	}
	if httpStatus >= 400 && httpStatus <= 599 {
		props["http_status"] = httpStatus
	}

	if m := normalizeMode(ctx.Mode); m != "" {
		props["mode"] = m
	}
	if e := normalizeTunEngine(ctx.TunEngine); e != "" {
		props["tun_engine"] = e
	}
	if b := normalizeTunBackend(ctx.TunBackend); b != "" {
		props["tun_backend"] = b
	}
	if c := normalizeErrorComponent(ctx.Component); c != "" {
		props["component"] = c
	}
	if ctx.Elevated != nil {
		props["elevated"] = *ctx.Elevated
	}
	if ctx.Recovered {
		props["recovered"] = true
	}

	return SanitizeProps("app_error", props)
}
