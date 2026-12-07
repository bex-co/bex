# w2 · m811 — Project & environment deletion safety, authorization ordering, and cascade permission parity

**Worker:** worker2 **Goal:** enforce ACL-bearing Admin authorization ahead of `409` conflict checks on project and environment deletion, gate cascading deletes on child resource-family API-key permissions, and stop `DELETE /v1/projects/{id}` and Blueprint reclaim from ignoring direct project members or project-scoped build sources. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Enforce ACL-bearing Admin `RelCanManage` ahead of `409 LAST_ENVIRONMENT`, `ENVIRONMENT_NOT_EMPTY`, `PROJECT_NOT_EMPTY`, and `default_sandbox_group_not_deletable` checks in project and environment delete paths (`w31/488`, `w31/493`) — **DONE** | 1h | — |
| [t002](done/t002.md) | Enforce child resource-family scoped API-key grants (`services.manage`, `postgres.manage`, `keyvalue.manage`) ahead of cascading deletes in `environments.Service.Delete` and `projects.Service.Delete` (`w31/059`) — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Account for direct project members and project-scoped build sources (`apps.scope_project_id`) in `projects.Service.DeleteIfEmpty`, `Delete`, and `PGStore.ReclaimEmptyBlueprintGroupings` (`w31/309`) — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 4h25m**.

## Definition of done

- A non-Admin Developer targeting a protected, network-isolated, or IP-restricted environment via REST `DELETE /v1/environments/{id}`, REST `DELETE /v1/projects/{id}`, GraphQL `deleteEnvironment`/`deleteProject`, or MCP `delete_environment`/`delete_project` receives `403 FORBIDDEN` (recording a denied audit row) rather than leaking `409 LAST_ENVIRONMENT`, `409 ENVIRONMENT_NOT_EMPTY`, `409 PROJECT_NOT_EMPTY`, or `409 default_sandbox_group_not_deletable`.
- For an authorized Admin, Render's `409` refusal precedence (`LAST_ENVIRONMENT` → occupancy → `default_sandbox_group_not_deletable`) is preserved on every surface.
- A scoped API key holding only `projects: read_write` (without `services: read_write`, `postgres: read_write`, or `key_value: read_write`) is refused `403 api_key_permission_denied` before any child resource is deleted when attempting a cascading delete of an occupied project or environment; empty project/environment deletes remain allowed.
- `DELETE /v1/projects/{id}` returns `409 PROJECT_NOT_EMPTY` when direct project members or project-scoped build sources remain, and `PGStore.ReclaimEmptyBlueprintGroupings` leaves projects scoping build sources intact.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-06), verified at `HEAD` `d446abdd13`; promotes and absorbs [w31/059](../../../w31/done/059.md), [w31/309](../../../w31/done/309.md), [w31/488](../../../w31/done/488.md), and [w31/493](../../../w31/done/493.md).
- **Goal linkage:** ADR008 § Render parity first ([docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) § Projects & environments) and [docs/ADR032-environments.md](../../../../docs/ADR032-environments.md).
- **Expected outcome:** Project and environment deletion enforces Admin and scoped-key boundaries before leaking state or destroying child resources, and REST empty-only deletion cannot orphan direct members or project-scoped build sources.
- **Why now:** `w1/181` and `w22/030` placed `409` state checks ahead of the ACL Admin gate, and `w31/059` is a live scoped API-key privilege escalation allowing `projects: read_write`-only keys to destroy services and datastores.
- **Render parity:** included — touches REST, GraphQL, and MCP project/environment delete contracts and refusal ordering.
