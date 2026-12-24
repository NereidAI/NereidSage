// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/gorules/zen-go/v2"
)

// ZenEngine is the first DecisionEngine implementation: the Zen Engine
// Go binding (Rust core, JDM). It is CGO; see docs/design.md §3 and the
// recorded build finding in §8. No EdgeX type appears here.
type ZenEngine struct {
	mu        sync.RWMutex
	zen       zen.Engine
	decisions map[string]zen.Decision
}

// NewZenEngine creates a Zen-backed engine. Decisions are created with
// CreateDecision and evaluated repeat-safely from the compiled cache.
func NewZenEngine() *ZenEngine {
	return &ZenEngine{
		zen:       zen.NewEngine(zen.EngineConfig{}),
		decisions: make(map[string]zen.Decision),
	}
}

func (z *ZenEngine) CreateDecision(id string, jdm []byte) error {
	if err := ValidateJSON(jdm); err != nil {
		return err
	}
	d, err := z.zen.CreateDecision(jdm)
	if err != nil {
		return fmt.Errorf("compile decision %q: %w", id, err)
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if prev, ok := z.decisions[id]; ok {
		prev.Dispose()
	}
	z.decisions[id] = d
	return nil
}

func (z *ZenEngine) Evaluate(id string, input json.RawMessage) (Result, error) {
	return z.evaluate(id, input, false)
}

func (z *ZenEngine) EvaluateWithTrace(id string, input json.RawMessage) (Result, error) {
	return z.evaluate(id, input, true)
}

func (z *ZenEngine) evaluate(id string, input json.RawMessage, trace bool) (Result, error) {
	z.mu.RLock()
	d, ok := z.decisions[id]
	z.mu.RUnlock()
	if !ok {
		return Result{}, ErrNotFound
	}
	opts := zen.EvaluationOptions{Trace: trace}
	resp, err := d.EvaluateWithOpts(input, opts)
	if err != nil {
		return Result{}, fmt.Errorf("evaluate decision %q: %w", id, err)
	}
	res := Result{Output: resp.Result}
	if resp.Trace != nil {
		res.Trace = *resp.Trace
	}
	return res, nil
}

// Batch evaluates each input in order. Decisions are cached per id, so
// this is a sequential loop over Evaluate; the native batch API needs a
// loader key, which the cache model does not use.
func (z *ZenEngine) Batch(inputs []BatchInput) ([]Result, error) {
	out := make([]Result, 0, len(inputs))
	for _, in := range inputs {
		res, err := z.Evaluate(in.ID, in.Input)
		if err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, nil
}

func (z *ZenEngine) DeleteDecision(id string) error {
	z.mu.Lock()
	defer z.mu.Unlock()
	d, ok := z.decisions[id]
	if !ok {
		return ErrNotFound
	}
	delete(z.decisions, id)
	d.Dispose()
	return nil
}

func (z *ZenEngine) Close() error {
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, d := range z.decisions {
		d.Dispose()
	}
	z.decisions = make(map[string]zen.Decision)
	z.zen.Dispose()
	return nil
}
