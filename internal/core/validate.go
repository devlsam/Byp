package core

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/xtls/xray-core/infra/conf"
)

func buildOutboundDetour(ob map[string]any) (conf.OutboundDetourConfig, error) {
	var det conf.OutboundDetourConfig
	rawBytes, err := json.Marshal(ob)
	if err != nil {
		return det, fmt.Errorf("marshal failed: %w", err)
	}
	if err := json.Unmarshal(rawBytes, &det); err != nil {
		return det, fmt.Errorf("schema error: %w", err)
	}
	if _, err := det.Build(); err != nil {
		return det, fmt.Errorf("(%s) rejected by Xray: %w", det.Protocol, err)
	}
	return det, nil
}

// ValidateConfigJSON builds and validates a single Xray outbound or full Xray configuration JSON
// using Xray-core's native conf builder without disturbing any active libXray instance.
func ValidateConfigJSON(rawJSON string) ValidationResult {
	primary, allOutbounds, _, fullDoc, err := extractPrimaryOutboundWithIndex(rawJSON)
	if err != nil {
		return ValidationResult{Valid: false, Error: err.Error()}
	}

	protocol, network, security := ExtractOutboundMeta(primary)
	fail := func(format string, args ...any) ValidationResult {
		return ValidationResult{
			Valid:    false,
			Protocol: protocol,
			Network:  network,
			Security: security,
			Error:    fmt.Sprintf(format, args...),
		}
	}

	tagSet := make(map[string]struct{}, len(allOutbounds))
	normalizedOutbounds := make([]map[string]any, 0, len(allOutbounds))
	dummyHosts := make(map[string]any)
	bridgedAny := false

	for i, obMap := range allOutbounds {
		if tag, _ := obMap["tag"].(string); tag != "" {
			tagSet[tag] = struct{}{}
		}
		clonedOb := deepCloneMap(obMap)
		if normalizeOutboundForXray(clonedOb, fmt.Sprintf("proxynode%d", i), "", dummyHosts) {
			bridgedAny = true
		}
		normalizedOutbounds = append(normalizedOutbounds, clonedOb)

		if _, err := buildOutboundDetour(clonedOb); err != nil {
			return fail("outbound[%d] %v", i, err)
		}
	}

	if len(allOutbounds) > 1 {
		for i, obMap := range allOutbounds {
			if dp := extractDialerProxy(obMap); dp != "" {
				if _, exists := tagSet[dp]; !exists && dp != "direct" && dp != "block" {
					return fail("outbound[%d] dialerProxy %q does not match any tag in outbounds", i, dp)
				}
			}
		}
	}

	if fullDoc != nil {
		normalizedDoc := deepCloneMap(fullDoc)
		normalizedDoc["outbounds"] = normalizedOutbounds
		if len(dummyHosts) > 0 {
			dnsObj := ensureNestedMap(normalizedDoc, "dns")
			for k, v := range dummyHosts {
				setDNSHost(dnsObj, k, fmt.Sprint(v))
			}
		}
		normBytes, err := json.Marshal(normalizedDoc)
		if err != nil {
			return fail("full Xray config marshal error: %v", err)
		}
		var xrayCfg conf.Config
		if err := json.Unmarshal(normBytes, &xrayCfg); err != nil {
			return fail("full Xray config parse error: %v", err)
		}
		if _, err := xrayCfg.Build(); err != nil {
			return fail("full Xray config build error: %v", err)
		}
	}

	var parts []string
	if protocol != "" {
		parts = append(parts, strings.ToUpper(protocol))
	}
	if network != "" && network != protocol {
		parts = append(parts, strings.ToUpper(network))
	}
	if security != "" && security != "none" {
		parts = append(parts, strings.ToUpper(security))
	} else if bridgedAny {
		parts = append(parts, "no-TLS bridged")
	}
	if len(allOutbounds) > 1 {
		parts = append(parts, fmt.Sprintf("%d outbounds", len(allOutbounds)))
	}

	return ValidationResult{
		Valid:    true,
		Protocol: protocol,
		Network:  network,
		Security: security,
		Summary:  strings.Join(parts, " · "),
	}
}

