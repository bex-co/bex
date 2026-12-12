# w5 · m1022 — A one-off job keeps the configuration it had at creation

**Worker:** worker5 **Goal:** An accepted command job sees its original environment even if the operator starts it after another save. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture immutable configuration references during job creation — **DONE** | 45m | — |
| [t002](done/t002.md) | Launch from the captured variables, groups and files — **DONE** | 55m | t001 |
| [t003](done/t003.md) | Clean up snapshots on retries, cancellation and failed creates — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 35m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

## Definition of done

- Create a job, save new values before the operator first reconciles it, then start it. The first job sees the old values and the next sees the new ones, including service overrides, linked groups and secret files.
- Retries use the same snapshot. A rejected create or canceled or finished job leaves no orphaned copies. Secret values stay out of the AppJob, responses and logs.
- The operator retains sole authority to launch workloads. Ephemeral shells, existing jobs, save-only configuration and live credential references keep their established semantics.

## Source + Goal linkage

- **Source:** One-off jobs proposal 1, independently checked at `697d153f2f` after [w6/m998](../../../w6/done/m998/README.md). [Render captures configured variables at creation](https://render.com/docs/one-off-jobs#build-and-environment). `jobs/service.go` captures a release but `AppJobReconciler.start` copies current configuration. In `appjob_envtest_test.go`, deferring the first reconcile until after the save changed the first job’s expected old value to the new one.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md#render-parity-first), pillars 1 and 3. [Render’s one-off jobs guide](https://render.com/docs/one-off-jobs) describes the customer contract. [ADR018](../../../../docs/ADR018/services-lifecycle.md) tracks it under One-off jobs (run a command).
- **Expected outcome:** An accepted command job sees its original environment even if the operator starts it after another save.
- **Why now:** A pending migration can run against a connection saved after the API accepted it. The original test changes the configuration only after the first reconcile.
- **Render parity included.** Exercise REST create, GraphQL `createJob`, MCP `create_job` and the existing job log view. Render explicitly names configured variables. Preserve secret files as part of the existing bex projection.
- **Out of scope:** The One-Off Jobs page (w6/m999), shell behavior (w6/m1000 and m1001) and changes to release selection.
