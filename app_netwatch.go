package main

import (
	"context"
	"time"
)

// startNetworkWatcher monitors the physical network adapter for gateway or IP changes.
func (a *AppService) startNetworkWatcher(ctx context.Context, profileID string) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	var lastGateway string
	var lastIP string

	if info, err := a.tunMgr.GetPhysicalAdapterInfo(); err == nil {
		lastGateway = info.Gateway
		if info.LanIP != nil {
			lastIP = info.LanIP.String()
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.mu.RLock()
			connected := a.connected
			mode := a.activeMode
			a.mu.RUnlock()

			if !connected || !isTunMode(mode) {
				return
			}

			info, err := a.tunMgr.GetPhysicalAdapterInfo()
			if err != nil || info.Gateway == "" || info.LanIP == nil || info.LanIP.IsUnspecified() {
				continue
			}

			currentIP := info.LanIP.String()
			currentGateway := info.Gateway

			if lastGateway == "" {
				lastGateway = currentGateway
				lastIP = currentIP
				continue
			}

			if currentGateway != lastGateway || currentIP != lastIP {
				a.log("Network change detected (Gateway: %s -> %s, IP: %s -> %s). Re-syncing connection...",
					lastGateway, currentGateway, lastIP, currentIP)

				lastGateway = currentGateway
				lastIP = currentIP

				a.tunMgr.UpdatePhysicalAdapter(currentGateway, info.LanIP, info.InterfaceIndex)

				if profileID != "" {
					a.mu.Lock()
					if ctx.Err() == nil && a.connected && a.activeProfileID == profileID && isTunMode(a.activeMode) {
						if profile := a.store.GetProfile(profileID); profile != nil {
							if fullConfig, _, err := a.buildProfileConfig(profile, currentIP); err == nil {
								_ = a.xrayMgr.Start(fullConfig)
								a.log("Xray re-bound to new physical IP: %s", currentIP)
							}
						}
					}
					a.mu.Unlock()
				}
			}
		}
	}
}
