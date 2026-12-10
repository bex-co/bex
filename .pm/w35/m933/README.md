# w35 · m933 — bex's own node scale-down and drains no longer kill cron runs or blame the customer

**Worker:** worker35 **Goal:** a cron run is stopped only by its own command, a cancel, a suspend or the 12-hour bound, as on Render, and a platform disruption is reported as one **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Keep the autoscaler from scaling down a node under an active cron run | 40m | — |
| [t002](t002.md) | Report a platform disruption as an eviction, not as the customer's exit code | 45m | — |
| [t003](t003.md) | Render parity | 20m | t001, t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003 |
| [t006](t006.md) | Closeout | 15m | t004, t005 |

## Definition of done

- A node running an active cron run is not removed by the cluster autoscaler.
- A run ended by a platform disruption reads `reason.evicted` on REST, GraphQL and MCP events and in the email, never the customer's exit code or a success.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** long cron runs finish instead of being cut short by bex's own scale-down, and the rare platform interruption is labeled honestly.
- **Why now:** it is small and independent, and every long run on a pool that scales from zero (the larger plans' `bex-tenant-xl`) is exposed today; `deploy/gitops/base/tenant-headroom.yaml` already records the autoscaler evicting a tenant pod in production.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: "Render stops an active run after 12 hours" ([cronjobs](https://render.com/docs/cronjobs), read 2026-12-10); nothing documents a platform cutting a run short.
- bex: see t001–t002 Context.
