# w7 · m1097 — An environment save never drops a push that is already queued or in progress

**Worker:** worker7 **Goal:** a customer who pushes a fix and then saves a variable gets the fix live, under both overlap policies. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A failing table of every save behind a push — **DONE** | 50m | — |
| [t002](done/t002.md) | Environment saves follow the rule group changes follow — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A save that replaces a queued push keeps its build and commit — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The random-sequence test covers build sources and pushes — **DONE** | 50m | t002, t003 |
| [t005](done/t005.md) | The ADRs state the one rule — **DONE** | 15m | t002, t003 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 15m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~4h50m**, estimated.

## Definition of done

1. No environment save, setting, group variable or group link loses a queued or in-progress push, under Wait or Override, on any of the four kinds of service: the t001 table passes.
2. The random-sequence test covers linked services and pushes, and fails with either fix reverted.
3. ADR004, ADR013 and ADR097 state one rule, and ADR018 records that it is unsigned.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 1 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Absorbs** [w6/469](../../../w6/done/469.md), which measured the Override half and says only Override shows it. The checks below refute that.
- **Evidence 1, Wait (the default policy):** build 2 is live and a manual deploy of it is rolling out; push 3 finishes building and queues; an environment save cancels push 3's deploy and goes live on build 2. Behind a rollback it ends on build 1. A group change ships build 3.
- **Evidence 2, Wait:** if push 3 queues before the operator adopts the deploy ahead, every save tested drops it.
- **Limits of the evidence:** throwaway tests on real PostgreSQL with the operator simulated. Not run on production, on native or on prebuilt-image services.
- **Goal linkage:** deploy correctness, under Render parity first (ADR008).
- **Expected outcome:** a pushed commit is never lost because someone saved a variable.
- **Why now:** it loses customer code in silence under the default policy, and [w6/m1170](../../../w6/done/m1170/README.md) just built the test that can hold it.
- **Open sign-off:** Render documents no build for this overlap. "A save never drops a newer push" is the proposal's recommendation, not a user decision.
- **Render parity:** included: what a save deploys is customer-facing.

## Closed 2026-12-28 (shipped)

- **Measured first.** `TestPGNoSaveDropsAPushThatIsQueuedOrInProgress` crosses six saves, four kinds of service and six places a push can be under Wait, two under Override. On the old code both README sequences failed. So did a third nobody had listed: for the few seconds between the deploy ahead ending and the worker running a push that waits with no release, every kind of save canceled that push.
- **Environment saves** now choose as group changes do, through one helper (`rollout.Tracker.SelectSavedBuild`, `DeferServedBuild`).
- **A waiting push** marks its request `shipsCode`. The save's deploy that replaces it takes over its commit, build or image inside `CreateDeferredDeploy`'s transaction, and a setting waits at the row level for it (`waitsForOutcome`). Waiting manual deploys, rebuilds and `imageUrl` deploys are carried too; a waiting rollback or Restart is not.
- **Two readers were wrong once a save had shipped a push,** found by the random sequences: after a rollback a Blueprint plan did not name the commit it replaces, and `servingImage` named an override that was none (`rollout/running_image.go`).
- **`undeployedChanges`** compares configuration, never commits. No save loses a commit now, so nothing there needed a change; a waiting save reads `undeployedChangesApplying`.
- **What holds each point:** 1 the table, and `TestPGASaveShipsTheDeployWhosePlaceItTakes` for the other waiting deploys; 2 `TestPGASaveSequenceRunsWhatTheModelSays`, 24 seeds on four kinds of service under both policies, each seed in a workspace of its own; 3 the ADRs, with the sign-off in [w7/117](../../blocked/117.md). Undoing any one of four parts of the fix (the wait, the choice, the carry, the setting's hold) failed the table and the sequences.
- **Render parity:** the tests read each save's deploy on REST, GraphQL, MCP and the events, and they agree. The dashboard reads GraphQL and did not change.
- **Not covered:** the Blueprint sync step is skipped for linked services, whose manifest would have to declare the build source. The real operator and production were not run.
- **Filed:** [w7/118](../../118.md), a setting queued behind a push that is then canceled still ships it.
