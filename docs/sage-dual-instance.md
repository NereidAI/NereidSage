# NereidSage dual-instance: cloud + edge

Status: dual-instance operating model, 2026-12-26 (Asia/Shanghai).
This document is the reference for NereidPilot (cloud gate) and
NereidAgent (edge re-evaluation). It records what exists and what
is still to be authored; it does not claim end-to-end integration.

## 1. Why two instances

A Plan must be evaluated twice, by design:

1. **Cloud gate (Pilot side).** Before dispatch, the whole Plan is
   evaluated. Only `allow` dispatches; `confirm_required` and `deny`
   are audited but held.
2. **Edge re-evaluation (Agent side).** Before every physical write,
   the step is re-evaluated locally against live device state.
   Cloud approval never substitutes for the local check.

No single instance can serve both: the cloud gate must be reachable
from Pilot, the edge gate must work while disconnected.

## 2. Runtime modes (verified in `NereidSage/cmd/nereid-sage`)

`nereid-sage` ships two modes over the same REST API, store, and
decision engine:

| Mode | Trigger | Use |
|---|---|---|
| EdgeX App Service | default | Edge hosts, alongside `NereidAgent`. Registers on the EdgeX keeper. |
| Standalone | `NEREIDSAGE_STANDALONE=true` | Cloud. Plain HTTP server, no EdgeX keeper required. |

Verified 2026-12-26: a standalone instance on a free port accepted
`POST /api/v1/sage/decisions`, `POST .../activate`, and
`POST .../evaluate` with no EdgeX present. The earlier test that
hit port 59752 actually reached a pre-existing EdgeX-mode instance;
the standalone verification was re-run on a separate port.

Standalone deployment: `deploy/compose/docker-compose.standalone.yaml`
(persistent named volume `nereid-sage-standalone-data`, required
`NEREIDSAGE_API_TOKEN`, no keeper dependency).

## 3. Decisions

Two decisions, authored once, deployed to both instances:

| Decision | Evaluated by | Input | Output |
|---|---|---|---|
| `plan-gate` | Pilot (cloud instance) | Whole Plan envelope | `result`: `allow` / `deny` / `confirm_required` |
| `step-gate` | Agent (edge instance) | `{plan_id, device_id, function, args}` per write step | Same three-valued `result` |

Both decisions are defined as Zen JDM function nodes in
`internal/engine/testdata/{plan-gate,step-gate}.json`, with golden
tests in `internal/engine/gates_test.go`.

### `plan-gate` rules (input: `{max_steps, steps: [{op}]}`)

| Condition | `result` |
|---|---|
| `max_steps` missing/not a number, `steps` missing/not an array, any step without a string `op`, or an `op` other than `read`/`write` | `deny` |
| `max_steps > 3` | `deny` |
| Any step is `write` | `confirm_required` |
| Otherwise | `allow` |

### `step-gate` rules (input: `{plan_id, device_id, function, args, known_devices}`)

| Condition | `result` |
|---|---|
| `plan_id` missing/empty, `device_id` missing/empty, `function` missing/empty, or `known_devices` missing/not an array | `deny` |
| `device_id` not in `known_devices` | `deny` |
| `function` starts with `write` or `set` (case-insensitive) | `confirm_required` |
| `function` starts with `get` or `read` | `allow` |
| Any other `function` | `deny` |

Fail-closed everywhere: unrecognized input, unknown device or
unknown function yields `deny`; neither gate ever defaults to
`allow`. Sage returns the JDM output as-is; it does not validate
that `result` is one of the three values — a verdict without a
valid `result` is treated as a failure by the caller (Pilot/Agent).

**Limitation (as of 2026-12-26):** `POST .../evaluate` evaluates
the *active* version only. `Registry.EvaluateVersion` exists
internally, but the REST API does not yet accept a pinned
version. Callers that need a pinned version must activate it
first; a `?version=` evaluate parameter is still to be added
(see §6).

## 3.1 Database content differs by instance

Both instances run the same schema, but the data is role-specific:

| Instance | `decisions` | `evaluations` | `bindings` / `action_runs` |
|---|---|---|---|
| Cloud (standalone) | `plan-gate` **and** `step-gate` — all edge decision definitions | `plan-gate` evaluations (whole-Plan gate) | — (no EdgeX pipeline; bindings execute only on the edge) |
| Edge (EdgeX) | `step-gate` only | `step-gate` evaluations | Trigger bindings and action audit |

The cloud database is the source of truth for **all** decision
definitions, including every config the edge needs (`step-gate`).
The edge database is a filtered replica: it holds only what it
re-evaluates locally, plus its own `bindings`/`action_runs` (which
the cloud does not execute). Sync is therefore selective: the
script filters the cloud backup to the expected edge decision ids
(`step-gate`) before restore, so `plan-gate` never lands on the
edge. The reverse is true by construction — the edge has no
`plan-gate` to sync back.

## 4. Sync

Definitions are authored on the cloud instance and propagated to
edge instances via the existing backup API:

```
GET  /api/v1/sage/backup
POST /api/v1/sage/backup/restore?confirm=true
```

Restore is a **whole-set replace** (the current decision set is
replaced, not merged) and requires `?confirm=true`. The backup
document carries all decision versions plus the `active` map; the
audit log is excluded. `deploy/scripts/sync-cloud-to-edge.sh`
automates the flow: it fetches the cloud backup, validates
expected decision ids + minimum versions (aborts fail-closed on
missing/stale versions), filters the backup to the expected ids
only, restores to the edge, then verifies each decision is active
at the expected version.

## 5. Wiring

- Pilot: `HttpSageClient` calls
  `POST {SAGE_BASE_URL}/api/v1/sage/decisions/{SAGE_DECISION_ID}/evaluate`
  with `{"input": <Plan>, "dry_run": false, "trace": true}`.
  Unset `SAGE_BASE_URL` or `SAGE_DECISION_ID` falls back to the
  deterministic `FakeSageClient` (dev/tests only).
- Agent: `NEREIDAGENT_SAGE_URL` points at the edge instance;
  unset means fail closed and block every physical write.
- Auth: `NEREIDSAGE_API_TOKEN` bearer on both instances.

## 6. Still to be authored

- [ ] `?version=` pinned evaluation on the REST API (see §3).
- [ ] Joint smoke: Pilot -> cloud `plan-gate` -> Link ->
      Agent -> edge `step-gate`, with audit parity on one `plan_id`.
