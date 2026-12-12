package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

type ConfigMergerOptions struct {
	SocksPort      int
	HttpPort       int
	ApiPort        int
	DnsServers     []string
	BindIP         string
	ServerDomain   string
	ServerIP       string
	ExtraHostIPs   map[string]string // Additional hop domains -> resolved IPv4s for anti-loop DNS
	ChainOutbounds []map[string]any  // Resolved dialerProxy chain profiles from storage
	LogLevel       string            // "none", "error", "warning", "info", "debug"
}

func assembleChainedOutbounds(outboundRaw string, chainOutbounds []map[string]any, hopPrefix string) ([]map[string]any, map[string]any, string, error) {
	_, parsedOutbounds, primaryIdx, fullDoc, err := extractPrimaryOutboundWithIndex(outboundRaw)
	if err != nil {
		return nil, nil, "", err
	}

	cloned := make([]map[string]any, 0, len(parsedOutbounds)+len(chainOutbounds))
	for _, ob := range parsedOutbounds {
		cloned = append(cloned, deepCloneMap(ob))
	}

	entry := cloned[primaryIdx]
	oldPrimaryTag, _ := entry["tag"].(string)
	if primaryIdx != 0 {
		reordered := make([]map[string]any, 0, len(cloned))
		reordered = append(reordered, entry)
		for i, ob := range cloned {
			if i != primaryIdx {
				reordered = append(reordered, ob)
			}
		}
		cloned = reordered
	}

	if len(chainOutbounds) > 0 {
		usedTags := make(map[string]struct{}, len(cloned))
		for _, ob := range cloned {
			if t, _ := ob["tag"].(string); t != "" {
				usedTags[t] = struct{}{}
			}
		}

		prevTarget := entry
		existingTailDialer := extractDialerProxy(entry)
		for idx, rawHop := range chainOutbounds {
			hop := deepCloneMap(rawHop)
			hopTag := fmt.Sprintf("%s%d", hopPrefix, idx+1)
			for suffix := 1; ; suffix++ {
				if _, exists := usedTags[hopTag]; !exists {
					break
				}
				hopTag = fmt.Sprintf("%s%d-%d", hopPrefix, idx+1, suffix)
			}
			usedTags[hopTag] = struct{}{}
			hop["tag"] = hopTag
			setDialerProxy(prevTarget, hopTag)
			cloned = append(cloned, hop)
			prevTarget = hop
		}
		if existingTailDialer != "" {
			setDialerProxy(prevTarget, existingTailDialer)
		}
	}

	return cloned, fullDoc, oldPrimaryTag, nil
}

// MergeCompleteConfig takes the outbound JSON (either raw single outbound or {"outbounds":[...], ...})
// and returns a complete, production-ready Xray configuration JSON string.
func MergeCompleteConfig(outboundRaw string, opts ConfigMergerOptions) (string, error) {
	if opts.SocksPort == 0 {
		opts.SocksPort = 10808
	}
	if opts.HttpPort == 0 {
		opts.HttpPort = 10809
	}
	if opts.ApiPort == 0 {
		opts.ApiPort = 10807
	}
	logLevel := strings.TrimSpace(opts.LogLevel)
	if logLevel == "" {
		logLevel = "none"
	}

	clonedOutbounds, fullDoc, oldPrimaryTag, err := assembleChainedOutbounds(outboundRaw, opts.ChainOutbounds, "chain-hop-")
	if err != nil {
		return "", fmt.Errorf("invalid outbound JSON: %w", err)
	}

	clonedOutbounds[0]["tag"] = "proxy"
	if oldPrimaryTag != "" && oldPrimaryTag != "proxy" {
		for _, ob := range clonedOutbounds[1:] {
			if extractDialerProxy(ob) == oldPrimaryTag {
				setDialerProxy(ob, "proxy")
			}
		}
	}

	dnsConfig := buildMergedDNSConfig(clonedOutbounds, fullDoc, opts)
	allOutbounds := prepareMergedOutbounds(clonedOutbounds, opts.BindIP)
	inbounds := buildDefaultInbounds(opts.SocksPort, opts.HttpPort, opts.ApiPort)
	routing := mergeRoutingRules(fullDoc, oldPrimaryTag)

	fullConfig := map[string]any{
		"log": map[string]any{
			"loglevel": logLevel,
		},
		"api": map[string]any{
			"tag":      "api",
			"services": []string{"StatsService"},
		},
		"stats":     map[string]any{},
		"policy":    defaultPolicyConfig(),
		"inbounds":  inbounds,
		"outbounds": allOutbounds,
		"routing":   routing,
	}

	if len(dnsConfig) > 0 {
		fullConfig["dns"] = dnsConfig
	}

	mergedBytes, err := json.MarshalIndent(fullConfig, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to serialize merged config: %w", err)
	}

	return string(mergedBytes), nil
}

func buildMergedDNSConfig(clonedOutbounds []map[string]any, fullDoc map[string]any, opts ConfigMergerOptions) map[string]any {
	dnsConfig := map[string]any{}
	if userDNS, ok := fullDoc["dns"].(map[string]any); ok {
		dnsConfig = deepCloneMap(userDNS)
	}

	bridgeHosts := make(map[string]any)
	for idx, ob := range clonedOutbounds {
		alias := "proxynode"
		if idx > 0 {
			alias = fmt.Sprintf("proxynode%d", idx)
		}
		targetHost, _ := ExtractOutboundEndpoint(ob)
		resolvedIP := ""
		if targetHost != "" {
			if targetHost == opts.ServerDomain && opts.ServerIP != "" {
				resolvedIP = opts.ServerIP
			} else if ip, ok := opts.ExtraHostIPs[targetHost]; ok && ip != "" {
				resolvedIP = ip
			}
		}
		normalizeOutboundForXray(ob, alias, resolvedIP, bridgeHosts)
	}
	for k, v := range bridgeHosts {
		setDNSHost(dnsConfig, k, fmt.Sprint(v))
	}

	// Inject pinned server & hop IPs into internal DNS hosts to prevent DNS loops in TUN mode.
	if opts.ServerDomain != "" && opts.ServerIP != "" {
		setDNSHost(dnsConfig, opts.ServerDomain, opts.ServerIP)
	}
	for domain, ip := range opts.ExtraHostIPs {
		if domain != "" && ip != "" {
			setDNSHost(dnsConfig, domain, ip)
		}
	}
	if len(opts.DnsServers) > 0 {
		if _, hasUserServers := dnsConfig["servers"]; !hasUserServers {
			dnsConfig["servers"] = opts.DnsServers
		}
	}
	return dnsConfig
}

func prepareMergedOutbounds(clonedOutbounds []map[string]any, bindIP string) []map[string]any {
	existingTags := make(map[string]struct{}, len(clonedOutbounds))
	for _, ob := range clonedOutbounds {
		if t, _ := ob["tag"].(string); t != "" {
			existingTags[t] = struct{}{}
		}
	}

	allOutbounds := make([]map[string]any, 0, len(clonedOutbounds)+2)
	allOutbounds = append(allOutbounds, clonedOutbounds...)

	if _, exists := existingTags["direct"]; !exists {
		allOutbounds = append(allOutbounds, map[string]any{
			"protocol": "freedom",
			"tag":      "direct",
			"settings": map[string]any{},
		})
	}
	if _, exists := existingTags["block"]; !exists {
		allOutbounds = append(allOutbounds, map[string]any{
			"protocol": "blackhole",
			"tag":      "block",
			"settings": map[string]any{
				"response": map[string]any{"type": "none"},
			},
		})
	}

	// Bind direct-dialing outbounds to physical adapter LAN IP to prevent TUN routing loops.
	if bindIP != "" {
		for _, ob := range allOutbounds {
			proto, _ := ob["protocol"].(string)
			if proto == "blackhole" || proto == "dns" || proto == "loopback" {
				continue
			}
			if extractDialerProxy(ob) != "" {
				continue
			}
			ob["sendThrough"] = bindIP
		}
	}
	return allOutbounds
}

func buildDefaultInbounds(socksPort, httpPort, apiPort int) []map[string]any {
	return []map[string]any{
		{
			"tag":      "socks-in",
			"port":     socksPort,
			"listen":   "127.0.0.1",
			"protocol": "socks",
			"settings": map[string]any{
				"auth": "noauth",
				"udp":  true,
			},
			"sniffing": map[string]any{
				"enabled":      true,
				"destOverride": []string{"http", "tls", "quic"},
				"routeOnly":    true,
			},
		},
		{
			"tag":      "http-in",
			"port":     httpPort,
			"listen":   "127.0.0.1",
			"protocol": "http",
			"settings": map[string]any{},
		},
		{
			"tag":      "api-in",
			"port":     apiPort,
			"listen":   "127.0.0.1",
			"protocol": "dokodemo-door",
			"settings": map[string]any{
				"address": "127.0.0.1",
			},
		},
	}
}

func mergeRoutingRules(fullDoc map[string]any, oldPrimaryTag string) map[string]any {
	routingRules := []map[string]any{
		{
			"type":        "field",
			"inboundTag":  []string{"api-in"},
			"outboundTag": "api",
		},
		{
			"type":        "field",
			"ip":          []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16", "::1/128", "fc00::/7", "fe80::/10"},
			"outboundTag": "direct",
		},
	}

	domainStrategy := "AsIs"
	if userRouting, ok := fullDoc["routing"].(map[string]any); ok {
		if ds, ok := userRouting["domainStrategy"].(string); ok && ds != "" {
			domainStrategy = ds
		}
		if rules, ok := asMapSlice(userRouting["rules"]); ok {
			for _, r := range rules {
				clonedRule := deepCloneMap(r)
				if !hasRoutingMatcher(clonedRule) {
					continue
				}
				if oldPrimaryTag != "" && oldPrimaryTag != "proxy" {
					if outTag, _ := clonedRule["outboundTag"].(string); outTag == oldPrimaryTag {
						clonedRule["outboundTag"] = "proxy"
					}
				}
				routingRules = append(routingRules, clonedRule)
			}
		}
	}

	routingRules = append(routingRules, map[string]any{
		"type":        "field",
		"network":     "tcp,udp",
		"outboundTag": "proxy",
	})

	return map[string]any{
		"domainStrategy": domainStrategy,
		"rules":          routingRules,
	}
}

func hasRoutingMatcher(rule map[string]any) bool {
	for _, key := range []string{"domain", "ip", "port", "sourcePort", "source", "user", "protocol", "inboundTag", "attrs"} {
		if rule[key] != nil {
			return true
		}
	}
	return false
}

func defaultPolicyConfig() map[string]any {
	return map[string]any{
		"levels": map[string]any{
			"0": map[string]any{
				"handshake":         8,
				"connIdle":          300,
				"uplinkOnly":        2,
				"downlinkOnly":      5,
				"bufferSize":        256,
				"statsUserUplink":   true,
				"statsUserDownlink": true,
			},
		},
		"system": map[string]any{
			"statsInboundUplink":    true,
			"statsInboundDownlink":  true,
			"statsOutboundUplink":   true,
			"statsOutboundDownlink": true,
		},
	}
}

func isVLESSPlainEncryption(ob map[string]any, protocol string) bool {
	if protocol != "vless" {
		return true
	}
	settings, _ := ob["settings"].(map[string]any)
	if settings == nil {
		return true
	}
	if enc, ok := settings["encryption"].(string); ok && enc != "" && enc != "none" {
		return false
	}
	if vnext, ok := asMapSlice(settings["vnext"]); ok && len(vnext) > 0 {
		if users, ok := asMapSlice(vnext[0]["users"]); ok && len(users) > 0 {
			if enc, ok := users[0]["encryption"].(string); ok && enc != "" && enc != "none" {
				return false
			}
		}
	}
	return true
}

func rewriteOutboundHost(ob map[string]any, alias string) {
	settings, _ := ob["settings"].(map[string]any)
	if settings == nil {
		return
	}
	if addr, ok := settings["address"].(string); ok && addr != "" {
		settings["address"] = alias
	}
	if vnext, ok := asMapSlice(settings["vnext"]); ok && len(vnext) > 0 {
		if addr, ok := vnext[0]["address"].(string); ok && addr != "" {
			vnext[0]["address"] = alias
		}
	}
	if servers, ok := asMapSlice(settings["servers"]); ok && len(servers) > 0 {
		if addr, ok := servers[0]["address"].(string); ok && addr != "" {
			servers[0]["address"] = alias
		}
	}
}

func setDialerProxy(ob map[string]any, tag string) {
	ensureNestedMap(ob, "streamSettings", "sockopt")["dialerProxy"] = tag
}

func setDNSHost(dnsConfig map[string]any, host, ip string) {
	ensureNestedMap(dnsConfig, "hosts")[host] = ip
}
