# w41 · m2 — A Build Source builds a chosen commit over REST and MCP, and a build of a commit behind the branch head turns auto-deploy off on the services it deploys, as on Render

**Worker:** worker41 **Goal:** Render's `commitId` on `trigger-build-source-build` (its OpenAPI after 2026-12-14; Render SDK python 1.16.0 `trigger_build_source_build(commit_id=…)` and typescript 1.17.0) works on bex's REST, MCP and GraphQL with both of Render's rules: the scope must be `none` or `custom`, and a commit behind the branch head turns auto-deploy off on each service that receives the build. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | REST and MCP take `commitId`, and every surface refuses it unless the deploy scope is `none` or `custom` — **DONE** | 1h | w41/m1/t001 |
| [t002](done/t002.md) | A commit behind the branch head turns auto-deploy off on each service its build deploys — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The dashboard's Build a specific commit flow matches Render's on auto-deploy — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Walk it with Render's SDKs, and update ADR097 and ADR018 — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~6h10m**.

## Definition of done

1. REST `POST /v1/build-sources/{id}/builds` with `{"commitId": "<sha>", "deploy": {"serviceScope": "custom", "serviceIds": […]}}` builds that commit (the build and each deploy carry its full SHA) and deploys only the listed services; with `none` it builds and deploys nothing. MCP `trigger_build_source_build` takes the same `commitId`.
2. With the scope omitted or `autodeploy_only`, a `commitId` is refused with 400 on REST, GraphQL `triggerBuild` and MCP `trigger_build_source_build` alike, before anything is written.
3. A build of a commit that is not the branch head turns auto-deploy off on each service it deploys, recorded as `auto_deploy_disabled` with `{reason: manual_deploy, fromTrigger}` on the REST, GraphQL and MCP event reads and by webhook. A build of the head changes no service's auto-deploy, and the build source's own auto-build is unchanged.
4. The dashboard's Build a specific commit flow shows what Render's shows about auto-deploy (its bundle, read in t003), and the chosen services' Settings read auto-deploy off once the build starts.
5. On a dev stack, Render's Python SDK 1.16.0 `trigger_build_source_build(commit_id=…)` and the TypeScript SDK 1.17.0 equivalent run unmodified against bex and get the answers above.
6. ADR097 and ADR018's Build Sources row record it; `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-21), item 2, filed by `/pmx them all to w41`.
  - **Render** (live OpenAPI, read 2026-12-21, `trigger-build-source-build`): `commitId`, "The SHA (or Git ref) of a specific commit in the build source's repository to build. Defaults to the latest commit on the build source's branch. Requires `deploy.serviceScope` to be `none` or `custom`. If `commitId` is not the current `HEAD` of the build source's branch, autodeploy is turned off for each service that receives a deploy from this build." Render SDK release notes (2026-12-16): python 1.16.0 "`trigger_build_source_build` accepts `commit_id` to build a specific commit"; typescript 1.17.0 "Generated types include `commitId` when triggering a build-source build".
  - **bex** (`lego/backend/internal/deploys/build_sources.go` at `a86545a736`): `BuildRequest.CommitID` says "Render's REST body has no commit, so only GraphQL sets it"; `TriggerBuild` says "A commit build leaves the source's auto-build alone: Render turns auto-deploy off only for a service's Deploy a specific commit"; the REST body struct in `registerBuildSourceRoutes` has only `clearCache` and `deploy`, and the MCP tool's arguments have no commit. [w2/m862](../../../w2/done/m862/README.md) recorded "REST and MCP keep Render's shapes, which carry no commit for a Build Source build"; Render's contract has since moved.
  - **Verified by the platform owner (2026-12-21, at `a86545a736`):** a probe test (deleted afterwards) sent a `commitId` body through `newRenderRequestValidator`: 400 `request body contains unknown field "commitId"`. So Render's SDK call fails on bex today. Without the validator's strict decoding the handler dropped the field and built the branch head (201), so t001 must carry the field to `TriggerBuild`, never drop it.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR097](../../../../docs/ADR097-build-sources.md) (Build Sources); [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md), Build Sources row.
- **Expected outcome:** a team that rebuilds an earlier commit from Render's SDK, CLI or API gets that commit on bex, and its services stop auto-deploying over it, as on Render.
- **Why now:** bex pins Render's Python SDK at 1.16.0 (`d5213aa2b8`), whose `trigger_build_source_build(commit_id=…)` answers 400 on bex, and the drift job names the field. The auto-deploy rule reverses a choice w2/m862 recorded, so leaving it means a silent difference.
- **Decision state:** none open; Render documents both rules. The dashboard copy follows Render's bundle (t003).
- **Render parity task included** (t005): REST, GraphQL, MCP and the dashboard change.
- **Depends on** [w41/m1/t001](../m1/done/t001.md) (the pin that carries `commitId`).

## Outcome (2026-12-21)

- **t001.** REST's body and MCP's `trigger_build_source_build` carry `commitId` to `TriggerBuild` (`lego/backend/internal/deploys/build_sources.go`). After the scope is parsed and before the billing gate or any write, a `commitId` with `deploy` omitted or `autodeploy_only` is refused 400 "commitId requires deploy.serviceScope to be none or custom" on REST, GraphQL and MCP. `TestTriggerBuildTakesACommitOnEverySurface` and `TestTriggerBuildRefusesACommitWithoutNoneOrCustomOnEverySurface` cover all three surfaces. `TestRenderConformanceBuildSources` runs REST through the request validator: `none` builds (201), the other two scopes are refused with no build written. The `declaredFieldAllowlist` entry is gone.
- **t002.** Once a commit build has planned its deploys, `buildForTargets` compares the commit's full SHA with the branch head's (`buildsBranchHead`; a build that waits resolves its ref then). When they differ it turns auto-deploy off on every target, queued ones included, under each service's trigger lock (`disableAutoDeployForCommitBuild`), and records `apps.SetAutoDeploy` with `{enabled: false, trigger, reason: manual_deploy}`. A service already off records nothing. Skipped services, the source's auto-build, a head build and a `none` build are left alone. A switch-off that cannot be written fails the trigger and cancels the build. Without a readable repository, only a `commitId` naming the branch is the head. `TestPGBuildSourceCommitBuildTurnsAutoDeployOffOnEveryEventRead` (Postgres) reads the `auto_deploy_disabled` `{reason: manual_deploy, fromTrigger: commit}` on REST `GET /v1/services/{id}/events`, GraphQL `serviceEvents` and MCP `list_events`. The webhook worker maps the same row (`webhooks/worker.go`, `autoDeployVerb`). Mutation checks: removing the scope rule, the switch-off or the REST/MCP pass-through fails the tests.
- **t003.** Render's dashboard bundle (`index-CYsHuhmY.js`, read 2026-12-21, no sign-in) has no auto-deploy wording in Build a specific commit (`Yse`, "Render builds commit … once, then deploys it to each service you select."), so bex's dialog adds none. Render's service page shows "**Auto-Deploy** has been disabled to prevent accidental deploys. This service was deployed with a specific commit." for `autoDeployDisabledReason: manual_deploy` (`I1e`), which bex's header banner already shows (w4/m992). After a commit build starts, bex's dialog reads each chosen service's auto-deploy again (`ServiceAutoDeploy`, network-only), so their Settings and banner show it without a reload. A test on a real Apollo cache checks this.
- **t004.** w41 has no `dev-N` (`scripts/dev-env.sh` takes 1-10), so the walk ran against bex-api's composed server over Postgres: the same handler chain, request validator and stores, served on a local port by a temporary test harness that was not committed. The fixture had a git Build Source on `main` (head `aa44953`, older `5cbf2d3`) with `picked-api` and `head-api` linked, both auto-deploy on. Render's Python SDK `render-sdk==1.16.0`, unmodified, called `trigger_build_source_build` with `TriggerBuildSourceBuildBody(commit_id=…, deploy=BuildDeployInput(…))`:
  1. `5cbf2d3`, `custom [picked-api]`: 201, `buildRun.commitId` `5cbf2d39423f…`, deploys `[picked-api]`, and the planned deploy carries the full SHA.
  2. `5cbf2d3`, `autodeploy_only`: 400 `commitId requires deploy.serviceScope to be none or custom`.
  3. `5cbf2d3`, `deploy` omitted: the same 400.
  4. `aa44953` (the head), `custom [head-api]`: 201, deploys `[head-api]`. It waits behind build 1 (Wait), so the 201 has no `commitId` yet.
  5. The older full SHA, `none`: 201, no deploys.

  Afterwards `retrieve_service` read `picked-api` `autoDeploy: no` and `head-api` `yes`. `picked-api`'s REST events held one `auto_deploy_disabled` `{fromTrigger: commit, reason: manual_deploy}`, `head-api` none, and the source's auto-build stayed on. Render's TypeScript SDK `@renderinc/sdk@1.17.0` has no build-source call: its generated schema has no `/build-sources` path and carries `commitId` only on the `buildRun` it reads back, and its `createApiClient` is not exported. Its "equivalent" has nothing to send, and nothing ran. ADR097 § A chosen commit on REST and MCP and ADR018's Build Sources row record this, and the old "REST and MCP carry no commit" wording is gone.
- **t005.** REST, GraphQL and MCP share `TriggerBuild`, so `commitId`, the scope refusal (the same 400 text on all three) and the switch-off cannot diverge. The bex CLI has no build-source build command. Render's error text for the scope refusal is not observed: bex's 400 names Render's documented rule. The parity walk of the dialog found a gap that predates this milestone: bex's dashboard does not read `queuedServices`, so a queued deploy reads as one that didn't start, where Render counts it as started and toasts "Queued … behind a deploy in progress". Filed as [w41/003](../../blocked/003.md).
- **t006.** `/simplify`: the patch-and-record of an auto-deploy switch-off is now one helper (`patchAutoDeployOff`), shared by a waiting specific-commit deploy and a commit build.
- **t007.** Tests listed under t001–t003. `go test` for `internal/deploys`, `internal/core` and `internal/api` (with Postgres) passes, and so do `yarn lint` and the dashboard tests.

