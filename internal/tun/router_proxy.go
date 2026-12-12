package tun

import (
	"context"
	"fmt"
	"math/bits"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	M "github.com/xjasonlyu/tun2socks/v2/metadata"
	"github.com/xjasonlyu/tun2socks/v2/proxy"
	"github.com/xjasonlyu/tun2socks/v2/proxy/socks5"
	"golang.org/x/sys/windows"
)

var (
	activeRouterMu sync.Mutex
	activeRouter   *SplitRouterProxy
	selfPID        = uint32(os.Getpid())
)

func init() {
	// Register the custom "split-router" protocol in tun2socks.
	proxy.RegisterProtocol("split-router", func(u *url.URL) (proxy.Proxy, error) {
		socksAddr := u.Host
		s5, err := socks5.New(socksAddr, "", "")
		if err != nil {
			return nil, fmt.Errorf("failed to create socks5 backend: %w", err)
		}

		activeRouterMu.Lock()
		defer activeRouterMu.Unlock()

		if activeRouter == nil {
			activeRouter = &SplitRouterProxy{
				socks5Proxy: s5,
				mode:        "all",
			}
		} else {
			activeRouter.setSocks5Proxy(s5)
		}
		return activeRouter, nil
	})
}

// SplitRouterProxy implements tun2socks proxy.Proxy with Per-App Split Tunneling.
type SplitRouterProxy struct {
	mu              sync.RWMutex
	socks5Proxy     proxy.Proxy
	mode            string              // "all", "whitelist", "blacklist"
	normalizedApps  map[string]struct{} // Pre-compiled O(1) lookup map
	physicalLanIP   net.IP
	physicalIfIndex int
	netOrderIfIndex int
}

func (r *SplitRouterProxy) setSocks5Proxy(p proxy.Proxy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.socks5Proxy = p
}

// UpdateConfig dynamically updates split tunneling rules and physical adapter binding.
func (r *SplitRouterProxy) UpdateConfig(mode string, apps []string, lanIP net.IP, ifIndex int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.mode = normalizeSplitMode(mode)

	norm := make(map[string]struct{}, len(apps)*2)
	for _, app := range apps {
		appTrimmed := strings.ToLower(strings.TrimSpace(app))
		if appTrimmed == "" {
			continue
		}
		norm[appTrimmed] = struct{}{}
		norm[strings.ToLower(filepath.Base(appTrimmed))] = struct{}{}
	}
	r.normalizedApps = norm

	r.physicalLanIP = lanIP
	if ifIndex > 0 {
		r.physicalIfIndex = ifIndex
		r.netOrderIfIndex = int(bits.ReverseBytes32(uint32(ifIndex)))
	} else {
		r.physicalIfIndex = 0
		r.netOrderIfIndex = 0
	}
}

// SetGlobalSplitConfig sets config on the active router if running.
func SetGlobalSplitConfig(mode string, apps []string, lanIP net.IP, ifIndex int) {
	activeRouterMu.Lock()
	defer activeRouterMu.Unlock()

	if activeRouter == nil {
		activeRouter = &SplitRouterProxy{}
	}
	activeRouter.UpdateConfig(mode, apps, lanIP, ifIndex)
}

type RouteAction int

const (
	ActionDrop RouteAction = iota
	ActionDirect
	ActionProxy
)

func (r *SplitRouterProxy) routeDecision(metadata *M.Metadata) RouteAction {
	r.mu.RLock()
	mode := r.mode
	norm := r.normalizedApps
	r.mu.RUnlock()

	network := "tcp"
	if metadata.Network == M.UDP {
		network = "udp"
	}

	exeName, exePath, pid := ResolveProcessByPort(network, metadata.SrcPort)

	// Anti-loopback: always drop self and core-engine traffic before any fast-path rules.
	if pid == selfPID {
		return ActionDrop
	}
	lowerExe := strings.ToLower(exeName)
	if lowerExe == "xray.exe" || lowerExe == "v2ray.exe" || lowerExe == "sing-box.exe" || lowerExe == "byp.exe" {
		return ActionDrop
	}

	// Fast-path DNS Rule (Port 53): in Whitelist mode, proxy external app DNS queries.
	if metadata.DstPort == 53 && mode == "whitelist" {
		return ActionProxy
	}

	if mode == "" || mode == "all" {
		return ActionProxy
	}

	matched := matchAppFast(exeName, exePath, norm)

	switch mode {
	case "whitelist":
		if matched {
			return ActionProxy
		}
		return ActionDirect
	case "blacklist":
		if matched {
			return ActionDirect
		}
		return ActionProxy
	default:
		return ActionProxy
	}
}

func matchAppFast(exeName, exePath string, norm map[string]struct{}) bool {
	if len(norm) == 0 {
		return false
	}
	if exeName != "" {
		if _, ok := norm[strings.ToLower(exeName)]; ok {
			return true
		}
	}
	if exePath != "" {
		if _, ok := norm[strings.ToLower(exePath)]; ok {
			return true
		}
	}
	return false
}

// DialContext handles TCP connections entering the TUN interface.
func (r *SplitRouterProxy) DialContext(ctx context.Context, metadata *M.Metadata) (net.Conn, error) {
	switch r.routeDecision(metadata) {
	case ActionDrop:
		return nil, net.ErrClosed
	case ActionProxy:
		r.mu.RLock()
		s5 := r.socks5Proxy
		r.mu.RUnlock()
		if s5 != nil {
			return s5.DialContext(ctx, metadata)
		}
		return nil, fmt.Errorf("socks5 proxy backend unavailable")
	case ActionDirect:
		return r.dialDirectTCP(ctx, metadata)
	default:
		return nil, net.ErrClosed
	}
}

func directSocketControl(ifIndex, netOrderVal int) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) {
			handle := windows.Handle(fd)
			const ipUnicastIf = 31
			const ipv6UnicastIf = 31
			_ = windows.SetsockoptInt(handle, windows.IPPROTO_IP, ipUnicastIf, netOrderVal)
			_ = windows.SetsockoptInt(handle, windows.IPPROTO_IPV6, ipv6UnicastIf, ifIndex)

			const sockBufSize = 256 * 1024
			_ = windows.SetsockoptInt(handle, windows.SOL_SOCKET, windows.SO_RCVBUF, sockBufSize)
			_ = windows.SetsockoptInt(handle, windows.SOL_SOCKET, windows.SO_SNDBUF, sockBufSize)
		})
	}
}

func (r *SplitRouterProxy) dialDirectTCP(ctx context.Context, metadata *M.Metadata) (net.Conn, error) {
	r.mu.RLock()
	lanIP := r.physicalLanIP
	ifIndex := r.physicalIfIndex
	netOrderVal := r.netOrderIfIndex
	r.mu.RUnlock()

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	isIPv6Dest := metadata.DstIP.IsValid() && metadata.DstIP.Is6()
	if !isIPv6Dest && lanIP != nil && !lanIP.IsUnspecified() && lanIP.To4() != nil {
		dialer.LocalAddr = &net.TCPAddr{IP: lanIP}
	}

	if ifIndex > 0 {
		dialer.Control = directSocketControl(ifIndex, netOrderVal)
	}

	return dialer.DialContext(ctx, "tcp", metadata.DestinationAddress())
}

// DialUDP handles UDP sessions entering the TUN interface.
func (r *SplitRouterProxy) DialUDP(metadata *M.Metadata) (net.PacketConn, error) {
	switch r.routeDecision(metadata) {
	case ActionDrop:
		return nil, net.ErrClosed
	case ActionProxy:
		r.mu.RLock()
		s5 := r.socks5Proxy
		r.mu.RUnlock()
		if s5 != nil {
			return s5.DialUDP(metadata)
		}
		return nil, fmt.Errorf("socks5 proxy backend unavailable")
	case ActionDirect:
		return r.listenDirectUDP()
	default:
		return nil, net.ErrClosed
	}
}

func (r *SplitRouterProxy) listenDirectUDP() (net.PacketConn, error) {
	r.mu.RLock()
	lanIP := r.physicalLanIP
	ifIndex := r.physicalIfIndex
	netOrderVal := r.netOrderIfIndex
	r.mu.RUnlock()

	bindAddr := "0.0.0.0:0"
	if lanIP != nil && !lanIP.IsUnspecified() && lanIP.To4() != nil {
		bindAddr = fmt.Sprintf("%s:0", lanIP.String())
	}

	lc := net.ListenConfig{}
	if ifIndex > 0 {
		lc.Control = directSocketControl(ifIndex, netOrderVal)
	}

	pc, err := lc.ListenPacket(context.Background(), "udp4", bindAddr)
	if err != nil {
		return nil, err
	}

	return &directPacketConn{PacketConn: pc}, nil
}

type directPacketConn struct {
	net.PacketConn
}

func (pc *directPacketConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	if udpAddr, ok := addr.(*net.UDPAddr); ok {
		return pc.PacketConn.WriteTo(b, udpAddr)
	}

	if apHolder, ok := addr.(interface{ AddrPort() netip.AddrPort }); ok {
		return pc.PacketConn.WriteTo(b, net.UDPAddrFromAddrPort(apHolder.AddrPort()))
	}

	if ap, err := netip.ParseAddrPort(addr.String()); err == nil {
		return pc.PacketConn.WriteTo(b, net.UDPAddrFromAddrPort(ap))
	}

	udpAddr, err := net.ResolveUDPAddr("udp", addr.String())
	if err != nil {
		return 0, err
	}
	return pc.PacketConn.WriteTo(b, udpAddr)
}
