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

## 3. Decisions

Two decisions, authored once, deployed to both instances:

| Decision | Evaluated by | Input | Output |
|---|---|---|---|
| `plan-gate` | Pilot (cloud instance) | Whole Plan envelope | `result`: `allow` / `deny` / `confirm_required` |
| `step-gate` | Agent (edge instance) | `{plan_id, device_id, function, args}` per write step | Same three-valued `result` |

The verdict shape is the decision's `output` field. Sage returns the
JDM output as-is; it does **not** validate that `result` is one of
the three values. A verdict without a valid `result` is treated as a
failure and fails closed **by the caller** (Pilot/Agent), not by
Sage. Decision identity is recorded as `decision_id + version`;
the Plan envelope records the cloud verdict, and the edge records
its own per-step verdict in the audit trail.

**Limitation (as of 2026-12-26):** `POST .../evaluate` evaluates the
*active* version only. `Registry.EvaluateVersion` exists internally,
but the REST API does not yet accept a pinned version. Callers that
need a pinned version must activate it first; a `?version=` evaluate
parameter is still to be added (see §6).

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
audit log is excluded. There is no automatic push yet. Until a sync
script lands, edge instances may lag; expired or missing versions
must force re-evaluation and block writes (fail closed, enforced by
the caller).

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

- [ ] `plan-gate` and `step-gate` JDM decision tables returning
      `result` in `allow | deny | confirm_required`.
- [ ] `?version=` pinned evaluation on the REST API (see §3).
- [ ] Cloud deployment unit for the standalone instance
      (persistent SQLite volume, token secret). The Helm chart
      currently covers the EdgeX mode only.
- [ ] Backup/restore sync script (cloud -> edge), with version
      reporting per instance.
- [ ] Joint smoke: Pilot -> cloud `plan-gate` -> Link ->
      Agent -> edge `step-gate`, with audit parity on one `plan_id`.
