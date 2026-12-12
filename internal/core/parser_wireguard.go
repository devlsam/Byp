package core

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// parseWireGuardLink parses wg:// or wireguard:// share URIs into an Xray WireGuard outbound.
func parseWireGuardLink(trimmed string, index int) (map[string]any, error) {
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid wireguard URI: %w", err)
	}

	// Do NOT run QueryUnescape on u.User.Username(), which would corrupt '+' in Base64 keys.
	secretKey := ""
	if u.User != nil {
		secretKey = u.User.Username()
		if secretKey == "" {
			secretKey = u.User.String()
		}
	}
	q := u.Query()
	if secretKey == "" {
		secretKey = q.Get("secretKey")
	}

	pubKey := q.Get("publickey")
	if pubKey == "" {
		pubKey = q.Get("publicKey")
	}
	psk := q.Get("presharedkey")
	if psk == "" {
		psk = q.Get("preSharedKey")
	}
	addrStr := q.Get("address")
	if addrStr == "" {
		addrStr = "172.16.0.2/32"
	}
	addresses := splitCleanCSV(addrStr)

	mtu := 1420
	if mtuStr := q.Get("mtu"); mtuStr != "" {
		if parsed, err := strconv.Atoi(mtuStr); err == nil && parsed > 0 {
			mtu = parsed
		}
	}

	keepAlive := 0
	if kaStr := q.Get("keepalive"); kaStr != "" {
		if parsed, err := strconv.Atoi(kaStr); err == nil && parsed > 0 {
			keepAlive = parsed
		}
	}

	reserved := parseReservedBytes(q.Get("reserved"))

	host := u.Hostname()
	if host == "" || secretKey == "" || pubKey == "" {
		return nil, fmt.Errorf("invalid wireguard URI: missing host, private key, or public key")
	}
	portNum, err := parsePortOrDefault(u.Port(), 51820)
	if err != nil {
		return nil, err
	}
	endpoint := net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(portNum))

	tag := urlFragmentTag(u, fmt.Sprintf("wg-%d", index+1))

	return buildWireGuardOutboundMap(tag, secretKey, pubKey, psk, endpoint, addresses, mtu, keepAlive, reserved), nil
}

// parseWireGuardINI parses standard WireGuard .conf INI configuration files into an Xray WireGuard outbound.
func parseWireGuardINI(text string) (map[string]any, error) {
	var (
		section    string
		secretKey  string
		addresses  []string
		mtu        = 1420
		pubKey     string
		psk        string
		endpoint   string
		allowedIPs []string
		keepAlive  int
		reserved   []int
		tag        = "wireguard-conf"
	)

	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			if strings.HasPrefix(line, "# Name") || strings.HasPrefix(line, "#Name") {
				if _, v, ok := strings.Cut(line, "="); ok {
					tag = strings.TrimSpace(v)
				}
			}
			continue
		}
		// Strip inline comments
		if idx := strings.IndexAny(line, "#;"); idx > 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)

		switch section {
		case "interface":
			switch key {
			case "privatekey":
				secretKey = val
			case "address":
				addresses = append(addresses, splitCleanCSV(val)...)
			case "mtu":
				if parsed, err := strconv.Atoi(val); err == nil && parsed > 0 {
					mtu = parsed
				}
			case "reserved":
				reserved = append(reserved, parseReservedBytes(val)...)
			}
		case "peer":
			switch key {
			case "publickey":
				pubKey = val
			case "presharedkey":
				psk = val
			case "endpoint":
				endpoint = val
			case "allowedips":
				allowedIPs = append(allowedIPs, splitCleanCSV(val)...)
			case "persistentkeepalive":
				if parsed, err := strconv.Atoi(val); err == nil && parsed > 0 {
					keepAlive = parsed
				}
			}
		}
	}

	if secretKey == "" || pubKey == "" || endpoint == "" {
		return nil, fmt.Errorf("invalid WireGuard .conf: PrivateKey, PublicKey, and Endpoint are required")
	}
	if len(addresses) == 0 {
		addresses = []string{"172.16.0.2/32"}
	}

	ob := buildWireGuardOutboundMap(tag, secretKey, pubKey, psk, endpoint, addresses, mtu, keepAlive, reserved)
	if len(allowedIPs) > 0 {
		settings := ob["settings"].(map[string]any)
		peers := settings["peers"].([]map[string]any)
		peers[0]["allowedIPs"] = allowedIPs
	}
	return ob, nil
}

func buildWireGuardOutboundMap(
	tag, secretKey, pubKey, psk, endpoint string,
	addresses []string,
	mtu, keepAlive int,
	reserved []int,
) map[string]any {
	peer := map[string]any{
		"publicKey": pubKey,
		"endpoint":  endpoint,
	}
	if psk != "" {
		peer["preSharedKey"] = psk
	}
	if keepAlive > 0 {
		peer["keepAlive"] = keepAlive
	}

	settings := map[string]any{
		"noKernelTun": true,
		"secretKey":   secretKey,
		"address":     addresses,
		"peers":       []map[string]any{peer},
	}
	if mtu > 0 {
		settings["mtu"] = mtu
	}
	if len(reserved) > 0 {
		settings["reserved"] = reserved
	}

	return map[string]any{
		"protocol": "wireguard",
		"tag":      tag,
		"settings": settings,
	}
}
