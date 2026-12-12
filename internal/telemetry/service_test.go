package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type capturedIngest struct {
	AuthHeader string
	SentAt     string          `json:"sent_at"`
	SDK        string          `json:"sdk"`
	Context    map[string]any  `json:"context"`
	Events     []capturedEvent `json:"events"`
}

type capturedEvent struct {
	ID      string         `json:"id"`
	Install string         `json:"install"`
	Session string         `json:"session"`
	Name    string         `json:"name"`
	At      string         `json:"at"`
	Props   map[string]any `json:"props"`
}

func newFakeClock(start time.Time) (*time.Time, func() time.Time) {
	now := start.UTC()
	return &now, func() time.Time {
		return now
	}
}

func TestOptInDefaultDropsAnalyticsAndErrors(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		t.Fatalf("unexpected telemetry HTTP call %s when opted out", r.URL.Path)
	}))
	defer srv.Close()

	svc := NewService(Config{
		ServerURL:        srv.URL,
		WriteKey:         "test-key",
		AppVersion:       "1.1.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: false,
	})
	svc.Start()
	defer svc.Shutdown()

	svc.TrackVPNConnected("tun", "zeltun", "wintun", "vless", "global")
	svc.TrackError("vpn", "connect", errors.New("dial tcp 203.0.113.10:443 failed"), ErrorContext{Mode: "tun"})
	svc.TrackFrontendError(FrontendErrorReport{
		Source:    "react_boundary",
		Name:      "TypeError",
		Message:   "cannot read properties of undefined",
		Component: "app",
	})

	_ = svc.FlushNow(context.Background())

	st := svc.Status()
	if st.AnalyticsEnabled || st.HasAnalyticsID || st.PendingEvents != 0 || st.SessionCount != 0 || hits.Load() != 0 {
		t.Fatalf("expected zero analytics/error IDs, events, or requests when opted out, got %+v hits=%d", st, hits.Load())
	}
}

func TestLifecyclePersistenceSessionCounterAndVersionUpgrade(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	clock, nowFn := newFakeClock(time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC))

	var mu sync.Mutex
	var batches []capturedIngest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/events" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req capturedIngest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("invalid ingest JSON: %v", err)
		}
		req.AuthHeader = r.Header.Get("Authorization")
		mu.Lock()
		batches = append(batches, req)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"accepted":1,"duplicate":0,"rejected":[]}`))
	}))
	defer srv.Close()

	// Session 1: fresh install v1.0.0
	svc1 := NewService(Config{
		ServerURL:        srv.URL,
		WriteKey:         "prod-write-key",
		AppVersion:       "1.0.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		Now:              nowFn,
	})
	svc1.Start()
	*clock = clock.Add(90 * time.Second)
	if err := svc1.FlushNow(context.Background()); err != nil {
		t.Fatalf("flush1 failed: %v", err)
	}
	svc1.Shutdown()

	// Session 2: restarted with upgraded version v1.1.0
	svc2 := NewService(Config{
		ServerURL:        srv.URL,
		WriteKey:         "prod-write-key",
		AppVersion:       "1.1.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		Now:              nowFn,
	})
	svc2.Start()
	if err := svc2.FlushNow(context.Background()); err != nil {
		t.Fatalf("flush2 failed: %v", err)
	}
	svc2.Shutdown()

	mu.Lock()
	defer mu.Unlock()

	var allEvents []capturedEvent
	for _, b := range batches {
		if b.AuthHeader != "Key prod-write-key" {
			t.Fatalf("expected Authorization: Key ..., got %q", b.AuthHeader)
		}
		allEvents = append(allEvents, b.Events...)
	}

	var firstOpenedCount, sessionStartedCount, updatedCount int
	var firstInstallID, secondSessionInstallID string
	var secondSessionN, secondSessionPrevFg float64
	var fromVer, toVer string

	for _, ev := range allEvents {
		switch ev.Name {
		case "app_first_opened":
			firstOpenedCount++
			firstInstallID = ev.Install
		case "session_started":
			sessionStartedCount++
			if sessionStartedCount == 2 {
				secondSessionInstallID = ev.Install
				secondSessionN, _ = ev.Props["n"].(float64)
				secondSessionPrevFg, _ = ev.Props["prev_fg_s"].(float64)
			}
		case "app_updated":
			updatedCount++
			fromVer, _ = ev.Props["from_version"].(string)
			toVer, _ = ev.Props["to_version"].(string)
		}
	}

	if firstOpenedCount != 1 {
		t.Fatalf("expected app_first_opened once across restarts, got %d", firstOpenedCount)
	}
	if sessionStartedCount != 2 {
		t.Fatalf("expected 2 session_started events, got %d", sessionStartedCount)
	}
	if firstInstallID == "" || secondSessionInstallID != firstInstallID {
		t.Fatalf("expected persistent install UUID across restarts, got %q vs %q", firstInstallID, secondSessionInstallID)
	}
	if secondSessionN != 2 || secondSessionPrevFg != 90 {
		t.Fatalf("expected session 2 n=2 prev_fg_s=90, got n=%v prev_fg_s=%v", secondSessionN, secondSessionPrevFg)
	}
	if updatedCount != 1 || fromVer != "1.0.0" || toVer != "1.1.0" {
		t.Fatalf("expected single app_updated 1.0.0->1.1.0, got count=%d %s->%s", updatedCount, fromVer, toVer)
	}
}

func TestDuplicatePreventionDailyActiveAndTrayRestore(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	clock, nowFn := newFakeClock(time.Date(2026, 6, 10, 23, 0, 0, 0, time.UTC))

	svc := NewService(Config{
		ServerURL:        "http://127.0.0.1:1",
		WriteKey:         "key",
		AppVersion:       "1.1.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		Now:              nowFn,
		FlushInterval:    24 * time.Hour,
		FlushSoonDelay:   24 * time.Hour,
	})
	svc.Start()
	defer svc.Shutdown()

	// Duplicate tray restore callbacks without an intervening hide do not emit app_opened.
	svc.TrackWindowRestoredFromTray("tray")
	svc.TrackWindowHidden()
	svc.TrackWindowRestoredFromTray("tray")
	svc.TrackWindowRestoredFromTray("second_instance") // still visible, must be ignored

	// Multiple daily_active checks on same UTC day must emit only once.
	svc.CheckDailyActive(false)
	svc.CheckDailyActive(true)

	// Advancing to next UTC calendar day triggers a new daily_active.
	*clock = clock.Add(2 * time.Hour) // 2026-06-11 01:00 UTC
	svc.CheckDailyActive(true)

	svc.mu.Lock()
	var openedCount, dailyCount int
	for _, ev := range svc.state.Queue {
		if ev.Name == "app_opened" {
			openedCount++
		}
		if ev.Name == "daily_active" {
			dailyCount++
		}
	}
	svc.mu.Unlock()

	if openedCount != 1 {
		t.Fatalf("expected exactly 1 app_opened from hidden->tray transition, got %d", openedCount)
	}
	if dailyCount != 2 {
		t.Fatalf("expected 2 daily_active events across 2 UTC days, got %d", dailyCount)
	}
}

func TestOfflineQueueCapExpiryBatchingAndRetrySemantics(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	clock, nowFn := newFakeClock(time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC))

	var mu sync.Mutex
	var attempts []capturedIngest
	var mode atomic.Int32 // 0=429+RetryAfter, 1=500, 2=200

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req capturedIngest
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		attempts = append(attempts, req)
		mu.Unlock()

		switch mode.Load() {
		case 0:
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusTooManyRequests)
		case 1:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"accepted":20,"duplicate":0,"rejected":[]}`))
		}
	}))
	defer srv.Close()

	svc := NewService(Config{
		ServerURL:        srv.URL,
		WriteKey:         "key",
		AppVersion:       "1.1.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		Now:              nowFn,
		BaseBackoff:      5 * time.Second,
		MaxBackoff:       1 * time.Minute,
	})
	svc.mu.Lock()
	svc.loadStateLocked()
	svc.initAnalyticsSessionLocked()
	// Start with an explicit queue state to verify 7-day expiry pruning across reload.
	svc.state.Queue = nil
	expiredAt := clock.Add(-MaxEventAge - time.Minute).UTC().Format(time.RFC3339Nano)
	svc.enqueueLocked("vpn_connected", map[string]any{"mode": "tun"}, clock.Add(-MaxEventAge-time.Minute))
	svc.enqueueLocked("vpn_connected", map[string]any{"mode": "tun"}, *clock)
	svc.saveStateLocked()
	svc.loadStateLocked()
	if len(svc.state.Queue) != 1 || svc.state.Queue[0].At == expiredAt {
		t.Fatalf("expected 1 surviving non-expired event after reload prune, got %d", len(svc.state.Queue))
	}

	// Enqueue 520 more fresh events -> cap at MaxQueueSize (500).
	for i := 0; i < 520; i++ {
		svc.enqueueLocked("vpn_connected", map[string]any{"mode": "tun"}, *clock)
	}
	if len(svc.state.Queue) != MaxQueueSize {
		t.Fatalf("expected queue capped at %d, got %d", MaxQueueSize, len(svc.state.Queue))
	}
	for _, ev := range svc.state.Queue {
		if ev.At == expiredAt {
			t.Fatalf("expired event should have been pruned")
		}
	}
	firstEventID := svc.state.Queue[0].ID
	firstEventAt := svc.state.Queue[0].At
	svc.mu.Unlock()

	// 1. HTTP 429 with Retry-After: 30s returns a temporary failure error and sets retryAfter.
	mode.Store(0)
	if err := svc.FlushNow(context.Background()); err == nil {
		t.Fatalf("expected temporary failure error on HTTP 429")
	}
	// Immediate second flush must be suppressed until Retry-After elapses.
	if err := svc.FlushNow(context.Background()); err != nil {
		t.Fatalf("expected suppressed flush while retryAfter active to return nil, got: %v", err)
	}
	mu.Lock()
	if len(attempts) != 1 || len(attempts[0].Events) != MaxBatchSize {
		t.Fatalf("expected 1 batch of %d events before Retry-After elapses, got attempts=%d", MaxBatchSize, len(attempts))
	}
	mu.Unlock()

	// 2. Advance past Retry-After, simulate 500 error
	*clock = clock.Add(31 * time.Second)
	mode.Store(1)
	_ = svc.FlushNow(context.Background())

	// 3. Advance past backoff, simulate 200 OK -> verify original ID & timestamp preserved across retries.
	*clock = clock.Add(2 * time.Minute)
	mode.Store(2)
	_ = svc.FlushNow(context.Background())

	mu.Lock()
	if len(attempts) != 3 {
		t.Fatalf("expected 3 attempts after backoff elapsed, got %d", len(attempts))
	}
	retried := attempts[2].Events[0]
	mu.Unlock()

	if retried.ID != firstEventID || retried.At != firstEventAt {
		t.Fatalf("event ID or timestamp mutated across retry: want (%s, %s), got (%s, %s)",
			firstEventID, firstEventAt, retried.ID, retried.At)
	}
	svc.mu.Lock()
	remaining := len(svc.state.Queue)
	svc.mu.Unlock()
	if remaining != MaxQueueSize-MaxBatchSize {
		t.Fatalf("expected %d remaining queued events, got %d", MaxQueueSize-MaxBatchSize, remaining)
	}

	// Verify HTTP 400 permanent client error drops the bad batch instead of looping forever.
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer badSrv.Close()
	svc.mu.Lock()
	svc.cfg.ServerURL = badSrv.URL
	beforeDrop := len(svc.state.Queue)
	svc.mu.Unlock()
	_ = svc.FlushNow(context.Background())
	svc.mu.Lock()
	afterDrop := len(svc.state.Queue)
	svc.mu.Unlock()
	if afterDrop != beforeDrop-MaxBatchSize {
		t.Fatalf("expected permanent 400 to drop %d events, got %d -> %d", MaxBatchSize, beforeDrop, afterDrop)
	}

	// Verify parseRetryAfter handles HTTP-date as well as delta seconds.
	target := clock.Add(45 * time.Second)
	parsed := parseRetryAfter(target.UTC().Format(http.TimeFormat), *clock)
	if parsed != 45*time.Second {
		t.Fatalf("expected 45s Retry-After HTTP-date delta, got %v", parsed)
	}
}

func TestColdStartToleranceAndNonBlockingShutdown(t *testing.T) {
	// Default HTTP client must allow Render cold starts >50s.
	defaultSvc := NewService(Config{StoragePath: filepath.Join(t.TempDir(), "t.json")})
	if defaultSvc.httpClient.Timeout < 75*time.Second {
		t.Fatalf("expected default HTTP timeout >= 75s for cold starts, got %v", defaultSvc.httpClient.Timeout)
	}

	// Stalled server must not block Shutdown beyond ShutdownFlushTimeout.
	releaseCh := make(chan struct{})
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-releaseCh:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(releaseCh)
		stalled.Close()
	}()

	svc := NewService(Config{
		ServerURL:            stalled.URL,
		WriteKey:             "key",
		AppVersion:           "1.1.0",
		StoragePath:          filepath.Join(t.TempDir(), "telemetry.json"),
		AnalyticsEnabled:     true,
		FlushSoonDelay:       time.Hour,
		FlushInterval:        time.Hour,
		ShutdownFlushTimeout: 100 * time.Millisecond,
	})
	svc.Start()
	start := time.Now()
	svc.Shutdown()
	if elapsed := time.Since(start); elapsed > 600*time.Millisecond {
		t.Fatalf("Shutdown blocked too long on stalled server: %v", elapsed)
	}
}

func TestDeleteAnalyticsDataAndPrivacyFiltering(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	var forgottenInstall string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		if r.URL.Path == "/v1/forget" {
			forgottenInstall, _ = m["install"].(string)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer srv.Close()

	svc := NewService(Config{
		ServerURL:        srv.URL,
		WriteKey:         "key",
		AppVersion:       "1.1.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		FlushInterval:    time.Hour,
		FlushSoonDelay:   time.Hour,
	})
	svc.Start()
	defer svc.Shutdown()

	svc.mu.Lock()
	analyticsID := svc.state.AnalyticsInstallID
	svc.mu.Unlock()

	if err := svc.DeleteAnalyticsData(context.Background()); err != nil {
		t.Fatalf("DeleteAnalyticsData failed: %v", err)
	}
	if forgottenInstall != analyticsID {
		t.Fatalf("expected /v1/forget for %q, got %q", analyticsID, forgottenInstall)
	}
	st := svc.Status()
	if st.AnalyticsEnabled || st.HasAnalyticsID || st.PendingEvents != 0 {
		t.Fatalf("expected analytics cleared, got %+v", st)
	}

	// Privacy sanitization checks.
	clean := SanitizeProps("vpn_connected", map[string]any{
		"mode":        "tun",
		"tun_backend": "wintun",
		"ip":          "1.2.3.4",
		"server_host": "secret.example.com",
		"nested":      map[string]any{"x": 1},
		"BadKey":      "nope",
		"protocol":    strings.Repeat("a", 250),
	})
	if _, hasIP := clean["ip"]; hasIP {
		t.Fatalf("disallowed ip key leaked through SanitizeProps")
	}
	if _, hasNested := clean["nested"]; hasNested {
		t.Fatalf("nested object leaked through SanitizeProps")
	}
	if proto, _ := clean["protocol"].(string); len([]rune(proto)) != maxPropStringRunes {
		t.Fatalf("expected protocol truncated to %d runes, got %d", maxPropStringRunes, len([]rune(proto)))
	}

	cat := SanitizeVPNErrorCategory(&urlErrFixture{"dial tcp 198.51.100.12:443 via C:\\Users\\alice\\config.json: Access is denied"})
	if cat != "tun_privilege" || strings.Contains(cat, "198.51.100.12") || strings.Contains(cat, "alice") {
		t.Fatalf("unexpected sanitized error category: %q", cat)
	}
}

type urlErrFixture struct{ msg string }

func (e *urlErrFixture) Error() string { return e.msg }

func TestErrorTrackerScrubAndHashNoPIILeak(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	var mu sync.Mutex
	var rawBodies []string
	var sentEvents []capturedEvent

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		rawBodies = append(rawBodies, string(body))
		var req capturedIngest
		_ = json.Unmarshal(body, &req)
		sentEvents = append(sentEvents, req.Events...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"accepted":2,"duplicate":0,"rejected":[]}`))
	}))
	defer srv.Close()

	clock, nowFn := newFakeClock(time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC))
	svc := NewService(Config{
		ServerURL:        srv.URL,
		WriteKey:         "key",
		AppVersion:       "1.2.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		Now:              nowFn,
		FlushInterval:    time.Hour,
		FlushSoonDelay:   time.Hour,
	})
	svc.Start()
	defer svc.Shutdown()

	secretLink := "vless://11111111-2222-3333-4444-555555555555@edge1.secretvpn.example:443?pbk=MyPublicKey1234567890&sni=cdn.secretvpn.example#MyHomeNode"
	subURL := "https://panel.secretvpn.example/sub/SuperSecretToken987654321?flag=1"
	winPath := `C:\Users\AliReza\AppData\Roaming\BYP-Client\profiles.json`
	macAddr := "aa:bb:cc:dd:ee:ff"
	email := "alireza@example.org"
	ipv6 := "2001:db8::8a2e:370:7334"

	errA := errors.New("failed to build configuration for " + secretLink + " via 198.51.100.77:8443 and [" + ipv6 + "] reading " + winPath + " user=" + email + " mac=" + macAddr + " status=502 win32: 1052 token=AbCdEfGhIjKlMnOpQrSt")
	svc.TrackError("subscription", "sub_update", errA, ErrorContext{
		Mode:      "tun",
		TunEngine: "zeltun",
	})

	// Same structural failure with completely different user secrets/IPs/paths must yield identical fingerprint.
	*clock = clock.Add(2 * time.Minute)
	errB := errors.New("failed to build configuration for vless://aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee@other.node.net:8443 via 203.0.113.99:443 and [2001:db8::1] reading D:\\Users\\JohnDoe\\cfg.json user=bob@test.io mac=11-22-33-44-55-66 status=502 win32: 1052 token=ZyXwVuTsRqPoNmLkJiHg")
	svc.TrackError("subscription", "sub_update", errB, ErrorContext{
		Mode:      "tun",
		TunEngine: "zeltun",
	})

	// Different error category/sub URL must yield a different fingerprint and preserve http_status.
	errC := errors.New("subscription fetch HTTP 403 forbidden for " + subURL)
	svc.TrackError("subscription", "sub_add", errC, ErrorContext{
		Mode:       "proxy",
		HTTPStatus: 403,
	})

	if err := svc.FlushNow(context.Background()); err != nil {
		t.Fatalf("FlushNow failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	joined := strings.ToLower(strings.Join(rawBodies, "\n"))
	forbidden := []string{
		"198.51.100.77",
		"203.0.113.99",
		"2001:db8",
		"secretvpn",
		"alireza",
		"johndoe",
		"supersecrettoken",
		"mypublickey",
		"aa:bb:cc:dd:ee:ff",
		"11-22-33-44-55-66",
		"11111111-2222-3333-4444-555555555555",
		"vless://",
		"https://",
		"profiles.json",
		"myhomenode",
	}
	for _, needle := range forbidden {
		if strings.Contains(joined, needle) {
			t.Fatalf("sensitive value %q leaked into Hush payload:\n%s", needle, joined)
		}
	}

	var errEvents []capturedEvent
	for _, ev := range sentEvents {
		if ev.Name == "app_error" {
			errEvents = append(errEvents, ev)
		}
	}
	if len(errEvents) != 3 {
		t.Fatalf("expected 3 app_error events, got %d (%+v)", len(errEvents), errEvents)
	}

	fpA, _ := errEvents[0].Props["fingerprint"].(string)
	fpB, _ := errEvents[1].Props["fingerprint"].(string)
	fpC, _ := errEvents[2].Props["fingerprint"].(string)
	if len(fpA) != 16 || fpA != fpB {
		t.Fatalf("expected identical 16-char scrubbed fingerprint for structurally identical errors: fpA=%q fpB=%q", fpA, fpB)
	}
	if fpC == "" || fpC == fpA {
		t.Fatalf("expected distinct fingerprint for different failure mode: fpA=%q fpC=%q", fpA, fpC)
	}
	if w32, _ := errEvents[0].Props["win32_code"].(float64); w32 != 1052 {
		t.Fatalf("expected win32_code=1052, got %v", errEvents[0].Props["win32_code"])
	}
	if hs, _ := errEvents[2].Props["http_status"].(float64); hs != 403 {
		t.Fatalf("expected http_status=403, got %v", errEvents[2].Props["http_status"])
	}
}

func TestErrorTrackerDedupRateLimitAndFrontendReport(t *testing.T) {
	storagePath := filepath.Join(t.TempDir(), "telemetry.json")
	clock, nowFn := newFakeClock(time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC))

	svc := NewService(Config{
		ServerURL:        "http://127.0.0.1:1",
		WriteKey:         "key",
		AppVersion:       "1.2.0",
		StoragePath:      storagePath,
		AnalyticsEnabled: true,
		Now:              nowFn,
		FlushInterval:    24 * time.Hour,
		FlushSoonDelay:   24 * time.Hour,
	})
	svc.Start()
	defer svc.Shutdown()

	// Duplicate errors within 60s window are collapsed into one event.
	for i := 0; i < 5; i++ {
		svc.TrackError("plugin", "plugin_load", errors.New("ControlService failed with Win32 error 1052"), ErrorContext{Component: "plugins"})
	}

	// Frontend error passes through scrub-before-hash and closed enum mapping.
	svc.TrackFrontendError(FrontendErrorReport{
		Source:    "react_boundary",
		Name:      "TypeError",
		Message:   `Cannot read property 'foo' at https://127.0.0.1:8080/assets/index.js for user@example.com`,
		Component: "app",
	})

	// Advance past dedup window and test per-session cap (30).
	*clock = clock.Add(65 * time.Second)
	for i := 0; i < 40; i++ {
		// Unique error messages each time so dedup doesn't suppress before cap hits.
		svc.TrackError("vpn", "connect", errors.New(strings.Repeat("x", i+1)+" timeout connecting"), ErrorContext{Mode: "tun"})
	}

	svc.mu.Lock()
	var errCount int
	var foundUI bool
	for _, ev := range svc.state.Queue {
		if ev.Name != "app_error" {
			continue
		}
		errCount++
		if ev.Props["area"] == "ui" {
			foundUI = true
			if ev.Props["action"] != "ui_render" || ev.Props["error_code"] != "ui_runtime" || ev.Props["recovered"] != true {
				t.Fatalf("unexpected UI app_error props: %+v", ev.Props)
			}
		}
	}
	svc.mu.Unlock()

	if !foundUI {
		t.Fatalf("expected sanitized UI app_error event from TrackFrontendError")
	}
	if errCount != maxErrorEventsPerSession {
		t.Fatalf("expected cap at %d error events per session, got %d", maxErrorEventsPerSession, errCount)
	}
}
