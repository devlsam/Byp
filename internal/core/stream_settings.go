package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type streamSettingsInput struct {
	Protocol             string
	Server               string
	Password             string
	Network              string
	HeaderType           string
	Path                 string
	HostHeader           string
	ServiceName          string
	GrpcAuthority        string
	GrpcMultiMode        bool
	XhttpMode            string
	XhttpExtraJSON       string
	KcpMTU               int
	KcpTTI               int
	WsHeartbeat          int
	Security             string
	ServerName           string
	ALPN                 string
	Fingerprint          string
	ECHConfigList        string
	PinnedPeerCertSha256 string
	VerifyPeerCertByName string
	PublicKey            string
	ShortID              string
	SpiderX              string
	Mldsa65Verify        string
	DialerProxy          string
	TcpFastOpen          bool
	TcpKeepAliveInterval int
	TcpCongestion        string
	DomainStrategy       string
	FinalMaskJSON        string
	Hy2ObfsPassword      string
	Hy2Ports             string
	Hy2HopInterval       int
	Hy2UpMbps            string
	Hy2DownMbps          string
	OmitEmptyPaths       bool
	DefaultRealityFP     string
}

func normalizeTransportName(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "websocket":
		return "ws"
	case "gun":
		return "grpc"
	case "mkcp":
		return "kcp"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// buildStreamSettings constructs Xray v26-compliant streamSettings from normalized parameters.
// allowInsecure is intentionally omitted because xray-core v26 rejects it at Build() time;
// verifyPeerCertByName and pinnedPeerCertSha256 are supported instead.
func buildStreamSettings(in streamSettingsInput) (map[string]any, error) {
	proto := strings.ToLower(strings.TrimSpace(in.Protocol))
	netType := normalizeTransportName(in.Network)
	isTransportless := proto == "wireguard" || proto == "freedom"

	switch proto {
	case "hysteria":
		netType = "hysteria"
	case "masque":
		netType = "masque"
	case "wireguard", "freedom":
		hasSockoptOrMask := in.DialerProxy != "" ||
			in.TcpFastOpen ||
			in.TcpKeepAliveInterval > 0 ||
			in.TcpCongestion != "" ||
			(proto != "freedom" && in.DomainStrategy != "") ||
			strings.TrimSpace(in.FinalMaskJSON) != ""
		if !hasSockoptOrMask {
			return nil, nil
		}
		netType = ""
	default:
		if netType == "" {
			netType = "raw"
		}
	}

	sec := strings.ToLower(strings.TrimSpace(in.Security))
	if sec == "" && !isTransportless {
		if proto == "trojan" || proto == "hysteria" || proto == "masque" {
			sec = "tls"
		} else {
			sec = "none"
		}
	}

	stream := map[string]any{}
	if netType != "" {
		stream["network"] = netType
		stream["security"] = sec
	}

	sni := strings.TrimSpace(in.ServerName)
	if sni == "" && (sec == "tls" || sec == "reality") {
		sni = in.Server
	}

	if netType != "" {
		applySecuritySettings(stream, in, sec, sni)
		if err := applyTransportSettings(stream, in, netType, sni); err != nil {
			return nil, err
		}
	}

	if err := applyFinalMaskSettings(stream, in, proto); err != nil {
		return nil, err
	}

	applySockoptSettings(stream, in, proto)
	if len(stream) == 0 {
		return nil, nil
	}
	return stream, nil
}

func applySecuritySettings(stream map[string]any, in streamSettingsInput, sec, sni string) {
	switch sec {
	case "tls":
		tlsMap := map[string]any{}
		if sni != "" {
			tlsMap["serverName"] = sni
		}
		if in.Fingerprint != "" {
			tlsMap["fingerprint"] = in.Fingerprint
		}
		if alpn := splitCleanCSV(in.ALPN); len(alpn) > 0 {
			tlsMap["alpn"] = alpn
		}
		if in.ECHConfigList != "" {
			tlsMap["echConfigList"] = in.ECHConfigList
		}
		if in.PinnedPeerCertSha256 != "" {
			tlsMap["pinnedPeerCertSha256"] = in.PinnedPeerCertSha256
		}
		if in.VerifyPeerCertByName != "" {
			tlsMap["verifyPeerCertByName"] = in.VerifyPeerCertByName
		}
		stream["tlsSettings"] = tlsMap

	case "reality":
		fp := in.Fingerprint
		if fp == "" {
			fp = in.DefaultRealityFP
		}
		if fp == "" {
			fp = "chrome"
		}
		realityMap := map[string]any{
			"serverName":  sni,
			"fingerprint": fp,
			"publicKey":   in.PublicKey,
			"shortId":     in.ShortID,
			"spiderX":     in.SpiderX,
		}
		if in.Mldsa65Verify != "" {
			realityMap["mldsa65Verify"] = in.Mldsa65Verify
		}
		stream["realitySettings"] = realityMap
	}
}

func applyTransportSettings(stream map[string]any, in streamSettingsInput, netType, sni string) error {
	switch netType {
	case "raw", "tcp":
		if in.HeaderType == "http" {
			req := map[string]any{}
			if in.Path != "" {
				req["path"] = splitCleanCSV(in.Path)
			}
			if in.HostHeader != "" {
				req["headers"] = map[string]any{"Host": splitCleanCSV(in.HostHeader)}
			}
			stream["rawSettings"] = map[string]any{
				"header": map[string]any{
					"type":    "http",
					"request": req,
				},
			}
		}

	case "ws":
		wsPath := in.Path
		if wsPath == "" {
			wsPath = "/"
		}
		wsHost := in.HostHeader
		if wsHost == "" {
			wsHost = sni
		}
		ws := map[string]any{
			"path": wsPath,
		}
		if wsHost != "" || !in.OmitEmptyPaths {
			ws["host"] = wsHost
		}
		if in.WsHeartbeat > 0 {
			ws["heartbeatPeriod"] = in.WsHeartbeat
		}
		stream["wsSettings"] = ws

	case "httpupgrade":
		hu := map[string]any{}
		if in.Path != "" {
			hu["path"] = in.Path
		}
		if in.HostHeader != "" {
			hu["host"] = in.HostHeader
		}
		stream["httpupgradeSettings"] = hu

	case "xhttp", "splithttp":
		xh := map[string]any{}
		if in.Path != "" {
			xh["path"] = in.Path
		}
		if in.HostHeader != "" {
			xh["host"] = in.HostHeader
		}
		if in.XhttpMode != "" {
			xh["mode"] = in.XhttpMode
		}
		if trimmed := strings.TrimSpace(in.XhttpExtraJSON); trimmed != "" {
			var extraObj any
			if err := json.Unmarshal([]byte(trimmed), &extraObj); err != nil {
				return fmt.Errorf("invalid xhttp extra JSON: %w", err)
			}
			xh["extra"] = extraObj
		}
		stream["xhttpSettings"] = xh

	case "grpc":
		svc := in.ServiceName
		if svc == "" {
			svc = in.Path
		}
		grpc := map[string]any{
			"serviceName": svc,
			"multiMode":   in.GrpcMultiMode,
		}
		if in.GrpcAuthority != "" {
			grpc["authority"] = in.GrpcAuthority
		}
		stream["grpcSettings"] = grpc

	case "kcp":
		kcp := map[string]any{}
		if in.KcpMTU > 0 {
			kcp["mtu"] = in.KcpMTU
		}
		if in.KcpTTI > 0 {
			kcp["tti"] = in.KcpTTI
		}
		if len(kcp) > 0 {
			stream["kcpSettings"] = kcp
		}

	case "hysteria":
		stream["hysteriaSettings"] = map[string]any{
			"version": 2,
			"auth":    in.Password,
		}
	}
	return nil
}

func applyFinalMaskSettings(stream map[string]any, in streamSettingsInput, proto string) error {
	var fm map[string]any
	if trimmed := strings.TrimSpace(in.FinalMaskJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &fm); err != nil {
			return fmt.Errorf("invalid finalmask JSON: %w", err)
		}
	}
	if proto == "hysteria" && fm == nil {
		var udpMasks []map[string]any
		if in.Hy2ObfsPassword != "" {
			udpMasks = append(udpMasks, map[string]any{
				"type":     "salamander",
				"settings": map[string]any{"password": in.Hy2ObfsPassword},
			})
		}
		if in.Hy2Ports != "" {
			interval := in.Hy2HopInterval
			if interval < 5 {
				interval = 30
			}
			udpMasks = append(udpMasks, map[string]any{
				"type": "udphop",
				"settings": map[string]any{
					"mode":        "intervalLocal,intervalRemote",
					"remotePorts": in.Hy2Ports,
					"interval":    interval,
				},
			})
		}
		if len(udpMasks) > 0 || in.Hy2UpMbps != "" || in.Hy2DownMbps != "" {
			fm = map[string]any{}
			if len(udpMasks) > 0 {
				fm["udp"] = udpMasks
			}
			if in.Hy2UpMbps != "" || in.Hy2DownMbps != "" {
				qp := map[string]any{"congestion": "brutal"}
				if in.Hy2UpMbps != "" {
					qp["brutalUp"] = in.Hy2UpMbps
				}
				if in.Hy2DownMbps != "" {
					qp["brutalDown"] = in.Hy2DownMbps
				}
				fm["quicParams"] = qp
			}
		}
	}
	if len(fm) > 0 {
		stream["finalmask"] = fm
	}
	return nil
}

func applySockoptSettings(stream map[string]any, in streamSettingsInput, proto string) {
	sockopt := map[string]any{}
	if in.DialerProxy != "" {
		sockopt["dialerProxy"] = in.DialerProxy
	}
	if in.TcpFastOpen {
		sockopt["tcpFastOpen"] = true
	}
	if in.TcpKeepAliveInterval > 0 {
		sockopt["tcpKeepAliveInterval"] = in.TcpKeepAliveInterval
	}
	if in.TcpCongestion != "" {
		sockopt["tcpCongestion"] = in.TcpCongestion
	}
	// Freedom already carries domainStrategy in outbound settings; don't emit a duplicate in sockopt.
	if in.DomainStrategy != "" && proto != "freedom" {
		sockopt["domainStrategy"] = in.DomainStrategy
	}
	if len(sockopt) > 0 {
		stream["sockopt"] = sockopt
	}
}

func buildFallbackStreamSettings(q url.Values, defaultSNI, defaultSecurity string) map[string]any {
	sni := q.Get("sni")
	if sni == "" {
		sni = q.Get("peer")
	}
	svc := q.Get("serviceName")
	if svc == "" {
		svc = q.Get("service")
	}
	mtu, _ := strconv.Atoi(q.Get("mtu"))
	tti, _ := strconv.Atoi(q.Get("tti"))

	sec := q.Get("security")
	if sec == "" {
		sec = defaultSecurity
	}

	stream, err := buildStreamSettings(streamSettingsInput{
		Server:               defaultSNI,
		Network:              q.Get("type"),
		HeaderType:           q.Get("headerType"),
		Path:                 q.Get("path"),
		HostHeader:           q.Get("host"),
		ServiceName:          svc,
		GrpcAuthority:        q.Get("authority"),
		GrpcMultiMode:        q.Get("mode") == "multi",
		XhttpMode:            q.Get("mode"),
		XhttpExtraJSON:       q.Get("extra"),
		KcpMTU:               mtu,
		KcpTTI:               tti,
		Security:             sec,
		ServerName:           sni,
		ALPN:                 q.Get("alpn"),
		Fingerprint:          q.Get("fp"),
		ECHConfigList:        q.Get("ech"),
		PinnedPeerCertSha256: q.Get("pcs"),
		VerifyPeerCertByName: q.Get("vcn"),
		PublicKey:            q.Get("pbk"),
		ShortID:              q.Get("sid"),
		SpiderX:              q.Get("spx"),
		Mldsa65Verify:        q.Get("pqv"),
		FinalMaskJSON:        q.Get("fm"),
		OmitEmptyPaths:       true,
		DefaultRealityFP:     "chrome",
	})
	if err != nil {
		// Fall back cleanly without invalid query extra/fm JSON.
		stream, _ = buildStreamSettings(streamSettingsInput{
			Server:               defaultSNI,
			Network:              q.Get("type"),
			HeaderType:           q.Get("headerType"),
			Path:                 q.Get("path"),
			HostHeader:           q.Get("host"),
			ServiceName:          svc,
			GrpcAuthority:        q.Get("authority"),
			GrpcMultiMode:        q.Get("mode") == "multi",
			XhttpMode:            q.Get("mode"),
			KcpMTU:               mtu,
			KcpTTI:               tti,
			Security:             sec,
			ServerName:           sni,
			ALPN:                 q.Get("alpn"),
			Fingerprint:          q.Get("fp"),
			ECHConfigList:        q.Get("ech"),
			PinnedPeerCertSha256: q.Get("pcs"),
			VerifyPeerCertByName: q.Get("vcn"),
			PublicKey:            q.Get("pbk"),
			ShortID:              q.Get("sid"),
			SpiderX:              q.Get("spx"),
			Mldsa65Verify:        q.Get("pqv"),
			OmitEmptyPaths:       true,
			DefaultRealityFP:     "chrome",
		})
	}
	return stream
}

