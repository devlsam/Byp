package core

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// BuildOutboundFromParams constructs a valid Xray v26 outbound JSON object from structured parameters.
func BuildOutboundFromParams(p CustomOutboundParams) (map[string]any, error) {
	proto := strings.ToLower(strings.TrimSpace(p.Protocol))
	if proto == "" {
		proto = "vless"
	}
	tag := strings.TrimSpace(p.Name)
	if tag == "" {
		tag = fmt.Sprintf("%s-node", proto)
	}

	ob := map[string]any{
		"protocol": proto,
		"tag":      tag,
	}

	switch proto {
	case "vless":
		enc := strings.TrimSpace(p.Encryption)
		if enc == "" {
			enc = "none"
		}
		settings := map[string]any{
			"address":    p.Server,
			"port":       p.Port,
			"id":         p.UUID,
			"encryption": enc,
		}
		if p.Flow != "" && p.Flow != "none" {
			settings["flow"] = p.Flow
		}
		ob["settings"] = settings

	case "vmess":
		sec := strings.TrimSpace(p.Method)
		if sec == "" {
			sec = "auto"
		}
		ob["settings"] = map[string]any{
			"address":  p.Server,
			"port":     p.Port,
			"id":       p.UUID,
			"security": sec,
		}

	case "trojan":
		ob["settings"] = map[string]any{
			"address":  p.Server,
			"port":     p.Port,
			"password": p.Password,
		}

	case "shadowsocks":
		m := strings.TrimSpace(p.Method)
		if m == "" {
			m = "aes-256-gcm"
		}
		ob["settings"] = map[string]any{
			"address":  p.Server,
			"port":     p.Port,
			"method":   m,
			"password": p.Password,
			"uot":      p.UOT,
		}

	case "hysteria":
		ob["settings"] = map[string]any{
			"version": 2,
			"address": p.Server,
			"port":    p.Port,
		}

	case "wireguard":
		ep := strings.TrimSpace(p.Server)
		if p.Port > 0 {
			if _, _, err := net.SplitHostPort(ep); err != nil {
				ep = net.JoinHostPort(strings.Trim(ep, "[]"), strconv.Itoa(p.Port))
			}
		}
		addrs := splitCleanCSV(p.WgAddress)
		if len(addrs) == 0 {
			addrs = []string{"172.16.0.2/32"}
		}
		wgOb := buildWireGuardOutboundMap(
			tag,
			p.WgSecretKey,
			p.WgPublicKey,
			p.WgPreSharedKey,
			ep,
			addrs,
			p.WgMTU,
			p.WgKeepAlive,
			parseReservedBytes(p.WgReserved),
		)
		ob["settings"] = wgOb["settings"]

	case "socks", "http":
		settings := map[string]any{
			"address": p.Server,
			"port":    p.Port,
		}
		if p.Username != "" || p.Password != "" {
			settings["user"] = p.Username
			settings["pass"] = p.Password
		}
		ob["settings"] = settings

	case "masque":
		settings := map[string]any{
			"address": p.Server,
			"port":    p.Port,
		}
		if dns := splitCleanCSV(p.MasqueRemoteDNS); len(dns) > 0 {
			settings["remoteDNS"] = dns
		}
		ob["settings"] = settings

	case "freedom":
		settings := map[string]any{}
		if p.DomainStrategy != "" {
			settings["domainStrategy"] = p.DomainStrategy
		}
		ob["settings"] = settings

	default:
		return nil, fmt.Errorf("unsupported protocol: %s", p.Protocol)
	}

	streamSettings, err := buildStreamSettings(streamSettingsInput{
		Protocol:             proto,
		Server:               p.Server,
		Password:             p.Password,
		Network:              p.Network,
		HeaderType:           p.HeaderType,
		Path:                 p.Path,
		HostHeader:           p.HostHeader,
		ServiceName:          p.ServiceName,
		GrpcAuthority:        p.GrpcAuthority,
		GrpcMultiMode:        p.GrpcMultiMode,
		XhttpMode:            p.XhttpMode,
		XhttpExtraJSON:       p.XhttpExtraJSON,
		KcpMTU:               p.KcpMTU,
		KcpTTI:               p.KcpTTI,
		WsHeartbeat:          p.WsHeartbeat,
		Security:             p.Security,
		ServerName:           p.ServerName,
		ALPN:                 p.ALPN,
		Fingerprint:          p.Fingerprint,
		ECHConfigList:        p.ECHConfigList,
		PinnedPeerCertSha256: p.PinnedPeerCertSha256,
		VerifyPeerCertByName: p.VerifyPeerCertByName,
		PublicKey:            p.PublicKey,
		ShortID:              p.ShortID,
		SpiderX:              p.SpiderX,
		Mldsa65Verify:        p.Mldsa65Verify,
		DialerProxy:          p.DialerProxy,
		TcpFastOpen:          p.TcpFastOpen,
		TcpKeepAliveInterval: p.TcpKeepAliveInterval,
		TcpCongestion:        p.TcpCongestion,
		DomainStrategy:       p.DomainStrategy,
		FinalMaskJSON:        p.FinalMaskJSON,
		Hy2ObfsPassword:      p.Hy2ObfsPassword,
		Hy2Ports:             p.Hy2Ports,
		Hy2HopInterval:       p.Hy2HopInterval,
		Hy2UpMbps:            p.Hy2UpMbps,
		Hy2DownMbps:          p.Hy2DownMbps,
		OmitEmptyPaths:       true,
		DefaultRealityFP:     "chrome",
	})
	if err != nil {
		return nil, err
	}
	if len(streamSettings) > 0 {
		ob["streamSettings"] = streamSettings
	}

	if p.MuxEnabled && proto != "wireguard" && proto != "hysteria" && proto != "masque" && proto != "freedom" {
		conc := p.MuxConcurrency
		if conc == 0 {
			conc = 8
		}
		xudp := p.MuxXudpConcurrency
		if xudp == 0 {
			xudp = 16
		}
		ob["mux"] = map[string]any{
			"enabled":         true,
			"concurrency":     conc,
			"xudpConcurrency": xudp,
		}
	}

	return ob, nil
}
