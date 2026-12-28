# w7 · m1097 — An environment save never drops a push that is already queued or in progress

**Worker:** worker7 **Goal:** a customer who pushes a fix and then saves a variable gets the fix live, under both overlap policies. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A failing table of every save behind a push | 50m | — |
| [t002](t002.md) | Environment saves follow the rule group changes follow | 45m | t001 |
| [t003](t003.md) | A save that replaces a queued push keeps its build and commit | 1h | t001 |
| [t004](t004.md) | The random-sequence test covers build sources and pushes | 50m | t002, t003 |
| [t005](t005.md) | The ADRs state the one rule | 15m | t002, t003 |
| [t006](t006.md) | Render parity | 30m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 15m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~4h50m**, estimated.

## Definition of done

1. No environment save, setting, group variable or group link loses a queued or in-progress push, under Wait or Override, on any of the four kinds of service: the t001 table passes.
2. The random-sequence test covers linked services and pushes, and fails with either fix reverted.
3. ADR004, ADR013 and ADR097 state one rule, and ADR018 records that it is unsigned.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 1 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Absorbs** [w6/469](../../w6/done/469.md), which measured the Override half and says only Override shows it. The checks below refute that.
- **Evidence 1, Wait (the default policy):** build 2 is live and a manual deploy of it is rolling out; push 3 finishes building and queues; an environment save cancels push 3's deploy and goes live on build 2. Behind a rollback it ends on build 1. A group change ships build 3.
- **Evidence 2, Wait:** if push 3 queues before the operator adopts the deploy ahead, every save tested drops it.
- **Limits of the evidence:** throwaway tests on real PostgreSQL with the operator simulated. Not run on production, on native or on prebuilt-image services.
- **Goal linkage:** deploy correctness, under Render parity first (ADR008).
- **Expected outcome:** a pushed commit is never lost because someone saved a variable.
- **Why now:** it loses customer code in silence under the default policy, and [w6/m1170](../../w6/done/m1170/README.md) just built the test that can hold it.
- **Open sign-off:** Render documents no build for this overlap. "A save never drops a newer push" is the proposal's recommendation, not a user decision.
- **Render parity:** included: what a save deploys is customer-facing.
