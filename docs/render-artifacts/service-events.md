# Service events: Render comparison and bex contract

**Captured:** 2026-07-18 **Render dashboard:** authenticated Events tab for `srv-caijkqarrk01jalurn90` **bex report:** `dashboard.bex.co/services/srv-d9bj8s3eg85c7390eb9g/events` returned a successful but empty view

## Evidence and root cause

The Render dashboard capture showed a paged, weeks-long timeline and a searchable grouped event filter. Render's current [List events API](https://api-docs.render.com/reference/list-events) still defaults `startTime` to one hour ago and returns cursor-bearing pages. Its 39-value public enum does not exactly match every dashboard label: for example, the dashboard calls `plan_changed` “Instance Type Changed,” and the supplied filter exposes “Branch Changed” while the public enum exposes only `branch_deleted`. Render's [webhook event documentation](https://render.com/docs/webhooks) confirms the availability, autoscaling, image-pull, ignored-commit, and maintenance-mode wire names and the `fromInstances`/`toInstances` autoscaling details.

bex's page was empty because the shared dashboard operation sent neither `startTime` nor `endTime`. `events.Service.List` correctly applied Render's one-hour API default, so a quiet service received `200 []` even though older rows existed. The route also requested only 20 rows and discarded every cursor. Metrics reused the same hook, so chart ranges wider than one hour also had incomplete event markers.

The fix leaves the REST default compatible and makes dashboard intent explicit:

- Events starts with a bounded 30-day window, cursor-loads all pages in that window, then steps backward through preceding bounded windows to service creation.
- Metrics sends the exact selected chart range and accumulates all cursor pages.
- Both clients deduplicate by stable event id; refetch resets accumulated paging state.
- The Events filter is a grouped, searchable multi-select over every event type bex can actually emit. Unsupported mechanisms never appear as dead choices.

## Supplied dashboard-label matrix

The result supports **19 of the 31 supplied labels** truthfully: 10 existing sources plus 9 new durable facts. w9-routine/m345 adds four more (Pipeline Minutes Exhausted and the three Edge Cache labels), for 23.

| Group | Supplied label | bex wire type | Disposition and source |
| --- | --- | --- | --- |
| Deploy | Deploy Started | `deploy_started` | Existing: deploy row `created_at` |
| Deploy | Deploy Ended | `deploy_ended` | Existing: deploy row terminal `finished_at` |
| Deploy | Image Pull Failed | `image_pull_failed` | Added: current-release `ImagePullBackOff` observation with bounded reason, deploy id, and image; emitted immediately while deploy retry/timeout policy remains unchanged. Its `message` names one of Render's four causes since w4/m669, or the platform's own failure since w27/014 (below) |
| Deploy | Initial Deploy Hook Started | — | Omitted: Render preview-initialization mechanism; preview environments are a rejected product anti-goal |
| Deploy | Initial Deploy Hook Ended | — | Omitted: same preview-only source boundary |
| Deploy | Pipeline Minutes Exhausted | `pipeline_minutes_exhausted` | Added (w9-routine/m345): a deploy whose build the operator refused because the workspace used its plan's pipeline minutes (w6/m308), one fact per refused deploy beside its failed `deploy_ended`; details `buildId` (the deploy) and the deploy's `trigger` |
| Service Status | Resumed | `suspender_removed` | Existing: accepted user resume intent with actor |
| Service Status | Suspended | `suspender_added` | Existing: accepted user suspend intent with actor |
| Service Status | Instance Failed | `server_failed` | Added: previously healthy service gets a concrete readiness/container failure, including a failed new rollout instance; the reason is what stopped the instance ([ADR004](../ADR004-app-deployment.md#an-outage-names-what-stopped-the-instance-w3-routine289-2026-12-28)) |
| Service Status | Server Restarted | `server_restarted` | Existing: accepted restart with triggering user (w4/379: fires from `deploys.Restart`, which every restart surface runs; the restart deploy row's `deploy_started`/`deploy_ended` fire alongside. The store-less `apps.Restart` path went in w22/m1227) |
| Service Status | Service Resumed | `service_resumed` | Added: operator-observed convergence from Hibernated to Running |
| Service Status | Service Suspended | `service_suspended` | Added: operator-observed convergence to Hibernated |
| Service Status | Service Recovered | `server_available` | Added: unhealthy-to-healthy observed edge |
| Scaling | Autoscaling Started | `autoscaling_started` | Added: typed App status transition, REST/MCP/GraphQL `fromInstances`/`toInstances`, optional rounded `currentCPU`/`targetCPU`/`currentMemory`/`targetMemory` percentages for evaluated dimensions (since w33/m752), and GraphQL `autoscalingReason { direction resource }` (since w37/034) |
| Scaling | Autoscaling Ended | `autoscaling_ended` | Added: target replica count becomes ready; REST/MCP keep Render's `{fromInstances, toInstances}` member schema unchanged while GraphQL exposes Render's typed `autoscalingReason { direction resource }` from the triggering transition's utilization snapshot (since w37/034) |
| Scaling | Autoscaling Config Changed | `autoscaling_config_changed` | Existing: typed previous/current min/max, and since w4/m335 the CPU and memory targets; REST `fromConfig`/`toConfig` in Render's autoscaling config shape with `criteria`. Producers: `apps.SetAutoscaling` / `apps.DeleteAutoscaling`, and since w9-routine/092 a Blueprint sync or deploy whose `scaling:` turns autoscaling on or changes it, or whose `numInstances` turns it off |
| Scaling | Instance Count Changed | `instance_count_changed` | Existing: manual typed from/to count. Producers: `apps.Scale`, and since w9-routine/092 a Blueprint sync or deploy that changes an existing service's `numInstances` |
| Scaling | Branch Changed | `branch_changed` | Added bex extension: source edit with typed from/to branch; Render public enum has no equivalent `branch_changed` wire type |
| Scaling | Commit Ignored | `commit_ignored` | Added: signed matching push rejected by skip phrase, root directory, or build filter |
| Scaling | Instance Type Changed | `plan_changed` | Existing: Render's documented dashboard label for `plan_changed`. Producers: `apps.SetPlan` (the plan verb and a service PATCH's `plan`), and since w9-routine/091 a Blueprint sync or deploy that changes an existing service's `plan:`; details are Render's `from`/`to` plan names, and a change to another spelling of the current plan records nothing |
| Scaling | Workflow Deploy Started | — | Omitted: workflows/tasks are a product anti-goal |
| Scaling | Workflow Deploy Ended | — | Omitted: workflows/tasks are a product anti-goal |
| Maintenance | Maintenance Started | — | Omitted: provider platform-maintenance orchestration is a product anti-goal |
| Maintenance | Maintenance Ended | — | Omitted: same provider-maintenance source boundary |
| Maintenance | Maintenance Deploy Started | — | Omitted: same provider-maintenance source boundary |
| Maintenance | Maintenance Deploy Finished | — | Omitted: same provider-maintenance source boundary |
| Maintenance Mode | Config Changed | `maintenance_mode_enabled` | Existing: typed accepted maintenance-mode toggle; details carry Render's `enabled` (w3-routine/m317) |
| Maintenance Mode | URI Updated | `maintenance_mode_uri_updated` | Existing: accepted URI update; since w3-routine/m317 details carry Render's required `fromURI`/`toURI` (the service's own `maintenanceMode.uri`, readable on the service) |
| Edge Cache | Enabled | `edge_cache_enabled` | Added (w9-routine/m345): an `apps.SetCacheProfile` save that turned caching on (edge caching, w5/m151); details `trigger` `{manual, user, system}`. Since w9-routine/088 also a plan change from Free to a paid plan that restarted a saved profile's cache (`system: true`) |
| Edge Cache | Disabled | `edge_cache_disabled` | Added (w9-routine/m345): a save that turned caching off; a save that keeps caching on records no event. Since w9-routine/088 also a plan change to Free that stopped a saved profile's cache (`system: true`) |
| Edge Cache | Purged | `edge_cache_purged` | Added (w9-routine/m345): `apps.PurgeCache` on a caching web service |

## One durable fact path

The service feed remains one projection, not nine bespoke emitters:

| Source | Owns | Idempotency |
| --- | --- | --- |
| `deploys` | deploy start/end | one stable deploy id plus phase |
| `audit_events` | accepted API intent/configuration | immutable audit id |
| `service_event_facts` | observed status and signed-Git decisions | producer-supplied stable `source_key` primary key |

`service_event_facts` is deliberately closed: a checked fifteen-type discriminator (w7/m66 added the deploy-lifecycle kinds below), checked public reason codes, a checked `status` column (`succeeded|failed|canceled`), and dedicated deploy/image/instance/count/branch/commit columns. It has no details JSON, generic message, or value column. The operator remains database-free; it exposes only typed autoscaling status on the App CR. bex-api's control-plane reconciler records observed phase/readiness/autoscaling edges and advances its phase/readiness checkpoint in the same transaction.

Facts retain two timestamps for two different contracts. `at` is the original occurrence time used by REST, GraphQL, MCP, dashboard, Metrics, and webhook payloads. `recorded_at` is insertion time used only by the outbound worker's durable watermark. This prevents a delayed operator observation with an older `at` from falling behind an already-advanced webhook cursor.

Every surface derives the same `evt-…` id from the same source key:

- REST: Render-compatible bare `[{event,cursor}]` with default one-hour API window.
- GraphQL: the same ids/types/timestamps plus flattened typed detail fields.
- MCP `list_events` (Render's tool, w1/m165): Render's text, the event array then the last event's `cursor:` line. It takes Render's `eventTypes` array and defaults to the last 7 days. Its alias `list_service_events`, with a `type` string and the one-hour default, was retired in w22/m1228 ([the removal record](deprecated-surface-removal-2026-12-27.md)). A type filter with several types (REST `?type=a,b`, the array, or GraphQL `type: "a,b"`) is one union pushed down to SQL.
- Events and Metrics: explicit-range consumers of the GraphQL feed.
- Outbound webhooks: the same fact source and derived id; thin signed payloads remain value-free.

## Deploy-lifecycle events (w7/m66)

The 2026-07-18 capture above covered the 31 labels of one supplied dashboard filter. Render's full event taxonomy is larger, and its timeline shows the build and pre-deploy beats as **distinct entries** rather than folding them into the deploy pair. w7/m66 closes that gap for the beats bex has a durable source for — the same `service_event_facts` path, extended with a checked `status` column:

| Render timeline entry | bex wire type | Source | Detail |
| --- | --- | --- | --- |
| Build started | `build_started` | control-plane reconciler observing a repo/Dockerfile-backed deploy's BuildKit build phase (ADR034) | deploy id, image |
| Build ended | `build_ended` | same, once the deploy leaves the build phase | `buildStatus` = `succeeded`\|`failed`\|`canceled`, and Render's integer `status` beside it ([w37/m890](#terminal-outcomes-read-live-on-render-w37m890-2026-12-26)) |
| Pre-deploy started | `pre_deploy_started` | reconciler observing `App.status.preDeploy` (w1/m33), start stamp | `deployId`, and the run's `dce-` `deployCommandExecutionId` (the deploy's id re-kinded, w37/057) |
| Pre-deploy ended | `pre_deploy_ended` | same, terminal state | `preDeployStatus` = `succeeded`\|`failed`\|`canceled`, and Render's integer `status` beside it ([w37/m890](#terminal-outcomes-read-live-on-render-w37m890-2026-12-26)); `deployId` and `deployCommandExecutionId` sent as `""` on REST and MCP, as Render's (w37/057), while GraphQL's `deployId` keeps the deploy; `deploy_ended` keeps its own `preDeployStatus` |
| Initial deploy hook started | `initial_deploy_hook_started` | reconciler observing `App.status.initialDeployHook` (w33/m435, w33/m750), start stamp | `details.deployId` |
| Initial deploy hook ended | `initial_deploy_hook_ended` | same, terminal state | `details.deployId` (REST/MCP); GraphQL `details.status` = `succeeded`\|`failed` |
| Job run ended | `job_run_ended` | `internal/jobs` syncing a one-off job to a finished state | `details.status` = `succeeded`\|`failed`\|`canceled` (alongside the existing `job_started`/`job_canceled`) |
| Branch deleted | `branch_deleted` | the GitHub webhook's branch-delete signal (`push` with `deleted:true`, or the `delete` event) — auto-deploy is disabled | deleted branch in `branchFrom` |

Image-backed services (no build phase) emit no `build_*`; services with no pre-deploy command emit no `pre_deploy_*`; a canceled job records `job_run_ended` with status `canceled` beside its `job_canceled` (w6/264: the pinned OpenAPI types Job Run Ended's `status` as the job status enum, `canceled` included, as Cron Job Run Ended's). Each fact is idempotent by `source_key` (`deploy:<id>:build_started`, `job:<id>:run_ended`, `git:<delivery>:<app>:branch_deleted`), so re-observing across resyncs never double-records. To catch branch deletions made through the GitHub UI (not `git push --delete`), the self-hosted GitHub App must also subscribe to the `delete` event ([docs/ADR026-github-integration.md](../ADR026-github-integration.md)).

### Terminal outcomes, read live on Render (w37/m890, 2026-12-26)

**Captured** on 2026-12-26 from 05:04 to 05:09 UTC through Render's public API, with the API key of a disposable Render test workspace. One disposable Starter web service (Node, Oregon, `autoDeploy: no`, built from the public `render-examples/express-hello-world` repository) was created for the capture, deployed six times and deleted 4 minutes 35 seconds after it was created. `GET /v1/services/<service>` then answered 404 `not found: service: <service>`. Billed by the second at Starter's $7 a month, it cost under one cent. Nothing else in the workspace was changed.

| Deploy | Settings | Deploy status |
| --- | --- | --- |
| 1, the create's own | build `yarn`, pre-deploy `echo predeploy-ok`, start `node app.js` | `live` |
| 2 | pre-deploy `exit 1` | `pre_deploy_failed` |
| 3 | build `exit 1`, pre-deploy restored | `build_failed` |
| 4 | start `exit 1`, build restored | `update_failed` |
| 5 | build `sleep 90 && yarn`, canceled while building (`POST /v1/services/<service>/deploys/<deploy>/cancel`) | `canceled` |
| 6 | pre-deploy `sleep 90`, canceled while it ran | `canceled` |

Each deploy's window was read with `GET /v1/services/<service>/events?startTime=…&endTime=…&limit=100`, and every listed event again with `GET /v1/events/<event>`. There were 32 events: six each of `build_started`, `build_ended`, `deploy_started` and `deploy_ended`, and four each of `pre_deploy_started` and `pre_deploy_ended` (deploys 3 and 5 never reached the pre-deploy step). Every retrieve answer equals its list item's `event` object. The terminal details, by type and outcome, with ids left out:

| Type | Named outcome | `details.status` | `details.reason` |
| --- | --- | --- | --- |
| `build_ended` | `buildStatus: succeeded` | `2` | `{}` |
| `build_ended` | `buildStatus: failed` | `3` | `{"buildFailed": {"id": "<its bld- id>"}, "failure": {"evicted": false, "nonZeroExit": 1}}` |
| `build_ended` | `buildStatus: canceled` | `4` | `{}` |
| `deploy_ended` | `deployStatus: succeeded` | `2` | `{}` |
| `deploy_ended` | `deployStatus: failed`, the build failed | `4` | `{"buildFailed": {"id": "Exited with status 1"}, "failure": {"evicted": false, "nonZeroExit": 1}}` |
| `deploy_ended` | `deployStatus: failed`, the pre-deploy command failed | `4` | `{"failure": {"evicted": false, "nonZeroExit": 1}}` |
| `deploy_ended` | `deployStatus: failed`, the start command exited 1 | `4` | `{"failure": {"evicted": false, "nonZeroExit": 1}}` |
| `deploy_ended` | `deployStatus: canceled`, in the build or the pre-deploy step | `5` | `{}` |
| `pre_deploy_ended` | `preDeployStatus: succeeded` | `1` | `{}` |
| `pre_deploy_ended` | `preDeployStatus: failed` | `2` | `{"failure": {"evicted": false, "nonZeroExit": 1}}` |
| `pre_deploy_ended` | `preDeployStatus: canceled` | `3` | `{}` |

- **`status` is always there, as an integer.** Every terminal event carried it on both reads, a JSON integer, as the pinned schema's deprecated `"type": "integer"` says. The schema lists no values. Each type numbers its outcomes its own way, so the value is no shared enum, and every kind of deploy failure reads `failed` and `4`. No outcome read `1` on `build_ended` or `deploy_ended`, or `3` on `deploy_ended`.
- **`pre_deploy_ended` names nothing.** All four sent `deployId: ""` and `deployCommandExecutionId: ""`. Their `pre_deploy_started` named the deploy (`dep-…`) and an execution id of its own kind (`dce-…`, not the deploy's). The schema requires both as strings and says nothing of empty ones.
- **Only the first deploy's started events carried `trigger` here.** The create's deploy sent `trigger` on `deploy_started` and `build_started` (`firstBuild: true`, the five other flags false). The five deploys triggered with `POST /v1/services/<service>/deploys` sent no `trigger`, though both members list it as required. Two later reads on Free services found it on every deploy the same `POST` started ([w37/058's](#rollout-exits-read-live-on-render-w37058-2026-12-27) and [w37/060's](#started-events-trigger-read-live-on-render-w37060-2026-12-27), below).
- **`timestamp` carries the fraction of a second,** trimmed as Go's RFC3339Nano trims it (`…T05:05:03.536704Z`, `…T05:06:49.5293Z`, `…T05:06:08Z`), on both reads.

**bex (w37/m890):** bex sent no `status` on the three types, an omission the conformance allowlist excused on both reads (w3/m302). It now sends the integer above for each recorded outcome on `list-events`, `retrieve-event` and MCP's `list_events` and `get_service_event` (`renderEndStatuses`, `lego/backend/internal/events/rest.go`; `TestTerminalEventStatusReadsAsRendersOnBothReads`). A deploy's outcome folds every failure status (`build_failed`, `pre_deploy_failed`, `update_failed` and the rest) into `failed` and `deactivated` into `succeeded` (`store.RenderDeployStatus`), so each reads Render's value for its outcome, rows recorded before this change included. GraphQL keeps its own string `status`. The reasons match bex's since w6/396 and w33/m751, and the rollout that exited 1 since [w37/058](../../.pm/w37/done/058.md), which stopped sending `earlyExit: true` beside its `nonZeroExit` ([below](#rollout-exits-read-live-on-render-w37058-2026-12-27)). Since [w37/057](../../.pm/w37/done/057.md), REST's two reads and MCP's three event tools send the pre-deploy ids as Render's: `pre_deploy_started`'s `deployCommandExecutionId` is a `dce-` id, its deploy's id re-kinded, and `pre_deploy_ended`'s `deployId` and `deployCommandExecutionId` are `""` (`TestPreDeployEventsNameTheirRunAsRendersOnBothReads`). Since [w37/059](../../.pm/w37/done/059.md), every event's `timestamp` reads the microsecond its row keeps in Render's form (`core.EventTimestamp`, `lego/backend/internal/core/pagination.go`) on REST's two reads, GraphQL's `serviceEvents` and `serviceEvent`, MCP's three event tools and the webhook that announces the event, rows recorded before then included, and a time recorded to the whole second reads none, as `…T05:06:08Z` above (`TestPGEventTimestampKeepsTheFraction`). A build's and a pre-deploy step's events were such times until [w37/069](../../.pm/w37/done/069.md): the operator now records those steps to the microsecond, but for a failed build's end, which Render's too reads to the whole second ([below](#build-and-pre-deploy-timestamps-read-live-on-render-w37069-2026-12-29)). The started events' `trigger` needed no change: Render's API-triggered deploys carry it too, as bex's always have ([below](#started-events-trigger-read-live-on-render-w37060-2026-12-27)).

### Rollout exits, read live on Render (w37/058, 2026-12-27)

**Captured** on 2026-12-27 from 07:54 to 07:56 UTC through Render's public API, with the API key of the same disposable Render test workspace. One disposable Free web service (Node, Oregon, `autoDeploy: no`, built with `yarn` from the public `render-examples/express-hello-world` repository) was created for the capture, deployed twice and deleted 1 minute 57 seconds after it was created. `GET /v1/services/<service>` then answered 404 `not found: service: <service>`. A Free service costs nothing, and nothing else in the workspace was changed.

| Deploy | Start command | Deploy status | `deploy_ended`'s `details.reason` |
| --- | --- | --- | --- |
| 1, the create's own | `exit 0` | `update_failed` | `{"failure": {"earlyExit": true, "evicted": false}}` |
| 2, `POST /v1/services/<service>/deploys` after the start command changed | a Node process that allocates 320 MB every 200 ms | `update_failed` | `{"failure": {"evicted": false, "oomKilled": {"memoryLimit": "512Mi"}}}` |

The service's events were read with `GET /v1/services/<service>/events?startTime=…&endTime=…&limit=100`, and each again with `GET /v1/events/<event>`: 8 events (`deploy_started`, `build_started`, `build_ended` and `deploy_ended` for each deploy), every retrieve answer equal to its list item's `event`. Both `deploy_ended` read `deployStatus: failed` and `status: 4`, and both `build_ended` `buildStatus: succeeded` with `reason: {}`.

- **`earlyExit` is a clean exit's alone.** The start command that exited 0 read `earlyExit: true` with no `nonZeroExit`, as w8-routine/383 had it from the schema. The one that exited 1 (w37/m890's capture, above) read `nonZeroExit: 1` with no `earlyExit`.
- **A release killed for memory names neither its status nor an early exit.** Its `failure` held `oomKilled` with the plan's limit (`512Mi` on Free) and `evicted: false`, and no `nonZeroExit: 137` or `earlyExit`.
- **The second deploy's started events carried `trigger`.** Both its `deploy_started` and `build_started` sent `trigger` with the six flags false and a `user` (`id` and `email`), unlike the five deploys w37/m890's capture triggered with the same `POST`, which sent none. A third read found it on every deploy ([below](#started-events-trigger-read-live-on-render-w37060-2026-12-27)). The create's deploy sent `firstBuild: true` and no `user`, as there.

**bex (w37/058):** bex's `update_failed` rollout sent `earlyExit: true` beside `nonZeroExit` for a start command that exited non-zero, and `earlyExit: true` beside `nonZeroExit: 137` and `oomKilled` for a release killed for memory. Each now reads as Render's: `earlyExit` only for a clean exit, `nonZeroExit` alone for a non-zero one, and `oomKilled` alone for a memory kill (`failureFromEnd`, `lego/backend/internal/events/service.go`), on REST's two reads, GraphQL's `serviceEvents` and `serviceEvent`, and MCP's `list_events` and `get_service_event` (`TestPreDeployEndedAndDeployEndedReasonsSurfaceParity`, `TestDeployAndBuildEndedCarryRendersReason`). The dashboard's event details name the exit for such a deploy when its deploy carries no failure sentence ("The instance's process exited with status 1 and was restarted."), where they read the early-exit sentence before. A pre-deploy command keeps its 137 beside `oomKilled` and never reads `earlyExit` (unverified on Render for a memory kill: a pre-deploy command needs a paid plan, and this capture spent nothing), and a build killed for memory keeps its 137 too (w33/m590, unverified).

### Started events' `trigger`, read live on Render (w37/060, 2026-12-27)

**Captured** on 2026-12-27 from 09:14 to 09:18 UTC through Render's public API, with the API key of the same disposable Render test workspace. One disposable Free web service (Node, Oregon, `autoDeploy: no`, built with `yarn` and started with `node app.js` from the public `render-examples/express-hello-world` repository) was created for the capture, deployed nine times and deleted 4 minutes 2 seconds after it was created. `GET /v1/services/<service>` then answered 404 `not found: service: <service>`. A Free service costs nothing, and nothing else in the workspace was changed. Deploys 4 to 6 repeat the failed start, the failed build and the cancel while building of w37/m890's capture, whose started events sent no `trigger`.

| Deploy | Started with | The deploy's `trigger` | Started events | Their `details.trigger` |
| --- | --- | --- | --- | --- |
| 1 | the create, `POST /v1/services` | `manual` | `deploy_started`, `build_started` | `firstBuild: true`, no `user` |
| 2 | `POST /v1/services/<service>/deploys` with `{}` | `api` | both | the six flags false, `user` |
| 3 | the same with `clearCache: clear` | `api` | both | `clearCache: true`, `user` |
| 4 | the same with `{}`, after a `PATCH` set the start command to `exit 1` (`update_failed`) | `api` | both | the six flags false, `user` |
| 5 | the same, after a `PATCH` set the build command to `exit 1` (`build_failed`) | `api` | both | the six flags false, `user` |
| 6 | the same, after a `PATCH` set the build command to `sleep 60 && yarn`, canceled while building | `api` | both | the six flags false, `user` |
| 7 | the same with `commitId` set to the branch's latest commit | `api` | both | the six flags false, `user` |
| 8 | the same with `deployMode: deploy_only` | `api` | `deploy_started` alone | the six flags false, `user` |
| 9 | `POST /v1/services/<service>/rollback` to deploy 2 | `rollback` | `deploy_started` alone | `rollback: true`, `rollbackTargetDeployId` deploy 2's id, `user` |

The six flags are `firstBuild`, `envUpdated`, `manual`, `deployedByRender`, `clearCache` and `rollback`, sent on every trigger. The events were read with `GET /v1/services/<service>/events?startTime=…&endTime=…&limit=100` after deploy 1, a second after deploy 2 ended and after deploy 9, and every listed event again with `GET /v1/events/<event>`: 32 events at the end, every retrieve answer equal to its list item's `event`, and each started event the same on every read.

- **Every deploy's started events carry `trigger`,** on both reads, whatever started the deploy and however it ended, as the pinned schema requires. None sent `newCommit` or `updatedProperty`, the deploys after a `PATCH` included. Deploy 2's carried it a second after the deploy ended, so a late write does not explain the five of w37/m890's capture. What kept it off those is not known: that service was Starter and ran a pre-deploy command, while this one and w37/058's were Free and ran none (a pre-deploy command needs a paid plan).
- **`user` names the API key's owner** as `id` and `email`, on every deploy but the create's.
- **A deploy that builds nothing has no `build_started`.** The `deploy_only` deploy and the rollback sent `deploy_started` and `deploy_ended` alone.
- **A `PUT /v1/services/<service>/env-vars/<key>` deployed nothing** in the 20 seconds after it, so `envUpdated` cannot be read through the API. A dashboard Manual Deploy, an auto-deploy on push, a deploy hook and a dashboard settings save were not read: each needs the dashboard or a connected repository.

**bex (w37/060):** `deployTrigger` (`lego/backend/internal/events/service.go`) gives every `deploy_started` and `build_started` a `trigger`: the six flags false and the caller as `user` for an API deploy, `clearCache: true` for one that cleared the cache, and `rollback: true` with `rollbackTargetDeployId` for a rollback, on REST's two reads and MCP (`renderTrigger`, `lego/backend/internal/events/rest.go`). That matches, so w37/060, filed to leave `trigger` off an API-triggered deploy's started events, was dropped. Two differences remained, filed as [w37/070](../../.pm/w37/done/070.md): bex's create deploy named its creator as `user` where Render's names none, and bex's deploy read `trigger: other` for a service's first deploy where Render's reads `manual`. Since w37/070 both match: the first deploy reads `manual` on REST's deploy reads and MCP (`renderTrigger`, `lego/backend/internal/deploys/rest.go`), and none of its events names an opener, as `user` or as bex's `triggeredByUser` (`deployOpener`, `lego/backend/internal/events/service.go`; `TestFirstDeployReadsManualAndNamesNoOne`). bex also sends its own `deployHook` flag beside the six (w4/104), which Render's events never carried.

### Build and pre-deploy timestamps, read live on Render (w37/069, 2026-12-29)

**Captured** on 2026-12-29 from 04:19 to 04:22 UTC through Render's public API, with the API key of the same disposable Render test workspace. One disposable Starter web service (Node, Oregon, `autoDeploy: no`, built with `yarn`, started with `node app.js` and given the pre-deploy command `echo predeploy-ok`, from the public `render-examples/express-hello-world` repository) was created for the capture, deployed six times and deleted 2 minutes 48 seconds after it was created. `GET /v1/services/<service>` then answered 404 `not found: service: <service>`. Billed by the second at Starter's $7 a month, it cost under one cent. Nothing else in the workspace was changed.

| Deploy | Started with | Deploy status |
| --- | --- | --- |
| 1 | the create, `POST /v1/services` | `live` |
| 2 | `POST /v1/services/<service>/deploys` with `{}` | `live` |
| 3 | the same, after a `PATCH` set the pre-deploy command to `exit 1` | `pre_deploy_failed` |
| 4 | the same, after a `PATCH` restored it and set the build command to `exit 1` | `build_failed` |
| 5 | the same, after a `PATCH` set the build command to `sleep 60 && yarn`, canceled 15 s into the build | `canceled` |
| 6 | the same, after a `PATCH` restored it and set the pre-deploy command to `sleep 60`, canceled 10 s into the step | `canceled` |

The events were read with `GET /v1/services/<service>/events?startTime=…&endTime=…&limit=100`, and every listed event again with `GET /v1/events/<event>`: 32 events, every retrieve answer equal to its list item's `event`.

| Type | Events | `timestamp` |
| --- | --- | --- |
| `build_started` | 6 | all to the microsecond (`…T04:19:57.718395Z`) |
| `build_ended` | 6: 4 `succeeded`, 1 `canceled`, 1 `failed` | the succeeded and the canceled to the microsecond (`…T04:20:07.5311Z`, `…T04:21:33.580029Z`); the failed to the whole second (`…T04:21:14Z`) |
| `pre_deploy_started` | 4 | all to the microsecond (`…T04:20:08.373257Z`) |
| `pre_deploy_ended` | 4: 2 `succeeded`, 1 `failed`, 1 `canceled` | all to the microsecond (`…T04:20:14.208403Z`, `…T04:21:04.841601Z`, `…T04:22:02.995484Z`) |
| `deploy_started`, `deploy_ended` | 6 each | all to the microsecond |

- **Only a failed build's end reads the whole second,** on both reads. It is the one whole-second form of the 32, as w37/m890's capture, which also ran one failed build, read one (`…T05:06:08Z`) without naming its type.
- **A fraction is trimmed of its trailing zeros,** as Go's RFC3339Nano trims it: `…T04:20:07.5311Z` is `.531100`.

**bex (w37/069):** the operator recorded a build's and a pre-deploy step's times to the whole second, so bex's `build_ended`, `pre_deploy_started` and `pre_deploy_ended` read `…Z` where Render's read the microsecond. It now records them to the microsecond (`stepTime`, `stepEnd`, `lego/operator/internal/controller/step_time.go`), and bex-api dates those events by them: a pre-deploy step's or initial deploy hook's start at the operator's launch of it, a release's dispatch at the pass that dispatched it, and a step's end and a succeeded build's push at the pass that read it as Kubernetes reported it, within `endReportLag` (2 s) of the second Kubernetes recorded, since the kubelet reports a container's end about a second late ([w37/m1147](../../.pm/w37/done/m1147/README.md)). An end first read later, after a manager restart, keeps Kubernetes' whole second, as every end did before (w6/m123), and a step never reads ending before it began. A failed build's end keeps its Job's whole second, as Render's reads. `build_started` already read its deploy's own start, to the microsecond. Rows recorded before this read as they were. REST's `list-events` and `retrieve-event`, GraphQL's `serviceEvents` and `serviceEvent` and MCP's `list_events` and `get_service_event` read each with its fraction (`TestPGBuildAndPreDeployEventsReadTheirFraction`; the operator's side in `TestASucceededBuildEndsAtThePassThatReadItsPush`, `TestAFailedBuildKeepsItsJobsWholeSecond` and `TestAPreDeployStepKeepsTheOperatorsMicrosecond`). The dashboard's canceled-deploy log bound keeps its one-second margin past a pre-deploy step's end (`EVENT_PRECISION_MS`), which an end read late and every older row still need.

### A disk restore is no failed instance (2026-12-26)

**Render (read 2026-12-26):**

- `server_failed` is "A service became unavailable, usually due to a runtime error" ([webhooks](https://render.com/docs/webhooks)), and an `Instance Failed` event "occurs when your service's application exits unexpectedly, or when Render restarts it after repeated health check failures" ([troubleshooting-deploys](https://render.com/docs/troubleshooting-deploys)). The stop and start of a restore the owner asked for are neither.
- The restore has its own event, `disk_snapshot_restored`, which the dashboard lists as "Disk restored from a snapshot". The [API reference](https://api-docs.render.com/reference/restore-snapshot) adds that a restore "might also trigger a service deploy", and [a 2021 report](https://web.archive.org/web/20210928070513/https://community.render.com/t/disk-snapshot-restore-doesnt-appear-to-work/2398) saw Render say "it was restoring, and then redeploying".
- An application that crashes on the restored disk is still an `Instance failed` with its exit status and an email: [a June 2025 community report](https://web.archive.org/web/20250620160546/https://community.render.com/t/critical-data-loss-after-restore-mount-disk-issue-on-n8n-service-exited-with-status-134/37622) shows one, "Exited with status 134".
- **Unread:** the live feed of a service while a restore runs (whether a deploy opens, and with which trigger), and what Render posts when a restore itself fails. Reading either takes a paid disk held for a day, until its first snapshot.

**bex:** a restore scales the service to zero, rewrites the disk and starts it again, with no deploy open. That start used to record `server_failed` ("The instance failed its health check"), its email and push, and a `server_available` a minute later. A restore that failed recorded nothing, although it leaves the service stopped. Now:

| While the service is down for a restore | Event |
| --- | --- |
| Stopping, restoring, starting again | none beyond `disk_snapshot_restored` |
| The container crash-loops or cannot start on the restored disk, or its machine is lost | `server_failed` or `server_hardware_failure`, as outside a restore |
| Not ready 15 minutes after the restore finished, or not stopped 15 minutes after it was asked for | `server_failed`, dated when that time ran out |
| The restore failed | `server_failed`, dated when it failed, with GraphQL `reasonCode` `disk_restore_failed` and `failureReason.unhealthy` "Restoring the disk from a snapshot failed, so the service is stopped" |
| Ready again after an event above | `server_available` |

The 15 minutes are the time Render and bex give a new instance to become healthy. The operator keeps `Ready=False` from the stop until an instance is ready, so once the service was back, the next lost readiness is an outage like any other (`diskRestoreDowntimeOf`, `lego/backend/internal/store/disk_restore_availability.go`). The reason text of a failed restore is bex's own, in the one free-text field Render's failure reason has.

### Node loss: `server_hardware_failure` (w5/m142, 2026-10-25)

An instance lost together with its node records Render's `server_hardware_failure` instead of `server_failed`. That covers a node that went NotReady or disappeared, or a pod the taint manager or pod GC disrupted for its node. The operator sets `Ready=False` with reason `NodeLost`, and the store maps that edge to the new fact; `server_available` still closes it. Drains (`EvictionByEvictionAPI`), preemption and kubelet terminations (node-pressure eviction, graceful shutdown) are not reported this way, and neither is a terminal pod left over from an earlier loss. A container crash or OOM on a healthy node stays `server_failed`. Push notifications file it under the `server_failed` category. By user decision this reverses w2/m70, which had listed the type as a provider-hardware anti-goal: it classifies an outage bex already records and is not a maintenance product.

**A node that comes back is not a hardware failure (w9-routine/m1192, 2026-12-20).** A node that only stopped reporting (Ready `Unknown`), with the instance's pod still bound to it and untouched, may still be running it. The operator reports that as `Ready=False` with reason `NodeUnreachable`, and the control plane holds it for the API server's `default-unreachable-toleration-seconds` (45 s), counted from when the instance went unready. If the node returns with the same pod within the hold, nothing is recorded and no email is sent: on 2026-12-11 a control-plane roll cut every worker kubelet off the API for up to about 35 s and recorded 36 `server_hardware_failure` facts, and 92 alert emails followed, for hardware that never failed. If the node is still away when the hold ends, or is deleted, or Kubernetes evicts the pod (`NodeLost` again), the fact is recorded at once and dated when the instance went down, so the first email comes at most 45 s later than before. A crash on a healthy node is not held. Render's API titles the event Server Hardware Failure and gives it no details (the pinned `render-public-api-1.json`); an instance that kept running lost no hardware. Every surface reads the store, so REST, GraphQL, MCP, webhooks, the dashboard's Events and the alert emails all show the same.

### Edge cache and pipeline minutes (w9-routine/m345)

Both features shipped before their events: edge caching in w5/m151 and pipeline minutes in w6/m308. The events now follow Render's names and details:

- `edge_cache_enabled` / `edge_cache_disabled`: an `apps.SetCacheProfile` audit row records whether the save turned caching on or off, as the operator runs it (`AppSpec.ServesEdgeCache`: a paid web service with a caching profile, on a configured port or, since w9-routine/087, its image's port) (`audit_events.edge_cache_enabled_to`, migration 0238), and the feed reads it as `auto_deploy_enabled` reads its boolean, discriminated in SQL before the page's limit. A save that keeps caching on (`origin-controlled` ⇄ `origin-controlled-all`) records no toggle: it stays in the workspace audit log and is no event, because Render has none for it. `edge_cache_purged` is `apps.PurgeCache`. `details.trigger` is Render's `{manual, user, system}`, `manual: true` with the caller as `user` for a caller's own save or purge.
- Plan changes (w9-routine/088): edge caching needs a paid plan (Render: "Edge caching is not available for free web services"), so a plan change to Free stops a saved profile's cache and a change back to a paid plan restarts it. The saved profile is kept either way. Such a change records, beside its `plan_changed`, one `apps.SetPlanEdgeCache` audit row with `edge_cache_enabled_to`, which reads as `edge_cache_disabled` or `edge_cache_enabled` with `trigger {manual: false, user: <the member who changed the plan>, system: true}`. The verb is the system marker, so no column was added, and the workspace audit log does not say the member saved a cache profile. A change between paid plans, or on a service with no caching profile, records no toggle. This is bex's recommendation under [ADR008 § Render parity first](../ADR008-vision.md#render-parity-first). **Unverified against Render:** whether Render's own downgrade records this event, or refuses the downgrade while caching is on. A plan saved through REST `PATCH /v1/services/{id}` or MCP `update_service` records its `plan_changed` row at the save and no toggle (w6/m609): the cache runs on the plan the instances run, so it moves only with the deploy that applies the saved plan, which records none.
- Blueprint plan changes (w9-routine/091): a Blueprint (`render.yaml`) sync or deploy (`POST /v1/blueprints/deploy`, MCP `deploy`) that changes an existing service's `plan:` records the same `apps.SetPlan` row through the same recorder, and beside it the `apps.SetPlanEdgeCache` toggle when the change crosses Free for a service with a caching profile. Both rows land in one transaction. A managed service's rows are recorded once its control-plane row takes the new plan, the source of truth a resync copies onto the App even if a later step of the apply fails, so a retry that then sees no change does not lose the event or record it twice; a store-less App's are recorded once its patch lands. The actor is the apply's own: the member who deployed, ran a manual sync or approved a planned one, and no user for an automatic sync of a push (its toggle reads `trigger {manual: false, system: true}` with no `user`), as the apply's deploy row records it. Render's `plan_changed` details (OpenAPI "Instance Type Changed") are only the required `from` and `to` strings, with no trigger, so a Blueprint-applied change keeps that shape. A service the Blueprint creates is no plan change and records neither row.
- Blueprint setting changes (w9-routine/092): the same apply records every other setting it changes on an existing service as that setting's own setter records it, with the same actor. A managed service's row-owned settings are recorded when their rows change: the plan, instance-count and source writes (`SetAppTier`, `SetAppReplicas`, `SetAppSource`, `SetAppBuildSource`) write a row only when it does not already hold the value, and say whether they did, so an apply retried after a failed patch records each change once, even before the projector has copied the rows onto the App (this also closes the same gap in w9-routine/091's plan change). The rest, and a store-less App's every setting, are recorded once the App's patch lands. A setting the apply leaves as it was records nothing, and a service the Blueprint creates records none of them, nor does the second pass that adds its references to siblings declared after it. The producers, by Blueprint field:

  | Blueprint field | Event (audit verb) | Recorded when |
  | --- | --- | --- |
  | `numInstances` | `instance_count_changed` (`apps.Scale`), Render's `from`/`to` | the instance-count row changes while autoscaling is off; a count stored under autoscaling records nothing, as a scale does (w4/m364, w4/m694) |
  | `scaling` (`numInstances` leaves autoscaling as it is, w4/m694) | `autoscaling_config_changed` (`apps.SetAutoscaling` / `apps.DeleteAutoscaling`) | the patch lands |
  | `disk` | `disk_created` (`apps.AddDisk`) or `disk_updated` (`apps.UpdateDisk`), with the disk's id and size(s) | the disk row changes; a managed service only, as the disk verbs are |
  | `repo`, `image`, `branch`, `registryCredential` | `source_changed` (`apps.SetSourceAndRegistryCredential`), plus the `branch_changed` fact when the service's own branch moves | the source row changes |
  | `buildSource` (attach, switch, or detach since `w4/m510`) | `artifact_source_changed` (`apps.LinkBuildSource`), Render's `fromBuildSourceId`/`toBuildSourceId` (absent side omitted) | the build-source link row changes |
  | `domains`, `domain` | `custom_domain_added` / `custom_domain_removed` (`apps.AddDomain` / `apps.DeleteDomain`), one per host, against the claims the apply read | the domain claims are replaced |
  | `maintenanceMode` | `maintenance_mode_enabled` / `maintenance_mode_uri_updated`, through `ConfigureMaintenanceMode` as before | its own patch lands |
  | `autoDeploy`, `autoDeployTrigger` | `auto_deploy_enabled` / `auto_deploy_disabled` (`apps.SetAutoDeploy`, reason `setting_change`) | the patch lands |
  | `rootDir`, `dockerfilePath`, `dockerContext`, `buildCommand` / `startCommand` / `dockerCommand`, `preDeployCommand`, `buildFilter`, `maxShutdownDelaySeconds`, `renderSubdomainPolicy`, `ipAllowList`, `staticPublishPath`, `routes`, `headers` | `root_directory_changed`, `dockerfile_path_changed`, `docker_context_changed`, `commands_changed`, `pre_deploy_command_changed`, `build_filter_changed`, `max_shutdown_delay_changed`, `subdomain_policy_changed`, `ip_allow_list_changed`, `publish_path_changed`, `routes_changed`, `headers_changed` | the patch lands |
  | the grouping (since w9-routine/093): the `projects:` environment the service is declared in, or the legacy `ungrouped:` list | `service_moved` (`environments.MoveService`), with the REST move's `projectFrom`/`projectTo`/`environmentFrom`/`environmentTo`; a side with no placement is omitted | the placement row changes (`SetAppEnvironment` writes only a placement the row does not hold, and returns the move it made); a service with no row, once its patch lands |

  A setting a source or build switch clears or replaces is that switch's and records no event of its own: a `buildSource` link takes over the root directory, build command, build filter and Dockerfile settings and sets the start command, and records one `artifact_source_changed` (since `w4/m510`, replacing `source_changed`), as `LinkBuildSource` does; a switch to a prebuilt image drops a built start command; a runtime change drops the Dockerfile settings the new build does not read (`SetRuntime` records no event). A `dockerContext` that only moves with a changed `rootDir` is no context change, as with `SetRootDir`. `fromGroup` links and seeded env vars record through their own verbs, and `plan` is w9-routine/091's. Not recorded: `healthCheckPath`, `schedule` and `runtime`, whose setters record no event either, a Blueprint-owned env var's value, which no env-var verb can write, and `initialDeployHook`, which has no setter. `TestEveryBlueprintFieldRecordsOrIsExcused` holds every Blueprint service field, and the grouping, to one of the two lists. A move into another environment or project, or out of every one, records one row per moved service, so an apply retried after a failed patch records it once; a re-apply that keeps the grouping, or changes only the environment's network isolation, records none. Since w9-routine/094 the plan lists a move as an update of `environment` (and `project`), and an isolation-only change as `networkIsolation`, which moves nothing, so a Blueprint whose syncs wait for approval offers a move-only change, and approving it records the move once, by the approver ([ADR049 D6](../ADR049-render-yaml-parity.md)).

- `pipeline_minutes_exhausted`: when the operator refuses a build with `BuildMinutesExhausted`, the reconciler that closes the deploy `build_failed` first records one fact for that deploy, dated when it first observes the refusal (the Build condition's own transition time is the App's first build failure, so it cannot date a later refusal). It sits beside the deploy's `deploy_started` and failed `deploy_ended` (reason `buildFailed`), in place of the `build_started`/`build_ended` pair a build that never started does not have. `details.buildId` is the deploy's `bld-` id (bex's build is its deploy's own, w6/m1167), and `details.trigger` that deploy's trigger. That `deploy_ended`'s `buildFailed.id` reads `Cause of failure could not be determined`, as no build ran to exit (w6/396).
- Render's list-events `type` filter enum has `pipeline_minutes_exhausted` but not the edge-cache trio, which only its event object and webhook enums name. bex lists all four in an unfiltered feed and by `evt-` id; REST's type gate refuses `?type=edge_cache_*` as Render's would, and GraphQL and MCP filter by them.

### Platform-initiated zero-downtime redeploys (`w4/m504`, 2026-11-19)

When drain-guard (`w1/m186`, `w1/m187`) hands a single-instance App off a node about to be replaced (CAPI Machine deletion) or consolidated (Cluster Autoscaler `ToBeDeletedByClusterAutoscaler` taint) by setting `drain-guard.bex.co/evacuated-from` on the Deployment pod template, the App reconciler records a typed transition on `App.status.platformRedeploy` (keyed by node and the Deployment generation that carried the annotation; ended when that generation's rollout completes with no old ReplicaSet pods, or when the old pod leaves the node after hold expiry). The control-plane reconciler writes idempotent `service_event_facts` rows (`zdr:<app>:<transition>:started|ended`), surfaced as Render's `zero_downtime_redeploy_started` (`details.trigger`: `node_replacement` or `node_consolidation` — bex's choice, since Render's trigger vocabulary is uncaptured; GraphQL `redeployTrigger`) and `zero_downtime_redeploy_ended` (empty `details`, as Render defines no fields) across REST, GraphQL, MCP, outbound webhooks, the Events tab and Metrics chart markers. Disk-attached (`Recreate`) services record neither, and Render sends no email notification for either.

### Build-source events (`w4/m510`, 2026-11-19)

- `artifact_source_changed`: every service build-source link change — attach (`toBuildSourceId` only), switch (`fromBuildSourceId` and `toBuildSourceId`), or detach (`fromBuildSourceId` only) via `PATCH /v1/services/{id}`, `POST /v1/build-sources` `serviceIds`, `SetSourceAndRegistryCredential` unlink, or Blueprint sync — writes one `apps.LinkBuildSource` audit row with `build_source_from`/`build_source_to` (migration 0306), surfaced as Render's `artifact_source_changed` on REST, GraphQL, MCP, webhooks and the dashboard, and never as `source_changed`. Pre-migration `apps.LinkBuildSource` rows with both columns NULL remain excluded from the service feed so their sibling `source_changed` rows are not duplicated. Repository, image, branch and credential changes on unlinked services keep `source_changed`.
- `artifact_fetch_failed`: when a deploy (or served release) of a build-source build fails to pull its image (`ImagePullBackOff` or `ImagePullFailed`), the control-plane reconciler and `TransitionDeploy` write one idempotent `service_event_facts` row (`deploy:<id>:artifact_fetch_failed` or `release:<app>:<gen>:artifact_fetch_failed:<ts>`) carrying Render's required `buildId` and `message`, surfaced across REST, GraphQL, MCP, webhooks and the dashboard. Image-backed services keep `image_pull_failed`. **Unverified against Render (`w10/blocked/002`):** bex emits `artifact_fetch_failed` in place of, not beside, `image_pull_failed` for a build-source deploy.

### Image pull failure causes (`w4/m669`, 2026-11-26)

Render's Image Pull Failed details require `imageURL` and `message` (`render-public-api-1.json`), and its [deploying-an-image](https://render.com/docs/deploying-an-image) page lists four causes, each with a remedy. bex's `image_pull_failed` fact keeps its deploy's cause as `message`, from the operator's Ready condition when the reconciler first sees the failure, or from the deploy's failure reason when `TransitionDeploy` closes it. Every surface answers it: REST `details.message`, GraphQL `message` and `messageTemplate`, MCP, the Image Pull Failed email and the Events row.

| Render cause | bex deploy reason | When |
| --- | --- | --- |
| Image not found (`404` error) | `image_not_found` | the metadata read or the kubelet's pull answered 404, `manifest unknown` or `not found` |
| Authentication error | `image_credential_refused` / `image_access_refused`, or `image_source_credential_refused` / `image_source_access_refused` for a service that runs its build source's image | a 401 or 403 with or without the registry credential (Docker Hub's "pull access denied … insufficient_scope" included, as its metadata read answers 401). A registry that asks for a password instead of a token, such as AWS ECR or a self-hosted one, counts the same (w9-routine/171) |
| Registry unavailable | `image_registry_unavailable` / `image_registry_unreachable` | the kubelet's pull met a 5xx or a network error; the metadata read failed for the whole 15-minute registry wait |
| Rate limited (`429` error) | `image_registry_rate_limited` | the kubelet's pull or the registry wait's last read answered 429 |

**A pull that fails on bex's own side (w27/014, 2026-12-25)** is none of the four. Render's docs name no such cause. Its public dashboard bundle (entry `index-D8BgFBVb.js`, read 2026-12-25) words a failure whose step is `INTERNAL` "because of an internal system error. Our team has been notified.", ends an interruption of its own host with "Please retry.", and leaves the troubleshooting docs off (`FailureReasonFragment`, `DeployContainer`). bex says "The image … could not be pulled because of an internal system error, not a problem with your code or settings.", then "The pull is retried" while the deploy is open (`image_pull_internal_retrying`) or "Deploy again to retry" once it failed (`image_pull_internal_failed`). It does not say that the team was notified: the two pull alerts (`NodeCannotPullImages`, `TenantRegistryImagePullFailing`) fire after 10 minutes, and neither covers every such pull. The codes cover:

- a node's pull that could not reach `bex-image-pull-proxy` (`proxyconnect`) or that the proxy had no tunnel for. No registry was asked, so none is named;
- the operator's metadata read, when the deploy's registry wait ends while that proxy stops the reads of the image's registry in either way, or while the cluster does not answer the read of the registry credential (w9-routine/178);
- any failed pull of a service's own build except one that is no longer stored, which still asks to deploy the commit again.

A prebuilt image whose compressed layers total more than 10 GB, Render's documented limit ("The Docker image's compressed size cannot exceed 10 GB"), fails at the metadata read as `image_pull_failed` with the cause `image_too_large`, naming the image and its compressed size, before any node pulls it (w4/734).

**An image the registry serves and bex cannot run (w9-routine/178, 2026-12-27)** fails at the same read, also as `image_pull_failed`. The cause is `image_platform_unsupported` for an image with no `linux/amd64` build, with the `docker build --platform` that builds one, and `image_unreadable` for a manifest, config or token answer that cannot be read, with what was wrong. Both name the image. Render's page requires that "the Docker image must be built for the `linux/amd64` platform" and gives the flag, but its four causes leave the case out and its wording of such a deploy is not public. Its create form's own sentence is in [new-service-wizard.md](new-service-wizard.md) (`unsupported_platform`). bex counts it as a failed pull because Render says that the event appears whenever it "fails to pull an image from your registry".

A kubelet message that names none of these causes (a back-off line from a kubelet older than 1.30, an unpacking error) answers one fixed sentence that names the image, "image pull failed: the image … could not be downloaded or unpacked; check that it can be pulled from its registry", and the kubelet's text stays in the operator's log. A pre-deploy step and a cron job's run answer the same causes and the same sentence. A one-off job answers the same causes in its own `reason`; its `job_run_ended` event has the reason code alone, on GraphQL ([ADR018](../ADR018/services-lifecycle.md)). A fact with no stored cause answers "The image could not be pulled". Render's own event wording is not public (`w10/blocked/002`); the doc's headings and remedies are the reference. Render's webhook payload carries only `data.id`, `serviceId` and `serviceName`, so a receiver reads the cause from `GET /v1/events/{id}`, as on Render.

### A running service's image that disappears (`w4/m671`, 2026-11-26)

Render "periodically checks image availability for active services. If an image is unavailable, Render can notify you even if your running services are unaffected" ([deploying-an-image](https://render.com/docs/deploying-an-image)). The operator checks the image a running web service, private service or background worker serves with one manifest `HEAD` every 6 hours and records the `ImageAvailable` condition (ADR004 § A running image service's image is checked). When it turns False (two not-found or refused answers in a row), bex-api writes one `image_pull_failed` fact with no deploy, keyed `availability:<app>:<transition>` so an outage is one event, with `imageURL` the reference checked and `message` the cause followed by `image_unavailable_serving`'s "Running instances are unaffected, but any action that pulls the image again, such as a restart or a scale-up, will fail until the image is reachable again". It reaches REST, by id, GraphQL, MCP, webhooks and the Events row like any `image_pull_failed`, and emails as its own `image_unavailable` stream. Render's interval and its exact event wording are not public; the interval and the two-answer rule are bex's.

### Still non-goals (honest, not faked)

No durable bex source exists for these, so they are omitted rather than invented: provider `maintenance_started`/`maintenance_ended` and every preview-environment/workflow event (rejected product anti-goals). The tenant-facing `maintenance_mode_*` toggle remains the one maintenance concept bex does record. (`artifact_source_changed` and `artifact_fetch_failed` moved to the Build-source events section above in `w4/m510` once Build Sources shipped in `w2/m254`; `initial_deploy_hook_started` and `initial_deploy_hook_ended` moved to Deploy-lifecycle events in `w33/m750` once `w33/m435` wired `App.status.initialDeployHook`.)

## Verification

- Real Postgres migration and composition: `TestPGStore` covers idempotent migration, transactional image-pull journaling, three-source keyset paging/filtering, tenant scope, and late-fact webhook cursors.
- Cross-surface contract: `TestEventSurfaceParity` projects an autoscaling fact through REST, GraphQL, and MCP and checks Render's REST `fromInstances`/`toInstances` spelling.
- Transition discrimination: store reconciler and operator tests cover baseline/no-op, failure/recovery, suspend/resume, and autoscaling start/end without manual-scale confusion.
- Git decisions: signed-push tests cover skip/build-filter facts, unrelated/auto-deploy-off negatives, and delivery retry idempotency without copying commit messages.
- Dashboard: explicit-window, cursor accumulation/deduplication, preceding-window, grouped filter, and Metrics range tests.
- One service's whole history: `TestAServicesHistoryIsListedOnce` runs create, suspend, resume, scale, an env-var write, a failed and a recovered deploy, an outage, autoscaling, a source and branch change and a repeated ignored push through bex-api's own wiring, on a real Postgres and OpenBao. It checks that each is listed once, in order, over exact cursor reconstruction, with REST/GraphQL agreement and a readable env value absent from every event.
- Live run: a script, since deleted (w36/046), passed the same sequence against the non-production CAPD cluster on 2026-07-18, with a 24-event feed.

## Disk events, and the dashboard catalog (2026-08-27, w6/m122)

Two corrections to the record above.

**`disk_*` is no longer a non-goal.** The 2026-07-18 capture listed it as omitted for want of persistent disks; bex has had them since [ADR082](../ADR082-persistent-disks.md) and emits four types from the `apps.AddDisk` / `apps.UpdateDisk` / `apps.DeleteDisk` / `apps.RestoreDiskSnapshot` audit verbs. That line has been removed.

**Wire vocabulary closed (w8-routine/m34, 2026-09-08).** bex now spells the family as Render does: `disk_created` / `disk_updated` / `disk_deleted`, with a snapshot restore spelled `disk_snapshot_restored` since w2/064 (2026-11-03; Render added the type in 2026-10, and bex's earlier extension name `disk_restored` is now refused by the enum like any unknown type). The restore's audit row records the disk's `dsk-` id (`audit_events.disk_id`, migration 0186), so details carry Render's `diskId` and `triggeredByUser`; restores recorded earlier carry no `diskId`. `GET /v1/services/{id}/events?type=disk_created` and `?type=disk_deleted` return 200 and push the matching audit-verb filters; the legacy bex spellings `disk_attached` / `disk_detached` are refused 400 by the pinned enum (same as every other bex-named type). Historical audit rows need no rewrite — types are projected from the verb at read time. Live webhook subscription filters carrying the old spellings are rewritten by migration 0106, and Create/Update still accept the aliases and store the canonical names. Outbound webhooks now advertise and deliver the Render disk types (`disk_snapshot_restored` too since w2/064) (removed from the m70 anti-goal ledger once ADR082 reopened persistent disks).

**The API was never the defect; the dashboard was.** w6/m122 found the Events tab rendering `events ∩ dashboard catalog`, so five emitted types (`custom_domain_verified` and the four `disk_*`) were invisible and — the filter's option list coming from that same catalog — unselectable. The three API surfaces were correct throughout, and `TestServiceEventSurfaceCarriesDiskAndBexNamedTypes` pins that down by probe: REST, GraphQL and MCP all carry `custom_domain_verified` and the disk family for the same fixture. **No ADR018 row is warranted for the tab fix** — making it fail-open restores Render's behaviour (Render's Events page shows the types its API emits) rather than introducing a divergence.

One standing property is worth stating because the probe made it concrete: `?type=` is validated against Render's pinned 39-value enum before the handler runs, so **every bex-named type is refused 400 on that parameter** — `env_vars_changed`, `custom_domain_added`, `custom_domain_verified` alike. That is the pinned contract working as designed, not a regression, and it is why the dashboard filters client-side over the unfiltered feed rather than pushing its type selection into the query.

## Project/environment reassignment (2026-08-28, w6/m134)

A successful service move between projects or environments (`projects.SetServices` / `environments.SetServices`) previously left durable workspace audit rows but **no service-scoped event** — live-reproduced 2026-08-27 (`.pm/w6/done/054.md`): `environments.SetServices` appeared in the workspace audit log while the service feed stayed byte-identical.

**Render evidence limit:** Render's pinned 39-value events enum (`render-public-api-1.json` `eventTypeParam`), its 65-value webhook enum, and the 2026-08-17 authenticated dashboard capture ([fixture](fixtures/render-webhook-vocabulary-2026-11-02.json)) name **no** project/environment membership event, and a fresh live Render move was not available to this change — so the wire spelling is a bex extension, not a mirrored name.

bex adds **`service_moved`** (deliberately not `service_environment_changed`, which despite its name is the env-var/config-rollout fact):

| Property | Contract |
| --- | --- |
| Source | Fixed audit verbs `projects.MoveService` / `environments.MoveService`, recorded only after the membership transaction succeeds — one row per service whose placement pair actually changed (the store returns the in-transaction before/after diff), so no-op and failed replacements record none. Since w9-routine/093 a Blueprint sync, approval or deploy that moves an existing service records `environments.MoveService` too, with the same details and the apply's actor (the member, the approver, or none for an automatic sync) |
| Details | `projectFrom`/`projectTo`/`environmentFrom`/`environmentTo` — public `prj-`/`env-` ids in typed audit columns (migration 0101); an absent placement side is omitted, covering assign, move, and unassign; never a Kubernetes name |
| Surfaces | REST/GraphQL/MCP via the shared view; webhook-subscribable (`service_moved`, thin payload, hydrate via `GET /v1/events/{id}`); dashboard Configuration group with per-dimension from→to detail lines (en + zh) |
| `?type=` param | Refused 400 like every bex-named type (the pinned-enum rule above) |

bex also names **`env_group_linked`** and **`env_group_unlinked`**, its own types for a change to a service's linked environment groups:

| Property | Contract |
| --- | --- |
| Source | Audit verbs `envgroups.LinkService` / `envgroups.UnlinkService`, one row per service whose groups changed: the Link and Unlink controls, a group created with `serviceIds`, a Blueprint `fromGroup`, and a group deleted while linked (w4/563) |
| Details | `envGroupId` / `envGroupName`: the group's `evg-` id and its name at the time, in typed audit columns (migration 0230); rows recorded before carry neither |
| Surfaces | REST/GraphQL/MCP via the shared view; the dashboard titles the row "Environment group <name> linked/unlinked" (en + zh) |

bex's own **`display_name_changed`** and **`custom_domain_added`** / **`custom_domain_removed`** / **`custom_domain_verified`** name what changed (w4/m337):

| Property | Contract |
| --- | --- |
| Source | Audit verbs `apps.SetDisplayName` (a rename in Settings, the API or MCP; a create under a free-form name and a Blueprint's first label record none) and `apps.AddDomain` / `apps.DeleteDomain` / `apps.VerifyDomain`, one row per host: deleting an apex also records the `www.` sibling it takes with it |
| Details | `display_name_changed`: REST `from` / `to`, GraphQL `displayNameFrom` / `displayNameTo`, the label on each side, or the service's own name on a side with no label; a label change that shows the same name records nothing. `custom_domain_*`: REST and GraphQL `domain`, the canonical hostname. In typed audit columns (migration 0232); rows recorded before carry neither |
| Surfaces | REST/GraphQL/MCP via the shared view; the dashboard adds "Name <old> → <new>" to a rename and titles a domain row "Custom domain <host> added/removed/verified" (en + zh) |

The enclosing `environments.SetServices`/`projects.SetServices` fan-out verbs remain excused non-events — their per-member `AuthorizeApp` rows are isolation-label plumbing, not placement facts.

The official API specification is explicitly unversioned, so this comparison records the capture date and should be refreshed when Render changes its enum.

## Immutable service ownership (2026-09-21, w4/m129)

Service lists, by-id reads, and the webhook projection now use the audit row's existing `service_event_index.app_id` association. Deleting an app removes that association; retaining the raw workspace audit row does not lend its history to a replacement service with the same name. Managed writes target the fetched `srv-` id, preventing delayed writes from resolving a replacement by name. Legacy tenant-id-prefixed, tenant-name-prefixed, and bare names are resolved at insertion only, and only when the live app already existed at the event timestamp. A migration removes impossible pre-creation historical associations without deleting raw audit evidence or guessing owners for unindexed rows. New typed writes remove the default-workspace shared-name ambiguity; historical name-only rows retain their recorded associations.

Idle-timeout and display-name re-saves emit no change event when the effective stored value is unchanged. Validation failures, failed persistence, and refused hook rotations likewise emit no successful change event; denied authorization attempts remain in the audit log.

The one-hour API default remains deliberate and is now documented on the GraphQL field. Events continues to request its explicit 30-day window and earlier pages. [Render's list endpoint](https://api-docs.render.com/reference/list-events) still documents the one-hour default (checked 2026-09-21); [its webhook contract](https://render.com/docs/webhooks) identifies the corresponding service by its unique id. Payload fields and event vocabulary are unchanged. The name-reuse and no-op corrections implement bex's truthful-event contract; authenticated Render behavior for these edge cases was not probed. Local Postgres and adapter tests cover ownership and transport parity; the production delete/recreate walk remains a separate deployment verification.
