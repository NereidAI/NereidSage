# AGENTS.md — NereidSage

Read the NereidAI root treaty first (read-only, never edit it from here):

- `../NereidOverview/docs/treaty/AGENTS.treaty.nereidai-root.md`

This file holds only NereidSage-specific rules. The design lives in
[`docs/design.md`](docs/design.md) and is the source of truth for scope;
if a question is not answered there, decide from neighbouring products
(NereidInference for the EdgeX Go service shape, NereidAgent for the MCP
agent shape) and record the decision in the design doc, not in chat only.

## Boundaries (non-negotiable)

- **Independent product.** NereidSage is its own repository, its own
  image (`ghcr.io/nereidai/nereidsage`), its own release tags. It is not
  a feature of `NereidAgent`, `NereidEdge`, `NereidInference` or
  `NereidLink`; sibling repos are read-only (treaty §6).
- **Zen is replaceable.** The engine sits behind a `DecisionEngine`
  interface (create decision / evaluate / batch). Zen Engine is the
  first implementation; no JDM/decision logic may leak into EdgeX
  plumbing, and no EdgeX type may appear in the engine adapter.
- **No safety via LLM.** Emergency stop, obstacle avoidance and
  collision protection are deterministic and outside the model
  (NereidAgent boundary). Sage may *trigger* a deterministic action,
  but must never route a safety decision through an LLM or through
  Zen alone without a deterministic interlock.
- **No stream-processing claims.** Single-event decisions only in v1.
  Windows, aggregations and stateful streams are out of scope; if a
  rule needs them, pre-aggregate upstream and feed a plain event.

## Build baseline (treaty §16)

- Go **1.27.3** in every `go.mod`; `GOTOOLCHAIN=auto`.
- Pure-Go, `CGO_ENABLED=0` static binary **unless** the Zen Go binding
  requires a dynamic runtime — verify this at the first build and
  record the finding in the design doc. Zen's support matrix excludes
  `linux-*-musl` for Go bindings, so do not copy the Alpine runtime
  pattern from NereidInference blindly; pick a glibc base if needed.
- No `VERSION` file; git tags (`v*`, bare SemVer for artifacts) are
  the single version source (treaty §19.5). Makefile builds locally
  only — never pushes (treaty §19.1).
- Air-gapped by design: public image coordinates only; no internal
  registry hostname in tracked files (treaty §18).

## Verification before completion

- `make test` (unit + lint + vet + gofmt), plus `go test ./...`.
- JDM fixtures: one decision per node type (decision table, switch,
  expression, function, sub-decision) with golden outputs.
- Contract tests for the REST API and the MCP tool surface, including
  `[]` (never `null`) for empty arrays (treaty §9).
- Live EdgeX check: subscribe → evaluate → action, on a real EdgeX
  4.0 instance, before calling any phase done. Report the EdgeX
  version used; do not assume 4.0.2.
- No secrets in the repo; operator tokens come from env/secret store
  at runtime (treaty §15 / design §6).

## Handoff

The user will assign implementation to another coding agent. Keep
this repo design-complete and implementation-free until that agent
starts; do not scaffold code, `go.mod`, Dockerfiles or CI here in
advance.
