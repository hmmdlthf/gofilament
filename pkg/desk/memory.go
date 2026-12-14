package desk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"
)

// MemoryStore is a Store kept in memory, for tests and single-process apps.
// It is safe for concurrent use.
type MemoryStore struct {
	mu          sync.Mutex
	agents      map[string]*Agent
	assignments map[string]*Assignment
	order       []string // assignment IDs in creation order
	logs        []*LogEntry
	walks       map[string][]string
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		agents:      map[string]*Agent{},
		assignments: map[string]*Assignment{},
		walks:       map[string][]string{},
	}
}

func (s *MemoryStore) Agent(_ context.Context, userID string) (*Agent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.agents[userID]
	if !ok {
		return nil, ErrNotFound
	}
	return copyAgent(a), nil
}

func (s *MemoryStore) SaveAgent(_ context.Context, a *Agent) error {
	if a.UserID == "" {
		return errors.New("desk: agent has no user ID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.agents[a.UserID] = copyAgent(a)
	return nil
}

func (s *MemoryStore) Agents(_ context.Context, userIDs []string) ([]*Agent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Agent
	for _, id := range userIDs {
		if a, ok := s.agents[id]; ok {
			out = append(out, copyAgent(a))
		}
	}
	return out, nil
}

// OpenFor returns the open assignment for the work; should there be more
// than one, the newest.
func (s *MemoryStore) OpenFor(_ context.Context, kind WorkKind, refID string) (*Assignment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.order) - 1; i >= 0; i-- {
		a := s.assignments[s.order[i]]
		if a.Open && a.Kind == kind && a.RefID == refID {
			c := *a
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (s *MemoryStore) Assignment(_ context.Context, id string) (*Assignment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.assignments[id]
	if !ok {
		return nil, ErrNotFound
	}
	c := *a
	return &c, nil
}

func (s *MemoryStore) CreateAssignment(_ context.Context, a *Assignment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.ID == "" {
		a.ID = newID("asg-")
	} else if _, taken := s.assignments[a.ID]; taken {
		return fmt.Errorf("desk: assignment %s already exists", a.ID)
	}
	if a.Open {
		for _, cur := range s.assignments {
			if cur.Open && cur.Kind == a.Kind && cur.RefID == a.RefID {
				return ErrConflict
			}
		}
	}
	a.Rev = 1
	c := *a
	s.assignments[a.ID] = &c
	s.order = append(s.order, a.ID)
	return nil
}

func (s *MemoryStore) UpdateAssignment(_ context.Context, a *Assignment, rev int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.assignments[a.ID]
	if !ok {
		return ErrNotFound
	}
	if cur.Rev != rev {
		return ErrConflict
	}
	if a.Open {
		for _, o := range s.assignments {
			if o.ID != a.ID && o.Open && o.Kind == a.Kind && o.RefID == a.RefID {
				return ErrConflict
			}
		}
	}
	a.Rev = rev + 1
	c := *a
	s.assignments[a.ID] = &c
	return nil
}

func (s *MemoryStore) Assignments(_ context.Context, f AssignmentFilter) ([]*Assignment, error) {
	keys := make(map[string]bool, len(f.Pools))
	for _, p := range f.Pools {
		keys[p.Key()] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Assignment
	for _, id := range s.order {
		a := s.assignments[id]
		switch {
		case len(keys) > 0 && !keys[a.Pool.Key()],
			f.AgentID != "" && a.AgentID != f.AgentID,
			f.Waiting && (a.AgentID != "" || !a.Open),
			f.OpenOnly && !a.Open,
			f.RefID != "" && a.RefID != f.RefID,
			f.ClosedOnly && a.Open:
			continue
		}
		c := *a
		out = append(out, &c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].WaitingSince.Before(out[j].WaitingSince) })
	return out, nil
}

// OpenCounts has an entry for every user asked, 0 when they hold nothing.
func (s *MemoryStore) OpenCounts(_ context.Context, userIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(userIDs))
	for _, id := range userIDs {
		out[id] = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.assignments {
		if !a.Open || a.AgentID == "" {
			continue
		}
		if _, asked := out[a.AgentID]; asked {
			out[a.AgentID]++
		}
	}
	return out, nil
}

func (s *MemoryStore) AddLog(_ context.Context, e *LogEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = newID("log-")
	}
	c := *e
	s.logs = append(s.logs, &c)
	return nil
}

func (s *MemoryStore) Logs(_ context.Context, assignmentID string) ([]*LogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*LogEntry
	for _, e := range s.logs {
		if e.AssignmentID == assignmentID {
			c := *e
			out = append(out, &c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

func (s *MemoryStore) AddWalk(_ context.Context, ticketID, walkID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.walks[ticketID], walkID) {
		s.walks[ticketID] = append(s.walks[ticketID], walkID)
	}
	return nil
}

func (s *MemoryStore) Walks(_ context.Context, ticketID string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.walks[ticketID]), nil
}

func copyAgent(a *Agent) *Agent {
	c := *a
	c.Languages = slices.Clone(a.Languages)
	return &c
}

// newID returns prefix followed by 16 random hex digits.
func newID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("desk: no randomness for an ID: " + err.Error())
	}
	return prefix + hex.EncodeToString(b[:])
}
