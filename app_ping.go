package main

import (
	"fmt"
	"time"

	"changeme/internal/core"
)

const (
	pingProbeURL    = "http://www.gstatic.com/generate_204"
	pingFallbackURL = "http://cp.cloudflare.com/generate_204"
)

// PingConnection measures live warm 1-RTT latency through the active connection (Google with Cloudflare fallback).
func (a *AppService) PingConnection() (ConnectionPingEvent, error) {
	a.mu.RLock()
	connected := a.connected
	activeMode := a.activeMode
	gen := a.connGen
	a.mu.RUnlock()

	if !connected {
		return ConnectionPingEvent{Ping: -1}, fmt.Errorf("not connected")
	}

	settings := a.store.GetSettings()
	var proxyAddr string
	if activeMode == "upstream" {
		upHost, upPort := normalizedUpstream(settings)
		proxyAddr = fmt.Sprintf("socks5://%s:%d", upHost, upPort)
	} else {
		proxyAddr = fmt.Sprintf("socks5://127.0.0.1:%d", settings.SocksPort)
	}

	delay, host, err := core.MeasureLiveConnectionDelay(pingProbeURL, pingFallbackURL, proxyAddr, 6*time.Second)

	a.mu.RLock()
	stillSame := a.connected && a.connGen == gen
	a.mu.RUnlock()

	ev := ConnectionPingEvent{Ping: delay, Host: host}
	if err != nil || delay <= 0 {
		ev.Ping = -1
	}
	if stillSame && a.app != nil {
		a.app.Event.Emit("connection:ping", ev)
	}
	return ev, nil
}

// PingProfile tests real end-to-end latency for an individual profile via Xray-core.
func (a *AppService) PingProfile(profileID string) (int64, error) {
	profile := a.store.GetProfile(profileID)
	if profile == nil {
		return -1, fmt.Errorf("profile not found: %s", profileID)
	}

	a.mu.RLock()
	isActive := a.connected && a.activeProfileID == profileID
	a.mu.RUnlock()

	settings := a.store.GetSettings()
	var ping int64 = -1

	if isActive {
		if delay, err := a.xrayMgr.MeasureActiveDelay(pingProbeURL, settings.SocksPort); err == nil && delay > 0 {
			ping = delay
		}
	} else {
		chainOutbounds, _, _ := a.resolveProfileChain(profile)
		res := a.xrayMgr.MeasureOutboundsBatch(
			[]core.PingTarget{
				{
					ID:             profile.ID,
					OutboundJSON:   profile.OutboundJSON,
					ChainOutbounds: chainOutbounds,
				},
			},
			pingProbeURL,
			6*time.Second,
			nil,
		)
		if val, ok := res[profile.ID]; ok {
			ping = val
		}
	}

	_ = a.store.UpdateProfilePing(profileID, ping, true)
	if a.app != nil {
		a.app.Event.Emit("profile:ping", PingEvent{ID: profileID, Ping: ping})
	}
	return ping, nil
}

// PingAllProfiles tests real end-to-end latency across all profiles using batched isolated Xray instances.
func (a *AppService) PingAllProfiles() map[string]int64 {
	profiles := a.store.GetProfiles()
	results := make(map[string]int64, len(profiles))
	if len(profiles) == 0 {
		return results
	}

	a.mu.RLock()
	connected := a.connected
	activeID := a.activeProfileID
	a.mu.RUnlock()
	settings := a.store.GetSettings()

	var batchTargets []core.PingTarget
	for i := range profiles {
		p := profiles[i]
		if connected && p.ID == activeID {
			var ping int64 = -1
			if delay, err := a.xrayMgr.MeasureActiveDelay(pingProbeURL, settings.SocksPort); err == nil && delay > 0 {
				ping = delay
			}
			results[p.ID] = ping
			_ = a.store.UpdateProfilePing(p.ID, ping, false)
			if a.app != nil {
				a.app.Event.Emit("profile:ping", PingEvent{ID: p.ID, Ping: ping})
			}
			continue
		}

		chainOutbounds, _, _ := a.resolveProfileChain(&p)
		batchTargets = append(batchTargets, core.PingTarget{
			ID:             p.ID,
			OutboundJSON:   p.OutboundJSON,
			ChainOutbounds: chainOutbounds,
		})
	}

	if len(batchTargets) > 0 {
		batchRes := a.xrayMgr.MeasureOutboundsBatch(batchTargets, pingProbeURL, 6*time.Second, func(id string, ping int64) {
			_ = a.store.UpdateProfilePing(id, ping, false)
			if a.app != nil {
				a.app.Event.Emit("profile:ping", PingEvent{ID: id, Ping: ping})
			}
		})
		for id, ping := range batchRes {
			results[id] = ping
		}
	}

	_ = a.store.Save()
	return results
}
