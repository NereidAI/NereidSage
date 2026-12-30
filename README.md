<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# NereidSage

[![CI](https://github.com/NereidAI/NereidSage/actions/workflows/ci.yml/badge.svg)](https://github.com/NereidAI/NereidSage/actions/workflows/ci.yml)
[![Dev Images](https://github.com/NereidAI/NereidSage/actions/workflows/publish-dev.yml/badge.svg)](https://github.com/NereidAI/NereidSage/actions/workflows/publish-dev.yml)
[![Release](https://github.com/NereidAI/NereidSage/actions/workflows/release.yml/badge.svg)](https://github.com/NereidAI/NereidSage/actions/workflows/release.yml)
[![DCO](https://github.com/NereidAI/NereidSage/actions/workflows/dco.yml/badge.svg)](https://github.com/NereidAI/NereidSage/actions/workflows/dco.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/nereidai/nereidsage)](https://goreportcard.com/report/github.com/nereidai/nereidsage)
[![License](https://img.shields.io/github/license/NereidAI/NereidSage)](LICENSE)
[![Architectures](https://img.shields.io/badge/arch-amd64%20%7C%20arm64-627185?logo=linux&logoColor=white)](https://github.com/NereidAI/NereidSage/actions/workflows/release.yml)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/nereidai/nereidsage.svg)](https://pkg.go.dev/github.com/nereidai/nereidsage)
[![Conventional Commits](https://img.shields.io/badge/Conventional%20Commits-1.0.0-fe519e?logo=conventionalcommits&logoColor=white)](https://www.conventionalcommits.org/)
[![GHCR image](https://img.shields.io/badge/GHCR-image-2496ED?logo=docker&logoColor=white)](https://github.com/NereidAI/NereidSage/pkgs/container/nereidsage)
[![EdgeX Foundry](https://img.shields.io/badge/EdgeX-4.0-blue.svg)](https://www.edgexfoundry.org/)

> **Status: Phases 0–2 implemented; Agentic Foundation v0.0.1 gate
> packages landed** — EdgeX 4.0.2 App Service, Zen Engine (zen-go
> v2.1.2) behind a compiler interface, versioned decision registry with
> activation/rollback, trigger bindings with publish/HTTP/command
> actions, versioned cloud (`nereid-pilot-plan-gate`) / edge
> (`nereid-agent-mission-gate`) gates (legacy `plan-gate`/`step-gate`
> fixtures retained), management REST plane on PostgreSQL (CNPG on
> cloud, single-instance on edge), amd64/arm64 images.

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
| No MCP server in this repo: MCP tools (`evaluate_decision`, `list_decisions`, `get_decision`) live in `NereidAgent` | LLM safety decisions — emergency stop and safety interlocks stay deterministic, outside the model |

## Where to start

1. [`CONTRIBUTING.md`](CONTRIBUTING.md) — build, test, and commit
   conventions.
2. [`docs/sage-dual-instance.md`](docs/sage-dual-instance.md) — cloud
   (`nereid-pilot-plan-gate`, CNPG) + edge
   (`nereid-agent-mission-gate`, single PostgreSQL) operating model,
   normalized input/output contract, and provisioning path.
3. [`docs/agentic-foundation-v0.0.1-handoff.md`](docs/agentic-foundation-v0.0.1-handoff.md)
   — Agent/Pilot API handoff, decision versions, provisioning status,
   canonical-hash parity, and stop availability boundary.
4. [`docs/pitfalls.md`](docs/pitfalls.md) — recurring deployment, restore,
   build-network, and EdgeX binding traps with permanent rules.
5. [`deploy/compose/docker-compose.standalone.yaml`](deploy/compose/docker-compose.standalone.yaml)
   — standalone cloud gate with a PostgreSQL sidecar (set
   `NEREIDSAGE_API_TOKEN` and `NEREIDSAGE_DATABASE_URL` first).

## License

Apache License, Version 2.0. See [`LICENSE`](LICENSE) and
[`NOTICE`](NOTICE) for the license and attribution notices.

## Acknowledgments

NereidSage builds on two core open-source foundations, without which
this product would not exist:

- **[Zen Engine](https://github.com/gorules/zen)** by
  [GoRules](https://github.com/gorules) — the Rust-core JSON Decision
  Model (JDM) decision engine, embedded here through the
  `github.com/gorules/zen-go/v2` Go binding (v2.1.2). Zen provides the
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
