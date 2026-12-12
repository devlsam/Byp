package tun

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	TunInterfaceName = "BYP-TUN"
	// RFC 2544 benchmark transit subnet avoids collisions with 10.x.x.x or 192.168.x.x LANs.
	TunIP      = "198.18.0.2"
	TunMask    = "255.255.0.0"
	TunGateway = "198.18.0.1"

	createNoWindow = 0x08000000
)

type routeEntry struct {
	Gateway   string
	Interface string
	Metric    int
}

type PhysicalAdapterInfo struct {
	Gateway        string
	LanIP          net.IP
	InterfaceIndex int
}

// silentCommand creates an exec.Cmd configured with CREATE_NO_WINDOW so no CMD windows flash.
func silentCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return cmd
}

func findInterfaceIndexByIP(ip net.IP) int {
	if ip == nil {
		return 0
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return 0
	}
	for _, ifi := range ifaces {
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if addrIP, _, err := net.ParseCIDR(a.String()); err == nil && addrIP.Equal(ip) {
				return ifi.Index
			}
		}
	}
	return 0
}

func resolveServerIPs(serverHost string) []string {
	trimmed := strings.Trim(strings.TrimSpace(serverHost), "[]")
	if trimmed == "" {
		return nil
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return []string{v4.String()}
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", trimmed)
	if err != nil {
		return nil
	}
	var serverIPs []string
	seen := make(map[string]bool)
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			s := v4.String()
			if !seen[s] {
				seen[s] = true
				serverIPs = append(serverIPs, s)
			}
		}
	}
	return serverIPs
}

func appendUniqueString(slice []string, item string) []string {
	if item == "" {
		return slice
	}
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	return append(slice, item)
}

func deleteLegacyTunRoutes() {
	_ = silentCommand("route", "delete", "0.0.0.0", "mask", "128.0.0.0", TunGateway).Run()
	_ = silentCommand("route", "delete", "128.0.0.0", "mask", "128.0.0.0", TunGateway).Run()
	_ = silentCommand("route", "delete", "0.0.0.0", "mask", "0.0.0.0", TunGateway).Run()
}

func (t *TunManager) getPhysicalAdapterInfo() (PhysicalAdapterInfo, error) {
	out, err := silentCommand("route", "print", "0.0.0.0").Output()
	if err != nil {
		return PhysicalAdapterInfo{}, fmt.Errorf("failed to execute route print: %w", err)
	}

	lines := strings.Split(string(out), "\n")
	var candidates []routeEntry

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "0.0.0.0" || fields[1] != "0.0.0.0" {
			continue
		}
		gw := fields[2]
		iface := fields[3]
		metric, err := strconv.Atoi(fields[4])
		if err != nil {
			continue
		}

		gwIP := net.ParseIP(gw)
		if gwIP == nil || gwIP.IsUnspecified() || gwIP.IsLoopback() {
			continue
		}

		// Ignore virtual VPN gateways and transit subnets.
		if strings.HasPrefix(gw, "10.255.") || strings.HasPrefix(gw, "172.19.") || strings.HasPrefix(gw, "198.18.") || strings.HasPrefix(gw, "198.19.") {
			continue
		}
		if strings.HasPrefix(iface, "198.18.") || strings.HasPrefix(iface, "198.19.") {
			continue
		}

		candidates = append(candidates, routeEntry{
			Gateway:   gw,
			Interface: iface,
			Metric:    metric,
		})
	}

	if len(candidates) == 0 {
		return PhysicalAdapterInfo{}, fmt.Errorf("no physical default gateway found in routing table")
	}

	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.Metric < best.Metric {
			best = c
		}
	}

	lanIP := net.ParseIP(best.Interface)
	ifIndex := findInterfaceIndexByIP(lanIP)

	return PhysicalAdapterInfo{
		Gateway:        best.Gateway,
		LanIP:          lanIP,
		InterfaceIndex: ifIndex,
	}, nil
}

