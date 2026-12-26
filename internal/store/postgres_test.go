// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"os"
	"testing"

	"github.com/NereidAI/NereidSage/internal/store"
)

// openTestStore opens the PostgreSQL database at SAGE_TEST_DATABASE_URL
// and resets its schema (down to 0, then up). Skips when unset: CI
// provides a postgres service; local runs need a local postgres.
func openTestStore(t *testing.T) *store.PostgresStore {
	t.Helper()
	dsn := os.Getenv("SAGE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SAGE_TEST_DATABASE_URL not set")
	}
	s, err := store.OpenPostgres(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.MigrateDownTo(0); err != nil {
		t.Fatal(err)
	}
	if err := s.Up(); err != nil {
		t.Fatal(err)
	}
	return s
}
