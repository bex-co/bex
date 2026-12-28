# w6 · m1170 — A deploy that was canceled or failed is never the one a setting ships or a service says it runs

**Worker:** worker6 **Goal:** after a push, a manual deploy or a rollback is canceled or fails, the next setting runs the build that is live, and REST, GraphQL, MCP, the Blueprint plan and the undeployed-changes notice name the release that serves. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure the cells w34-routine/649's table left out — **DONE** | 35m | — |
| [t002](done/t002.md) | A setting that builds nothing runs the live build after a canceled deploy — **DONE** | 45m | t001 |
| [t003](done/t003.md) | `servingImage` and the Blueprint plan answer from the release that serves — **DONE** | 45m | — |
| [t004](done/t004.md) | The undeployed-changes reason ignores a release that never served — **DONE** | 25m | — |
| [t005](done/t005.md) | A property test over random sequences of deploys, rollbacks, cancels and saves — **DONE** | 45m | t002, t003 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 20m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~4h30m** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. Every cell of t001's table has a test.
2. After a push or a manual deploy is canceled, saving a shutdown delay runs, and names, the build that was live. (If t001 shows it already does, the README says so with the evidence.)
3. w34-routine/648's repro reads the same on REST, GraphQL and MCP, and the Blueprint plan agrees.
4. The property test passes in CI on PostgreSQL.

## What each save runs after a standard deploy that never served (w6/m1170/t001, 2026-12-26)

**B** is the build that was live, a live rollback's when there was one, and **A** the build of the push or manual deploy ahead of the save, which was canceled or failed. "Before" is what the code did until w6/m1170/t002, where it differs, measured with bex-api on real PostgreSQL behind the composed API and the operator's part played (`TestPGASaveAfterAStandardDeployThatNeverServed`): 132 cells, of which 32 were wrong.

| The save | A was canceled while it built | A was canceled while it rolled out | A failed |
| --- | --- | --- | --- |
| **A setting that builds nothing** (shutdown delay), and a Docker Command, on a service with its own repository | B. Before: **built A's commit** | B. Before: **reran A** | A, by decision |
| the same on a service linked to a build source | B. Before: **ran the source's build A** | B. Before: **reran A** | A |
| the same on a prebuilt image | B's digest. Before: **pulled A's saved tag** | B's digest. Before: **pulled A's saved tag** | A's saved tag, pulled again |
| **A native service's start command** | B, not built. Before: **built A's commit**, and over a live rollback built B's commit again | B, not built. Before: the same | builds A's commit |
| **A setting that has to build** (root directory, build command) | builds A's commit, the pin; over a live rollback, B's | the same | builds A's commit |
| **An environment save, a group's variable and a group link** | B | B | B |

- Every deploy names the commit, or on a prebuilt image the image, of what it runs, on REST, GraphQL, MCP and the events. The 32 wrong cells named A.
- The prebuilt image's standard deploy here is a deploy of a new saved tag (a `PATCH` of `imagePath`, then a deploy).
- **Under the Override policy, behind a rollback in progress** (`TestPGASaveUnderOverrideBehindARollbackInProgress`, adopted or not): every save runs the rollback's build and names its commit, except an environment save, which runs the live one. A setting of a service with its own repository whose rollback was not adopted yet builds the rollback's commit again, and so does a native start command. Filed as [w6/445](../445.md); ADR004 records "runs its build", and t002 did not change it. Since w6/445 (2026-12-27) every save runs the live build there.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 1, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`). It absorbs [w34-routine/648](../../../w34-routine/done/648.md).
- **What was dropped:** the proposal also had a Settings save wait behind a deploy in progress and choose its build when it runs. [w34-routine/649](../../../w34-routine/done/649.md) shipped that on 2026-12-26 (`e4e3d0c2ee`), and `Tracker.settle` is already the single place saves go through.
- **Evidence:** w34-routine/642, 646, 647 and 649 (which build runs), 640 and 643 (what the row names), 644 and 648 (what a read says) were all filed on 2026-12-25 and 12-26 about one rule.
- **Render:** "Render applies the target deploy's configuration _only_ for the rollback" ([rollbacks](https://render.com/docs/rollbacks)), and under Wait the deploy in progress finishes and the newest one runs ([deploys](https://render.com/docs/deploys)); both read 2026-12-26. Neither page says what a setting saved after a canceled deploy runs. The basis is that a canceled deploy never served, and that bex's own environment saves already run the live build there.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), on ADR018's Deploys and Rollback rows.
- **Expected outcome:** canceling a bad deploy keeps it out whatever is edited next, and no read names a build that never served.
- **Why now:** the same rule was fixed four times in a day, and the test table those fixes left makes the remaining cells cheap to measure.
- **Render parity:** included, because the answers of REST, GraphQL and MCP change.
