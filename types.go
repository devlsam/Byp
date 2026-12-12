package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"changeme/internal/core"
	"changeme/internal/plugins"
	"changeme/internal/storage"
	"changeme/internal/tun"
)

// PingEvent represents a latency update event emitted to the frontend.
type PingEvent struct {
	ID   string `json:"id"`
	Ping int64  `json:"ping"`
}

// ConnectionPingEvent represents the live latency of an active VPN/proxy connection.
type ConnectionPingEvent struct {
	Ping int64  `json:"ping"`
	Host string `json:"host"`
}

// VpnStatusEvent represents an active connection status update event.
type VpnStatusEvent struct {
	Connected        bool   `json:"connected"`
	ActiveProfileID  string `json:"activeProfileId"`
	ActiveMode       string `json:"activeMode"`
	ActiveTunBackend string `json:"activeTunBackend"`
}

// AppState represents the comprehensive state of the desktop client.
type AppState struct {
	Connected        bool              `json:"connected"`
	ActiveProfileID  string            `json:"activeProfileId"`
	ActiveMode       string            `json:"activeMode"`
	ActiveTunBackend string            `json:"activeTunBackend"`
	CoreVersion      string            `json:"coreVersion"`
	Settings         storage.Settings  `json:"settings"`
	Stats            core.TrafficStats `json:"stats"`
}

// UpdateInfo represents release details returned when checking for updates.
type UpdateInfo struct {
	Available      bool   `json:"available"`
	Version        string `json:"version"`
	Name           string `json:"name"`
	Notes          string `json:"notes"`
	PublishedAt    string `json:"publishedAt"`
	CurrentVersion string `json:"currentVersion"`
}

// LogEntry represents a structured real-time developer log line.
type LogEntry struct {
	ID        uint64 `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Source    string `json:"source"`
	Message   string `json:"message"`
}

func init() {
	application.RegisterEvent[core.TrafficStats]("traffic:update")
	application.RegisterEvent[string]("log:new")
	application.RegisterEvent[PingEvent]("profile:ping")
	application.RegisterEvent[ConnectionPingEvent]("connection:ping")
	application.RegisterEvent[VpnStatusEvent]("vpn:status")
	application.RegisterEvent[tun.ZeltunStats]("tun:stats")
	application.RegisterEvent[plugins.PluginProgressEvent]("plugin:progress")
	application.RegisterEvent[LogEntry]("devlog:entry")
	application.RegisterEvent[bool]("devlog:clear")
}
