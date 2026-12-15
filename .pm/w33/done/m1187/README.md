# w33 · m1187 — Open a matching deploy log line in context

**Worker:** worker33 **Goal:** Inspect the ten minutes on each side of a deploy log match without losing the original search. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Parse and build deploy context links — **DONE** | 30m | — |
| [t002](done/t002.md) | Open fixed context from the deploy row menu — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Find and center the exact record across older pages — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- A search, label or selected non-default type exposes View in context for a timed result on service, static and cron deploys where applicable. The original tab keeps its filters and position.
- The second tab opens the same deploy with text and labels removed, default types and a fixed ±10-minute range. A maximized viewer stays maximized. A deploy-scoped build remains isolated from overlapping builds.
- The target record is marked and centered once, including beyond the first page. A missing or expired target or a failed read cannot cause an endless paging loop or select the wrong row. Existing relative ranges and downloads still work.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 4, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. Render’s `DeployContainer-B-W03I24.js` and `CronJobDeployContainer-5LgZbsvl.js` use the shared explorer. `Logs-CMwHyb-y.js` and `log-filters-Dng1Pow1.js` offer View in context for a narrowed search, open a new tab and identify the record and center time. See the [row menu comparison](../../../../docs/render-artifacts/project-observability.md).
- **bex:** w3-routine/m528/t006 excluded deploys when they lacked search. w4/825 added search. `deploy-log-panel.tsx` now computes `narrowed` but supplies neither a row menu nor a marked key. The two deploy routes accept relative ranges only.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../../docs/ADR018/logs.md), rows “Build logs” and “Log explorer display and shortcuts”.
- **Expected outcome:** A reader can put a matching line beside its surrounding output in a second tab, even when the line is outside the first page.
- **Why now:** The shared row menu and line list already support context. Reusing the current relative-range path would drop the deploy ID and could mix overlapping builds.
- **Render parity:** Included because the deploy page gains a row action and a shareable time window.

## Verification, 2026-12-15

- Rechecked the four [Render dashboard](https://dashboard.render.com/) bundles listed above. The deployed UI code opens a separate tab with the record ID, its center timestamp, a ten-minute interval on each side and the full-screen mode. Cron hides instance IDs. See the [row menu comparison](../../../../docs/render-artifacts/project-observability.md).
- Ran local Chromium against both deploy routes and the real deploy log viewer. The fixture supplied service and deploy data, simulated Apollo replies with an overlapping build and recorded stream requests. At 1280 × 844 and touch-emulated 390 × 844, selected Build logs alone on a service, submitted text for a static site and used a level on a cron job. The original tab retained the query, visible lines and scroll position. The new tab kept the path and full-screen preference, cleared narrowing, restored the applicable types and read the fixed UTC bounds without a live subscription. A service-wide preset passes `scope=service` so it can show neighboring builds. A missing or invalid range falls back to the deploy.
- The selected record had a twin with identical text and time. It opened on the third page, within 13 pixels of the center. Manual scrolling stayed put. On both widths, an expired record stopped at the first cursor past its time. A failure or repeated cursor stopped after the first continuation. The viewer retained the available rows and Load older, without marking a different record. No hosted or physical phone check was run.
- The initial 15 failing checks covered the menu, both route validators, the deploy time window and older pages. Review added three failing cases for simultaneous requests, slow source responses and mixed failures. All 414 focused tests pass, including the shared list, downloads, search and paging. Dashboard lint and all 17,887 dashboard tests passed.
- Fourteen Go tests in `lego/backend/internal/logs` passed. They covered overlapping build and pre-deploy output, GraphQL deploy ID, build filters on REST, GraphQL and MCP and equal platform records. The dashboard URL did not change the API contract.
