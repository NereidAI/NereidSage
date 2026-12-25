// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package action

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/NereidAI/NereidSage/internal/binding"
)

// Publisher is the outbound message-bus port (implemented by the EdgeX
// App Function Context in EdgeX mode).
type Publisher interface {
	Publish(topic string, payload []byte) error
}

// Commander is the core-command port. ConfirmationToken carries the
// armed env token for transports that can forward it.
type Commander interface {
	ExecuteCommand(ctx context.Context, device, command, method string, body []byte, confirmationToken string) error
}

// Executor runs a binding's action list. The zero-value-ish constructor
// injects the EdgeX ports; a nil publisher/commander means that action
// type is unavailable and such runs are recorded as failed.
type Executor struct {
	pub       Publisher
	commander Commander
	httpc     *http.Client
	lookupEnv func(string) string
}

// New builds an Executor.
func New(pub Publisher, commander Commander) *Executor {
	return &Executor{
		pub:       pub,
		commander: commander,
		httpc:     &http.Client{Timeout: 10 * time.Second},
		lookupEnv: os.Getenv,
	}
}

// WithHTTPClient overrides the HTTP client (tests).
func (e *Executor) WithHTTPClient(c *http.Client) *Executor {
	e.httpc = c
	return e
}

// WithEnv overrides environment lookup (tests).
func (e *Executor) WithEnv(lookup func(string) string) *Executor {
	e.lookupEnv = lookup
	return e
}

// Run evaluates conditions and executes every matched action, returning
// one audit record per executed (or blocked) action. Condition-mismatched
// actions produce no record (the normal "rule did not fire" path).
func (e *Executor) Run(ctx context.Context, b binding.Binding, evaluationID string, output, eventPayload json.RawMessage) []binding.ActionRun {
	runs := make([]binding.ActionRun, 0, len(b.Actions))
	for _, a := range b.Actions {
		matched, err := matchAll(a.When, output)
		if err != nil {
			runs = append(runs, runRecord(b.ID, evaluationID, a.Type, binding.StatusFailed, "condition error: "+err.Error(), 0))
			continue
		}
		if !matched {
			continue
		}
		start := time.Now()
		status, detail := e.executeOne(ctx, a, output, eventPayload)
		runs = append(runs, runRecord(b.ID, evaluationID, a.Type, status, detail, time.Since(start).Milliseconds()))
	}
	return runs
}

func runRecord(bindingID, evaluationID, actionType, status, detail string, ms int64) binding.ActionRun {
	return binding.ActionRun{
		BindingID:    bindingID,
		EvaluationID: evaluationID,
		ActionType:   actionType,
		Status:       status,
		Detail:       detail,
		DurationMs:   ms,
	}
}

func (e *Executor) executeOne(ctx context.Context, a binding.Action, output, eventPayload json.RawMessage) (string, string) {
	switch a.Type {
	case binding.ActionPublish:
		return e.execPublish(a, output, eventPayload)
	case binding.ActionCommand:
		return e.execCommand(ctx, a, output, eventPayload)
	case binding.ActionHTTP:
		return e.execHTTP(ctx, a, output, eventPayload)
	default:
		return binding.StatusFailed, "unknown action type " + a.Type
	}
}

func selectPayload(mode string, output, eventPayload, static json.RawMessage) ([]byte, error) {
	switch mode {
	case "event":
		return eventPayload, nil
	case "static":
		return static, nil
	default: // "result"
		return output, nil
	}
}

func (e *Executor) execPublish(a binding.Action, output, eventPayload json.RawMessage) (string, string) {
	if e.pub == nil {
		return binding.StatusFailed, "publisher is not available in this runtime"
	}
	payload, err := selectPayload(a.Payload, output, eventPayload, nil)
	if err != nil {
		return binding.StatusFailed, err.Error()
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	if err := e.pub.Publish(a.Topic, payload); err != nil {
		return binding.StatusFailed, "publish: " + err.Error()
	}
	return binding.StatusSuccess, "published to " + a.Topic
}

func (e *Executor) execCommand(ctx context.Context, a binding.Action, output, eventPayload json.RawMessage) (string, string) {
	token := ""
	if a.ConfirmationTokenEnv != "" {
		token = e.lookupEnv(a.ConfirmationTokenEnv)
	}
	if token == "" {
		return binding.StatusBlocked, "confirmation token env " + a.ConfirmationTokenEnv + " is not armed"
	}
	if e.commander == nil {
		return binding.StatusFailed, "commander is not available in this runtime"
	}
	var body []byte
	if a.Method != "GET" {
		b, err := selectPayload(a.BodyFrom, output, eventPayload, a.StaticBody)
		if err != nil {
			return binding.StatusFailed, err.Error()
		}
		body = b
	}
	if err := e.commander.ExecuteCommand(ctx, a.Device, a.Command, a.Method, body, token); err != nil {
		return binding.StatusFailed, "core-command: " + err.Error()
	}
	return binding.StatusSuccess, fmt.Sprintf("%s %s/%s accepted", a.Method, a.Device, a.Command)
}

func (e *Executor) execHTTP(ctx context.Context, a binding.Action, output, eventPayload json.RawMessage) (string, string) {
	method := a.Method
	if method == "" {
		method = http.MethodPost
	}
	var body []byte
	if method != http.MethodGet && method != http.MethodDelete {
		b, err := selectPayload(a.BodyFrom, output, eventPayload, a.StaticBody)
		if err != nil {
			return binding.StatusFailed, err.Error()
		}
		body = b
	}
	reqCtx := ctx
	if a.Timeout != "" {
		if d, err := time.ParseDuration(a.Timeout); err == nil && d > 0 {
			var cancel context.CancelFunc
			reqCtx, cancel = context.WithTimeout(ctx, d)
			defer cancel()
		}
	}
	req, err := http.NewRequestWithContext(reqCtx, method, a.URL, bytes.NewReader(body))
	if err != nil {
		return binding.StatusFailed, err.Error()
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range a.Headers {
		// Only explicit ${env:VAR} references are expanded; raw secrets
		// never sit in the stored binding.
		req.Header.Set(k, expandEnvRefs(v, e.lookupEnv))
	}
	resp, err := e.httpc.Do(req)
	if err != nil {
		return binding.StatusFailed, "http: " + err.Error()
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return binding.StatusFailed, "http status " + resp.Status
	}
	return binding.StatusSuccess, "http " + resp.Status
}

var envRefRE = regexp.MustCompile(`\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandEnvRefs replaces ${env:NAME} with the looked-up value. Unknown
// names expand to empty; a failed upstream auth is then visible in the
// action-run detail.
func expandEnvRefs(v string, lookup func(string) string) string {
	return envRefRE.ReplaceAllStringFunc(v, func(match string) string {
		name := match[len("${env:") : len(match)-1]
		return lookup(name)
	})
}
