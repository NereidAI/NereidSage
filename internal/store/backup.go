// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// BackupFormat identifies the full-decision-set backup document.
const BackupFormat = "nereidsage-decisions"

// BackupFormatVersion is the only supported backup schema version.
const BackupFormatVersion = 1

// Backup is the portable JSON document used by export/import. It carries
// every retained version of every decision plus the active pointer map.
// The evaluation audit log is intentionally excluded: audit is
// append-only evidence and lives with the deployment's audit storage.
type Backup struct {
	Format        string         `json:"format"`
	FormatVersion int            `json:"format_version"`
	ExportedAt    time.Time      `json:"exported_at"`
	Decisions     []Decision     `json:"decisions"`
	Active        map[string]int `json:"active"`
}

// Validate checks the document shape and referential integrity before a
// restore. JDM syntactic validity is checked here; compilation against
// the engine happens in the HTTP layer before the store is touched.
func (b Backup) Validate() error {
	if b.Format != BackupFormat {
		return fmt.Errorf("unsupported backup format %q (want %q)", b.Format, BackupFormat)
	}
	if b.FormatVersion != BackupFormatVersion {
		return fmt.Errorf("unsupported backup format_version %d (want %d)", b.FormatVersion, BackupFormatVersion)
	}
	seen := make(map[string]bool, len(b.Decisions))
	versions := make(map[string]map[int]bool)
	for i, d := range b.Decisions {
		if d.ID == "" {
			return fmt.Errorf("decisions[%d]: id is required", i)
		}
		if d.Version < 1 {
			return fmt.Errorf("decision %q: version must be >= 1", d.ID)
		}
		if !json.Valid(d.JDM) {
			return fmt.Errorf("decision %q v%d: invalid JDM JSON", d.ID, d.Version)
		}
		key := fmt.Sprintf("%s\x00%d", d.ID, d.Version)
		if seen[key] {
			return fmt.Errorf("decision %q v%d: duplicate version", d.ID, d.Version)
		}
		seen[key] = true
		if versions[d.ID] == nil {
			versions[d.ID] = make(map[int]bool)
		}
		versions[d.ID][d.Version] = true
	}
	for id, v := range b.Active {
		if !versions[id][v] {
			return fmt.Errorf("active pointer %q -> v%d has no matching decision version", id, v)
		}
	}
	return nil
}

// Backup returns a complete, JSON-serializable snapshot of all decision
// versions and active pointers. The slice is never nil.
func (s *MemoryStore) Backup() Backup {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Backup{
		Format:        BackupFormat,
		FormatVersion: BackupFormatVersion,
		ExportedAt:    time.Now().UTC(),
		Decisions:     make([]Decision, 0),
		Active:        make(map[string]int, len(s.active)),
	}
	for id, versions := range s.decisions {
		for _, d := range versions {
			out.Decisions = append(out.Decisions, cloneDecision(d))
		}
		if v, ok := s.active[id]; ok {
			out.Active[id] = v
		}
	}
	sort.Slice(out.Decisions, func(i, j int) bool {
		if out.Decisions[i].ID != out.Decisions[j].ID {
			return out.Decisions[i].ID < out.Decisions[j].ID
		}
		return out.Decisions[i].Version < out.Decisions[j].Version
	})
	return out
}

// Restore replaces the in-memory decision set with the validated backup.
func (s *MemoryStore) Restore(b Backup) error {
	if err := b.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	decisions := make(map[string][]Decision)
	for _, d := range b.Decisions {
		d.Status = StatusDisabled
		decisions[d.ID] = append(decisions[d.ID], cloneDecision(d))
	}
	active := make(map[string]int, len(b.Active))
	for id, v := range b.Active {
		active[id] = v
		for i := range decisions[id] {
			if decisions[id][i].Version == v {
				decisions[id][i].Status = StatusActive
			}
		}
	}
	s.decisions = decisions
	s.active = active
	return nil
}

func cloneDecision(d Decision) Decision {
	d.JDM = append(json.RawMessage(nil), d.JDM...)
	return d
}
