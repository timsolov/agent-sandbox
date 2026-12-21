# Security model

## Trust boundary

`sandboxd` executes the command requested by an authenticated client, in its own container using the daemon's operating-system permissions. It does not create, provision, or isolate nested environments. All file operations and requested working directories are constrained to the configured root; this is API path confinement, **not** a chroot or restriction on the commands themselves. Path checks are not a guarantee against concurrent filesystem mutation by hostile co-resident processes.

Treat the entire user runtime, including its daemon, filesystem, network responses, metrics, and child processes, as untrusted from the platform's perspective. Keep gateway source, platform credentials, PKI signing keys, control-plane tokens, and other tenants' data completely outside it. A user with full root privileges in their runtime can modify or stop the daemon and access runtime-local keys. TLS does not make the user runtime trusted.

## Transport

- Both API listeners default to loopback. Non-loopback listeners require TLS and either a bearer token or a verified, exact client URI SAN. `--allow-insecure` is an explicit opt-out only for development or a separately secured transport.
- Native TLS uses TLS 1.2 or newer. Clients must verify the server's certificate against the expected runtime identity (DNS/SAN or other explicitly configured trust).
- `--tls-client-ca-file` requires a valid client certificate. `--tls-client-uri` pins the client's URI SAN to the expected gateway identity. A CA shared by all gateways is not sufficient tenant authorization on its own.
- Bearer authentication covers both APIs, including reflection and the optional metrics endpoint. The health endpoint is exempt from bearer authentication; TLS and configured mTLS still apply.
- Mint a cryptographically random token per runtime assignment. Provide only its SHA-256 digest to the runtime and keep the original in the trusted gateway. A running process can see its own environment, so do not pass usable platform-wide credentials into it.
- Certificates and token settings are loaded at process startup. Rotate them through your control plane and restart/replace the runtime when required. Never reuse credentials across tenants; never expose either listener directly to the internet.
- A server private key is necessarily present where TLS terminates. A user-controlled runtime may be able to read it (and its received request tokens); use narrow, short-lived, runtime-specific credentials. Never place the gateway's client key or the CA signing key in that runtime.

## Kubernetes containment

Use one pod per tenant/runtime, a dedicated runtime image, a non-root identity by default, disabled service account token mounting, no host namespaces, no privileged mode or host mounts, no Docker socket, and dropped capabilities. Use gVisor or Kata if your cluster supports the chosen RuntimeClass; test the actual isolation against container escape threats. NetworkPolicy must allow only the assigned gateway to initiate execution requests. Restrict egress to approved public destinations, and deny metadata, node, Kubernetes API, other tenants and internal platform services, including public backdoors to administrative routes. Check enforcement with your actual CNI.

The provided manifest is an example, not a complete multi-tenant deployment. An operator must enforce these requirements at admission and throughout the assignment lifecycle. The external control plane needs authenticated tenant-to-runtime bindings, readiness, lease fencing, cleanup and unique storage.

## Resource limits and lifecycle

Default unary limits: 30 seconds; maximum 10 minutes; 256 KiB output per stream and a 1 MiB maximum per stream. The default 16-slot concurrency limit applies to `Start`, `Execute` and `ExecuteWithLimits` RPCs. Control operations such as `SendSignal` are never blocked by execution slots. Limits are not a sandbox against deliberate resource exhaustion. Apply pod CPU, memory, ephemeral storage, persistent storage, PID limits and controlled egress. Bound request size, streaming deadlines and output buffering on the trusted gateway.

`Start` ties the managed process to its RPC stream; do not assume resumability across a network disconnect. Graceful shutdown handles tracked processes and adopted orphans. Runtime-local cron, background programs or detached processes can exist outside the RPC registry; pod termination and cgroup lifecycle are the authoritative cleanup boundary. PVCs preserve mounted user files, not a running process or arbitrary changes to container rootfs.

## Threats outside this project's scope

- Prompt injection or arbitrary code execution in a trusted gateway.
- Compromised Kubernetes nodes, cluster administrators or the underlying container runtime.
- Trusting arbitrary client-selected runtime addresses, sharing a runtime among tenants, or untrusted tenant labels.
- Authentication and authorization bugs in the external control plane.
- Browser, plugin, MCP or scheduler code that bypasses the remote execution adapter.

Keep all user-controlled execution in the assigned runtime and fail closed on connection or policy errors; never fall back to executing a user command on the gateway.
