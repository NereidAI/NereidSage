// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/NereidAI/NereidSage/internal/store"
)

func TestMemoryStoreVersions(t *testing.T) {
	s := store.New()
	d1, err := s.Put("rule", json.RawMessage(`{"v":1}`))
	if err != nil || d1.Version != 1 || d1.Status != store.StatusActive {
		t.Fatalf("first put: %+v err=%v", d1, err)
	}
	d2, err := s.Put("rule", json.RawMessage(`{"v":2}`))
	if err != nil || d2.Version != 2 || d2.Status != store.StatusDisabled {
		t.Fatalf("second put: %+v err=%v", d2, err)
	}
	got, err := s.Get("rule")
	if err != nil || got.Version != 1 {
		t.Fatalf("active should be v1, got %+v err=%v", got, err)
	}
	if err := s.Activate("rule", 2); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get("rule"); got.Version != 2 {
		t.Fatalf("after activate, got %+v", got)
	}
	if err := s.Deactivate("rule"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("rule"); err == nil {
		t.Fatal("expected ErrNotFound after deactivate")
	}
}

func TestMemoryStoreAuditNeverNull(t *testing.T) {
	s := store.New()
	if got := s.Evaluations(); got == nil {
		t.Fatal("Evaluations returned nil, want empty slice")
	}
	e := s.Record("rule", 1, "", "", json.RawMessage(`{"input":5}`), json.RawMessage(`{"output":0}`), 3, nil)
	if e.InputHash == "" {
		t.Fatal("input hash empty")
	}
	if len(s.Evaluations()) != 1 {
		t.Fatal("audit log should hold one entry")
	}
}

func TestSQLiteStoreRoundTrip(t *testing.T) {
	path := t.TempDir() + "/sage.db"
	s, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Put("rule", json.RawMessage(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	s.Record("rule", 1, "", "", json.RawMessage(`{"input":5}`), json.RawMessage(`{"output":0}`), 2, nil)
	if got := s.List(); len(got) != 1 || got[0].ID != "rule" {
		t.Fatalf("list: %+v", got)
	}
	if len(s.Evaluations()) != 1 {
		t.Fatal("audit lost")
	}
	_ = os.Remove(path)
}
