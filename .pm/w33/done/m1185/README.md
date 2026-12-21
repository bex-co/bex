# w33 · m1185 — Submit log searches with Enter

**Worker:** worker33 **Goal:** Keep unfinished text local until the reader submits it, and interpret only fields the current search menu offers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Give the shared search box a submit action — **DONE** | 40m | — |
| [t002](done/t002.md) | Apply submitted text in service, project and datastore viewers — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Use the same action for deploy and Build Source searches — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- Typing and pausing leaves the current log query, URL and stream unchanged. Enter with no highlighted suggestion applies the draft exactly once. Enter on a suggestion selects it without submitting unrelated text.
- Supported fields become chips. Unavailable fields remain searchable text, including `method:GET` on Project Application Logs. Existing chip editing, removal and clear actions still work.
- Service, project, datastore, deploy and Build Source viewers use the same submission semantics. Navigating to another search supersedes any pending draft.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 2, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. [Render log search](https://render.com/docs/logging) describes text and field filters. In `log-filters-Dng1Pow1.js`, typing updates a draft. Enter chooses a highlighted field or submits the text. Escape and Tab dismiss the menu.
- **bex:** `log-search-box.tsx` currently closes on Enter without a selected suggestion. The viewers commit text after 300 ms. Project Application Logs can turn `method:GET` into a chip and then drop it. ADR018 records the delay from w4/m887 without a signed-off exception.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../../docs/ADR018/logs.md), row “Log explorer display and shortcuts”.
- **Expected outcome:** Pausing halfway through a regular expression keeps the current results and live connection. Enter applies the finished expression once.
- **Why now:** The shared control already handles field selection. A single submission event also prevents partial drafts from reaching shared links and remote build searches.
- **Render parity:** Included because search behavior changes across the dashboard.

## Verification, 2026-12-15

- The public [Render dashboard](https://dashboard.render.com/) still served `log-filters-Dng1Pow1.js`. Its change handler stores a draft and Enter chooses a highlighted field or submits. [Render's logging guide](https://render.com/docs/logging) documents the fields and expressions. The separate Tab behavior remains with [w4/856](../../../w4/done/856.md).
- Checked all five dashboard viewers in local Chromium at 1280 × 844 and 390 × 844 using a disposable Apollo fixture and simulated streams. A 500 ms pause with `/[/` left the previous result, history variables, URL callbacks and subscriptions alone. Arrow Down and Enter opened a chip editor and Escape returned to the draft. Submitting a complete regex found the marked line, the invalid expression showed the error, a wildcard recovered, and Enter on empty text restored the full view. Each changed submission made one history read and one live reconnect for the selected log type. The narrow run used touch emulation and the search keyboard hint. No hosted dashboard or physical phone was tested.
- Six cases failed against the original behavior across the service, datastore, project and build panels. Review caught another case where typing `:` inside a regex created a chip. A real keyboard test failed before the correction. The first full run identified six more tests that still relied on the timer. After updating their keyboard interactions, the 486 focused tests pass, including composition, application versus request fields, whitespace, URL navigation, clear, and switching builds.
- The Go log tests for raw and display matching across adapters, GraphQL and MCP build filters, and live matching passed. The REST, GraphQL and MCP contracts are unchanged. Dashboard lint and all 17,837 dashboard tests passed.
