# w3-routine · m32 — Sandbox cluster substrate: multi-node OpenSandbox + Kata + Render CLI `ea sandbox`

**Worker:** worker3 **Goal:** realize the re-opened pillar 5 per ADR042 — stand up a multi-node OpenSandbox Kubernetes-runtime substrate with Kata isolation, a single-trusted-hop security model, and a bex-api surface that makes `render ea sandbox create/exec/list/stop` work unmodified. **Status:** **DONE (amended DoD)** 2026-07-29 — 12/14 tasks done + validated on prod; 2 deferred by architecture. `render ea sandbox create/list/stop` work end-to-end on a multi-node OpenSandbox substrate under **gVisor** isolation (**Kata infeasible on Hetzner Cloud, ADR042 D3**), scoped per-tenant to `<ws>-sandbox` via multi-tenant OpenSandbox + single-trusted-hop NetworkPolicy. **DoD amended** to defer rootfs pause/resume: it is blocked by m31's isolation floor (snapshot commit Job needs a `hostPath` containerd mount the `<ws>-sandbox` baseline PSS forbids — ADR042 §D5). **Deferred:** t003 (warm Pool — no per-tenant value + snapshot moot) and t007 (snapshot round-trip). **Follow-ups (post-v1):** OpenSandbox server Deployment + tenant-config Secret gitops durability; narrow the server's residual cluster-wide RBAC to read/informer-only; HTTPS for the server→CP tenant lookup; `ea sandbox exec`.

## Tasks (in order)

| id   | title                                                                                                                       | est | depends_on            |
| ---- | -------------------------------------------------------------------------------------------------------------------------- | --- | --------------------- |
| t001 | `opensandbox-server` container image (Dockerfile, push to Zot)                                                             | 2h  | —                     | — **DONE** | — **DONE** |
| t002 | OpenSandbox control-plane server in-cluster (Deployment/Service/ConfigMap/PVC/SA+Role) + cluster TOML (k8s runtime, in-cluster SA, batchsandbox template) | 3h  | t001                  | — **DONE** |
| t003 | Snapshot registry → in-cluster Zot + push/pull secrets; warm `Pool`; execd in-cluster                                      | 2h  | t002                  | — **DEFERRED** |
| t004 | Kata `RuntimeClass` + bake kata-containerd into the worker image (CAPH) + dedicated sandbox node pool (tainted)            | 1d  | —                     | — **DONE** | — **DONE** |
| t005 | Per-tenant `<ws>-sandbox` boundary: egress-deny/metadata-deny (mirror build-boundary), Kata scheduling                      | 2h  | w3-routine/m31/t001, t004      | — **DONE** | — **DONE** |
| t006 | Security — single trusted hop: NetworkPolicy admit-only-bex-api on opensandbox-system + OpenSandbox multi-tenant mode (per-workspace key → `<ws>-sandbox` via HTTP provider → bex IAM) | 3h  | t002, t005             | — **DONE** | — **DONE** | — **DONE** |
| t007 | k3s validation node (containerd-CRI + Kata) + validate BatchSandbox lifecycle/snapshot round-trip (rootfs-only) under Kata + Cilium | 1d  | t003, t004, t006       | — **DEFERRED** |
| t008 | Capture Render CLI `ea sandbox` wire shape (`render-oss/cli`) → `docs/render-artifacts`                                    | 1h  | —                     | — **DONE** | — **DONE** |
| t009 | bex-api sandbox feature package: `lego/backend/internal/sandbox` (service/client/rest/mcp/graphql) + template registry + 5-point wiring (consumes t006's per-workspace keys) | 1d  | t007, t008, w3-routine/m31/t010 | — **DONE** | — **DONE** |
| t010 | `cli-compatibility-checklist` rows 238-241 `[-]`→`[x]` + `scripts/cli-compat.sh` sandbox leg (unmodified CLI)               | 2h  | t009                  | — **DONE** |
| t011 | Render parity (`ea sandbox` across REST/MCP + CLI compat)                                                                  | 1h  | t010                  | — **DONE** |
| t012 | Simplify (`/simplify` over changed code)                                                                                   | 30m | t011                  | — **DONE** |
| t013 | Test coverage (sandbox client, lifecycle, authz/quota, snapshot round-trip)                                                | 3h  | t011                  | — **DONE** |
| t014 | Closeout                                                                                                                   | 15m | t013                  | — **DONE** |

## Definition of done

`render ea sandbox create/list/stop` works against bex unmodified (`cli-compatibility-checklist` rows 238-241 green via a `scripts/cli-compat.sh` sandbox leg — `exec` is a documented follow-up); sandboxes run on a multi-node OpenSandbox Kubernetes-runtime substrate in per-tenant `<ws>-sandbox` namespaces under strong runtime isolation (**gVisor** — Kata is infeasible on Hetzner Cloud, ADR042 D3); the bex-api↔OpenSandbox link is single-trusted-hop (NetworkPolicy admit-only-bex-api + OpenSandbox multi-tenant mode → per-`<ws>-sandbox` scoping); validated **directly on the prod containerd-CRI substrate** (stronger than the k3s dev gate).

**DoD amended 2026-07-29 (snapshots deferred):** rootfs pause/resume is **removed from v1 DoD** and moved to a watch item. It is architecturally blocked by m31's isolation floor — the snapshot commit Job needs a `hostPath` containerd mount that the `<ws>-sandbox` baseline PSS forbids ([ADR042 §D5](../../../docs/ADR042-sandbox-cluster-substrate.md), t007). Re-enabling it requires an upstream OpenSandbox change (privileged commit Job in a platform namespace), tracked as a future milestone; relaxing the tenant PSS is rejected. v1 ships create/list/stop under isolation, which is validated.

## Source + Goal linkage

- **Source:** [docs/ADR042-sandbox-cluster-substrate.md](../../docs/ADR042-sandbox-cluster-substrate.md) (re-opens pillar 5; refines [ADR014](../../docs/ADR014-sandboxes.md)); pillar-5 re-open recorded in `.pm/DO_NOT_DO.md` #18 (2026-07-27).
- **Goal linkage:** pillar 5 — hosted agent execution environments ([ADR008-vision](../../docs/ADR008-vision.md)).
- **Expected outcome:** agents (and the Render CLI) can spawn/exec/pause/resume sandboxes against bex, backed by a real multi-node substrate instead of the single-host Docker toy.
- **Why now:** pillar 5 re-opened 2026-07-27; depends on m31's per-tenant `<ws>-sandbox` namespace model so hosting and sandbox share one tenancy model.
- **Render parity:** INCLUDED — `render ea sandbox` is a CLI/REST surface ([cli-compatibility-checklist:238-241](../../docs/cli-compatibility-checklist.md), today 404).
- **Cross-theme note:** this is AI-native/sandbox work, not observability; placed in w3-routine by explicit user direction (2026-07-27), recorded in `.pm/DO_NOT_DO.md` #18.
