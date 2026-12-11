# w4 · m887 — The log explorer's search box and keyboard behave as Render's: Add a filter suggestions, filter chips, Syntax tips, scrolling keys, and blank repeated build times

**Worker:** worker4 **Goal:** The explorer's search box offers Render's "Add a filter" menu and "Syntax tips", turns a typed `field:` into a chip, ↑/↓ and Page Up/Down scroll the list as Render's do, and build logs leave a repeated second's time blank. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | "Add a filter" suggestions and "Syntax tips" in the search box — **DONE** | 2h | — |
| [t002](done/t002.md) | A typed `field:` becomes a filter chip in the box — **DONE** | 3h | t001 |
| [t003](done/t003.md) | Arrow and Page keys scroll the log list, as Render's do — **DONE** | 1h | — |
| [t004](done/t004.md) | Build logs leave the time blank on a line in the same second as the one before — **DONE** | 30m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 7h45m**.

## Definition of done

- Focusing the search box lists Render's fields with example values and "Syntax tips"; `level:error` becomes a removable chip.
- With the page focused, ↓ scrolls the list 50 px and Page Down 200 px; with the list focused, ↓ scrolls it, and a line's row menu stays keyboard-reachable.
- Build lines in the same second as the line before show no time.
- ADR018's Log explorer display and shortcuts row describes the shipped behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w4`, 2026-12-08 (the aspect: logs, as `render.com/docs/logging`, Render's logs API and MCP tools, and its dashboard bundle show). Three parallel read-only research agents, each claim re-checked by hand; verified non-duplicate against `origin/main` `06153aaa61` before filing with `/pm`. Item 5 of 5.
- **Evidence:** Render's `log-filters-*.js` (`helperText: "Add a filter"`, `helpLink` "Syntax tips", `NAVIGATE_VIEWER`) and `Logs-*.js` (scroll steps, the build time condition); bex's `log-filter-bar.tsx`, `use-log-explorer.ts:43` and `log-line-list.tsx` row cursor. w3-routine/m509 graded the keys matched and w4/m552 later read the bundle without filing them.
- **Goal linkage:** ADR008 Render parity first (dashboard surface).
- **Expected outcome:** the filter grammar bex already supports becomes discoverable from the box, and keyboard readers scroll logs as on Render.
- **Why now:** wildcard, regex and field filters shipped (w8-routine/176, w4/538) but nothing in the box shows they exist; the key difference was graded matched and would otherwise stay hidden.
- **Render parity:** included (dashboard). The arrow-key row cursor is replaced by the parity choice; keeping it needs the user's sign-off.

## Outcome (2026-12-09)

Done: a service's Logs tab and a project's Application Logs and Request Logs views search with Render's box (Add a filter with the log type's fields and Render's examples, chips in the box with Common filter values, Syntax tips); ↑/↓ and Page Up/Down scroll the list from the page and from the focused list, each line in view being a Tab stop in place of the arrow-key cursor; the deploy page's Build logs and a Build Source build blank a repeated second's time. ADR018's Log explorer display and shortcuts row describes it. Verified by tests, not walked on dev-4 or production. Drift filed: [w4/823](../../blocked/823.md) (the docs section Syntax tips should land on, gated on `bex-co/eden-cms-v2`), [w4/824](../../done/824.md) (a Postgres or Key Value tab's box), [w4/825](../../done/825.md) (a deploy's log box) and [w4/826](../../done/826.md) (a static site's deploy page offers only Build logs).
