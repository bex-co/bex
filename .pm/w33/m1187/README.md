# w33 · m1187 — Open a matching deploy log line in context

**Worker:** worker33 **Goal:** Inspect the ten minutes on each side of a deploy log match without losing the original search. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Parse and build deploy context links | 30m | — |
| [t002](t002.md) | Open fixed context from the deploy row menu | 45m | t001 |
| [t003](t003.md) | Find and center the exact record across older pages | 30m | t002 |
| [t004](t004.md) | Render parity | 25m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

## Definition of done

- A search, label or selected non-default type exposes View in context for a timed result on service, static and cron deploys where applicable. The original tab keeps its filters and position.
- The second tab opens the same deploy with text and labels removed, default types and a fixed ±10-minute range. A maximized viewer stays maximized. A deploy-scoped build remains isolated from overlapping builds.
- The target record is marked and centered once, including beyond the first page. A missing or expired target or a failed read cannot cause an endless paging loop or select the wrong row. Existing relative ranges and downloads still work.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 4, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. Render’s `DeployContainer-B-W03I24.js` and `CronJobDeployContainer-5LgZbsvl.js` use the shared explorer. `Logs-CMwHyb-y.js` and `log-filters-Dng1Pow1.js` offer View in context for a narrowed search, open a new tab and identify the record and center time. See the [row menu comparison](../../../docs/render-artifacts/project-observability.md).
- **bex:** w3-routine/m528/t006 excluded deploys when they lacked search. w4/825 added search. `deploy-log-panel.tsx` now computes `narrowed` but supplies neither a row menu nor a marked key. The two deploy routes accept relative ranges only.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../docs/ADR018/logs.md), rows “Build logs” and “Log explorer display and shortcuts”.
- **Expected outcome:** A reader can put a matching line beside its surrounding output in a second tab, even when the line is outside the first page.
- **Why now:** The shared row menu and line list already support context. Reusing the current relative-range path would drop the deploy ID and could mix overlapping builds.
- **Render parity:** Included because the deploy page gains a row action and a shareable time window.
