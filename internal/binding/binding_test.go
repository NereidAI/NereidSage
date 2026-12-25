// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package binding_test

import (
	"testing"

	"github.com/NereidAI/NereidSage/internal/binding"
)

func validBinding() binding.Binding {
	return binding.Binding{
		ID:              "b1",
		Enabled:         true,
		DecisionID:      "rule",
		DecisionVersion: 0,
		Match:           binding.Selector{DeviceName: "dev1"},
		InputMap:        map[string]string{"input": "temp"},
		Actions: []binding.Action{
			{
				Type:                 binding.ActionCommand,
				Device:               "dev1",
				Command:              "setTarget",
				Method:               "PUT",
				ConfirmationTokenEnv: "TOKEN",
			},
		},
	}
}

func TestBindingValidationAcceptsValid(t *testing.T) {
	b := validBinding()
	b.Normalize()
	if err := b.Validate(); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}
	if b.Actions[0].BodyFrom != "result" {
		t.Fatalf("normalize body_from = %q", b.Actions[0].BodyFrom)
	}
}

func TestBindingValidationRejects(t *testing.T) {
	cases := map[string]func(*binding.Binding){
		"missing id":          func(b *binding.Binding) { b.ID = "" },
		"missing decision":    func(b *binding.Binding) { b.DecisionID = "" },
		"all-wildcard match":  func(b *binding.Binding) { b.Match = binding.Selector{} },
		"negative version":    func(b *binding.Binding) { b.DecisionVersion = -1 },
		"empty input mapping": func(b *binding.Binding) { b.InputMap[""] = "x" },
		"unknown action":      func(b *binding.Binding) { b.Actions[0].Type = "laser" },
		"publish no topic": func(b *binding.Binding) {
			b.Actions[0] = binding.Action{Type: binding.ActionPublish}
		},
		"command without token env": func(b *binding.Binding) {
			b.Actions[0].ConfirmationTokenEnv = ""
		},
		"bad condition op": func(b *binding.Binding) {
			b.Actions[0].When = []binding.Condition{{Path: "x", Op: "~~"}}
		},
		"in without array": func(b *binding.Binding) {
			b.Actions[0].When = []binding.Condition{{Path: "x", Op: binding.OpIn, Value: "nope"}}
		},
		"bad http url": func(b *binding.Binding) {
			b.Actions[0] = binding.Action{Type: binding.ActionHTTP, URL: "not a url"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b := validBinding()
			mutate(&b)
			if err := b.Validate(); err == nil {
				t.Fatalf("expected rejection for %s", name)
			}
		})
	}
}

func TestSelectorMatches(t *testing.T) {
	s := binding.Selector{ProfileName: "Thermostat-Profile"}
	if !s.Matches("any-device", "Thermostat-Profile", "source") {
		t.Fatal("profile selector should match")
	}
	if s.Matches("d", "Other", "s") {
		t.Fatal("different profile must not match")
	}
	if (binding.Selector{DeviceName: "d", SourceName: "s"}).Matches("d", "p", "other") {
		t.Fatal("AND semantics: wrong source must fail")
	}
}

func TestMemoryStoreCRUDAndRuns(t *testing.T) {
	s := binding.NewMemoryStore()
	b := validBinding()
	if _, err := s.Create(b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(b); err != binding.ErrExists {
		t.Fatalf("duplicate create want ErrExists, got %v", err)
	}
	if got, err := s.Get("b1"); err != nil || !got.Enabled {
		t.Fatalf("get: %+v err=%v", got, err)
	}
	if len(s.List()) != 1 {
		t.Fatal("list want 1")
	}
	updated, err := s.SetEnabled("b1", false)
	if err != nil || updated.Enabled {
		t.Fatalf("disable: %+v err=%v", updated, err)
	}
	if _, err := s.Replace(binding.Binding{ID: "missing"}); err != binding.ErrNotFound {
		t.Fatalf("replace missing want ErrNotFound, got %v", err)
	}
	s.RecordActionRun(binding.ActionRun{BindingID: "b1", ActionType: "command", Status: binding.StatusSuccess})
	runs := s.ActionRuns()
	if len(runs) != 1 || runs[0].ID == "" {
		t.Fatalf("run not stored/id assigned: %+v", runs)
	}
	if err := s.Delete("b1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("b1"); err != binding.ErrNotFound {
		t.Fatalf("after delete want ErrNotFound, got %v", err)
	}
	if err := s.Delete("b1"); err != binding.ErrNotFound {
		t.Fatalf("re-delete want ErrNotFound, got %v", err)
	}
}
