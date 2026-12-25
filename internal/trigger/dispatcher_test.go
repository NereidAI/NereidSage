// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package trigger_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"

	"github.com/NereidAI/NereidSage/internal/action"
	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/store"
	"github.com/NereidAI/NereidSage/internal/trigger"
)

type stubCompiler struct{ out json.RawMessage }

func (c stubCompiler) Compile(_ []byte) (engine.Compiled, error) {
	return stubCompiled(c), nil
}
func (stubCompiler) Close() error { return nil }

type stubCompiled struct{ out json.RawMessage }

func (s stubCompiled) Evaluate(_ json.RawMessage, _ bool) (engine.Result, error) {
	return engine.Result{Output: s.out}, nil
}
func (stubCompiled) Close() {}

type capturePublisher struct {
	topic   string
	payload []byte
	calls   int
}

func (p *capturePublisher) Publish(topic string, payload []byte) error {
	p.calls++
	p.topic = topic
	p.payload = append([]byte(nil), payload...)
	return nil
}

type captureCommander struct {
	device  string
	command string
	token   string
	body    []byte
	calls   int
}

func (c *captureCommander) ExecuteCommand(_ context.Context, device, command, _ string, body []byte, token string) error {
	c.calls++
	c.device, c.command, c.token = device, command, token
	c.body = append([]byte(nil), body...)
	return nil
}

func testEvent() dtos.Event {
	return dtos.Event{
		Id:          "evt-1",
		DeviceName:  "dev1",
		ProfileName: "Thermostat",
		SourceName:  "Temperature",
		Readings: []dtos.BaseReading{
			{ResourceName: "temp", Value: "15"},
		},
	}
}

func TestBuildInputMappingAndCanonical(t *testing.T) {
	event := testEvent()
	mapped, err := trigger.BuildInput(event, map[string]string{"input": "temp"})
	if err != nil {
		t.Fatal(err)
	}
	if string(mapped) != `{"input":15}` {
		t.Fatalf("mapped input = %s", mapped)
	}

	canonical, err := trigger.BuildInput(event, nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(canonical, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["device"] != "dev1" || doc["source"] != "Temperature" {
		t.Fatalf("canonical coordinates wrong: %s", canonical)
	}
	readings := doc["readings"].(map[string]any)
	if readings["temp"] != float64(15) {
		t.Fatalf("reading should be typed number, got %v", readings["temp"])
	}

	if _, err := trigger.BuildInput(event, map[string]string{"x": "missing"}); err == nil {
		t.Fatal("missing mapped resource must error")
	}
}

func TestDispatcherEventToActionsAndAudit(t *testing.T) {
	decisions := store.New()
	if _, err := decisions.Put("rule", json.RawMessage(`{"nodes":[]}`)); err != nil {
		t.Fatal(err)
	}
	bindings := binding.NewMemoryStore()
	pub := &capturePublisher{}
	cmd := &captureCommander{}
	exec := action.New(pub, cmd).WithEnv(func(k string) string {
		if k == "SAGE_TOKEN" {
			return "armed"
		}
		return ""
	})
	reg := engine.NewRegistry()
	// Decision output asks for both a publish and a command.
	compiler := stubCompiler{out: json.RawMessage(`{"level":9,"target":42}`)}

	b := binding.Binding{
		ID: "b1", Enabled: true, DecisionID: "rule",
		Match:    binding.Selector{DeviceName: "dev1"},
		InputMap: map[string]string{"input": "temp"},
		Actions: []binding.Action{
			{Type: binding.ActionPublish, Topic: "sage/hot", Payload: "result",
				When: []binding.Condition{{Path: "level", Op: binding.OpGte, Value: float64(5)}}},
			{Type: binding.ActionCommand, Device: "dev1", Command: "setTarget", Method: "PUT",
				ConfirmationTokenEnv: "SAGE_TOKEN"},
		},
	}
	if _, err := bindings.Create(b); err != nil {
		t.Fatal(err)
	}

	disp := trigger.NewDispatcher(bindings, decisions, compiler, reg, exec)
	if err := disp.HandleEvent(context.Background(), testEvent()); err != nil {
		t.Fatalf("handle: %v", err)
	}

	// Publish fired with the decision output.
	if pub.calls != 1 || pub.topic != "sage/hot" || string(pub.payload) != `{"level":9,"target":42}` {
		t.Fatalf("publisher wrong: %+v payload=%s", pub, pub.payload)
	}
	// Command fired armed with token and result body.
	if cmd.calls != 1 || cmd.device != "dev1" || cmd.command != "setTarget" ||
		cmd.token != "armed" || string(cmd.body) != `{"level":9,"target":42}` {
		t.Fatalf("commander wrong: %+v body=%s", cmd, cmd.body)
	}
	runs := bindings.ActionRuns()
	if len(runs) != 2 {
		t.Fatalf("want 2 action runs, got %d: %+v", len(runs), runs)
	}
	for _, r := range runs {
		if r.Status != binding.StatusSuccess || r.BindingID != "b1" || r.EvaluationID == "" {
			t.Fatalf("bad run audit: %+v", r)
		}
	}
	evals := decisions.Evaluations()
	if len(evals) != 1 || evals[0].BindingID != "b1" || evals[0].EventID != "evt-1" || evals[0].Version != 1 {
		t.Fatalf("evaluation trigger audit wrong: %+v", evals)
	}

	// A non-matching device event is ignored.
	other := testEvent()
	other.DeviceName = "other-device"
	if err := disp.HandleEvent(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	if pub.calls != 1 || cmd.calls != 1 {
		t.Fatal("non-matching event must not trigger actions")
	}
}

func TestDispatcherBlockedCommandAudited(t *testing.T) {
	decisions := store.New()
	_, _ = decisions.Put("rule", json.RawMessage(`{}`))
	bindings := binding.NewMemoryStore()
	exec := action.New(&capturePublisher{}, &captureCommander{}).WithEnv(func(string) string { return "" })
	b := binding.Binding{
		ID: "b2", Enabled: true, DecisionID: "rule",
		Match:   binding.Selector{ProfileName: "Thermostat"},
		Actions: []binding.Action{{Type: binding.ActionCommand, Device: "d", Command: "c", ConfirmationTokenEnv: "MISSING"}},
	}
	_, _ = bindings.Create(b)
	disp := trigger.NewDispatcher(bindings, decisions, stubCompiler{out: json.RawMessage(`{}`)}, engine.NewRegistry(), exec)
	if err := disp.HandleEvent(context.Background(), testEvent()); err != nil {
		t.Fatal(err)
	}
	runs := bindings.ActionRuns()
	if len(runs) != 1 || runs[0].Status != binding.StatusBlocked {
		t.Fatalf("want one blocked run, got %+v", runs)
	}
}
