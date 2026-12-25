// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"encoding/json"
	"testing"

	"github.com/NereidAI/NereidSage/internal/store"
)

func seedTwoDecisions(t *testing.T, s store.Store) {
	t.Helper()
	if _, err := s.Put("rule", json.RawMessage(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("rule", json.RawMessage(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Activate("rule", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("other", json.RawMessage(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryBackupRestoreRoundTrip(t *testing.T) {
	src := store.New()
	seedTwoDecisions(t, src)

	b := src.Backup()
	if b.Format != store.BackupFormat || b.FormatVersion != store.BackupFormatVersion {
		t.Fatalf("bad envelope: %+v", b)
	}
	if len(b.Decisions) != 3 || b.Active["rule"] != 2 || b.Active["other"] != 1 {
		t.Fatalf("unexpected backup: %+v", b)
	}

	dst := store.New()
	if err := dst.Restore(b); err != nil {
		t.Fatal(err)
	}
	got, err := dst.Get("rule")
	if err != nil || got.Version != 2 {
		t.Fatalf("active after restore: %+v err=%v", got, err)
	}
	v1, err := dst.GetVersion("rule", 1)
	if err != nil || string(v1.JDM) != `{"v":1}` {
		t.Fatalf("retained v1 lost: %+v err=%v", v1, err)
	}
	if len(dst.List()) != 2 {
		t.Fatalf("want 2 active decisions, got %d", len(dst.List()))
	}
}

func TestBackupRejectsInvalidDocuments(t *testing.T) {
	s := store.New()
	for _, b := range []store.Backup{
		{Format: "nope", FormatVersion: 1},
		{Format: store.BackupFormat, FormatVersion: 99},
		{
			Format: store.BackupFormat, FormatVersion: 1,
			Decisions: []store.Decision{{ID: "r", Version: 1, JDM: json.RawMessage(`{bad`)}},
		},
		{
			Format: store.BackupFormat, FormatVersion: 1,
			Decisions: []store.Decision{{ID: "r", Version: 1, JDM: json.RawMessage(`{}`)}},
			Active:    map[string]int{"r": 7},
		},
	} {
		if err := s.Restore(b); err == nil {
			t.Fatalf("expected rejection for %+v", b)
		}
	}
}

func TestSQLiteBackupRestoreAndMigrations(t *testing.T) {
	path := t.TempDir() + "/sage.db"
	s, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	seedTwoDecisions(t, s)
	backup := s.Backup()
	if len(backup.Decisions) != 3 {
		t.Fatalf("want 3 versions, got %d", len(backup.Decisions))
	}

	// Full down migration drops the schema; down must be paired with a
	// working up that recreates it.
	if err := s.MigrateDownTo(0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("rule"); err == nil {
		t.Fatal("schema gone: expected query failure")
	}
	if err := s.Up(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("after-reup", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("writes after re-up fail: %v", err)
	}

	// Restore into a fresh database.
	path2 := t.TempDir() + "/sage2.db"
	dst, err := store.OpenSQLite(path2)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if err := dst.Restore(backup); err != nil {
		t.Fatal(err)
	}
	got, err := dst.Get("rule")
	if err != nil || got.Version != 2 {
		t.Fatalf("restored active: %+v err=%v", got, err)
	}
	if v, err := dst.GetVersion("other", 1); err != nil || v.ID != "other" {
		t.Fatalf("other v1: %+v err=%v", v, err)
	}
}
