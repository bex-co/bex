# w4 · m728 — A Free web service's Metrics page shows Render's Application Metrics upgrade card instead of its CPU and memory charts

**Worker:** worker4 **Goal:** a Free web service's Metrics page matches Render's: Application Metrics is a greyed upgrade card, and the cards Render keeps on Free stay. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's Free Metrics card and what stays visible | 30m | — |
| [t002](t002.md) | A Free web service's Metrics page shows Render's upgrade card in place of Application Metrics | 1h15m | t001 |
| [t003](t003.md) | Eight locales, and a walk on dev-4 and production | 45m | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, about 3h45m**.

## Definition of done

1. A Free web service's Metrics page shows Render's "Application Metrics" card with greyed mock Memory and CPU charts, "Upgrade to any paid compute plan to view application metrics like memory and CPU usage." and an Upgrade button to Compute, and sends no CPU or memory query.
2. A paid service's Metrics page, and a suspended paid service's, are unchanged; the cards t001 records as kept on Free stay.
3. REST, GraphQL and MCP metric reads are unchanged, and ADR018 § Metrics records that Render's API answer for a Free service is unverified.
4. All eight locales; walked at 1440 and 390 px (t003).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-11-30 (the aspect: the Free compute plan — what Render refuses, tells and withholds on a Free instance, as [render.com/docs/free](https://render.com/docs/free) and Render's public dashboard bundle, entry `index-D5V4ZgbE.js` read 2026-11-30 without sign-in, show), filed by `/pmx them to w4` at `origin/main` `3cf8c29a61`, item 5.
- **Evidence:** Render's `ServiceMetrics-*.js` chunk (`hasAppMetrics` gates the real card; `isFree` renders `Lt`, quoted in t001). bex's `application-metrics-card.tsx` shows Free services' real CPU and memory, a difference ADR018 § Metrics does not record.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the Metrics page of a Free service reads as Render's does.
- **Why now:** the difference is unrecorded and unsigned; Free users are the largest new group since signup opened (2026-11-21).
- **This removes something Free users see today.** Hiding a Free service's CPU and memory charts is the proposal's recommendation under ADR008 (not a user decision); the user may instead sign off keeping them in ADR018 § Metrics, which retires this milestone.
- **Render parity task:** included (t004): the dashboard changes; REST, GraphQL and MCP do not.
