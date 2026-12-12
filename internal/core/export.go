package core

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/xtls/libxray/share"
)

// ExportProfileToShareLink converts a stored outbound (or multi-outbound container) into a standard
// share URI when supported by Xray/libXray, WireGuard wg://, or HTTP/HTTPS proxy links.
func ExportProfileToShareLink(outboundRaw string, profileName string) (string, error) {
	primary, _, _, err := ExtractPrimaryOutbound(outboundRaw)
	if err != nil {
		return "", err
	}

	cloned := make(map[string]any, len(primary))
	for k, v := range primary {
		cloned[k] = v
	}
	exportName := profileName
	if exportName == "" {
		exportName, _ = cloned["tag"].(string)
	} else {
		cloned["tag"] = exportName
	}

	proto, _ := cloned["protocol"].(string)
	switch strings.ToLower(proto) {
	case "wireguard":
		return wireGuardOutboundToShareLink(cloned, exportName)
	case "http":
		return httpOutboundToShareLink(cloned, exportName)
	}

	wrapper := map[string]any{
		"outbounds": []map[string]any{cloned},
	}
	rawBytes, err := json.Marshal(wrapper)
	if err != nil {
		return "", err
	}

	link, err := share.ConvertXrayJsonToShareLinks(rawBytes)
	if err != nil {
		return "", fmt.Errorf("cannot export %q as share link: %w", proto, err)
	}
	return strings.TrimSpace(link), nil
}

func wireGuardOutboundToShareLink(ob map[string]any, name string) (string, error) {
	settings, _ := ob["settings"].(map[string]any)
	if settings == nil {
		return "", fmt.Errorf("missing wireguard settings")
	}
	secretKey, _ := settings["secretKey"].(string)
	peers, ok := asMapSlice(settings["peers"])
	if !ok || len(peers) == 0 {
		return "", fmt.Errorf("missing wireguard peer")
	}
	peer := peers[0]
	endpoint, _ := peer["endpoint"].(string)
	pubKey, _ := peer["publicKey"].(string)
	psk, _ := peer["preSharedKey"].(string)
	keepAlive := extractJSONInt(peer["keepAlive"])
	mtu := extractJSONInt(settings["mtu"])

	u := &url.URL{
		Scheme:   "wg",
		User:     url.User(secretKey),
		Host:     endpoint,
		Fragment: name,
	}
	q := u.Query()
	if pubKey != "" {
		q.Set("publickey", pubKey)
	}
	if psk != "" {
		q.Set("presharedkey", psk)
	}
	if addrs := asStringSlice(settings["address"]); len(addrs) > 0 {
		q.Set("address", strings.Join(addrs, ","))
	}
	if mtu > 0 {
		q.Set("mtu", strconv.Itoa(mtu))
	}
	if keepAlive > 0 {
		q.Set("keepalive", strconv.Itoa(keepAlive))
	}
	if res := asIntSlice(settings["reserved"]); len(res) > 0 {
		parts := make([]string, 0, len(res))
		for _, v := range res {
			parts = append(parts, strconv.Itoa(v))
		}
		q.Set("reserved", strings.Join(parts, ","))
	}
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return u.String(), nil
}

func httpOutboundToShareLink(ob map[string]any, name string) (string, error) {
	host, port := ExtractOutboundEndpoint(ob)
	if host == "" || port <= 0 {
		return "", fmt.Errorf("missing HTTP outbound endpoint")
	}
	settings, _ := ob["settings"].(map[string]any)
	username, _ := settings["user"].(string)
	password, _ := settings["pass"].(string)
	if username == "" && password == "" {
		if servers, ok := asMapSlice(settings["servers"]); ok && len(servers) > 0 {
			if users, ok := asMapSlice(servers[0]["users"]); ok && len(users) > 0 {
				username, _ = users[0]["user"].(string)
				password, _ = users[0]["pass"].(string)
			}
		}
	}

	scheme := "http"
	if stream, ok := ob["streamSettings"].(map[string]any); ok {
		if sec, _ := stream["security"].(string); sec == "tls" {
			scheme = "https"
		}
	}

	u := &url.URL{
		Scheme:   scheme,
		Host:     net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port)),
		Fragment: name,
	}
	if username != "" || password != "" {
		u.User = url.UserPassword(username, password)
	}
	return u.String(), nil
}
