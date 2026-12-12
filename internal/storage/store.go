package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

const (
	saveDebounceInterval = 250 * time.Millisecond
	saveRetryInterval    = 2 * time.Second
)

// Lock hierarchy: ioMu -> mu -> saveMu.
type Store struct {
	ioMu      sync.Mutex
	mu        sync.RWMutex
	filePath  string
	data      StoreData
	saveMu    sync.Mutex
	saveTimer *time.Timer
	saveGen   uint64
	dirty     bool
}

func NewStore() (*Store, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}
	appDir := filepath.Join(configDir, "StarClient")
	if err := os.MkdirAll(appDir, 0700); err != nil {
		return nil, fmt.Errorf("create config directory %q: %w", appDir, err)
	}
	filePath := filepath.Join(appDir, "config.json")

	s := &Store{
		filePath: filePath,
		data: StoreData{
			Profiles:      []Profile{},
			Subscriptions: []Subscription{},
			Settings:      defaultSettings(),
		},
	}

	if err := s.load(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if saveErr := s.Save(); saveErr != nil {
				return s, saveErr
			}
			return s, nil
		}
		// Never clobber an unreadable or corrupted config.json on load failure.
		if backupPath, bErr := backupCorruptFile(filePath); bErr == nil && backupPath != "" {
			log.Printf("[Storage] Backed up unreadable config.json to %s (err=%v)", backupPath, err)
		} else {
			log.Printf("[Storage] Failed to load config.json cleanly: %v", err)
		}
		return s, err
	}

	return s, nil
}

func backupCorruptFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	backupPath := fmt.Sprintf("%s.corrupt.%d", path, time.Now().Unix())
	if err := os.WriteFile(backupPath, raw, 0600); err != nil {
		return "", err
	}
	return backupPath, nil
}

func (s *Store) load() error {
	rawBytes, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	var rawDoc struct {
		Profiles      []Profile       `json:"profiles"`
		Subscriptions []Subscription  `json:"subscriptions"`
		Settings      json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(rawBytes, &rawDoc); err != nil {
		return err
	}

	data := StoreData{
		Profiles:      rawDoc.Profiles,
		Subscriptions: rawDoc.Subscriptions,
	}

	legacyMigrated := false
	if len(rawDoc.Settings) > 0 {
		if err := json.Unmarshal(rawDoc.Settings, &data.Settings); err != nil {
			return err
		}
		// Migrate legacy "mullvadPluginEnabled" field cleanly when "ghostLanePluginEnabled" is absent.
		var legacy struct {
			GhostLanePluginEnabled *bool `json:"ghostLanePluginEnabled"`
			MullvadPluginEnabled   bool  `json:"mullvadPluginEnabled"`
		}
		if json.Unmarshal(rawDoc.Settings, &legacy) == nil &&
			legacy.GhostLanePluginEnabled == nil &&
			legacy.MullvadPluginEnabled {
			data.Settings.GhostLanePluginEnabled = true
			legacyMigrated = true
		}
	}

	settingsChanged := normalizeSettings(&data.Settings, "proxy")
	if data.Profiles == nil {
		data.Profiles = []Profile{}
	}
	repairedIDs := ensureUniqueProfileIDs(data.Profiles)
	repairedNames := repairProfileNames(data.Profiles)
	if data.Subscriptions == nil {
		data.Subscriptions = []Subscription{}
	}

	s.mu.Lock()
	s.data = data
	if repairedIDs || repairedNames || legacyMigrated || settingsChanged {
		s.scheduleSaveLocked()
	}
	s.mu.Unlock()
	return nil
}

func (s *Store) writeAtomic(payload []byte) error {
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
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
		return err
	}
	if _, err := tmpFile.Write(payload); err != nil {
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, s.filePath); err != nil {
		if rmErr := os.Remove(s.filePath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return err
		}
		if err2 := os.Rename(tmpPath, s.filePath); err2 != nil {
			return err2
		}
	}
	cleanup = false
	return nil
}

func (s *Store) armRetryTimerLocked() {
	s.saveGen++
	gen := s.saveGen
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	s.saveTimer = time.AfterFunc(saveRetryInterval, func() {
		s.flushScheduled(gen)
	})
}

// scheduleSaveLocked marks the store dirty and coalesces rapid successive mutations
// into a single deferred disk write (250ms debounce) while keeping in-memory reads fresh.
func (s *Store) scheduleSaveLocked() {
	s.saveMu.Lock()
	s.dirty = true
	s.saveGen++
	gen := s.saveGen
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	s.saveTimer = time.AfterFunc(saveDebounceInterval, func() {
		s.flushScheduled(gen)
	})
	s.saveMu.Unlock()
}

func (s *Store) flushScheduled(gen uint64) {
	s.ioMu.Lock()
	defer s.ioMu.Unlock()

	s.mu.RLock()
	s.saveMu.Lock()
	if !s.dirty || s.saveGen != gen {
		s.saveMu.Unlock()
		s.mu.RUnlock()
		return
	}
	s.saveTimer = nil
	s.saveMu.Unlock()

	payload, err := json.MarshalIndent(s.data, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		log.Printf("[Storage] Marshal failed during scheduled flush: %v", err)
		return
	}

	if err := s.writeAtomic(payload); err != nil {
		log.Printf("[Storage] Deferred save failed (retrying): %v", err)
		s.saveMu.Lock()
		s.dirty = true
		s.armRetryTimerLocked()
		s.saveMu.Unlock()
		return
	}

	s.saveMu.Lock()
	if s.saveGen == gen {
		s.dirty = false
	}
	s.saveMu.Unlock()
}

// Flush immediately persists any pending coalesced store writes to disk.
func (s *Store) Flush() error {
	s.ioMu.Lock()
	defer s.ioMu.Unlock()

	s.mu.RLock()
	s.saveMu.Lock()
	dirty := s.dirty
	snapGen := s.saveGen
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
	s.saveMu.Unlock()
	if !dirty {
		s.mu.RUnlock()
		return nil
	}
	payload, err := json.MarshalIndent(s.data, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}

	if err := s.writeAtomic(payload); err != nil {
		s.saveMu.Lock()
		s.dirty = true
		s.armRetryTimerLocked()
		s.saveMu.Unlock()
		return err
	}

	s.saveMu.Lock()
	if s.saveGen == snapGen {
		s.dirty = false
	}
	s.saveMu.Unlock()
	return nil
}

// Save immediately persists the current store state atomically.
func (s *Store) Save() error {
	s.ioMu.Lock()
	defer s.ioMu.Unlock()

	s.mu.RLock()
	s.saveMu.Lock()
	snapGen := s.saveGen
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
	s.saveMu.Unlock()
	payload, err := json.MarshalIndent(s.data, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}

	if err := s.writeAtomic(payload); err != nil {
		s.saveMu.Lock()
		s.dirty = true
		s.armRetryTimerLocked()
		s.saveMu.Unlock()
		return err
	}

	s.saveMu.Lock()
	if s.saveGen == snapGen {
		s.dirty = false
	}
	s.saveMu.Unlock()
	return nil
}

// commitMutationLocked persists the snapshot mutated under s.mu while holding s.ioMu.
// Caller must hold s.ioMu BEFORE s.mu; this method unlocks s.mu before disk I/O so readers
// remain unblocked, and invokes rollback under s.mu if disk persistence fails.
func (s *Store) commitWithMutation(mutate func() (changed bool, rollback func())) error {
	s.ioMu.Lock()
	defer s.ioMu.Unlock()

	s.mu.Lock()
	changed, rollback := mutate()
	if !changed {
		s.mu.Unlock()
		return nil
	}
	s.saveMu.Lock()
	s.saveGen++
	snapGen := s.saveGen
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
	s.saveMu.Unlock()

	payload, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		if rollback != nil {
			rollback()
		}
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()

	if err := s.writeAtomic(payload); err != nil {
		if rollback != nil {
			s.mu.Lock()
			rollback()
			s.mu.Unlock()
		}
		return err
	}

	s.saveMu.Lock()
	if s.saveGen == snapGen {
		s.dirty = false
	}
	s.saveMu.Unlock()
	return nil
}

// TelemetryFilePath returns the isolated telemetry state file path inside the app data directory.
func (s *Store) TelemetryFilePath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return filepath.Join(filepath.Dir(s.filePath), "telemetry.json")
}

func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSettings(s.data.Settings)
}

func (s *Store) UpdateSettings(st Settings) error {
	cloned := cloneSettings(st)
	normalizeSettings(&cloned, "tun")

	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Settings = cloned
	s.scheduleSaveLocked()
	return nil
}
