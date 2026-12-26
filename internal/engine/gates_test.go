// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"encoding/json"
	"testing"

	"github.com/NereidAI/NereidSage/internal/engine"
)

func evalGate(t *testing.T, c engine.Compiler, r *engine.Registry, id, file, in string) string {
	t.Helper()
	compileActive(t, c, r, id, file)
	res, err := r.Evaluate(id, json.RawMessage(in), false)
	if err != nil {
		t.Fatal(err)
	}
	return string(res.Output)
}

func TestPlanGateGolden(t *testing.T) {
	c := engine.NewZenCompiler()
	defer c.Close()
	r := engine.NewRegistry()
	defer r.Close()

	for _, tc := range []struct {
		in, want string
	}{
		{`{"max_steps":2,"steps":[{"op":"read"},{"op":"read"}]}`, `{"result":"allow"}`},
		{`{"max_steps":3,"steps":[{"op":"read"}]}`, `{"result":"allow"}`},
		{`{"max_steps":2,"steps":[{"op":"write"}]}`, `{"result":"confirm_required"}`},
		{`{"max_steps":4,"steps":[{"op":"read"}]}`, `{"result":"deny"}`},
		{`{"max_steps":2,"steps":[{"op":"delete"}]}`, `{"result":"deny"}`},
		{`{"steps":[{"op":"read"}]}`, `{"result":"deny"}`},
		{`{"max_steps":2}`, `{"result":"deny"}`},
		{`{"max_steps":2,"steps":"read"}`, `{"result":"deny"}`},
		{`null`, `{"result":"deny"}`},
	} {
		if got := evalGate(t, c, r, "plan-gate", "plan-gate.json", tc.in); got != tc.want {
			t.Errorf("plan-gate input %s: got %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestStepGateGolden(t *testing.T) {
	c := engine.NewZenCompiler()
	defer c.Close()
	r := engine.NewRegistry()
	defer r.Close()

	for _, tc := range []struct {
		in, want string
	}{
		{`{"plan_id":"p1","device_id":"dev1","function":"getTemp","args":{},"known_devices":["dev1"]}`, `{"result":"allow"}`},
		{`{"plan_id":"p1","device_id":"dev1","function":"readSensor","args":{},"known_devices":["dev1"]}`, `{"result":"allow"}`},
		{`{"plan_id":"p1","device_id":"dev1","function":"writeTemp","args":{},"known_devices":["dev1"]}`, `{"result":"confirm_required"}`},
		{`{"plan_id":"p1","device_id":"dev1","function":"setTarget","args":{},"known_devices":["dev1"]}`, `{"result":"confirm_required"}`},
		{`{"plan_id":"p1","function":"getTemp","args":{},"known_devices":["dev1"]}`, `{"result":"deny"}`},
		{`{"plan_id":"p1","device_id":"ghost","function":"getTemp","args":{},"known_devices":["dev1"]}`, `{"result":"deny"}`},
		{`{"plan_id":"p1","device_id":"dev1","function":"explode","args":{},"known_devices":["dev1"]}`, `{"result":"deny"}`},
		{`{"plan_id":"p1","device_id":"dev1","function":"getTemp","args":{}}`, `{"result":"deny"}`},
		{`{"device_id":"dev1","function":"getTemp","args":{},"known_devices":["dev1"]}`, `{"result":"deny"}`},
	} {
		if got := evalGate(t, c, r, "step-gate", "step-gate.json", tc.in); got != tc.want {
			t.Errorf("step-gate input %s: got %s, want %s", tc.in, got, tc.want)
		}
	}
}
