// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/edgexfoundry/app-functions-sdk-go/v4/pkg/interfaces"
	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"

	"github.com/NereidAI/NereidSage/internal/action"
	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/store"
	"github.com/NereidAI/NereidSage/internal/trigger"
)

// defaultCoreCommandURL is the core-command address on the EdgeX compose
// network with security disabled. Override with CORE_COMMAND_URL.
const defaultCoreCommandURL = "http://edgex-core-command:59882"

// coreCommander is the action.Commander port over the EdgeX v3 REST API:
// /api/v3/device/name/{device}/{command}. The confirmation token is
// forwarded as a header for an upstream gateway; core-command itself does
// not validate it (design §5.3).
type coreCommander struct {
	base string
	http *http.Client
}

func newCoreCommander(base string) *coreCommander {
	if base == "" {
		base = defaultCoreCommandURL
	}
	return &coreCommander{base: base, http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *coreCommander) ExecuteCommand(ctx context.Context, device, command, method string, body []byte, confirmationToken string) error {
	u := fmt.Sprintf("%s/api/v3/device/name/%s/%s",
		c.base, url.PathEscape(device), url.PathEscape(command))
	var reader io.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if confirmationToken != "" {
		req.Header.Set("X-Sage-Confirmation-Token", confirmationToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("core-command %s: %s", resp.Status, bytes.TrimSpace(snippet))
	}
	return nil
}

// contextPublisher adapts one pipeline invocation's AppFunctionContext to
// the action.Publisher port.
type contextPublisher struct {
	cxt interfaces.AppFunctionContext
}

func (p contextPublisher) Publish(topic string, payload []byte) error {
	return p.cxt.PublishWithTopic(topic, payload, "application/json")
}

// toEvent extracts the Event the SDK delivers to the first pipeline
// function (pointer in current versions, value kept for compatibility).
func toEvent(data any) (dtos.Event, bool) {
	switch e := data.(type) {
	case *dtos.Event:
		if e == nil {
			return dtos.Event{}, false
		}
		return *e, true
	case dtos.Event:
		return e, true
	default:
		return dtos.Event{}, false
	}
}

// pipelineDeps are the shared services the event pipeline needs.
type pipelineDeps struct {
	bindings  binding.Store
	decisions store.Store
	compiler  engine.Compiler
	registry  *engine.Registry
	commander action.Commander
	logf      func(format string, args ...any)
}

// newEventPipeline builds the default pipeline function: match bindings,
// evaluate and act. The publisher is bound to the per-event context, while
// stores and the commander are shared.
func newEventPipeline(deps pipelineDeps) func(interfaces.AppFunctionContext, any) (bool, any) {
	return func(cxt interfaces.AppFunctionContext, data any) (bool, any) {
		event, ok := toEvent(data)
		if !ok {
			// Non-event payloads are passed through untouched.
			return true, data
		}
		executor := action.New(contextPublisher{cxt: cxt}, deps.commander)
		dispatcher := trigger.NewDispatcher(deps.bindings, deps.decisions, deps.compiler, deps.registry, executor)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := dispatcher.HandleEvent(ctx, event); err != nil {
			deps.logf("binding processing failed for event %s: %v", event.Id, err)
		}
		return true, data
	}
}
