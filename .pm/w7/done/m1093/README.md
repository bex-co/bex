# w7 · m1093 — A Blueprint sync's writes and deploys match the plan it was approved from

**Worker:** worker7 **Goal:** approve applies what the reviewer read: a sync's writes and deploys are its plan's entries, and a test on PostgreSQL fails on any difference. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A recorder of a sync's writes and deploys on the composed PostgreSQL server — **DONE** | 1h30 | — |
| [t002](done/t002.md) | Every recorded write and deploy maps to an entry of the approved plan — **DONE** | 2h | t001 |
| [t003](done/t003.md) | "Plan, then approve" joins the save-sequence property test — **DONE** | 1h15 | t002 |
| [t004](done/t004.md) | One deploy decision for the plan and the sync — **DONE** | 1h | t002 |
| [t005](done/t005.md) | Fix up to an hour of what t002 and t003 find, and file the rest — **DONE** | 1h | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~8h**.

## Definition of done

1. A test on the composed PostgreSQL server applies Blueprints for each source kind (prebuilt image, build source, own repository, chosen commit), a Postgres, a Key Value, an env group and an environment move, and fails when a write or deploy is not an entry of the plan approve applied, or a plan entry is not done. Seeding one unplanned write into the sync, and skipping one planned entry, each fail it.
2. Reverting the fix of w34-routine/644, 650 or 651, or the planned-env-writes half of w36/m952, fails it.
3. `TestPGASaveSequenceRunsWhatTheModelSays` runs "plan, then approve" as a step, and the model agrees.
4. The plan and the sync decide whether a sync deploys in one function; `stackReleaseInputs.resolve` stays apply-only.
5. A Restart of the current build stays silent, and the pure-function property tests stay.
6. Scope: plan, then approve, with nothing changing between them.

## t005's worklist (t002's and t003's runs)

| Found | Where | Settled |
| --- | --- | --- |
| The plan and the sync each decided whether a sync deploys a service, the plan adding a variable write to the spec's answer on its own | `syncDeploysSpec`, `patchChangedStackService` | t004: both call `stackSyncDeploys` (`lego/backend/internal/apps/deploy.go`) |
| A sync that changes only a group's variables redeploys the services linked to it, which the plan lists as unchanged | "environment group", last step | filed as [w7/115](../../blocked/115.md): the fix needs a read-only answer from `envgroups` of the services a group save rolls, past the hour. The step allows only that disagreement and fails once it is gone |
| The `bex.co/blueprint-env` write, which w33/m960 needs read as `envVars` | the recorder's map | mapped to `envVars` in `serviceSpecPaths` |

t003's property test found nothing: over 24 seeds of each kind, every "plan, then approve" step made what its plan says, and the model agreed.

## Render parity (t006)

The plan's sentences are bex's own, so t006 checks that the surfaces agree. Every sync of `TestPGABlueprintSyncDoesWhatItsPlanSays` and of the property test, after the Blueprint's first, previews and plans the same file again on each surface before approve. These are MCP `preview_blueprint`, GraphQL `blueprintPreview`, MCP `plan_blueprint`, GraphQL `planBlueprintSync`, and the dashboard's sync review read (`blueprintSync` `actions`, the fields `BlueprintSyncDocument` selects). Each must list the REST plan's entries (`POST /v1/blueprints/{id}/syncs` `rawPlan`): operation, kind, name, resource, message, associate, and each changed field with its environment changes. They agree on every change of the six cases. The composed server runs the same handlers dev-7 does. A Blueprint whose file changes between plans needs a Git repository this worker can push to, so these cases ran there and not on dev-7. No dashboard code changed. The review shows an entry's message as it comes (`blueprint-plan-summary.tsx`).

## Tests that hold the definition of done

1. `TestPGABlueprintSyncDoesWhatItsPlanSays` (`lego/backend/internal/api/blueprint_sync_agreement_pg_test.go`): a prebuilt image, a build source, its own repository and a chosen commit, a Postgres and a Key Value, an environment group, an environment move. `TestPGABlueprintSyncAgreementCatchesADifference` seeds an unplanned write (a health check path) and skips a planned one (the shutdown delay), and each fails it.
2. Run by hand against reverted code, each failed `TestPGABlueprintSyncDoesWhatItsPlanSays`. Taking out the build entry of w34-routine/644 failed "build source". Taking out the commit entries of w34-routine/650 and 651 failed "own repository and a chosen commit". Taking out w36/m952's `plannedEnvWrite.addTo` failed with a service deploy and writes that the plan left as they were. Taking out the image and commit entries failed `TestPGASaveSequenceRunsWhatTheModelSays` too.
3. `TestPGASaveSequenceRunsWhatTheModelSays` (`save_sequence_property_pg_test.go`, `stepSync`).
4. `stackSyncDeploys` (`lego/backend/internal/apps/deploy.go`), called by `patchChangedStackService` and `syncDeploysSpec`. `stackReleaseInputs.resolve` is unchanged, and the plan does not call it.
5. The Restart steps of "prebuilt image", "build source" and "own repository and a chosen commit" require a plan that names nothing it replaces. The pure-function property tests in `lego/backend/internal/apps` are unchanged and pass.
6. `agreementPG.planThenApprove` plans, then approves that plan with nothing in between. Its surface check plans again before approve, and approve takes the newest plan.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 2, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request. The proposal had the plan name the replaced release through `stackReleaseInputs.resolve`; the verifier found `resolve` writes Secrets and asks GitHub, and that `Tracker.Replaced*` already share `replacedDeploy`. The duplicate that remains is the deploy decision (t004).
- **Evidence:** about 28 plan-vs-sync fixes in 60 days, four of them on 2026-12-25/26 ([w34-routine/644](../../../w34-routine/done/644.md), [648](../../../w34-routine/done/648.md), [650](../../../w34-routine/done/650.md), [651](../../../w34-routine/done/651.md)). The Blueprint code is 36 files and 27,823 lines, with 204 commits and 156 fixes in 30 days. The agreement tests compare spec fields only.
- **Goal linkage:** a Blueprint approve binds the plan its caller reviewed ([ADR018](../../../../docs/ADR018-render-parity.md) Blueprints row); Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the next plan-vs-sync divergence is a red test, not a QA finding.
- **Why now:** the same divergence was fixed four times in two days, and [w6/m1170](../../../w6/done/m1170/README.md)'s property test already models the history states this needs.
- **Collisions:** [w33/m804](../../../w33/blocked/m804/README.md) (blocked) owns `patchChangedStackService` and env-copy writes; [w33/m960](../../../w33/blocked/m960/README.md) (blocked) needs the `bex.co/blueprint-env` write mapped to `envVars`.
- **Risk:** the list of allowed incidental writes can hide a real difference, so each entry carries a reason a reviewer can check.
- **Render parity:** included, narrowly: the plan's sentences are bex's own, so t006 checks that REST, GraphQL, MCP and the dashboard agree.
