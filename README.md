# Agent Sandbox

**A lightweight execution daemon for pre-provisioned, isolated user environments.**

[![CI](https://github.com/timsolov/agent-sandbox/actions/workflows/ci.yml/badge.svg)](https://github.com/timsolov/agent-sandbox/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

Run shell commands, manage interactive processes, and read or write files inside an existing Linux environment using gRPC and HTTP. No nested Docker. No Kubernetes CRDs. No additional orchestration layer.

> Agent Sandbox is an independent distribution of the `sandboxd` runtime daemon from [Kubernetes SIGs Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox). The original project and its contributors deserve full credit for the runtime protocol and execution engine. This repository focuses exclusively on the standalone execution layer.

## Why this project exists

The idea for this standalone distribution came from a practical requirement in our team's Kubernetes platform. We needed a dedicated, isolated pod for each user so their commands, applications, and tool calls could run in a separate environment.

Our existing control plane already managed provisioning, warm pools, runtime allocation, and lifecycle. Introducing another sandbox orchestrator would have duplicated that work. We did not want Docker inside a pod, another container to spin up for every tool call, or unnecessary infrastructure overhead.

What we needed was a small, long-running execution service inside each user runtime: provision the pod once, then send it commands and file operations over an authenticated API. This project extracts that runtime from the upstream Kubernetes Agent Sandbox and develops it as an independent Go service.

## Architecture

```mermaid
flowchart LR
    CP["Existing control plane<br/>Provisioning · warm pools · lifecycle"]
    G["Trusted agent gateway<br/>Orchestration and tools"]
    CP --> G
    CP --> R
    G -->|"gRPC · processes"| R
    G -->|"HTTPS · files"| R
    subgraph Pod["Dedicated user runtime pod"]
        R["sandboxd"]
        R --> P["Linux processes<br/>Shell · Python · Node.js"]
        R --> V["User workspace<br/>Persistent volume"]
    end
```

The daemon starts once in the execution container. Every command uses its local filesystem and installed tools. The external control plane remains responsible for allocation, isolation, credentials, lifecycle, and assigning exactly one tenant to a runtime.

| Capability | Interface |
|---|---|
| Synchronous commands with time and output limits | gRPC `ExecuteWithLimits` |
| Streaming, interactive PTY, stdin, signals, terminal resizing | gRPC `ProcessService` |
| File reads, writes, listings, archives, copy, move, delete | HTTP REST |
| Filesystem event subscriptions | gRPC `FileWatcherService` |
| Authentication | TLS, optional mTLS with exact URI SAN, per-runtime bearer tokens |
| Execution admission | Bounded concurrent execution RPCs |
| Observability | Optional Prometheus metrics and OTLP/gRPC traces |
| Lifecycle | Graceful shutdown, process-group cleanup, Linux orphan reaping |

The Kubernetes controller, SDK provisioning layer, router and resource definitions are **not** required. Browser automation can run as an application in the same runtime; see [agent integration](docs/integration.md).

## Quick start

Requirements: Linux, Go 1.26 or newer (the module pins Go 1.27.4), and optionally [grpcurl](https://github.com/fullstorydev/grpcurl). For local development:

```bash
git clone https://github.com/timsolov/agent-sandbox.git
cd agent-sandbox
make build
mkdir -p /tmp/sandbox-workspace
./bin/sandboxd --root-dir=/tmp/sandbox-workspace
```

The default listeners are loopback-only: HTTP on `127.0.0.1:8080` and gRPC on `127.0.0.1:9090`.

In a second terminal:

```bash
# Write a file into the existing runtime.
curl -fsS -X PUT --data-binary 'Hello from the runtime!' \
  http://127.0.0.1:8080/v1/files/hello.txt

# Execute a command inside exactly the same environment.
go run ./examples/client --insecure-local -- cat hello.txt

# Read the file over REST.
curl -fsS http://127.0.0.1:8080/v1/files/hello.txt
```

Or call the gRPC API directly:

```bash
grpcurl -plaintext \
  -d '{"config":{"command":["sh","-c","pwd && ls"]}}' \
  127.0.0.1:9090 process.v1.ProcessService/ExecuteWithLimits
```

### Run as a container

Build the image:

```bash
docker build -t agent-sandbox:local .
```

For a **local development test only**, publish the ports on host loopback:

```bash
docker run --rm \
  -p 127.0.0.1:8080:8080 -p 127.0.0.1:9090:9090 \
  agent-sandbox:local --listen-host=0.0.0.0 --allow-insecure
```

The container runs as UID/GID 1000 by default. Extend the image with the Linux tools your users need. The application executes inside this container; it never creates another Docker container.

## Secure deployment

For pod-to-pod access, use a unique runtime identity, a per-runtime bearer token, a verified server certificate and network isolation. Native TLS is enabled on both listeners using the same certificate and key:

```bash
./bin/sandboxd \
  --listen-host=0.0.0.0 \
  --root-dir=/workspace \
  --tls-cert-file=/runtime-tls/tls.crt \
  --tls-key-file=/runtime-tls/tls.key \
  --auth-token-sha256="$RUNTIME_TOKEN_SHA256" \
  --max-concurrent-executions=16 \
  --metrics
```

For mutual authentication, add `--tls-client-ca-file` and an exact `--tls-client-uri` authorized for this runtime. Non-loopback listeners reject missing TLS or missing scoped authentication unless `--allow-insecure` is explicitly supplied.

**Important:** this daemon is an execution API, not an isolation boundary by itself. Use a dedicated Kubernetes pod (preferably with gVisor or Kata for hostile workloads), scoped networking, quotas and no cluster or platform credentials in user environments. Do not mount proprietary gateway code or share its writable state with a runtime. See the [security model](docs/security.md).

## Documentation

| Guide | Contents |
|---|---|
| [Runtime API](docs/runtime-api.md) | gRPC, REST, streaming, filesystem semantics, and flags |
| [Kubernetes deployment](docs/kubernetes.md) | Existing control planes, TLS provisioning and a sample pod |
| [Security model](docs/security.md) | Trust boundaries, authentication, process limits and residual risks |
| [Agent integration](docs/integration.md) | Tool routing, remote files, terminal, browser and scheduling |
| [Development and roadmap](docs/development.md) | Build, tests, protocol generation and planned improvements |
| [Upstream provenance](UPSTREAM.md) | Attribution, exact source revision and extraction decisions |

Wire contracts: [ProcessService](spec/process/v1/process.proto) · [FileWatcherService](spec/watcher/v1/watcher.proto) · [OpenAPI](spec/filesystem/v1/filesystem.yaml).

## Development

```bash
make test
make race
make vet
make build
```

The versioned process and filesystem protocols are preserved from the upstream runtime; the Go module is independent and contains no Kubernetes controller dependencies. See [development](docs/development.md) for compatibility guidance.

## License

[Apache License 2.0](LICENSE). Original work © The Kubernetes Authors. Applicable third-party notices for the binary are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
