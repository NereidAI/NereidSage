// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package binding defines trigger bindings: the stored, validated
// configuration that maps EdgeX event selectors to one decision version
// and an ordered list of actions. Bindings are separate from JDM
// decisions (docs/design.md §5). This package has no EdgeX import; the
// event mapping lives in internal/trigger and execution in
// internal/action.
package binding

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Action types.
const (
	ActionPublish = "publish"
	ActionCommand = "command"
	ActionHTTP    = "http"
)

// Action run statuses.
const (
	StatusSuccess = "success"
	StatusFailed  = "failed"
	StatusBlocked = "blocked"
	StatusSkipped = "skipped"
)

// ErrNotFound is returned when a binding id does not exist.
var ErrNotFound = errors.New("binding not found")

// Selector matches an EdgeX event. Empty fields are wildcards; at least
// one field must be non-empty.
type Selector struct {
	DeviceName  string `json:"device_name,omitempty"`
	ProfileName string `json:"profile_name,omitempty"`
	SourceName  string `json:"source_name,omitempty"`
}

// Empty reports whether every selector is a wildcard.
func (s Selector) Empty() bool {
	return s.DeviceName == "" && s.ProfileName == "" && s.SourceName == ""
}

// Matches reports whether the event coordinates satisfy every set
// selector (AND equality; empty selector matches anything).
func (s Selector) Matches(device, profile, source string) bool {
	if s.DeviceName != "" && s.DeviceName != device {
		return false
	}
	if s.ProfileName != "" && s.ProfileName != profile {
		return false
	}
	if s.SourceName != "" && s.SourceName != source {
		return false
	}
	return true
}

// Condition is one output predicate. All conditions of an action must
// match; Path is a dot-separated path into the decision output.
type Condition struct {
	Path  string `json:"path"`
	Op    string `json:"op"`
	Value any    `json:"value,omitempty"`
}

// Supported condition operators.
const (
	OpEq     = "eq"
	OpNe     = "ne"
	OpGt     = "gt"
	OpGte    = "gte"
	OpLt     = "lt"
	OpLte    = "lte"
	OpIn     = "in"
	OpExists = "exists"
)

var validOps = map[string]bool{
	OpEq: true, OpNe: true, OpGt: true, OpGte: true,
	OpLt: true, OpLte: true, OpIn: true, OpExists: true,
}

// Action is one configured side effect. Fields are shared across the
// three action types; only the fields relevant to Type are used.
type Action struct {
	Type string      `json:"type"`
	When []Condition `json:"when,omitempty"`

	// publish
	Topic   string `json:"topic,omitempty"`
	Payload string `json:"payload,omitempty"` // result (default) | event

	// command / http
	Method string `json:"method,omitempty"`

	// command (core-command)
	Device  string `json:"device,omitempty"`
	Command string `json:"command,omitempty"`

	// http
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Timeout string            `json:"timeout,omitempty"`

	// request body for command/http
	BodyFrom   string          `json:"body_from,omitempty"` // result | event | static
	StaticBody json.RawMessage `json:"static_body,omitempty"`

	// ConfirmationTokenEnv names the environment variable that arms a
	// physical command write. Required for command actions; execution is
	// blocked when the variable is unset/empty. It is an arming gate, not
	// a safety interlock (design §5.3).
	ConfirmationTokenEnv string `json:"confirmation_token_env,omitempty"`
}

// Binding is one stored trigger configuration.
type Binding struct {
	ID              string            `json:"id"`
	Enabled         bool              `json:"enabled"`
	DecisionID      string            `json:"decision_id"`
	DecisionVersion int               `json:"decision_version"`
	Match           Selector          `json:"match"`
	InputMap        map[string]string `json:"input_map,omitempty"`
	Actions         []Action          `json:"actions"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// ActionRun is one append-only action execution audit row.
type ActionRun struct {
	ID           string    `json:"id"`
	BindingID    string    `json:"binding_id"`
	EvaluationID string    `json:"evaluation_id,omitempty"`
	ActionType   string    `json:"action_type"`
	Status       string    `json:"status"`
	Detail       string    `json:"detail,omitempty"`
	DurationMs   int64     `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
}

// Normalize fills documented defaults.
func (b *Binding) Normalize() {
	for i := range b.Actions {
		a := &b.Actions[i]
		if a.Type == ActionPublish && a.Payload == "" {
			a.Payload = "result"
		}
		if (a.Type == ActionCommand || a.Type == ActionHTTP) && a.BodyFrom == "" {
			a.BodyFrom = "result"
		}
		if a.Type == ActionHTTP && a.Method == "" {
			a.Method = "POST"
		}
		if a.Type == ActionCommand && a.Method == "" {
			a.Method = "PUT"
		}
	}
}

// Validate checks the binding document before persistence.
func (b Binding) Validate() error {
	if strings.TrimSpace(b.ID) == "" {
		return errors.New("binding id is required")
	}
	if strings.TrimSpace(b.DecisionID) == "" {
		return fmt.Errorf("binding %q: decision_id is required", b.ID)
	}
	if b.DecisionVersion < 0 {
		return fmt.Errorf("binding %q: decision_version must be >= 0 (0 = active pointer)", b.ID)
	}
	if b.Match.Empty() {
		return fmt.Errorf("binding %q: match must set at least one of device_name/profile_name/source_name", b.ID)
	}
	for field, resource := range b.InputMap {
		if strings.TrimSpace(field) == "" || strings.TrimSpace(resource) == "" {
			return fmt.Errorf("binding %q: input_map keys and values must be non-empty", b.ID)
		}
	}
	for i, a := range b.Actions {
		if err := a.validate(); err != nil {
			return fmt.Errorf("binding %q actions[%d]: %w", b.ID, i, err)
		}
	}
	return nil
}

func (a Action) validate() error {
	for _, c := range a.When {
		if strings.TrimSpace(c.Path) == "" {
			return errors.New("condition path is required")
		}
		if !validOps[c.Op] {
			return fmt.Errorf("unsupported condition op %q", c.Op)
		}
		if c.Op == OpIn {
			if _, ok := c.Value.([]any); !ok {
				return errors.New("op 'in' requires an array value")
			}
		}
	}
	switch a.Type {
	case ActionPublish:
		if strings.TrimSpace(a.Topic) == "" {
			return errors.New("publish action requires topic")
		}
		if a.Payload != "" && a.Payload != "result" && a.Payload != "event" {
			return fmt.Errorf("publish payload must be result|event, got %q", a.Payload)
		}
	case ActionCommand:
		if strings.TrimSpace(a.Device) == "" || strings.TrimSpace(a.Command) == "" {
			return errors.New("command action requires device and command")
		}
		if a.Method != "GET" && a.Method != "PUT" {
			return fmt.Errorf("command method must be GET|PUT, got %q", a.Method)
		}
		if strings.TrimSpace(a.ConfirmationTokenEnv) == "" {
			return errors.New("command action requires confirmation_token_env (arming gate)")
		}
		if a.BodyFrom != "" && a.BodyFrom != "result" && a.BodyFrom != "event" && a.BodyFrom != "static" {
			return fmt.Errorf("body_from must be result|event|static, got %q", a.BodyFrom)
		}
		if a.BodyFrom == "static" && !json.Valid(a.StaticBody) {
			return errors.New("static body must be valid JSON")
		}
	case ActionHTTP:
		u, err := url.Parse(a.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("http action requires a valid http(s) url, got %q", a.URL)
		}
		if a.Method != "GET" && a.Method != "POST" && a.Method != "PUT" && a.Method != "PATCH" && a.Method != "DELETE" {
			return fmt.Errorf("http method unsupported: %q", a.Method)
		}
		if a.Timeout != "" {
			if _, err := time.ParseDuration(a.Timeout); err != nil {
				return fmt.Errorf("invalid timeout %q: %w", a.Timeout, err)
			}
		}
		if a.BodyFrom != "" && a.BodyFrom != "result" && a.BodyFrom != "event" && a.BodyFrom != "static" {
			return fmt.Errorf("body_from must be result|event|static, got %q", a.BodyFrom)
		}
		if a.BodyFrom == "static" && !json.Valid(a.StaticBody) {
			return errors.New("static body must be valid JSON")
		}
	default:
		return fmt.Errorf("unknown action type %q", a.Type)
	}
	return nil
}
