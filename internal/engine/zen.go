// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/json"
	"fmt"

	"github.com/gorules/zen-go/v2"
)

// ZenCompiler compiles JDM documents with the Zen Go binding (Rust core).
// It is CGO; see docs/design.md §3 and the recorded build finding in §8.
// No EdgeX type appears here.
type ZenCompiler struct {
	zen zen.Engine
}

// NewZenCompiler creates the shared Zen engine used to compile decisions.
func NewZenCompiler() *ZenCompiler {
	return &ZenCompiler{zen: zen.NewEngine(zen.EngineConfig{})}
}

// Compile validates and pre-compiles one JDM document.
func (z *ZenCompiler) Compile(jdm []byte) (Compiled, error) {
	if err := ValidateJSON(jdm); err != nil {
		return nil, err
	}
	d, err := z.zen.CreateDecision(jdm)
	if err != nil {
		return nil, fmt.Errorf("compile JDM: %w", err)
	}
	return &zenCompiled{decision: d}, nil
}

// Close releases the native Zen engine.
func (z *ZenCompiler) Close() error {
	z.zen.Dispose()
	return nil
}

// zenCompiled adapts a zen.Decision to the Compiled seam.
type zenCompiled struct {
	decision zen.Decision
}

func (c *zenCompiled) Evaluate(input json.RawMessage, trace bool) (Result, error) {
	resp, err := c.decision.EvaluateWithOpts(input, zen.EvaluationOptions{Trace: trace})
	if err != nil {
		return Result{}, err
	}
	res := Result{Output: resp.Result}
	if resp.Trace != nil {
		res.Trace = *resp.Trace
	}
	return res, nil
}

func (c *zenCompiled) Close() {
	c.decision.Dispose()
}
