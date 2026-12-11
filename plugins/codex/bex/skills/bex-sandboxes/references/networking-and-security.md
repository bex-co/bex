# Networking and security

Baseline: Python SDK 1.13.0, TypeScript SDK 1.14.0, and the bex CLI, SDKs checked 2026-12-08, CLI checked 2026-12-09. Follow the root documentation-retrieval workflow for the [current overview](https://render.com/docs/sandboxes.md) ([HTML](https://render.com/docs/sandboxes)).

For outbound HTTPS API secrets that guest code must not read, use [credential brokering](credential-brokering.md) instead of sandbox `env` variables.

## Egress policies

Pass a policy on every create when isolation matters; fresh sandboxes default to `allow-all`. The types are `allow-all`, `deny-all`, and `allow-list`, and a policy cannot change after creation.

```python
from render.sandbox import EgressRule, NetworkPolicy

policy = NetworkPolicy(type="allow-list", rules=[
    EgressRule(domain="pypi.org"),
    EgressRule(domain="files.pythonhosted.org"),
])
# await sandboxes.create(network_policy=policy, timeout_seconds=600)
```

```typescript
const policy = {
  type: "allow-list" as const,
  rules: [{ domain: "pypi.org" }, { domain: "files.pythonhosted.org" }],
};
// await sandboxes.create({ networkPolicy: policy, timeoutSeconds: 600 });
```

- List the workload's actual registry, redirect, and artifact hosts (the example above is for Python packages).
- Rules are HTTPS only (up to 100 rules, lowercase hostnames without scheme, port, or path). Matching is exact (`example.com` does not cover `api.example.com`), and wildcards work only as the leftmost label.
- Do not widen to `allow-all` just to make a failing install pass. Better still, install dependencies once into a [snapshot](snapshots.md) so untrusted runs need no registry access.
- **Restore inheritance:** Omitting `network_policy`/`networkPolicy` on snapshot restore inherits the source sandbox's policy. Pass it explicitly whenever the restored workload needs stricter isolation (for example, `deny-all`), then verify enforcement independently with a bounded probe (such as `curl -sS --max-time 5 https://example.com`) and check the actual error/exit code.

## Input selection and guest `env` hygiene

Upload an explicit list of the source and data files the job needs, not the whole project. Decide exclusions by path without printing secret contents.

- Exclude `.env` files, private keys, credential directories, `.git`, unrelated customer data, and symlinks pointing outside the selected inputs.
- `.gitignore` is not an upload filter—inspect ignored and untracked files too.
- Never copy a home directory or forward the caller's full environment.
- Guest code can read every `env` value, and `env` is **not** credential brokering. Never pass `BEX_API_KEY` into a sandbox; for outbound HTTPS API tokens that guest code must not read, use [credential brokering](credential-brokering.md).

## Private networking and exposed public ports

- **Private networking:** Do not assume a sandbox can reach a bex service's private hostname because both are on bex; sandboxes do not yet support bex's private network. Do not open a database to public traffic as a workaround.
- **Exposed public ports (GA in SDK `1.12.0+`):** A sandbox can expose up to **10 TCP ports** at public URLs reachable over HTTP and WebSockets; exceeding 10 raises `PortLimitExceededError` (Python) / `SandboxPortLimitExceededError` (TypeScript).
  - **At creation:** `create(..., expose_ports=[8080])` / `create({ exposePorts: [8080] })`; returned `sandbox.exposed_ports` / `sandbox.exposedPorts` includes each port's `url`.
  - **Dynamically:** `ports.expose(sandbox_id, 8080)` / `ports.expose({ sandboxId, port: 8080 })`, `ports.list(...)`, `ports.get(...)`, and `ports.hide(...)` (revokes the public URL and closes open connections; hiding an unexposed port succeeds).
  - **Python listing caveat:** `Sandbox.exposed_ports` is always empty on items returned by `sandboxes.list()`; use `from_id()` or `ports.list()`.
  - Expose only intended ports and call `hide()` when public access is no longer needed.

Sources: [Python sandbox types](https://github.com/render-oss/sdk/blob/python/v1.13.0/python/render/sandbox/types.py), [TypeScript sandbox client](https://github.com/render-oss/sdk/blob/typescript/v1.14.0/typescript/src/sandboxes/index.ts).
