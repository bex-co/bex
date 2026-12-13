# w33 · m1059 — Preserve sandbox image lineage, group cleanup, and execution routing across async creates and suspend/resume

**Worker:** worker33 **Goal:** make async sandbox creation (`201 creating`) and OpenSandbox suspend/resume commits (`snap-gen<N>`) transparent across group/workspace deletion, `delete-sandbox-build` `409 image_in_use`, execution lookups, and `Sandbox.image` across REST, GraphQL, and MCP. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Include `Records.CreatingSandboxes` in group deletion, workspace purge, and `buildDependents` — **DONE** | 40m | — |
| [t002](done/t002.md) | Route unlisted `creating` sandboxes through `creatingSandbox` in `executionsTarget` — **DONE** | 25m | — |
| [t003](done/t003.md) | Record immutable origin image metadata at create and hide `snap-gen<N>` Zot URIs in `displayImage` — **DONE** | 45m | — |
| [t004](done/t004.md) | Derive snapshot `source_build_id` and `buildDependents` from immutable origin metadata across suspend/resume — **DONE** | 30m | t001, t003 |
| [t005](done/t005.md) | Render parity — verify `Sandbox.image`, `409 image_in_use`, and execution endpoints on REST, GraphQL, and MCP — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — async-create delete/in-use/executions and suspend/resume lineage regressions — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t007 |

## Definition of done

- Deleting a sandbox group (or purging a workspace) while an async sandbox create is still unlisted marks the creating record terminated so late `finishCreate` settlement calls `endCreate` instead of stranding a live billed orphan.
- Calling `delete-sandbox-build` (REST, GraphQL, or MCP) while a sandbox is still `creating` from that build — or after a sandbox created from that build has been suspended, resumed, and snapshotted — returns Render's `409 image_in_use` naming the dependent sandbox or snapshot.
- `ListExecutions`, `GetExecution`, and `StopExecution` against an unlisted `creating` sandbox resolve the sandbox (empty list / execution not found) rather than answering `404 SANDBOX_NOT_FOUND`, while enforcing `agentSessionGate`.
- `Sandbox.image` on REST, GraphQL, and MCP never exposes `*.svc` / `snap-gen<N>` internal Zot addresses after suspend/resume; it continues reporting the original `sbb-…`, `snp-…`, or template image.
- `cd lego/backend && go test ./internal/sandbox/... ./internal/store/... ./internal/api/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, Render Sandboxes, item 1), double-checked against `origin/main` `4e80ab24e5` and Render's Sandboxes docs; absorbs [`w34-routine/522`](../../../w34-routine/done/522.md), [`w34-routine/140`](../../../w34-routine/done/140.md), [`w34-routine/491`](../../../w34-routine/done/491.md), and the remaining open `executionsTarget` half of [`w34-routine/523`](../../../w34-routine/done/523.md) (`CreateSnapshot` at `snapshots.go:408-413` is already fixed).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR104](../../../../docs/ADR104-sandbox-render-parity.md), and [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) (*The create's answer*, *Render sandbox groups and snapshots*, *Render sandbox execution history*, *Render sandbox execution stop*, *`buildId`/`buildName`*, *Render SDK's typed sandbox errors (`ImageInUseError`)*).
- **Expected outcome:** Async sandbox creates and suspend/resume preserve Render's `409 image_in_use` contract, never leak internal Zot registry DNS to tenants, never strand billed orphan pods on group delete, and stop returning false `404`s on execution queries.
- **Why now:** `w22/m791` (async creates) and `w22/025` (snapshot lineage) are live on production, so these lifecycle holes are active tenant-facing parity and billing regressions today.
- **Render parity task:** included (`t005`) because REST, GraphQL, and MCP `Sandbox.image`, `delete-sandbox-build`, and execution endpoints change.
