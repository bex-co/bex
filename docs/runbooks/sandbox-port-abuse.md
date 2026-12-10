# Runbook: take public sandbox URLs offline (sandbox port abuse)

**What it is:** a sandbox's exposed port is served to the internet at `https://<sandboxId>--<port>.<base domain>` by the `bex-system/bex-sandbox-ports` edge, with no credential, as Render serves `{SANDBOX_ID}--{PORT_NUMBER}.onrender.run` ([ADR104 § Ports and public URLs](../ADR104-sandbox-render-parity.md#ports-and-public-urls-w22m937)). An operator **hold** takes one sandbox's URLs, or every URL of one workspace, offline without touching the sandbox: the URLs answer `503` and what is open on them ends, while the sandbox keeps running and its owner keeps every other API. Design: [ADR104 D11](../ADR104-sandbox-render-parity.md#d11--resource-and-abuse-bounds). Board: `w22/m938`.

## When to use it

- An abuse report names a sandbox URL: phishing, malware, a proxy for other traffic, anything the acceptable-use policy forbids.
- `SandboxWorkspaceEgressHigh` fires and the URL share is the growing part: `bex:sandbox_workspace_port_bytes:increase1h{namespace="<ws>-sandbox"}` is most of `bex:sandbox_workspace_egress_bytes:increase1h` (the "Sandbox egress per workspace" panel draws both).
- `SandboxPortsEdgeAtCapacity` fires and one workspace holds the edge's slots: `topk(5, sum by (namespace) (bex_sandbox_ports_open_requests))`.

The namespace is `<workspace id>-sandbox`, so the workspace is its prefix. To find the sandbox: `kubectl -n <ws>-sandbox get batchsandboxes,pods -o wide`; the Pods carry `bex.co/sandbox-id`.

## Hold one sandbox, or a workspace

bex-api serves the verb on its control plane; the in-pod CLI calls it with the pod's own token. A reason is required: it is what the next operator reads.

```bash
kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold hold \
  --sandbox sbx-<id> --reason "phishing page reported 2026-12-10, ticket 123"
kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold hold \
  --workspace tea-<id> --reason "…"
```

- `--sandbox` holds that sandbox's URLs; its workspace is looked up. `--workspace` alone holds every sandbox of the workspace, **including sandboxes it creates later**. A sandbox hold does not follow its owner to a new sandbox id (a restore, a fork or a new create), so for an owner who keeps creating sandboxes, hold the workspace.
- The answer is JSON: the workspace, `changed` (false when the hold was already in place) and the holds now in force. `list` with either flag prints them without changing anything.
- A hold is a row in `sandbox_port_holds`. It survives restarts of bex-api and the edge, and only `release` removes it. The owner cannot clear it: no public verb reads or writes that table, and exposing or hiding ports leaves it alone.

**How fast.** The edge caches a resolve for 2 s and re-asks about every open request's port every 2 s, so new requests get the `503` within about 2 s and open requests and WebSockets end within about 4 s. Measured on dev-10 on 2026-12-10: a sandbox hold answered new requests with the `503` 0.66 s after the command returned and ended an open request at 1.47 s; a workspace hold did both for two sandboxes at 0.94 s and 1.94 s.

**What a visitor sees.** `503` with `Content-Type: text/plain; charset=utf-8`, `Cache-Control: no-store` and the body `This sandbox's public URLs have been taken offline by the platform.`, for every exposed port of a held sandbox (a port that is not exposed still answers `404`). A request that was still waiting on the sandbox gets the same answer; a response already streaming, or a WebSocket, is cut. Nothing else changes: the sandbox keeps running, exec, files, snapshots, suspend and resume keep working, its egress is unchanged, and other sandboxes' URLs keep serving.

**Audit.** Each hold and release that changes something writes a row to the workspace's audit log (`sandbox.HoldPublicURLs`, `sandbox.ReleasePublicURLs`) with the caller `bex-operations`, the resource `workspace:<tea-id>` and, for a sandbox hold, the target `sandbox:<sbx-id>`. The owner reads it in their workspace audit log; it is a bex event, so REST lists it with `includeBexEvents=true`, beside Render's event names. The reason is not in the row; it stays with the hold for operators.

## Release

```bash
kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold release --sandbox sbx-<id>
kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold release --workspace tea-<id>
```

A release removes exactly the hold it names: releasing a sandbox leaves a workspace hold in force, and the reverse. The URLs serve again within about 2 s (0.93 s and 0.61 s on dev-10), with no new expose; the sandbox's processes were never stopped.

## Beyond a hold

- **The sandbox itself is the abuse** (mining, attacks, outbound spam): a hold stops only inbound URLs. Stop the sandbox through the owner's `/v1/sandboxes` API, or `kubectl -n <ws>-sandbox delete batchsandbox <name>`, as `SandboxWorkspaceEgressHigh`'s description says.
- **Every sandbox URL at once** (an incident on the edge itself): the edge's replica count is the switch. Argo CD syncs production with `selfHeal`, so `kubectl scale` is reverted within seconds; add a `replicas: 0` patch for `bex-sandbox-ports` to `lego/operator/config/prod/kustomization.yaml`, shaped like objectgw's ([objectgw kill switch](objectgw-kill-switch.md)), and merge. Every sandbox URL then answers Traefik's own `503 no available server`, as objectgw's hosts do; nothing else changes. Restore by removing the patch.
- **The edge is full** (`SandboxPortsEdgeAtCapacity`): each replica holds at most `BEX_SANDBOX_PORTS_MAX_OPEN` open requests and WebSockets (4096) and answers new ones with `503` and `Retry-After: 5`, whichever workspace they are for. If one workspace holds the slots, hold it: that ends its open requests and frees them. If the load is legitimate, add replicas in the base Deployment (`lego/operator/config/sandbox-ports/deployment.yaml`). Raising the ceiling needs memory too: `scripts/gitops-validate.sh` keeps the memory limit at 160 KiB a slot or more.
