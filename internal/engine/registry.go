// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/json"
	"sync"
	"sync/atomic"
)

// activeEntry is one immutable binding of a decision id to the compiled
// version that currently serves evaluations.
type activeEntry struct {
	version  int
	compiled Compiled
}

// snapshot is an immutable copy-on-write map of active decisions.
// Evaluation reads the pointer atomically and never takes a lock; a
// management swap builds a fresh map, so in-flight evaluations keep the
// previous snapshot until they return.
type snapshot map[string]activeEntry

// Registry keeps every compiled version and the atomically-swapped active
// pointer per decision id. It owns the compiled decision lifecycle once a
// version is added.
type Registry struct {
	mu       sync.Mutex
	versions map[string]map[int]Compiled
	active   atomic.Pointer[snapshot]
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	r := &Registry{versions: make(map[string]map[int]Compiled)}
	empty := snapshot{}
	r.active.Store(&empty)
	return r
}

// AddVersion retains a compiled decision at a concrete version. It does
// not change the active pointer; activation is explicit. Re-adding the
// same (id, version) closes the previous compiled value.
func (r *Registry) AddVersion(id string, version int, c Compiled) {
	r.mu.Lock()
	defer r.mu.Unlock()
	vs, ok := r.versions[id]
	if !ok {
		vs = make(map[int]Compiled)
		r.versions[id] = vs
	}
	if prev, exists := vs[version]; exists {
		prev.Close()
	}
	vs[version] = c
}

// Activate atomically points id at the retained compiled version.
func (r *Registry) Activate(id string, version int) error {
	r.mu.Lock()
	c, ok := r.versions[id][version]
	r.mu.Unlock()
	if !ok {
		return ErrNotFound
	}
	cur := *r.active.Load()
	next := make(snapshot, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	next[id] = activeEntry{version: version, compiled: c}
	r.active.Store(&next)
	return nil
}

// Deactivate removes id from the active snapshot (soft delete semantics);
// retained versions stay available for re-activation/rollback.
func (r *Registry) Deactivate(id string) {
	cur := *r.active.Load()
	if _, ok := cur[id]; !ok {
		return
	}
	next := make(snapshot, len(cur))
	for k, v := range cur {
		if k != id {
			next[k] = v
		}
	}
	r.active.Store(&next)
}

// ActiveVersion reports the active version for id.
func (r *Registry) ActiveVersion(id string) (int, bool) {
	e, ok := (*r.active.Load())[id]
	return e.version, ok
}

// Evaluate runs the active compiled decision for id.
func (r *Registry) Evaluate(id string, input json.RawMessage, trace bool) (Result, error) {
	e, ok := (*r.active.Load())[id]
	if !ok {
		return Result{}, ErrNotFound
	}
	return e.compiled.Evaluate(input, trace)
}

// HasVersion reports whether a compiled (id, version) is retained.
func (r *Registry) HasVersion(id string, version int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.versions[id][version]
	return ok
}

// EvaluateVersion runs a specific retained compiled version, used when a
// binding pins decision_version > 0.
func (r *Registry) EvaluateVersion(id string, version int, input json.RawMessage, trace bool) (Result, error) {
	r.mu.Lock()
	c, ok := r.versions[id][version]
	r.mu.Unlock()
	if !ok {
		return Result{}, ErrNotFound
	}
	return c.Evaluate(input, trace)
}

// Batch evaluates each (id, input) pair in order against the current
// snapshot.
func (r *Registry) Batch(inputs []BatchInput, trace bool) ([]Result, error) {
	out := make([]Result, 0, len(inputs))
	for _, in := range inputs {
		res, err := r.Evaluate(in.ID, in.Input, trace)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, nil
}

// Reset closes every retained compiled decision and clears the active
// snapshot. It is used before rebuilding the registry from a restored
// backup.
func (r *Registry) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, vs := range r.versions {
		for _, c := range vs {
			c.Close()
		}
	}
	r.versions = make(map[string]map[int]Compiled)
	empty := snapshot{}
	r.active.Store(&empty)
}

// Close releases every retained compiled decision.
func (r *Registry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, vs := range r.versions {
		for _, c := range vs {
			c.Close()
		}
	}
	r.versions = make(map[string]map[int]Compiled)
	empty := snapshot{}
	r.active.Store(&empty)
}
