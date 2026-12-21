# Integrating an agent gateway

The trusted gateway should call the assigned runtime directly using the versioned gRPC and REST contracts. Do not give the gateway's agent access to the Kubernetes API or expose runtime addresses, tokens, or administrative options in model-facing tools.

## Tool mapping

| Agent operation | Runtime operation |
|---|---|
| Shell / external CLI | `ProcessService.ExecuteWithLimits` |
| Interactive / streamed jobs | `ProcessService.Start` and control RPCs |
| Read / write / edit / patch | Filesystem REST API; build safe edit/patch orchestration on top |
| List, move, copy, delete | Filesystem REST API |
| File watch | `FileWatcherService.WatchDir` |
| Browser automation | Launch a browser or browser automation script **inside** the runtime |
| Application-level scheduled job | Scheduler dispatches the same remote execution call |
| Linux cron | Runs locally in the runtime if installed and started by the user/product |

Use a single trusted remote adapter with explicit tenant/runtime binding supplied by the control plane. Its configured destination cannot be changed by tool arguments or tool results. Protect the client with TLS verification and scoped auth. On network failure, timeout, lost assignment, unsupported operation, or authorization error, return an explicit failure or controlled wait. **No local fallback.**

`ExecuteWithLimits` returns the exit code, output, termination reason and truncation flags. A successful RPC does not imply a zero exit code. A transport error does not imply that a command did not run: avoid automatic retries of commands with unknown side effects. Long-running `Start` streams expose a virtual process ID; scope the ID to the runtime assignment and do not treat it as an OS PID. Preserve streaming backpressure and deadlines.

## Browser and background tasks

Use a tool-rich runtime image, with Python and Playwright/Chromium installed at build time or within the user environment according to its permissions. A gateway can issue a command that runs a Playwright script using the existing ProcessService; browser files and cookies stay in the runtime. This requires no browser-control port on the gateway. If a product needs remote CDP or a dedicated browser tool, implement a separately authenticated and scoped bridge to the assigned runtime; do not expose raw CDP publicly or permit user-controlled gateway file uploads.

The daemon provides streaming process control; it is not a browser service or an application supervisor. Linux cron, long-lived applications, and service processes may be started in the same user environment; they remain subject to pod cgroups, egress limits and runtime lifecycle. A product scheduler can manage durable schedules and wake/recover the runtime via its existing control plane. Do not execute user-controlled scheduled commands in the trusted gateway.

## OpenClaw and other agent frameworks

Use the framework's remote sandbox/backend interface when available in your pinned version or implement a small trusted adapter around the wire contracts. Audit filesystem, command, browser, native extension, hook, external CLI, scheduler and direct RPC paths independently: standard shell routing is not proof that all tool execution is remote.

Keep trusted preinstalled plugins and sensitive configuration in an immutable gateway, block untrusted native plugin installation and execution there, and use remote calls for user-controlled operations. The exact framework-specific adapter belongs in that gateway and is not included in this general-purpose runtime repository.

For a minimal working client, use [examples/client](../examples/client/main.go). For generated clients and all method semantics, see [Runtime API](runtime-api.md).
