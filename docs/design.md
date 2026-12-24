<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# NereidSage Design

Design for an EdgeX 4.0 Go App Service embedding the Zen Engine
(GoRules, Rust core, JSON Decision Model — JDM), replacing eKuiper's
role for single-event decisions and providing decision support to AI
agents (notably NereidAgent). Status: **Phase 0 skeleton
implemented** (EdgeX 4.0.2, zen-go v0.20.0, SQLite persistence);
Phases 1–4 follow this plan.

## 1. Goals

1. **Rule engine on EdgeX.** Evaluate Zen JDM decisions on EdgeX
   events, deterministically, in microseconds, with a trace for every
   evaluation.
2. **Manageable inside EdgeX.** Create, read, update, delete, disable
   and version decisions without restarting the service; validate
   before activation; dry-run before publish.
3. **Decision support for agents.** Expose decisions as MCP tools
   (`evaluate_decision`, `list_decisions`, `get_decision`) so an agent
   can ask "what does the rule say?" instead of guessing, and let
   rules trigger agent work deterministically.
4. **Auditable.** Every evaluation records decision id, version,
   input hash, output, duration and trace. No silent rule changes.

## 2. Scope honesty — what Zen is and is not

Zen Engine (2.0) is a business-rules decision engine: decision
tables, switches, expressions, functions, sub-decisions and policy
documents, compiled once and evaluated repeatedly. It is **not** a
stream processor: no windows, aggregations, joins or stateful
streams. eKuiper covers those; NereidSage covers single-event
decisions. Rules needing pre-aggregation get aggregated upstream
(e.g. a device service or a prior Sage rule) and arrive as plain
events. This boundary is a feature, not a gap to paper over: Sage
must not grow a stream engine.

## 3. Architecture

```
EdgeX event ──▶ NereidSage (App Service, Go)
                   │  subscribe / pipeline
                   │  trigger binding: event type → decision id
                   ▼
               DecisionEngine (interface)
                   │  CreateDecision(jdm) / Evaluate(input) / Batch
                   ▼
               Zen Engine (Go binding, Rust core)
                   │
                   ▼
               Actions: publish event · device command · HTTP · agent invoke
                   │
                   └─ MCP server: evaluate / list / get (read-only tools)
```

- Service name: `nereid-sage` (EdgeX service key). One process,
  one EdgeX subscription, in-memory compiled decisions.
- Engine adapter: a single package wrapping the Zen Go binding
  (`github.com/gorules/zen-go`, exact version pinned in `go.mod` at
  implementation time — verify API surface there, do not assume).
  The adapter owns JDM validation and pre-compilation; everything
  else depends only on the `DecisionEngine` interface.
- Concurrency: decisions are pre-compiled at load and evaluated
  repeat-safely. Management writes build a new immutable snapshot
  and swap it atomically; in-flight evaluations keep the old
  snapshot. No lock around evaluation.
- No CGo assumption: verify the binding's runtime requirements at
  the first build (see AGENTS.md); the musl exclusion in Zen's
  support matrix is a known constraint, not a surprise.

## 4. Management plane (the "inside EdgeX" CRUD)

EdgeX has no generic plugin registry, so management is a first-class
REST API on the service itself (custom routes, `AddCustomRoute`
pattern, same as NereidAgent's `/api/v3/agent/run`):

| Route | Purpose |
|---|---|
| `POST /api/v1/sage/decisions` | Create a decision (JDM JSON + metadata) |
| `PUT /api/v1/sage/decisions/{id}` | Replace a decision (new version) |
| `GET /api/v1/sage/decisions` / `/{id}` | List / get (empty arrays emit `[]`, never `null`) |
| `DELETE /api/v1/sage/decisions/{id}` | Delete (soft-delete: status `disabled`, keeps audit) |
| `POST /api/v1/sage/decisions/{id}/activate` / `deactivate` | Publish / retract a version |
| `POST /api/v1/sage/decisions/{id}/evaluate` | Evaluate an input (dry-run when `dry_run=true`) |
| `GET /api/v1/sage/evaluations` | Audit log query |

Rules:

- Validation is server-side: malformed JDM is rejected with a
  structured error envelope; activation requires a successful
  compile + a smoke evaluation.
- Every mutation is versioned; the active version is a pointer, not
  a mutation of the decision body. Rollback = re-activate an older
  version.
- Operator auth: bearer token from env/secret store at runtime;
  never hardcoded, never committed. (EdgeX secret-store wiring is a
  Phase 2 item, see §7.)
- Persistence: **embedded SQLite** (pure-Go `modernc.org/sqlite`,
  `CGO_ENABLED=0`), numbered migrations with paired up/down, never
  auto-mutated at startup. Decisions stored as JSON blobs plus
  metadata columns; evaluations append-only. Export/import of the
  whole decision set as JSON files is the backup path.

## 5. Triggering and actions

A *binding* maps an EdgeX event (device profile / event type) to a
decision. On match, the service evaluates the decision with the
event payload as input and runs the decision's declared actions:

- **publish event** — write a new EdgeX event (the normal data path).
- **device command** — issue a command via core-command.
- **HTTP** — call a configured endpoint (agent run, webhook).
- **agent invoke** — call NereidAgent's HTTP run endpoint.

Actions are declared in the decision definition, not in code. A
decision with no actions is a pure query (used by the MCP tools).

Safety rule: actions that write physical state require a
confirmation token in the binding, mirroring NereidAgent's
`write` confirmation. Emergency stop and safety interlocks are
deterministic and never go through an LLM; Zen may trigger them
only via a pre-configured deterministic binding.

## 6. Agent integration (both directions, phased)

1. **Rules → Agent (Phase 2).** A decision hit invokes
   NereidAgent over HTTP. The agent is a downstream consumer; Sage
   does not own model endpoints, prompts or tool definitions.
2. **Agent → rules (Phase 3).** Sage exposes an MCP server with
   read-only tools (`evaluate_decision`, `list_decisions`,
   `get_decision`). NereidAgent (the MCP client) calls these when a
   user asks about a rule. Tools are read-only; mutations stay on
   the REST management plane.
3. **No coupling to model internals.** Sage never imports
   NereidAgent code; the contract is HTTP/MCP only, versioned in
   this doc.

## 7. Phases

| Phase | Deliverable | Exit check |
|---|---|---|
| 0 | Skeleton: App Service boot, subscription, `DecisionEngine` adapter, one golden JDM fixture end-to-end | Event in → decision out, on a real EdgeX 4.0 |
| 1 | Management REST + SQLite persistence + hot reload + audit | CRUD a decision live; restart restores state; bad JDM rejected |
| 2 | Bindings + actions (publish/command/HTTP) + agent invoke | A rule hit fires a command and an agent run, with audit |
| 3 | MCP server (read-only tools) + contract tests | NereidAgent evaluates a decision via MCP |
| 4 | Hardening: auth, tracing, metrics, Helm chart | Helm lint + template; air-gapped install rehearsal |

Helm chart is Phase 4, not Phase 0: the first cut is binary +
`docker-compose` for local verification, matching the other
products' dev path. Production deployment follows the suite's
k3s/Helm pattern once the chart lands.

## 8. Resolved findings (2026-12-24)

1. **Zen Go binding: `github.com/gorules/zen-go` v0.20.0** (latest on
   the Go module proxy; the zen monorepo's `go-v2.1.8` tag is not a
   zen-go release). API verified against the module: `NewEngine`,
   `CreateDecision([]byte)`, `GetDecision`, `EvaluateWithOpts` with
   `EvaluationOptions{Trace, MaxDepth}`; `EvaluationResponse.Result`
   is `json.RawMessage`. The binding is **CGO**: it links prebuilt
   `libzen_ffi.a` for linux/amd64 and linux/arm64 only, so the binary
   is built with `CGO_ENABLED=1` and the Docker bases are glibc
   (`golang:1.27.3-bookworm` → `debian:bookworm-slim`). No musl.
   Cross-arch builds go through Docker Buildx, not `GOARCH`
   cross-compilation.
2. **EdgeX pin: 4.0.2**, confirmed by the user on 2026-12-24.
   `app-functions-sdk-go/v4 v4.0.2` is the matching SDK.
3. **Persistence: embedded SQLite via `modernc.org/sqlite`** (pure
   Go; the store adds no second native dependency). Numbered,
   paired up/down migrations in `internal/store`, run explicitly
   from `OpenSQLite`, never at import time. The binary's
   `CGO_ENABLED=0` aspiration is superseded by the Zen binding.
4. **Auth: bearer token** (`NEREIDSAGE_API_TOKEN`) on the REST
   plane for now; EdgeX secret-store wiring remains a Phase 2/4
   item. MCP server auth is decided with Phase 3.
5. **Trigger bindings: separate binding store** (Phase 2). The
   Phase 0 pipeline is a pass-through stub; bindings are not yet
   part of the decision definition.

## 9. Non-goals

- Stream processing, windows, aggregations, SQL (see §2).
- A web UI / JDM editor (the Zen editor is a separate product;
  Sage ships the API, not the canvas).
- Absorbing NereidAgent, NereidEdge or NereidLink logic.
- Any call-home or mandatory internet dependency (treaty §10).
