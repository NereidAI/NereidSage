// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore persists decisions and the audit log in an embedded SQLite
// database (modernc.org/sqlite: pure Go, no CGO dependency of its own).
// The binary itself still needs CGO because of the Zen binding, but the
// store does not add a second native dependency. Migrations are numbered
// and paired up/down; call Migrate explicitly, never at import time.
type SQLiteStore struct {
	db *sql.DB
}

// OpenSQLite opens (creating if needed) the database at path and runs
// migrations.
func OpenSQLite(path string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	s := &SQLiteStore{db: db}
	if err := s.Migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *SQLiteStore) Migrate() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS decisions (
			id TEXT NOT NULL, version INTEGER NOT NULL, status TEXT NOT NULL,
			jdm BLOB NOT NULL, created_at TEXT NOT NULL,
			PRIMARY KEY (id, version))`,
		`CREATE TABLE IF NOT EXISTS active_pointers (
			id TEXT PRIMARY KEY, version INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS evaluations (
			id TEXT PRIMARY KEY, decision_id TEXT NOT NULL, version INTEGER NOT NULL,
			input_hash TEXT NOT NULL, output BLOB NOT NULL, duration_ms INTEGER NOT NULL,
			trace BLOB, created_at TEXT NOT NULL)`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (1, ?)`, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) Put(id string, jdm json.RawMessage) (Decision, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Decision{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var next int
	err = tx.QueryRow(`SELECT COALESCE(MAX(version), 0) + 1 FROM decisions WHERE id = ?`, id).Scan(&next)
	if err != nil {
		return Decision{}, err
	}
	d := Decision{ID: id, Version: next, Status: StatusDisabled, JDM: append([]byte(nil), jdm...), CreatedAt: time.Now().UTC()}
	if _, err := tx.Exec(`INSERT INTO decisions (id, version, status, jdm, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, next, d.Status, d.JDM, d.CreatedAt.Format(time.RFC3339)); err != nil {
		return Decision{}, err
	}
	if next == 1 {
		d.Status = StatusActive
		if _, err := tx.Exec(`INSERT OR REPLACE INTO active_pointers (id, version) VALUES (?, ?)`, id, next); err != nil {
			return Decision{}, err
		}
		if _, err := tx.Exec(`UPDATE decisions SET status = ? WHERE id = ? AND version = ?`, StatusActive, id, next); err != nil {
			return Decision{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Decision{}, err
	}
	return d, nil
}

func (s *SQLiteStore) Activate(id string, version int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE decisions SET status = ? WHERE id = ?`, StatusDisabled, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE decisions SET status = ? WHERE id = ? AND version = ?`, StatusActive, id, version); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO active_pointers (id, version) VALUES (?, ?)`, id, version); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) Deactivate(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE decisions SET status = ? WHERE id = ?`, StatusDisabled, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM active_pointers WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// GetVersion returns a specific retained version.
func (s *SQLiteStore) GetVersion(id string, version int) (Decision, error) {
	var d Decision
	var created string
	err := s.db.QueryRow(`SELECT id, version, status, jdm, created_at FROM decisions WHERE id = ? AND version = ?`, id, version).
		Scan(&d.ID, &d.Version, &d.Status, &d.JDM, &created)
	if err != nil {
		return Decision{}, fmt.Errorf("%w: %s v%d", ErrNotFound, id, version)
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return d, nil
}

func (s *SQLiteStore) Get(id string) (Decision, error) {
	var d Decision
	var created string
	err := s.db.QueryRow(`SELECT id, version, status, jdm, created_at FROM decisions WHERE id = ? AND version = (SELECT version FROM active_pointers WHERE id = ?)`, id, id).Scan(&d.ID, &d.Version, &d.Status, &d.JDM, &created)
	if err != nil {
		return Decision{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return d, nil
}

func (s *SQLiteStore) List() []Decision {
	rows, err := s.db.Query(`SELECT d.id, d.version, d.status, d.jdm, d.created_at FROM decisions d JOIN active_pointers p ON d.id = p.id AND d.version = p.version ORDER BY d.id`)
	if err != nil {
		return []Decision{}
	}
	defer rows.Close()
	out := make([]Decision, 0)
	for rows.Next() {
		var d Decision
		var created string
		if err := rows.Scan(&d.ID, &d.Version, &d.Status, &d.JDM, &created); err == nil {
			d.CreatedAt, _ = time.Parse(time.RFC3339, created)
			out = append(out, d)
		}
	}
	return out
}

func (s *SQLiteStore) LatestVersion(id string) (int, error) {
	var v int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM decisions WHERE id = ?`, id).Scan(&v)
	if err != nil || v == 0 {
		return 0, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return v, nil
}

func (s *SQLiteStore) Record(decisionID string, version int, input json.RawMessage, output json.RawMessage, durationMs int64, trace json.RawMessage) Evaluation {
	e := Evaluation{ID: fmt.Sprintf("eval-%d-%d", time.Now().UnixNano(), version), DecisionID: decisionID, Version: version, DurationMs: durationMs, Output: output, Trace: trace, CreatedAt: time.Now().UTC()}
	// Input hash is computed by the caller-facing helper in store.go;
	// here we recompute identically.
	sum := hashInput(input)
	e.InputHash = sum
	_, _ = s.db.Exec(`INSERT INTO evaluations (id, decision_id, version, input_hash, output, duration_ms, trace, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, decisionID, version, e.InputHash, output, durationMs, trace, e.CreatedAt.Format(time.RFC3339))
	return e
}

func (s *SQLiteStore) Evaluations() []Evaluation {
	rows, err := s.db.Query(`SELECT id, decision_id, version, input_hash, output, duration_ms, trace, created_at FROM evaluations ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return []Evaluation{}
	}
	defer rows.Close()
	out := make([]Evaluation, 0)
	for rows.Next() {
		var e Evaluation
		var created string
		var output, trace []byte
		if err := rows.Scan(&e.ID, &e.DecisionID, &e.Version, &e.InputHash, &output, &e.DurationMs, &trace, &created); err == nil {
			e.Output = output
			e.Trace = trace
			e.CreatedAt, _ = time.Parse(time.RFC3339, created)
			out = append(out, e)
		}
	}
	return out
}

func (s *SQLiteStore) Close() error { return s.db.Close() }
