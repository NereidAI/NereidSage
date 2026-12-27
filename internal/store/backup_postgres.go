// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"fmt"
	"time"
)

// Backup reads every retained decision version and all active pointers.
func (s *PostgresStore) Backup() Backup {
	out := Backup{
		Format:        BackupFormat,
		FormatVersion: BackupFormatVersion,
		ExportedAt:    time.Now().UTC(),
		Decisions:     make([]Decision, 0),
		Active:        make(map[string]int),
	}
	rows, err := s.db.Query(`SELECT id, version, status, jdm, created_at FROM decisions ORDER BY id, version`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var d Decision
			var created string
			if err := rows.Scan(&d.ID, &d.Version, &d.Status, &d.JDM, &created); err == nil {
				d.CreatedAt, _ = time.Parse(time.RFC3339, created)
				out.Decisions = append(out.Decisions, d)
			}
		}
	}
	pRows, err := s.db.Query(`SELECT id, version FROM active_pointers ORDER BY id`)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var id string
			var v int
			if err := pRows.Scan(&id, &v); err == nil {
				out.Active[id] = v
			}
		}
	}
	return out
}

// Restore replaces all decision rows and active pointers with the backup
// in one transaction. The evaluation audit log is preserved.
func (s *PostgresStore) Restore(b Backup) error {
	if err := b.Validate(); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM active_pointers`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM decisions`); err != nil {
		return err
	}
	for _, d := range b.Decisions {
		status := StatusDisabled
		if b.Active[d.ID] == d.Version {
			status = StatusActive
		}
		created := d.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		if _, err := tx.Exec(
			`INSERT INTO decisions (id, version, status, jdm, created_at) VALUES ($1, $2, $3, $4, $5)`,
			d.ID, d.Version, status, []byte(d.JDM), created.UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("insert %q v%d: %w", d.ID, d.Version, err)
		}
	}
	for id, v := range b.Active {
		if _, err := tx.Exec(`INSERT INTO active_pointers (id, version) VALUES ($1, $2)`, id, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}
