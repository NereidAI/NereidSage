// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// migrationFS holds the paired, numbered SQL migrations. The files are
// embedded so the static binary carries its own schema history.
//
//go:embed migrations/*.sql
var migrationFS embed.FS

const createMigrationsTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
)`

// Migrate applies every pending up migration in version order. Each
// migration (DDL plus its schema_migrations row) commits in one
// transaction. It is safe to call on an already-migrated database.
func (s *PostgresStore) Migrate() error {
	return s.Up()
}

// Up is the explicit name for Migrate.
func (s *PostgresStore) Up() error {
	if _, err := s.db.Exec(createMigrationsTable); err != nil {
		return err
	}
	applied, err := appliedVersions(s.db)
	if err != nil {
		return err
	}
	ups, err := migrationFiles(".up.sql")
	if err != nil {
		return err
	}
	for _, m := range ups {
		v := m.version
		if applied[v] {
			continue
		}
		sqlBytes, err := migrationFS.ReadFile("migrations/" + m.name)
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if err := execStatements(tx, string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %04d up: %w", v, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version, applied_at) VALUES ($1, $2)`,
			v, time.Now().UTC().Format(time.RFC3339)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// MigrateDownTo rolls back migrations above target (0 = all the way
// down). Intended for tests and controlled operator rollback; the
// application never calls it on the normal boot path.
func (s *PostgresStore) MigrateDownTo(target int) error {
	applied, err := appliedVersions(s.db)
	if err != nil {
		return err
	}
	downs, err := migrationFiles(".down.sql")
	if err != nil {
		return err
	}
	for i := len(downs) - 1; i >= 0; i-- {
		m := downs[i]
		v := m.version
		if v <= target || !applied[v] {
			continue
		}
		sqlBytes, err := migrationFS.ReadFile("migrations/" + m.name)
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if err := execStatements(tx, string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %04d down: %w", v, err)
		}
		if _, err := tx.Exec(`DELETE FROM schema_migrations WHERE version = $1`, v); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// execStatements runs a migration file one statement at a time: the
// pgx driver rejects multi-statement batches inside a transaction.
// Migration files contain no semicolons inside string literals.
func execStatements(tx *sql.Tx, sqlText string) error {
	for _, stmt := range strings.Split(sqlText, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func appliedVersions(db *sql.DB) (map[int]bool, error) {
	rows, err := db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int]bool)
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

// migrationFile is one numbered migration side (up or down).
type migrationFile struct {
	version int
	name    string
}

// migrationFiles returns the sorted migrations whose names end in suffix
// (".up.sql" / ".down.sql").
func migrationFiles(suffix string) ([]migrationFile, error) {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var out []migrationFile
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, suffix) {
			continue
		}
		prefix := strings.TrimSuffix(name, suffix)
		if i := strings.IndexByte(prefix, '_'); i >= 0 {
			prefix = prefix[:i]
		}
		v, err := strconv.Atoi(prefix)
		if err != nil {
			return nil, fmt.Errorf("migration file %q: %w", name, err)
		}
		out = append(out, migrationFile{version: v, name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}
