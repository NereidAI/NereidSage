-- Copyright (C) 2026 NereidAI
-- SPDX-License-Identifier: Apache-2.0

-- Phase 2: trigger bindings (full validated config as a JSON blob with
-- extracted query columns), action execution audit, and trigger context
-- on evaluation rows.

CREATE TABLE IF NOT EXISTS bindings (
    id          TEXT PRIMARY KEY,
    enabled     BOOLEAN NOT NULL,
    decision_id TEXT NOT NULL,
    config      BYTEA NOT NULL,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS action_runs (
    id            TEXT PRIMARY KEY,
    binding_id    TEXT NOT NULL,
    evaluation_id TEXT NOT NULL DEFAULT '',
    action_type   TEXT NOT NULL,
    status        TEXT NOT NULL,
    detail        TEXT NOT NULL DEFAULT '',
    duration_ms   INTEGER NOT NULL,
    created_at    TEXT NOT NULL
);

ALTER TABLE evaluations ADD COLUMN binding_id TEXT NOT NULL DEFAULT '';
ALTER TABLE evaluations ADD COLUMN event_id TEXT NOT NULL DEFAULT '';
