package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/xtls/libxray/share"

	"changeme/internal/storage"
)

var profileIDSeq atomic.Uint64

// ParseShareLinks parses one or multiple share links, WireGuard configs, JSON configs,
// or base64 subscriptions into Profile models.
func (m *XrayManager) ParseShareLinks(raw string) ([]storage.Profile, error) {
	return m.ParseShareLinksWithKey(raw, "")
}

// ParseShareLinksWithKey parses share links, WireGuard INI configs, JSON configs, base64 blobs,
// or Age-encrypted subscriptions (using optional secretKey) into Profile models.
func (m *XrayManager) ParseShareLinksWithKey(raw string, secretKey string) ([]storage.Profile, error) {
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if text == "" {
		return nil, fmt.Errorf("input text is empty")
	}

	// 1. Check for Age-encrypted subscription or explicit secretKey.
	if secretKey != "" || strings.Contains(text, "-----BEGIN AGE ENCRYPTED FILE-----") {
		convBytes, err := share.ConvertShareLinksToXrayJson(text, secretKey)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt/parse Age subscription: %w", err)
		}
		return outboundsToProfiles(convBytes)
	}

	// 2. WireGuard INI .conf detection.
	if strings.Contains(text, "[Interface]") && strings.Contains(text, "[Peer]") {
		ob, err := parseWireGuardINI(text)
		if err != nil {
			return nil, err
		}
		prof, err := makeProfileFromOutbound(ob, "", 0, time.Now())
		if err != nil {
			return nil, err
		}
		return []storage.Profile{prof}, nil
	}

	// 3. Direct JSON input (single outbound, outbound array, or full Xray config).
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		profiles, err := parseJSONConfigToProfiles(text)
		if err == nil && len(profiles) > 0 {
			return profiles, nil
		}
		if err != nil {
			return nil, fmt.Errorf("invalid JSON profile config: %w", err)
		}
	}

	// 4. Decode Base64 subscription text when input has no URI schemes or JSON/INI delimiters.
	if !hasKnownScheme(text) && !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") {
		if decoded, err := decodeBase64Safe(text); err == nil && len(decoded) > 0 {
			decodedStr := strings.TrimSpace(string(decoded))
			if strings.Contains(decodedStr, "[Interface]") && strings.Contains(decodedStr, "[Peer]") {
				if ob, err := parseWireGuardINI(decodedStr); err == nil {
					if prof, pErr := makeProfileFromOutbound(ob, "", 0, time.Now()); pErr == nil {
						return []storage.Profile{prof}, nil
					}
				}
			}
			if strings.HasPrefix(decodedStr, "{") || strings.HasPrefix(decodedStr, "[") {
				if profiles, err := parseJSONConfigToProfiles(decodedStr); err == nil && len(profiles) > 0 {
					return profiles, nil
				}
			}
			if hasKnownScheme(decodedStr) {
				text = decodedStr
			}
		}
	}

	// 5. Parse line by line while preserving each node's RawLink.
	lines := strings.Split(text, "\n")
	profiles := make([]storage.Profile, 0, len(lines))
	now := time.Now()

	for i, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}

		if strings.HasPrefix(line, "{") {
			if jsonProfiles, err := parseJSONConfigToProfiles(line); err == nil && len(jsonProfiles) > 0 {
				profiles = append(profiles, jsonProfiles...)
				continue
			}
		}

		if !strings.Contains(line, "://") {
			continue
		}

		ob, err := parseSingleShareURI(line, i)
		if err != nil || ob == nil {
			continue
		}
		if prof, err := makeProfileFromOutbound(ob, line, i, now); err == nil {
			profiles = append(profiles, prof)
		}
	}

	if len(profiles) == 0 {
		return nil, fmt.Errorf("no valid outbound found in provided input")
	}
	return profiles, nil
}

func hasKnownScheme(text string) bool {
	lower := strings.ToLower(text)
	for _, s := range []string{
		"vless://", "vmess://", "trojan://", "ss://",
		"hysteria2://", "hy2://", "wireguard://", "wg://",
		"socks://", "socks5://", "http://", "https://",
	} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

func outboundsToProfiles(convBytes []byte) ([]storage.Profile, error) {
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(convBytes, &doc); err != nil || len(doc.Outbounds) == 0 {
		return nil, fmt.Errorf("no valid outbound found")
	}
	now := time.Now()
	profiles := make([]storage.Profile, 0, len(doc.Outbounds))
	for i, ob := range doc.Outbounds {
		proto, _ := ob["protocol"].(string)
		tag, _ := ob["tag"].(string)
		if len(doc.Outbounds) > 1 && IsUtilityOutbound(proto, tag) {
			continue
		}
		prof, err := makeProfileFromOutbound(ob, "", i, now)
		if err == nil {
			profiles = append(profiles, prof)
		}
	}
	if len(profiles) == 0 {
		return nil, fmt.Errorf("no valid outbound found")
	}
	return profiles, nil
}

func parseJSONConfigToProfiles(text string) ([]storage.Profile, error) {
	now := time.Now()

	if strings.HasPrefix(text, "[") {
		var listObs []map[string]any
		if err := json.Unmarshal([]byte(text), &listObs); err != nil {
			return nil, err
		}
		var out []storage.Profile
		for i, ob := range listObs {
			proto, _ := ob["protocol"].(string)
			tag, _ := ob["tag"].(string)
			if proto == "" || (len(listObs) > 1 && IsUtilityOutbound(proto, tag)) {
				continue
			}
			if prof, err := makeProfileFromOutbound(ob, "", i, now); err == nil {
				out = append(out, prof)
			}
		}
		return out, nil
	}

	var doc map[string]any
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return nil, err
	}

	if proto, ok := doc["protocol"].(string); ok && proto != "" {
		prof, err := makeProfileFromOutbound(doc, "", 0, now)
		if err != nil {
			return nil, err
		}
		return []storage.Profile{prof}, nil
	}

	obs, ok := asMapSlice(doc["outbounds"])
	if !ok || len(obs) == 0 {
		return nil, fmt.Errorf("JSON does not contain valid outbounds")
	}

	proxyIndices := make([]int, 0, len(obs))
	hasDialerProxy := false
	for i, ob := range obs {
		proto, _ := ob["protocol"].(string)
		tag, _ := ob["tag"].(string)
		if !IsUtilityOutbound(proto, tag) {
			proxyIndices = append(proxyIndices, i)
		}
		if extractDialerProxy(ob) != "" {
			hasDialerProxy = true
		}
	}

	_, hasRouting := doc["routing"]
	_, hasDNS := doc["dns"]
	hasUtilityWithSingleProxy := len(proxyIndices) == 1 && len(obs) > 1
	isSingleFullConfig := hasDialerProxy || hasRouting || hasDNS || hasUtilityWithSingleProxy

	if isSingleFullConfig {
		primaryIdx := 0
		if len(proxyIndices) > 0 {
			primaryIdx = proxyIndices[0]
		}
		primary := obs[primaryIdx]
		container := map[string]any{
			"outbounds": obs,
		}
		if r, ok := doc["routing"]; ok {
			container["routing"] = r
		}
		if d, ok := doc["dns"]; ok {
			container["dns"] = d
		}
		containerBytes, err := json.Marshal(container)
		if err != nil {
			return nil, fmt.Errorf("marshal outbound container: %w", err)
		}
		prof, err := makeProfileFromOutbound(primary, "", 0, now)
		if err != nil {
			return nil, err
		}
		prof.OutboundJSON = string(containerBytes)
		return []storage.Profile{prof}, nil
	}

	out := make([]storage.Profile, 0, len(proxyIndices))
	for _, idx := range proxyIndices {
		if prof, err := makeProfileFromOutbound(obs[idx], "", len(out), now); err == nil {
			out = append(out, prof)
		}
	}
	if len(out) == 0 && len(obs) > 0 {
		if prof, err := makeProfileFromOutbound(obs[0], "", 0, now); err == nil {
			out = append(out, prof)
		}
	}
	return out, nil
}

func makeProfileFromOutbound(ob map[string]any, rawLink string, index int, now time.Time) (storage.Profile, error) {
	protocol, _ := ob["protocol"].(string)
	tag, _ := ob["tag"].(string)
	tag = decodePercentRemark(strings.TrimSpace(strings.TrimPrefix(tag, "-")))
	if tag == "" {
		tag = fmt.Sprintf("%s-node-%d", protocol, index+1)
	}
	serverHost, serverPort := ExtractOutboundEndpoint(ob)
	obBytes, err := json.Marshal(ob)
	if err != nil {
		return storage.Profile{}, fmt.Errorf("marshal outbound: %w", err)
	}

	seq := profileIDSeq.Add(1)
	return storage.Profile{
		ID:           fmt.Sprintf("prof-%d-%d", now.UnixNano(), seq),
		Name:         tag,
		Protocol:     protocol,
		Server:       serverHost,
		Port:         serverPort,
		RawLink:      rawLink,
		OutboundJSON: string(obBytes),
		Ping:         -1,
		CreatedAt:    now,
	}, nil
}

func parseSingleShareURI(line string, index int) (map[string]any, error) {
	lower := strings.ToLower(line)

	if strings.HasPrefix(lower, "wg://") || strings.HasPrefix(lower, "wireguard://") {
		return parseWireGuardLink(line, index)
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return parseHTTPLink(line, index)
	}
	if strings.HasPrefix(lower, "socks5://") {
		return parseSocksLink(line, index)
	}

	// 1. Official libxray/share parser (handles Xray v26 VLESS encryption, XHTTP extra, FinalMask, REALITY pqv, ECH, Hysteria2, SS-2022, VMess, SOCKS)
	if ob, err := tryLibxraySingleShare(line); err == nil && ob != nil {
		return ob, nil
	}

	// 2. Dotless placeholder retry ONLY for unencrypted security on vless/trojan when encryption is none.
	if strings.HasPrefix(lower, "vless://") || strings.HasPrefix(lower, "trojan://") {
		if u, err := url.Parse(line); err == nil && u.Hostname() != "" {
			q := u.Query()
			sec := q.Get("security")
			enc := q.Get("encryption")
			if (sec == "" || sec == "none") && (enc == "" || enc == "none") {
				origHost := u.Hostname()
				ph := fmt.Sprintf("proxynode%d", index)
				if u.Port() != "" {
					u.Host = netJoinSafe(ph, u.Port())
				} else {
					u.Host = ph
				}
				if ob, err2 := tryLibxraySingleShare(u.String()); err2 == nil && ob != nil {
					if addr, _ := ExtractOutboundEndpoint(ob); addr == ph {
						rewriteOutboundHost(ob, origHost)
					}
					return ob, nil
				}
			}
		}
	}

	// 3. Tolerant pure-Go fallback parsers for non-standard/legacy links.
	switch {
	case strings.HasPrefix(lower, "ss://"):
		return parseShadowsocks(line, index)
	case strings.HasPrefix(lower, "socks://"):
		return parseSocksLink(line, index)
	case strings.HasPrefix(lower, "vless://"):
		return parseVlessFallback(line, index)
	case strings.HasPrefix(lower, "vmess://"):
		return parseVmessFallback(line, index)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojanFallback(line, index)
	}

	return nil, fmt.Errorf("unsupported URI scheme")
}

func netJoinSafe(host, port string) string {
	if port == "" {
		return host
	}
	return host + ":" + port
}

func tryLibxraySingleShare(line string) (map[string]any, error) {
	convBytes, err := share.ConvertShareLinksToXrayJson(line, "")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(convBytes, &doc); err != nil || len(doc.Outbounds) == 0 {
		return nil, fmt.Errorf("empty libxray output")
	}
	ob := doc.Outbounds[0]

	// Preserve & decode URL fragment as outbound tag when libxray left it empty or percent-encoded.
	if u, err := url.Parse(line); err == nil {
		fragSource := u.RawFragment
		if fragSource == "" {
			fragSource = u.Fragment
		}
		if frag := decodePercentRemark(fragSource); strings.TrimSpace(frag) != "" {
			curTag, _ := ob["tag"].(string)
			curTag = decodePercentRemark(curTag)
			if curTag == "" || strings.HasPrefix(curTag, "-") {
				ob["tag"] = frag
			} else {
				ob["tag"] = curTag
			}
		}
	}
	return ob, nil
}

func parsePortOrDefault(portStr string, fallback int) (int, error) {
	if portStr == "" {
		return fallback, nil
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port %q", portStr)
	}
	return port, nil
}

func urlFragmentTag(u *url.URL, fallback string) string {
	src := u.RawFragment
	if src == "" {
		src = u.Fragment
	}
	if dec := decodePercentRemark(src); dec != "" {
		return dec
	}
	return fallback
}

func parseVlessFallback(trimmed string, index int) (map[string]any, error) {
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	id := ""
	if u.User != nil {
		id = u.User.Username()
	}
	if host == "" || id == "" {
		return nil, fmt.Errorf("vless URI missing host or user ID")
	}
	port, err := parsePortOrDefault(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	tag := urlFragmentTag(u, fmt.Sprintf("vless-%d", index+1))
	q := u.Query()

	encryption := q.Get("encryption")
	if encryption == "" {
		encryption = "none"
	}

	settings := map[string]any{
		"address":    host,
		"port":       port,
		"id":         id,
		"encryption": encryption,
	}
	if flow := q.Get("flow"); flow != "" {
		settings["flow"] = flow
	}

	ob := map[string]any{
		"protocol": "vless",
		"tag":      tag,
		"settings": settings,
	}
	if stream := buildFallbackStreamSettings(q, host, "none"); stream != nil {
		ob["streamSettings"] = stream
	}
	return ob, nil
}

func parseVmessFallback(trimmed string, index int) (map[string]any, error) {
	if strings.Contains(trimmed, "@") {
		if ob, err := parseVmessURL(trimmed, index); err == nil {
			return ob, nil
		}
	}
	return parseVmessLegacyJSON(trimmed, index)
}

func parseVmessURL(trimmed string, index int) (map[string]any, error) {
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	id := ""
	if u.User != nil {
		id = u.User.Username()
	}
	if host == "" || id == "" {
		return nil, fmt.Errorf("vmess URI missing host or ID")
	}
	port, err := parsePortOrDefault(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	sec := q.Get("encryption")
	if sec == "" {
		sec = "auto"
	}
	ob := map[string]any{
		"protocol": "vmess",
		"tag":      urlFragmentTag(u, fmt.Sprintf("vmess-%d", index+1)),
		"settings": map[string]any{
			"address":  host,
			"port":     port,
			"id":       id,
			"security": sec,
		},
	}
	if stream := buildFallbackStreamSettings(q, host, "none"); stream != nil {
		ob["streamSettings"] = stream
	}
	return ob, nil
}

func parseVmessLegacyJSON(trimmed string, index int) (map[string]any, error) {
	rawB64, ok := stripSchemePrefix(trimmed, "vmess://")
	if !ok {
		return nil, fmt.Errorf("invalid vmess scheme")
	}
	decoded, err := decodeBase64Safe(rawB64)
	if err != nil {
		return nil, err
	}
	var v struct {
		Ps   string `json:"ps"`
		Add  string `json:"add"`
		Port any    `json:"port"`
		Id   string `json:"id"`
		Scy  string `json:"scy"`
		Net  string `json:"net"`
		Type string `json:"type"`
		Host string `json:"host"`
		Path string `json:"path"`
		Tls  string `json:"tls"`
		Sni  string `json:"sni"`
		Alpn string `json:"alpn"`
		Fp   string `json:"fp"`
	}
	if err := json.Unmarshal(decoded, &v); err != nil || v.Add == "" || v.Id == "" {
		return nil, fmt.Errorf("invalid legacy vmess payload")
	}

	port := 443
	if parsedPort := extractJSONInt(v.Port); parsedPort >= 1 && parsedPort <= 65535 {
		port = parsedPort
	}

	sec := "none"
	if strings.EqualFold(v.Tls, "tls") {
		sec = "tls"
	}
	netType := "raw"
	if v.Net != "" {
		netType = v.Net
	}
	tag := decodePercentRemark(v.Ps)
	if tag == "" {
		tag = fmt.Sprintf("vmess-%d", index+1)
	}

	sni := v.Sni
	if sni == "" {
		sni = v.Host
	}
	if sni == "" {
		sni = v.Add
	}

	q := url.Values{}
	q.Set("type", netType)
	q.Set("security", sec)
	if v.Type != "" {
		q.Set("headerType", v.Type)
	}
	if v.Host != "" {
		q.Set("host", v.Host)
	}
	if v.Path != "" {
		q.Set("path", v.Path)
	}
	if sni != "" {
		q.Set("sni", sni)
	}
	if v.Alpn != "" {
		q.Set("alpn", v.Alpn)
	}
	if v.Fp != "" {
		q.Set("fp", v.Fp)
	}

	cipher := v.Scy
	if cipher == "" {
		cipher = "auto"
	}

	ob := map[string]any{
		"protocol": "vmess",
		"tag":      tag,
		"settings": map[string]any{
			"address":  v.Add,
			"port":     port,
			"id":       v.Id,
			"security": cipher,
		},
	}
	if stream := buildFallbackStreamSettings(q, v.Add, sec); stream != nil {
		ob["streamSettings"] = stream
	}
	return ob, nil
}

func parseTrojanFallback(trimmed string, index int) (map[string]any, error) {
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	pass := ""
	if u.User != nil {
		pass = u.User.Username()
		if p, ok := u.User.Password(); ok && p != "" {
			pass = pass + ":" + p
		}
	}
	if host == "" || pass == "" {
		return nil, fmt.Errorf("trojan URI missing host or password")
	}
	port, err := parsePortOrDefault(u.Port(), 443)
	if err != nil {
		return nil, err
	}
	tag := urlFragmentTag(u, fmt.Sprintf("trojan-%d", index+1))
	q := u.Query()

	ob := map[string]any{
		"protocol": "trojan",
		"tag":      tag,
		"settings": map[string]any{
			"address":  host,
			"port":     port,
			"password": pass,
		},
	}
	if stream := buildFallbackStreamSettings(q, host, "tls"); stream != nil {
		ob["streamSettings"] = stream
	}
	return ob, nil
}
