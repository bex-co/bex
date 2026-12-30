# Runbook: take public sandbox URLs offline (sandbox port abuse)

**What it is:** a sandbox's exposed port is served to the internet at `https://<sandboxId>--<port>.<base domain>` by the `bex-system/bex-sandbox-ports` edge, with no credential, as Render serves `{SANDBOX_ID}--{PORT_NUMBER}.onrender.run` ([ADR104 § Ports and public URLs](../ADR104-sandbox-render-parity.md#ports-and-public-urls-w22m937)). An operator **hold** takes one sandbox's URLs, or every URL of one workspace, offline without touching the sandbox: the URLs answer `503` and what is open on them ends, while the sandbox keeps running and its owner keeps every other API. Design: [ADR104 D11](../ADR104-sandbox-render-parity.md#d11--resource-and-abuse-bounds). Board: `w22/m938`.

## When to use it

- An abuse report names a sandbox URL: phishing, malware, a proxy for other traffic, anything the acceptable-use policy forbids.
- `SandboxWorkspaceEgressHigh` fires and the URL share is the growing part: `bex:sandbox_workspace_port_bytes:increase1h{namespace="<ws>-sandbox"}` is most of `bex:sandbox_workspace_egress_bytes:increase1h` (the "Sandbox egress per workspace" panel draws both).
- `SandboxPortsEdgeAtCapacity` pages: work through [The edge is full](#the-edge-is-full) first, because the workspace whose URLs hold the slots may not be the one filling them.

The namespace is `<workspace id>-sandbox`, so the workspace is its prefix. To find the sandbox: `kubectl -n <ws>-sandbox get batchsandboxes,pods -o wide`; the Pods carry `bex.co/sandbox-id`.

## The edge is full

`SandboxPortsEdgeAtCapacity` pages when an edge replica has refused requests past its ceiling for five minutes. Each replica holds at most `BEX_SANDBOX_PORTS_MAX_OPEN` open requests and WebSockets (4096) and answers new ones with `503` and `Retry-After: 5`, whichever workspace they are for, while what is open keeps serving. Slots free only as their requests end, so this needs a person.

1. **Which replicas.** `sum by (pod) (bex_sandbox_ports_open_requests)` against `bex_sandbox_ports_open_requests_limit`, drawn on bex-api + gateways as "Sandbox URL open requests per edge replica".
2. **Whose URLs hold the slots.** `topk(5, sum by (namespace) (bex_sandbox_ports_open_requests))`. The namespace is that of the sandbox the URL belongs to, so it names the URL's **owner**, not whoever opened the requests. A request that waits for its sandbox to wake (up to 20 s) takes a slot before it is counted here.
3. **Who opened them.** The edge records no visitor's address. Traefik writes each request's access line, with the client's address in `request_True-Client-Ip`, when the request ends, so a request or WebSocket that is still open has no line yet. The log shipper drops the lines of sandbox hosts, so they are in Traefik's own output only, not in Loki. The addresses and hosts of the requests that lasted over a minute in the last 30 minutes:

   ```bash
   kubectl -n traefik logs -l app.kubernetes.io/name=traefik --tail=-1 --since=30m \
     | grep -F '"RequestHost":"sbx-' \
     | jq -r 'select(.Duration > 60e9) | [."request_True-Client-Ip", .RequestHost] | @tsv' \
     | sort | uniq -c | sort -rn | head -20
   ```

4. **Decide.**

   - **Legitimate load:** many addresses on the owner's own app (a launch, a busy WebSocket app). Add replicas in the base Deployment (`lego/operator/config/sandbox-ports/deployment.yaml`). Raising the ceiling needs memory too: `scripts/gitops-validate.sh` keeps the memory limit at 160 KiB a slot or more.
   - **The owner's doing:** the owner's sandbox calls its own URL (its requests then come from inside bex, a node's address in `kubectl get nodes -o wide` or a Pod's, not from the internet), or the URL serves abuse. [Hold](#hold-one-sandbox-or-a-workspace) that sandbox, or the workspace when its sandboxes keep changing. That ends their open requests and frees the slots.
   - **A visitor on someone else's URL:** an address that holds slots on the URLs of more than one workspace is a visitor, whoever owns them. An address on one workspace's URLs alone may be its owner or a visitor; when the evidence does not show the owner at fault, treat it as a visitor. bex has no control that refuses one address, so the hold is the only way to free the slots, and it lands on the owner: every visitor of the held URLs gets "taken offline by the platform", and the owner's audit log records `sandbox.HoldPublicURLs`. The visitor can start again on another URL. Hold anyway while the edge refuses every workspace's visitors, since one owner offline for minutes costs less than every owner refused:

     - Hold the sandbox, never the workspace, with a reason that says the owner is not at fault.
     - Release it once Traefik's lines show nothing new from the visitor's address on that host for 10 minutes. The held URL answers at once, so the visitor's retries hold no slot but still leave lines:

       ```bash
       kubectl -n traefik logs -l app.kubernetes.io/name=traefik --tail=-1 --since=10m \
         | grep -F '"RequestHost":"sbx-<id>--' \
         | jq -r '."request_True-Client-Ip"' | sort | uniq -c | sort -rn
       ```

     - If the edge fills again on another URL, do the same there.
     - Tell the owner which URL was offline, from when to when and why, that nothing in their sandbox was touched, and that their audit log shows the hold and its release.

Checked on dev-22 (2026-12-29): both Traefik commands ran against the mock cluster's Traefik, which has production's access-log fields, after one request to a made-up `sbx-` host, and printed its address and host. The Prometheus queries were not rerun there: dev-22's Prometheus scrapes no edge. The series exist on the mock cluster's edge Pods' `/metrics`.

## Hold one sandbox, or a workspace

bex-api serves the verb on its control plane; the in-pod CLI calls it with the pod's own token. A reason is required: it is what the next operator reads.

**A hold takes the URL's owner offline:** every visitor of the held URLs gets the platform's `503`, not only the one causing trouble, and the owner's audit log records it. When the edge is full, read [The edge is full](#the-edge-is-full) first.

```bash
kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold hold \
  --sandbox sbx-<id> --reason "phishing page reported 2026-12-10, ticket 123"
kubectl -n bex-system exec deploy/bex-api -- /api sandbox-port-hold hold \
  --workspace tea-<id> --reason "…"
```

- `--sandbox` holds that sandbox's URLs; its workspace is looked up. `--workspace` alone holds every sandbox of the workspace, **including sandboxes it creates later**. A sandbox hold does not follow its owner to a new sandbox id (a restore, a fork or a new create), so for an owner who keeps creating sandboxes, hold the workspace.
- The answer is JSON: the workspace, `changed` (false when the hold was already in place) and the holds now in force. `list` with either flag prints them without changing anything.
- A hold is a row in `sandbox_port_holds`. It survives restarts of bex-api and the edge, and only `release` removes it. The owner cannot clear it: no public verb reads or writes that table, and exposing or hiding ports leaves it alone.

**How fast.** The edge caches a resolve for 2 s and re-asks about every open request's port every 2 s, so new requests get the `503` within about 2 s and open requests and WebSockets end within about 4 s, whether or not their visitor is still reading: what is still being written to a visitor gets one more second. An upload whose visitor has paused ends at its next byte, or when Traefik cuts it 15 s after its last one. Measured on 2026-12-29 with the edge's code on its production intervals behind production's Traefik build: after a hold, streams and WebSockets whose visitor read nothing gave their slots back in 1.0 to 3.0 s, waiting requests and idle WebSockets in 0.8 to 1.9 s, and paused uploads within 12 s. Measured on dev-10 on 2026-12-10: a sandbox hold answered new requests with the `503` 0.66 s after the command returned and ended an open request at 1.47 s; a workspace hold did both for two sandboxes at 0.94 s and 1.94 s.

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
