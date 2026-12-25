// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package trigger

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"

	"github.com/NereidAI/NereidSage/internal/action"
	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/store"
)

// Dispatcher wires the binding store, decision store/registry and action
// executor into one event handler. It is safe for concurrent pipeline
// invocations.
type Dispatcher struct {
	bindings  binding.Store
	decisions store.Store
	compiler  engine.Compiler
	registry  *engine.Registry
	executor  *action.Executor
}

// NewDispatcher builds a Dispatcher.
func NewDispatcher(bindings binding.Store, decisions store.Store, compiler engine.Compiler, registry *engine.Registry, executor *action.Executor) *Dispatcher {
	return &Dispatcher{
		bindings:  bindings,
		decisions: decisions,
		compiler:  compiler,
		registry:  registry,
		executor:  executor,
	}
}

// HandleEvent processes one EdgeX event through every matching enabled
// binding. A failure on one binding does not stop the others; all errors
// are joined and returned for pipeline logging.
func (d *Dispatcher) HandleEvent(ctx context.Context, event dtos.Event) error {
	var errs []error
	for _, b := range d.bindings.List() {
		if !b.Enabled || !b.Match.Matches(event.DeviceName, event.ProfileName, event.SourceName) {
			continue
		}
		if err := d.processBinding(ctx, b, event); err != nil {
			errs = append(errs, fmtBindingError(b.ID, err))
		}
	}
	return errors.Join(errs...)
}

func fmtBindingError(id string, err error) error {
	return &bindingError{id: id, err: err}
}

type bindingError struct {
	id  string
	err error
}

func (e *bindingError) Error() string { return "binding " + e.id + ": " + e.err.Error() }
func (e *bindingError) Unwrap() error { return e.err }

func (d *Dispatcher) processBinding(ctx context.Context, b binding.Binding, event dtos.Event) error {
	input, err := BuildInput(event, b.InputMap)
	if err != nil {
		return err
	}

	version := b.DecisionVersion
	var jdm json.RawMessage
	if version == 0 {
		active, err := d.decisions.Get(b.DecisionID)
		if err != nil {
			return err
		}
		version = active.Version
		jdm = active.JDM
		if v, ok := d.registry.ActiveVersion(b.DecisionID); !ok || v != version {
			if err := d.compileAndAdd(b.DecisionID, version, jdm); err != nil {
				return err
			}
			if err := d.registry.Activate(b.DecisionID, version); err != nil {
				return err
			}
		}
	} else if !d.registry.HasVersion(b.DecisionID, version) {
		pinned, err := d.decisions.GetVersion(b.DecisionID, version)
		if err != nil {
			return err
		}
		if err := d.compileAndAdd(b.DecisionID, version, pinned.JDM); err != nil {
			return err
		}
	}

	start := time.Now()
	var res engine.Result
	if b.DecisionVersion == 0 {
		res, err = d.registry.Evaluate(b.DecisionID, input, false)
	} else {
		res, err = d.registry.EvaluateVersion(b.DecisionID, version, input, false)
	}
	if err != nil {
		return err
	}
	eval := d.decisions.Record(b.DecisionID, version, b.ID, event.Id, input, res.Output,
		time.Since(start).Milliseconds(), res.Trace)

	eventPayload, _ := json.Marshal(event)
	runs := d.executor.Run(ctx, b, eval.ID, res.Output, eventPayload)
	for _, r := range runs {
		d.bindings.RecordActionRun(r)
	}
	return nil
}

func (d *Dispatcher) compileAndAdd(id string, version int, jdm json.RawMessage) error {
	compiled, err := d.compiler.Compile(jdm)
	if err != nil {
		return err
	}
	d.registry.AddVersion(id, version, compiled)
	return nil
}
