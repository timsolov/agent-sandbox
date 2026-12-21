# Kubernetes deployment

This repository provides only an execution daemon. Use your existing provisioner, warm pool, Kubernetes APIs or GitOps to create and bind a dedicated runtime pod. You do not need Agent Sandbox CRDs, a controller, a router, or access to the Docker socket.

## Container image

Build from the root with `docker build -t agent-sandbox:local .`. Push a pinned image to your registry or load the local image into a development cluster. The sample uses a POSIX shell and coreutils with non-root UID 1000. Extend it for Python, Node.js, Chromium, cron or other supported tools; privileged workloads are not required.

```dockerfile
FROM agent-sandbox:local
USER root
RUN apt-get update && apt-get install -y --no-install-recommends python3 \
    && rm -rf /var/lib/apt/lists/*
USER 1000:1000
```

Build-time root is separate from runtime permissions. If a product gives a user root within a guest, choose a suitable isolation technology and enforce host-level safeguards.

## Single-tenant demo

The example [runtime.yaml](../examples/kubernetes/runtime.yaml) defines a Pod, a PVC, a ClusterIP Service and a default-deny network policy allowing only a specifically labelled gateway in a separate namespace. It intentionally does not allow internet egress. Add a controlled egress path for package installation in your production CNI.

The following commands are **for a development cluster only**, not a production certificate management procedure. Use a short-lived, runtime-specific certificate and token. Create a namespace, registry image/StorageClass, and (where appropriate) RuntimeClass before applying the example. Edit the image reference to match your cluster.

```bash
kubectl create namespace sandbox-demo

# Keep demo credentials in a private temporary directory.
umask 077
CERT_DIR=$(mktemp -d)
openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
  -keyout "$CERT_DIR/server.key" -out "$CERT_DIR/server.crt" \
  -subj '/CN=runtime.sandbox-demo.svc' \
  -addext 'subjectAltName=DNS:runtime.sandbox-demo.svc,DNS:runtime.sandbox-demo.svc.cluster.local,IP:127.0.0.1' \
  -addext 'extendedKeyUsage=serverAuth'

TOKEN=$(openssl rand -hex 32)
DIGEST=$(printf '%s' "$TOKEN" | openssl dgst -sha256 -r | cut -d' ' -f1)

kubectl -n sandbox-demo create secret tls runtime-tls \
  --cert="$CERT_DIR/server.crt" --key="$CERT_DIR/server.key"
kubectl -n sandbox-demo create secret generic runtime-auth \
  --from-literal=token-sha256="$DIGEST"

kubectl apply -f examples/kubernetes/runtime.yaml
kubectl -n sandbox-demo wait --for=condition=Ready pod/runtime --timeout=120s
```

A trusted operator can port-forward for a smoke test:

```bash
kubectl -n sandbox-demo port-forward svc/runtime 8080:8080 9090:9090
```

In a terminal that has the same demo certificate path and token:

```bash
curl -fsS --cacert "$CERT_DIR/server.crt" \
  -H "Authorization: Bearer $TOKEN" \
  -X PUT --data-binary 'runtime works' https://127.0.0.1:8080/v1/files/check.txt

SANDBOXD_TOKEN="$TOKEN" go run ./examples/client \
  --ca-file "$CERT_DIR/server.crt" -- cat check.txt
```

Keep these values private and delete the temporary certificate directory and demo resources when finished. Do not put the private token in the Pod. The HTTPS probe is for Kubernetes readiness; the control plane should additionally verify a real authenticated handshake before marking an instance ready. If you enable mTLS, use a suitable authenticated probe or a TCP liveness probe, rather than expecting kubelet to present a client certificate.

## Integration checklist for a control plane

- Build the daemon into the same user execution container that contains the desired toolchain.
- Prewarm clean Pods, then atomically bind a specific runtime to one gateway/tenant. Store the assignment identity and generation independently of a Pod IP.
- Configure unique bearer digest, server certificate identity and optional exact matching mTLS client URI; give raw tokens and client keys only to the trusted gateway. Use a service DNS name scoped to the runtime. Never let a user-supplied argument choose the endpoint.
- Verify the secure connection and user volume ownership before exposing the user instance.
- Keep the trusted gateway and runtime separate, preferably with different namespaces and node pools. A runtime has no access to the controller, Kubernetes API, other tenants or gateway code.
- Enforce placement, resource and PID quotas, egress rules, network policy and credential rotation in the control plane. Do not silently downgrade runtime isolation if a RuntimeClass is unavailable.
- When a user leaves, revoke the assignment and credentials. Destroy or quarantine the untrusted runtime instead of returning a used Pod to a shared warm pool. Preserve/delete only that user's volume according to product policy.
- Approve suspend and recovery semantics explicitly. User files on PVC can persist; OS packages and background processes do not automatically survive Pod replacement.

The daemon cannot enforce these controls on its own.
