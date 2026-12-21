BINARY := bin/sandboxd
VERSION ?= dev
SHA ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
MODULE := github.com/timsolov/agent-sandbox

.PHONY: build build-sandboxd test race vet fmt generate notices
build build-sandboxd:
	mkdir -p bin
	CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X $(MODULE)/internal/version.gitVersion=$(VERSION) -X $(MODULE)/internal/version.gitSHA=$(SHA)" -o $(BINARY) ./cmd/sandboxd
test:
	go test -mod=readonly ./...
race:
	go test -mod=readonly -race ./...
vet:
	go vet -mod=readonly ./...
fmt:
	gofmt -w cmd internal pkg spec examples/client
generate:
	go generate ./spec
notices:
	python3 scripts/third-party-notices.py
