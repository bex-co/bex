# w35 · m935 — Cron dashboard: Render's Command, Docker Command and Schedule fields, and Render's cron Logs

**Worker:** worker35 **Goal:** a cron job's create form, Settings and Logs present its command, Docker command and schedule the way Render's dashboard does **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | New Cron Job: Render's Command field, and Docker Command under Advanced | 60m | — |
| [t002](t002.md) | Settings → Deploy: Render's Command and Docker Command labels and help | 30m | — |
| [t003](t003.md) | Schedule field: Render's help, placeholder and the header's wording | 45m | — |
| [t004](t004.md) | Cron Logs: no instance tags and no instance filter | 45m | — |
| [t005](t005.md) | Render parity | 20m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- New Cron Job: a native cron shows Render's "Command" field; a Docker/image cron shows Docker Command under Advanced only.
- Settings → Deploy uses Render's Command / Docker Command labels and help.
- The schedule field on both pages shows Render's help and placeholder and previews every schedule in the header's words.
- Cron Logs show no instance tag or instance filter.
- All copy is present in the 8 dashboard locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** creating and editing a cron job reads like Render's dashboard.
- **Why now:** these are the first screens every cron creator sees, and the schedule field's blank preview contradicts the header m643 already aligned.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render bundle (public, read 2026-12-10): `NewServiceSourceCode-BNAaS6mQ.js` (Command field), `index-C1TLYQNg.js` (schedule field help, Docker Command help), `CronJobLogs-7YQfP89i.js` / `CronJobDeployContainer-BbKiHAsy.js` (`shouldDisplayInstanceId:!1`).
- Deferred, needs a signed-in Render walk: cron Settings' section order and whether Render's cron Settings has a Deploy Hook (Render's deploy-hook docs say every service has one; the bundle suggests the cron page does not).
