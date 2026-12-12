package telemetry

import (
	"net/http"
	"time"
)

const (
	DefaultServerURL = "https://byp-telemetry.onrender.com"
	DefaultChannel   = "release"
	SDKIdentifier    = "byp-go/1.0.0"

	MaxQueueSize = 500
	MaxBatchSize = 20
	MaxEventAge  = 7 * 24 * time.Hour

	defaultFlushSoonDelay     = 3 * time.Second
	defaultFlushInterval      = 30 * time.Second
	defaultDailyCheckInterval = 1 * time.Hour
	defaultBaseBackoff        = 5 * time.Second
	defaultMaxBackoff         = 5 * time.Minute
	maxRetryAfterCap          = 1 * time.Hour
	defaultShutdownTimeout    = 1500 * time.Millisecond

	errorDedupWindow         = 60 * time.Second
	maxErrorEventsPerSession = 30
)

// DefaultWriteKey can be injected at release build time via:
// -ldflags "-X changeme/internal/telemetry.DefaultWriteKey=..."
// and overridden at runtime via the HUSH_WRITE_KEY environment variable.
var DefaultWriteKey = "hush_byp_prod_wf06ZtzIaTc1tGwPqB_t-h7o"

// Config configures the independent Hush telemetry & error diagnostic service.
type Config struct {
	ServerURL            string
	WriteKey             string
	AppVersion           string
	AppBuild             string
	Channel              string
	StoragePath          string
	AnalyticsEnabled     bool
	IsConnected          func() bool
	HTTPClient           *http.Client
	Now                  func() time.Time
	FlushSoonDelay       time.Duration
	FlushInterval        time.Duration
	DailyCheckInterval   time.Duration
	BaseBackoff          time.Duration
	MaxBackoff           time.Duration
	ShutdownFlushTimeout time.Duration
	DeviceOS             string
	DeviceModel          string
	DeviceLocale         string
}

// QueuedEvent represents a single persisted Hush event awaiting delivery.
type QueuedEvent struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	At      string         `json:"at"`
	Session string         `json:"session"`
	Props   map[string]any `json:"props,omitempty"`
}

type persistedState struct {
	AnalyticsInstallID string        `json:"analyticsInstallId,omitempty"`
	FirstOpenedSent    bool          `json:"firstOpenedSent,omitempty"`
	SessionCount       int           `json:"sessionCount,omitempty"`
	PrevForegroundSec  int           `json:"prevForegroundSec,omitempty"`
	LastSeenVersion    string        `json:"lastSeenVersion,omitempty"`
	LastDailyActiveUTC string        `json:"lastDailyActiveUtc,omitempty"`
	Queue              []QueuedEvent `json:"queue,omitempty"`
}

// TelemetryStatus summarizes the client's local analytics and error diagnostic readiness for the UI.
type TelemetryStatus struct {
	AnalyticsEnabled bool   `json:"analyticsEnabled"`
	Configured       bool   `json:"configured"`
	HasAnalyticsID   bool   `json:"hasAnalyticsId"`
	PendingEvents    int    `json:"pendingEvents"`
	SessionCount     int    `json:"sessionCount"`
	LastError        string `json:"lastError"`
}

// ErrorContext carries optional, strictly closed-enum metadata alongside a tracked error.
type ErrorContext struct {
	Mode       string
	TunEngine  string
	TunBackend string
	Component  string
	Elevated   *bool
	HTTPStatus int
	Win32Code  int
	Recovered  bool
}

// FrontendErrorReport receives raw error data from React/WebView2 to be scrubbed,
// classified into closed enums, and one-way hashed strictly on the Go side.
type FrontendErrorReport struct {
	Source    string `json:"source"`
	Name      string `json:"name"`
	Message   string `json:"message"`
	Component string `json:"component"`
}
