// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/NereidAI/NereidSage/internal/binding"
)

// PostgresBindingStore implements binding.Store over the same database as
// PostgresStore. It is a separate type because the decision store already
// owns Get/List with different element types.
type PostgresBindingStore struct {
	db *sql.DB
}

// Compile-time assertion.
var _ binding.Store = (*PostgresBindingStore)(nil)

// NewPostgresBindingStore wraps a *sql.DB (use PostgresStore.DB()).
func NewPostgresBindingStore(db *sql.DB) *PostgresBindingStore {
	return &PostgresBindingStore{db: db}
}

// Create stores a new binding; duplicate ids return binding.ErrExists.
func (s *PostgresBindingStore) Create(b binding.Binding) (binding.Binding, error) {
	now := time.Now().UTC()
	b.CreatedAt, b.UpdatedAt = now, now
	cfg, err := json.Marshal(b)
	if err != nil {
		return binding.Binding{}, err
	}
	_, err = s.db.Exec(
		`INSERT INTO bindings (id, enabled, decision_id, config, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		b.ID, b.Enabled, b.DecisionID, cfg,
		b.CreatedAt.Format(time.RFC3339), b.UpdatedAt.Format(time.RFC3339))
	if err != nil {
		if _, gerr := s.Get(b.ID); gerr == nil {
			return binding.Binding{}, binding.ErrExists
		}
		return binding.Binding{}, err
	}
	return b, nil
}

// Replace fully replaces an existing binding.
func (s *PostgresBindingStore) Replace(b binding.Binding) (binding.Binding, error) {
	old, err := s.Get(b.ID)
	if err != nil {
		return binding.Binding{}, err
	}
	b.CreatedAt = old.CreatedAt
	b.UpdatedAt = time.Now().UTC()
	cfg, err := json.Marshal(b)
	if err != nil {
		return binding.Binding{}, err
	}
	res, err := s.db.Exec(
		`UPDATE bindings SET enabled = $1, decision_id = $2, config = $3, updated_at = $4 WHERE id = $5`,
		b.Enabled, b.DecisionID, cfg, b.UpdatedAt.Format(time.RFC3339), b.ID)
	if err != nil {
		return binding.Binding{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return binding.Binding{}, binding.ErrNotFound
	}
	return b, nil
}

// Get reads one binding.
func (s *PostgresBindingStore) Get(id string) (binding.Binding, error) {
	var cfg []byte
	var created, updated string
	err := s.db.QueryRow(
		`SELECT config, created_at, updated_at FROM bindings WHERE id = $1`, id).
		Scan(&cfg, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return binding.Binding{}, fmt.Errorf("%w: %s", binding.ErrNotFound, id)
	}
	if err != nil {
		return binding.Binding{}, err
	}
	var b binding.Binding
	if err := json.Unmarshal(cfg, &b); err != nil {
		return binding.Binding{}, err
	}
	b.CreatedAt, _ = time.Parse(time.RFC3339, created)
	b.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return b, nil
}

// List returns all bindings sorted by id; never nil.
func (s *PostgresBindingStore) List() []binding.Binding {
	rows, err := s.db.Query(`SELECT config FROM bindings ORDER BY id`)
	if err != nil {
		return []binding.Binding{}
	}
	defer rows.Close()
	out := make([]binding.Binding, 0)
	for rows.Next() {
		var cfg []byte
		if err := rows.Scan(&cfg); err != nil {
			continue
		}
		var b binding.Binding
		if err := json.Unmarshal(cfg, &b); err == nil {
			out = append(out, b)
		}
	}
	return out
}

// Delete removes a binding; action_runs are retained for audit.
func (s *PostgresBindingStore) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM bindings WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: %s", binding.ErrNotFound, id)
	}
	return nil
}

// SetEnabled toggles the flag without replacing the config.
func (s *PostgresBindingStore) SetEnabled(id string, enabled bool) (binding.Binding, error) {
	b, err := s.Get(id)
	if err != nil {
		return binding.Binding{}, err
	}
	b.Enabled = enabled
	b.UpdatedAt = time.Now().UTC()
	cfg, err := json.Marshal(b)
	if err != nil {
		return binding.Binding{}, err
	}
	if _, err := s.db.Exec(`UPDATE bindings SET enabled = $1, config = $2, updated_at = $3 WHERE id = $4`,
		enabled, cfg, b.UpdatedAt.Format(time.RFC3339), id); err != nil {
		return binding.Binding{}, err
	}
	return b, nil
}

// RecordActionRun appends an action audit row.
func (s *PostgresBindingStore) RecordActionRun(r binding.ActionRun) binding.ActionRun {
	if r.ID == "" {
		r.ID = fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	_, _ = s.db.Exec(
		`INSERT INTO action_runs (id, binding_id, evaluation_id, action_type, status, detail, duration_ms, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		r.ID, r.BindingID, r.EvaluationID, r.ActionType, r.Status, r.Detail, r.DurationMs,
		r.CreatedAt.Format(time.RFC3339))
	return r
}

// ActionRuns returns the audit log newest first; never nil.
func (s *PostgresBindingStore) ActionRuns() []binding.ActionRun {
	rows, err := s.db.Query(
		`SELECT id, binding_id, evaluation_id, action_type, status, detail, duration_ms, created_at
		 FROM action_runs ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return []binding.ActionRun{}
	}
	defer rows.Close()
	out := make([]binding.ActionRun, 0)
	for rows.Next() {
		var r binding.ActionRun
		var created string
		if err := rows.Scan(&r.ID, &r.BindingID, &r.EvaluationID, &r.ActionType, &r.Status, &r.Detail, &r.DurationMs, &created); err == nil {
			r.CreatedAt, _ = time.Parse(time.RFC3339, created)
			out = append(out, r)
		}
	}
	return out
}
