<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# NereidSage dual-instance: cloud + edge

Status: Agentic Foundation v0.0.1 decision packages landed, 2026-12-27
(Asia/Shanghai). This document is the reference for NereidPilot (cloud
gate) and NereidAgent (edge re-evaluation). It records what exists in
this repository and what still has to be provisioned or migrated in
deployment; it does not claim end-to-end integration.

## 1. Why two instances

A Plan must be evaluated twice, by design:

1. **Cloud gate (Pilot side).** Before dispatch, the whole Plan or
   Mission authorization input is evaluated. Only `allow` dispatches;
   `confirm_required` and `deny` are audited but held.
2. **Edge re-evaluation (Agent side).** Before every physical write,
   the capability call or Mission step is re-evaluated locally against
   live device state. Cloud approval never substitutes for the local
   check.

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
(PostgreSQL sidecar, required `NEREIDSAGE_API_TOKEN`, no keeper
dependency).

### Storage: one PostgreSQL, two deployment shapes

Both instances use PostgreSQL behind the same `internal/store`
implementation and the same numbered migrations
(`0001_init`, `0002_bindings`); the only difference is the DSN.
SQLite is retired — no dual-dialect store.

| Instance | PostgreSQL shape | Why |
|---|---|---|
| Cloud | **CNPG cluster** (CloudNativePG operator: HA, replication, backups) | Source of truth for all decision definitions |
| Edge | Single-instance PostgreSQL (compose sidecar / local volume) | Offline re-evaluation; no operator, no replicas |

Role-specific content for Agentic Foundation v0.0.1:

| Deployment | Required active decision | Initial store version | Package reference |
|---|---|---|---|
| Cloud (CNPG) | `nereid-pilot-plan-gate` | `1` | `nereid-pilot-plan-gate/v1` |
| Edge (single PostgreSQL) | `nereid-agent-mission-gate` | `1` | `nereid-agent-mission-gate/v1` |

Legacy decision ids `plan-gate` and `step-gate` are **not** silently
renamed. Existing instances may retain them until the operator
provisions the new ids and updates the Pilot/Agent configuration:

| Legacy id | Replacement id | Notes |
|---|---|---|
| `plan-gate` | `nereid-pilot-plan-gate` | Legacy fixture stays in `internal/engine/testdata/plan-gate.json`; new cloud package pins Plan `schema_version: 2` and adds Mission/direct capability inputs. |
| `step-gate` | `nereid-agent-mission-gate` | Legacy fixture stays in `internal/engine/testdata/step-gate.json`; new edge package uses the normalized capability input contract. |

Existing SQLite databases are not migrated in place — re-import via the
backup JSON.

## 3. Decisions

Two versioned decisions are authored as Zen JDM JSON and deployed
separately by role:

| Decision id | Store / package version | Evaluated by | Canonical package | Input |
|---|---|---|---|---|
| `nereid-pilot-plan-gate` | store `1`, package `nereid-pilot-plan-gate/v1` | Pilot (cloud instance) | [`decisions/nereid-pilot-plan-gate.json`](../decisions/nereid-pilot-plan-gate.json) | Plan `schema_version: 2` envelope, Mission authorization steps, or one direct capability call |
| `nereid-agent-mission-gate` | store `1`, package `nereid-agent-mission-gate/v1` | Agent (edge instance) | [`decisions/nereid-agent-mission-gate.json`](../decisions/nereid-agent-mission-gate.json) | One normalized edge capability call or Mission step |

The normalized input shape is documented in
[`decisions/gate-input-v1.schema.json`](../decisions/gate-input-v1.schema.json)
with schema version `sage.gate-input/v1`. The transport endpoint accepts
raw JSON, so every field is optional at transport level; each JDM
package fails closed on missing or mistyped fields required for its
risk class.

### Version axes

- **Store decision version** — assigned by the store on publish; first
  version is `1`, becomes active immediately, and later versions wait
  for `POST .../activate`. A changed rule publishes a new stored
  version; an activated version's JDM is never mutated in place.
- **Package/rule reference** — the decision constant `decision_ref`
  (`<decision-id>/v1`) and the JDM content header comment. A future
  rule change increments the package reference and stored version.
- **Input schema** — `sage.gate-input/v1` in
  `decisions/gate-input-v1.schema.json`.
- **Plan schema** — `schema_version: 2` (also accepted as
  `plan_schema_version: 2`). Any other integer version is
  `DENY_UNSUPPORTED_VERSION`; a missing or non-integer version is
  `DENY_MALFORMED_INPUT`.
- **Mission schema** — `mission_schema_version: "mission/v1"`. The
  cloud path also accepts `mission_version: "mission/v1"` or the nested
  Pilot wrapper field `mission.mission_schema_version`. Any other
  value is `DENY_UNSUPPORTED_VERSION`.
- **Capability catalogs** — `robot-capabilities/v1@1.0.0` and
  `media-capabilities/v1@1.0.0` only. `catalog_version` is the combined
  coordinate or a bare `1.0.0` paired with `capability_catalog`; other
  majors or file versions are `DENY_UNSUPPORTED_VERSION`.

### Output contract

Every package emits exactly these four stable fields inside the HTTP
`output` object:

```json
{
  "result": "allow | deny | confirm_required",
  "reason_codes": ["STABLE_UPPERCASE_CODE"],
  "trace_ref": "mission/<mission_id>[/step/<step_id>] | plan/<plan_id>[/step/<step_id>] | correlation/<correlation_id> | \"\"",
  "decision_ref": "nereid-pilot-plan-gate/v1 | nereid-agent-mission-gate/v1"
}
```

- `result` is always one of `allow`, `deny`, `confirm_required`.
- `reason_codes` is always a JSON array (never `null`); current rules
  emit one code per verdict and codes are stable/additive.
- `trace_ref` is derived deterministically from `mission_id`, `plan_id`,
  `step_id`, or `correlation_id`. It is an output field, distinct from
  the optional HTTP-level engine `trace` object returned when
  `trace: true`.
- `decision_ref` pins the package/rule version.

The HTTP envelope is unchanged:

```json
POST /api/v1/sage/decisions/{id}/evaluate
{"input": {...}, "dry_run": false, "trace": true}

{"id": "nereid-pilot-plan-gate", "version": 1, "output": {...}, "trace": {...}}
```

`id` and `version` are top-level response fields; `output` is the JDM
output above. `dry_run: true` evaluates without recording an audit
entry. `trace` is present only when `trace: true` and the engine
returns a trace. Evaluation always uses the active version; a
`?version=` pinned evaluate parameter is not implemented (see §6).

### Reason code dictionary

Allow/normal codes:

| Code | Result | Meaning |
|---|---|---|
| `OK_READ` | `allow` | Read capability or read-only Plan/Mission step passed catalog, tool, params, declared-capability and readiness checks. |
| `OK_STOP_DETERMINISTIC` | `allow` | Stop-class capability (`locomotion.stop`) passed the explicit deterministic stop rule without a token, hash requirement, or device-declared capability requirement. |
| `OK_WRITE_CONFIRMED` | `allow` | Write/media/maintenance capability passed hash and confirmation/grant checks, or confirmed Plan write passed. |
| `CONFIRM_REQUIRED_WRITE` | `confirm_required` | Interactive write lacks confirmation; Mission authorization requested confirmation; or a Plan write is not confirmed. |

Deny codes:

| Code | Meaning |
|---|---|
| `DENY_MALFORMED_INPUT` | Missing/mistyped required field, malformed container, bad switch type, missing required version coordinate, or invalid request shape. |
| `DENY_UNKNOWN_CAPABILITY` | Capability id is not present in the pinned catalog. |
| `DENY_UNKNOWN_TOOL` | Plan/tool name is not one of the allowlisted meta-tools or `query_device`/`invoke_device`. |
| `DENY_UNSUPPORTED_VERSION` | Unsupported Plan schema, Mission major, catalog major, or catalog file version. |
| `DENY_RISK_SAFETY_FORBIDDEN` | `risk: "safety"` or `emergency_stop` on a Plan, Mission, or tool path; emergency/stop interlocks live outside Sage/model paths. |
| `DENY_RISK_MISMATCH` | Claimed risk differs from the catalog class, or a meta-tool carries a non-read risk. |
| `DENY_TOOL_MISMATCH` | Tool is incompatible with the capability class (for example a read capability through `invoke_device`). |
| `DENY_FLAG_MISMATCH` | Plan step `read_only`/`confirmation_required` flags are inconsistent with the tool or capability class. |
| `DENY_INVALID_PARAMS` | Params are not an object matching the capability schema: unknown key, missing required key, wrong type, out-of-range value, or invalid angle. |
| `DENY_BAD_HASH` | Write-class `canonical_hash` is missing or not lowercase 64-hex SHA-256; `expected_canonical_hash` is malformed or differs; or a provided stop hash is malformed. |
| `DENY_CAPABILITY_NOT_DECLARED` | The target device's `device_capabilities` does not include the requested capability. |
| `DENY_DEVICE_NOT_READY` | `online: false` or `ready: false` on a non-stop call. |
| `DENY_BATTERY_LOW` | `battery_pct < min_battery_pct` on a non-read actuation call. |
| `DENY_GRANT_REQUIRED` | Mission-envelope write has no non-empty `grant_id`. |
| `DENY_BUDGET_EXCEEDED` | Plan `constraints.max_steps > 3` or `steps.length > max_steps` (a `max_steps < 1` or non-integer value is `DENY_MALFORMED_INPUT`). |
| `DENY_AUTHORIZATION_DENIED` | Mission `authorization.result` is `deny`. |

### Normalized input contract

Fields from `00-contract.md` §4/§6/§10 accepted in `input`:

- **Correlation**: `tenant_id`, `session_id`, `run_id`,
  `work_request_id`, `work_set_id`, `job_id`, `mission_id`, `plan_id`,
  `step_id`, `correlation_id` (all strings when present).
- **Target**: `device_id` (non-empty), `edge_id`, `gateway_id`.
- **Capability / tool**: `capability` (canonical id such as
  `status.battery`, `navigation.goal`, `locomotion.stop`,
  `media.capture_still`), `tool` (`describe_fleet`, `list_devices`,
  `get_device_functions`, `query_device`, `invoke_device`), `risk`
  (`read`, `write`, `stop`, `media`, `maintenance`, `safety`), `params`
  (SI-normalized object: `x_m`, `y_m`, `theta_rad`, `vx_mps`,
  `vy_mps`, `wz_radps`, plus catalog-defined keys).
- **Integrity**: `canonical_hash` (lowercase 64-hex SHA-256),
  `expected_canonical_hash` (optional persisted confirmation/grant
  hash), `grant_id` (grant reference, never a raw secret),
  `confirmed` and `confirm_token_present` (booleans; raw
  confirmation tokens are never sent to Sage).
- **Versions**: `plan_schema_version` / `schema_version`,
  `mission_schema_version` (or compatible `mission_version`),
  `catalog_version`, `capability_catalog`, `adapter_version`.
- **Device context**: `device_profile` (string or opaque object),
  `device_capabilities` (array of canonical capability strings),
  `online`, `ready`, `battery_pct`, `min_battery_pct`.
- **Policy context**: `mode` (`cloud_plan`, `mission_envelope`,
  `interactive_step`), `deadline`, `constraints`, `tenant_policy`,
  `authorization` (Mission authorization block with `mode`,
  `decision_id`, `decision_version`, `result`, `trace_ref`,
  `grant_id`), and opaque caller metadata `issued_by`,
  `sage_evaluation`.

Compatibility fields accepted by the cloud Mission path:

- Pilot's `build_mission_sage_input` currently wraps Mission data as
  `mission` plus `mission_version` and `policy_context.authorization`.
  The cloud package prefers normalized top-level fields and falls back
  to those wrapper fields only when the normalized fields are absent.
  Direct normalized envelope tests cover both shapes.
- Mission steps omit `tool` in the Mission v1 contract; in
  `mission_envelope` mode the package allows a missing `tool` and
  validates the catalog-compatible class. Interactive capability calls
  still require `tool`, and any supplied `tool` is checked against the
  catalog.

### `nereid-pilot-plan-gate/v1` rules

Input routing: `steps` plus a Plan version (`schema_version` /
`plan_schema_version`) selects the Plan path; `steps` plus Mission
version markers selects the Mission-step path; a direct
`capability` input selects the shared capability evaluator.

Plan `schema_version: 2` path:

- Validate correlation switch types; if `mode` is present it must be
  `cloud_plan`; `plan_id` must be non-empty; `confirmed` must be boolean
  when present.
- Require integer Plan version `2`; missing/mistyped is malformed, other
  integers are unsupported.
- Require non-empty `steps`; when `constraints.max_steps` is present it
  must be an integer in `[1, 3]` and at least `steps.length`.
- Resolve catalog coordinate; unsupported catalog versions deny.
- For each step: reject `risk: "safety"` and `emergency_stop`; require
  boolean `read_only` and `confirmation_required`, object `args`, and a
  known tool/capability.
- Meta-tools `describe_fleet`, `list_devices`, `get_device_functions`
  require `read_only: true`, `confirmation_required: false`, and read
  risk if present.
- `query_device` requires read flags, a non-empty capability and
  device id, a catalog read capability, and valid params.
- `invoke_device` requires `read_only: false`; read capabilities deny;
  stop-class capabilities require `confirmation_required: false` and
  no hash requirement; write/media/maintenance require
  `confirmation_required: true`, a valid lowercase 64-hex
  `canonical_hash`, and matching `expected_canonical_hash` when present.
- Any write step with `confirmed: true` allows
  `OK_WRITE_CONFIRMED`; otherwise `confirm_required`
  `CONFIRM_REQUIRED_WRITE`. Stop-only plans allow
  `OK_STOP_DETERMINISTIC`; other read/stop mixes allow `OK_READ`.

Mission-step path:

- Version must resolve to `mission/v1`; `mode` when present must be
  `mission_envelope`; `steps` must be a non-empty array.
- `authorization.result` `deny` yields `DENY_AUTHORIZATION_DENIED`;
  `confirm_required` yields `confirm_required`; a non-empty
  `authorization.grant_id` becomes the grant for steps that omit their
  own `grant_id`.
- Each step is evaluated with the shared capability rules in
  `mission_envelope` mode: write/media/maintenance steps require a
  valid hash and non-empty `mission_id` + `grant_id`; read steps require
  catalog/params/device declaration; safety/emergency steps deny.
- Aggregate result: deny on any step deny; confirm if authorization or
  any step requests confirmation; allow with `OK_WRITE_CONFIRMED`,
  `OK_STOP_DETERMINISTIC`, or `OK_READ` according to executed classes.

### `nereid-agent-mission-gate/v1` rules

Evaluates one direct capability call or Mission step with shared rules:

- Request must be an object with valid correlation switch types,
  non-empty `catalog_version`, `device_id`, and `capability`,
  `mission/v1` when Mission fields are present, and well-typed optional
  metadata.
- Catalog lookup: only supported catalog coordinates are accepted;
  unknown capability denies; `risk: "safety"` or `emergency_stop`
  denies.
- Stop-class rule (`locomotion.stop`, catalog risk `stop`): if `risk`
  is present it must be `stop`; if `tool` is present it must be
  `invoke_device`; params are validated; any provided `canonical_hash`
  must be lowercase 64-hex; device capability declaration, hash match,
  readiness, and confirmation token are not required. Result:
  `allow` / `OK_STOP_DETERMINISTIC`.
- Read capabilities require matching catalog risk and
  `query_device` tool, valid params, declared device capability,
  `online`/`ready` not false, and return `allow` / `OK_READ`.
- Write/media/maintenance capabilities require matching risk and
  `invoke_device`, valid params, declared device capability,
  `online`/`ready` not false, battery threshold if both
  `battery_pct` and `min_battery_pct` are present, valid
  `canonical_hash` (lowercase 64-hex), and matching
  `expected_canonical_hash` when supplied.
- Mission-envelope writes require non-empty `mission_id` and
  `grant_id` (otherwise malformed or `DENY_GRANT_REQUIRED`) and allow
  with `OK_WRITE_CONFIRMED`.
- Interactive writes allow with `OK_WRITE_CONFIRMED` only when
  `(confirmed == true && confirm_token_present == true)` or a non-empty
  `grant_id` is present; otherwise `confirm_required` /
  `CONFIRM_REQUIRED_WRITE`.
- All malformed, mistyped, unknown, unsupported, or safety inputs
  fail closed to `deny`.

### Canonical hash policy and vectors

- Hash format is lowercase 64-hex SHA-256 (`^[0-9a-f]{64}$`).
- If `expected_canonical_hash` is supplied, it must be valid format and
  strictly equal `canonical_hash`; mismatch or malformed is
  `DENY_BAD_HASH`.
- JDM cannot recompute SHA-256. Canonicalization, hash generation, and
  recomputation remain with NereidPilot (Plan) and NereidAgent
  (Mission/edge) using the shared `00-contract.md` §5 canonical form.
  Sage validates presence/format and expected-hash binding only.
- The immutable vector mirror is
  [`internal/engine/testdata/vectors/canonical-hash.json`](../internal/engine/testdata/vectors/canonical-hash.json),
  copied verbatim from
  `NereidPilot/contracts/capabilities/vectors/canonical-hash.json`.
  `TestCanonicalHashVectorMirror` verifies every vector's SHA-256 and
  byte parity with the sibling checkout when present, and checks that
  gate fixtures use those mirrored hashes. Do not alter published
  expected values unilaterally.
- `internal/engine/testdata/vectors/gate-cases.json` (vector version
  `sage-gate-cases/v1`) holds the policy fixtures. Tests compile the
  canonical packages with the real Zen compiler/registry, not a rule
  reimplementation, and assert exact `result`, `reason_codes`,
  `trace_ref`, and `decision_ref`; existing legacy `plan-gate` and
  `step-gate` golden fixtures remain unchanged.

## 4. Provisioning

Decisions live in PostgreSQL and are not auto-seeded on startup.
Artifacts:

| Artifact | Purpose |
|---|---|
| [`decisions/nereid-pilot-plan-gate.json`](../decisions/nereid-pilot-plan-gate.json) | Canonical cloud JDM package. |
| [`decisions/nereid-agent-mission-gate.json`](../decisions/nereid-agent-mission-gate.json) | Canonical edge JDM package. |
| [`decisions/gate-input-v1.schema.json`](../decisions/gate-input-v1.schema.json) | Normalized input schema/version documentation. |
| [`deploy/scripts/provision-decisions.sh`](../deploy/scripts/provision-decisions.sh) | Repeatable management-API provisioner using placeholders only. |
| [`deploy/provision/nereidsage-cloud-backup.json`](../deploy/provision/nereidsage-cloud-backup.json) | Cloud backup document containing `nereid-pilot-plan-gate` v1 active. |
| [`deploy/provision/nereidsage-edge-backup.json`](../deploy/provision/nereidsage-edge-backup.json) | Edge backup document containing `nereid-agent-mission-gate` v1 active. |

### Provisioning script

Never store real hosts or tokens in tracked files; supply placeholders
at runtime.

```sh
# Cloud (CNPG-backed standalone instance)
SAGE_BASE_URL="http://<sage-host>:59752" \
SAGE_TOKEN="<NEREIDSAGE_API_TOKEN>" \
  ./deploy/scripts/provision-decisions.sh cloud

# Edge (single PostgreSQL, EdgeX/default mode)
SAGE_BASE_URL="http://<sage-host>:59752" \
SAGE_TOKEN="<NEREIDSAGE_API_TOKEN>" \
  ./deploy/scripts/provision-decisions.sh edge
```

The script reads the current decision set via `GET /api/v1/sage/backup`,
creates the decision via `POST /api/v1/sage/decisions` with
`X-Decision-ID` only when absent, activates the canonical stored
version via `POST /api/v1/sage/decisions/{id}/activate`, and verifies
via `GET /api/v1/sage/decisions/{id}` that the active version matches
the canonical package. If the id already exists with different JDM it
aborts fail-closed instead of adding a new version.

### Backup restore path

```sh
# Cloud instance (whole-set replace of decisions only)
curl -fsS -X POST \
  -H "Authorization: Bearer <NEREIDSAGE_API_TOKEN>" \
  -H "Content-Type: application/json" \
  --data-binary @deploy/provision/nereidsage-cloud-backup.json \
  "http://<sage-host>:59752/api/v1/sage/backup/restore?confirm=true"

# Edge instance (whole-set replace of decisions only)
curl -fsS -X POST \
  -H "Authorization: Bearer <NEREIDSAGE_API_TOKEN>" \
  -H "Content-Type: application/json" \
  --data-binary @deploy/provision/nereidsage-edge-backup.json \
  "http://<sage-host>:59752/api/v1/sage/backup/restore?confirm=true"
```

Restore is a **whole-set replace** and requires `?confirm=true`; it
replaces the current decision set (audit log excluded) and rebuilds the
compiled registry. Use the role backup on the matching role instance
so cloud-only and edge-only definitions do not overwrite each other.
The existing `deploy/scripts/sync-cloud-to-edge.sh` remains available
when an operator explicitly wants a whole-set copy from cloud to edge;
it validates `EXPECTED` ids and minimum versions and does not filter
individual decisions out of the backup.

### Activation order and configuration

1. Cloud: provision/restore `nereid-pilot-plan-gate`, activate version
   `1`, verify package reference `nereid-pilot-plan-gate/v1`.
2. Edge: provision/restore `nereid-agent-mission-gate`, activate
   version `1`, verify package reference `nereid-agent-mission-gate/v1`.
3. Point consumers at the provisioned ids and tokens.

Required environment variables:

| Component | Variables |
|---|---|
| NereidSage cloud (standalone) | `NEREIDSAGE_STANDALONE=true`, `NEREIDSAGE_DATABASE_URL`, `NEREIDSAGE_API_TOKEN` (required by compose), optional `NEREIDSAGE_LISTEN` (default `:59752`). |
| NereidSage edge | `NEREIDSAGE_DATABASE_URL`, `NEREIDSAGE_API_TOKEN` (set in deployment; unset disables auth and is local-dev only). |
| Provisioning script | `SAGE_BASE_URL`, `SAGE_TOKEN` (the target instance's `NEREIDSAGE_API_TOKEN`). |
| NereidPilot | `SAGE_BASE_URL` (cloud base URL), `SAGE_DECISION_ID=nereid-pilot-plan-gate`. Unset falls back to deterministic `FakeSageClient` for dev/tests only. |
| NereidAgent | `NEREIDAGENT_SAGE_URL` (edge base URL), `NEREIDAGENT_SAGE_DECISION_ID=nereid-agent-mission-gate`, optional `NEREIDAGENT_SAGE_TOKEN` (matches edge `NEREIDSAGE_API_TOKEN`). Unset fails closed for ordinary writes. |

## 5. Wiring and availability semantics

- Pilot posts to
  `POST {SAGE_BASE_URL}/api/v1/sage/decisions/{SAGE_DECISION_ID}/evaluate`
  with `{"input": <normalized Plan or Mission input>, "dry_run": false, "trace": true}`
  and reads `output.result`, `output.trace_ref`, plus top-level `id`
  and `version`.
- Agent posts to
  `POST {NEREIDAGENT_SAGE_URL}/api/v1/sage/decisions/{NEREIDAGENT_SAGE_DECISION_ID}/evaluate`
  with `{"input": <normalized capability/Mission step input>, "dry_run": false, "trace": false}`.
  Its current input builder still lacks several normalized fields; see
  [`docs/agentic-foundation-v0.0.1-handoff.md`](agentic-foundation-v0.0.1-handoff.md).
- Auth: optional Bearer middleware on both instances using
  `Authorization: Bearer <NEREIDSAGE_API_TOKEN>`; when the token is
  unset local-dev auth is disabled (existing behavior), `/healthz` is
  always unauthenticated.

Availability boundary (must remain distinct from the Sage stop rule):

- When Sage is unreachable, times out, or returns no valid verdict,
  NereidAgent treats ordinary capability writes and Mission steps as
  **fail closed** (blocked), regardless of cloud approval.
- NereidAgent's deterministic local route permits a soft/protective
  stop when Sage is unavailable or unconfigured, and audits that
  permit-on-unavailable path locally.
- If an evaluation actually reaches Sage, the explicit stop-class rule
  in `nereid-agent-mission-gate/v1` allows a well-formed stop without
  token/hash/declarations (`OK_STOP_DETERMINISTIC`). An explicit Sage
  `deny` still blocks the soft stop in the Agent route.
- Real emergency stop / safety interlocks stay deterministic and
  outside Sage and the model; `risk: "safety"` and `emergency_stop`
  are always denied on Plan/Mission/tool paths.

## 6. Status / still to be authored

Landed in this change:

- [x] Versioned canonical JDM packages for cloud Plan/Mission gate and
  edge Mission/capability gate, including deterministic stop rule and
  safety denials.
- [x] Normalized input schema/versioning (`sage.gate-input/v1`) and
  reason code dictionary plus mirrored canonical-hash vectors; tested
  through real Zen compiler/registry and HTTP handler.
- [x] Provisioning script, role backup artifacts, and dual-instance
  documentation updates.
- [x] HTTP contract/auth/dry-run tests and backup-restore artifact
  tests; legacy `plan-gate`/`step-gate` fixtures remain green.

Still open / deployment work:

- [ ] NereidAgent input migration to send normalized fields
  (`mode`, `tool`, catalog/media coordinate, `device_capabilities`,
  confirmation/grant fields, Mission fields) and remove/adapt the
  legacy raw-command Sage input; current edge gate fails closed on the
  old shape.
- [ ] Operators provision `nereid-pilot-plan-gate` v1 on cloud and
  `nereid-agent-mission-gate` v1 on edge; code alone does not activate
  JDM packages and release is blocked until provisioned.
- [ ] `?version=` pinned evaluation on the REST API (see §3).
- [ ] Joint smoke: Pilot -> cloud `nereid-pilot-plan-gate` -> Link ->
  Agent -> edge `nereid-agent-mission-gate`, with audit parity on one
  plan/mission id.
- [ ] Confirm legacy decision retirement/migration plan per
  deployment (mapping is documented above; no silent rename).
