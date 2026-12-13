# w35 · m936 — Cron job ids use Render's `crn-` prefix

**Worker:** worker35 **Goal:** a new cron job's id has Render's `crn-` shape on every surface, so Terraform, the Render CLI and MCP agents classify it as they do on Render **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Mint `crn-` ids for new cron jobs — **DONE** | 90m | — |
| [t002](done/t002.md) | Accept `crn-` wherever a service id comes in — **DONE** | 120m | t001 |
| [t003](done/t003.md) | Dashboard: `crn-` links and id checks — **DONE** | 45m | t002 |
| [t004](done/t004.md) | MCP: Render's cron id wording, and `create_cron_job` points to `trigger_deploy` — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Contract tests, ADR020 and the ledger — **DONE** | 60m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

## Definition of done

- A cron job created after this ships reads `crn-…` on REST, GraphQL, MCP, webhooks, events, audit and the dashboard, and inside its runs as `RENDER_SERVICE_ID`.
- Existing cron jobs keep their `srv-` ids and keep working everywhere.
- MCP's `create_cron_job` no longer points agents at `restart_service`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../../docs/ADR018/services-lifecycle.md)).
- **Open decision:** keeping existing cron jobs on `srv-` (rather than re-iding them) is the proposal's recommendation, resting on id immutability and Render parity first; it is not a user decision.
- **Expected outcome:** Render clients see Render's cron id shape; scripts and agents that route by prefix stop misclassifying bex cron jobs.
- **Why now:** most of the value is for IaC and agent clients that classify ids by prefix; it is the largest of the five cron items, so it is scheduled last.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: Terraform provider `internal/provider/cronjob/resource/testdata/docker_cassette.yaml` (`"id":"crn-d0ibji4funbc73fd4h30"`), render-oss/cli `pkg/validate/id.go` (`IsCronJobID`) and `pkg/resource/service.go` (client-side "cron jobs cannot be restarted"), render-mcp-server `pkg/service/tools.go` ("starts with crn-"), all read 2026-12-10 and re-verified against pinned `render-oss/cli@v1.1.3-0.20261209200100-87602d9d18fc` on 2026-12-13.
- bex: see t001 and t004 Context.

## Render parity audit (t006, 2026-12-13)

| Surface | Checked against Render (Terraform cassette, pinned `render-oss/cli`, `render-mcp-server`) | Result |
| --- | --- | --- |
| Minting (`id.CronJob`, `store.ServiceIDKind`, `apps.Service`) | New cron jobs created over REST `POST /v1/services`, GraphQL `createService`, MCP `create_cron_job`, Blueprint apply, and Terraform mint `crn-<20-char xid>` with `dashboardUrl` `…/cron/crn-…`; web/private/worker/static services keep `srv-`, and existing `srv-` cron jobs keep their immutable ids and keep resolving everywhere | Parity (`id_test.go`, `cron_job_id_pg_test.go`, `cron_job_id_test.go`, `cron_job_id_contract_test.go`) |
| Service-id boundaries & SQL (`api`, `apps`, `envgroups`, `environments`, `jobs`, `metrics`, `notifications`, `oidcissuer`, `savedsearch`, `store`, migration `0418`) | Every service-id parser/validator accepts `{srv, crn}` (`id.IsServiceKind` / `id.IsServiceID`) and rejects malformed or wrong-kind ids; `push_notifications_resource_check` and `bex_index_audit_service_event` handle `crn-` alongside `srv-` while keeping `legacy_match` closed to `crn-` targets | Parity (`cli_workspace_test.go`, `mcp_resource_workspace_test.go`, `links_by_id_test.go`, `remove_by_resource_test.go`, `jobs/service_test.go`, `render_contract_test.go`, `push_policy_test.go`, `verify_test.go`, `document_test.go`, `push_deliveries_test.go`, `cron_job_id_pg_test.go`) |
| Runtime env (`lego/types/renderenv`, `lego/operator`) | `RENDER_SERVICE_ID` reads `bex.co/app-id` directly, exposing `crn-…` inside new cron runs and `srv-…` inside legacy cron runs | Parity (`renderenv_test.go`, `platform_env_test.go`) |
| Webhooks & Events (`webhooks`, `events`, REST `/v1/services/{id}/events`, `/v1/events/{eventId}`) | Cron run events and webhook deliveries carry `serviceId: crn-…` for new crons and `srv-…` for legacy crons | Parity (`webhooks/service_test.go`, `cron_job_id_contract_test.go`) |
| MCP cron tools (`apps/mcp.go`, `build_sources*.go`, `environments/mcp.go`, `projects/mcp.go`, `logs/mcp.go`, `metrics/mcp.go`) | `create_cron_job` describes `crn-` and points to `trigger_deploy` (never `restart_service`), and `run_cron_job`, `list_cron_job_runs`, `get_cron_job_run`, `cancel_cron_job_run` document `serviceId` as starting with `crn-` | Parity (`cron_job_id_contract_test.go`, `createowner_test.go`) |
| Pinned CLI (`render-oss/cli@v1.1.3-0.20261209200100-87602d9d18fc`) | `validate.IsCronJobID` / `looksLikeServiceID` address `crn-` directly (`deploys create`, `services delete`); `bex restart crn-…` refuses client-side (`"cron jobs cannot be restarted"`, 0 HTTP calls); interactive pickers calling upstream `resource.GetResource` have no `crn-` branch and answer `"unknown resource type"` on Render and bex alike (parity, not a regression) | Parity (`lego/cli/cron_job_id_contract_test.go`, `docs/cli-compatibility-checklist.md`) |
| Dashboard & Mobile (`push-policy.ts`, `webhook-deliveries-card.tsx`, `render-alias.ts`, `mobile/` deep links & deploy eligibility) | `/cron/crn-…` and `/resource/crn-…` resolve cleanly; push override validation accepts `crn-`, deleted webhook rows show `(deleted)` for `crn-`, and mobile deep links / deploy actions accept `crn-` | Parity (`push-policy.test.ts`, `webhook-deliveries-card.test.tsx`, `render-alias.test.ts`, `mobile` unit tests) |

## Simplify pass (t007, 2026-12-13)

- Added `id.IsServiceID(s)` and a zero-alloc prefix/length guard in `id.Is`, replacing 6 repeated `KindOf` + `IsServiceKind` checks (and deleting private `envgroups.isServiceID`) and using `ids.IsServiceKind` in `environments.memberOwner` and `metrics.datastoreKindFor`.
- Unified the duplicated MCP metrics resource-prefix dispatch into `metricsResourcePrefixKind` in `lego/backend/internal/api/mcp_workspace.go`, short-circuited `withCLIWorkspace` before id parsing, fixed `CreateApp`'s split godoc in `store.go`, and switched migration `0418`'s `push_notifications_resource_check` `ALTER TABLE` to a single combined `DROP`/`ADD ... NOT VALID` statement to avoid a full-table scan under `ACCESS EXCLUSIVE`.
- Deduplicated mobile's service-id check by reusing `validServiceDeepLink` in `deploy-action-eligibility.ts`, reused existing test helpers (`do`/`gql`, `runBexAgainst`, `validPushNotificationForTest`), added concurrency guards + `t.Parallel()` to the CLI contract test, and added a real negative `legacy_match` exclusion test in `cron_job_id_pg_test.go`.
