package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Service manages anonymous Hush analytics queuing/batching and privacy-safe error diagnostics.
type Service struct {
	mu             sync.Mutex
	cfg            Config
	state          persistedState
	stateLoaded    bool
	sessionID      string
	started        bool
	sessionInit    bool
	deleteInFlight bool
	windowHidden   bool
	activeSince    time.Time
	fgAccumSec     int

	inFlightFlush bool
	flushDoneCh   chan struct{}
	failures      int
	retryAfter    time.Time
	lastError     string
	wakeCh        chan struct{}
	stopCh        chan struct{}
	workerDoneCh  chan struct{}
	httpClient    *http.Client

	errorDedup     map[string]time.Time
	errorSentCount int
}

// NewService constructs a Hush telemetry & feedback service with isolated state persistence.
func NewService(cfg Config) *Service {
	if strings.TrimSpace(cfg.ServerURL) == "" {
		if envURL := strings.TrimSpace(os.Getenv("HUSH_SERVER_URL")); envURL != "" {
			cfg.ServerURL = envURL
		} else {
			cfg.ServerURL = DefaultServerURL
		}
	}
	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")

	cfg.WriteKey = strings.TrimSpace(cfg.WriteKey)
	if cfg.WriteKey == "" {
		if envKey := strings.TrimSpace(os.Getenv("HUSH_WRITE_KEY")); envKey != "" {
			cfg.WriteKey = envKey
		} else {
			cfg.WriteKey = strings.TrimSpace(DefaultWriteKey)
		}
	}

	cfg.Channel = strings.TrimSpace(cfg.Channel)
	if cfg.Channel == "" {
		cfg.Channel = DefaultChannel
	}
	cfg.AppVersion = strings.TrimSpace(cfg.AppVersion)
	if cfg.AppVersion == "" {
		cfg.AppVersion = "0.0.0"
	}
	cfg.AppBuild = strings.TrimSpace(cfg.AppBuild)
	if cfg.AppBuild == "" {
		cfg.AppBuild = cfg.AppVersion
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.FlushSoonDelay <= 0 {
		cfg.FlushSoonDelay = defaultFlushSoonDelay
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = defaultFlushInterval
	}
	if cfg.DailyCheckInterval <= 0 {
		cfg.DailyCheckInterval = defaultDailyCheckInterval
	}
	if cfg.BaseBackoff <= 0 {
		cfg.BaseBackoff = defaultBaseBackoff
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = defaultMaxBackoff
	}
	if cfg.ShutdownFlushTimeout <= 0 {
		cfg.ShutdownFlushTimeout = defaultShutdownTimeout
	}

	cfg.DeviceOS = strings.TrimSpace(cfg.DeviceOS)
	if cfg.DeviceOS == "" {
		if runtime.GOOS == "windows" {
			cfg.DeviceOS = "Windows"
		} else {
			cfg.DeviceOS = runtime.GOOS
		}
	}
	cfg.DeviceModel = strings.TrimSpace(cfg.DeviceModel)
	if cfg.DeviceModel == "" {
		cfg.DeviceModel = runtime.GOARCH
	}
	cfg.DeviceLocale = strings.TrimSpace(cfg.DeviceLocale)
	if cfg.DeviceLocale == "" {
		cfg.DeviceLocale = "en-US"
	}

	client := cfg.HTTPClient
	if client == nil {
		client = defaultHTTPClient()
	}

	return &Service{
		cfg:        cfg,
		sessionID:  newUUIDv4(),
		wakeCh:     make(chan struct{}, 1),
		httpClient: client,
		errorDedup: make(map[string]time.Time),
	}
}

func (s *Service) isConfiguredLocked() bool {
	return s.cfg.ServerURL != "" && s.cfg.WriteKey != ""
}

func (s *Service) trackAsync(name string, props map[string]any) {
	s.mu.Lock()
	if !s.cfg.AnalyticsEnabled {
		s.mu.Unlock()
		return
	}
	s.ensureStateLoadedLocked()
	now := s.cfg.Now().UTC()
	s.enqueueLocked(name, props, now)
	s.saveStateLocked()
	s.mu.Unlock()
	s.wakeWorker()
}

// TrackWindowRestoredFromTray records an explicit window restore from the system tray or second launch.
// It ignores redundant calls when the window is already visible.
func (s *Service) TrackWindowRestoredFromTray(source string) {
	if source != "tray" && source != "second_instance" {
		source = "tray"
	}
	s.mu.Lock()
	if !s.windowHidden {
		s.mu.Unlock()
		return
	}
	s.windowHidden = false
	now := s.cfg.Now().UTC()
	s.activeSince = now
	if s.cfg.AnalyticsEnabled {
		s.ensureStateLoadedLocked()
		s.enqueueLocked("app_opened", map[string]any{"source": source}, now)
		s.saveStateLocked()
		s.mu.Unlock()
		s.wakeWorker()
		return
	}
	s.mu.Unlock()
}

// TrackWindowHidden pauses foreground time accounting when the window minimizes to the tray.
func (s *Service) TrackWindowHidden() {
	s.mu.Lock()
	if s.windowHidden {
		s.mu.Unlock()
		return
	}
	now := s.cfg.Now()
	s.fgAccumSec = s.foregroundSecondsLocked(now)
	s.activeSince = time.Time{}
	s.windowHidden = true
	if s.cfg.AnalyticsEnabled {
		s.ensureStateLoadedLocked()
		s.state.PrevForegroundSec = s.fgAccumSec
		s.saveStateLocked()
	}
	s.mu.Unlock()
}

// TrackVPNConnected records a confirmed successful VPN connection with allowlisted metadata.
func (s *Service) TrackVPNConnected(mode, tunEngine, tunBackend, protocol, splitMode string) {
	props := map[string]any{
		"split_mode": strings.ToLower(strings.TrimSpace(splitMode)),
	}
	addVPNModeProps(props, mode, tunEngine, tunBackend)
	if p := strings.TrimSpace(protocol); p != "" {
		props["protocol"] = p
	}
	s.trackAsync("vpn_connected", props)
}

// TrackVPNDisconnected records a confirmed VPN disconnection with session duration.
func (s *Service) TrackVPNDisconnected(mode, tunEngine, tunBackend string, durationSec int) {
	if durationSec < 0 {
		durationSec = 0
	}
	props := map[string]any{
		"duration_s": durationSec,
	}
	addVPNModeProps(props, mode, tunEngine, tunBackend)
	s.trackAsync("vpn_disconnected", props)
}

// TrackVPNFailed records a sanitized connection failure category without leaking sensitive text.
func (s *Service) TrackVPNFailed(mode, tunEngine string, err error) {
	props := map[string]any{
		"error_category": SanitizeVPNErrorCategory(err),
	}
	addVPNModeProps(props, mode, tunEngine, "")
	s.trackAsync("vpn_failed", props)
}

// TrackError classifies, scrubs, hashes, and enqueues an anonymized app_error event when opted in.
// Raw error messages, paths, IPs, hostnames, and credentials are never persisted or transmitted.
func (s *Service) TrackError(area, action string, err error, ctx ErrorContext) {
	if err == nil {
		return
	}
	s.trackSanitizedError(area, action, err.Error(), ctx)
}

// TrackFrontendError processes a frontend render or runtime error strictly in Go memory,
// stripping all sensitive tokens before computing a one-way SHA-256 fingerprint.
func (s *Service) TrackFrontendError(rep FrontendErrorReport) {
	var action string
	switch strings.ToLower(strings.TrimSpace(rep.Source)) {
	case "react_boundary":
		action = "ui_render"
	case "window_error":
		action = "window_error"
	case "unhandled_rejection":
		action = "unhandled_rejection"
	default:
		action = "unknown"
	}

	rawMsg := strings.TrimSpace(rep.Message)
	if name := strings.TrimSpace(rep.Name); name != "" {
		if rawMsg != "" {
			rawMsg = name + ": " + rawMsg
		} else {
			rawMsg = name
		}
	}
	if rawMsg == "" {
		rawMsg = action
	}

	s.trackSanitizedError("ui", action, rawMsg, ErrorContext{
		Component: rep.Component,
		Recovered: action == "ui_render",
	})
}

func (s *Service) trackSanitizedError(area, action, rawMsg string, ctx ErrorContext) {
	s.mu.Lock()
	enabled := s.cfg.AnalyticsEnabled && s.errorSentCount < maxErrorEventsPerSession
	s.mu.Unlock()
	if !enabled {
		return
	}

	// Scrubbing and hashing run outside s.mu to avoid stalling concurrent callers.
	props := BuildSanitizedErrorProps(area, action, rawMsg, ctx)
	if len(props) == 0 {
		return
	}
	dedupKey := fmt.Sprintf("%v|%v|%v|%v", props["area"], props["action"], props["error_code"], props["fingerprint"])

	s.mu.Lock()
	if !s.cfg.AnalyticsEnabled || s.errorSentCount >= maxErrorEventsPerSession {
		s.mu.Unlock()
		return
	}
	now := s.cfg.Now().UTC()
	if s.errorDedup == nil {
		s.errorDedup = make(map[string]time.Time)
	}
	if lastAt, seen := s.errorDedup[dedupKey]; seen && now.Sub(lastAt) < errorDedupWindow {
		s.mu.Unlock()
		return
	}

	s.ensureStateLoadedLocked()
	s.errorDedup[dedupKey] = now
	s.errorSentCount++
	s.enqueuePreparedLocked("app_error", props, now)
	s.saveStateLocked()
	s.mu.Unlock()
	s.wakeWorker()
}

// CheckDailyActive emits daily_active at most once per UTC calendar day while running.
func (s *Service) CheckDailyActive(connected bool) {
	s.mu.Lock()
	if !s.cfg.AnalyticsEnabled {
		s.mu.Unlock()
		return
	}
	s.ensureStateLoadedLocked()
	if !s.maybeEnqueueDailyActiveLocked(connected, s.cfg.Now()) {
		s.mu.Unlock()
		return
	}
	s.saveStateLocked()
	s.mu.Unlock()
	s.wakeWorker()
}

// SetAnalyticsEnabled toggles anonymous analytics collection and clears queued analytics events on opt-out.
func (s *Service) SetAnalyticsEnabled(enabled bool) {
	s.mu.Lock()
	if s.deleteInFlight || s.cfg.AnalyticsEnabled == enabled {
		s.mu.Unlock()
		return
	}
	s.ensureStateLoadedLocked()
	s.cfg.AnalyticsEnabled = enabled
	if !enabled {
		s.state.Queue = nil
		s.saveStateLocked()
		s.mu.Unlock()
		s.wakeWorker()
		return
	}

	s.ensureInstallIDLocked()
	if s.started && !s.sessionInit {
		s.initAnalyticsSessionLocked()
	}
	s.saveStateLocked()
	s.mu.Unlock()
	s.wakeWorker()
}

// DeleteAnalyticsData requests deletion of the anonymous analytics install via POST /v1/forget
// and clears local analytics identifiers, queued events, and error deduplication state.
func (s *Service) DeleteAnalyticsData(ctx context.Context) error {
	s.mu.Lock()
	if s.deleteInFlight {
		s.mu.Unlock()
		return errors.New("analytics deletion already in progress")
	}
	s.deleteInFlight = true
	defer func() {
		s.mu.Lock()
		s.deleteInFlight = false
		s.mu.Unlock()
	}()

	for s.inFlightFlush {
		doneCh := s.flushDoneCh
		s.mu.Unlock()
		if doneCh != nil {
			select {
			case <-doneCh:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		s.mu.Lock()
	}

	s.ensureStateLoadedLocked()
	oldInstallID := s.state.AnalyticsInstallID
	configured := s.isConfiguredLocked()
	s.mu.Unlock()

	if oldInstallID != "" && configured {
		statusCode, _, reqErr := s.doJSON(ctx, http.MethodPost, "/v1/forget", map[string]any{
			"install": oldInstallID,
		})
		if reqErr != nil {
			s.setLastError(reqErr.Error())
			return fmt.Errorf("failed to contact telemetry server to delete analytics data: %w", reqErr)
		}
		if statusCode < 200 || statusCode >= 300 {
			err := fmt.Errorf("telemetry server returned HTTP %d during data deletion", statusCode)
			s.setLastError(err.Error())
			return err
		}
	}

	s.mu.Lock()
	if s.state.AnalyticsInstallID == oldInstallID {
		s.cfg.AnalyticsEnabled = false
		s.state = persistedState{}
		s.sessionInit = false
		s.failures = 0
		s.retryAfter = time.Time{}
		s.lastError = ""
		s.errorDedup = make(map[string]time.Time)
		s.errorSentCount = 0
		s.saveStateLocked()
	}
	s.mu.Unlock()
	s.wakeWorker()
	return nil
}

// Status returns a snapshot of the service's current configuration and persisted state.
func (s *Service) Status() TelemetryStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureStateLoadedLocked()
	return TelemetryStatus{
		AnalyticsEnabled: s.cfg.AnalyticsEnabled,
		Configured:       s.isConfiguredLocked(),
		HasAnalyticsID:   isValidUUID(s.state.AnalyticsInstallID),
		PendingEvents:    len(s.state.Queue),
		SessionCount:     s.state.SessionCount,
		LastError:        s.lastError,
	}
}

func (s *Service) setLastError(msg string) {
	s.mu.Lock()
	s.lastError = msg
	s.mu.Unlock()
}
