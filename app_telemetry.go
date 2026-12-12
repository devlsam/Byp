package main

import (
	"context"
	"time"

	"changeme/internal/telemetry"
)

const hushRequestTimeout = 80 * time.Second

func (a *AppService) initTelemetry() {
	if a.store == nil {
		return
	}
	settings := a.store.GetSettings()
	a.telemetry = telemetry.NewService(telemetry.Config{
		AppVersion:       AppVersion,
		AppBuild:         AppVersion,
		Channel:          telemetry.DefaultChannel,
		StoragePath:      a.store.TelemetryFilePath(),
		AnalyticsEnabled: settings.AnalyticsEnabled,
		IsConnected:      a.isConnected,
	})
}

func (a *AppService) telemetryContext() (context.Context, context.CancelFunc) {
	base := a.ctx
	if base == nil {
		base = context.Background()
	}
	return context.WithTimeout(base, hushRequestTimeout)
}

func (a *AppService) onWindowRestoredFromTray(source string) {
	if a.telemetry != nil {
		a.telemetry.TrackWindowRestoredFromTray(source)
	}
}

func (a *AppService) onWindowHidden() {
	if a.telemetry != nil {
		a.telemetry.TrackWindowHidden()
	}
}

func (a *AppService) onVPNConnected(mode, tunEngine, tunBackend, protocol, splitMode string) {
	if a.telemetry != nil {
		a.telemetry.TrackVPNConnected(mode, tunEngine, tunBackend, protocol, splitMode)
	}
}

func (a *AppService) onVPNDisconnected(mode, tunEngine, tunBackend string, durationSec int) {
	if a.telemetry != nil {
		a.telemetry.TrackVPNDisconnected(mode, tunEngine, tunBackend, durationSec)
	}
}

func (a *AppService) onVPNFailed(mode, tunEngine string, err error) {
	if a.telemetry != nil {
		a.telemetry.TrackVPNFailed(mode, tunEngine, err)
		a.telemetry.TrackError("vpn", "connect", err, telemetry.ErrorContext{
			Mode:      mode,
			TunEngine: tunEngine,
		})
	}
}

func (a *AppService) onAppError(area, action string, err error, ctx telemetry.ErrorContext) {
	if a.telemetry != nil && err != nil {
		a.telemetry.TrackError(area, action, err, ctx)
	}
}

// ReportFrontendError forwards a frontend runtime/render error to the Go-side privacy scrubber
// and SHA-256 fingerprinter. Raw strings are never persisted or transmitted.
func (a *AppService) ReportFrontendError(report telemetry.FrontendErrorReport) {
	if a.telemetry != nil {
		a.telemetry.TrackFrontendError(report)
	}
}

// GetTelemetryStatus returns the current Hush analytics and error diagnostic status.
func (a *AppService) GetTelemetryStatus() telemetry.TelemetryStatus {
	if a.telemetry == nil {
		return telemetry.TelemetryStatus{}
	}
	return a.telemetry.Status()
}

// SetAnalyticsEnabled updates the user's opt-in anonymous analytics preference.
func (a *AppService) SetAnalyticsEnabled(enabled bool) (telemetry.TelemetryStatus, error) {
	a.mu.Lock()
	settings := a.store.GetSettings()
	settings.AnalyticsEnabled = enabled
	err := a.store.UpdateSettings(settings)
	a.mu.Unlock()

	if err != nil {
		return a.GetTelemetryStatus(), err
	}
	if a.telemetry != nil {
		a.telemetry.SetAnalyticsEnabled(enabled)
	}
	a.log("Anonymous analytics updated: enabled=%v", enabled)
	return a.GetTelemetryStatus(), nil
}

// DeleteAnalyticsData deletes server-side analytics data for this install via /v1/forget
// and clears local analytics identifiers and queued events.
func (a *AppService) DeleteAnalyticsData() (telemetry.TelemetryStatus, error) {
	if a.telemetry == nil {
		return telemetry.TelemetryStatus{}, nil
	}
	ctx, cancel := a.telemetryContext()
	defer cancel()

	delErr := a.telemetry.DeleteAnalyticsData(ctx)

	a.mu.Lock()
	settings := a.store.GetSettings()
	settings.AnalyticsEnabled = false
	_ = a.store.UpdateSettings(settings)
	a.mu.Unlock()

	if delErr != nil {
		a.log("Delete analytics data warning: %v", delErr)
		return a.GetTelemetryStatus(), delErr
	}
	a.log("Anonymous analytics data deleted and opted out")
	return a.GetTelemetryStatus(), nil
}
