// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package store

import "encoding/json"

// Store is the decision registry and audit-log contract. The in-memory
// implementation backs tests; PostgresStore is the production one.
type Store interface {
	Put(id string, jdm json.RawMessage) (Decision, error)
	Activate(id string, version int) error
	Deactivate(id string) error
	Get(id string) (Decision, error)
	GetVersion(id string, version int) (Decision, error)
	List() []Decision
	LatestVersion(id string) (int, error)
	Record(decisionID string, version int, bindingID, eventID string, input json.RawMessage, output json.RawMessage, durationMs int64, trace json.RawMessage) Evaluation
	Evaluations() []Evaluation
	// Backup returns all retained versions plus active pointers as a
	// portable document; Restore replaces the decision set from one.
	Backup() Backup
	Restore(b Backup) error
}
