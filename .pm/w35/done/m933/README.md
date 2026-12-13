# w35 · m933 — bex's own node scale-down and drains no longer kill cron runs or blame the customer

**Worker:** worker35 **Goal:** a cron run is stopped only by its own command, a cancel, a suspend or the 12-hour bound, as on Render, and a platform disruption is reported as one **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Keep the autoscaler from scaling down a node under an active cron run — **DONE** | 40m | — |
| [t002](done/t002.md) | Report a platform disruption as an eviction, not as the customer's exit code — **DONE** | 45m | — |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 15m | t004, t005 |

## Definition of done

- A node running an active cron run is not removed by the cluster autoscaler.
- A run ended by a platform disruption reads `reason.evicted` on REST, GraphQL and MCP events and in the email, never the customer's exit code or a success.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** long cron runs finish instead of being cut short by bex's own scale-down, and the rare platform interruption is labeled honestly.
- **Why now:** it is small and independent, and every long run on a pool that scales from zero (the larger plans' `bex-tenant-xl`) is exposed today; `deploy/gitops/base/tenant-headroom.yaml` already records the autoscaler evicting a tenant pod in production.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: "Render stops an active run after 12 hours" ([cronjobs](https://render.com/docs/cronjobs), read 2026-12-10); nothing documents a platform cutting a run short.
- bex: see t001–t002 Context.

## Render parity audit (t003, 2026-12-13)

| Surface | Checked against Render (`render.com/docs/cronjobs`, pinned OpenAPI `Cron Job Run Ended`) | Result |
| --- | --- | --- |
| Autoscaler scale-down protection (`cronPodSpec`, restored-over-cancel, held pending build) | Render stops active runs only after 12 hours; CA scale-down never evicts active cron run pods (`cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` on scheduled and manual templates; CA ignores terminated pods); no release fingerprint change or deploy on operator upgrade | Parity on CA scale-down (`TestCronRunSafeToEvictAndPreUpgradePaths`, `cron_run_eviction_envtest_test.go`). Remaining drift: planned CAPI node rollout drains bypass `safe-to-evict: "false"` because `bex-drain-guard` holds only ReplicaSet pods (`drainguard.go:346`); filed as follow-up `w35/004` (`t001` Out of scope) |
| Cron run outcome (REST `GET /v1/cron-jobs/{id}/runs`, `/runs/{runId}`, GraphQL `cronJobRuns`/`cronJobRun`, MCP `list_cron_job_runs`/`get_cron_job_run`, Dashboard Runs) | `cronJobRun.status` enum (`unsuccessful`, never `successful` even when container exited 0 on SIGTERM; never advances `lastSuccessfulRunAt`) | Parity (`TestDisruptedExitZeroCronRunEndsEvictedAndStaysEvictedAfterPodGC`, `cron_run_eviction_envtest_test.go`, `TestCronRunImagePullFailedReadsUnsuccessfulAcrossSurfaces`) |
| `cron_job_run_ended` service event (REST `GET /v1/services/{id}/events`, `GET /v1/events/{eventId}`, GraphQL `serviceEvents`/`serviceEvent`, MCP `list_events`/`list_service_events`/`get_service_event`, webhooks, Dashboard Events) | Render OpenAPI `Cron Job Run Ended` (`cronJobRunId`, `status: "unsuccessful"`, `reason: {"evicted": true}` with no `nonZeroExit`; GraphQL `status: "failed"`, `reasonCode: "evicted"`, `exitCode: null`; webhook delivery + hydration; Dashboard Events renders `services.eventsReason.evicted` in all 8 locales); genuine non-zero exits keep `nonZeroExit` | Parity (`TestCronRunEvictedAcrossSurfaces`, `TestRenderEventDetailsMatchTheirMember` 0 violations, `TestFailedCronRunRecordsWhyItFailed`, `cron_run_eviction_envtest_test.go`) |
| Failure email (`AlertEmailWorker`) and push (`PushWorker`) | `AlertEmailCronFailed` appends `"The run was evicted from its node before it finished."` (honoring `notificationsToSend`); push reports `"<name> cron run was evicted."` | Parity on eviction attribution; Render's exact cron-eviction email copy is uncaptured (bex reuses `services.eventsReason.evicted`, noted in `docs/ADR018/services-lifecycle.md`) |
