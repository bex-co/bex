# w5 · m817 — A deploy that misses the 15-minute health window is canceled, and a failed deploy never goes live

**Worker:** worker5 **Goal:** as Render cancels a deploy whose new instances are not all healthy within 15 minutes and keeps serving the existing instances, bex abandons such a release on the cluster, reads the deploy failed on every surface, and never lets a deploy that reads failed go live. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce: a slow multi-instance rollout reads `update_failed` at 18 minutes and then goes live — **DONE** | 1h | — |
| [t002](done/t002.md) | The operator counts the 15-minute window from the start of the release's rollout and abandons a release not fully healthy by then — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | bex-api never reads a deploy failed while its release serves, and the failure names the health-check timeout — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | ADR004 and ADR018 record the whole-release window — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Production check in `bex-canary`: a slow 4-instance deploy is canceled at 15 minutes with the old release serving; a 2-instance one goes live — **DONE** | 1h | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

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
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); zero-downtime deploys ([ADR004](../../../../docs/ADR004-app-deployment.md) § A rollout keeps every old instance).
- **Expected outcome:** a deploy's status always matches what serves: a release that misses Render's window is reverted, and one that serves never reads failed, so rollbacks and alerts stay truthful.
- **Why now:** a deploy that reports failure and then goes live is a correctness bug on every surface, and it misleads rollback targets and failure alerts.
- **Recommendation recorded (not a user decision):** the 15-minute window covers the whole release, per Render's words. Risk: a large service with slow-starting instances, rolled a quarter at a time, could fail where Render might start every new instance together; today's 18-minute wall-clock gate already fails it, so this is no tighter than now. How many instances start at once stays as ADR004 records it (Render's deploys and health-checks pages disagree). This rests on ADR008 Render parity first; the user has not signed it off.
- **Render parity:** included (t006): deploy status on REST, GraphQL, MCP and the dashboard, the email and rollback.

## Reproduced timeline (t001, 2026-12-08)

Before this milestone, a 4-instance release whose instances each take about five minutes rolled a quarter at a time: every instance that became ready restarted `progressDeadlineSeconds`, so the Deployment read Progressing=True `ReplicaSetUpdated` throughout and never `ProgressDeadlineExceeded`. bex-api's gate, 18 minutes from the row's move to `update_in_progress`, closed the deploy `update_failed` without telling the operator, and the rollout finished and served at about 20 minutes. A first release with some instances ready at the deadline was not stopped either (`stopsFirstRelease` required zero ready). The failing tests that showed it, now passing: `TestSlowRolloutPastTheReleaseWindowRestoresTheServedRelease`, `TestPartlyReadyFirstReleasePastTheWindowStopsFailed` (`lego/operator/internal/controller/release_window_test.go`) and `TestGateWaitsForTheOperatorsWholeReleaseWindow` (`lego/backend/internal/store/deploy_window_gate_test.go`).

After: the operator abandons the release 15 minutes after `status.releaseRollout.startedAt` (served template restored, or a first release stopped), and the gate, timed from the same start, lands after that verdict; a gate-only close stamps the release canceled first.

## Unblock record (2026-12-08)

- **Affected:** `w5/m817` (`t005`, `t009`).
- **Source:** verified evidence (`git merge-base --is-ancestor 80e02cf9f3 3b6c4cdd5525` exits 0; newest pin `dbdb20d22a` `chore(deploy): pin platform images to 3b6c4cdd5525 [skip ci]`; live `bex-controller-manager` and `bex-api` run `bex-operator@sha256:f940fea3be2f…`, and `dashboard/dashboard` runs `bex-dashboard@sha256:2c5ab79f96e4…`).
- **Gate status:** `pin must carry 80e02cf9f3` cleared; no remaining gates.
- **Next:** run `t005` in `bex-canary` as the QA user with disposable paid web service fixtures (a slow 4-instance rollout that misses the 15-minute window and is canceled with the previous release serving throughout; and a 2-instance rollout that starts in ~3 minutes and goes live), verify REST, GraphQL, MCP, dashboard and cluster pods, clean up every created resource and session, then close out with `t009`.

## Production check (t005, 2026-12-08): PASS

- **Pin.** `chore(deploy): pin platform images to 3b6c4cdd5525` (`dbdb20d22a`) carries `80e02cf9f3`. Live `bex-controller-manager` and `bex-api` ran `bex-operator@sha256:f940fea3be2f…`, and `dashboard/dashboard` ran `bex-dashboard@sha256:2c5ab79f96e4…`.
- **Fixtures.** As the QA user in `bex-canary` (`tea-daif693dqjvc73e7as3g`), with a run-minted API key (`loopx-w5-m817-key`), created two disposable Starter image web services (`docker.io/library/python:3.12-alpine`, `healthCheckPath: /healthz`, `PORT=8080`, `autoDeploy: no`, `maxSurge: 25%`, `maxUnavailable: 0`):
  - `loopx-w5-m817-slow4` (disposable, `srv-dcc3q91nisrc73a6get0`, 4 instances): v1 (`dep-dcc3q91nisrc73a6getg`, `START_DELAY=0`, `RELEASE_TAG=v1`) went `live` at `17:24:04Z` in 14 s; v2 (`dep-dcc3qpqefm0c73c14sog`, `START_DELAY=300` — 5 min per instance, `RELEASE_TAG=v2`) triggered at `17:24:55Z`.
  - `loopx-w5-m817-ok2` (disposable, `srv-dcc3q9aefm0c73c14sl0`, 2 instances): v1 (`dep-dcc3q9aefm0c73c14slg`, `START_DELAY=0`, `RELEASE_TAG=v1`) went `live` at `17:24:14Z` in 25 s; v2 (`dep-dcc3qq2efm0c73c14spg`, `START_DELAY=90`, `RELEASE_TAG=v2`) triggered at `17:24:56Z`.
- **Slow 4-instance rollout (`loopx-w5-m817-slow4`).** Under `maxSurge: 25%` / `maxUnavailable: 0`, pod 1 of `rev-2` became Ready around `17:30:09Z` (+5 min) and pod 2 around `17:35:35Z` (+10 min), restarting `progressDeadlineSeconds` each time so the Deployment stayed `Progressing=True` (`ReplicaSetUpdated`) at `17:39:40Z` (`rev-1: 2/2`, `rev-2: 2/3`). At `17:39:57Z` (15 min 1 s after rollout start), the operator's `releaseWindowPassed` abandoned `rev-2`, stamped `Ready=True (PriorReleaseServing)` / `Rollout=False (HealthCheckFailing)`, and restored the `rev-1` template (`env-r1`). At `17:39:59Z` (15 min 3 s), `dep-dcc3qpqefm0c73c14sog` closed `update_failed` while `dep-dcc3q91nisrc73a6getg` stayed `live`. Across 492 public HTTP probes (every 2 s over 16.5 min), **491/492** answered HTTP `200` (1 client TLS-handshake timeout at `17:39:51Z`, zero HTTP non-200). Running both Starter fixtures concurrently briefly saturated tenant-node CPU while restoring the 4th `rev-1` pod (`p5skb` Pending with `Insufficient cpu`); once `loopx-w5-m817-ok2` finished verification and was deleted, `p5skb` became `1/1 Running`, the `rev-2` ReplicaSet scaled to `0/0/0` (zero `rev-2` pods left; `rev-1` `4/4/4`), and 12/12 post-settle HTTP probes returned `v1` HTTP `200` across all four `rev-1` instances.
- **2-instance rollout (`loopx-w5-m817-ok2`).** Both `rev-2` instances rolled sequentially (`rev-1: 2/2` → `1/1 + 1/2` → `rev-2: 2/2`), reaching `live` at `17:30:13Z` (5 min 17 s) with `dep-dcc3q9aefm0c73c14slg` moving to `deactivated`. Across 492 public HTTP probes, **491/492** answered HTTP `200` (same 1 client TLS timeout at `17:39:51Z`), and **335/335** post-live HTTP `200` probes served `v2`.
- **Surfaces.** REST (`GET /v1/services/{id}/deploys` and `/events`), GraphQL (`deploys`), MCP (`list_deploys`, `get_deploy`), and the live dashboard (`/deploys` and `/deploys/{id}` in headless Chrome at **1440×900** and **390×844**) all agreed:
  - `slow4`: `dep-dcc3qpqefm0c73c14sog` read `update_failed` (`15m 3s`), carried the health-check timeout `failureReason` (`GET /healthz on port 8080 … connect: connection refused`), had no resolved image SHA (`imageSha: ""`), showed no rollback button on the dashboard, and emitted `deploy_ended` with `deployStatus: "failed"`, `fullDeployStatus: "update_failed"`, `timedOutSeconds: 900`; `dep-dcc3q91nisrc73a6getg` remained `live` (`rev-1`). The deploy detail log ended with `==> Timed Out`.
  - `ok2`: `dep-dcc3qq2efm0c73c14spg` read `live` (`5m 17s`, `rev-2`) with resolved `imageSha`, and `dep-dcc3q9aefm0c73c14slg` read `deactivated` with the rollback button available.
  - Dashboard checks at both `1440×900` and `390×844` had 0 horizontal overflow, 0 console errors, and 0 HTTP ≥400 responses.
- **Cleanup.** Deleted both disposable services (`DELETE` 204, `GET` 404), verified no `m817` `App`/`Deployment`/`Service`/`Ingress` remained in `tea-daif693dqjvc73e7as3g`, revoked the disposable API key, logged out the QA session (`bash scripts/qa-login.sh --logout`), and deleted all local session, key, kubeconfig and helper files. No code changed in `t005`, so `t006`–`t008` and `80e02cf9f3`'s test runs stand.
