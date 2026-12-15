# w33 · m1184 — Search deploy and Build Source logs before paging

**Worker:** worker33 **Goal:** Find matching lines anywhere in the retained log window, including records older than the first page. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Separate the panel’s search state from matching rows — **DONE** | 40m | — |
| [t002](done/t002.md) | Filter the deploy’s paged reads and live build feed — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Filter Build Source history and its live feed by build — **DONE** | 35m | t001 |
| [t004](done/t004.md) | Keep pre-deploy output consistent with filtered build history — **DONE** | 40m | t002 |
| [t005](done/t005.md) | Show search progress, failures and genuine empty results — **DONE** | 40m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- In a 500-line build with a unique marker on line 20, both viewers find the marker on submission without a manual Load older action. A query with over 100 matches can page through them without gaps or repeated records.
- Literal, wildcard, RE2, level and applicable instance filters agree with display-mode service reads. A malformed expression gives a search error. An incomplete read cannot report a definitive absence.
- History and live output deduplicate matching records. A neighboring deploy’s build output stays out of a deploy-scoped search. Clearing the search restores the unfiltered window, including the existing cancellation and pre-deploy behavior.

## Source + Goal linkage

- **Source:** Log Explorer brainstorm, item 1, independently verified on 2026-12-14 against bex `e7f7860404` and the [Render dashboard](https://dashboard.render.com/) public JavaScript. Render’s [log filters](https://render.com/docs/logging#wildcards-and-regular-expressions) support RE2. Its [List logs API](https://api-docs.render.com/reference/list-logs) pages matching results. In `Logs-CMwHyb-y.js`, the explorer adds text, type and label filters to the query before fetching the first page, further pages and `logAdded`. ADR018 records the deploy and Build Source explorer mounts under w4/825 and w4/834.
- **bex:** `use-deploy-logs.ts` and `use-build-logs.ts` fetch 100 unfiltered lines per read. `use-log-line-search.ts` filters loaded rows with JavaScript `RegExp`. Its `/[[:digit:]]+/` misses `build 418`, a match under [RE2](https://github.com/google/re2/wiki/Syntax). w4/m136 and w4/261 added paging and an incomplete-results notice.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 Logs](../../../../docs/ADR018/logs.md), rows “Build logs” and “Log explorer display and shortcuts”.
- **Expected outcome:** An early error is searchable without manually walking pages. History and live results agree.
- **Why now:** The deployed search boxes look like service Logs but still miss valid searches. The GraphQL and tail clients already carry display-text predicates.
- **Render parity:** Included because the deploy page and the build drawer change how they read logs.

## Verification on 2026-12-14

- Search now runs on each history request, continuation and live build subscription. Query IDs keep overlapping deploys and Build Source builds separate. The Application bucket includes the live pre-deploy source. Its bounded pod tail covers ingestion lag, and the durable build source keeps pre-deploy output after pod removal. Both copies share a record ID. A picked relative range still spans deploys.
- Eight new dashboard cases failed on the original implementation. The 500-line fixture now returns the colored line 20 for `/build [[:digit:]]+/` on the first filtered read. Four continuations yield all 499 `step*` matches exactly once. A separate regression reproduced one missing row per viewer when a poll displaced the head of a pending page. Both now keep the full sequence. The tests cover a replaced search, live replay, instance slugs, failed expressions, partial and stalled cursors, disabled stores, original cancellation bounds, order and downloads.
- The original pre-deploy read returned an `info` row for both `error` and `warn*`. The level regression now passes. Local REST, GraphQL and MCP adapter tests confirm display opt-in for the same colored POSIX search, raw defaults and unchanged message bytes. Core tests also cover exact build selection and its live tail.
- Disposable Chromium fixture with the production panels, Apollo client and simulated GraphQL responses at 1280 × 844 and 390 × 844. Both panels found the early marker with a POSIX class and a literal across ANSI escapes, found the recent wildcard result, showed distinct missing and invalid results, and cleared without horizontal overflow. This compares to Render's published search syntax and the dashboard behavior recorded above. No hosted workspace was used.
- Simplify review consolidated the fixed-window readers, reused the filter and stream test helpers, scoped paging to visible log types, and removed the obsolete JavaScript matcher and its mirrored case table. The existing dashboard translations cover partial search and loading. `make lint` in the operator, `go test -p 4 ./...` in the backend, and 161 focused dashboard tests passed. `yarn lint` and `yarn test` passed with all 17,763 dashboard tests, including the consumer guard updated for the shared reader.
