# w33 · m1049 — Enforce Render's `Billing` role and scoped API-key visibility boundaries on cron runs, one-off jobs, and running instances across REST, GraphQL and MCP

**Worker:** worker33 **Goal:** seal the remaining `RelCanViewActivity`, `KeyWorkspaceMembers`, and `KeyDeploysView` leaks on service, cron-run, one-off-job, and instance reads so Render's `Billing` role and scoped API keys never read activity, member emails, or deploy IDs through secondary endpoints. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Gate `AppView.Runs` / `LastSuccessfulRunAt` and `jobs.Service.{List,Get}` (including REST, GraphQL, and MCP adapters) on `core.RelCanViewActivity` — **DONE** | 45m | — |
| t002 | Gate `apps.Service.withCronRunActors` member emails on `core.KeyWorkspaceMembers` — **DONE** | 30m | t001 |
| t003 | Gate `ServiceInstanceDeployView.DeployID` in `ListInstanceDeploys` on `core.RelCanViewActivity` and `core.KeyDeploysView` — **DONE** | 30m | — |
| t004 | Render parity — verify `Billing` role and scoped API-key boundaries across REST, GraphQL, and MCP — **DONE** | 25m | t001, t002, t003 |
| t005 | Simplify — run `/simplify` over changed apps and jobs authorization code — **DONE** | 20m | t004 |
| t006 | Test coverage — verify role-matrix and scoped-key tests fail pre-fix and pass all suites — **DONE** | 25m | t005 |
| t007 | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- A `Billing` member calling `apps.Service.{Get,List}` (REST `GET /v1/services[/{id}]`, GraphQL `service`/`services`, MCP `get_service`/`list_services`) receives service catalog metadata with `Runs` omitted/empty, `LastSuccessfulRunAt` empty, and zero `ActorEmails.LookupEmails` calls; `jobs.Service.{List,Get}` (and their REST/GraphQL/MCP adapters) return `403 FORBIDDEN` to `Billing`.
- A scoped API key lacking `core.KeyWorkspaceMembers` (`View workspace members`) receives empty `triggeredBy` / `canceledBy` (with zero `CronRunActors` / `LookupEmails` calls, failing closed on grant-read error) across `get_service`, `list_cron_job_runs`, `get_cron_job_run`, `run_cron_job`, and `cancel_cron_job_run` on REST, GraphQL, and MCP.
- A `Billing` member or a scoped API key lacking `core.KeyDeploysView` (`deploys: read`) calling GraphQL `Query.serviceInstances` (`apps.Service.ListInstanceDeploys`) receives instance `{id, createdAt, status}` with `deployId: null` and zero `DeployIDByGeneration` lookups.
- Admin, Developer, and Viewer human sessions and keys carrying the required grants continue receiving full `Runs`, actor emails, one-off job history, and `deployId`.
- `cd lego/backend && go test ./internal/apps/... ./internal/jobs/... ./internal/api/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, item 2), verified against Render's role table ([team-members-roles-2026-11-23.md](../../../../docs/render-artifacts/team-members-roles-2026-11-23.md)), Render's API key permissions ([render.com/docs/api-keys](https://render.com/docs/api-keys)), and `origin/main` `7fe1164001`; transfers [w34-routine/256](../../../w34-routine/done/256.md), [w34-routine/454](../../../w34-routine/done/454.md), and [w34-routine/247](../../../w34-routine/done/247.md) from `w34-routine`.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR024](../../../../docs/ADR024-members.md) — completes [ADR018/identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md) (**Workspace members & roles**, `w9-routine/m621`, and **API-key management**, `w9-routine/m496`, `w1/m756`, `w33/m974`).
- **Expected outcome:** No `Billing` member or narrowly scoped API key can read cron runs, one-off jobs, member emails, or live deploy IDs through secondary service/instance endpoints after being denied on primary activity/member/deploy endpoints.
- **Why now:** One-off jobs (`w6/m998`–`m1001`) and scoped-key parity (`w33/m974`) just landed; all three leaks are verified live on `origin/main` `7fe1164001` (including the new adapter-level `AuthorizeAppAs` sites in `jobs/{rest,graphql,mcp}.go`).
- **Render parity closing task:** Included (`t004`) because this milestone enforces customer-facing role and API-key visibility boundaries across REST, GraphQL, and MCP.
