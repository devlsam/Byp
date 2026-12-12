package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"changeme/internal/core"
	"changeme/internal/storage"
	"changeme/internal/telemetry"
)

const maxSubscriptionResponseBytes = 10 << 20 // 10 MiB safety cap

// GetProfiles returns all configured profiles.
func (a *AppService) GetProfiles() []storage.Profile {
	return a.store.GetProfiles()
}

// GetSubscriptions returns all subscriptions.
func (a *AppService) GetSubscriptions() []storage.Subscription {
	return a.store.GetSubscriptions()
}

// ImportFromClipboard parses one or more share links from text into stored profiles.
func (a *AppService) ImportFromClipboard(content string) (int, error) {
	profiles, err := a.xrayMgr.ParseShareLinks(content)
	if err != nil {
		a.log("Failed to parse links from clipboard: %v", err)
		a.onAppError("profile", "import_clipboard", err, telemetry.ErrorContext{Component: "configs"})
		return 0, err
	}

	if err := a.store.AddProfiles(profiles); err != nil {
		a.onAppError("profile", "import_clipboard", err, telemetry.ErrorContext{Component: "configs"})
		return 0, err
	}

	a.log("Successfully imported %d profile(s)", len(profiles))
	return len(profiles), nil
}

func (a *AppService) fetchAndParseSubscription(subURL, secretKey, action string) ([]storage.Profile, error) {
	req, err := http.NewRequest(http.MethodGet, subURL, nil)
	if err != nil {
		a.onAppError("subscription", action, err, telemetry.ErrorContext{Component: "configs"})
		return nil, err
	}
	req.Header.Set("User-Agent", "v2rayN/6.23")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		a.log("Subscription request failed: %v", err)
		a.onAppError("subscription", action, err, telemetry.ErrorContext{Component: "configs"})
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("subscription server returned HTTP %d", resp.StatusCode)
		a.onAppError("subscription", action, err, telemetry.ErrorContext{Component: "configs", HTTPStatus: resp.StatusCode})
		return nil, err
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionResponseBytes+1))
	if err != nil {
		a.onAppError("subscription", action, err, telemetry.ErrorContext{Component: "configs", HTTPStatus: resp.StatusCode})
		return nil, err
	}
	if len(bodyBytes) > maxSubscriptionResponseBytes {
		err := fmt.Errorf("subscription response exceeded %d byte limit", maxSubscriptionResponseBytes)
		a.onAppError("subscription", action, err, telemetry.ErrorContext{Component: "configs", HTTPStatus: resp.StatusCode})
		return nil, err
	}

	profiles, err := a.xrayMgr.ParseShareLinksWithKey(string(bodyBytes), secretKey)
	if err != nil {
		wrapped := fmt.Errorf("failed to parse subscription profiles: %w", err)
		a.onAppError("subscription", action, wrapped, telemetry.ErrorContext{Component: "configs", HTTPStatus: resp.StatusCode})
		return nil, wrapped
	}
	return profiles, nil
}

// AddSubscription downloads remote subscription configurations and saves the extracted profiles.
func (a *AppService) AddSubscription(name string, subURL string) error {
	return a.AddSubscriptionWithKey(name, subURL, "")
}

// AddSubscriptionWithKey downloads a remote subscription (including optional Age-encrypted payloads) and saves its profiles.
func (a *AppService) AddSubscriptionWithKey(name string, subURL string, secretKey string) error {
	a.log("Fetching subscription from %s...", subURL)

	profiles, err := a.fetchAndParseSubscription(subURL, secretKey, "sub_add")
	if err != nil {
		return err
	}

	subID := fmt.Sprintf("sub-%d", time.Now().UnixNano())
	for i := range profiles {
		profiles[i].SubscriptionID = subID
	}

	sub := storage.Subscription{
		ID:           subID,
		Name:         name,
		URL:          subURL,
		SecretKey:    secretKey,
		ProfileCount: len(profiles),
		UpdatedAt:    time.Now(),
	}

	if err := a.store.SaveSubscription(sub); err != nil {
		a.onAppError("subscription", "sub_add", err, telemetry.ErrorContext{Component: "configs"})
		return err
	}
	if err := a.store.AddProfiles(profiles); err != nil {
		a.onAppError("subscription", "sub_add", err, telemetry.ErrorContext{Component: "configs"})
		return err
	}

	a.log("Added subscription '%s' with %d profile(s)", name, len(profiles))
	return nil
}

// UpdateSubscription refreshes an existing subscription by ID.
func (a *AppService) UpdateSubscription(subID string) error {
	subs := a.store.GetSubscriptions()
	var target *storage.Subscription
	for _, s := range subs {
		if s.ID == subID {
			target = &s
			break
		}
	}
	if target == nil {
		return fmt.Errorf("subscription not found: %s", subID)
	}

	a.log("Updating subscription '%s' from %s...", target.Name, target.URL)

	profiles, err := a.fetchAndParseSubscription(target.URL, target.SecretKey, "sub_update")
	if err != nil {
		return err
	}

	_ = a.store.DeleteProfilesBySubscription(subID)

	for i := range profiles {
		profiles[i].SubscriptionID = subID
	}

	target.ProfileCount = len(profiles)
	target.UpdatedAt = time.Now()

	if err := a.store.SaveSubscription(*target); err != nil {
		a.onAppError("subscription", "sub_update", err, telemetry.ErrorContext{Component: "configs"})
		return err
	}
	if err := a.store.AddProfiles(profiles); err != nil {
		a.onAppError("subscription", "sub_update", err, telemetry.ErrorContext{Component: "configs"})
		return err
	}

	a.log("Updated subscription '%s' with %d profile(s)", target.Name, len(profiles))
	return nil
}

// UpdateAllSubscriptions updates all registered subscriptions sequentially.
func (a *AppService) UpdateAllSubscriptions() (int, error) {
	subs := a.store.GetSubscriptions()
	if len(subs) == 0 {
		return 0, nil
	}
	updatedCount := 0
	var lastErr error
	for _, s := range subs {
		if err := a.UpdateSubscription(s.ID); err != nil {
			a.log("Failed to update subscription %s: %v", s.Name, err)
			lastErr = err
		} else {
			updatedCount++
		}
	}
	if updatedCount == 0 && lastErr != nil {
		return 0, lastErr
	}
	return updatedCount, nil
}

// DeleteProfile removes a profile by its unique ID.
func (a *AppService) DeleteProfile(profileID string) error {
	a.mu.RLock()
	shouldDisconnect := a.connected && a.activeProfileID == profileID
	a.mu.RUnlock()
	if shouldDisconnect {
		_ = a.Disconnect()
	}
	return a.store.DeleteProfile(profileID)
}

// DeleteSubscription removes a subscription and all associated profiles.
func (a *AppService) DeleteSubscription(subID string) error {
	a.mu.RLock()
	activeID := a.activeProfileID
	isConn := a.connected
	a.mu.RUnlock()

	if isConn && activeID != "" {
		if prof := a.store.GetProfile(activeID); prof != nil && prof.SubscriptionID == subID {
			_ = a.Disconnect()
		}
	}

	_ = a.store.DeleteProfilesBySubscription(subID)
	return a.store.DeleteSubscription(subID)
}

// UpdateProfile updates or creates a custom profile.
func (a *AppService) UpdateProfile(profile storage.Profile) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if profile.ID == "" {
		profile.ID = fmt.Sprintf("prof-%d", time.Now().UnixNano())
		profile.CreatedAt = time.Now()
	}
	if profile.Ping == 0 {
		profile.Ping = -1
	}

	if err := a.store.SaveProfile(profile); err != nil {
		a.onAppError("profile", "profile_save", err, telemetry.ErrorContext{Component: "configs"})
		return err
	}

	a.log("Profile '%s' (%s) saved successfully", profile.Name, profile.Protocol)

	if a.connected && a.activeProfileID == profile.ID {
		a.log("Active profile updated - reloading connection...")
		var bindIP string
		if a.activeMode == "tun" {
			if adapterInfo, err := a.tunMgr.GetPhysicalAdapterInfo(); err == nil && adapterInfo.LanIP != nil && !adapterInfo.LanIP.IsUnspecified() {
				bindIP = adapterInfo.LanIP.String()
			}
		}
		if cfgJSON, _, err := a.buildProfileConfig(&profile, bindIP); err == nil {
			_ = a.xrayMgr.Start(cfgJSON)
		}
	}

	return nil
}

// BuildCustomProfile constructs a validated Profile object from form parameters.
func (a *AppService) BuildCustomProfile(params core.CustomOutboundParams) (storage.Profile, error) {
	ob, err := core.BuildOutboundFromParams(params)
	if err != nil {
		a.onAppError("profile", "profile_build", err, telemetry.ErrorContext{Component: "configs"})
		return storage.Profile{}, err
	}

	obBytes, err := json.Marshal(ob)
	if err != nil {
		a.onAppError("profile", "profile_build", err, telemetry.ErrorContext{Component: "configs"})
		return storage.Profile{}, err
	}

	now := time.Now()
	tag := params.Name
	if tag == "" {
		tag = fmt.Sprintf("%s-custom", params.Protocol)
	}

	return storage.Profile{
		ID:           fmt.Sprintf("prof-%d", now.UnixNano()),
		Name:         tag,
		Protocol:     params.Protocol,
		Server:       params.Server,
		Port:         params.Port,
		RawLink:      "",
		OutboundJSON: string(obBytes),
		Ping:         -1,
		CreatedAt:    now,
	}, nil
}

// ValidateProfileJSON validates a raw outbound or full Xray config JSON using Xray-core's native builder.
func (a *AppService) ValidateProfileJSON(rawJSON string) core.ValidationResult {
	return core.ValidateConfigJSON(rawJSON)
}

// ExportProfileLink serializes a stored profile into a portable share URI where supported.
func (a *AppService) ExportProfileLink(profileID string) (string, error) {
	profile := a.store.GetProfile(profileID)
	if profile == nil {
		return "", fmt.Errorf("profile not found: %s", profileID)
	}
	return core.ExportProfileToShareLink(profile.OutboundJSON, profile.Name)
}

// DuplicateProfile clones an existing profile as a manual copy for safe editing/testing.
func (a *AppService) DuplicateProfile(profileID string) (storage.Profile, error) {
	src := a.store.GetProfile(profileID)
	if src == nil {
		return storage.Profile{}, fmt.Errorf("profile not found: %s", profileID)
	}

	now := time.Now()
	copyProf := *src
	copyProf.ID = fmt.Sprintf("prof-%d", now.UnixNano())
	copyProf.Name = src.Name + " (Copy)"
	copyProf.SubscriptionID = ""
	copyProf.Ping = -1
	copyProf.CreatedAt = now

	if err := a.store.SaveProfile(copyProf); err != nil {
		a.onAppError("profile", "profile_duplicate", err, telemetry.ErrorContext{Component: "configs"})
		return storage.Profile{}, err
	}
	a.log("Duplicated profile '%s' -> '%s'", src.Name, copyProf.Name)
	return copyProf, nil
}

// ToggleProfileFavorite toggles the Favorite status of a profile and persists it.
func (a *AppService) ToggleProfileFavorite(profileID string) (bool, error) {
	fav, err := a.store.ToggleProfileFavorite(profileID)
	if err != nil {
		a.onAppError("profile", "profile_favorite", err, telemetry.ErrorContext{Component: "configs"})
		return false, err
	}
	return fav, nil
}

// ReorderProfiles persists user drag-and-drop profile ordering to storage.
func (a *AppService) ReorderProfiles(orderedIDs []string) error {
	if err := a.store.ReorderProfiles(orderedIDs); err != nil {
		a.onAppError("profile", "profile_reorder", err, telemetry.ErrorContext{Component: "configs"})
		return err
	}
	return nil
}
