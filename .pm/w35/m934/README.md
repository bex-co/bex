# w35 · m934 — Cron run duration and billing start when the command starts

**Worker:** worker35 **Goal:** a cron run's billed time and displayed duration count from when its command starts, not from when bex began finding a node and pulling the image **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Operator: record when a run's container actually started | 60m | — |
| [t002](t002.md) | Persist the container start and project run start and duration from it | 60m | t001 |
| [t003](t003.md) | Meter cron run time from the container start | 60m | t002 |
| [t004](t004.md) | Record the basis in ADR030, ADR038 and the ledger | 20m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- A 1-minute run that waited about 3 minutes for a node bills and displays about 1 minute on every surface.
- A run whose container never started bills 0.
- Historical runs read as before.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../docs/ADR018/services-lifecycle.md)).
- **Open decision:** Render does not document exactly where its cron billing clock starts. "Actively running your workload" read as the container start is the proposal's recommendation under Render parity first, not a user decision; the user may sign off or choose otherwise in the ADR018 cron row.
- **Expected outcome:** customers are billed and shown only the time their command actually runs.
- **Why now:** the larger plans' pool scales from zero, so their runs routinely pay for node provisioning and a cold image pull; item 1 relies on a pull-failed run billing nothing.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: "You are only billed for compute when these services are actively running your workload" (render.com/pricing FAQ, cron jobs); "Billing is prorated by the second, based on active running time during a given month" ([cronjobs](https://render.com/docs/cronjobs), read 2026-12-10).
- bex: see t001–t003 Context.
