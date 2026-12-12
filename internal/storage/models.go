package storage

import (
	"slices"
	"time"
)

type Profile struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Protocol       string    `json:"protocol"`
	Server         string    `json:"server"`
	Port           int       `json:"port"`
	RawLink        string    `json:"rawLink"`
	OutboundJSON   string    `json:"outboundJson"`
	ChainProfileID string    `json:"chainProfileId,omitempty"`
	Favorite       bool      `json:"favorite,omitempty"`
	Ping           int64     `json:"ping"` // -1 = untested/timeout
	SubscriptionID string    `json:"subscriptionId,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type Subscription struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	SecretKey    string    `json:"secretKey,omitempty"`
	ProfileCount int       `json:"profileCount"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Settings struct {
	Mode                       string   `json:"mode"` // "proxy", "tun", "core", "upstream"
	SocksPort                  int      `json:"socksPort"`
	HttpPort                   int      `json:"httpPort"`
	UpstreamHost               string   `json:"upstreamHost"` // External SOCKS5 upstream host/IP for upstream mode
	UpstreamPort               int      `json:"upstreamPort"` // External SOCKS5 upstream port for upstream mode
	SelectedProfileID          string   `json:"selectedProfileId"`
	AutoConnect                bool     `json:"autoConnect"`
	AutoStart                  bool     `json:"autoStart"`                  // Launch on Windows Startup (default: true)
	AutoCheckUpdates           bool     `json:"autoCheckUpdates"`           // Periodic background update check (default: true)
	AutoCheckUpdatesConfigured bool     `json:"autoCheckUpdatesConfigured"` // tracks migration so default-ON applies once to legacy configs
	AutoCheckUpdateHours       int      `json:"autoCheckUpdateHours"`       // Periodic check interval in hours (1..24, default: 4)
	DnsProvider                string   `json:"dnsProvider"`                // "cloudflare", "google", "quad9", "shecan", "electro", "custom"
	PrimaryDNS                 string   `json:"primaryDns"`                 // e.g. "1.1.1.1"
	SecondaryDNS               string   `json:"secondaryDns"`               // e.g. "1.0.0.1"
	SplitTunnelMode            string   `json:"splitTunnelMode"`            // "all", "whitelist", "blacklist"
	SplitTunnelApps            []string `json:"splitTunnelApps"`            // all configured applications for UI
	SplitDriverApps            []string `json:"splitDriverApps,omitempty"`  // active filtered rules for TUN driver
	SplitGhostLaneApps         []string `json:"splitGhostLaneApps,omitempty"`
	SplitSystemGateway         string   `json:"splitSystemGateway,omitempty"`
	SplitAppRoutes             string   `json:"splitAppRoutes,omitempty"` // JSON string of { [app]: "vpn" | "direct" | "ghost_lane" }

	// TUN Engine & Zeltun Core Options
	TunConfigured          bool   `json:"tunConfigured"`          // marks initialized defaults for legacy migration
	TunConfigVersion       int    `json:"tunConfigVersion"`       // tracks TUN default migrations
	TunEngine              string `json:"tunEngine"`              // "zeltun" | "tun2socks"
	TunMTU                 int    `json:"tunMtu"`                 // 576..9000
	ZeltunBlockQuic        bool   `json:"zeltunBlockQuic"`        // Force HTTP/3 QUIC UDP:443 to TCP TLS
	ZeltunMssClamp         bool   `json:"zeltunMssClamp"`         // Clamp TCP SYN MSS ceiling
	ZeltunTcpMss           int    `json:"zeltunTcpMss"`           // MSS ceiling in bytes (default 1360)
	ZeltunSniSniff         bool   `json:"zeltunSniSniff"`         // Peek TLS ClientHello SNI
	ZeltunBypassLan        bool   `json:"zeltunBypassLan"`        // Keep LAN/private subnets direct
	ZeltunGamingQos        bool   `json:"zeltunGamingQos"`        // Large low-latency UDP buffers for Discord/gaming
	ZeltunCleanDns         bool   `json:"zeltunCleanDns"`         // Intercept UDP:53 DNS inside tunnel
	ZeltunStrictLeak       bool   `json:"zeltunStrictLeak"`       // Never fall back DNS/proxy flows to ISP direct
	ZeltunEnableNrpt       bool   `json:"zeltunEnableNrpt"`       // Enforce NRPT & DisableSmartNameResolution
	ZeltunBlockIpv6        bool   `json:"zeltunBlockIpv6"`        // Blackhole ::/1 IPv6 routes to prevent leaks
	ZeltunUdpTimeoutSec    int    `json:"zeltunUdpTimeoutSec"`    // UDP NAT session idle timeout in seconds
	ZeltunRingMB           int    `json:"zeltunRingMb"`           // Wintun ring buffer capacity in MB (2, 4, 8)
	GhostLanePluginEnabled   bool   `json:"ghostLanePluginEnabled"` // Allow TUN to use installed Ghost Lane split-tunnel driver
	WindowExpanded           bool   `json:"windowExpanded"`
	WindowExpandedConfigured bool   `json:"windowExpandedConfigured"`
	AnalyticsEnabled         bool   `json:"analyticsEnabled"`       // Opt-in anonymous Hush usage analytics (default: false)
}

type StoreData struct {
	Profiles      []Profile      `json:"profiles"`
	Subscriptions []Subscription `json:"subscriptions"`
	Settings      Settings       `json:"settings"`
}

func defaultSettings() Settings {
	return Settings{
		Mode:                       "tun",
		SocksPort:                  10808,
		HttpPort:                   10809,
		UpstreamHost:               "127.0.0.1",
		UpstreamPort:               10808,
		AutoConnect:                false,
		AutoStart:                  true,
		AutoCheckUpdates:           true,
		AutoCheckUpdatesConfigured: true,
		AutoCheckUpdateHours:       4,
		DnsProvider:                "cloudflare",
		PrimaryDNS:                 "1.1.1.1",
		SecondaryDNS:               "1.0.0.1",
		SplitTunnelMode:            "all",
		SplitTunnelApps:            []string{},
		TunConfigured:              true,
		TunConfigVersion:           currentTunConfigVersion,
		TunEngine:                  "zeltun",
		TunMTU:                     1500,
		ZeltunBlockQuic:            true,
		ZeltunMssClamp:             false,
		ZeltunTcpMss:               1360,
		ZeltunSniSniff:             false,
		ZeltunBypassLan:            true,
		ZeltunGamingQos:            true,
		ZeltunCleanDns:             true,
		ZeltunEnableNrpt:           true,
		ZeltunBlockIpv6:            true,
		ZeltunUdpTimeoutSec:        120,
		ZeltunRingMB:               4,
		GhostLanePluginEnabled:     false,
		WindowExpanded:             true,
		WindowExpandedConfigured:   true,
		AnalyticsEnabled:           false,
	}
}

func cloneSettings(st Settings) Settings {
	st.SplitTunnelApps = slices.Clone(st.SplitTunnelApps)
	if st.SplitTunnelApps == nil {
		st.SplitTunnelApps = []string{}
	}
	st.SplitDriverApps = slices.Clone(st.SplitDriverApps)
	st.SplitGhostLaneApps = slices.Clone(st.SplitGhostLaneApps)
	return st
}

