<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# Contributing to NereidSage

NereidSage is an EdgeX 4.0 Go App Service (`nereid-sage`) that embeds the
Zen Engine to evaluate JDM decisions on EdgeX events. This guide covers
the local toolchain, the commit rules, and the repository conventions.

## Development setup

- Go 1.27.3 (`GOTOOLCHAIN=auto`), CGO enabled: the Zen Go binding
  links a prebuilt `libzen_ffi.a` (glibc, linux/amd64 and linux/arm64).
  A C compiler is required.
- `go mod download` first; then `make test`.

## Build and test commands

```bash
# Aggregate local gate: gofmt, vet, lint, tests.
make test

# Individual gates.
make build         # CGO_ENABLED=1 go build ./...
make unittest      # go test ./...
make lint          # golangci-lint (if installed)
```

Container images are built locally only. Make never performs a docker
login or a push; GHCR publication is owned exclusively by the GitHub
Actions release workflows.

## Developer Certificate of Origin

Every contribution must be signed under the Developer Certificate of
Origin. Create commits with `git commit -s`, which adds a
`Signed-off-by` trailer using your configured git identity:

```bash
git -c user.name='Your Name' -c user.email='you@example.com' commit -s
```

The `Signed-off-by` trailer must match the commit author exactly. The
`DCO` GitHub Actions workflow (`.github/workflows/dco.yml`) checks every
non-merge commit in a pull request and fails the build when a matching
trailer is missing.

## SPDX license headers

Every hand-written source file starts with an SPDX header using the
comment form of its language:

- Go files use the `//` comment form with
  `// Copyright (C) 2026 NereidAI` and
  `// SPDX-License-Identifier: Apache-2.0`.
- Shell, YAML, workflows, the Makefile, and dotfiles use the `#`
  comment form with `Copyright (C) 2026 NereidAI` and
  `SPDX-License-Identifier: Apache-2.0`.
- Markdown files use an HTML comment on the first line:
  `<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->`.
- Shell scripts place the header immediately after the shebang line.

Exceptions that intentionally carry no header: the `LICENSE` and
`NOTICE` legal texts, JSON files, and other generated lock files.

## Language rules

- All code comments, committed documentation, commit messages, API
  response messages, and log messages are written in English.

## Boundaries

- This is a separate EdgeX App Service (`nereid-sage`), not a feature
  of `NereidAgent`, `NereidEdge`, `NereidInference` or `NereidLink`.
  Sibling repositories are read-only.
- Zen sits behind the `DecisionEngine` interface; no JDM/decision
  logic leaks into EdgeX plumbing, and no EdgeX type appears in the
  engine adapter.
- Single-event decisions only: no windows, aggregations, or stateful
  streams. Safety decisions are deterministic and never routed through
  an LLM or through Zen alone without a deterministic interlock.

## Pull request checklist

- [ ] `make test` passes locally.
- [ ] Every commit carries a matching `Signed-off-by` trailer.
- [ ] New source files carry the SPDX header in the correct comment form.
- [ ] Comments, docs, and user-facing strings are English-only.
- [ ] No secrets, credentials, internal hostnames, or private network
      addresses are committed; `.env.example` contains placeholders only.
