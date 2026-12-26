# w6 · m1170 — A deploy that was canceled or failed is never the one a setting ships or a service says it runs

**Worker:** worker6 **Goal:** after a push, a manual deploy or a rollback is canceled or fails, the next setting runs the build that is live, and REST, GraphQL, MCP, the Blueprint plan and the undeployed-changes notice name the release that serves. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Measure the cells w34-routine/649's table left out | 35m | — |
| [t002](t002.md) | A setting that builds nothing runs the live build after a canceled deploy | 45m | t001 |
| [t003](t003.md) | `servingImage` and the Blueprint plan answer from the release that serves | 45m | — |
| [t004](t004.md) | The undeployed-changes reason ignores a release that never served | 25m | — |
| [t005](t005.md) | A property test over random sequences of deploys, rollbacks, cancels and saves | 45m | t002, t003 |
| [t006](t006.md) | Render parity | 30m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 20m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~4h30m** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. Every cell of t001's table has a test.
2. After a push or a manual deploy is canceled, saving a shutdown delay runs, and names, the build that was live. (If t001 shows it already does, the README says so with the evidence.)
3. w34-routine/648's repro reads the same on REST, GraphQL and MCP, and the Blueprint plan agrees.
4. The property test passes in CI on PostgreSQL.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 1, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`). It absorbs [w34-routine/648](../../w34-routine/done/648.md).
- **What was dropped:** the proposal also had a Settings save wait behind a deploy in progress and choose its build when it runs. [w34-routine/649](../../w34-routine/done/649.md) shipped that on 2026-12-26 (`e4e3d0c2ee`), and `Tracker.settle` is already the single place saves go through.
- **Evidence:** w34-routine/642, 646, 647 and 649 (which build runs), 640 and 643 (what the row names), 644 and 648 (what a read says) were all filed on 2026-12-25 and 12-26 about one rule.
- **Render:** "Render applies the target deploy's configuration _only_ for the rollback" ([rollbacks](https://render.com/docs/rollbacks)), and under Wait the deploy in progress finishes and the newest one runs ([deploys](https://render.com/docs/deploys)); both read 2026-12-26. Neither page says what a setting saved after a canceled deploy runs. The basis is that a canceled deploy never served, and that bex's own environment saves already run the live build there.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)), on ADR018's Deploys and Rollback rows.
- **Expected outcome:** canceling a bad deploy keeps it out whatever is edited next, and no read names a build that never served.
- **Why now:** the same rule was fixed four times in a day, and the test table those fixes left makes the remaining cells cheap to measure.
- **Render parity:** included, because the answers of REST, GraphQL and MCP change.
