# w37 · m949 — Creating or deleting a project records its environments' events, as Render's audit log does

**Worker:** worker37 **Goal:** A project create records a `CreateEnvironmentEvent` for each environment it creates beside its `CreateProjectEvent`, and a project delete records a `DeleteEnvironmentEvent` for each environment it removes beside its `DeleteProjectEvent`, as render.com/docs/audit-logs says. **Status:** in progress (t001–t003 and t005–t007 done; t004 and t008 left)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A project create records a `CreateEnvironmentEvent` for each environment it creates](done/t001.md) — **DONE** | 30m | — |
| t002 | [A project delete records a `DeleteEnvironmentEvent` for each environment it removes](done/t002.md) — **DONE** | 45m | — |
| t003 | [Ledger and the event inventory](done/t003.md) — **DONE** | 20m | t001, t002 |
| t004 | [Live check on dev-37](t004.md) | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

## Definition of done

1. On `dev-37`, `POST /v1/projects` with two environments records one `CreateProjectEvent` and two `CreateEnvironmentEvent` rows, each environment row naming its environment. GraphQL `createProject` and MCP project creation record the same.
2. Render's REST delete of that project once empty (`DELETE /v1/projects/{id}`, `projects.Service.DeleteIfEmpty`) records two `DeleteEnvironmentEvent` rows and one `DeleteProjectEvent`, and so does the cascading delete GraphQL and MCP use (`projects.Service.Delete`). All of them appear in the REST list, GraphQL `auditLogs` and the CSV export.
3. A create or delete that is refused records none of them (tests).
4. `docs/render-artifacts/audit-logs-api.md`, the ADR018 Audit logs row and ADR006 § Audit log describe the environment rows; `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (the workspace audit log), 2026-12-10, item 3, verified against `origin/main@933fe620c7` the same day. A new finding: `scripts/pm-search.py` finds no board item for `CreateProjectEvent` or `DeleteEnvironmentEvent` companions.
- **Render:** [render.com/docs/audit-logs](https://render.com/docs/audit-logs) (read 2026-12-10): `CreateProjectEvent` "is always accompanied by one `CreateEnvironmentEvent` event", and `DeleteProjectEvent` is "always accompanied by at least one `DeleteEnvironmentEvent`". Render's `POST /projects` (`projectPOSTInput` in the pinned OpenAPI) requires an `environments` array, so one create can make several environments.
- **Verified in code:** `CreateWithEnvironments` records one row (`lego/backend/internal/projects/service.go:450-458`). The environments it creates inside the project's transaction (`g.CreateEnvironment`, `:553`) record nothing. `Delete` and `DeleteIfEmpty` record one project row (`:648-657`, `:932-948`) after `s.Store.DeleteProject` (`:893`) cascades the environments away; the environments record nothing. REST, GraphQL and MCP all create through `CreateWithEnvironments` (`projects/rest.go:172`, `graphql.go:146`, `mcp.go:117`). REST deletes through `DeleteIfEmpty` (`rest.go:208`); GraphQL and MCP delete through `Delete` (`graphql.go:202`, `mcp.go:137`). `audit/service.go:261-270` already maps the environment verbs to Render's names.
- **Decision state:** Two choices here are recommendations under ADR008, not user decisions, and not verified against Render: one row per environment created or removed (Render's "one" matches its dashboard creating one environment), and environment rows after the project row on create and before it on delete. A read-only capture of Render's log ([w10/002](../../w10/blocked/002.md)) would settle both.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the Audit logs row of [ADR018](../../../docs/ADR018/identity-workspaces-account.md); [audit-logs-api.md](../../../docs/render-artifacts/audit-logs-api.md), whose project and environment event rows say "recorded" with no caveat.
- **Expected outcome:** An auditor sees every environment a project brought with it or took with it, as a Render workspace's log shows.
- **Why now:** `f57cf58da2` (2026-12-10) made every project create carry at least one environment, as Render's does, so every create now makes environments the log does not show.
- **Render parity:** Included: the REST, GraphQL and MCP project verbs, and the dashboard's Audit Log table and CSV export.
