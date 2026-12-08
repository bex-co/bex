# w36 · m839 — Managed Postgres authorization, protected-environment Admin, OAuth export-class, and scoped API-key parity

**Worker:** worker36 **Goal:** Close every verified Managed Postgres authorization, scoped API-key, protected-environment Admin, OAuth export-class, admin-app ordering, and cross-resource log isolation bypass across REST, GraphQL, and MCP. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                                                                                                     | est | depends_on             |
| ---- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ---------------------- |
| t001 | Enforce scoped API-key grants on SQL write execution (`allowWrites: true`), plaintext user creation (`postgres.credentials.view`), `Query.databaseParameterSpec`, `storageUsage`, and composite `environmentId` on `CreatePostgres`/`Recover` — **DONE** | 45m | —                      |
| t002 | Enforce protected-environment Admin (`PROTECTED_ENVIRONMENT_ADMIN_REQUIRED`) across `CreateCredential`, `DeleteCredential`, `DeleteUser`, `ExecuteQuery`, `Query`, `ListExports`, `Processes`, `TopQueries`, and `Recover`'s source boundary — **DONE** | 55m | t001                   |
| t003 | Enforce `AuthorizeExportClass` / `OpClassMint` and uncached `AuthorizeDatabaseFresh` on `CreateCredential`, `DeleteCredential`, and `DeleteUser` — **DONE** | 40m | t002                   |
| t004 | Gate `postgres.Service.QueryDatabaseLogs` on `ids.KindOf(name) == ids.Postgres` so Postgres log endpoints never serve `srv-` or `red-` logs — **DONE** | 30m | —                      |
| t005 | Reorder `apps.Service.DeployPostgresAdminApp` to check `RelCanCreate` and the protected-environment Admin gate before input validation, conflict lookup, or DB password Secret retrieval — **DONE** | 35m | —                      |
| t006 | Render parity — **DONE** | 25m | t003, t004, t005       |
| t007 | Simplify — **DONE** | 20m | t006                   |
| t008 | Test coverage — **DONE** | 35m | t006, t007             |
| t009 | Closeout — **DONE** | 15m | t008                   |

## Definition of done

- `postgres_credentials: read` API keys cannot execute `allowWrites: true` SQL (`REST POST /v1/postgres/{id}/query` / GQL `executeDatabaseQuery`), `postgres_credentials: write`-only keys cannot mint plaintext passwords via `create_postgres_user` / `POST /v1/postgres/{id}/users` / `createDatabaseUser`, `Query.databaseParameterSpec` requires `KeyPostgresView`, `storageUsage` requires `KeyMonitoringMetrics`, and `CreatePostgres`/`Recover` with `environmentId` require `KeyProjectsMove`.
- Non-Admin Developers on a protected-environment database are refused `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` on `CreateCredential`, `DeleteCredential`, `DeleteUser`, `ExecuteQuery`, `Query`, `ListExports`, `Processes`, `TopQueries`, and `Recover` (including when an explicit unprotected `environmentId` is passed for a protected or isolated source database).
- `CreateCredential`, `DeleteCredential`, and `DeleteUser` enforce `AuthorizeExportClass` / `OpClassMint` and uncached `AuthorizeDatabaseFresh` across REST, GraphQL, and MCP.
- `GET /v1/postgres/{id}/logs`, GraphQL `databaseLogs`, and MCP `get_postgres_logs` reject non-`dpg-` IDs (`srv-`, `red-`) with not-found rather than returning other resources' logs.
- `DeployPostgresAdminApp` enforces `RelCanCreate` and the protected-environment Admin gate before validating `req.App`, listing workspace services, or reading the database credential Secret.
- `cd lego/backend && go test ./internal/postgres/... ./internal/apps/... ./internal/api/... ./internal/core/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs [`w34-routine/068`](../../../w34-routine/done/068.md), [`084`](../../../w34-routine/done/084.md), [`098`](../../../w34-routine/done/098.md), [`107`](../../../w34-routine/done/107.md), [`127`](../../../w34-routine/done/127.md), [`163`](../../../w34-routine/done/163.md), [`217`](../../../w34-routine/done/217.md), [`246`](../../../w34-routine/done/246.md), [`261`](../../../w34-routine/done/261.md), [`263`](../../../w34-routine/done/263.md), [`271`](../../../w34-routine/done/271.md), [`347`](../../../w34-routine/done/347.md), and the Postgres slice of [`w34-routine/061`](../../../w34-routine/done/061.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), three-adapter authorization consistency ([ADR006](../../../../docs/ADR006-bex-api.md)), and protected-environment isolation ([ADR032](../../../../docs/ADR032-environments.md)).
- **Expected outcome:** Eliminates three blocker-severity and ten major-severity Managed Postgres privilege escalations, credential-minting bypasses, protected-environment escapes, and cross-resource log leaks across REST, GraphQL, and MCP.
- **Why now:** `w34-routine/098`, `107`, and `347` are live blocker-severity security bypasses verified on `origin/main` (`3c3d96bc3d`), and the remaining items are live major authorization defects in the same package.
- **Render parity task:** Included (`t006`) because this milestone changes customer-facing REST, GraphQL, and MCP authorization and visibility boundaries.
