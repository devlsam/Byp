package storage

import (
	"fmt"
	"slices"
	"time"
)

func (s *Store) GetProfiles() []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.data.Profiles)
}

func (s *Store) GetProfile(id string) *Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Profiles {
		if p.ID == id {
			clone := p
			return &clone
		}
	}
	return nil
}

func (s *Store) AddProfiles(profiles []Profile) error {
	if len(profiles) == 0 {
		return nil
	}

	return s.commitWithMutation(func() (bool, func()) {
		prevProfiles := slices.Clone(s.data.Profiles)

		idxByRaw := make(map[string]int, len(s.data.Profiles))
		for i, existing := range s.data.Profiles {
			if existing.RawLink != "" {
				idxByRaw[existing.RawLink] = i
			}
		}

		batchSeenRaw := make(map[string]int, len(profiles))
		var toPrepend []Profile

		for _, p := range profiles {
			p.Name = decodeProfileName(p.Name)
			if p.RawLink != "" {
				if idx, ok := idxByRaw[p.RawLink]; ok {
					s.data.Profiles[idx].Name = p.Name
					s.data.Profiles[idx].OutboundJSON = p.OutboundJSON
					s.data.Profiles[idx].Protocol = p.Protocol
					s.data.Profiles[idx].Server = p.Server
					s.data.Profiles[idx].Port = p.Port
					if p.SubscriptionID != "" {
						s.data.Profiles[idx].SubscriptionID = p.SubscriptionID
					}
					continue
				}
				if bIdx, dup := batchSeenRaw[p.RawLink]; dup {
					toPrepend[bIdx].Name = p.Name
					toPrepend[bIdx].OutboundJSON = p.OutboundJSON
					toPrepend[bIdx].Protocol = p.Protocol
					toPrepend[bIdx].Server = p.Server
					toPrepend[bIdx].Port = p.Port
					continue
				}
				batchSeenRaw[p.RawLink] = len(toPrepend)
			}
			toPrepend = append(toPrepend, p)
		}

		if len(toPrepend) > 0 {
			seen := make(map[string]struct{}, len(s.data.Profiles)+len(toPrepend))
			for _, existing := range s.data.Profiles {
				if existing.ID != "" {
					seen[existing.ID] = struct{}{}
				}
			}
			baseNano := time.Now().UnixNano()
			seq := 0
			for i := range toPrepend {
				id := toPrepend[i].ID
				if _, exists := seen[id]; id == "" || exists {
					id = nextUniqueProfileID(seen, baseNano, &seq)
					toPrepend[i].ID = id
				}
				seen[id] = struct{}{}
			}
			// Prepend new profiles so recently added configurations always appear first
			s.data.Profiles = append(toPrepend, s.data.Profiles...)
		}

		return true, func() {
			s.data.Profiles = prevProfiles
		}
	})
}

func (s *Store) UpdateProfilePing(id string, ping int64, persist bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Profiles {
		if s.data.Profiles[i].ID == id {
			s.data.Profiles[i].Ping = ping
			break
		}
	}
	if persist {
		s.scheduleSaveLocked()
	}
	return nil
}

func (s *Store) SaveProfile(profile Profile) error {
	if profile.ID == "" {
		profile.ID = fmt.Sprintf("prof-%d", time.Now().UnixNano())
	}
	profile.Name = decodeProfileName(profile.Name)

	return s.commitWithMutation(func() (bool, func()) {
		prev := slices.Clone(s.data.Profiles)
		found := false
		for i, existing := range s.data.Profiles {
			if existing.ID == profile.ID {
				s.data.Profiles[i] = profile
				found = true
				break
			}
		}
		if !found {
			// Prepend new profile so it appears at the top
			s.data.Profiles = append([]Profile{profile}, s.data.Profiles...)
		}
		return true, func() {
			s.data.Profiles = prev
		}
	})
}

// ToggleProfileFavorite flips a profile's favorite flag, persists the store, and returns the new state.
func (s *Store) ToggleProfileFavorite(id string) (bool, error) {
	var next bool
	var found bool
	err := s.commitWithMutation(func() (bool, func()) {
		for i := range s.data.Profiles {
			if s.data.Profiles[i].ID == id {
				prev := s.data.Profiles[i].Favorite
				next = !prev
				s.data.Profiles[i].Favorite = next
				found = true
				return true, func() {
					for j := range s.data.Profiles {
						if s.data.Profiles[j].ID == id {
							s.data.Profiles[j].Favorite = prev
							break
						}
					}
				}
			}
		}
		return false, nil
	})
	if err != nil {
		return false, err
	}
	if !found {
		return false, fmt.Errorf("profile not found: %s", id)
	}
	return next, nil
}

// ReorderProfiles places profiles listed in orderedIDs first in that exact order,
// followed by any remaining profiles in their original relative order, then persists to disk.
func (s *Store) ReorderProfiles(orderedIDs []string) error {
	return s.commitWithMutation(func() (bool, func()) {
		if len(s.data.Profiles) <= 1 || len(orderedIDs) == 0 {
			return false, nil
		}

		prev := slices.Clone(s.data.Profiles)
		byID := make(map[string]Profile, len(s.data.Profiles))
		for _, p := range s.data.Profiles {
			byID[p.ID] = p
		}

		next := make([]Profile, 0, len(s.data.Profiles))
		used := make(map[string]struct{}, len(orderedIDs))
		for _, id := range orderedIDs {
			if _, seen := used[id]; seen {
				continue
			}
			if p, ok := byID[id]; ok {
				next = append(next, p)
				used[id] = struct{}{}
			}
		}
		for _, p := range s.data.Profiles {
			if _, seen := used[p.ID]; !seen {
				next = append(next, p)
			}
		}

		s.data.Profiles = next
		return true, func() {
			s.data.Profiles = prev
		}
	})
}

func clearDanglingChainRefs(profiles []Profile, deletedIDs map[string]struct{}) {
	for i := range profiles {
		if profiles[i].ChainProfileID == "" {
			continue
		}
		if _, gone := deletedIDs[profiles[i].ChainProfileID]; gone {
			profiles[i].ChainProfileID = ""
		}
	}
}

func (s *Store) DeleteProfile(id string) error {
	return s.commitWithMutation(func() (bool, func()) {
		prevProfiles := slices.Clone(s.data.Profiles)
		prevSelected := s.data.Settings.SelectedProfileID

		s.data.Profiles = slices.DeleteFunc(slices.Clone(s.data.Profiles), func(p Profile) bool {
			return p.ID == id
		})
		clearDanglingChainRefs(s.data.Profiles, map[string]struct{}{id: {}})
		if s.data.Settings.SelectedProfileID == id {
			s.data.Settings.SelectedProfileID = ""
		}

		return true, func() {
			s.data.Profiles = prevProfiles
			s.data.Settings.SelectedProfileID = prevSelected
		}
	})
}

func (s *Store) DeleteProfilesBySubscription(subID string) error {
	return s.commitWithMutation(func() (bool, func()) {
		prevProfiles := slices.Clone(s.data.Profiles)
		prevSelected := s.data.Settings.SelectedProfileID

		deletedIDs := make(map[string]struct{})
		s.data.Profiles = slices.DeleteFunc(slices.Clone(s.data.Profiles), func(p Profile) bool {
			if p.SubscriptionID == subID {
				deletedIDs[p.ID] = struct{}{}
				return true
			}
			return false
		})
		if len(deletedIDs) == 0 {
			return false, nil
		}
		clearDanglingChainRefs(s.data.Profiles, deletedIDs)
		if _, selectedGone := deletedIDs[s.data.Settings.SelectedProfileID]; selectedGone {
			s.data.Settings.SelectedProfileID = ""
		}

		return true, func() {
			s.data.Profiles = prevProfiles
			s.data.Settings.SelectedProfileID = prevSelected
		}
	})
}

