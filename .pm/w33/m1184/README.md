# w33 · m1184 — Search deploy and Build Source logs before paging

**Worker:** worker33 **Goal:** Find matching lines anywhere in the retained log window, including records older than the first page. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Separate the panel’s search state from matching rows | 40m | — |
| [t002](t002.md) | Filter the deploy’s paged reads and live build feed | 45m | t001 |
| [t003](t003.md) | Filter Build Source history and its live feed by build | 35m | t001 |
| [t004](t004.md) | Keep pre-deploy output consistent with filtered build history | 40m | t002 |
| [t005](t005.md) | Show search progress, failures and genuine empty results | 40m | t003, t004 |
| [t006](t006.md) | Render parity | 25m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

## Definition of done

- In a 500-line build with a unique marker on line 20, both viewers find the marker on submission without a manual Load older action. A query with over 100 matches can page through them without gaps or repeated records.
- Literal, wildcard, RE2, level and applicable instance filters agree with display-mode service reads. A malformed expression gives a search error. An incomplete read cannot report a definitive absence.
- History and live output deduplicate matching records. A neighboring deploy’s build output stays out of a deploy-scoped search. Clearing the search restores the unfiltered window, including the existing cancellation and pre-deploy behavior.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 1, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. Render’s [log filters](https://render.com/docs/logging#wildcards-and-regular-expressions) support RE2. Its [List logs API](https://api-docs.render.com/reference/list-logs) pages matching results. In `Logs-CMwHyb-y.js`, the explorer adds text, type and label filters to the query before fetching the first page, further pages and `logAdded`. ADR018 records the deploy and Build Source explorer mounts under w4/825 and w4/834.
- **bex:** `use-deploy-logs.ts` and `use-build-logs.ts` fetch 100 unfiltered lines per read. `use-log-line-search.ts` filters loaded rows with JavaScript `RegExp`. Its `/[[:digit:]]+/` misses `build 418`, a match under [RE2](https://github.com/google/re2/wiki/Syntax). w4/m136 and w4/261 added paging and an incomplete-results notice.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../docs/ADR018/logs.md), rows “Build logs” and “Log explorer display and shortcuts”.
- **Expected outcome:** An early error is searchable without manually walking pages. History and live results agree.
- **Why now:** The deployed search boxes look like service Logs but still miss valid searches. The GraphQL and tail clients already carry display-text predicates.
- **Render parity:** Included because the deploy page and the build drawer change how they read logs.
