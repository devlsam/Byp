package tun

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/engine"
)

func (t *TunManager) startTun2SocksLocked(
	adapterInfo PhysicalAdapterInfo,
	socksTarget string,
	serverIPs []string,
	opts ZeltunOptions,
	splitMode string,
	splitApps []string,
	dnsPrimary, dnsSecondary string,
) error {
	SetGlobalSplitConfig(splitMode, splitApps, adapterInfo.LanIP, adapterInfo.InterfaceIndex)

	var addedRoutes []string
	seenIP := make(map[string]bool)
	for _, sIP := range serverIPs {
		if sIP == "" || seenIP[sIP] {
			continue
		}
		seenIP[sIP] = true
		_ = silentCommand("route", "delete", sIP).Run()
		if err := silentCommand("route", "add", sIP, "mask", "255.255.255.255", adapterInfo.Gateway, "metric", "1").Run(); err == nil {
			addedRoutes = append(addedRoutes, sIP)
		}
	}

	tunMtu := opts.MTU
	if tunMtu <= 0 {
		tunMtu = 9000
	}
	key := &engine.Key{
		Device:   TunInterfaceName,
		Proxy:    fmt.Sprintf("split-router://%s", socksTarget),
		MTU:      tunMtu,
		LogLevel: "silent",
	}

	engine.Insert(key)
	engine.Start()

	rollback := func(cause error) error {
		deleteLegacyTunRoutes()
		for _, sIP := range addedRoutes {
			_ = silentCommand("route", "delete", sIP).Run()
		}
		engine.Stop()
		ClearPortCache()
		return cause
	}

	// Allow Wintun adapter creation to finish before netsh interface configuration.
	time.Sleep(1 * time.Second)

	if err := silentCommand("netsh", "interface", "ip", "set", "address",
		fmt.Sprintf("name=%s", TunInterfaceName),
		"source=static",
		"addr="+TunIP,
		"mask="+TunMask,
		"gateway="+TunGateway,
	).Run(); err != nil {
		return rollback(fmt.Errorf("failed to configure TUN IP address: %w", err))
	}

	if err := silentCommand("netsh", "interface", "ipv4", "set", "subinterface", TunInterfaceName, fmt.Sprintf("mtu=%d", tunMtu), "store=active").Run(); err != nil {
		return rollback(fmt.Errorf("failed to configure TUN MTU (%d): %w", tunMtu, err))
	}

	primary := strings.TrimSpace(dnsPrimary)
	if primary == "" {
		primary = "1.1.1.1"
	}
	_ = silentCommand("netsh", "interface", "ip", "set", "dns",
		fmt.Sprintf("name=%s", TunInterfaceName),
		"static",
		primary,
		"primary",
	).Run()

	if secondary := strings.TrimSpace(dnsSecondary); secondary != "" {
		_ = silentCommand("netsh", "interface", "ip", "add", "dns",
			fmt.Sprintf("name=%s", TunInterfaceName),
			secondary,
			"index=2",
		).Run()
	}

	if err := silentCommand("route", "add", "0.0.0.0", "mask", "128.0.0.0", TunGateway, "metric", "5").Run(); err != nil {
		return rollback(fmt.Errorf("failed to add primary TUN default route: %w", err))
	}
	if err := silentCommand("route", "add", "128.0.0.0", "mask", "128.0.0.0", TunGateway, "metric", "5").Run(); err != nil {
		return rollback(fmt.Errorf("failed to add secondary TUN default route: %w", err))
	}

	t.stateMu.Lock()
	t.activeGateway = adapterInfo.Gateway
	t.physicalLanIP = adapterInfo.LanIP
	t.physicalIfIndex = adapterInfo.InterfaceIndex
	t.splitMode = splitMode
	t.splitApps = slices.Clone(splitApps)
	t.addedRoutes = addedRoutes
	t.activeEngine = EngineTun2Socks
	t.activeZeltunBackend = ZeltunBackendNone
	t.activeUpstreamTarget = socksTarget
	t.running = true
	t.stateMu.Unlock()
	return nil
}

func (t *TunManager) stopTun2SocksLocked(routes []string) error {
	deleteLegacyTunRoutes()
	for _, sIP := range routes {
		_ = silentCommand("route", "delete", sIP).Run()
	}
	engine.Stop()
	ClearPortCache()

	t.stateMu.Lock()
	t.addedRoutes = []string{}
	t.stateMu.Unlock()
	t.clearActiveStateLocked()
	return nil
}

