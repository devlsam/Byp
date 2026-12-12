package telemetry

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

func (s *Service) ensureStateLoadedLocked() {
	if s.stateLoaded {
		return
	}
	s.loadStateLocked()
}

func (s *Service) loadStateLocked() {
	s.stateLoaded = true
	if s.cfg.StoragePath == "" {
		return
	}
	raw, err := os.ReadFile(s.cfg.StoragePath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("[Telemetry] Failed reading state file %s: %v", s.cfg.StoragePath, err)
		}
		return
	}
	var st persistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		log.Printf("[Telemetry] Corrupt telemetry state %s (preserving file): %v", s.cfg.StoragePath, err)
		return
	}
	if st.AnalyticsInstallID != "" && !isValidUUID(st.AnalyticsInstallID) {
		st.AnalyticsInstallID = ""
	}
	s.state = st
	s.pruneQueueLocked(s.cfg.Now().UTC())
}

func (s *Service) saveStateLocked() {
	if s.cfg.StoragePath == "" {
		return
	}
	dir := filepath.Dir(s.cfg.StoragePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return
	}
	tmpFile, err := os.CreateTemp(dir, "telemetry-*.tmp")
	if err != nil {
		return
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmpFile.Chmod(0600); err != nil && runtime.GOOS != "windows" {
		return
	}
	if _, err := tmpFile.Write(data); err != nil {
		return
	}
	if err := tmpFile.Close(); err != nil {
		return
	}

	if err := os.Rename(tmpPath, s.cfg.StoragePath); err != nil {
		if rmErr := os.Remove(s.cfg.StoragePath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return
		}
		if err2 := os.Rename(tmpPath, s.cfg.StoragePath); err2 != nil {
			return
		}
	}
	cleanup = false
}

func (s *Service) capQueueLocked() {
	if len(s.state.Queue) <= MaxQueueSize {
		return
	}
	tail := s.state.Queue[len(s.state.Queue)-MaxQueueSize:]
	s.state.Queue = slices.Clone(tail)
}

func (s *Service) pruneQueueLocked(now time.Time) bool {
	if len(s.state.Queue) == 0 {
		return false
	}
	cutoff := now.Add(-MaxEventAge)
	kept := make([]QueuedEvent, 0, len(s.state.Queue))
	changed := false
	for _, ev := range s.state.Queue {
		if !isValidUUID(ev.ID) || !isAllowedEventName(ev.Name) {
			changed = true
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, ev.At)
		if err != nil {
			at, err = time.Parse(time.RFC3339, ev.At)
		}
		if err != nil || at.Before(cutoff) {
			changed = true
			continue
		}
		kept = append(kept, ev)
	}
	if len(kept) > MaxQueueSize {
		kept = slices.Clone(kept[len(kept)-MaxQueueSize:])
		changed = true
	}
	s.state.Queue = kept
	return changed
}

func (s *Service) enqueueLocked(name string, props map[string]any, at time.Time) {
	s.enqueuePreparedLocked(name, SanitizeProps(name, props), at)
}

func (s *Service) enqueuePreparedLocked(name string, cleanProps map[string]any, at time.Time) {
	if !s.cfg.AnalyticsEnabled || !isAllowedEventName(name) {
		return
	}
	s.ensureInstallIDLocked()
	ev := QueuedEvent{
		ID:      newUUIDv4(),
		Name:    name,
		At:      at.UTC().Format(time.RFC3339Nano),
		Session: s.sessionID,
		Props:   cleanProps,
	}
	s.state.Queue = append(s.state.Queue, ev)
	s.capQueueLocked()
}

