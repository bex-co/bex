# w33 · m1185 — Submit log searches with Enter

**Worker:** worker33 **Goal:** Keep unfinished text local until the reader submits it, and interpret only fields the current search menu offers. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Give the shared search box a submit action | 40m | — |
| [t002](t002.md) | Apply submitted text in service, project and datastore viewers | 40m | t001 |
| [t003](t003.md) | Use the same action for deploy and Build Source searches | 30m | t001 |
| [t004](t004.md) | Render parity | 25m | t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

## Definition of done

- Typing and pausing leaves the current log query, URL and stream unchanged. Enter with no highlighted suggestion applies the draft exactly once. Enter on a suggestion selects it without submitting unrelated text.
- Supported fields become chips. Unavailable fields remain searchable text, including `method:GET` on Project Application Logs. Existing chip editing, removal and clear actions still work.
- Service, project, datastore, deploy and Build Source viewers use the same submission semantics. Navigating to another search supersedes any pending draft.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 2, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. [Render log search](https://render.com/docs/logging) describes text and field filters. In `log-filters-Dng1Pow1.js`, typing updates a draft. Enter chooses a highlighted field or submits the text. Escape and Tab dismiss the menu.
- **bex:** `log-search-box.tsx` currently closes on Enter without a selected suggestion. The viewers commit text after 300 ms. Project Application Logs can turn `method:GET` into a chip and then drop it. ADR018 records the delay from w4/m887 without a signed-off exception.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../docs/ADR018/logs.md), row “Log explorer display and shortcuts”.
- **Expected outcome:** Pausing halfway through a regular expression keeps the current results and live connection. Enter applies the finished expression once.
- **Why now:** The shared control already handles field selection. A single submission event also prevents partial drafts from reaching shared links and remote build searches.
- **Render parity:** Included because search behavior changes across the dashboard.
