# w35 · m932 — A cron run whose image can't be pulled fails within minutes with Image Pull Failed

**Worker:** worker35 **Goal:** an image cron whose image cannot be pulled fails its run within minutes with Render's Image Pull Failed event and notification, instead of hanging 12 hours, blocking the schedule and billing for it **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Operator: fail a cron run whose image cannot be pulled, after the pull grace | 75m | — |
| [t002](t002.md) | bex-api: record Image Pull Failed for the run, end it unsuccessful, and email it | 60m | t001 |
| [t003](t003.md) | Run the periodic image-availability check for image-backed cron jobs | 45m | — |
| [t004](t004.md) | End-to-end check and ledger rows | 45m | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- An image cron whose tag is deleted or whose registry credential is refused ends its next run `unsuccessful` within the pull grace, with one `image_pull_failed` event on REST, GraphQL, MCP and webhooks, and one email.
- The following scheduled slot runs on time.
- The periodic image check raises `image_unavailable` for an active image cron before its next run.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** a cron job's broken image is reported in minutes, the way Render reports it, and stops costing run time.
- **Why now:** this is the costliest cron gap found: today a dead tag or revoked credential leaves a run "In progress" for 12 hours, holds back about 11 hourly slots, bills the whole wait, and sends no event or email. Item 3 (container-start billing) builds on the same run data.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: "In the case of cron jobs, Render pulls the associated image every time the cron job runs… If Render fails to pull an image… an `Image Pull Failed` service event appears on the Render Dashboard… Render also notifies you" ([deploying-an-image](https://render.com/docs/deploying-an-image), read 2026-12-10).
- bex: see t001–t003 Context. Billing counts the stuck time because `queryCronRunSeconds` meters from the Job's start (`lego/backend/internal/usage/service.go`).
