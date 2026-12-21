# w41 · m2 — A Build Source builds a chosen commit over REST and MCP, and a build of a commit behind the branch head turns auto-deploy off on the services it deploys, as on Render

**Worker:** worker41 **Goal:** Render's `commitId` on `trigger-build-source-build` (its OpenAPI after 2026-12-14; Render SDK python 1.16.0 `trigger_build_source_build(commit_id=…)` and typescript 1.17.0) works on bex's REST, MCP and GraphQL with both of Render's rules: the scope must be `none` or `custom`, and a commit behind the branch head turns auto-deploy off on each service that receives the build. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | REST and MCP take `commitId`, and every surface refuses it unless the deploy scope is `none` or `custom` | 1h | w41/m1/t001 |
| [t002](t002.md) | A commit behind the branch head turns auto-deploy off on each service its build deploys | 1h30m | t001 |
| [t003](t003.md) | The dashboard's Build a specific commit flow matches Render's on auto-deploy | 1h | t002 |
| [t004](t004.md) | Walk it with Render's SDKs, and update ADR097 and ADR018 | 45m | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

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
  - **bex** (`lego/backend/internal/deploys/build_sources.go` at `a86545a736`): `BuildRequest.CommitID` says "Render's REST body has no commit, so only GraphQL sets it"; `TriggerBuild` says "A commit build leaves the source's auto-build alone: Render turns auto-deploy off only for a service's Deploy a specific commit"; the REST body struct in `registerBuildSourceRoutes` has only `clearCache` and `deploy`, and the MCP tool's arguments have no commit. [w2/m862](../../w2/done/m862/README.md) recorded "REST and MCP keep Render's shapes, which carry no commit for a Build Source build"; Render's contract has since moved.
  - **Verified by the platform owner (2026-12-21, at `a86545a736`):** a probe test (deleted afterwards) sent a `commitId` body through `newRenderRequestValidator`: 400 `request body contains unknown field "commitId"`. So Render's SDK call fails on bex today. Without the validator's strict decoding the handler dropped the field and built the branch head (201), so t001 must carry the field to `TriggerBuild`, never drop it.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR097](../../../docs/ADR097-build-sources.md) (Build Sources); [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md), Build Sources row.
- **Expected outcome:** a team that rebuilds an earlier commit from Render's SDK, CLI or API gets that commit on bex, and its services stop auto-deploying over it, as on Render.
- **Why now:** bex pins Render's Python SDK at 1.16.0 (`d5213aa2b8`), whose `trigger_build_source_build(commit_id=…)` answers 400 on bex, and the drift job names the field. The auto-deploy rule reverses a choice w2/m862 recorded, so leaving it means a silent difference.
- **Decision state:** none open; Render documents both rules. The dashboard copy follows Render's bundle (t003).
- **Render parity task included** (t005): REST, GraphQL, MCP and the dashboard change.
- **Depends on** [w41/m1/t001](../done/m1/done/t001.md) (the pin that carries `commitId`).
