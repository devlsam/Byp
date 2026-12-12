package storage

import (
	"path/filepath"
	"testing"
)

func TestApplyTunSettingsDefaultsMigrationAndPreservation(t *testing.T) {
	// 1. Existing v1 TUN user config migrates to v2 balanced defaults without losing user preferences.
	v1 := Settings{
		PrimaryDNS:          "8.8.8.8",
		SplitTunnelMode:     "whitelist",
		TunConfigured:       true,
		TunConfigVersion:    0,
		TunEngine:           "zeltun",
		TunMTU:              9000,
		ZeltunBlockQuic:     true,
		ZeltunMssClamp:      true,
		ZeltunTcpMss:        1360,
		ZeltunSniSniff:      true,
		ZeltunBypassLan:     true,
		ZeltunGamingQos:     true,
		ZeltunCleanDns:      true,
		ZeltunEnableNrpt:    true,
		ZeltunBlockIpv6:     true,
		ZeltunUdpTimeoutSec: 60,
		ZeltunRingMB:        8,
	}
	applyTunSettingsDefaults(&v1)
	if v1.TunConfigVersion != currentTunConfigVersion {
		t.Fatalf("expected version %d, got %d", currentTunConfigVersion, v1.TunConfigVersion)
	}
	if v1.ZeltunSniSniff || v1.ZeltunMssClamp {
		t.Fatalf("expected v2 migration to disable sni/mss by default, got sni=%v mss=%v", v1.ZeltunSniSniff, v1.ZeltunMssClamp)
	}
	if v1.TunMTU != 1500 || v1.ZeltunUdpTimeoutSec != 120 {
		t.Fatalf("expected MTU=1500 UdpTimeout=120, got MTU=%d UdpTimeout=%d", v1.TunMTU, v1.ZeltunUdpTimeoutSec)
	}
	if v1.PrimaryDNS != "8.8.8.8" || v1.SplitTunnelMode != "whitelist" || v1.ZeltunRingMB != 8 {
		t.Fatalf("user preferences were not preserved: %+v", v1)
	}

	// 2. User already on v2 who explicitly re-enabled SniSniff/MssClamp retains their choice.
	v2Custom := Settings{
		TunConfigured:       true,
		TunConfigVersion:    currentTunConfigVersion,
		TunEngine:           "tun2socks",
		TunMTU:              9000,
		ZeltunMssClamp:      true,
		ZeltunSniSniff:      true,
		ZeltunUdpTimeoutSec: 300,
		ZeltunRingMB:        4,
		ZeltunTcpMss:        1360,
	}
	applyTunSettingsDefaults(&v2Custom)
	if !v2Custom.ZeltunSniSniff || !v2Custom.ZeltunMssClamp || v2Custom.TunMTU != 9000 || v2Custom.ZeltunUdpTimeoutSec != 300 {
		t.Fatalf("explicit v2 settings should be preserved, got %+v", v2Custom)
	}

	// 3. Unconfigured legacy store initializes v2 defaults cleanly.
	fresh := Settings{PrimaryDNS: "9.9.9.9"}
	applyTunSettingsDefaults(&fresh)
	if !fresh.TunConfigured || fresh.TunConfigVersion != currentTunConfigVersion || fresh.TunEngine != "zeltun" || fresh.TunMTU != 1500 {
		t.Fatalf("unexpected fresh defaults: %+v", fresh)
	}
	if fresh.ZeltunSniSniff || fresh.ZeltunMssClamp || fresh.PrimaryDNS != "9.9.9.9" {
		t.Fatalf("unexpected fresh flags or DNS overwrite: %+v", fresh)
	}
	if fresh.GhostLanePluginEnabled {
		t.Fatalf("expected GhostLanePluginEnabled to default to false on legacy/fresh config")
	}
	if v1.GhostLanePluginEnabled {
		t.Fatalf("expected GhostLanePluginEnabled to stay false across v1->v2 migration")
	}
	if fresh.AnalyticsEnabled || v1.AnalyticsEnabled {
		t.Fatalf("expected AnalyticsEnabled opt-in to default to false on fresh and migrated configs")
	}
}

func TestApplyUpdateSettingsDefaultsMigrationAndPreservation(t *testing.T) {
	// 1. Legacy config missing autoCheckUpdatesConfigured migrates once to default ON (true) and 4h.
	legacy := Settings{}
	applyUpdateSettingsDefaults(&legacy)
	if !legacy.AutoCheckUpdatesConfigured || !legacy.AutoCheckUpdates || legacy.AutoCheckUpdateHours != 4 {
		t.Fatalf("expected legacy config to default AutoCheckUpdates=true and 4h, got %+v", legacy)
	}

	// 2. User who explicitly disabled periodic auto-check retains false and custom 1..24h interval.
	disabled := Settings{
		AutoCheckUpdatesConfigured: true,
		AutoCheckUpdates:           false,
		AutoCheckUpdateHours:       12,
	}
	applyUpdateSettingsDefaults(&disabled)
	if disabled.AutoCheckUpdates || !disabled.AutoCheckUpdatesConfigured || disabled.AutoCheckUpdateHours != 12 {
		t.Fatalf("expected explicit AutoCheckUpdates=false and 12h to be preserved, got %+v", disabled)
	}

	// 3. Out-of-range hour values clamp cleanly to 1..24 (0 -> 4, >24 -> 24).
	if got := NormalizeUpdateCheckHours(0); got != 4 {
		t.Fatalf("expected 0h -> 4h default, got %d", got)
	}
	if got := NormalizeUpdateCheckHours(48); got != 24 {
		t.Fatalf("expected 48h -> 24h clamp, got %d", got)
	}
	if got := NormalizeUpdateCheckHours(1); got != 1 {
		t.Fatalf("expected 1h preserved, got %d", got)
	}
}

func TestEnsureUniqueProfileIDs(t *testing.T) {
	profiles := []Profile{
		{ID: "prof-1", Name: "First"},
		{ID: "prof-1", Name: "Duplicate"},
		{ID: "", Name: "Empty"},
		{ID: "prof-2", Name: "Unique"},
	}
	if !ensureUniqueProfileIDs(profiles) {
		t.Fatalf("expected ensureUniqueProfileIDs to report changes")
	}
	if profiles[0].ID != "prof-1" || profiles[3].ID != "prof-2" {
		t.Fatalf("existing unique IDs should be preserved, got %+v", profiles)
	}
	seen := make(map[string]struct{}, len(profiles))
	for _, p := range profiles {
		if p.ID == "" {
			t.Fatalf("expected non-empty profile ID, got %+v", p)
		}
		if _, exists := seen[p.ID]; exists {
			t.Fatalf("expected unique IDs after repair, duplicate %q in %+v", p.ID, profiles)
		}
		seen[p.ID] = struct{}{}
	}
	if ensureUniqueProfileIDs(profiles) {
		t.Fatalf("expected second pass to report no changes")
	}
}

func TestDecodeProfileNameAndReorderAndFavorite(t *testing.T) {
	encoded := "%F0%9F%87%A9%F0%9F%87%AADE-%F0%9F%93%B6%D8%A7%D9%85%D8%B1%DB%8C%DA%A9%D8%A7+1"
	got := decodeProfileName(encoded)
	if got != "🇩🇪DE-📶امریکا+1" {
		t.Fatalf("unexpected decoded name: %q", got)
	}
	doubleEncoded := "%25F0%259F%2587%25A9%25F0%259F%2587%25AA"
	if got2 := decodeProfileName(doubleEncoded); got2 != "🇩🇪" {
		t.Fatalf("unexpected double-decoded name: %q", got2)
	}

	s := &Store{
		filePath: filepath.Join(t.TempDir(), "config.json"),
		data: StoreData{
			Profiles: []Profile{
				{ID: "p1", Name: encoded},
				{ID: "p2", Name: "Second"},
				{ID: "p3", Name: "Third"},
			},
		},
	}

	if !repairProfileNames(s.data.Profiles) || s.data.Profiles[0].Name != "🇩🇪DE-📶امریکا+1" {
		t.Fatalf("expected repairProfileNames to decode stored profile name, got %q", s.data.Profiles[0].Name)
	}

	fav, err := s.ToggleProfileFavorite("p2")
	if err != nil || !fav || !s.data.Profiles[1].Favorite {
		t.Fatalf("expected ToggleProfileFavorite to set true, got fav=%v err=%v", fav, err)
	}
	fav2, err := s.ToggleProfileFavorite("p2")
	if err != nil || fav2 || s.data.Profiles[1].Favorite {
		t.Fatalf("expected second ToggleProfileFavorite to clear favorite, got fav=%v err=%v", fav2, err)
	}

	// Partial reorder moves p3 and p1 while preserving p2 cleanly
	if err := s.ReorderProfiles([]string{"p3", "p1", "nonexistent"}); err != nil {
		t.Fatalf("ReorderProfiles failed: %v", err)
	}
	order := []string{s.data.Profiles[0].ID, s.data.Profiles[1].ID, s.data.Profiles[2].ID}
	if order[0] != "p3" || order[1] != "p1" || order[2] != "p2" {
		t.Fatalf("expected order [p3 p1 p2], got %v", order)
	}
}

func TestSplitGhostLaneAppsCloneAndRoundTrip(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	store := &Store{
		filePath: cfgPath,
		data: StoreData{
			Profiles:      []Profile{},
			Subscriptions: []Subscription{},
			Settings:      defaultSettings(),
		},
	}

	st := store.GetSettings()
	st.SplitTunnelMode = "blacklist"
	st.SplitTunnelApps = []string{"Discord.exe", `C:\Games\game.exe`}
	st.SplitDriverApps = []string{"Discord.exe"}
	st.SplitGhostLaneApps = []string{`C:\Games\game.exe`}
	st.SplitSystemGateway = "vpn"
	st.SplitAppRoutes = `{"Discord.exe":"direct","C:\\Games\\game.exe":"ghost_lane"}`

	if err := store.UpdateSettings(st); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	if err := store.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Mutating original slice must not alias stored slice.
	st.SplitGhostLaneApps[0] = "mutated.exe"
	got := store.GetSettings()
	if len(got.SplitGhostLaneApps) != 1 || got.SplitGhostLaneApps[0] != `C:\Games\game.exe` {
		t.Fatalf("expected isolated SplitGhostLaneApps slice, got %v", got.SplitGhostLaneApps)
	}

	// Reload from disk to confirm persistence.
	reloaded := &Store{
		filePath: cfgPath,
		data: StoreData{
			Profiles:      []Profile{},
			Subscriptions: []Subscription{},
			Settings:      defaultSettings(),
		},
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload load failed: %v", err)
	}
	got2 := reloaded.GetSettings()
	if len(got2.SplitGhostLaneApps) != 1 || got2.SplitGhostLaneApps[0] != `C:\Games\game.exe` {
		t.Fatalf("expected persisted SplitGhostLaneApps after reload, got %v", got2.SplitGhostLaneApps)
	}
}

func TestWindowExpandedDefaultAndPersistence(t *testing.T) {
	// Legacy settings without WindowExpandedConfigured migrate once to default Landscape (true).
	legacy := Settings{}
	applyWindowSettingsDefaults(&legacy)
	if !legacy.WindowExpandedConfigured || !legacy.WindowExpanded {
		t.Fatalf("expected legacy window mode to default to expanded=true, got %+v", legacy)
	}

	// Explicit user switch to Compact/Mini (false) is preserved across normalization and reload.
	compact := Settings{
		WindowExpandedConfigured: true,
		WindowExpanded:           false,
	}
	applyWindowSettingsDefaults(&compact)
	if !compact.WindowExpandedConfigured || compact.WindowExpanded {
		t.Fatalf("expected explicit compact mode (WindowExpanded=false) preserved, got %+v", compact)
	}

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	store := &Store{
		filePath: cfgPath,
		data: StoreData{
			Profiles:      []Profile{},
			Subscriptions: []Subscription{},
			Settings:      defaultSettings(),
		},
	}
	if !store.GetSettings().WindowExpanded {
		t.Fatalf("expected defaultSettings WindowExpanded=true")
	}

	st := store.GetSettings()
	st.WindowExpanded = false
	st.WindowExpandedConfigured = true
	if err := store.UpdateSettings(st); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	if err := store.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded := &Store{
		filePath: cfgPath,
		data: StoreData{
			Profiles:      []Profile{},
			Subscriptions: []Subscription{},
			Settings:      defaultSettings(),
		},
	}
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload load failed: %v", err)
	}
	got := reloaded.GetSettings()
	if !got.WindowExpandedConfigured || got.WindowExpanded {
		t.Fatalf("expected persisted WindowExpanded=false after reload, got %+v", got)
	}
}
