# w7 · m1093 — A Blueprint sync's writes and deploys match the plan it was approved from

**Worker:** worker7 **Goal:** approve applies what the reviewer read: a sync's writes and deploys are its plan's entries, and a test on PostgreSQL fails on any difference. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A recorder of a sync's writes and deploys on the composed PostgreSQL server | 1h30 | — |
| [t002](t002.md) | Every recorded write and deploy maps to an entry of the approved plan | 2h | t001 |
| [t003](t003.md) | "Plan, then approve" joins the save-sequence property test | 1h15 | t002 |
| [t004](t004.md) | One deploy decision for the plan and the sync | 1h | t002 |
| [t005](t005.md) | Fix up to an hour of what t002 and t003 find, and file the rest | 1h | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~8h**.

## Definition of done

1. A test on the composed PostgreSQL server applies Blueprints for each source kind (prebuilt image, build source, own repository, chosen commit), a Postgres, a Key Value, an env group and an environment move, and fails when a write or deploy is not an entry of the plan approve applied, or a plan entry is not done. Seeding one unplanned write into the sync, and skipping one planned entry, each fail it.
2. Reverting the fix of w34-routine/644, 650 or 651, or the planned-env-writes half of w36/m952, fails it.
3. `TestPGASaveSequenceRunsWhatTheModelSays` runs "plan, then approve" as a step, and the model agrees.
4. The plan and the sync decide whether a sync deploys in one function; `stackReleaseInputs.resolve` stays apply-only.
5. A Restart of the current build stays silent, and the pure-function property tests stay.
6. Scope: plan, then approve, with nothing changing between them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 2, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request. The proposal had the plan name the replaced release through `stackReleaseInputs.resolve`; the verifier found `resolve` writes Secrets and asks GitHub, and that `Tracker.Replaced*` already share `replacedDeploy`. The duplicate that remains is the deploy decision (t004).
- **Evidence:** about 28 plan-vs-sync fixes in 60 days, four of them on 2026-12-25/26 ([w34-routine/644](../../w34-routine/done/644.md), [648](../../w34-routine/done/648.md), [650](../../w34-routine/done/650.md), [651](../../w34-routine/done/651.md)). The Blueprint code is 36 files and 27,823 lines, with 204 commits and 156 fixes in 30 days. The agreement tests compare spec fields only.
- **Goal linkage:** a Blueprint approve binds the plan its caller reviewed ([ADR018](../../../docs/ADR018-render-parity.md) Blueprints row); Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the next plan-vs-sync divergence is a red test, not a QA finding.
- **Why now:** the same divergence was fixed four times in two days, and [w6/m1170](../../w6/done/m1170/README.md)'s property test already models the history states this needs.
- **Collisions:** [w33/m804](../../w33/blocked/m804/README.md) (blocked) owns `patchChangedStackService` and env-copy writes; [w33/m960](../../w33/blocked/m960/README.md) (blocked) needs the `bex.co/blueprint-env` write mapped to `envVars`.
- **Risk:** the list of allowed incidental writes can hide a real difference, so each entry carries a reason a reviewer can check.
- **Render parity:** included, narrowly: the plan's sentences are bex's own, so t006 checks that REST, GraphQL, MCP and the dashboard agree.
