# w4 · m725 — Creating a Free web service after the workspace's Free instance hours are spent is refused, as Render refuses it

**Worker:** worker4 **Goal:** a workspace whose Free instance hours for the month are spent cannot create a Free web service on any surface, and the dashboard says so in Render's words, instead of creating it, building it and suspending it minutes later. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Refuse a Free web service create once the month's Free instance hours are spent | 1h | — |
| [t002](t002.md) | The same refusal for a plan change to Free and a Blueprint that would create a Free web service | 1h | t001 |
| [t003](t003.md) | The create page shows Render's sentence for the refusal, in eight locales | 45m | t001 |
| [t004](t004.md) | Live check on dev-4 with a tiny Free hours budget | 45m | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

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
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); the Free tier's limits ([ADR030](../../../docs/ADR030-pricing.md) §10).
- **Expected outcome:** a workspace out of Free hours is told at create time, and no longer gets a service that builds, spends pipeline minutes and is suspended as "Free usage limit reached" minutes later.
- **Why now:** signup is open (2026-11-21), so more workspaces reach the 750-hour budget, and each create after it spends pipeline minutes for nothing.
- **Open decision, recorded as the proposal's recommendation (not a user decision):** Render's behavior for a plan change to Free and for a Blueprint create with the budget spent is unverified; t002 refuses both for consistency with t001 and with bex's resume refusal.
- **Render parity task:** included (t005): REST, GraphQL, MCP and the dashboard change.
