package core

// TrafficStats holds upload and download metrics for live monitoring.
type TrafficStats struct {
	UploadSpeed   int64 `json:"uploadSpeed"`   // Bytes per second
	DownloadSpeed int64 `json:"downloadSpeed"` // Bytes per second
	TotalUpload   int64 `json:"totalUpload"`   // Total session bytes uploaded
	TotalDownload int64 `json:"totalDownload"` // Total session bytes downloaded
}

// ValidationResult reports the outcome of validating an Xray outbound or full configuration JSON.
type ValidationResult struct {
	Valid    bool   `json:"valid"`
	Error    string `json:"error,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	Network  string `json:"network,omitempty"`
	Security string `json:"security,omitempty"`
	Summary  string `json:"summary,omitempty"`
}

// CustomOutboundParams contains structured fields to build or edit an outbound proxy configuration.
type CustomOutboundParams struct {
	Protocol string `json:"protocol"` // vless, vmess, trojan, shadowsocks, hysteria, wireguard, socks, http, masque, freedom
	Name     string `json:"name"`     // Outbound tag or remark
	Server   string `json:"server"`   // Server host or IP
	Port     int    `json:"port"`     // Server port

	// Auth & Protocol-specific settings
	Password   string `json:"password"`   // Password for trojan, shadowsocks, socks, http, or hysteria2 auth
	Username   string `json:"username"`   // Username for socks or http
	UUID       string `json:"uuid"`       // User UUID for vless or vmess
	Method     string `json:"method"`     // Cipher for shadowsocks or vmess security
	Encryption string `json:"encryption"` // VLESS encryption ("none" or X25519/MLKEM768 string)
	Flow       string `json:"flow"`       // Flow control (e.g. xtls-rprx-vision, xtls-rprx-vision-udp443)
	UOT        bool   `json:"uot"`        // Shadowsocks UDP over TCP

	// WireGuard
	WgSecretKey    string `json:"wgSecretKey"`
	WgPublicKey    string `json:"wgPublicKey"`
	WgPreSharedKey string `json:"wgPreSharedKey"`
	WgAddress      string `json:"wgAddress"` // Comma-separated CIDR addresses
	WgMTU          int    `json:"wgMtu"`
	WgReserved     string `json:"wgReserved"` // Comma-separated bytes e.g. "0,0,0"
	WgKeepAlive    int    `json:"wgKeepAlive"`

	// Hysteria2
	Hy2ObfsPassword string `json:"hy2ObfsPassword"`
	Hy2Ports        string `json:"hy2Ports"`
	Hy2HopInterval  int    `json:"hy2HopInterval"`
	Hy2UpMbps       string `json:"hy2UpMbps"`
	Hy2DownMbps     string `json:"hy2DownMbps"`

	// MASQUE
	MasqueRemoteDNS string `json:"masqueRemoteDns"` // Comma-separated DNS IPs

	// Transport
	Network        string `json:"network"`        // raw, tcp, xhttp, splithttp, httpupgrade, ws, grpc, kcp, hysteria, masque
	HeaderType     string `json:"headerType"`     // none, http (for raw/tcp)
	Path           string `json:"path"`           // Path or gRPC serviceName
	HostHeader     string `json:"hostHeader"`     // Host header
	ServiceName    string `json:"serviceName"`    // gRPC service name (optional alias for Path)
	GrpcAuthority  string `json:"grpcAuthority"`  // gRPC authority
	GrpcMultiMode  bool   `json:"grpcMultiMode"`  // gRPC multiMode
	XhttpMode      string `json:"xhttpMode"`      // auto, packet-up, stream-up, stream-one
	XhttpExtraJSON string `json:"xhttpExtraJson"` // Extra SplitHTTP/XHTTP JSON object
	KcpMTU         int    `json:"kcpMtu"`
	KcpTTI         int    `json:"kcpTti"`
	WsHeartbeat    int    `json:"wsHeartbeat"`

	// Security
	Security             string `json:"security"`             // none, tls, reality
	ServerName           string `json:"serverName"`           // SNI
	ALPN                 string `json:"alpn"`                 // Comma-separated ALPN values (e.g. h2,http/1.1)
	Fingerprint          string `json:"fingerprint"`          // uTLS client fingerprint
	ECHConfigList        string `json:"echConfigList"`        // TLS ECH config list
	PinnedPeerCertSha256 string `json:"pinnedPeerCertSha256"` // TLS certificate pinning SHA256
	VerifyPeerCertByName string `json:"verifyPeerCertByName"` // TLS verify peer cert by name
	PublicKey            string `json:"publicKey"`            // REALITY public key
	ShortID              string `json:"shortId"`              // REALITY short ID
	SpiderX              string `json:"spiderX"`              // REALITY spiderX path
	Mldsa65Verify        string `json:"mldsa65Verify"`        // REALITY post-quantum ML-DSA-65 verify key

	// Anti-Censorship, Mux & Sockopt
	MuxEnabled           bool   `json:"muxEnabled"`
	MuxConcurrency       int    `json:"muxConcurrency"`
	MuxXudpConcurrency   int    `json:"muxXudpConcurrency"`
	TcpFastOpen          bool   `json:"tcpFastOpen"`
	TcpKeepAliveInterval int    `json:"tcpKeepAliveInterval"`
	TcpCongestion        string `json:"tcpCongestion"`
	DomainStrategy       string `json:"domainStrategy"`
	DialerProxy          string `json:"dialerProxy"`
	FinalMaskJSON        string `json:"finalMaskJson"`
}
