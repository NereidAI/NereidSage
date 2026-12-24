// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package engine defines the replaceable decision-engine seam. EdgeX
// plumbing must not leak into this package, and no EdgeX type may appear
// here; the Zen adapter lives in zen.go only.
package engine

import (
	"encoding/json"
	"errors"
)

// Result is the outcome of one evaluation.
type Result struct {
	// Output is the decision's raw JSON output.
	Output json.RawMessage `json:"output"`
	// Trace is present only when tracing was requested.
	Trace json.RawMessage `json:"trace,omitempty"`
}

// BatchInput is one item of a batch evaluation.
type BatchInput struct {
	ID    string          `json:"id"`
	Input json.RawMessage `json:"input"`
}

// DecisionEngine evaluates pre-compiled decisions. Implementations must be
// safe for concurrent use; decisions are compiled at load time.
type DecisionEngine interface {
	// CreateDecision validates and compiles a JDM document under id.
	// Replacing an existing id disposes the previous compiled decision.
	CreateDecision(id string, jdm []byte) error
	// Evaluate runs the compiled decision id on input.
	Evaluate(id string, input json.RawMessage) (Result, error)
	// EvaluateWithTrace runs the decision and returns the evaluation trace.
	EvaluateWithTrace(id string, input json.RawMessage) (Result, error)
	// Batch evaluates a list of (id, input) pairs in order.
	Batch(inputs []BatchInput) ([]Result, error)
	// DeleteDecision disposes the compiled decision id.
	DeleteDecision(id string) error
	// Close releases native resources.
	Close() error
}

// ErrNotFound is returned when no compiled decision exists for an id.
var ErrNotFound = errors.New("decision not found")

// ValidateJSON reports whether data is a syntactically valid JDM document
// for the engine; semantic validation happens at CreateDecision time.
func ValidateJSON(data []byte) error {
	if !json.Valid(data) {
		return errors.New("malformed JDM")
	}
	return nil
}
