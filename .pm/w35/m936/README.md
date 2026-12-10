# w35 · m936 — Cron job ids use Render's `crn-` prefix

**Worker:** worker35 **Goal:** a new cron job's id has Render's `crn-` shape on every surface, so Terraform, the Render CLI and MCP agents classify it as they do on Render **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Mint `crn-` ids for new cron jobs | 90m | — |
| [t002](t002.md) | Accept `crn-` wherever a service id comes in | 120m | t001 |
| [t003](t003.md) | Dashboard: `crn-` links and id checks | 45m | t002 |
| [t004](t004.md) | MCP: Render's cron id wording, and `create_cron_job` points to `trigger_deploy` | 30m | t002 |
| [t005](t005.md) | Contract tests, ADR020 and the ledger | 60m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

## Definition of done

- A cron job created after this ships reads `crn-…` on REST, GraphQL, MCP, webhooks, events, audit and the dashboard, and inside its runs as `RENDER_SERVICE_ID`.
- Existing cron jobs keep their `srv-` ids and keep working everywhere.
- MCP's `create_cron_job` no longer points agents at `restart_service`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../docs/ADR018/services-lifecycle.md)).
- **Open decision:** keeping existing cron jobs on `srv-` (rather than re-iding them) is the proposal's recommendation, resting on id immutability and Render parity first; it is not a user decision.
- **Expected outcome:** Render clients see Render's cron id shape; scripts and agents that route by prefix stop misclassifying bex cron jobs.
- **Why now:** most of the value is for IaC and agent clients that classify ids by prefix; it is the largest of the five cron items, so it is scheduled last.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: Terraform provider `internal/provider/cronjob/resource/testdata/docker_cassette.yaml` (`"id":"crn-d0ibji4funbc73fd4h30"`), render-oss/cli `pkg/validate/id.go` (`IsCronJobID`) and `pkg/resource/service.go` (client-side "cron jobs cannot be restarted"), render-mcp-server `pkg/service/tools.go` ("starts with crn-"), all read 2026-12-10.
- bex: see t001 and t004 Context.
