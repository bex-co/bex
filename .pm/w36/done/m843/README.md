# w36 · m843 — Managed Postgres wire-contract, MCP response shape, deferred write-audit integrity, and input-validation parity

**Worker:** worker36 **Goal:** Align Managed Postgres MCP mutation response shapes, deferred write-audit logging, strict empty-string rejection, validator error sanitization, and authz-before-validation ordering across REST, GraphQL, and MCP. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                                                                          | est | depends_on             |
| ---- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ---------------------- |
| t001 | Wrap `Failover`, `setSuspended`, `Recover`, `DeletePostgres`, `AcknowledgeUpgrade`, and `ExecuteQuery` (`allowWrites: true`) with `core.WithDeferredAllowedWriteAudit` — **DONE**                              | 45m | —                      |
| t002 | Return `renderOnePostgres` (`renderPostgres` with nested `owner`) from MCP Postgres mutation tools (`update_postgres`, `suspend_postgres`, `resume_postgres`, `restart_postgres`, `recover_postgres`) — **DONE** | 30m | —                      |
| t003 | Reject explicit empty string `""` for Postgres `version` (`mcputil.NumberOrString`) and `connectionPool` (pointer-backed `ConnectionPool` + `resolvePooler`) across MCP, REST, and GraphQL — **DONE**          | 45m | —                      |
| t004 | Stop echoing arbitrary untrusted caller input verbatim in Postgres validator errors, `CodedError.Params`, and GraphQL `extensions` — **DONE**                                                                  | 40m | t003                   |
| t005 | Enforce authz-before-validation across Postgres mutation and log entrypoints (`MCP update_postgres`, `REST POST /v1/postgres/{id}/recovery`, `REST PATCH /v1/postgres/{id}`, and `MCP/REST/GQL` logs) — **DONE** | 1h  | —                      |
| t006 | Render parity — **DONE**                                                                                                                                                                                       | 25m | t001, t002, t004, t005 |
| t007 | Simplify — **DONE**                                                                                                                                                                                            | 20m | t006                   |
| t008 | Test coverage — **DONE**                                                                                                                                                                                       | 35m | t006, t007             |
| t009 | Closeout — **DONE**                                                                                                                                                                                            | 15m | t008                   |

## Definition of done

- Refused `Failover`, `Suspend`/`Resume`, `Recover`, `DeletePostgres`, `AcknowledgeUpgrade`, and `ExecuteQuery(allowWrites: true)` calls record zero `"status": "success"` audit rows across MCP, REST, and GraphQL.
- `update_postgres`, `suspend_postgres`, `resume_postgres`, `restart_postgres`, and `recover_postgres` return the same `renderPostgres` top-level shape (including nested `owner`) as `get_postgres`, `create_postgres`, and REST.
- Explicit `version: ""` returns `400 POSTGRES_VERSION_UNKNOWN` (never defaults to `"18"`) and explicit `connectionPool: ""` returns `400 POSTGRES_CONNECTION_POOL_UNKNOWN` (never silently no-ops) across MCP, REST, and GraphQL, while omitted fields retain their defaults/no-op behavior.
- Postgres validator errors (`unknownPostgresVersionError`, `unknownConnectionPoolError`, `checkReadReplicaNames`, `AcknowledgeUpgrade`, `reservedIdentifierError`) never echo raw untrusted caller values into messages, `params`, or GraphQL `extensions`.
- Unauthorized or foreign-workspace callers sending invalid bodies/params to `MCP update_postgres`, `POST /v1/postgres/{id}/recovery`, `PATCH /v1/postgres/{id}`, and Postgres log endpoints receive `403`/`404` before input validation runs.
- `cd lego/backend && go test ./internal/postgres/... ./internal/mcputil/... ./internal/api/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs [`w34-routine/176`](../../../w34-routine/done/176.md), [`457`](../../../w34-routine/done/457.md), [`531`](../../../w34-routine/done/531.md), and the Postgres slices of [`w34-routine/114`](../../../w34-routine/done/114.md), [`128`](../../../w34-routine/done/128.md), [`145`](../../../w34-routine/145.md), [`182`](../../../w34-routine/done/182.md), [`204`](../../../w34-routine/done/204.md), [`208`](../../../w34-routine/208.md), [`224`](../../../w34-routine/done/224.md), [`424`](../../../w34-routine/done/424.md), and [`530`](../../../w34-routine/done/530.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), three-adapter wire-contract uniformity ([ADR006](../../../../docs/ADR006-bex-api.md)), and audit-log integrity.
- **Expected outcome:** Every Managed Postgres verb shares one consistent Render wire shape on MCP, truthful audit logging, strict empty-string validation, sanitized error payloads, and leak-free authz-before-validation ordering.
- **Why now:** False `"status": "success"` audit rows on refused destructive verbs undermine compliance audit logs, and `version: ""` / `connectionPool: ""` silently launch or ignore invalid caller intent on `origin/main` (`3c3d96bc3d`).
- **Render parity task:** Included (`t006`) because this milestone changes REST, GraphQL, and MCP wire shapes, error contracts, and audit logging.
