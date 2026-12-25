// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package store holds decision definitions, versions and the evaluation
// audit log. The in-memory implementation backs Phase 0/1 development;
// persistence (embedded SQLite) is layered behind the same API in a
// later phase. Mutations are versioned: the active version is a pointer,
// never a mutation of the decision body.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Status values for a decision.
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// Decision is one version of a named decision.
type Decision struct {
	ID        string          `json:"id"`
	Version   int             `json:"version"`
	Status    string          `json:"status"`
	JDM       json.RawMessage `json:"jdm"`
	CreatedAt time.Time       `json:"created_at"`
}

// Evaluation is one audit-log entry.
type Evaluation struct {
	ID         string          `json:"id"`
	DecisionID string          `json:"decision_id"`
	Version    int             `json:"version"`
	BindingID  string          `json:"binding_id,omitempty"`
	EventID    string          `json:"event_id,omitempty"`
	InputHash  string          `json:"input_hash"`
	Output     json.RawMessage `json:"output"`
	DurationMs int64           `json:"duration_ms"`
	Trace      json.RawMessage `json:"trace,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

var ErrNotFound = errors.New("decision not found")

// Store is the decision registry and audit log.
type MemoryStore struct {
	mu        sync.Mutex
	decisions map[string][]Decision // id -> versions, ascending
	active    map[string]int        // id -> active version number
	audit     []Evaluation
	seq       int
}

// New returns an empty store.
func New() *MemoryStore {
	return &MemoryStore{decisions: make(map[string][]Decision), active: make(map[string]int)}
}

// Put stores a new version of a decision. The first version becomes
// active automatically; later versions stay inactive until activated.
func (s *MemoryStore) Put(id string, jdm json.RawMessage) (Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	versions := s.decisions[id]
	d := Decision{
		ID:        id,
		Version:   len(versions) + 1,
		Status:    StatusDisabled,
		JDM:       append([]byte(nil), jdm...),
		CreatedAt: time.Now().UTC(),
	}
	if len(versions) == 0 {
		d.Status = StatusActive
		s.active[id] = d.Version
	}
	s.decisions[id] = append(versions, d)
	return d, nil
}

// Activate makes a version the active one (rollback = re-activate an
// older version).
func (s *MemoryStore) Activate(id string, version int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.decisions[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if version < 1 || version > len(s.decisions[id]) {
		return fmt.Errorf("version %d out of range for %s", version, id)
	}
	for i := range s.decisions[id] {
		s.decisions[id][i].Status = StatusDisabled
	}
	s.decisions[id][version-1].Status = StatusActive
	s.active[id] = version
	return nil
}

// LatestVersion returns the highest version number for a decision.
func (s *MemoryStore) LatestVersion(id string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.decisions[id]) == 0 {
		return 0, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return len(s.decisions[id]), nil
}

// Deactivate marks all versions of a decision disabled (soft delete).
func (s *MemoryStore) Deactivate(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.decisions[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	delete(s.active, id)
	for i := range s.decisions[id] {
		s.decisions[id][i].Status = StatusDisabled
	}
	return nil
}

// Get returns the active version of a decision.
func (s *MemoryStore) Get(id string) (Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	versions := s.decisions[id]
	if len(versions) == 0 {
		return Decision{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	v, ok := s.active[id]
	if !ok {
		return Decision{}, fmt.Errorf("%w (no active version): %s", ErrNotFound, id)
	}
	return versions[v-1], nil
}

// GetVersion returns a specific retained version.
func (s *MemoryStore) GetVersion(id string, version int) (Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	versions := s.decisions[id]
	if version < 1 || version > len(versions) {
		return Decision{}, fmt.Errorf("%w: %s v%d", ErrNotFound, id, version)
	}
	return versions[version-1], nil
}

// List returns the active version of every decision, sorted by id.
// The result is never nil: callers get an empty slice for an empty store.
func (s *MemoryStore) List() []Decision {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Decision, 0, len(s.decisions))
	for id, versions := range s.decisions {
		if v, ok := s.active[id]; ok && v >= 1 && v <= len(versions) {
			out = append(out, versions[v-1])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func hashInput(input json.RawMessage) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])
}

// Record appends an audit entry. Input is hashed, never stored raw.
func (s *MemoryStore) Record(decisionID string, version int, bindingID, eventID string, input json.RawMessage, output json.RawMessage, durationMs int64, trace json.RawMessage) Evaluation {
	e := Evaluation{
		ID:         fmt.Sprintf("eval-%d", s.seq+1),
		DecisionID: decisionID,
		Version:    version,
		BindingID:  bindingID,
		EventID:    eventID,
		InputHash:  hashInput(input),
		Output:     output,
		DurationMs: durationMs,
		Trace:      trace,
		CreatedAt:  time.Now().UTC(),
	}
	s.mu.Lock()
	s.seq++
	s.audit = append(s.audit, e)
	s.mu.Unlock()
	return e
}

// Evaluations returns the audit log, newest first. Never nil.
func (s *MemoryStore) Evaluations() []Evaluation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Evaluation, 0, len(s.audit))
	for i := len(s.audit) - 1; i >= 0; i-- {
		out = append(out, s.audit[i])
	}
	return out
}
