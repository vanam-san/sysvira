// Package events records what changes on this computer.
package events

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/domain"
)

// MaxEvents bounds the timeline in memory and on disk.
const MaxEvents = 3000

// Store keeps the newest events and tells listeners about each one.
type Store struct {
	mu       sync.Mutex
	next     uint64
	events   []domain.Event
	onAdd    func(domain.Event)
	path     string
	modified bool
}

func NewStore(path string, onAdd func(domain.Event)) *Store {
	s := &Store{path: path, onAdd: onAdd}
	if path == "" {
		return s
	}
	if data, err := os.ReadFile(path); err == nil {
		var saved []domain.Event
		if json.Unmarshal(data, &saved) == nil {
			s.events = saved[max(0, len(saved)-MaxEvents):]
			for i := range s.events {
				s.next++
				s.events[i].ID = s.next
			}
		}
	}
	return s
}

func (s *Store) Add(event domain.Event) {
	if event.Time == 0 {
		event.Time = time.Now().UnixMilli()
	}
	s.mu.Lock()
	s.next++
	event.ID = s.next
	s.events = append(s.events, event)
	if len(s.events) > MaxEvents+500 {
		s.events = append([]domain.Event(nil), s.events[len(s.events)-MaxEvents:]...)
	}
	s.modified = true
	s.mu.Unlock()
	if s.onAdd != nil {
		s.onAdd(event)
	}
}

// List returns up to MaxEvents events, newest first.
func (s *Store) List() []domain.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := min(len(s.events), MaxEvents)
	result := make([]domain.Event, count)
	for i := range result {
		result[i] = s.events[len(s.events)-1-i]
	}
	return result
}

func (s *Store) Clear() {
	s.mu.Lock()
	s.events = nil
	s.modified = true
	s.mu.Unlock()
}

// Save writes the timeline if it changed since the last save.
func (s *Store) Save() error {
	s.mu.Lock()
	if s.path == "" || !s.modified {
		s.mu.Unlock()
		return nil
	}
	data, err := json.Marshal(s.events[max(0, len(s.events)-MaxEvents):])
	s.modified = false
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return config.WriteFile(s.path, data)
}
