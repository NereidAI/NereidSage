# Copyright (C) 2026 NereidAI
# SPDX-License-Identifier: Apache-2.0
# glibc bases only: the Zen Go binding ships linux/amd64 and linux/arm64
# libzen_ffi.a and excludes musl. CGO_ENABLED=1 is required by the binding.
ARG BASE=golang:1.27.3-bookworm
ARG RUNTIME_BASE=debian:bookworm-slim

FROM ${BASE} AS builder
ARG VERSION=0.0.0-dev
ARG GIT_SHA=unknown
ARG BUILD_DATE=""
# Empty default preserves the Go toolchain's upstream proxy; regional or
# air-gapped builds inject GOPROXY via the environment or a build argument.
ARG GOPROXY=""
ENV GOPROXY=${GOPROXY}

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" \
    -o /out/nereid-sage ./cmd/nereid-sage

FROM ${RUNTIME_BASE}
ARG VERSION=0.0.0-dev
ARG GIT_SHA=unknown
ARG BUILD_DATE=""

LABEL license='SPDX-License-Identifier: Apache-2.0' \
      copyright='Copyright (c) 2026: NereidAI' \
      org.opencontainers.image.title='nereidsage' \
      org.opencontainers.image.description='EdgeX 4.0 App Service embedding the Zen Engine for deterministic JDM decisions' \
      org.opencontainers.image.vendor='NereidAI' \
      org.opencontainers.image.licenses='Apache-2.0' \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${GIT_SHA}" \
      org.opencontainers.image.created="${BUILD_DATE}" \
      org.opencontainers.image.source='https://github.com/NereidAI/NereidSage' \
      org.opencontainers.image.url='https://github.com/NereidAI/NereidSage' \
      org.opencontainers.image.documentation='https://github.com/NereidAI/NereidSage#readme' \
      org.opencontainers.image.authors='NereidAI (https://github.com/NereidAI)'

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /out/nereid-sage /app/nereid-sage
COPY res /app/res
RUN mkdir -p /app/data && chown 1000:1000 /app/data
USER 1000
EXPOSE 59752
ENTRYPOINT ["/app/nereid-sage"]
