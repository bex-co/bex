# w5 · m817 — A deploy that misses the 15-minute health window is canceled, and a failed deploy never goes live

**Worker:** worker5 **Goal:** as Render cancels a deploy whose new instances are not all healthy within 15 minutes and keeps serving the existing instances, bex abandons such a release on the cluster, reads the deploy failed on every surface, and never lets a deploy that reads failed go live. **Status:** blocked (t001–t004 and t006–t008 done; t005, the production walk in `bex-canary`, waits for a production pin carrying this milestone's commit; t009 closeout follows t005)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce: a slow multi-instance rollout reads `update_failed` at 18 minutes and then goes live — **DONE** | 1h | — |
| [t002](done/t002.md) | The operator counts the 15-minute window from the start of the release's rollout and abandons a release not fully healthy by then — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | bex-api never reads a deploy failed while its release serves, and the failure names the health-check timeout — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | ADR004 and ADR018 record the whole-release window — **DONE** | 30m | t003 |
| [t005](t005.md) | Production check in `bex-canary`: a slow 4-instance deploy is canceled at 15 minutes with the old release serving; a 2-instance one goes live | 1h | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 6h30m**.

## Definition of done

1. A test reproduces the current "reads failed, then serves" timeline (or the README records why it cannot happen).
2. The operator abandons a release not fully healthy 15 minutes after its rollout began; the previous release serves throughout.
3. bex-api never reads a deploy `update_failed` whose release then serves; the failure reason, email and rollback list agree.
4. ADR004 and ADR018's zero-downtime row record the whole-release window.
5. On production, in `bex-canary`, a slow 4-instance deploy is canceled at about 15 minutes with the old release serving, and a 2-instance deploy goes live.
6. `make test` (operator), `cd lego/backend && go test ./...` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-06, round 14, item 2). Render: [render.com/docs/health-checks](https://render.com/docs/health-checks) (read 2026-12-06) — "Whenever all of the new instances are passing their health checks at the same time, Render considers the deploy successful", "If this condition is not met within 15 minutes, Render cancels the deploy"; [render.com/docs/deploys](https://render.com/docs/deploys) — "If any new instance fails to become healthy during this process, Render cancels the entire deploy". bex: `RolloutBudget` is per pod (`lego/types/deploybudgets/deploybudgets.go`), `progressDeadlineSeconds` restarts on each ready instance, and bex-api's `DeployGateTimeout` (18 min wall-clock) closes the row without telling the operator, so a slow rollout can read failed and then serve. Read from the code; t001 reproduces it first.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); zero-downtime deploys ([ADR004](../../../docs/ADR004-app-deployment.md) § A rollout keeps every old instance).
- **Expected outcome:** a deploy's status always matches what serves: a release that misses Render's window is reverted, and one that serves never reads failed, so rollbacks and alerts stay truthful.
- **Why now:** a deploy that reports failure and then goes live is a correctness bug on every surface, and it misleads rollback targets and failure alerts.
- **Recommendation recorded (not a user decision):** the 15-minute window covers the whole release, per Render's words. Risk: a large service with slow-starting instances, rolled a quarter at a time, could fail where Render might start every new instance together; today's 18-minute wall-clock gate already fails it, so this is no tighter than now. How many instances start at once stays as ADR004 records it (Render's deploys and health-checks pages disagree). This rests on ADR008 Render parity first; the user has not signed it off.
- **Render parity:** included (t006): deploy status on REST, GraphQL, MCP and the dashboard, the email and rollback.

## Reproduced timeline (t001, 2026-12-08)

Before this milestone, a 4-instance release whose instances each take about five minutes rolled a quarter at a time: every instance that became ready restarted `progressDeadlineSeconds`, so the Deployment read Progressing=True `ReplicaSetUpdated` throughout and never `ProgressDeadlineExceeded`. bex-api's gate, 18 minutes from the row's move to `update_in_progress`, closed the deploy `update_failed` without telling the operator, and the rollout finished and served at about 20 minutes. A first release with some instances ready at the deadline was not stopped either (`stopsFirstRelease` required zero ready). The failing tests that showed it, now passing: `TestSlowRolloutPastTheReleaseWindowRestoresTheServedRelease`, `TestPartlyReadyFirstReleasePastTheWindowStopsFailed` (`lego/operator/internal/controller/release_window_test.go`) and `TestGateWaitsForTheOperatorsWholeReleaseWindow` (`lego/backend/internal/store/deploy_window_gate_test.go`).

After: the operator abandons the release 15 minutes after `status.releaseRollout.startedAt` (served template restored, or a first release stopped), and the gate, timed from the same start, lands after that verdict; a gate-only close stamps the release canceled first.
