# w2 · m1063 — A key with Monitoring Read reads log and metric stream settings, as Render's API-key table lists, and every catalog action is required by an operation

**Worker:** worker2 **Goal:** a scoped API key whose grant holds Monitoring Read, and not Workspaces Read, reads the workspace's and its resources' log-stream and metric-stream settings on REST and GraphQL, as Render's table grants "View log forwarding and metrics stream settings" at Monitoring Read; and a test fails on any catalog action no operation requires. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | An operation's key entry can name alternatives, any one of which suffices — **DONE** | 60m | — |
| [t002](done/t002.md) | The stream-settings reads accept Monitoring Read or Workspaces Read — **DONE** | 30m | t001 |
| [t003](done/t003.md) | A census fails on a catalog action no operation requires — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Three keys read and write stream settings on REST and GraphQL — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~3h50m**.

## Definition of done

1. A key granted only Monitoring Read answers `200` on `GET /v1/logs/streams/owner/{ownerId}`, `GET /v1/logs/streams/resource`, `GET /v1/logs/streams/resource/{resourceId}`, `GET /v1/metrics-stream/{ownerId}` and GraphQL `logStreamSettings`, `ownerLogStreamEligability` and `otelIntegrationForOwner`. A key granted only Workspaces Read answers the same. A key with neither (for example Services Read alone) answers `403 api_key_permission_denied` naming both permissions, and the denial is audited.
2. Every stream write (`PUT`/`DELETE` on both REST paths and `/v1/metrics-stream/{ownerId}`, GraphQL `updateLogStream`, `deleteLogStreamSetting`, `createOtelIntegration`, `updateOtelIntegration`, `deleteOtelIntegration`) still needs Workspaces Read & write (`workspace.streams.manage`): a Monitoring-Read-only key gets `403`.
3. A census test fails on any action in `core.KeyPermissionCatalog` that no entry in `keyPermissionOps`, `buildSourceKeyPermissionOps` or `keyGrantPseudoOps` requires, alone or as an alternative. It passes after t002 and fails naming `monitoring.streams` when t002 is reverted.
4. `go test ./...` in `lego/backend` passes, and `make lint` in `lego/operator` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-12, scoped API keys and member roles), item 4, verified the same day against render.com/docs/api-keys and current main (local `271e5ecea1`, `origin/main` `4e80ab24e5`), filed by `/pm` to w2. Dedup: `scripts/pm-search.py` and `git grep` on `origin/main` for `monitoring.streams`, `KeyMonitoringStreams` and "log forwarding" find no open, blocked or done item. Items 1–3 of the same proposal were dropped as already owned: member emails by [w36/010](../../w36/done/010.md), Billing and deploy-id gating by w33/m1049 (filed on `origin/main` in `20dda8b060`), catalog roles by [w36/m1044](../../w36/done/m1044/README.md).
- **Verified in code:** `core.KeyMonitoringStreams` ("View log forwarding and metrics stream settings", `lego/backend/internal/core/keygrant.go:85,221`) is granted by Monitoring Read (`:331`) and required by no entry in `lego/backend/internal/api/key_permission_ops.go`: it is the only one of the catalog's 68 actions no operation requires. The stream reads (`key_permission_ops.go:256,258,265,268,272-274`) need `core.KeyWorkspaceStreams` alone, and `requireKeyGrantChecks` (`api/scope_matrix.go`) passes only when `grant.Allows(need...)` (`core/keygrant.go:511`) holds every listed action. The verbs themselves authorize `core.RelCanView` (`logstreams/service.go:121,290,413-451`), so the creator ceiling is no obstacle.
- **Render evidence (render.com/docs/api-keys, read 2026-12-12):** Monitoring, "Read resource logs, metrics, events, and export settings", lists "View log forwarding and metrics stream settings" 🟢 at Read. Workspaces lists "View log and metric stream settings" 🟢 at Read and at Read & write, and "Update log and metric stream settings" only at Read & write. Either permission therefore permits the read; only Workspaces Read & write permits the write.
- **ADR018 rows:** [Identity, workspaces & account](../../../docs/ADR018/identity-workspaces-account.md) (API-key management); [Logs](../../../docs/ADR018/logs.md) (Log streams); [Metrics](../../../docs/ADR018/metrics.md) (Metric streams).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR024 § An API key carries a chosen set of permissions](../../../docs/ADR024-members.md#an-api-key-carries-a-chosen-set-of-permissions-w9-routinem496).
- **Expected outcome:** a monitoring integration's key, granted Monitoring Read as Render's table suggests for observability tooling, reads where the workspace's logs and metrics are forwarded, as on Render. A catalog action that grants nothing can no longer ship unnoticed.
- **Why now:** log and metric streams shipped in w6/m1003–m1006, so their settings are live, and a Monitoring-scoped key is refused today. The census closes the class beside w36/m1044, which guards the catalog's roles against its verbs; this guards the catalog's actions against the operations.
- **Collision:** w36/m1044 edits the catalog's relations in `core/keygrant.go`. This milestone changes how operations name actions (`api/`), not the catalog; rebase on m1044 if both are open at once.
- **Render parity task:** included (t005). REST and GraphQL key refusals change. MCP has no stream tools, on bex or in Render's MCP server; t005 rechecks upstream. The dashboard key picker already lists the action and is unchanged.

## Outcome (2026-12-13)

Shipped: `keyPermissionAlternatives` (`api/key_permission_ops.go`) and `keyGrantCheck.allows`/`required` (`api/scope_matrix.go`); the seven stream-settings reads accept Monitoring Read or Workspaces Read, writes unchanged; `key_stream_alternatives_test.go` holds the three-key REST and GraphQL proof and `TestEveryCatalogActionIsRequiredByAnOperation`. MCP has no stream tools; Render's MCP server was not re-read offline.
