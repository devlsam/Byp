package storage

import "slices"

func (s *Store) GetSubscriptions() []Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.data.Subscriptions)
}

func (s *Store) SaveSubscription(sub Subscription) error {
	return s.commitWithMutation(func() (bool, func()) {
		prev := slices.Clone(s.data.Subscriptions)
		found := false
		for i, existing := range s.data.Subscriptions {
			if existing.ID == sub.ID {
				s.data.Subscriptions[i] = sub
				found = true
				break
			}
		}
		if !found {
			s.data.Subscriptions = append(s.data.Subscriptions, sub)
		}
		return true, func() {
			s.data.Subscriptions = prev
		}
	})
}

func (s *Store) DeleteSubscription(id string) error {
	return s.commitWithMutation(func() (bool, func()) {
		prev := slices.Clone(s.data.Subscriptions)
		s.data.Subscriptions = slices.DeleteFunc(slices.Clone(s.data.Subscriptions), func(sub Subscription) bool {
			return sub.ID == id
		})
		return true, func() {
			s.data.Subscriptions = prev
		}
	})
}

