# w4 · m725 — Creating a Free web service after the workspace's Free instance hours are spent is refused, as Render refuses it

**Worker:** worker4 **Goal:** a workspace whose Free instance hours for the month are spent cannot create a Free web service on any surface, and the dashboard says so in Render's words, instead of creating it, building it and suspending it minutes later. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Refuse a Free web service create once the month's Free instance hours are spent — **DONE** | 1h | — |
| [t002](done/t002.md) | The same refusal for a plan change to Free and a Blueprint that would create a Free web service — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The create page shows Render's sentence for the refusal, in eight locales — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Live check on dev-4 with a tiny Free hours budget — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 4h45m**.

## Definition of done

1. With the workspace's month-to-date Free instance hours at or over the budget, a Free web service create on REST, GraphQL and MCP answers 400 `FREE_INSTANCE_HOURS_EXHAUSTED` with a message containing "free tier usage quota has been exhausted", and no App, build or deploy exists afterwards.
2. A plan change to Free and a Blueprint that would create a Free web service are refused the same way (t002, the proposal's recommendation).
3. The dashboard create page shows "You have reached your free instance usage limit for this month. Please select a paid compute plan to continue." in all eight locales.
4. Paid creates, Free static sites and creates with hours left are unchanged; the next month's creates pass.
5. Verified live on dev-4 (t004).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-11-30 (the aspect: the Free compute plan — what Render refuses, tells and withholds on a Free instance, as [render.com/docs/free](https://render.com/docs/free) and Render's public dashboard bundle, entry `index-D5V4ZgbE.js` read 2026-11-30 without sign-in, show), filed by `/pmx them to w4` at `origin/main` `3cf8c29a61`, item 1.
- **Evidence:** Render's create page maps the server's "free tier usage quota has been exhausted" error to "You have reached your free instance usage limit for this month. Please select a paid compute plan to continue." (bundle chunks `NewServiceSourceCode-*.js` and `logout-*.js`). bex's `Service.Create` (`lego/backend/internal/apps/service.go:2452`) never checks the budget; only resume does (`free_hours.go:105`), and the sweeper suspends a new Free service up to five minutes later (`freehours/freehours.go:91-95`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); the Free tier's limits ([ADR030](../../../../docs/ADR030-pricing.md) §10).
- **Expected outcome:** a workspace out of Free hours is told at create time, and no longer gets a service that builds, spends pipeline minutes and is suspended as "Free usage limit reached" minutes later.
- **Why now:** signup is open (2026-11-21), so more workspaces reach the 750-hour budget, and each create after it spends pipeline minutes for nothing.
- **Open decision, recorded as the proposal's recommendation (not a user decision):** Render's behavior for a plan change to Free and for a Blueprint create with the budget spent is unverified; t002 refuses both for consistency with t001 and with bex's resume refusal.
- **Render parity task:** included (t005): REST, GraphQL, MCP and the dashboard change.

## Live check on dev-4 (t004, 2026-12-01 05:00–05:08 UTC)

bex-api rebuilt from the working tree and restarted with `BEX_FREE_INSTANCE_HOURS=0.01` (36 seconds) through `BEX_FREE_INSTANCE_HOURS=0.01 bash scripts/dev-env.sh 4 up`, in workspace `tea-dc757mhjg4r6q2ck20qg` (disposable), the workspace of a throwaway Kratos user registered and email-verified through dev-4's Mailpit.

1. **Spent the budget for real:** a Free web service `spend` (`docker.io/traefik/whoami:latest`) ran from 04:58; after the 05:00 restart the usage meter's catch-up wrote 105 Free `instance_seconds` for the 04:00 hour, and the sweeper then suspended `spend` as before.
2. **REST** `POST /v1/services` (Free web service): `400`, `"message": "free tier usage quota has been exhausted: this workspace has used its Free instance hours for this month; select a paid compute plan to continue"`, `"params": {"month": "2026-12"}`, no code (Render's operation, w8-routine/411).
3. **GraphQL** `createService(plan: "free")`: the same message, `extensions: {code: FREE_INSTANCE_HOURS_EXHAUSTED, month: 2026-12}`.
4. **MCP** `create_web_service` (`plan: free`): `isError`, `FREE_INSTANCE_HOURS_EXHAUSTED: free tier usage quota has been exhausted: …`.
5. **Dashboard** `/web/new`, Existing Image, Free, Deploy web service: the form shows "You have reached your free instance usage limit for this month. Please select a paid compute plan to continue." above the action bar, no toast, the page stays on `/web/new`.
6. After all four refusals the workspace listed only `spend`. **Paid create** `POST /v1/services` (`plan: starter`): `201`, service `paid`.
7. **Plan change to Free** of `paid`: REST `PATCH /v1/services/{id}` and GraphQL `updateServicePlan` both answer the refusal above. **Blueprint** GraphQL `validateBlueprint` of a file declaring a Free web service: `valid: false`, `FREE_INSTANCE_HOURS_EXHAUSTED` at `services[0].plan`.

Afterwards both services were deleted and bex-api restarted with the default budget.
