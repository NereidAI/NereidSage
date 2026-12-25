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

// ErrNotFound is returned when no active compiled decision exists for an id.
var ErrNotFound = errors.New("decision not found")

// Compiled is a validated, pre-compiled decision ready for repeated
// evaluation. Implementations must be safe for concurrent use.
type Compiled interface {
	Evaluate(input json.RawMessage, trace bool) (Result, error)
	// Close releases native resources held by this compiled decision.
	Close()
}

// Compiler turns a JDM document into a Compiled decision. The engine is
// the replaceable part (Zen is the first implementation).
type Compiler interface {
	Compile(jdm []byte) (Compiled, error)
	Close() error
}

// ValidateJSON reports whether data is syntactically valid JSON.
func ValidateJSON(data []byte) error {
	if !json.Valid(data) {
		return errors.New("malformed JDM")
	}
	return nil
}
