package core

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// parseSocksLink parses socks:// or socks5:// share URIs into an Xray SOCKS outbound.
func parseSocksLink(trimmed string, index int) (map[string]any, error) {
	normalized := trimmed
	if rest, ok := stripSchemePrefix(trimmed, "socks5://"); ok {
		normalized = "socks://" + rest
	}
	return parseProxyLink(normalized, "socks", 0, "", index)
}

// parseHTTPLink parses http:// or https:// proxy URIs into an Xray HTTP outbound.
func parseHTTPLink(trimmed string, index int) (map[string]any, error) {
	defaultPort := 8080
	defaultSec := ""
	if strings.HasPrefix(strings.ToLower(trimmed), "https://") {
		defaultPort = 443
		defaultSec = "tls"
	}
	return parseProxyLink(trimmed, "http", defaultPort, defaultSec, index)
}

func parseProxyLink(trimmed, proto string, defaultPort int, defaultSec string, index int) (map[string]any, error) {
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}

	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("missing %s proxy host", proto)
	}

	var port int
	if u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid %s proxy port", proto)
		}
		port = p
	} else if defaultPort > 0 {
		port = defaultPort
	} else {
		return nil, fmt.Errorf("missing %s proxy port", proto)
	}

	username, password := parseBasicOrBase64UserInfo(u.User)
	tag := urlFragmentTag(u, fmt.Sprintf("%s-%d", proto, index+1))

	settings := map[string]any{
		"address": host,
		"port":    port,
	}
	if username != "" || password != "" {
		settings["user"] = username
		settings["pass"] = password
	}

	ob := map[string]any{
		"protocol": proto,
		"tag":      tag,
		"settings": settings,
	}
	if stream := buildFallbackStreamSettings(u.Query(), host, defaultSec); stream != nil {
		ob["streamSettings"] = stream
	}
	return ob, nil
}

func parseBasicOrBase64UserInfo(user *url.Userinfo) (string, string) {
	if user == nil {
		return "", ""
	}
	if pass, ok := user.Password(); ok {
		return user.Username(), pass
	}
	raw := user.String()
	if raw == "" {
		return "", ""
	}
	if decoded, err := decodeBase64Safe(raw); err == nil {
		if u, p, ok := strings.Cut(string(decoded), ":"); ok {
			return u, p
		}
	}
	return user.Username(), ""
}
