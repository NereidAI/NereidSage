// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/store"
)

func TestSQLiteBindingStoreAndTriggerAudit(t *testing.T) {
	path := t.TempDir() + "/sage-phase2.db"
	s, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bs := store.NewSQLiteBindingStore(s.DB())

	b := binding.Binding{
		ID: "b1", Enabled: true, DecisionID: "rule",
		Match:    binding.Selector{DeviceName: "d1"},
		InputMap: map[string]string{"input": "temp"},
		Actions: []binding.Action{{
			Type: binding.ActionPublish, Topic: "sage/x",
		}},
	}
	if _, err := bs.Create(b); err != nil {
		t.Fatal(err)
	}
	if _, err := bs.Create(b); err != binding.ErrExists {
		t.Fatalf("duplicate want ErrExists, got %v", err)
	}
	got, err := bs.Get("b1")
	if err != nil || got.Match.DeviceName != "d1" || got.Actions[0].Topic != "sage/x" || got.InputMap["input"] != "temp" {
		t.Fatalf("get binding: %+v err=%v", got, err)
	}
	if len(bs.List()) != 1 {
		t.Fatal("list want 1")
	}
	if _, err := bs.SetEnabled("b1", false); err != nil {
		t.Fatal(err)
	}
	got, _ = bs.Get("b1")
	if got.Enabled {
		t.Fatal("disable not persisted")
	}
	if _, err := bs.Replace(binding.Binding{ID: "b1", Enabled: true, DecisionID: "rule", Match: binding.Selector{SourceName: "s"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := bs.Get("b1"); got.Match.SourceName != "s" || !got.Enabled {
		t.Fatalf("replace wrong: %+v", got)
	}

	bs.RecordActionRun(binding.ActionRun{BindingID: "b1", ActionType: "publish", Status: binding.StatusSuccess})
	runs := bs.ActionRuns()
	if len(runs) != 1 || runs[0].ID == "" || runs[0].CreatedAt.IsZero() {
		t.Fatalf("action run not persisted: %+v", runs)
	}

	// Trigger context columns on evaluations (migration 0002).
	s.Record("rule", 1, "b1", "evt-9", json.RawMessage(`{}`), json.RawMessage(`{"o":1}`), 2, nil)
	evals := s.Evaluations()
	if len(evals) != 1 || evals[0].BindingID != "b1" || evals[0].EventID != "evt-9" {
		t.Fatalf("trigger audit columns lost: %+v", evals[0])
	}

	if err := bs.Delete("b1"); err != nil {
		t.Fatal(err)
	}
	if _, err := bs.Get("b1"); !errors.Is(err, binding.ErrNotFound) {
		t.Fatalf("delete: want ErrNotFound, got %v", err)
	}
	// Action audit survives binding deletion.
	if len(bs.ActionRuns()) != 1 {
		t.Fatal("action_runs must be retained after binding delete")
	}
}
