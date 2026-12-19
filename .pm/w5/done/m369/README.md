# w5 · m369 — A deploy's verdict, a Suspend→Resume and a rollout's start reach every surface within seconds, not on the next 30 s pass

**Worker:** worker5 **Goal:** bex-api records an App's deploy transitions within seconds of the operator writing them, a quick Suspend→Resume always records its `service_suspended`/`service_resumed` pair, and a deploy with no build starts at the operator's own dispatch time. REST, GraphQL, MCP, webhooks, push and the dashboard move together because they all read the rows this pass writes. **Status:** done (2026-11-19: DoD 1–6 hold on production pin `7af50a28168d`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure a reconcile pass first: a pass-duration histogram, a kick counter, and the `bex_controlplane_` family kept by Prometheus — **DONE** | 40m | — |
| [t002](done/t002.md) | Watch App status in bex-api and kick the reconciler on the transitions a deploy row reads; the 30 s resync stays as the backstop — **DONE** | 1h45m | t001 |
| [t003](done/t003.md) | A Suspend→Resume records its pair however quickly the two follow each other (w4/604) — **DONE** | 50m | — |
| [t004](done/t004.md) | A deploy with no build window starts at the operator's dispatch of its release (w4/609) — **DONE** | 40m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005, t006 |
| [t008](done/t008.md) | Closeout (live replay on production) — **DONE** | 30m | t007 |

Total: **8 tasks, about 5h20m**.

## Definition of done

All on production, workspace `bex-canary`, with the QA account, after the deploy that carries this milestone:

1. **A failed build reads Failed at once.** A Free Go web service from `https://github.com/bex-co/bex`, root `examples/hello-go`, `buildCommand: go build -o app ./does-not-exist` (w4/624's fixture): REST `GET …/deploys/{id}` reads `build_failed` within 10 s of the build log's `exited with code 1` (round 250 measured ~46 s), and a workspace webhook subscribed to the Deploy events receives `build_ended` and `deploy_ended` within 15 s of it.
2. **A successful deploy reads Live at once.** A good deploy of the same service reads `live` within 10 s of its instance turning Ready (today up to ~30 s).
3. **A quick Suspend→Resume is never lost.** Three runs of `POST …/suspend` then `POST …/resume` 5 s apart each record one `service_suspended` and one `service_resumed` (resume listed above), and the webhook receives both (round 189 lost runs 1 and 3 of 3).
4. **An image deploy starts when it started.** A prebuilt-image deploy's `startedAt` is no later than its new instance's `createdAt`, and `==> Deploying image` prints before the app's first log line (round 207: 7–10 s late, after the app's lines).
5. **The pass is measured.** The pass-duration histogram is on obs.bex.co (ADR088) with a production baseline recorded in § Findings, and the 30 s resync still converges a change when the watch is down (covered by a test).
6. Every fixture is deleted and each GET answers 404.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w5` round 9, item 1 (2026-11-12), filed by `/pmx 1,2,3,4` with w5 chosen. Re-checked at filing against `origin/main` `98b3587a8`.
- **Absorbs three w4 notes** (moved to `w4/done/` as source evidence, not fixed by the move): [w4/624](../../../w4/done/624.md) (failed build reads in progress ~45 s; the root cause, a 30 s resync with no reaction to cluster status), [w4/604](../../../w4/done/604.md) (a Suspend undone within ~5 s records no `service_*` pair, so no push or webhook) and [w4/609](../../../w4/done/609.md) (an image deploy's `startedAt` is the observing pass, 7–10 s late). Their evidence, root causes and test lists are the specification of t002–t004.
- **Mechanism (bex today):** the operator has a build's verdict within ~5 s (`build.Ensure`, `lego/operator/internal/build/build.go:785-805`; re-observed every 5 s, `app_controller.go:1059`). bex-api reads App status only in `ReconcileOnce` (`lego/backend/internal/store/reconciler.go`), on a 30 s timer (`defaultResyncPeriod`, `:83`; `Run`, `:469`; `core.PollWake`) or an API-write `Kick` (`:461`). Nothing kicks on a cluster-side status change, and the client is uncached (`lego/backend/cmd/api/main.go:248`), so there is no informer to hook. bex-api already holds `watch` on `apps.app.bex.co` cluster-wide (`lego/operator/config/api/rbac.yaml:21-23`). The dashboard already polls deploys every 3 s (`dashboard/src/features/deploys/hooks/use-deploy.ts:16`), so the server is the slow part.
- **Also found at filing:** bex-api's Prometheus keep-list (`deploy/gitops/base/prometheus.yaml`, the `bex_(billing|agent_session|…|usage)_.*` regex) has no `controlplane`, so the existing `bex_controlplane_observed_state_rejections_total` (`store/reconciler_metrics.go:34`) is never stored. t001 adds the family.
- **Goal linkage:** Render parity first (ADR008): on Render a failed build reads Failed as its error prints, and both lifecycle notifications of a quick suspend/resume go out (the rule w4/527 set). GOAL item 2, basic observability for operation.
- **Expected outcome:** CI jobs polling a deploy, people watching it, webhooks, push and email learn its verdict ~40 s sooner, and no lifecycle notification is lost to sampling.
- **Why now:** every deploy pays this latency, and the QA loops keep filing its symptoms one at a time (w4/604, w4/609, w4/624; w8-routine/287 is a likely sibling).
- **Render parity:** included. The rows feed REST, GraphQL, MCP, webhooks and the dashboard.

## Findings

### 2026-11-13 — implementation (loopx w5)

- **t001 (pass cost).** `bex_controlplane_reconcile_pass_seconds`, `bex_controlplane_reconcile_kicks_total{source=api|watch|confirm}` and `bex_controlplane_app_status_watch_failures_total` sit beside `observed_state_rejections_total` (`store/reconciler_metrics.go`); `controlplane` joins the bex-api keep regex (`deploy/gitops/base/prometheus.yaml`), which also stores the rejection counter for the first time. Two panels on the ADR088 `bex-api + gateways` dashboard read them (ids 32, 33).
  - **Local baseline, not dev-5.** The local kind/CAPD cluster cannot come up on this host: `kind` and `clusterctl` are not installed (`scripts/mock-cluster.sh` exits 127 at `kind get kubeconfig`). The pass was measured instead against the CI-pinned Postgres (`scripts/backend-test-deps.sh`) with an in-memory Kubernetes client: 50 Apps in 5 workspaces, 20 passes, **p50 117 ms, p95 155 ms, max 155 ms**. It excludes apiserver List latency; the production baseline comes from the histogram at Closeout.
- **t002 (watch).** `store.AppStatusWatch` (`store/app_status_watch.go`, run under `core.Poll`) watches managed App CRs in each bex-api replica through bex-api's one kube client, now built `WithWatch` (`cmd/api/main.go`; bex-api already held `watch` on `apps.app.bex.co`, `lego/operator/config/api/rbac.yaml:21-23`). It kicks the projector when a lifecycle fingerprint (a 64-bit hash) changes: phase, condition verdicts (type, status, reason, generation), build run and hold, pre-deploy, release start and generation, active revision, rollout failure, instance exits, cron runs, autoscaling, the manual-run and cancel stamps. `TestStatusFingerprintNamesEveryStatusField` makes every other `AppStatus` field an explicit, reasoned exclusion. A MODIFIED for an App never seen kicks too. A 410 or an error restarts after a wait (counted); a fresh listing after a gap clears the memory and kicks once; the apiserver's routine close restarts at once (not counted).
  - **Spacing (from /simplify's efficiency review).** Every replica sees every status change, so unspaced watch kicks would run full passes back to back on a busy fleet. `Reconciler.KickFromWatch` holds at most one pending watch kick and fires it max(1 s, 3 × the last pass) after the last pass ended, plus up to 250 ms of jitter so the replicas do not start in lockstep; API kicks stay immediate. The 30 s resync is unchanged.
- **t003 (quick Suspend→Resume).** w4/604's recommended mechanism had a race: a pass that read the spec just before the Suspend committed would read the mark as a resume. Each observation now carries `SpecReadAt` (the pass start, on `DesiredApp.ReadAt`), and a checkpoint changed after it keeps its flag for that pass (`deferStaleSuspension`); deferring costs one pass at most and never invents a fact. `apps.setSuspended` marks the checkpoint after the Suspend's audit row (`PGStore.RecordServiceSuspensionRequested`, only a Running-side checkpoint; a sleeping one stays the pass's, w4/562) and kicks the projector on Suspend and Resume. Known trade-off, documented: the mark moves the checkpoint's single change time, which is also the availability-edge floor.
- **t004 (dispatch start).** Pre-deploy and update-in-progress rows with no build window now take `status.releaseStart` as their start, as the live case did; every evidence-backed start (build window, failed step, dispatch) is held at the row's creation, since the operator's records have second precision.
- **t005 (Render parity).** REST and MCP serve the same `toRenderDeploy` projection of one `DeployView`, GraphQL reads the same view, and events, webhooks and push read the same fact rows, so every surface moves together; the dashboard polls a deploy every 3 s (`dashboard/src/features/deploys/hooks/use-deploy.ts:16`). Render's observed behavior (a failed build reads Failed as its error prints; a deploy's start is the rollout's start) is now matched; nothing to file.
- **t006 (Simplify).** Three reviewers (reuse, quality, efficiency). Applied: the spacing above, the hashed fingerprint, the fresh-start reset, the clean-close rule, `core.Poll`, no test seam in production code, one 410 check, one kube client, typed kick sources and a `confirm` source, `managedAppID` and `s.Now()` in `setSuspended`, the pass read time on `DesiredApp` instead of a parameter, the creation clamp for every start source, and reused test helpers (`onlyDeploy`, `backdateDeploy`, `waitFor`). Not applied: dropping the unknown-MODIFIED kick (kept as cheap insurance) and a dedicated `suspended_changed_at` column (the doc states the trade-off instead).
- **t007 (Test coverage).** `TestStatusWatchClosesAFailedDeployWithoutWaitingForTheResync` (with its no-watch control), `TestStatusFingerprintNamesEveryStatusField`, `TestStatusFingerprintIgnoresWhatRecordsNothing`, `TestStatusWatchRestartsFreshAfterAnExpiredVersionAndKicksForWhatItMissed`, `TestWatchKicksAreSpacedByThePassTheyCause`, `TestSuspensionMarkRecordsTheQuickPair` and its real-Postgres twin, `TestReconcileImageDeployFirstSeenRollingUsesReleaseDispatch`, `TestSuspendMarksTheCheckpointAndKicksTheProjector`. `-race` clean; `make lint-backend` 0 issues; `scripts/gitops-validate.sh` passes.

### 2026-11-14 — production replay data (QA loop rounds 338–339, pin `ac206b76841b`, which carries `f076e96e7`, `6b185606d` and `2b2cae902`)

Workspace `bex-canary`, QA account. Fixtures, all deleted afterwards (`DELETE` 204, then `GET` 404):

- Free Go web service `qa-20261114-r339-bad` (`srv-dbrrnp9rr8ts738m9n7g`), repo `https://github.com/bex-co/bex`, root `examples/hello-go`.
- Free busybox image service `qa-20261114-r339-hook` (`srv-dbrrn6hrr8ts738m9n50`). It is also the webhook target, so every delivery answers 501 and is retried about 30 s later. The times below are each event's first attempt.
- Workspace webhook `qa-20261114-r339-wh` (`whk-dbrrn6sl3h6c73b7q490`), on `build_*`, `deploy_*` and `service_suspended`/`service_resumed`.
- Round 338's busybox service `qa-20261114-r338-susp` (bullet 3).

REST was polled every 1 s.

1. **Failed build — misses the 10 s bound by the operator's own delay, not bex-api's.**
   - `buildCommand: go build -o app ./does-not-exist`. The build log printed `exited with code 1` at 01:41:55.630. `build_ended` is dated 01:41:58, back-dated by the fix.
   - The operator's own `==> error: … exited with code 1` / `==> Build failed` lines are at **01:42:12.952**, 17.3 s later.
   - bex-api followed in under a second: `deploy_ended` dated 01:42:12, and REST `build_failed` at 01:42:13 (+17.4 s from the exit).
   - Both terminal webhooks were first delivered at 01:42:17 (+21.6 s; bound 15 s). Round 250 measured ~46 s.
   - The remaining ~17 s sit between the build command's exit and the operator writing its verdict. That is the same side [w21/064](../../../w21/done/064.md) found slow for the success path (blocked on an operator reading). Its "closes a failed build in seconds" did not hold in this run.
2. **Successful deploy — `live` coincides with the operator's verdict, which itself trails the app.**
   - Git deploy: the app printed `listening on 10000` at 01:45:46.8. REST `live` and `==> Your service is live` both came at 01:46:10.9 (+24 s).
   - Image deploy on the busybox service: the app's first line at 01:46:50.4. `==> Detected HTTP on port 10000; serving it` and `live` came at 01:47:16.7 (+26 s).
   - Ready itself is not visible from public surfaces. bex-api adds no measurable gap to the operator's verdict, and the operator-side lag is w21/064's.
3. **Quick Suspend→Resume — holds.**
   - Three runs 5 s apart on the busybox service (suspend 01:47:28 … resume 01:47:55): 6 events, alternating, in call order. The last `service_resumed` is dated at the wake's Ready (01:47:58), by design.
   - The webhook received all six, first attempts 3–9 s after each call.
   - Round 338: six runs 5 s apart gave 12 events, and three runs 30 s apart gave 6 ([w21/065](../../../w21/done/065.md) § Live check).
4. **Image deploy start — holds.** `dep-dbrrquprr8ts738m9ne0`: `startedAt` 01:46:43 is earlier than the new instance's `createdAt` 01:46:46. `==> Deploying image` (01:46:43) prints before the app's first line (01:46:50.4).
5. **Not checked:** the pass-duration histogram on obs.bex.co. It is behind the ADR088 ops gate.
6. **Fixtures:** all deleted (`GET` 404).

**Verdict for t008:** bullets 3, 4 and 6 hold. Bullet 1 holds on bex-api's side (sub-second after the operator's verdict) but not end to end (17.4 s and 21.6 s against 10 s and 15 s). Bullet 2 is w21/064's operator-side lag. Bullet 5 needs the ops gate. The milestone stays blocked on w21/064 (operator side) and the obs.bex.co reading. Closing it as written would need bullets 1 and 2 met, or re-scoped to "bex-api adds ≤ 1 s to the operator's verdict" with the operator lag carried by w21/064.

### 2026-11-19 — unblock: production pin `7af50a28168d` carries the code (verified evidence)

- **Affected:** w5/m369 t008.
- **Source:** verified evidence, no user decision. The release gate recorded on the w5 board ("the next batched production deploy pins this code, then a worker replays the DoD on `bex-canary`") cleared with `826d32e42` (`chore(deploy): pin platform images to 7af50a28168d`). `git merge-base --is-ancestor <sha> 7af50a28168d` holds for `f076e96e7` (the watch, the suspension mark, the dispatch start), `6b185606d` (the fingerprint enumeration) and `2b2cae902` (w21/065, every Suspend and Resume reports its own pair). The production app cluster runs that pin's digest (`bex-api` and `bex-controller-manager` on `bex-operator@sha256:7ce6ae1e…`, the image `826d32e42` writes into `deploy/gitops/base/bex.yaml`).
- **Scope:** unchanged. The definition of done stands as written.
- **Next:** t008 replays the definition of done on production, workspace `bex-canary`, QA account. Production cluster reads now work from a worker session (`scripts/ops/fetch-app-kubeconfig.sh`), so bullet 5's histogram can be read from the in-cluster Prometheus, and the operator's own status-write times can be read beside bex-api's.

### 2026-11-19 — production replay on pin `7af50a28168d` (t008): DoD 1–6 hold

Workspace `bex-canary`, QA account, a run-minted API key (revoked afterwards) and the QA session (logged out afterwards). REST was polled every 1 s. The App CR and its pods were read every ~1 s from the production app cluster (`scripts/ops/fetch-app-kubeconfig.sh`, read-only), so each verdict is timed against the operator's own status write and the pod's Ready time, not only against public surfaces. Fixtures: a Free Go web service from `https://github.com/bex-co/bex`, root `examples/hello-go`; a Free image service on `mendhak/http-https-echo:31` that answers 200 and logs each request, used as the webhook target; a second such image service as the Suspend→Resume target; and a workspace webhook on `build_*`, `deploy_*` and `service_suspended`/`service_resumed`.

1. **A failed build reads Failed at once — holds.** `buildCommand: go build -o app ./does-not-exist`. The build log's `error: build command … exited with code 1` is stamped 08:27:08.898. The operator wrote `Build=False/BuildFailedUserError` at 08:27:12 (its `buildRun.finishedAt` 08:27:11), the row's `finishedAt` and `==> Build failed` are 08:27:13.143, and REST first read `build_failed` at 08:27:14.007: **+5.1 s** (bound 10 s; round 339 measured +17.4 s, round 250 ~46 s). The receiver logged `build_ended` and `deploy_ended` at 08:27:16.66, **+7.8 s** (bound 15 s; round 339 +21.6 s), each delivered once with 200.
2. **A successful deploy reads Live at once — holds.** Pod Ready (second precision, from the pod's `Ready` condition) to the row's `finishedAt` / REST `live`:
   - Go service, first good deploy (no predecessor serving): Ready 08:35:11 → `==> Your service is live` 08:35:13.13, about **2 s**.
   - Go service, redeploy with a healthy predecessor: Ready 08:41:10 → `finishedAt` 08:41:11.95, REST `live` 08:41:12.75, about **2–3 s**. The CR read `Running` with the new active revision at the same poll (08:41:12.43).
   - Image service, redeploy with a healthy predecessor: Ready 08:36:58 → `finishedAt` 08:36:59.60, REST `live` 08:37:00.27, about **2 s**; first deploy: Ready 08:23:37 → `finishedAt` 08:23:38.65.
   - The operator-side lag that kept bullets 1 and 2 open on 2026-11-14 (round 339) and that [w21/064](../../../w21/done/064.md) measured at 20–34 s did not reproduce in any of these four rollouts: the operator wrote each verdict within about 2 s of Ready, and bex-api followed within about 1 s.
3. **A quick Suspend→Resume is never lost — holds.** Six calls 5 s apart (suspend 08:39:17, resume 08:39:22, suspend 08:39:27, resume 08:39:33, suspend 08:39:38, resume 08:39:44) recorded three `service_suspended` and three `service_resumed`, alternating, each resume listed above its suspend. The last `service_resumed` is dated 08:40:05, the wake's Ready, by design (round 339). The webhook received all six with 200, at 3.4–9.4 s after each call (the last at 08:40:09.8, 4.8 s after its event).
4. **An image deploy starts when it started — holds.** First deploy: `startedAt` 08:23:05, new instance `createdAt` 08:23:06; `==> Deploying image` 08:23:05 before the app's first line 08:23:29.76. Redeploy: `startedAt` 08:36:36.893, new instance `createdAt` 08:36:38; `==> Deploying image` 08:36:36.893 before the new instance's first line 08:36:58.43.
5. **The pass is measured — holds.** The `bex_controlplane_` family is stored by production Prometheus, and the ADR088 `bex-api + gateways` dashboard provisioned on the `obs.bex.co` Grafana carries panels 32 (pass p50/p95) and 33 (kicks by source, status-watch failures), both rendering data. **Production baseline** (all bex-api replicas, 24 h to 08:43Z): 9,725 passes, p50 0.73 s, p95 2.36 s, p99 5.95 s, mean 0.94 s; last hour p95 1.49 s; 7 days p95 1.82 s over 52,414 passes. Kicks in 24 h: `watch` 3,929, `confirm` 84, `api` 81; 15 status-watch failures. The resync-without-watch half had no test (the no-watch controls only show the deploy does not close early), so t008 added `TestResyncClosesADeployWhileTheStatusWatchIsDown` (`lego/backend/internal/store/app_status_watch_test.go`): with every watch refused, a 100 ms resync alone closes a failed and a good rollout, the refusals are counted, and no watch kick fires. It fails when `Run` stops resyncing and when a refused watch is not counted (both mutations checked).
6. **Fixtures — deleted.** The webhook and all three services answered `DELETE` 204 and then `GET` 404; their App CRs are gone.
