<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# Agentic Foundation v0.0.1 — NereidSage cross-repo handoff

Date: 2026-12-27 (Asia/Shanghai). Scope: NereidSage decision packages,
normalized input/output contract, provisioning artifacts, and observed
consumer alignment. Sibling repositories were read only and not edited.

## 1. NereidAgent evaluation contract

The edge gate decision is `nereid-agent-mission-gate` (initial active
store version `1`, package reference `nereid-agent-mission-gate/v1`).
NereidAgent must call:

```text
POST {NEREIDAGENT_SAGE_URL}/api/v1/sage/decisions/{NEREIDAGENT_SAGE_DECISION_ID}/evaluate
Authorization: Bearer <NEREIDSAGE_API_TOKEN>   # when the edge token is set
Content-Type: application/json
```

Request body:

```json
{
  "input": {
    "mode": "mission_envelope",
    "mission_schema_version": "mission/v1",
    "mission_id": "mission-vector-001",
    "step_id": "s1",
    "tenant_id": "tenant-vector",
    "device_id": "dev-neutral-01",
    "capability": "navigation.goal",
    "tool": "invoke_device",
    "risk": "write",
    "params": {"x_m": 1, "y_m": 2, "theta_rad": 0, "frame": "map"},
    "canonical_hash": "d0bdd65926469bbc9077decb735f8257f490447df063d3575805b97d60d85678",
    "expected_canonical_hash": "d0bdd65926469bbc9077decb735f8257f490447df063d3575805b97d60d85678",
    "catalog_version": "robot-capabilities/v1@1.0.0",
    "device_capabilities": ["status.battery", "navigation.goal", "locomotion.stop"],
    "online": true,
    "ready": true,
    "grant_id": "mission-grant-vector-001",
    "confirm_token_present": false
  },
  "dry_run": false,
  "trace": false
}
```

Response contract (unchanged HTTP envelope; verdict lives under
`output`):

```json
{
  "id": "nereid-agent-mission-gate",
  "version": 1,
  "output": {
    "result": "allow",
    "reason_codes": ["OK_WRITE_CONFIRMED"],
    "trace_ref": "mission/mission-vector-001/step/s1",
    "decision_ref": "nereid-agent-mission-gate/v1"
  }
}
```

- `output.result` is exactly `allow`, `deny`, or `confirm_required`.
- `output.reason_codes` is always an array.
- `output.trace_ref` is the gate trace/correlation reference.
- `output.decision_ref` pins the rule package version.
- HTTP-level `trace` is an optional separate object when request
  `trace: true`; it is not `trace_ref`.
- `dry_run: true` evaluates without recording an audit entry.
- Interactive capability input is the same object without Mission
  fields, with `mode: "interactive_step"` (or omitted), `tool`,
  `risk`, `params`, `canonical_hash`, `device_id`,
  `device_capabilities`, and either
  `confirmed: true && confirm_token_present: true` or a non-empty
  `grant_id`; unconfirmed writes return `confirm_required` with
  `CONFIRM_REQUIRED_WRITE`.
- Stop-class calls (`capability: "locomotion.stop"`, catalog risk
  `stop`) return `allow` / `OK_STOP_DETERMINISTIC` without a token,
  hash match, or declared-capability requirement; the explicit
  `emergency_stop`/safety class always denies.

Canonical input shape and full rules: `decisions/gate-input-v1.schema.json`
and `docs/sage-dual-instance.md` §3. Tested vectors:
`internal/engine/testdata/vectors/gate-cases.json`.

## 2. Decision ids, versions, and provisioning status

| Deployment | Decision id | Store version | Package reference | Canonical JDM |
|---|---|---|---|---|
| Cloud (CNPG) — NereidPilot | `nereid-pilot-plan-gate` | `1` | `nereid-pilot-plan-gate/v1` | `decisions/nereid-pilot-plan-gate.json` |
| Edge (single PostgreSQL) — NereidAgent | `nereid-agent-mission-gate` | `1` | `nereid-agent-mission-gate/v1` | `decisions/nereid-agent-mission-gate.json` |

**Provisioning status:** package artifacts, provisioning script,
role backup documents, and tests are landed in the repository, but the
decisions have **not** been provisioned onto any deployed cloud or edge
instance as part of this change. Code alone does not activate a JDM
package; production release remains blocked until operators create and
activate both decisions.

Provisioning artifacts and order:

1. Cloud: create/restore `nereid-pilot-plan-gate` and activate v1.
2. Edge: create/restore `nereid-agent-mission-gate` and activate v1.

- Repeatable script (placeholders only):
  `deploy/scripts/provision-decisions.sh cloud|edge`, using
  `SAGE_BASE_URL` and `SAGE_TOKEN`.
- Direct restore documents (whole-set replace; `?confirm=true`
  required):
  - `deploy/provision/nereidsage-cloud-backup.json`
  - `deploy/provision/nereidsage-edge-backup.json`
- Consumer configuration:
  - NereidPilot: `SAGE_BASE_URL`, `SAGE_DECISION_ID=nereid-pilot-plan-gate`
    (`../NereidPilot/nereidpilot/app.py:73-75`,
    `../NereidPilot/nereidpilot/worker.py:166-167`).
  - NereidAgent: `NEREIDAGENT_SAGE_URL` (edge),
    `NEREIDAGENT_SAGE_DECISION_ID=nereid-agent-mission-gate`,
    optional `NEREIDAGENT_SAGE_TOKEN`
    (`../NereidAgent/nereid_agent/main.py:134-138`).
- Legacy ids `plan-gate` and `step-gate` are not renamed; mapping is in
  `docs/sage-dual-instance.md` §2. Existing steps/instances must switch
  both decision id and input shape when provisioning these new ids.

## 3. Canonical hash / vector parity

- Normative source: `../NereidPilot/contracts/capabilities/vectors/canonical-hash.json`
  (canonical form from `00-contract.md` §5/§14).
- Local immutable mirror:
  `internal/engine/testdata/vectors/canonical-hash.json` is byte-for-byte
  copied from that Pilot file.
- `TestCanonicalHashVectorMirror` in
  `internal/engine/packages_test.go` verifies:
  - SHA-256 of every canonical string equals `expected_sha256`
    (CH-01 through CH-06 known hashes pinned in the test; CH-07 through
    CH-10 are invalid-input vectors with expected errors);
  - byte parity with the Pilot sibling checkout whenever the sibling is
    present side by side (skips with log when absent);
  - gate fixtures use the mirrored hashes (for example CH-02/CH-03
    `d0bdd659...` for `navigation.goal`, CH-01 `90ac35eb...` for
    `status.battery`, CH-05 `b3f50221...` angle wrapping, CH-06
    `7ce5d846...` mutated params).
- Do not alter expected hashes or canonical strings unilaterally.
  Canonicalization/hash generation and recomputation remain owned by
  NereidPilot/Agent; Sage validates lowercase 64-hex format, requires
  hashes on write/media/maintenance calls and Plan write steps, and
  enforces strict equality with `expected_canonical_hash` when supplied.

## 4. Stop availability boundary

Two different mechanisms must not be conflated:

1. **Sage explicit stop rule** (edge gate package
   `nereid-agent-mission-gate/v1`): when an evaluation actually reaches
   Sage, a well-formed stop-class request
   (`locomotion.stop`, risk `stop`) returns `allow` with
   `OK_STOP_DETERMINISTIC` without requiring a confirmation token,
   hash match, or device capability declaration. This only applies
   while Sage is reachable and the request is delivered to Sage.
2. **NereidAgent local permit-on-unavailable route**: ordinary writes
   and Mission steps fail closed when Sage is unreachable, unconfigured,
   or returns no valid verdict. Deterministic soft stop is the local
   exception: on `SageUnavailable` the Agent permits the stop and audits
   `sage_unavailable_permit_stop`; an explicit Sage `deny` still blocks
   it (`../NereidAgent/nereid_agent/tools.py:648-701`, plus write
   fail-closed path at `tools.py:576-627`).
3. **Emergency stop / safety interlocks** remain outside Sage and the
   model. Plan/Mission/tool requests with `risk: "safety"` or
   `emergency_stop` are always denied (`DENY_RISK_SAFETY_FORBIDDEN`).

## 5. Observed sibling gaps (file:line evidence, not edited)

### NereidAgent

- **Sage path/body are already aligned** with the HTTP contract:
  `../NereidAgent/nereid_agent/sage.py:76-77` posts
  `/api/v1/sage/decisions/{did}/evaluate` with
  `{"input": input, "dry_run": False, "trace": False}`. The older
  program-plan note that its path/body is wrong is stale at this
  snapshot. It reads `output.result` and validates the three values at
  `sage.py:95-104`.
- **Response `id` field mismatch (minor):**
  `../NereidAgent/nereid_agent/sage.py:110-114` reads
  `data.get("decision_id")`, while NereidSage returns top-level `"id"`
  (`internal/httpapi/server.go:255`). It falls back to the requested
  decision id, so the verdict works but audit `decision_id` is not read
  from the response field. Also `out_version` reads
  `output.get("version")` at `sage.py:100`, which is not present; the
  top-level `version` at `sage.py:107` still resolves correctly.
- **Edge input builder is not yet normalized (release blocker for the
  new edge decision):**
  `../NereidAgent/nereid_agent/tools.py:463-482` `_sage_input` sends
  only `plan_id`, `run_id`, `device_id`, `capability`, `risk`,
  `canonical_hash`, `catalog_version`, and `params`. It omits `tool`,
  `mode`, Mission fields (`mission_schema_version`, `mission_id`),
  correlation/tenant fields, `device_capabilities`, `online`/`ready`,
  and confirmation/grant fields (`confirmed`, `confirm_token_present`,
  `grant_id`, `expected_canonical_hash`). The new edge package fails
  closed on this payload (for interactive calls, missing `tool` and
  `device_capabilities` yield `DENY_MALFORMED_INPUT`; write grant/token
  checks would also deny/require confirmation). The Agent must migrate
  before pointing `NEREIDAGENT_SAGE_DECISION_ID` at
  `nereid-agent-mission-gate`.
- **Legacy raw-command path sends old shape (release blocker if that
  path is enabled):**
  `../NereidAgent/nereid_agent/tools.py:795-805` sends only
  `{plan_id, run_id, device_id, function, args, path: "legacy_raw_command"}`.
  It lacks capability/catalog/risk/hash/declared-capability fields and
  would be denied by the normalized edge gate. Migrate the raw path to
  the capability contract or add a separately versioned compatibility
  package; do not weaken the normalized gate.
- **Stop behavior matches the availability boundary:**
  `../NereidAgent/nereid_agent/tools.py:669-675` catches
  `SageUnavailable` and permits stop; `tools.py:675-690` raises on an
  explicit `deny`. Good; keep this behavior while migrating input.
- **Legacy raw-command Sage failure is fail-closed:** at
  `tools.py:795-815` a Sage error raises `RuntimeError` rather than
  executing the write; this is consistent with ordinary-write
  fail-closed behavior, though the error type differs from
  `PolicyError` in the capability path.

### NereidPilot

- **HTTP client is aligned:** `../NereidPilot/nereidpilot/sage.py:356-379`
  posts to the correct URL with `{"input": sage_input, "dry_run": False,
  "trace": True}` and reads `output.result`, `output.trace_ref`, and
  top-level `id`/`version`, consistent with
  `internal/httpapi/server.go:226-260`.
- **Plan input is aligned:** `build_plan_sage_input` at
  `../NereidPilot/nereidpilot/sage.py:174-233` includes Plan
  `schema_version` from the Plan model
  (`../NereidPilot/nereidpilot/plan.py:51-58`), enriched steps with
  `device_id`/`capability`/`risk`/`params`/`canonical_hash`/
  `catalog_version`, `confirmed`, correlation fields, and catalog
  coordinate. Plan v2 writes include a step `canonical_hash` (empty
  when catalog prep fails; the cloud gate denies missing/bad hash).
- **Mission input is legacy-wrapped but currently compatible via the
  cloud package fallback:** `build_mission_sage_input` at
  `../NereidPilot/nereidpilot/sage.py:236-316` sends a nested
  `mission` object, `mission_version: "mission/v1"`, and
  `policy_context.authorization` instead of normalized top-level
  `mission_schema_version`, `authorization`, and `grant_id`. The cloud
  package explicitly accepts this wrapper (test case
  `plan-v2-pilot-mission-wrapper-allow`, and its Mission-step path
  infers `tool` from the catalog), so this is not a denial blocker for
  the cloud package as shipped. Still recommended: emit normalized
  top-level fields and `expected_canonical_hash` to keep Pilot and edge
  Mission input identical. It does not currently send
  `expected_canonical_hash` (optional in Sage).
- **Media catalog coverage:** catalog handling uses
  `combined_catalog_version(capability)` and enriches per-step
  catalog coordinates (`sage.py:149-156`, `269-289`), so media steps
  carry `media-capabilities/v1@1.0.0`; cloud/edge packages pin that
  coordinate.

### NereidSage internal note

- `deploy/scripts/sync-cloud-to-edge.sh` validates expected decision
  ids/versions and then performs a whole-set restore of the cloud
  backup; earlier wording in `docs/sage-dual-instance.md` claiming it
  filtered decisions was inaccurate and has been corrected to describe
  actual behavior. Role-specific backup artifacts and the provisioning
  script are provided to avoid cross-role overwrite. Whether to add
  filtering to the legacy sync script is left to the owner.

## 6. Verification references

- Canonical packages/vectors compile and evaluate through the real Zen
  compiler/registry in `internal/engine/packages_test.go`
  (`TestProvisionedDecisionPackages`,
  `TestCanonicalHashVectorMirror`, `TestNormalizedInputSchemaDocument`).
- HTTP contract, auth, dry-run, and backup artifact restore tests live
  in `internal/httpapi/agentic_foundation_test.go`.
- Run `make test` in `NereidSage` for the full repository gate.
