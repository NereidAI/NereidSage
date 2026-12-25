-- Copyright (C) 2026 NereidAI
-- SPDX-License-Identifier: Apache-2.0

DROP TABLE IF EXISTS action_runs;
DROP TABLE IF EXISTS bindings;
ALTER TABLE evaluations DROP COLUMN event_id;
ALTER TABLE evaluations DROP COLUMN binding_id;
