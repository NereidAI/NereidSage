<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# NereidSage pitfalls

This file records recurring operational and integration traps with their
symptoms, root causes, permanent rules, and the fix that closed them. Add a
new numbered entry in the same change that fixes a recurring issue; do not
keep these lessons only in chat history.

## P-001: PostgreSQL storage cutover must update every deployment artifact

**Date:** 2026-12-30

**Symptom**

After the store implementation moved to PostgreSQL, the cloud deployment
CrashLooped with:

```text
open store: migrate: failed to connect to `user=sage database=sage`:
127.0.0.1:5432: connect: connection refused
```

The edge Docker Compose artifact also still described the old SQLite volume
and database path instead of a PostgreSQL sidecar.

**Root cause**

The runtime code and default DSN changed before all deployment artifacts
were updated in the same coherent change. Unit and handler tests do not
render Helm manifests or start the Compose stack, so they could not detect
that the scheduled workload had no PostgreSQL endpoint.

**Permanent rule**

Any storage, migration, DSN, or required environment change is a cross-cutting
change. In the same pull request, update all applicable artifacts:

- `deploy/helm/nereidsage-cloud/` for cloud CNPG;
- `deploy/helm/nereidsage/` and `deploy/compose/docker-compose.yaml` for the
  edge single-instance PostgreSQL deployment;
- standalone Compose when its contract changes;
- `docs/sage-dual-instance.md`, backup/restore and provisioning instructions;
- CI or local verification commands that render manifests and exercise a live
  `/healthz` plus one decision evaluation.

Before merge, run the relevant render/config checks:

```sh
helm template nereidsage-cloud deploy/helm/nereidsage-cloud >/dev/null
helm template nereidsage-edge deploy/helm/nereidsage >/dev/null
docker compose -f deploy/compose/docker-compose.yaml config >/dev/null
```

After rollout, verify the database is reachable, migrations are applied, the
expected decisions are active, and one evaluate request succeeds.

**Fix**

- Cloud: PR #15 added the CNPG cluster, authenticated DSN Secret wiring, and
  a database-ready init container.
- Edge: PR #16 added the `postgres:16-alpine` sidecar, RWO volume, health
  check, and the PostgreSQL DSN in Helm and Compose.

## P-002: backup restore validates every historical version atomically

**Date:** 2026-12-30

**Symptom**

Restoring a full SQLite-era backup into a fresh PostgreSQL instance failed
atomically with HTTP 400:

```json
{"error":{"message":"decision \"plan-gate\" v1 does not compile: compile JDM: Error code: 5","status":400}}
```

No decisions from that backup were imported.

**Root cause**

The backup contains disabled historical versions in addition to the active
versions. Restore compiles and validates the complete document before
committing. An obsolete JDM document that the current Zen compiler rejects
therefore blocks the entire restore, even though the runtime only evaluates
the active pointer.

**Permanent rule**

Keep the full export as the immutable rollback archive. When moving across
storage engines or compiler generations, inspect the top-level `active` map
and restore only the `(id, version)` pairs that are active. Preserve the old
database or container until the filtered restore, decision list, and smoke
evaluations all pass.

A filter can be created with Python:

```python
import json

src = json.load(open("full-backup.json"))
active = {(decision_id, version)
          for decision_id, version in src.get("active", {}).items()}
filtered = dict(src)
filtered["decisions"] = [
    decision for decision in src["decisions"]
    if (decision["id"], decision["version"]) in active
]
json.dump(filtered, open("active-backup.json", "w"))
```

Then restore `active-backup.json` with
`POST /api/v1/sage/backup/restore?confirm=true`.

## P-003: container builds do not inherit the host Go proxy setting

**Date:** 2026-12-30

**Symptom**

`make test` passed on the host, but `docker compose build` failed during
`go mod download` because the builder tried the default public proxy and the
network timed out. The host shell already exported a regional `GOPROXY`.

**Root cause**

Docker builds do not automatically inherit arbitrary shell environment
variables such as `GOPROXY`. The Dockerfile also did not declare a build
argument, so the regional value could not be injected without editing
committed files.

**Permanent rule**

Follow the root treaty §17.2 injection pattern. Declare an empty-default
argument and export it only inside the builder stage:

```dockerfile
ARG GOPROXY=""
ENV GOPROXY=${GOPROXY}
```

Forward it from Compose without committing a regional default:

```yaml
args:
  GOPROXY: ${GOPROXY:-}
```

An empty value must preserve the Go toolchain's pristine upstream behavior.
Regional proxies and other network endpoints belong only in the operator's
shell environment or an untracked local override.

**Verification**

```sh
docker build \
  --build-arg GOPROXY=<go-module-proxy> \
  -t nereidsage:build-check .
```

## P-004: MQTT subscription alone is not an EdgeX decision binding

**Date:** 2026-12-30

**Symptom**

The service logs show a successful EdgeX MessageBus connection and
subscription to `edgex/events/#`, and `/healthz` returns 200, but no
evaluations or actions occur when devices emit events.

**Root cause**

The EdgeX trigger delivers events to the default pipeline, but the pipeline
only acts when a stored, enabled binding matches the event's device, profile,
or source selector. A fresh deployment intentionally has
`{"bindings":[]}`.

**Permanent rule**

The real subscribe → evaluate → action verification requires all of:

1. an enabled binding with a non-empty `match` selector;
2. a decision that compiles and returns the expected `result`;
3. an action, such as `publish`, whose condition matches the decision output;
4. a real EdgeX event from core-data/device services or another authorized
   publisher;
5. evidence in `GET /api/v1/sage/evaluations`,
   `GET /api/v1/sage/action-runs`, and the outbound MessageBus topic.

For a non-destructive smoke test, use a read-only virtual-device event and a
publish action to a temporary topic. Disable or delete the smoke binding after
verification so it does not continue producing actions.
