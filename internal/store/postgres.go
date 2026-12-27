// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// PostgresStore persists decisions and the audit log in PostgreSQL
// (pgx v5 stdlib driver). Cloud runs a CNPG cluster; edge runs a
// single-instance PostgreSQL — the DSN is the only difference.
// Migrations are numbered and paired up/down; call Migrate
// explicitly, never at import time.
type PostgresStore struct {
	db *sql.DB
}

// OpenPostgres opens the PostgreSQL database at dsn and runs
// migrations. The database must already exist; CNPG/edge compose
// provision it before this runs.
func OpenPostgres(dsn string) (*PostgresStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	s := &PostgresStore{db: db}
	if err := s.Migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *PostgresStore) Put(id string, jdm json.RawMessage) (Decision, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Decision{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var next int
	err = tx.QueryRow(`SELECT COALESCE(MAX(version), 0) + 1 FROM decisions WHERE id = $1`, id).Scan(&next)
	if err != nil {
		return Decision{}, err
	}
	d := Decision{ID: id, Version: next, Status: StatusDisabled, JDM: append([]byte(nil), jdm...), CreatedAt: time.Now().UTC()}
	if _, err := tx.Exec(`INSERT INTO decisions (id, version, status, jdm, created_at) VALUES ($1, $2, $3, $4, $5)`,
		id, next, d.Status, d.JDM, d.CreatedAt.Format(time.RFC3339)); err != nil {
		return Decision{}, err
	}
	if next == 1 {
		d.Status = StatusActive
		if _, err := tx.Exec(`INSERT INTO active_pointers (id, version) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET version = EXCLUDED.version`, id, next); err != nil {
			return Decision{}, err
		}
		if _, err := tx.Exec(`UPDATE decisions SET status = $1 WHERE id = $2 AND version = $3`, StatusActive, id, next); err != nil {
			return Decision{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Decision{}, err
	}
	return d, nil
}

func (s *PostgresStore) Activate(id string, version int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE decisions SET status = $1 WHERE id = $2`, StatusDisabled, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE decisions SET status = $1 WHERE id = $2 AND version = $3`, StatusActive, id, version); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO active_pointers (id, version) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET version = EXCLUDED.version`, id, version); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) Deactivate(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE decisions SET status = $1 WHERE id = $2`, StatusDisabled, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM active_pointers WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// GetVersion returns a specific retained version.
func (s *PostgresStore) GetVersion(id string, version int) (Decision, error) {
	var d Decision
	var created string
	err := s.db.QueryRow(`SELECT id, version, status, jdm, created_at FROM decisions WHERE id = $1 AND version = $2`, id, version).
		Scan(&d.ID, &d.Version, &d.Status, &d.JDM, &created)
	if err != nil {
		return Decision{}, fmt.Errorf("%w: %s v%d", ErrNotFound, id, version)
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return d, nil
}

func (s *PostgresStore) Get(id string) (Decision, error) {
	var d Decision
	var created string
	err := s.db.QueryRow(`SELECT id, version, status, jdm, created_at FROM decisions WHERE id = $1 AND version = (SELECT version FROM active_pointers WHERE id = $2)`, id, id).Scan(&d.ID, &d.Version, &d.Status, &d.JDM, &created)
	if err != nil {
		return Decision{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return d, nil
}

func (s *PostgresStore) List() []Decision {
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

func (s *PostgresStore) LatestVersion(id string) (int, error) {
	var v int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM decisions WHERE id = $1`, id).Scan(&v)
	if err != nil || v == 0 {
		return 0, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return v, nil
}

func (s *PostgresStore) Record(decisionID string, version int, bindingID, eventID string, input json.RawMessage, output json.RawMessage, durationMs int64, trace json.RawMessage) Evaluation {
	e := Evaluation{ID: fmt.Sprintf("eval-%d-%d", time.Now().UnixNano(), version), DecisionID: decisionID, Version: version, BindingID: bindingID, EventID: eventID, DurationMs: durationMs, Output: output, Trace: trace, CreatedAt: time.Now().UTC()}
	// Input hash is computed by the caller-facing helper in store.go;
	// here we recompute identically.
	sum := hashInput(input)
	e.InputHash = sum
	_, _ = s.db.Exec(`INSERT INTO evaluations (id, decision_id, version, binding_id, event_id, input_hash, output, duration_ms, trace, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.ID, decisionID, version, bindingID, eventID, e.InputHash, output, durationMs, trace, e.CreatedAt.Format(time.RFC3339))
	return e
}

func (s *PostgresStore) Evaluations() []Evaluation {
	rows, err := s.db.Query(`SELECT id, decision_id, version, COALESCE(binding_id,''), COALESCE(event_id,''), input_hash, output, duration_ms, trace, created_at FROM evaluations ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return []Evaluation{}
	}
	defer rows.Close()
	out := make([]Evaluation, 0)
	for rows.Next() {
		var e Evaluation
		var created string
		var output, trace []byte
		if err := rows.Scan(&e.ID, &e.DecisionID, &e.Version, &e.BindingID, &e.EventID, &e.InputHash, &output, &e.DurationMs, &trace, &created); err == nil {
			e.Output = output
			e.Trace = trace
			e.CreatedAt, _ = time.Parse(time.RFC3339, created)
			out = append(out, e)
		}
	}
	return out
}

// DB exposes the underlying handle for companion stores (binding store).
func (s *PostgresStore) DB() *sql.DB { return s.db }

func (s *PostgresStore) Close() error { return s.db.Close() }
