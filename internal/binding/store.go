// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package binding

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// ErrExists is returned when creating a binding with a taken id.
var ErrExists = errors.New("binding already exists")

func runID(seq int) string {
	return fmt.Sprintf("run-%d-%d", time.Now().UnixNano(), seq)
}

// Store is the binding configuration and action-run audit contract.
// MemoryStore backs tests; the production PostgreSQL implementation lives in
// internal/store (migration 0002) and satisfies this same interface.
type Store interface {
	// Create stores a new binding; ErrExists is returned for a duplicate id.
	Create(b Binding) (Binding, error)
	// Replace fully replaces an existing binding.
	Replace(b Binding) (Binding, error)
	Get(id string) (Binding, error)
	List() []Binding
	Delete(id string) error
	SetEnabled(id string, enabled bool) (Binding, error)
	RecordActionRun(r ActionRun) ActionRun
	ActionRuns() []ActionRun
}

// MemoryStore is the in-memory Store implementation.
type MemoryStore struct {
	mu       sync.Mutex
	bindings map[string]Binding
	runs     []ActionRun
	runSeq   int
}

// NewMemoryStore returns an empty in-memory binding store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{bindings: make(map[string]Binding)}
}

// Create implements Store.
func (s *MemoryStore) Create(b Binding) (Binding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bindings[b.ID]; ok {
		return Binding{}, ErrExists
	}
	now := time.Now().UTC()
	b.CreatedAt, b.UpdatedAt = now, now
	s.bindings[b.ID] = cloneBinding(b)
	return b, nil
}

// Replace implements Store.
func (s *MemoryStore) Replace(b Binding) (Binding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.bindings[b.ID]
	if !ok {
		return Binding{}, ErrNotFound
	}
	b.CreatedAt = old.CreatedAt
	b.UpdatedAt = time.Now().UTC()
	s.bindings[b.ID] = cloneBinding(b)
	return b, nil
}

// Get implements Store.
func (s *MemoryStore) Get(id string) (Binding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bindings[id]
	if !ok {
		return Binding{}, ErrNotFound
	}
	return cloneBinding(b), nil
}

// List implements Store; the result is never nil and is sorted by id.
func (s *MemoryStore) List() []Binding {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Binding, 0, len(s.bindings))
	for _, b := range s.bindings {
		out = append(out, cloneBinding(b))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Delete implements Store.
func (s *MemoryStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bindings[id]; !ok {
		return ErrNotFound
	}
	delete(s.bindings, id)
	return nil
}

// SetEnabled implements Store.
func (s *MemoryStore) SetEnabled(id string, enabled bool) (Binding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bindings[id]
	if !ok {
		return Binding{}, ErrNotFound
	}
	b.Enabled = enabled
	b.UpdatedAt = time.Now().UTC()
	s.bindings[id] = b
	return cloneBinding(b), nil
}

// RecordActionRun implements Store.
func (s *MemoryStore) RecordActionRun(r ActionRun) ActionRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runSeq++
	if r.ID == "" {
		r.ID = runID(s.runSeq)
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	s.runs = append(s.runs, r)
	return r
}

// ActionRuns implements Store; newest first, never nil.
func (s *MemoryStore) ActionRuns() []ActionRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ActionRun, 0, len(s.runs))
	for i := len(s.runs) - 1; i >= 0; i-- {
		out = append(out, s.runs[i])
	}
	return out
}

func cloneBinding(b Binding) Binding {
	if b.Actions != nil {
		b.Actions = append([]Action(nil), b.Actions...)
		for i := range b.Actions {
			if b.Actions[i].Headers != nil {
				h := make(map[string]string, len(b.Actions[i].Headers))
				for k, v := range b.Actions[i].Headers {
					h[k] = v
				}
				b.Actions[i].Headers = h
			}
			if b.Actions[i].StaticBody != nil {
				b.Actions[i].StaticBody = append(json.RawMessage(nil), b.Actions[i].StaticBody...)
			}
		}
	}
	if b.InputMap != nil {
		m := make(map[string]string, len(b.InputMap))
		for k, v := range b.InputMap {
			m[k] = v
		}
		b.InputMap = m
	}
	return b
}
