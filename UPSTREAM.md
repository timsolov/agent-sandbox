# Upstream provenance

The runtime is derived from [kubernetes-sigs/agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox) under Apache-2.0. Original code is copyright The Kubernetes Authors.

**Imported revision:** [`e0697b7c61c3f65749e4c78bcb9e828fc0816fe2`](https://github.com/kubernetes-sigs/agent-sandbox/commit/e0697b7c61c3f65749e4c78bcb9e828fc0816fe2).

The original component was `packages/sandboxd/`. This standalone distribution retains its complete executable code, tests, protobuf/OpenAPI contracts, and user guide, plus `internal/version`. We do not import the upstream controllers, CRDs, router, governance/OWNERS file, or unrelated clients. Original blobs are recorded below with their Git object hashes for reproducible provenance. The original repo remains the authoritative source of upstream history; this repository begins from a verified snapshot rather than replaying unrelated monorepo commits.

Changes: independent Go module and paths; structured logging without controller-runtime; standalone build and examples; TLS/mTLS and fail-closed remote startup; default unary bounds and concurrent execution admission; proc stat fallback; metrics/tracing; updated documentation and regenerated Go-module descriptor paths. Protocol RPC names and field numbers are unchanged. Existing upstream auth and process/filesystem test code is retained. The `go.mod` / `go.sum` dependency graph is reduced to the standalone module. See original per-file copyright headers and [LICENSE](LICENSE).

## Source snapshot mapping

| Original path | Destination | Original Git blob SHA |
|---|---|---|
| `LICENSE` | `LICENSE` | `8dada3edaf50dbc082c9a125058f25def75e625a` |
| `buf.yaml` | `buf.yaml` | `6e1398030306710409f8853fd7d8b5d82487814a` |
| `go.mod` | `go.mod` | `60abd2e27e3b95756fd463993c4cb3bba8ae7c38` |
| `go.sum` | `go.sum` | `2422f339cf097b0d8d2bddd670ea680cc0502948` |
| `internal/version/version.go` | `internal/version/version.go` | `fe672629a24a6216e2c17395fe88a60a792df035` |
| `internal/version/version_test.go` | `internal/version/version_test.go` | `8f6dd20d7a475b64c8ed38de3bd8ba213b82d1df` |
| `packages/sandboxd/Dockerfile` | `Dockerfile` | `906422a165f031749d8be79fcc84d2ecc7551df2` |
| `packages/sandboxd/OWNERS` | `Not imported (upstream governance)` | `7b5b9707d50af8f42da939fa8b071d520022e28a` |
| `packages/sandboxd/USER_GUIDE.md` | `docs/runtime-api.md` | `0230d9f29ae6645c0e781ad93fd213ceb69d62f4` |
| `packages/sandboxd/cmd/sandboxd/execution_test.go` | `cmd/sandboxd/execution_test.go` | `bf561ce55435a547bce82f4d64f4bcc3cddd9e57` |
| `packages/sandboxd/cmd/sandboxd/main.go` | `cmd/sandboxd/main.go` | `2925230522be08ecd30b3ae7984b5de698a821b7` |
| `packages/sandboxd/cmd/sandboxd/main_test.go` | `cmd/sandboxd/main_test.go` | `31b273cbef82af87834b4b967e7a544bfadb8ee6` |
| `packages/sandboxd/pkg/pathutil/sandbox.go` | `pkg/pathutil/sandbox.go` | `602a93c79e7ef7b63c7fdb678f82fa8ecaa84e1b` |
| `packages/sandboxd/pkg/pathutil/sandbox_test.go` | `pkg/pathutil/sandbox_test.go` | `b1c2e4adc9afb19a09ec1d89a5624d60325e4cfc` |
| `packages/sandboxd/pkg/pathutil/testmain_test.go` | `pkg/pathutil/testmain_test.go` | `d89a4ca31c42f873915a4f0a96745b675210df18` |
| `packages/sandboxd/pkg/processmanager/managed_process.go` | `pkg/processmanager/managed_process.go` | `c07caf1d95bae8de762010bc9a8dc2a730d45bdd` |
| `packages/sandboxd/pkg/processmanager/manager.go` | `pkg/processmanager/manager.go` | `671f67e0927f5721aba190a44882fef5997662ff` |
| `packages/sandboxd/pkg/processmanager/manager_test.go` | `pkg/processmanager/manager_test.go` | `7d46c9ae2ab57e8055d8f130526f3b852c453fe9` |
| `packages/sandboxd/pkg/processmanager/reaper.go` | `pkg/processmanager/reaper.go` | `7891e98450f315bcd983b333356d7752b237fec4` |
| `packages/sandboxd/pkg/processmanager/reaper_linux_test.go` | `pkg/processmanager/reaper_linux_test.go` | `d4df8f0266c927038f7e387d9fd3ce10d535582c` |
| `packages/sandboxd/pkg/processmanager/testmain_test.go` | `pkg/processmanager/testmain_test.go` | `ca7675c929fbd98c46abaeda2770af71f7a8bdfc` |
| `packages/sandboxd/pkg/server/auth.go` | `pkg/server/auth.go` | `4e43824d0ac6a07b3648b865caa281381c587b1b` |
| `packages/sandboxd/pkg/server/auth_test.go` | `pkg/server/auth_test.go` | `2b245e8db048941c7269499143b43b16955af32c` |
| `packages/sandboxd/pkg/server/execution_policy.go` | `pkg/server/execution_policy.go` | `e3f792fb0f911f1096165d4e48189e8bd9d2af48` |
| `packages/sandboxd/pkg/server/execution_policy_test.go` | `pkg/server/execution_policy_test.go` | `ac611e518389d4251fff488e5094ad76be1fa4ad` |
| `packages/sandboxd/pkg/server/execution_test.go` | `pkg/server/execution_test.go` | `93f16ee8534491a6c13b63f292d14a0842e7e4ee` |
| `packages/sandboxd/pkg/server/filesystem.go` | `pkg/server/filesystem.go` | `65269be305a0865994c37321b14b97a9ad6fe258` |
| `packages/sandboxd/pkg/server/filesystem_test.go` | `pkg/server/filesystem_test.go` | `37318c578279bd36dcec434102b9186b0c59c88e` |
| `packages/sandboxd/pkg/server/filesystem_types.go` | `pkg/server/filesystem_types.go` | `bdd08b645a69393eaabc2e3b57e775fdc0b2d21a` |
| `packages/sandboxd/pkg/server/integration_test.go` | `pkg/server/integration_test.go` | `7487de579483fd2d7dc84fe6098dd8e90da31aa7` |
| `packages/sandboxd/pkg/server/metadata.go` | `pkg/server/metadata.go` | `a3b8d60caffeb94bcfb3ac701b49db2a0a2c0aa1` |
| `packages/sandboxd/pkg/server/process.go` | `pkg/server/process.go` | `22978a0535d9ddcb994cce8e38224988e25859f9` |
| `packages/sandboxd/pkg/server/process_test.go` | `pkg/server/process_test.go` | `fb6b2b363f3e806826ae8ec949be14fc908aaa7a` |
| `packages/sandboxd/pkg/server/server.go` | `pkg/server/server.go` | `08f9df850ae0b667c334e676d0b93dbfadafc5bf` |
| `packages/sandboxd/pkg/server/testmain_test.go` | `pkg/server/testmain_test.go` | `ae555ecc8565c01bfb223b05f11d2604e2bf11a3` |
| `packages/sandboxd/pkg/server/watcher.go` | `pkg/server/watcher.go` | `0749e783586783ca37a09906d9b3f18cc615175a` |
| `packages/sandboxd/pkg/server/watcher_test.go` | `pkg/server/watcher_test.go` | `441c5815e87cbe94ab7bf385077de44104b23690` |
| `packages/sandboxd/spec/buf.gen.python.yaml` | `spec/buf.gen.python.yaml` | `866e04ba1f44d755eab0e29e09a7ef56e88b8fe6` |
| `packages/sandboxd/spec/buf.gen.typescript.yaml` | `spec/buf.gen.typescript.yaml` | `ac596a4193ab04fdcd2f73ebd16daba8ea7235f8` |
| `packages/sandboxd/spec/buf.gen.yaml` | `spec/buf.gen.yaml` | `7c3aa506aefb02a6c003ef55cdae447774e9ee54` |
| `packages/sandboxd/spec/filesystem/v1/filesystem.yaml` | `spec/filesystem/v1/filesystem.yaml` | `bf99633c9040c6e7ffc08bac327278ddb7ebef45` |
| `packages/sandboxd/spec/generate.go` | `spec/generate.go` | `40c75f1b6882c9ed16f48194c361f403ec09791a` |
| `packages/sandboxd/spec/process/v1/process.pb.go` | `spec/process/v1/process.pb.go` | `48cfb2f62c47bf36593fd4526f5a7744bd7430ad` |
| `packages/sandboxd/spec/process/v1/process.proto` | `spec/process/v1/process.proto` | `f1bb18c2532f7575ef9abde0907bff978ad0b33d` |
| `packages/sandboxd/spec/process/v1/process_grpc.pb.go` | `spec/process/v1/process_grpc.pb.go` | `69197117bf524d75cd15b28d12079c899582fe04` |
| `packages/sandboxd/spec/watcher/v1/watcher.pb.go` | `spec/watcher/v1/watcher.pb.go` | `bce838ab622f2727c2dacbace99463aa8b786e91` |
| `packages/sandboxd/spec/watcher/v1/watcher.proto` | `spec/watcher/v1/watcher.proto` | `b020e0acbe80f9f9427e5ec317b745a9c0a41f10` |
| `packages/sandboxd/spec/watcher/v1/watcher_grpc.pb.go` | `spec/watcher/v1/watcher_grpc.pb.go` | `0f5cb28567b9973128a2d4cf4ae3b8e0a86b1b36` |
