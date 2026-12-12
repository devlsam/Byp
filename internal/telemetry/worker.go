package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"time"
)

func (s *Service) wakeWorker() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// Start loads persisted state, initializes the bounded background worker, and
// emits native Hush lifecycle events when analytics is enabled.
func (s *Service) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.sessionInit = false
	s.fgAccumSec = 0
	s.stopCh = make(chan struct{})
	s.workerDoneCh = make(chan struct{})
	s.ensureStateLoadedLocked()
	s.activeSince = s.cfg.Now()

	if s.cfg.AnalyticsEnabled {
		s.initAnalyticsSessionLocked()
		s.saveStateLocked()
		if len(s.state.Queue) > 0 {
			s.wakeWorker()
		}
	}
	doneCh := s.workerDoneCh
	stopCh := s.stopCh
	s.mu.Unlock()

	go s.workerLoop(stopCh, doneCh)
}

// FlushNow synchronously flushes queued events (intended for tests and bounded shutdown).
func (s *Service) FlushNow(ctx context.Context) error {
	_, err := s.flushOnce(ctx, false)
	return err
}

// Shutdown stops the background worker, persists foreground session duration,
// and attempts a bounded final flush without blocking application exit.
func (s *Service) Shutdown() {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return
	}
	s.started = false
	now := s.cfg.Now()
	if s.cfg.AnalyticsEnabled {
		s.state.PrevForegroundSec = s.foregroundSecondsLocked(now)
		s.saveStateLocked()
	}
	stopCh := s.stopCh
	doneCh := s.workerDoneCh
	shouldFlush := s.cfg.AnalyticsEnabled && s.isConfiguredLocked() && len(s.state.Queue) > 0 && !now.Before(s.retryAfter)
	timeout := s.cfg.ShutdownFlushTimeout
	s.mu.Unlock()

	close(stopCh)
	if doneCh != nil {
		waitTimer := time.NewTimer(timeout)
		select {
		case <-doneCh:
			waitTimer.Stop()
		case <-waitTimer.C:
		}
	}

	if shouldFlush {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		_, _ = s.flushOnce(ctx, true)
		cancel()
	}
}

func (s *Service) workerLoop(stopCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)

	var soonTimer *time.Timer
	var soonC <-chan time.Time
	var periodicTicker *time.Ticker
	var periodicC <-chan time.Time
	var dailyTicker *time.Ticker
	var dailyC <-chan time.Time

	stopSoonTimer := func() {
		if soonTimer != nil {
			if !soonTimer.Stop() {
				select {
				case <-soonTimer.C:
				default:
				}
			}
			soonTimer = nil
			soonC = nil
		}
	}
	armSoonTimer := func(d time.Duration) {
		if d <= 0 {
			d = s.cfg.FlushSoonDelay
		}
		stopSoonTimer()
		soonTimer = time.NewTimer(d)
		soonC = soonTimer.C
	}
	syncTickers := func(enabled bool) {
		if enabled {
			if periodicTicker == nil {
				periodicTicker = time.NewTicker(s.cfg.FlushInterval)
				periodicC = periodicTicker.C
			}
			if dailyTicker == nil {
				dailyTicker = time.NewTicker(s.cfg.DailyCheckInterval)
				dailyC = dailyTicker.C
			}
		} else {
			stopSoonTimer()
			if periodicTicker != nil {
				periodicTicker.Stop()
				periodicTicker = nil
				periodicC = nil
			}
			if dailyTicker != nil {
				dailyTicker.Stop()
				dailyTicker = nil
				dailyC = nil
			}
		}
	}

	defer func() {
		stopSoonTimer()
		if periodicTicker != nil {
			periodicTicker.Stop()
		}
		if dailyTicker != nil {
			dailyTicker.Stop()
		}
	}()

	s.mu.Lock()
	syncTickers(s.cfg.AnalyticsEnabled && s.isConfiguredLocked())
	s.mu.Unlock()

	runFlush := func() {
		for batchStep := 0; batchStep < 8; batchStep++ {
			more, err := s.flushWithStop(stopCh)
			if err != nil {
				s.mu.Lock()
				retryAt := s.retryAfter
				now := s.cfg.Now()
				enabled := s.cfg.AnalyticsEnabled && s.isConfiguredLocked()
				qLen := len(s.state.Queue)
				s.mu.Unlock()
				if enabled && qLen > 0 && retryAt.After(now) {
					armSoonTimer(retryAt.Sub(now))
				}
				return
			}
			if !more {
				return
			}
		}
		// Still more batches remaining after bounded burst: re-schedule shortly.
		armSoonTimer(s.cfg.FlushSoonDelay)
	}

	for {
		select {
		case <-stopCh:
			return
		case <-s.wakeCh:
			s.mu.Lock()
			enabled := s.cfg.AnalyticsEnabled && s.isConfiguredLocked()
			qLen := len(s.state.Queue)
			delay := s.cfg.FlushSoonDelay
			retryAt := s.retryAfter
			now := s.cfg.Now()
			s.mu.Unlock()

			syncTickers(enabled)
			if !enabled || qLen == 0 {
				continue
			}
			if retryAt.After(now) {
				if soonTimer == nil {
					if wait := retryAt.Sub(now); wait > delay {
						delay = wait
					}
					armSoonTimer(delay)
				}
				continue
			}
			if qLen >= MaxBatchSize {
				stopSoonTimer()
				runFlush()
			} else if soonTimer == nil {
				armSoonTimer(delay)
			}
		case <-soonC:
			soonTimer = nil
			soonC = nil
			runFlush()
		case <-periodicC:
			s.mu.Lock()
			hasPending := s.cfg.AnalyticsEnabled && s.isConfiguredLocked() && len(s.state.Queue) > 0
			s.mu.Unlock()
			if hasPending {
				runFlush()
			}
		case <-dailyC:
			connected := false
			if s.cfg.IsConnected != nil {
				connected = s.cfg.IsConnected()
			}
			s.CheckDailyActive(connected)
		}
	}
}

func (s *Service) flushWithStop(stopCh <-chan struct{}) (bool, error) {
	ctx, cancel := context.WithCancel(context.Background())
	doneWatch := make(chan struct{})
	go func() {
		select {
		case <-stopCh:
			cancel()
		case <-doneWatch:
		}
	}()
	more, err := s.flushOnce(ctx, false)
	close(doneWatch)
	cancel()
	return more, err
}

func (s *Service) flushOnce(ctx context.Context, bypassBackoff bool) (bool, error) {
	s.mu.Lock()
	if !s.cfg.AnalyticsEnabled || !s.isConfiguredLocked() || s.inFlightFlush {
		s.mu.Unlock()
		return false, nil
	}
	now := s.cfg.Now()
	if !bypassBackoff && now.Before(s.retryAfter) {
		s.mu.Unlock()
		return false, nil
	}
	pruned := s.pruneQueueLocked(now.UTC())
	if len(s.state.Queue) == 0 || !isValidUUID(s.state.AnalyticsInstallID) {
		if pruned {
			s.saveStateLocked()
		}
		s.mu.Unlock()
		return false, nil
	}

	batchSize := len(s.state.Queue)
	if batchSize > MaxBatchSize {
		batchSize = MaxBatchSize
	}
	batch := make([]QueuedEvent, batchSize)
	copy(batch, s.state.Queue[:batchSize])
	installID := s.state.AnalyticsInstallID
	appVersion := s.cfg.AppVersion
	appBuild := s.cfg.AppBuild
	deviceOS := s.cfg.DeviceOS
	deviceModel := s.cfg.DeviceModel
	deviceLocale := s.cfg.DeviceLocale
	channel := s.cfg.Channel
	s.inFlightFlush = true
	s.flushDoneCh = make(chan struct{})
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.inFlightFlush = false
		if s.flushDoneCh != nil {
			close(s.flushDoneCh)
			s.flushDoneCh = nil
		}
		s.mu.Unlock()
	}()

	payloadEvents := make([]map[string]any, len(batch))
	for i, ev := range batch {
		props := ev.Props
		if props == nil {
			props = map[string]any{}
		}
		payloadEvents[i] = map[string]any{
			"id":      ev.ID,
			"install": installID,
			"session": ev.Session,
			"name":    ev.Name,
			"at":      ev.At,
			"props":   props,
		}
	}

	reqBody := map[string]any{
		"sent_at": now.UTC().Format(time.RFC3339Nano),
		"sdk":     SDKIdentifier,
		"context": map[string]any{
			"version":  appVersion,
			"build":    appBuild,
			"platform": runtime.GOOS,
			"os":       deviceOS,
			"device":   deviceModel,
			"locale":   deviceLocale,
			"channel":  channel,
		},
		"events": payloadEvents,
	}

	statusCode, retryAfterHdr, reqErr := s.doJSON(ctx, http.MethodPost, "/v1/events", reqBody)
	permanentDone := reqErr == nil && ((statusCode >= 200 && statusCode < 300) ||
		(statusCode >= 400 && statusCode < 500 &&
			statusCode != http.StatusTooManyRequests &&
			statusCode != http.StatusRequestTimeout))

	s.mu.Lock()
	defer s.mu.Unlock()

	if permanentDone {
		sentIDs := make(map[string]struct{}, len(batch))
		for _, ev := range batch {
			sentIDs[ev.ID] = struct{}{}
		}
		remaining := make([]QueuedEvent, 0, len(s.state.Queue))
		for _, ev := range s.state.Queue {
			if _, ok := sentIDs[ev.ID]; !ok {
				remaining = append(remaining, ev)
			}
		}
		s.state.Queue = remaining
		s.failures = 0
		s.retryAfter = time.Time{}
		if statusCode >= 200 && statusCode < 300 {
			s.lastError = ""
		} else {
			s.lastError = fmt.Sprintf("hush ingest rejected batch (HTTP %d)", statusCode)
		}
		s.saveStateLocked()
		return len(s.state.Queue) > 0, nil
	}

	if errors.Is(reqErr, context.Canceled) {
		return false, reqErr
	}

	s.failures++
	curNow := s.cfg.Now()
	delay := s.computeBackoffLocked(retryAfterHdr, curNow)
	s.retryAfter = curNow.Add(delay)
	if reqErr != nil {
		s.lastError = reqErr.Error()
		return false, reqErr
	}
	s.lastError = fmt.Sprintf("hush ingest temporary failure (HTTP %d)", statusCode)
	return false, errors.New(s.lastError)
}

