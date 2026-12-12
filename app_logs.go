package main

import (
	"bytes"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const maxDevLogEntries = 1000

var stdLogPrefixRegex = regexp.MustCompile(`^\d{4}/\d{2}/\d{2}\s+\d{2}:\d{2}:\d{2}(?:\.\d+)?\s+`)

type devLogWriter struct {
	svc *AppService
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *devLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	_, _ = w.buf.Write(p)
	for {
		line, err := w.buf.ReadString('\n')
		if err != nil {
			// Put partial line back until newline arrives.
			w.buf.Reset()
			w.buf.WriteString(line)
			break
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		trimmed = stdLogPrefixRegex.ReplaceAllString(trimmed, "")
		if trimmed != "" {
			w.svc.appendLogEntry("", "", trimmed)
		}
	}
	return len(p), nil
}

func (a *AppService) initLogCapture() {
	a.logMu.Lock()
	if a.logHooked {
		a.logMu.Unlock()
		return
	}
	a.logHooked = true
	a.logMu.Unlock()

	log.SetOutput(io.MultiWriter(os.Stderr, &devLogWriter{svc: a}))
}

func classifyLogEntry(sourceHint, levelHint, raw string) (source, level, cleanMsg string) {
	cleanMsg = strings.TrimSpace(raw)
	lower := strings.ToLower(cleanMsg)

	source = strings.ToUpper(strings.TrimSpace(sourceHint))
	if source == "" {
		switch {
		case strings.HasPrefix(cleanMsg, "[Zeltun]"):
			source = "ZELTUN"
			cleanMsg = strings.TrimSpace(strings.TrimPrefix(cleanMsg, "[Zeltun]"))
		case strings.HasPrefix(cleanMsg, "[Updater]"):
			source = "UPDATER"
			cleanMsg = strings.TrimSpace(strings.TrimPrefix(cleanMsg, "[Updater]"))
		case strings.Contains(lower, "xray") || strings.Contains(lower, "libxray"):
			source = "XRAY"
		case strings.Contains(lower, "ghost lane") || strings.Contains(lower, "plugin") || strings.Contains(lower, "driver"):
			source = "PLUGIN"
		case strings.Contains(lower, "tun") || strings.Contains(lower, "wintun") || strings.Contains(lower, "zeltun") || strings.Contains(lower, "dns") || strings.Contains(lower, "nrpt"):
			source = "TUN"
		case strings.Contains(lower, "network") || strings.Contains(lower, "gateway") || strings.Contains(lower, "adapter") || strings.Contains(lower, "proxy"):
			source = "NET"
		default:
			source = "APP"
		}
	} else if source == "ZELTUN" {
		cleanMsg = strings.TrimSpace(strings.TrimPrefix(cleanMsg, "[Zeltun]"))
	}

	level = strings.ToLower(strings.TrimSpace(levelHint))
	if level == "" {
		hasNilErr := strings.Contains(lower, "err=<nil>") || strings.Contains(lower, "err=nil")
		switch {
		case strings.Contains(lower, "fatal") || strings.Contains(lower, "panic"):
			level = "error"
		case !hasNilErr && (strings.Contains(lower, "failed") || strings.Contains(lower, "error") || strings.Contains(lower, "err=")):
			level = "error"
		case strings.Contains(lower, "warning") || strings.Contains(lower, "warn:") || strings.Contains(lower, "retry") || strings.Contains(lower, "timed out") || strings.Contains(lower, "timeout"):
			level = "warn"
		default:
			level = "info"
		}
	}

	return source, level, cleanMsg
}

func (a *AppService) appendLogEntry(sourceHint, levelHint, raw string) {
	source, level, cleanMsg := classifyLogEntry(sourceHint, levelHint, raw)
	if cleanMsg == "" {
		return
	}

	a.logMu.Lock()
	a.logSeq++
	entry := LogEntry{
		ID:        a.logSeq,
		Timestamp: time.Now().Format("15:04:05.000"),
		Level:     level,
		Source:    source,
		Message:   cleanMsg,
	}
	a.logEntries = append(a.logEntries, entry)
	if len(a.logEntries) > maxDevLogEntries {
		excess := len(a.logEntries) - maxDevLogEntries
		copy(a.logEntries, a.logEntries[excess:])
		for i := maxDevLogEntries; i < len(a.logEntries); i++ {
			a.logEntries[i] = LogEntry{}
		}
		a.logEntries = a.logEntries[:maxDevLogEntries]
	}
	app := a.app
	a.logMu.Unlock()

	if app != nil {
		app.Event.Emit("devlog:entry", entry)
	}
}

// GetDeveloperLogs returns a snapshot of the buffered real-time application logs.
func (a *AppService) GetDeveloperLogs() []LogEntry {
	a.logMu.Lock()
	defer a.logMu.Unlock()

	out := make([]LogEntry, len(a.logEntries))
	copy(out, a.logEntries)
	return out
}

// ClearDeveloperLogs clears the in-memory developer log buffer and notifies open log windows.
func (a *AppService) ClearDeveloperLogs() {
	a.logMu.Lock()
	a.logEntries = nil
	app := a.app
	a.logMu.Unlock()

	if app != nil {
		app.Event.Emit("devlog:clear", true)
	}
}

// OpenDeveloperLogsWindow opens or focuses a dedicated real-time terminal window for live logs.
func (a *AppService) OpenDeveloperLogsWindow() {
	if a.app == nil {
		return
	}
	if w, ok := a.app.Window.GetByName("devlogs"); ok {
		w.Show()
		w.Restore()
		w.Focus()
		return
	}

	a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "devlogs",
		Title:            "BYP Developer Logs",
		Width:            880,
		Height:           580,
		MinWidth:         640,
		MinHeight:        420,
		Frameless:        true,
		DisableResize:    false,
		BackgroundColour: application.NewRGB(13, 14, 18),
		URL:              "/?window=devlogs",
	})
}
