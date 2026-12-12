package storage

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const currentTunConfigVersion = 2

// NormalizeUpdateCheckHours clamps the periodic auto-update interval to [1..24] hours (default 4).
func NormalizeUpdateCheckHours(hours int) int {
	if hours <= 0 {
		return 4
	}
	if hours > 24 {
		return 24
	}
	return hours
}

func applyUpdateSettingsDefaults(st *Settings) {
	if !st.AutoCheckUpdatesConfigured {
		st.AutoCheckUpdatesConfigured = true
		st.AutoCheckUpdates = true
	}
	st.AutoCheckUpdateHours = NormalizeUpdateCheckHours(st.AutoCheckUpdateHours)
}

func applyWindowSettingsDefaults(st *Settings) {
	if !st.WindowExpandedConfigured {
		st.WindowExpandedConfigured = true
		st.WindowExpanded = true
	}
}

func applyTunSettingsDefaults(st *Settings) {
	if st.TunEngine != "tun2socks" && st.TunEngine != "zeltun" {
		st.TunEngine = "zeltun"
	}
	if !st.TunConfigured {
		st.TunConfigured = true
		st.TunConfigVersion = currentTunConfigVersion
		if st.TunMTU == 0 {
			if st.TunEngine == "tun2socks" {
				st.TunMTU = 9000
			} else {
				st.TunMTU = 1500
			}
		}
		st.ZeltunBlockQuic = true
		st.ZeltunMssClamp = false
		st.ZeltunTcpMss = 1360
		st.ZeltunSniSniff = false
		st.ZeltunBypassLan = true
		st.ZeltunGamingQos = true
		st.ZeltunCleanDns = true
		st.ZeltunEnableNrpt = true
		st.ZeltunBlockIpv6 = true
		st.ZeltunStrictLeak = false
		st.ZeltunUdpTimeoutSec = 120
		st.ZeltunRingMB = 4
		return
	}
	if st.TunConfigVersion < currentTunConfigVersion {
		// v2 migration: turn off double-sniffing/local MSS clamp that caused browser/Discord stalls
		st.ZeltunSniSniff = false
		st.ZeltunMssClamp = false
		if st.ZeltunUdpTimeoutSec == 0 || st.ZeltunUdpTimeoutSec == 60 {
			st.ZeltunUdpTimeoutSec = 120
		}
		if st.TunEngine == "zeltun" && st.TunMTU == 9000 {
			st.TunMTU = 1500
		}
		st.TunConfigVersion = currentTunConfigVersion
	}
	if st.TunMTU < 576 || st.TunMTU > 9000 {
		st.TunMTU = 1500
	}
	if st.ZeltunTcpMss < 536 || st.ZeltunTcpMss > 1460 {
		st.ZeltunTcpMss = 1360
	}
	if st.ZeltunUdpTimeoutSec < 10 || st.ZeltunUdpTimeoutSec > 600 {
		st.ZeltunUdpTimeoutSec = 120
	}
	if st.ZeltunRingMB < 1 || st.ZeltunRingMB > 16 {
		st.ZeltunRingMB = 4
	}
}

func normalizeSettings(st *Settings, defaultMode string) bool {
	before := *st

	if st.SocksPort <= 0 || st.SocksPort > 65535 {
		st.SocksPort = 10808
	}
	if st.HttpPort <= 0 || st.HttpPort > 65535 {
		st.HttpPort = 10809
	}
	if st.UpstreamHost == "" {
		st.UpstreamHost = "127.0.0.1"
	}
	if st.UpstreamPort <= 0 || st.UpstreamPort > 65535 {
		st.UpstreamPort = 10808
	}
	if st.Mode == "" {
		st.Mode = defaultMode
	}
	if st.DnsProvider == "" {
		st.DnsProvider = "cloudflare"
	}
	if st.PrimaryDNS == "" {
		st.PrimaryDNS = "1.1.1.1"
	}
	if st.SecondaryDNS == "" {
		st.SecondaryDNS = "1.0.0.1"
	}
	if st.SplitTunnelMode == "" {
		st.SplitTunnelMode = "all"
	}
	if st.SplitTunnelApps == nil {
		st.SplitTunnelApps = []string{}
	}

	applyUpdateSettingsDefaults(st)
	applyWindowSettingsDefaults(st)
	applyTunSettingsDefaults(st)

	return before.SocksPort != st.SocksPort ||
		before.HttpPort != st.HttpPort ||
		before.UpstreamHost != st.UpstreamHost ||
		before.UpstreamPort != st.UpstreamPort ||
		before.Mode != st.Mode ||
		before.DnsProvider != st.DnsProvider ||
		before.PrimaryDNS != st.PrimaryDNS ||
		before.SecondaryDNS != st.SecondaryDNS ||
		before.SplitTunnelMode != st.SplitTunnelMode ||
		(before.SplitTunnelApps == nil && st.SplitTunnelApps != nil) ||
		before.AutoCheckUpdatesConfigured != st.AutoCheckUpdatesConfigured ||
		before.AutoCheckUpdates != st.AutoCheckUpdates ||
		before.AutoCheckUpdateHours != st.AutoCheckUpdateHours ||
		before.WindowExpandedConfigured != st.WindowExpandedConfigured ||
		before.WindowExpanded != st.WindowExpanded ||
		before.TunConfigured != st.TunConfigured ||
		before.TunConfigVersion != st.TunConfigVersion ||
		before.TunEngine != st.TunEngine ||
		before.TunMTU != st.TunMTU ||
		before.ZeltunTcpMss != st.ZeltunTcpMss ||
		before.ZeltunUdpTimeoutSec != st.ZeltunUdpTimeoutSec ||
		before.ZeltunRingMB != st.ZeltunRingMB
}

func nextUniqueProfileID(seen map[string]struct{}, baseNano int64, seq *int) string {
	for {
		candidate := fmt.Sprintf("prof-%d-%d", baseNano, *seq)
		*seq++
		if _, exists := seen[candidate]; !exists {
			return candidate
		}
	}
}

func ensureUniqueProfileIDs(profiles []Profile) bool {
	if len(profiles) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(profiles))
	changed := false
	baseNano := time.Now().UnixNano()
	seq := 0
	for i := range profiles {
		id := profiles[i].ID
		if _, dup := seen[id]; id == "" || dup {
			id = nextUniqueProfileID(seen, baseNano, &seq)
			profiles[i].ID = id
			changed = true
		}
		seen[id] = struct{}{}
	}
	return changed
}

// decodeProfileName decodes percent-encoded UTF-8 sequences (e.g. %F0%9F%87%A9) up to 2 passes
// using url.PathUnescape so literal '+' characters are preserved intact.
func decodeProfileName(name string) string {
	cur := name
	for range 2 {
		if !strings.Contains(cur, "%") {
			break
		}
		unescaped, err := url.PathUnescape(cur)
		if err != nil || unescaped == "" || unescaped == cur {
			break
		}
		cur = unescaped
	}
	return cur
}

func repairProfileNames(profiles []Profile) bool {
	changed := false
	for i := range profiles {
		decoded := decodeProfileName(profiles[i].Name)
		if decoded != profiles[i].Name {
			profiles[i].Name = decoded
			changed = true
		}
	}
	return changed
}

