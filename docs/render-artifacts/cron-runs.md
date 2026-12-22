# Render cron-job runs contract

> bex's cron-job design (the `cron_job` type, CronJob mechanism, run history, and this contract) is consolidated in [ADR038-cron-jobs.md](../ADR038-cron-jobs.md). This file is the pinned Render-side capture it references.

Verified against Render's live public OpenAPI on 2026-07-14:

- OpenAPI: <https://api-docs.render.com/openapi/render-public-api-1.json>
- Trigger reference: <https://api-docs.render.com/reference/run-cron-job>
- Cancel reference: <https://api-docs.render.com/reference/cancel-cron-job-run>
- Cron execution behavior: <https://github.com/render-oss/skills/blob/main/skills/render-cron-jobs/SKILL.md>
- Official MCP server: <https://github.com/render-oss/render-mcp-server>

## Current Render REST contract

Render currently exposes one path:

| method | path | behavior | response |
| --- | --- | --- | --- |
| `POST` | `/v1/cron-jobs/{cronJobId}/runs` | cancel an active run, then trigger a replacement | `200` + `cronJobRun` |
| `DELETE` | `/v1/cron-jobs/{cronJobId}/runs` | cancel the currently running execution | `204`, empty body |

The current spec has no list-runs route, no get-run-by-id route, and no per-run cancel route. Those three routes described in `w2/m36` are therefore bex extensions, not current Render endpoints:

- `GET /v1/cron-jobs/{id}/runs`
- `GET /v1/cron-jobs/{id}/runs/{runId}`
- `POST /v1/cron-jobs/{id}/runs/{runId}/cancel`

bex also implements Render's current `DELETE .../runs` route. Its explicit per-run cancellation returns `409` for an already-terminal run; Render's current cancel-current OpenAPI only documents `204` plus infrastructure/auth errors and does not specify a terminal-run response. A conflict is preferable to a silent successful no-op.

Render documents a single concurrent cron execution. A manual trigger while one is active cancels the active execution before starting the replacement. bex applies `ForbidConcurrent` to scheduled Kubernetes CronJobs and carries cancel-old plus trigger-new intent in the same App spec update for manual runs.

**A canceled run stays canceled (w4/m114 t001).** `spec.cancelRun` is a single slot the API reuses for every cancellation, and `spec.runAt` is never cleared when its manual run ends — so the operator's no-recreate guard, which used to consult that slot alone, was disarmed by the next unrelated cancel and recreated the canceled Job (observed in production 2026-09-17: a canceled manual run returned to `pending` and executed two fresh attempts). The guard now reads terminal HISTORY (`status.runs`, which deliberately retains terminal entries across Job GC and across the deletion a cancel performs) and keeps the cancel slot only as a second term. A canceled, failed or succeeded manual run is never recreated while its `runAt` stands; a fresh trigger mints a new `runAt`, hence a new Job name, and runs normally.

**Long service names schedule like short ones (w7/m154).** Render places no Kubernetes-derived cap on a cron job's name, but the API server rejects CronJob names over 52 characters (the spawned Jobs append a timestamp). A 54-character accepted cron service therefore failed every reconcile in production (2026-09-28). The scheduled CronJob is now named by `appv1alpha1.CronJobName`: the App name unchanged while it fits — so every existing schedule keeps its identity — and a stable, hash-bound 52-character fit beyond it. Manual-run Job names (`ManualCronRunJobName`) are fitted to the 63-character label limit the same way, so run ids for names that already fit are unchanged and every surface (REST `POST .../runs`, GraphQL `runCronJob`, MCP `run_cron_job`, dashboard Trigger Run) still derives the same `crr-…` id from the one shared function. The KeyValue and disk backup CronJobs use the same 52-character bound.

## Run object

`cronJobRun` has:

| field | type | required | bex source |
| --- | --- | :-: | --- |
| `id` | string | yes | deterministic `crr-…` derived from the backing Kubernetes Job name via `internal/id` |
| `status` | enum | yes | `pending`, `successful`, `unsuccessful`, or `canceled` |
| `startedAt` | RFC3339 date-time | no | app container start (`containerStartedAt`, w35/m934); omitted while waiting for a node/pull or if the container never started; falls back to Job `status.startTime` for historical pre-w35/m934 runs |
| `finishedAt` | RFC3339 date-time | no | completion/failure transition or accepted cancellation time |
| `triggeredBy` | string | no | email of the user who triggered the run, recorded by bex-api at the trigger (w4/631); absent on scheduled runs |
| `canceledBy` | string | no | email of the user who canceled the run (per-run cancel, `DELETE …/runs`, or a manual trigger that replaced it); only on a run that ended canceled |

The CR keeps mechanism-facing `Running`/`Succeeded`/`Failed`/`Canceled` values; bex-api maps them to Render's wire enum. Actors live in `cron_run_actors`, not on the Job; the email form is a bex choice Render's spec does not pin ([ADR038 § Run actors](../ADR038-cron-jobs.md#deliberate-divergences)).

## Paging and IDs

The bex list extension uses Render's standard array item envelope:

```json
[{ "cronJobRun": { "id": "crr-…", "status": "successful" }, "cursor": "crr-…" }]
```

`cursor` is the last run's stable derived ID, and `limit` follows the shared 1–100/default-20 REST rule. Unknown cursors return an empty tail. GraphQL and MCP return the same run fields; their clients page by echoing the final run ID.

The derived ID deliberately hides the Kubernetes Job name while remaining stable across reads and after Job garbage collection. `App.status.runs` retains terminal history, capped at ten entries. The run reads go past it: finished runs that status has evicted are read back from their durable `cron_job_run_started`/`_ended` facts (w3-routine/m366), so list, get and cancel reach any run recorded since 2026-08-16.

## Service field

Render's cron service details include `lastSuccessfulRunAt` as an RFC3339 date-time. bex derives it from the newest successful `status.runs` entry and exposes it as `serviceDetails.lastSuccessfulRunAt` on REST and `Service.lastSuccessfulRunAt` on GraphQL.

## MCP

Render's official MCP server added `run_cron_job` and `cancel_cron_job_run` on 2026-11-16 (render-mcp-server #268, pinned at `a18ef3e` by w3-routine/068). Its `run_cron_job` takes `serviceId` and an optional `cancelActiveRun`: it reads the cron job's recent `cron_job_run_started`/`_ended` events and refuses while the latest run has not ended unless `cancelActiveRun` is true, then calls `POST .../runs` and answers `{run, canceledRun?, warning?}`. Its `cancel_cron_job_run` takes only `serviceId`, calls `DELETE .../runs` and answers `{serviceId, canceled: true}`; with no run in progress it returns whatever the API returns. bex's tools of those names take that contract over the same service-layer verbs REST and GraphQL use: `run_cron_job` refuses with `CRON_RUN_ACTIVE` unless `cancelActiveRun` is true, and `cancel_cron_job_run` given only `serviceId` cancels the run in progress, a conflict when none is, as bex's `DELETE` answers. Its optional `runId` (cancel one pending run) and the canceled `run` in its answer are bex extensions. `list_cron_job_runs` and `get_cron_job_run` remain extensions; Render's server has no run reads.

## Dashboard (w5/m60)

The cron-job runs panel now reaches the two previously dashboard-unconsumed verbs, matching Render's cron page interactions:

| Closure | Verdict | Notes |
| --- | --- | --- |
| Trigger Run (`runCronJob`) | ✅ match | A confirmed **Trigger Run** button in the runs-panel header fires `runCronJob(id)` and refetches the history so the new run appears with live status. Any backend error is surfaced **inline**, not swallowed in a toast. **Trigger-during-active is preemption, on every surface (corrected w4/m114 t003).** `TriggerCronRun` cancels the active run and returns the new pending one in a single spec update (`apps/service.go`'s `pendingCronRun` → `spec.cancelRun` + `spec.runAt`), which is Render's own cancel-then-replace — so the earlier claim on this row that bex "rejects while one is active" was never the shipped behavior, and the dashboard's disabled button was the only surface enforcing it. Found live 2026-09-17: the button was disabled with "A run is already in progress" while the same instant's direct `runCronJob` returned a pending run and flipped the active one to `canceled` — and the disabled button blocked the one in-product way to preempt a wedged run. The button now stays enabled during an active run and its confirm dialog names the consequence ("A run is already in progress. Triggering now cancels it and starts a new run immediately, outside the schedule."). |
| Run detail (`cronJobRun`) | ✅ match | A history row expands to a detail read via `cronJobRun(serviceId, runId)` — status, absolute start/finish timestamps, computed duration, and the run id (the row shows only relative start + duration). A stale/unknown run id renders an explicit error, never a blank panel. |

Cross-surface: the UI's semantics equal the REST/MCP verbs — `runCronJob` = MCP `run_cron_job` = `POST .../runs`; `cronJobRun` = MCP `get_cron_job_run` = `GET .../runs/{runId}`. No new drift filed. Verified by the dashboard suite (`use-cron-runs`/`cron-runs-section` trigger, active-run rejection, detail-expand, and detail-error tests); the live browser walk was infra-blocked in-session (dev-5 unraisable) and is folded into the shared w5/m60 deferral note.

## Deferred m60 walkthrough closeout (2026-09-06)

The remaining notification/registry checks from `w5/029` passed on production with disposable fixtures, now deleted; see `w5/done/029.md` for exact outcomes and artifacts. The dated 2026-08-08 cron Trigger Run and run-detail proof is retained there. No fresh terminal cron-run capture is claimed by this follow-up.

## Scheduling and retry evidence correction — 2026-10-01 (w5/069)

[Render's current cron documentation](https://render.com/docs/cronjobs#single-run-guarantee) distinguishes three guarantees: at most one active run, cancel the active run before a manual replacement, and delay the next scheduled run until the current one finishes. It also documents a twelve-hour runtime limit. It does not establish a no-retry policy; sequential attempts within one run do not alone violate single-run concurrency. No authenticated Render execution capture was available in this verification.

The shipped w8-routine/028 correction sets `backoffLimit: 0` on scheduled and manual Jobs, guarded by `TestCronRunsExecuteOnce`. That is bex's current execution policy, not proven Render retry parity. The historical inference in w8-routine/028 that Render necessarily executes a failing command once is unverified; its measured seven attempts remain valid historical evidence of bex's former retry policy.

Likewise, `ForbidConcurrent` alone does not establish the entire Render scheduling contract. [Kubernetes documents](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/) that missed ticks can be scheduled after the prior run completes and that unsuspending without a starting deadline permits catch-up. Thus earlier descriptions of ticks being permanently skipped, including operator comments, must not be read as proof that no delayed execution occurs. Actual Job ownership, scheduled timestamps and Pod execution intervals are required to distinguish concurrency, delayed scheduling and status-projection lag.

## Manual preemption handoff — 2026-10-02 UTC (w5/m106)

The local baseline reproduced concurrent container execution during foreground cancellation: the schedule reopened before the manual replacement could start, allowing a missed tick to catch up. The operator now pauses the CronJob before deleting the previous Job, waits for foreground deletion, and checks current CronJob-owned Jobs absent from API history. Extra cancellations are recorded before deleting their backing Jobs; canceled outcomes survive subsequent history refreshes.

REST and GraphQL live reads matched the dashboard run table. REST and MCP use the same `TriggerCronRun` / `CancelCronRun` core as GraphQL; the dashboard calls those GraphQL operations. Focused adapter tests cover all three API surfaces. No API schema or UI implementation change is required.

Evidence and exact local replay boundaries are retained with [w5/m106](../../.pm/w5/done/m106/README.md). This is a single-App, direct-reconcile check on dev-5, bypassing the production manager's watch/cache delivery. A successful local handoff does not establish global race freedom: Kubernetes exposes no suspension acknowledgement excluding a scheduler create already in flight. The original production incident acceptance stays with w4/m114; Render retry behavior remains unverified.

## Run configuration and command edits (2026-12-07)

Render changed which values a cron run uses on 2026-12-07. The [changelog entry](https://render.com/changelog/cron-jobs-now-require-a-deploy-to-apply-environment-variable-changes) reads: "When you update the environment variables for a cron job, those changes now take effect with the cron job's next successful deploy. Until then, runs continue using the most recently deployed set of environment variables." and "Previously, environment variable changes that you saved without deploying would also take effect when you triggered a manual run or edited the cron job's command. Now, all types of runs handle environment variable changes identically." The [cronjobs](https://render.com/docs/cronjobs) page (hash `be81b622789d`, read 2026-12-08) added: "If you make changes to a cron job's environment variables, those changes are not applied until the cron job's next successful deploy. Until then, all runs continue using the values from the most recent successful deploy."

Render's dashboard bundle (entry `index-x-HV1IxE.js`, chunk `cronjob-C8t_DPZ1.js`, read 2026-12-08 without sign-in through `scripts/lib/render_dashboard_ops.py`'s crawl) shows which cron edits start a build. The cron Settings page shows the **Command** row only when the cron's environment is neither `docker` nor `image`, and the **Docker Command** row only when it is one of them. A Command save refetches the cron job and leaves edit mode; it shows no toast and opens no page. A Docker Command save that answers a build opens that build's deploy page.

| Render mutation | Answers | bex field | bex since w10/m866 |
| --- | --- | --- | --- |
| `updateCronJobCommand` (native cron's Command) | `...cronJobFields` only: no build | `spec.command` of a cron built from its repository by a native runtime (`appv1alpha1.CronCommandOperational`); GraphQL `setStartCommand` or `updateCronJob`, REST `envSpecificDetails.startCommand`, MCP `startCommand` or `command` | the next run uses it: no build, no deploy, no release; the dashboard's Command row leaves Edit with no toast, as Render's does (w9-routine/149) |
| `updateCronJobSchedule` | `...cronJobFields` only | `spec.schedule` | the next run follows it (operational since w5/m18) |
| `updateCronJobDockerCommand` (Docker or image cron) | `id`, `dockerCommand`, `build { id }` | `spec.command` of a Docker or prebuilt-image cron; REST `dockerCommand` or `startCommand` | the dashboard save deploys it (`settings_change`), and that deploy reads the values saved for it, as Render's build and deploy do |
| `updateCronJobBuildCommand`, `…Branch`, `…BaseDir`, `…DockerfilePath`, `…Plan`, `updateCronJob` | `build { id }` (or `...buildFields`) | the build settings, branch, root directory, Dockerfile path, plan | unchanged: each deploys |

Which values a run reads:

- Every run, scheduled or manual (Trigger Run), starts from the CronJob template of the release that serves, whose environment, secret files and env group values are that release's config snapshot (`ensureReleaseConfigSnapshot`). A value saved with **Save only** waits for the next release.
- A native cron's command edit opens no release, so the runs after it read the same snapshot with the new command, launched as bash arguments to the native image's entrypoint (w8/350). Before w10/m866 the command was release identity, and the dashboard's save (through `spec.startCommand`, a build input of a native cron) rebuilt the cron and opened a `settings_change` deploy whose new snapshot carried every Save-only value into later runs: the behavior Render removed.
- While another release builds, the served CronJob keeps its template and takes the edited command (`carrySavedCronCommand`); a Restart or rollback of a native cron brings back that release's build, environment and start command, and its runs still read the saved command, as they read the saved schedule. [Render's rollback table](https://render.com/docs/rollbacks) lists the start command as restored for services in general and says nothing of a cron job's command, which Render's own dashboard saves without a deploy, so what a cron rollback runs on Render is unverified.

**REST and MCP.** Render's [Update service](https://api-docs.render.com/reference/update-service) reference says "Update service allows you to update the configuration details of service, such as start commands and branches. Changes will not be deployed automatically. Instead you must call the deploy API to have changes pushed out to your service". A native cron's command edit deploys nothing on Render's dashboard either, and the reference does not say whether a cron run before the next deploy reads a saved start command. Render's official MCP server has no tool that changes a service's command (`render-mcp-tools.json`), so bex's `update_service` is an extension that follows REST. **Recommendation, not documented Render behavior** (ADR008 Render parity first): a native cron's command saved through REST `PATCH /v1/services/{id}` or MCP `update_service` reaches the next run as the dashboard's save does, with no deploy row and `undeployedChanges` false, so the three surfaces read and behave alike. A Docker or prebuilt-image cron's command, which Render builds and deploys from its dashboard, stays held for the next deploy on REST and MCP (w8/m135).
