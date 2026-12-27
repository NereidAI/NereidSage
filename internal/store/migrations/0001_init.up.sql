-- Copyright (C) 2026 NereidAI
-- SPDX-License-Identifier: Apache-2.0

-- Initial schema: versioned decision definitions, active pointers and
-- the append-only evaluation audit log.

CREATE TABLE IF NOT EXISTS decisions (
    id         TEXT NOT NULL,
    version    INTEGER NOT NULL,
    status     TEXT NOT NULL,
    jdm        BYTEA NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (id, version)
);

CREATE TABLE IF NOT EXISTS active_pointers (
    id      TEXT PRIMARY KEY,
    version INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS evaluations (
    id          TEXT PRIMARY KEY,
    decision_id TEXT NOT NULL,
    version     INTEGER NOT NULL,
    input_hash  TEXT NOT NULL,
    output      BYTEA NOT NULL,
    duration_ms INTEGER NOT NULL,
    trace       BYTEA,
    created_at  TEXT NOT NULL
);
