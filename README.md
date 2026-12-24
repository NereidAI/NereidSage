<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# NereidSage

> **Status: Phase 0 skeleton implemented** — EdgeX 4.0.2 App Service,
> Zen Engine (zen-go v0.20.0) behind a `DecisionEngine` interface,
> management REST plane on embedded SQLite, amd64/arm64 images.
> Read [`docs/design.md`](docs/design.md) and [`AGENTS.md`](AGENTS.md)
> first.

NereidSage is an EdgeX 4.0 **Go App Service** that embeds the
[Zen Engine](https://github.com/gorules/zen) (GoRules, Rust core, JSON
Decision Model) as its decision engine. It gives EdgeX deployments a
manageable, auditable rule layer that replaces the role of eKuiper for
single-event decisions, and it provides decision support to AI agents —
most directly to [NereidAgent](../NereidAgent), which drives MCP tools.

In one sentence:

> **NereidSage — deterministic rule decisions on EdgeX, with auditable
> decision support for AI agents.**

## What it is / is not

| In scope | Out of scope |
|---|---|
| EdgeX App Service (Go, `app-functions-sdk-go`) evaluating Zen JDM decisions on EdgeX events | Stream processing, windows, aggregations, SQL — Zen is a decision engine, not eKuiper (see design §2) |
| Rule management inside EdgeX: REST CRUD, versioning, validation, hot reload, test/dry-run, audit | A generic EdgeX plugin registry — EdgeX has none; management lives in this service |
| Actions on a decision result: publish events, device commands, HTTP, agent invocation | Business logic in `NereidEdge` / `NereidAgent` — those stay separate products |
| MCP server exposing decisions as tools, so agents can query rules | LLM safety decisions — emergency stop and safety interlocks stay deterministic, outside the model |

## Where to start

1. [`AGENTS.md`](AGENTS.md) — repo rules and boundaries (read first).
2. [`docs/design.md`](docs/design.md) — the full design and phase plan.

## License

Apache License, Version 2.0. See [`LICENSE`](LICENSE) and
[`NOTICE`](NOTICE) for the license and attribution notices.

## Acknowledgments

NereidSage builds on two core open-source foundations, without which
this product would not exist:

- **[Zen Engine](https://github.com/gorules/zen)** by
  [GoRules](https://github.com/gorules) — the Rust-core JSON Decision
  Model (JDM) decision engine, embedded here through the
  `github.com/gorules/zen-go` Go binding (v0.20.0). Zen provides the
  decision tables, switches, expressions, functions and sub-decisions
  that NereidSage evaluates; the engine sits behind the
  `DecisionEngine` interface so it stays replaceable.
- **[EdgeX Foundry](https://www.edgexfoundry.org/)** — the
  vendor-neutral, open-source edge IoT framework hosted by the Linux
  Foundation. NereidSage is an EdgeX 4.0 Application Service built on
  `app-functions-sdk-go` and the `go-mod-*` support libraries; the
  EdgeX source code is available at
  [github.com/edgexfoundry](https://github.com/edgexfoundry).

NereidSage is an independent work, not part of, or endorsed by, Zen
Engine, GoRules, EdgeX Foundry, or the Linux Foundation. See
[`NOTICE`](NOTICE) for the full attribution text.
