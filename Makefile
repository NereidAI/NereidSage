# Copyright (C) 2026 NereidAI
# SPDX-License-Identifier: Apache-2.0

# Optional local build acceleration (treaty §19.3): copy local.mk.example
# to local.mk (git-ignored). A missing file means a pristine build.
-include local.mk

.PHONY: build test unittest lint clean image docker docker-multiarch helm-dep helm-lint helm-template helm-package install uninstall verify dev-up dev-down dev-logs dev-rebuild

# No VERSION file: the git tag is the single version source (treaty §19).
# An exact v* tag checkout uses its bare SemVer; any other checkout
# builds the rolling dev channel 0.0.0-dev. CI may inject VERSION.
VERSION ?= $(shell ref=$$(git describe --tags --exact-match 2>/dev/null) && echo "$${ref#v}" || echo 0.0.0-dev)
TAG ?= $(VERSION)
GIT_SHA ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
REGISTRY ?= ghcr.io/nereidai
IMAGE_NAME ?= nereidsage
DOCKER_IMAGE ?= $(REGISTRY)/$(IMAGE_NAME)
# glibc bases only: the Zen Go binding ships linux/amd64 and linux/arm64
# libzen_ffi.a and excludes musl (docs/design.md §8).
BASE ?= golang:1.27.3-bookworm
RUNTIME_BASE ?= debian:bookworm-slim
PLATFORMS ?= linux/amd64,linux/arm64
RELEASE ?= nereidsage
NAMESPACE ?= nereidsage
CHART_DIR ?= deploy/helm/nereidsage
# Operator-supplied site values, e.g. VALUES="-f site-values.yaml".
VALUES ?=
COMPOSE_FILE ?= deploy/compose/docker-compose.yaml

# CGO is required by the Zen binding; cross-arch builds go through
# Docker Buildx, not GOARCH cross-compilation.
DOCKER_BUILD_ARGS = \
	--build-arg VERSION=$(VERSION) \
	--build-arg GIT_SHA=$(GIT_SHA) \
	--build-arg BUILD_DATE=$(BUILD_DATE) \
	--build-arg BASE=$(BASE) \
	--build-arg RUNTIME_BASE=$(RUNTIME_BASE)

build:
	CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o nereid-sage ./cmd/nereid-sage

unittest:
	go test ./...

lint:
	@which golangci-lint >/dev/null || echo "WARNING: golangci-lint not installed; skipping"
	@if which golangci-lint >/dev/null; then golangci-lint run --config .golangci.yml; fi

test: unittest lint
	go vet ./...
	@test -z "$$(gofmt -l $$(find . -type f -name '*.go' | grep -v '/vendor/'))" || (echo "gofmt needed" && exit 1)

image docker:
	docker buildx build $(DOCKER_BUILD_ARGS) -t $(DOCKER_IMAGE):$(TAG) .

docker-multiarch:
	docker buildx build $(DOCKER_BUILD_ARGS) --platform $(PLATFORMS) -t $(DOCKER_IMAGE):$(TAG) .

helm-dep:
	helm dependency update $(CHART_DIR)

helm-lint: helm-dep
	helm lint $(CHART_DIR) $(VALUES)

helm-template: helm-dep
	helm template $(RELEASE) $(CHART_DIR) --namespace $(NAMESPACE) $(VALUES)

helm-package: helm-dep
	helm package $(CHART_DIR) --version $(VERSION) --app-version $(VERSION) -d dist/charts

install: helm-dep
	helm upgrade --install $(RELEASE) $(CHART_DIR) --namespace $(NAMESPACE) --create-namespace $(VALUES)

uninstall:
	helm uninstall $(RELEASE) --namespace $(NAMESPACE)

verify: test helm-lint helm-template

dev-up:
	docker compose -f $(COMPOSE_FILE) up -d --build

dev-down:
	docker compose -f $(COMPOSE_FILE) down

dev-logs:
	docker compose -f $(COMPOSE_FILE) logs -f

dev-rebuild:
	docker compose -f $(COMPOSE_FILE) up -d --build --force-recreate

clean:
	rm -f nereid-sage
	rm -rf dist
