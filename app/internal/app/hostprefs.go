package app

import (
	"encoding/json"
	"sync"
)

// A host's UNCLI has the preferences its host gives it (decision 0061).
// They're kept in memory, not in the database: the host says what they are
// each time it starts UNCLI, so there is one record of them, the host's.

type hostPrefs struct {
	mu   sync.Mutex
	raw  string // Preferences, as saved
	key  string // the decision model's API key
	used bool   // the host has set them once
}

func (h *hostPrefs) decisionKey() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.key
}

// savedPrefs is the preferences as they were saved; "" for none.
func (s *Service) savedPrefs() string {
	if !s.embedded {
		raw, _ := s.Store.Setting(settingPrefs)
		return raw
	}
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	return s.host.raw
}

func (s *Service) savePrefs(raw string) error {
	if !s.embedded {
		return s.Store.SetSetting(settingPrefs, raw)
	}
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	s.host.raw = raw
	return nil
}

// SetHostPreferences sets a host's preferences, with the decision model's
// API key. A quick-task provider this UNCLI doesn't have is refused, except
// the first time, as the host starts: a CLI that has gone since the host
// saved its choice mustn't keep the host's UNCLI from starting, and the
// tasks say what's wrong.
func (s *Service) SetHostPreferences(p Preferences, decisionKey string) (Preferences, error) {
	s.host.mu.Lock()
	first := !s.host.used
	s.host.used = true
	if first {
		b, err := json.Marshal(Preferences{QuickTaskModel: p.QuickTaskModel})
		if err != nil {
			s.host.mu.Unlock()
			return Preferences{}, err
		}
		s.host.raw = string(b) // chosen already, so not checked below
	}
	s.host.mu.Unlock()
	saved, err := s.SetPreferences(p)
	if err != nil {
		return saved, err
	}
	s.host.mu.Lock()
	s.host.key = decisionKey
	s.host.mu.Unlock()
	return saved, nil
}

// DecisionKey is the decision model's API key a host gave.
func (s *Service) DecisionKey() string { return s.host.decisionKey() }
