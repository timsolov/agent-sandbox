# Development

## Build and verification

Use Linux with Go 1.27.4 (pinned toolchain; minimum Go version is declared in go.mod).

```bash
make fmt
make vet
make test
make race
make build
./bin/sandboxd --version
```

CI runs static checks, the Go test suite with the race detector, a binary build, verification of third-party notices, and a container REST/gRPC smoke test. For a repeatable dependency change, run `go mod tidy` and `make notices`; review the changed module graph and license text.

The unit/integration suite includes upstream process, PTY, file, path, archive, auth and watcher tests plus standalone TLS/mTLS, tenant URI, token, admission, and process-enumeration coverage. Real cluster-level cross-tenant isolation, container escape protections and storage semantics require deployment-specific tests; a daemon unit test cannot replace those checks.

## Protocol regeneration

Install the [Buf CLI](https://buf.build/docs/cli/installation). Run:

```bash
make generate
cd spec
buf generate --template buf.gen.python.yaml
buf generate --template buf.gen.typescript.yaml
```

Go stubs are checked in. Python and TypeScript stubs are generated into ignored local directories under `generated/`. Preserve original protobuf service names, field numbers and versioned REST routes. Do not break the wire protocol to change an internal Go package path.

## Observability

`--metrics` exposes Prometheus text at the same authenticated REST listener, path `/metrics`. Scrapes must authenticate when bearer auth is configured and present any required client certificate. Metrics use bounded operation, method and status labels rather than customer paths, prompts, command arguments or tokens.

`--otel-tracing` enables OpenTelemetry OTLP/gRPC export, with incoming W3C trace context propagation. Configure the collector and sampling according to OpenTelemetry environment settings; keep export credentials if any scoped to telemetry only. With tracing disabled, no collector is required. REST route names and gRPC method names are recorded; request bodies are not added to spans. The runtime and its logs/metrics remain untrusted.

## Project scope and next steps

The standalone daemon includes native TLS/mTLS, bearer checks, execution admission, bounded unary execution, streaming/PTY, filesystem operations, Linux orphan handling, and optional observability. It intentionally does not replace cluster provisioning or add nested isolation.

Planned or deployment-specific work:
- Optional detached process handles, reattach and resumable output as a versioned protocol extension.
- Hot certificate/token reload and automated rotation integration; today the external control plane rolls the daemon.
- File API rate/size policies and persistent-root lifecycle tests under real Kubernetes, gVisor and Kata.
- A separately authenticated browser/control bridge if required by a product.
- Benchmark memory/CPU/latency with realistic warm-pool workloads and high-concurrency stress tests.
- Automated dependency vulnerability scanning and release image signing/SBOM in a dedicated release workflow.
- Framework-specific compatibility suites for OpenClaw and other agent gateways.

See [security model](security.md) for security boundaries and deployment requirements. Do not assume a security feature is complete merely because one code path has a regression test.
