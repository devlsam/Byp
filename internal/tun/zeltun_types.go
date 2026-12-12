package tun

const (
	ZeltunOptBlockQuic  uint32 = 1 << 0
	ZeltunOptMssClamp   uint32 = 1 << 1
	ZeltunOptSniSniff   uint32 = 1 << 2
	ZeltunOptBypassLan  uint32 = 1 << 3
	ZeltunOptGamingQos  uint32 = 1 << 4
	ZeltunOptCleanDns   uint32 = 1 << 5
	ZeltunOptStrictLeak uint32 = 1 << 6

	ZeltunModeGlobal  uint8 = 0
	ZeltunModeInclude uint8 = 1
	ZeltunModeExclude uint8 = 2

	ZeltunGhostLaneRecoverAbandoned uint32 = 1 << 0

	EngineZeltun    = "zeltun"
	EngineTun2Socks = "tun2socks"

	ZeltunBackendNone      = ""
	ZeltunBackendWintun    = "wintun"
	ZeltunBackendGhostLane = "ghost_lane"
)

// GhostLaneProbeResult describes the capability and availability of the Ghost Lane split-tunnel driver.
type GhostLaneProbeResult struct {
	Supported bool   `json:"supported"`
	Code      int32  `json:"code"` // 1 = available, 0 = absent, -1 = error, -2 = connected
	Available bool   `json:"available"`
	Message   string `json:"message"`
	Active    bool   `json:"active"`
	Connected bool   `json:"connected"`
}

// ZeltunOptions holds user-configurable tuning knobs for the Rust Zeltun TUN core.
type ZeltunOptions struct {
	Engine         string `json:"engine"`
	MTU            int    `json:"mtu"`
	BlockQuic      bool   `json:"blockQuic"`
	MssClamp       bool   `json:"mssClamp"`
	TcpMss         int    `json:"tcpMss"`
	SniSniff       bool   `json:"sniSniff"`
	BypassLan      bool   `json:"bypassLan"`
	GamingQos      bool   `json:"gamingQos"`
	CleanDns       bool   `json:"cleanDns"`
	StrictAntiLeak bool   `json:"strictAntiLeak"`
	EnableNrpt     bool   `json:"enableNrpt"`
	BlockIpv6      bool   `json:"blockIpv6"`
	UdpTimeoutSec  int    `json:"udpTimeoutSec"`
	RingMB         int    `json:"ringMb"`
	UseGhostLane   bool   `json:"useGhostLane"`
}

// DefaultZeltunOptions returns balanced defaults matching Zeltun's core settings.
func DefaultZeltunOptions() ZeltunOptions {
	return ZeltunOptions{
		Engine:         EngineZeltun,
		MTU:            1500,
		BlockQuic:      true,
		MssClamp:       false,
		TcpMss:         1360,
		SniSniff:       false,
		BypassLan:      true,
		GamingQos:      true,
		CleanDns:       true,
		StrictAntiLeak: false,
		EnableNrpt:     true,
		BlockIpv6:      true,
		UdpTimeoutSec:  120,
		RingMB:         4,
		UseGhostLane:   false,
	}
}

// Normalize clamps user-supplied options into safe bounds.
func (o ZeltunOptions) Normalize() ZeltunOptions {
	if o.Engine != EngineTun2Socks && o.Engine != EngineZeltun {
		o.Engine = EngineZeltun
	}
	if o.MTU < 576 || o.MTU > 9000 {
		if o.Engine == EngineTun2Socks {
			o.MTU = 9000
		} else {
			o.MTU = 1500
		}
	}
	if o.TcpMss < 536 || o.TcpMss > 1460 {
		o.TcpMss = 1360
	}
	if o.UdpTimeoutSec < 10 || o.UdpTimeoutSec > 600 {
		o.UdpTimeoutSec = 120
	}
	if o.RingMB < 1 || o.RingMB > 16 {
		o.RingMB = 4
	}
	return o
}

// Bitmask encodes boolean feature flags into Zeltun's OPT_* FFI bitmask.
func (o ZeltunOptions) Bitmask() uint32 {
	var flags uint32
	if o.BlockQuic {
		flags |= ZeltunOptBlockQuic
	}
	if o.MssClamp {
		flags |= ZeltunOptMssClamp
	}
	if o.SniSniff {
		flags |= ZeltunOptSniSniff
	}
	if o.BypassLan {
		flags |= ZeltunOptBypassLan
	}
	if o.GamingQos {
		flags |= ZeltunOptGamingQos
	}
	if o.CleanDns {
		flags |= ZeltunOptCleanDns
	}
	if o.StrictAntiLeak {
		flags |= ZeltunOptStrictLeak
	}
	return flags
}

// ZeltunStats mirrors the C-ABI ZeltunStatsEx struct returned by zeltun.dll (56 bytes).
type ZeltunStats struct {
	StructSize        uint32 `json:"structSize"`
	IsRunning         uint32 `json:"isRunning"`
	RxBytes           uint64 `json:"rxBytes"`
	TxBytes           uint64 `json:"txBytes"`
	ProxyBytes        uint64 `json:"proxyBytes"`
	DirectBytes       uint64 `json:"directBytes"`
	DroppedPackets    uint64 `json:"droppedPackets"`
	ActiveTcpConns    uint32 `json:"activeTcpConns"`
	ActiveUdpSessions uint32 `json:"activeUdpSessions"`
}

