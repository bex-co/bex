# w35 · m1087 — `deployMode: deploy_only` redeploys the last successful build on any service, as Render's API does

**Worker:** worker35 **Goal:** a `deploy_only` trigger on REST, GraphQL and MCP ships the build a service already serves, without a rebuild, on every service type that builds, as Render's create-deploy contract says **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Release the served build for `deploy_only` on Git-backed services, queued triggers included — **DONE** | 75m | — |
| [t002](done/t002.md) | `deploy_only` on build-source-linked services and static sites — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Say so on MCP and GraphQL, and amend the ledger — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t005, t006 |

## Definition of done

- REST `POST /v1/services/{id}/deploys`, GraphQL `triggerDeploy` and MCP `trigger_deploy` with `deployMode: "deploy_only"` on a Git-backed web service open a deploy that runs the live deploy's image digest, start no build Job and record no pipeline minutes.
- The same holds for a build-source-linked service (its served build) and a static site (its last published build).
- `deploy_only` with `commitId`, `imageUrl` or `clearCache: clear` still answers 400 on every surface; a service with no successful build answers 400 that says so and opens no deploy.
- `docs/ADR018/deploys.md` no longer records the repo-backed refusal.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of the pinned OpenAPI, render-mcp-server `11c519d`, render-oss/cli `87602d9`, terraform-provider-render `49d7c48` and render-oss/sdk `ede1be76`, re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); bex-api is Render-API-compatible ([ADR006](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** Render SDK, REST and agent callers redeploy a service without a rebuild instead of getting a 400.
- **Why now:** the highest-impact deploy gap found: a documented mode is refused while the ledger marks the row ✅ with no sign-off, and the release path already exists (an environment group's DEPLOY_ONLY link), so this is wiring, not a new mechanism.
- **Related:** w34-routine/545 (open) adds enum validation of `deployMode` to the same `validateTrigger` and keeps `deploy_only` valid, so the two do not conflict; whichever lands second rebases.
- **Open decisions:** accepting `deploy_only` on static sites, and answering 400 when there is no successful build, are this milestone's recommendations, not user decisions; Render's live answers are unmeasured.
- **Render parity task:** included, because REST, GraphQL and MCP behavior changes.

## Evidence

- Render: pinned `lego/backend/internal/api/openapi/render-public-api-1.json` `components.schemas.DeployMode`: "`deploy_only`: Deploy the last successful build without rebuilding (minimizes downtime)" and "`deploy_only` cannot be combined with `commitId`, `imageUrl`, or `clearCache`, as those are build related fields"; the live spec fetched 2026-12-10 is identical for the deploy operations.
- bex: `lego/backend/internal/deploys/service.go:978-980` (build-source refusal), `:990-996` (repo-backed refusal), `:730-736` (doc comment).

## Outcome (2026-12-14)

Core `deploy_only` routing (`deployStoredBuild`, removing the repo-backed and build-source-linked refusals, and initial tests/ADR018 update) had already landed via `w4/m991` (`3dbcfc590b`, 2026-12-11) from the same 2026-12-10 deploys audit. Triage against `w35/m1087`'s tasks and DoD found and fixed the remaining defects, stale docs/schema text, unchecked parity surface and coverage gaps:

- **t001 — Current saved settings & queued promotion:** `openSelectedRelease` now activates staged env-group links (`rollout.PrepareGroupRefsForRelease`) and save-only env/secret-file projections (`rollout.ActivatePendingProjectionReferences`) when `applySavedSettings` is set by `deployStoredBuild` on non-static Git services (web, private, worker, cron), while leaving them untouched on static sites, Rollback and Restart, and holding them until promotion when deferred. Verified queued `deploy_only` ships the newly live build if an in-flight deploy succeeds while it waits.
- **t002 — No-build static provenance & linked services:** Replaced `store.WithDeployRuntime` in `deployStoredBuild` with `store.WithDeploySkipsBuild`, so `PGStore` leaves `repo`/`branch`/`runtime` empty on no-build static `deploy_only` rows (immediate and deferred) and `reconciler.go` / `Cancel` / `cancelSurvivor` recognize `store.StaticRestoreRelease` so no-build static restores emit no phantom `build_started`/`build_ended` events. Retained `w4/m991`'s settled rule for build-source-linked services (shipping the source's current build without starting a build-source build; `409` when unbuilt; `400` on `buildId` + `deployMode`).
- **t003 — GraphQL, MCP & docs:** Added the `deployMode` argument `Description` on GraphQL `triggerDeploy` (`lego/backend/internal/deploys/graphql.go`), updated MCP `trigger_deploy` tool and `deployMode` schema descriptions (`lego/backend/internal/deploys/mcp.go`), updated stale comments/docs in `service.go`, `input_validation_test.go`, `dashboard/src/features/services/hooks/use-trigger-deploy.ts`, `docs/ADR004-app-deployment.md`, `docs/ADR097-build-sources.md` and `docs/ADR018/deploys.md`.
- **t004 — Render parity:** Verified REST `POST /v1/services/{id}/deploys`, GraphQL `triggerDeploy` and MCP `trigger_deploy` against the pinned OpenAPI and `render-oss/sdk` (`python/render/public_api/models/create_deploy_body.py`, `deploy_mode.py`, `deploy.py`, `api/deploys/create_deploy.py`): `201` returns Render's `Deploy` (with `image` omitted on Git-backed services), `202` returns an empty body when queued, `clearCache: do_not_clear` (SDK default) is accepted alongside `deploy_only`, forbidden mixes (`commitId`, `imageUrl`, `clearCache: clear`, `buildId`) answer `400` on every surface, and `ManualDeployButton` adds no item Render's Manual Deploy menu lacks. No drift found.
- **t005 — Simplify:** Unified the repeated deploy-source/runtime computation in `lego/backend/internal/store/store.go` into `deploySourceAndRuntime` and cleaned test variable shadowing.
- **t006 — Test coverage:** Added tests covering saved runtime projections/group links (immediate, deferred, static control, rollback control), queued `deploy_only` shipping a newly live build, all Git service types (web/private/worker/cron), built and no-build static sites (including Postgres provenance and zero `build_started`/`build_ended` reconciler facts), zero pipeline minutes for static publish/restore Jobs, build-source-linked carrier isolation, REST 201/202 contract shape, GraphQL/MCP descriptions, and all forbidden mixes across REST/GraphQL/MCP.
