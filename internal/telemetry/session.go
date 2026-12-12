package telemetry

import (
	"strings"
	"time"
)

func (s *Service) ensureInstallIDLocked() {
	if !isValidUUID(s.state.AnalyticsInstallID) {
		s.state.AnalyticsInstallID = newUUIDv4()
	}
}

func (s *Service) initAnalyticsSessionLocked() {
	if s.sessionInit {
		return
	}
	s.sessionInit = true
	now := s.cfg.Now().UTC()

	s.ensureInstallIDLocked()

	if !s.state.FirstOpenedSent {
		s.state.FirstOpenedSent = true
		s.enqueueLocked("app_first_opened", nil, now)
	}

	s.state.SessionCount++
	sessionProps := map[string]any{
		"entry": "launch",
		"n":     s.state.SessionCount,
	}
	if s.state.SessionCount > 1 && s.state.PrevForegroundSec > 0 {
		sessionProps["prev_fg_s"] = s.state.PrevForegroundSec
	}
	s.enqueueLocked("session_started", sessionProps, now)

	if s.state.LastSeenVersion != "" && s.state.LastSeenVersion != s.cfg.AppVersion {
		s.enqueueLocked("app_updated", map[string]any{
			"from_version": s.state.LastSeenVersion,
			"to_version":   s.cfg.AppVersion,
		}, now)
	}
	s.state.LastSeenVersion = s.cfg.AppVersion

	connected := false
	if s.cfg.IsConnected != nil {
		connected = s.cfg.IsConnected()
	}
	s.maybeEnqueueDailyActiveLocked(connected, now)
}

func (s *Service) maybeEnqueueDailyActiveLocked(connected bool, now time.Time) bool {
	if !s.cfg.AnalyticsEnabled {
		return false
	}
	utcNow := now.UTC()
	today := utcNow.Format("2006-01-02")
	if s.state.LastDailyActiveUTC == today {
		return false
	}
	s.state.LastDailyActiveUTC = today
	s.enqueueLocked("daily_active", map[string]any{
		"connected":      connected,
		"window_visible": !s.windowHidden,
	}, utcNow)
	return true
}

func (s *Service) foregroundSecondsLocked(now time.Time) int {
	sec := s.fgAccumSec
	if !s.windowHidden && !s.activeSince.IsZero() {
		if delta := int(now.Sub(s.activeSince).Seconds()); delta > 0 {
			sec += delta
		}
	}
	return sec
}

func addVPNModeProps(props map[string]any, mode, tunEngine, tunBackend string) string {
	normMode := normalizeMode(mode)
	if normMode == "" {
		normMode = strings.ToLower(strings.TrimSpace(mode))
	}
	props["mode"] = normMode
	if normMode == "tun" || normMode == "upstream" {
		if eng := normalizeTunEngine(tunEngine); eng != "" {
			props["tun_engine"] = eng
		} else if tunEngine != "" {
			props["tun_engine"] = tunEngine
		}
		if be := normalizeTunBackend(tunBackend); be != "" {
			props["tun_backend"] = be
		} else if tunBackend != "" {
			props["tun_backend"] = tunBackend
		}
	}
	return normMode
}

