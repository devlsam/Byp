package core

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// requiresNoTLSBridge reports whether host is a public IP or FQDN that triggers
// Xray v26's unencrypted VLESS/Trojan prohibition.
func requiresNoTLSBridge(host string) bool {
	h := strings.TrimSpace(strings.TrimSuffix(strings.ToLower(host), "."))
	if h == "" {
		return false
	}
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
	}
	return strings.Contains(h, ".")
}

func needsNoTLSBridge(ob map[string]any) bool {
	if ob == nil {
		return false
	}
	proto, _ := ob["protocol"].(string)
	proto = strings.ToLower(strings.TrimSpace(proto))
	if proto != "vless" && proto != "trojan" {
		return false
	}
	ss, _ := ob["streamSettings"].(map[string]any)
	sec, _ := ss["security"].(string)
	if sec != "" && sec != "none" {
		return false
	}
	if !isVLESSPlainEncryption(ob, proto) {
		return false
	}
	targetHost, _ := ExtractOutboundEndpoint(ob)
	return requiresNoTLSBridge(targetHost)
}

// normalizeOutboundForXray normalizes legacy outbound fields so they satisfy Xray-core v26 rules:
//  1. Strips deprecated TLS "allowInsecure".
//  2. Bridges unencrypted VLESS/Trojan over public hosts via a dotless alias + domainStrategy "UseIP"
//     mapped in dnsHosts (preferring resolvedIP when available).
//
// Returns true if the no-TLS host bridge was applied.
func normalizeOutboundForXray(ob map[string]any, alias string, resolvedIP string, dnsHosts map[string]any) bool {
	if ob == nil {
		return false
	}

	if ss, ok := ob["streamSettings"].(map[string]any); ok && ss != nil {
		if tlsCfg, ok := ss["tlsSettings"].(map[string]any); ok && tlsCfg != nil {
			delete(tlsCfg, "allowInsecure")
		}
	}

	if !needsNoTLSBridge(ob) {
		return false
	}

	targetHost, _ := ExtractOutboundEndpoint(ob)
	if alias == "" {
		alias = "proxynode"
	}
	rewriteOutboundHost(ob, alias)

	sockopt := ensureNestedMap(ob, "streamSettings", "sockopt")
	if ds, _ := sockopt["domainStrategy"].(string); ds == "" || strings.EqualFold(ds, "AsIs") {
		sockopt["domainStrategy"] = "UseIP"
	}

	if dnsHosts != nil {
		if resolvedIP != "" {
			dnsHosts[alias] = resolvedIP
		} else {
			dnsHosts[alias] = targetHost
		}
	}
	return true
}

// IsUtilityOutbound reports whether an outbound acts only as an internal routing or mask helper
// rather than an independent user-facing proxy node.
func IsUtilityOutbound(protocol, tag string) bool {
	p := strings.ToLower(strings.TrimSpace(protocol))
	t := strings.ToLower(strings.TrimSpace(tag))

	switch p {
	case "blackhole", "dns", "loopback":
		return true
	case "freedom":
		switch t {
		case "direct", "fragment", "noise", "frag", "bypass", "freedom":
			return true
		}
	}
	switch t {
	case "direct", "block", "api":
		return true
	}
	return false
}

// ExtractOutboundEndpoint extracts the remote server host/domain and port from any Xray outbound structure
// (both flat Xray v26 format and legacy vnext/servers/wireguard formats).
func ExtractOutboundEndpoint(ob map[string]any) (string, int) {
	if ob == nil {
		return "", 0
	}

	settings, _ := ob["settings"].(map[string]any)
	if settings == nil {
		return "", 0
	}

	// 1. Flat format (Xray v26: vless, vmess, trojan, shadowsocks, hysteria, socks, http, masque)
	if addr, ok := settings["address"].(string); ok && addr != "" {
		return addr, extractJSONInt(settings["port"])
	}

	// 2. WireGuard format (peers[0].endpoint)
	if peers, ok := asMapSlice(settings["peers"]); ok && len(peers) > 0 {
		if ep, ok := peers[0]["endpoint"].(string); ok && ep != "" {
			if host, portStr, err := net.SplitHostPort(ep); err == nil {
				port, _ := strconv.Atoi(portStr)
				return strings.Trim(host, "[]"), port
			}
			return ep, 0
		}
	}

	// 3. Legacy vnext[0] (vless, vmess)
	if vnext, ok := asMapSlice(settings["vnext"]); ok && len(vnext) > 0 {
		if addr, ok := vnext[0]["address"].(string); ok && addr != "" {
			return addr, extractJSONInt(vnext[0]["port"])
		}
	}

	// 4. Legacy servers[0] (trojan, shadowsocks, socks, http)
	if servers, ok := asMapSlice(settings["servers"]); ok && len(servers) > 0 {
		if addr, ok := servers[0]["address"].(string); ok && addr != "" {
			return addr, extractJSONInt(servers[0]["port"])
		}
	}

	return "", 0
}

func extractPrimaryOutboundWithIndex(rawJSON string) (map[string]any, []map[string]any, int, map[string]any, error) {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return nil, nil, 0, nil, fmt.Errorf("empty JSON")
	}

	var doc map[string]any
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return nil, nil, 0, nil, fmt.Errorf("invalid JSON syntax: %w", err)
	}

	if obsRaw, ok := doc["outbounds"]; ok {
		obs, ok := asMapSlice(obsRaw)
		if !ok || len(obs) == 0 {
			return nil, nil, 0, doc, fmt.Errorf(`"outbounds" array is empty`)
		}
		primaryIdx := 0
		for i, ob := range obs {
			proto, _ := ob["protocol"].(string)
			tag, _ := ob["tag"].(string)
			if !IsUtilityOutbound(proto, tag) {
				primaryIdx = i
				break
			}
		}
		return obs[primaryIdx], obs, primaryIdx, doc, nil
	}

	if _, hasProto := doc["protocol"]; hasProto {
		return doc, []map[string]any{doc}, 0, nil, nil
	}

	return nil, nil, 0, nil, fmt.Errorf(`JSON must contain "protocol" or "outbounds"`)
}

// ExtractPrimaryOutbound parses either a single outbound JSON or a full Xray document containing "outbounds".
// It returns the primary proxy outbound, all parsed outbounds, and the root document (when container format is used).
func ExtractPrimaryOutbound(rawJSON string) (map[string]any, []map[string]any, map[string]any, error) {
	primary, obs, _, doc, err := extractPrimaryOutboundWithIndex(rawJSON)
	return primary, obs, doc, err
}

// ExtractOutboundMeta parses network and security strings from an outbound map for summaries and badges.
func ExtractOutboundMeta(ob map[string]any) (protocol, network, security string) {
	if ob == nil {
		return "", "", ""
	}
	protocol, _ = ob["protocol"].(string)
	if stream, ok := ob["streamSettings"].(map[string]any); ok {
		if netVal, ok := stream["network"].(string); ok {
			network = netVal
		}
		if secVal, ok := stream["security"].(string); ok {
			security = secVal
		}
	}
	if network == "" {
		switch protocol {
		case "hysteria":
			network = "hysteria"
		case "masque":
			network = "masque"
		case "wireguard":
			network = "wireguard"
		}
	}
	if security == "" {
		security = "none"
	}
	return protocol, network, security
}

// ResolveEgressHost finds the physical egress server host/IP at the end of any dialerProxy chain
// so TUN bypass routes target the true external endpoint.
func ResolveEgressHost(outboundRaw string, chainOutbounds []map[string]any, fallbackServer string) string {
	// If external chain outbounds were provided, the last hop is the physical egress node.
	if len(chainOutbounds) > 0 {
		lastHop := chainOutbounds[len(chainOutbounds)-1]
		if host, _ := ExtractOutboundEndpoint(lastHop); host != "" {
			return host
		}
	}

	primary, allOutbounds, _, err := ExtractPrimaryOutbound(outboundRaw)
	if err != nil {
		return fallbackServer
	}

	tagMap := make(map[string]map[string]any, len(allOutbounds))
	for _, ob := range allOutbounds {
		if tag, _ := ob["tag"].(string); tag != "" {
			tagMap[tag] = ob
		}
	}

	cur := primary
	visited := make(map[string]bool)
	for depth := 0; depth < 8 && cur != nil; depth++ {
		dp := extractDialerProxy(cur)
		if dp == "" || visited[dp] {
			break
		}
		visited[dp] = true
		next, exists := tagMap[dp]
		if !exists {
			break
		}
		// If the hop is a non-address utility (like freedom fragment/noise), keep current server host.
		proto, _ := next["protocol"].(string)
		if proto == "freedom" {
			break
		}
		cur = next
	}

	if host, _ := ExtractOutboundEndpoint(cur); host != "" {
		return host
	}
	return fallbackServer
}

func extractDialerProxy(ob map[string]any) string {
	ss, _ := ob["streamSettings"].(map[string]any)
	if ss == nil {
		return ""
	}
	sockopt, _ := ss["sockopt"].(map[string]any)
	if sockopt == nil {
		return ""
	}
	dp, _ := sockopt["dialerProxy"].(string)
	return strings.TrimSpace(dp)
}
