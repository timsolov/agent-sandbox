# Derived from kubernetes-sigs/agent-sandbox/packages/sandboxd/Dockerfile.
# Copyright 2026 The Kubernetes Authors.
# SPDX-License-Identifier: Apache-2.0
# Modified for the standalone agent-sandbox distribution.
FROM --platform=$BUILDPLATFORM golang:1.27.4 AS builder
ARG TARGETARCH
ARG GIT_VERSION=unknown
ARG GIT_SHA=unknown
ARG BUILD_DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY pkg/ ./pkg/
COPY spec/ ./spec/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags="-s -w \
        -X github.com/timsolov/agent-sandbox/internal/version.gitVersion=${GIT_VERSION} \
        -X github.com/timsolov/agent-sandbox/internal/version.gitSHA=${GIT_SHA} \
        -X github.com/timsolov/agent-sandbox/internal/version.buildDate=${BUILD_DATE}" \
    -o /sandboxd ./cmd/sandboxd

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates procps \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 1000 sandbox \
    && useradd --uid 1000 --gid 1000 --create-home --shell /bin/bash sandbox \
    && mkdir -p /workspace \
    && chown 1000:1000 /workspace
COPY --from=builder /sandboxd /usr/local/bin/sandboxd
COPY LICENSE NOTICE THIRD_PARTY_NOTICES.txt /usr/local/share/licenses/sandboxd/
ENV HOME=/home/sandbox
WORKDIR /workspace
USER 1000:1000
EXPOSE 8080 9090
ENTRYPOINT ["/usr/local/bin/sandboxd"]
