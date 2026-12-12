package tun

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestZeltunStatsStructLayoutAndDefaults(t *testing.T) {
	if got := unsafe.Sizeof(ZeltunStats{}); got != 56 {
		t.Fatalf("ZeltunStats ABI size mismatch: got %d bytes, want 56", got)
	}

	var st ZeltunStats
	if unsafe.Offsetof(st.StructSize) != 0 ||
		unsafe.Offsetof(st.IsRunning) != 4 ||
		unsafe.Offsetof(st.RxBytes) != 8 ||
		unsafe.Offsetof(st.TxBytes) != 16 ||
		unsafe.Offsetof(st.ProxyBytes) != 24 ||
		unsafe.Offsetof(st.DirectBytes) != 32 ||
		unsafe.Offsetof(st.DroppedPackets) != 40 ||
		unsafe.Offsetof(st.ActiveTcpConns) != 48 ||
		unsafe.Offsetof(st.ActiveUdpSessions) != 52 {
		t.Fatalf("ZeltunStats field offset mismatch")
	}

	def := DefaultZeltunOptions()
	if def.Bitmask() != 57 {
		t.Fatalf("DefaultZeltunOptions bitmask mismatch: got %d, want 57", def.Bitmask())
	}
	if def.UseGhostLane {
		t.Fatalf("DefaultZeltunOptions.UseGhostLane must default to false")
	}

	strict := def
	strict.StrictAntiLeak = true
	if strict.Bitmask() != 121 {
		t.Fatalf("StrictAntiLeak bitmask mismatch: got %d, want 121", strict.Bitmask())
	}
}

func TestZeltunSplitModeMappingAndNormalize(t *testing.T) {
	cases := map[string]uint8{
		"all":       0,
		"global":    0,
		"whitelist": 1,
		"include":   1,
		"blacklist": 2,
		"exclude":   2,
		"":          0,
	}
	for in, want := range cases {
		if got := zeltunSplitModeByte(in); got != want {
			t.Errorf("zeltunSplitModeByte(%q) = %d, want %d", in, got, want)
		}
	}

	bad := ZeltunOptions{Engine: "invalid", MTU: 100, TcpMss: 9000, UdpTimeoutSec: 1, RingMB: 99}
	norm := bad.Normalize()
	if norm.Engine != EngineZeltun || norm.MTU != 1500 || norm.TcpMss != 1360 || norm.UdpTimeoutSec != 120 || norm.RingMB != 4 {
		t.Fatalf("unexpected Normalize output: %+v", norm)
	}
}

func TestFormatZeltunApps(t *testing.T) {
	tmp := t.TempDir()
	chromeExe := filepath.Join(tmp, "chrome.exe")
	edgeExe := filepath.Join(tmp, "msedge.exe")
	notExe := filepath.Join(tmp, "readme.txt")
	for _, p := range []string{chromeExe, edgeExe, notExe} {
		if err := os.WriteFile(p, []byte("stub"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Global always clears list
	if out, _, err := formatZeltunApps(ZeltunModeGlobal, []string{chromeExe}, true); err != nil || out != "" {
		t.Fatalf("expected empty global output, got %q err=%v", out, err)
	}

	// Wintun userspace rules use comma-separated names/paths
	if out, _, err := formatZeltunApps(ZeltunModeInclude, []string{"Discord.exe", "Telegram.exe", "discord.exe"}, false); err != nil || out != "Discord.exe,Telegram.exe" {
		t.Fatalf("unexpected Wintun include output: %q err=%v", out, err)
	}
	if out, _, err := formatZeltunApps(ZeltunModeExclude, []string{"chrome.exe", "msedge.exe"}, false); err != nil || out != "chrome.exe,msedge.exe" {
		t.Fatalf("unexpected Wintun exclude output: %q err=%v", out, err)
	}

	// Ghost Lane Native Exclude requires existing absolute .exe paths separated by ';'
	out, skipped, err := formatZeltunApps(ZeltunModeExclude, []string{chromeExe, edgeExe, "relative.exe", notExe, filepath.Join(tmp, "missing.exe")}, true)
	if err != nil {
		t.Fatalf("unexpected error for valid+invalid Ghost Lane exclude mix: %v", err)
	}
	if out != chromeExe+";"+edgeExe {
		t.Fatalf("unexpected Ghost Lane exclude formatted string: got %q", out)
	}
	if len(skipped) != 3 {
		t.Fatalf("expected 3 skipped invalid paths, got %v", skipped)
	}

	// Replacing Chrome with Edge sends only Edge
	out2, _, err := formatZeltunApps(ZeltunModeExclude, []string{edgeExe}, true)
	if err != nil || out2 != edgeExe {
		t.Fatalf("expected full replacement to send only %q, got %q err=%v", edgeExe, out2, err)
	}

	// Only invalid paths in Ghost Lane Exclude must error
	if _, _, err := formatZeltunApps(ZeltunModeExclude, []string{"chrome.exe"}, true); err == nil {
		t.Fatalf("expected error when Ghost Lane exclude only has relative exe name")
	}
}

func TestZeltunBundledDLLHasGhostLaneExports(t *testing.T) {
	if ZeltunGhostLaneRecoverAbandoned != 1 {
		t.Fatalf("ZeltunGhostLaneRecoverAbandoned mismatch: got %d, want 1", ZeltunGhostLaneRecoverAbandoned)
	}
	bridge, err := getZeltunBridge()
	if err != nil {
		t.Fatalf("failed to load bundled zeltun.dll: %v", err)
	}
	if !bridge.SupportsGhostLane() {
		t.Fatalf("expected bundled zeltun.dll to export Ghost Lane (or legacy fallback) hooks")
	}
	t.Logf("bundled zeltun.dll uses new Ghost Lane ABI exports: %v, supports zeltun_set_split_rules_ex: %v", bridge.UsesGhostLaneABI(), bridge.SupportsSplitRulesEx())
}

func TestFormatHybridSplitRules(t *testing.T) {
	tmp := t.TempDir()
	gameExe := filepath.Join(tmp, "game.exe")
	launcherExe := filepath.Join(tmp, "launcher.exe")
	notExe := filepath.Join(tmp, "notes.txt")
	for _, p := range []string{gameExe, launcherExe, notExe} {
		if err := os.WriteFile(p, []byte("stub"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Global mode ignores userspace apps while keeping semicolon-delimited valid Ghost Lane paths.
	u, g, skipped, err := formatHybridSplitRules(
		ZeltunModeGlobal,
		[]string{"Discord.exe"},
		[]string{gameExe, launcherExe, gameExe},
		true,
	)
	if err != nil || u != "" || g != gameExe+";"+launcherExe || len(skipped) != 0 {
		t.Fatalf("unexpected Global+Ghost output: u=%q g=%q skipped=%v err=%v", u, g, skipped, err)
	}

	// Exclude mode supports simultaneous comma userspace rules and semicolon Ghost Lane paths with case-insensitive dedup.
	u, g, skipped, err = formatHybridSplitRules(
		ZeltunModeExclude,
		[]string{" Discord.exe ", "chrome.exe", "discord.exe"},
		[]string{gameExe, "  " + launcherExe + " ", gameExe},
		true,
	)
	if err != nil || u != "Discord.exe,chrome.exe" || g != gameExe+";"+launcherExe || len(skipped) != 0 {
		t.Fatalf("unexpected Exclude+Hybrid output: u=%q g=%q skipped=%v err=%v", u, g, skipped, err)
	}

	// Include mode rejects non-empty Ghost Lane lists cleanly.
	if _, _, _, err := formatHybridSplitRules(ZeltunModeInclude, []string{"Discord.exe"}, []string{gameExe}, true); err == nil {
		t.Fatalf("expected error when non-empty Ghost Lane apps are passed in Include mode")
	}

	// Include mode with empty Ghost Lane succeeds cleanly.
	u, g, _, err = formatHybridSplitRules(ZeltunModeInclude, []string{"Discord.exe"}, nil, true)
	if err != nil || u != "Discord.exe" || g != "" {
		t.Fatalf("unexpected Include+EmptyGhost output: u=%q g=%q err=%v", u, g, err)
	}

	// Strict vs non-strict missing/invalid Ghost Lane paths.
	missingExe := filepath.Join(tmp, "missing.exe")
	if _, _, _, err := formatHybridSplitRules(ZeltunModeExclude, nil, []string{gameExe, "relative.exe", notExe, missingExe}, true); err == nil {
		t.Fatalf("expected error in strict mode for invalid Ghost Lane paths")
	}
	u, g, skipped, err = formatHybridSplitRules(ZeltunModeExclude, nil, []string{gameExe, "relative.exe", notExe, missingExe}, false)
	if err != nil || u != "" || g != gameExe || len(skipped) != 3 {
		t.Fatalf("expected non-strict mode to skip 3 invalid paths and keep game.exe, got u=%q g=%q skipped=%v err=%v", u, g, skipped, err)
	}
}

func TestResolveAppExecutablePath(t *testing.T) {
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "tool.exe")
	if err := os.WriteFile(exe, []byte("stub"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := ResolveAppExecutablePath(exe); got != filepath.Clean(exe) {
		t.Fatalf("expected existing absolute exe to be returned cleaned, got %q", got)
	}
	if got := ResolveAppExecutablePath("cmd.exe"); got == "" || !isValidGhostLanePath(got) {
		t.Fatalf("expected cmd.exe to resolve to an existing absolute path, got %q", got)
	}
	if got := ResolveAppExecutablePath("definitely-not-a-real-app-xyz.exe"); got != "" {
		t.Fatalf("expected empty result for missing binary, got %q", got)
	}
}

func TestEffectiveWintunRules(t *testing.T) {
	// Global + Ghost Lane falls back to blacklist with Ghost Lane apps.
	m, apps := effectiveWintunRules("all", nil, []string{`C:\Games\game.exe`, `c:\games\game.exe`})
	if m != "blacklist" || len(apps) != 1 || apps[0] != `C:\Games\game.exe` {
		t.Fatalf("unexpected all+ghost fallback: mode=%q apps=%v", m, apps)
	}

	// Blacklist + Userspace + Ghost Lane merges cleanly without duplicates.
	m, apps = effectiveWintunRules("blacklist", []string{"Discord.exe", `C:\Games\game.exe`}, []string{`c:\games\game.exe`, `C:\Tools\app.exe`})
	if m != "blacklist" || len(apps) != 3 {
		t.Fatalf("unexpected blacklist merge: mode=%q apps=%v", m, apps)
	}

	// Whitelist (Include) ignores Ghost Lane rules.
	m, apps = effectiveWintunRules("whitelist", []string{"Telegram.exe"}, []string{`C:\Games\game.exe`})
	if m != "whitelist" || len(apps) != 1 || apps[0] != "Telegram.exe" {
		t.Fatalf("unexpected whitelist fallback: mode=%q apps=%v", m, apps)
	}
}
