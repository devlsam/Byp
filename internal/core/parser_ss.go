package core

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// parseShadowsocks parses Shadowsocks ss:// links into Xray outbound structures.
func parseShadowsocks(trimmed string, index int) (map[string]any, error) {
	withoutPrefix, ok := stripSchemePrefix(trimmed, "ss://")
	if !ok {
		return nil, fmt.Errorf("invalid shadowsocks scheme")
	}
	tag := fmt.Sprintf("ss-node-%d", index+1)

	if hashIdx := strings.Index(withoutPrefix, "#"); hashIdx != -1 {
		if decodedTag := decodePercentRemark(withoutPrefix[hashIdx+1:]); decodedTag != "" {
			tag = decodedTag
		}
		withoutPrefix = withoutPrefix[:hashIdx]
	}

	if qIdx := strings.Index(withoutPrefix, "?"); qIdx != -1 {
		withoutPrefix = withoutPrefix[:qIdx]
	}

	var credsStr, hostPart string
	if atIdx := strings.LastIndex(withoutPrefix, "@"); atIdx != -1 {
		credsPart := withoutPrefix[:atIdx]
		hostPart = withoutPrefix[atIdx+1:]
		credsStr = credsPart
		if decodedCreds, err := decodeBase64Safe(credsPart); err == nil && strings.Contains(string(decodedCreds), ":") {
			credsStr = string(decodedCreds)
		}
	} else {
		decoded, err := decodeBase64Safe(withoutPrefix)
		if err != nil {
			return nil, fmt.Errorf("invalid shadowsocks base64: %w", err)
		}
		decodedStr := string(decoded)
		atIdx := strings.LastIndex(decodedStr, "@")
		if atIdx == -1 {
			return nil, fmt.Errorf("invalid shadowsocks format: missing @")
		}
		credsStr = decodedStr[:atIdx]
		hostPart = decodedStr[atIdx+1:]
	}

	method, password, _ := strings.Cut(credsStr, ":")
	if method == "" {
		method = "aes-256-gcm"
	}

	host, port, err := parseShadowsocksEndpoint(hostPart)
	if err != nil {
		return nil, err
	}
	if password == "" {
		return nil, fmt.Errorf("shadowsocks URI missing password")
	}

	return map[string]any{
		"protocol": "shadowsocks",
		"tag":      tag,
		"settings": map[string]any{
			"servers": []map[string]any{
				{
					"address":  host,
					"port":     port,
					"method":   method,
					"password": password,
					"uot":      true,
				},
			},
		},
		"streamSettings": map[string]any{
			"network": "tcp",
		},
	}, nil
}

func parseShadowsocksEndpoint(hostPart string) (string, int, error) {
	if h, pStr, err := net.SplitHostPort(strings.TrimSuffix(hostPart, "/")); err == nil {
		port, err := strconv.Atoi(pStr)
		if err != nil || port < 1 || port > 65535 || h == "" {
			return "", 0, fmt.Errorf("invalid shadowsocks endpoint %q", hostPart)
		}
		return strings.Trim(h, "[]"), port, nil
	}
	host := strings.Trim(strings.TrimSuffix(strings.TrimSpace(hostPart), "/"), "[]")
	if host == "" {
		return "", 0, fmt.Errorf("shadowsocks URI missing host")
	}
	return host, 8388, nil
}
