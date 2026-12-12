# w4 · m991 — A `deploy_only` deploy goes live on the last successful build without building, and a deploy hook answers on Render's `/deploy/srv-…?key=` URL

**Worker:** worker4 **Goal:** `deployMode: deploy_only` redeploys the service's last successful build with no build step for Git-backed, static and Build-Source-linked services on REST, GraphQL and MCP, as Render's create-deploy contract says, and a deploy hook works at Render's URL shape **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Choose the build a `deploy_only` deploy runs — **DONE** | 30m | — |
| [t002](done/t002.md) | Backend: `deploy_only` redeploys the chosen build for Git-backed, static and Build-Source-linked services — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A `deploy_only` deploy waits and cancels under the workspace's overlap policy like a selected release — **DONE** | 45m | t002 |
| [t004](done/t004.md) | REST, GraphQL and MCP agree on `deploy_only`, and the ledger says so — **DONE** | 45m | t002 |
| [t005](done/t005.md) | A deploy hook answers on Render's `/deploy/{serviceId}?key=` URL — **DONE** | 45m | — |
| [t006](done/t006.md) | Walk both on dev-4 — **DONE** | 30m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 15m | t008, t009 |

10 tasks, 365m (6h05m).

## Definition of done

- A Git-backed service's `POST /v1/services/{id}/deploys {"deployMode":"deploy_only"}` answers `201`, and the deploy goes live on the last successful build with no build step; GraphQL `triggerDeploy` (and MCP when given `deployMode`) do the same. A static site and a Build-Source-linked service behave the same way, and a service with no stored successful build is refused with `400`.
- Under Wait, `deploy_only` behind a deploy in flight answers `202` and runs afterwards.
- `GET /deploy/<srv-id>?key=<key>` deploys, another service's key answers `404`, every surface shows that URL, and `/v1/deploy-hooks?key=` still works.
- ADR018's "Trigger a deploy" and "Secret deploy hook" rows carry no unsigned divergence for either, and every point above has a test.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 1 (deploys and rollbacks, as Render's [deploys](https://render.com/docs/deploys), [rollbacks](https://render.com/docs/rollbacks) and [deploy-hooks](https://render.com/docs/deploy-hooks) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle (entry `index-srwP8GAU.js`, chunks `index-C1TLYQNg.js`, `DeployDetailsHeader-DeGwstbD.js`, `CancelReasonText-DEKCFOK-.js`, `ExternalImageSHA-4QQEhsef.js`, fetched signed out 2026-12-10) show; three read-only research agents, each claim re-checked by hand at `origin/main` `6c5f840845` and every citation below re-checked at `ce86b8fc05` before filing; deduplicated with `scripts/pm-search.py`), filed by `/pm` to w4 on the user's request.
  - Render: the pinned `DeployMode` reads "`deploy_only`: Deploy the last successful build without rebuilding (minimizes downtime)"; the deploy-hooks page gives `https://api.render.com/deploy/srv-…?key=…`.
  - bex: `service.go:991-993` refuses `deploy_only` for Build-Source-linked services and `:1003-1009` for repo-backed ones; `TestTriggerDeployOnlyRejectsRepoBacked` and `TestRESTTriggerDeployOnlyRejectsRepoBacked` pin the refusal; the hook is served only at `/v1/deploy-hooks` (`server.go:2067-2068`). ADR018 calls the first "deliberately" not exposed and the second "Deliberate drift", neither with a sign-off.
  - Not duplicated: w34-routine/545 (open) validates the `deployMode` enum only; w8-routine/377 (done) refused the build-field mixes; w2/m30 (done) introduced the refusal.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first): a divergence stands only with the user's sign-off in [ADR018 § deploys](../../../docs/ADR018/deploys.md), and both of these have none. Terraform, the Render CLI and agents that send `deploy_only` get a `400` from bex today.
- **Expected outcome:** A Render user's `deploy_only` call and pasted hook URL work on bex unchanged, and a redeploy of the last build skips the build and its pipeline minutes.
- **Why now:** The reason w2/m30 gave for refusing (`the public trigger … does not expose cached-artifact deployment`) no longer holds: Restart, Rollback and "Save and deploy" already release a stored build without building, so this is mostly routing. Both rows are unsigned divergences the rules say to close.
- **Render parity task:** included, because this milestone changes REST, GraphQL, MCP and dashboard (hook URL) behavior.

## Outcome (2026-12-11)

- **t001, the rule:** `deploy_only` on a repository-built service (static sites included) deploys the newest deploy that went live whose artifact is still stored (the registry holds its image, or a static site retained its publication), skipping pruned builds; with none it is refused `400` and opens nothing. A build-source-linked service builds nothing, so its `deploy_only` is the deploy it already makes. Recorded in the ADR018 "Trigger a deploy" row. The pinned OpenAPI `DeployMode` text is the whole contract; Render's MCP `trigger_deploy` takes no `deployMode`.
- **t002-t004:** `lego/backend/internal/deploys/deploy_only.go` selects the build through `openSelectedRelease` (the path Restart and Rollback take), so no build job, checkout or pipeline minute is spent; the row is recorded as the asking trigger (`api`, `manual`, `deploy_hook`) with the build's commit. It waits behind a deploy in flight under Wait (REST `202`, the deferred worker selects the build again) and replaces it under Override (the shared release-row overlap rule). REST, GraphQL and MCP share the verb, so one test table drives all three.
- **t005:** `GET`/`POST /deploy/{serviceId}?key=` serves the hook through the same handler; every surface hands out that URL (`deployHookURL` takes the service id); another service's key and an unknown service answer `404`, a missing key `401`; `/v1/deploy-hooks?key=` keeps working.
- **t006, walk:** dev-4 could not run a build (`dev-env.sh 4 status`: no default StorageClass, dashboard and hydra down), so the walk is the Go suites, which drive the real handlers and release writes against a fake store and cluster client: `deploy_only_test.go` (live release selection, 400 without a build, pruned build skipped, static publication, wait and 202, REST 201, REST/GraphQL/MCP agreement) and `deployhook_test.go` / `api/server_test.go` (the new URL through the composed mux with no OAuth, the legacy URL, another service's key). No live check was run against a real build.
- **t007, parity:** compared with the pinned `DeployMode` text, the create-deploy mixes rule and the deploy-hooks page (`https://api.render.com/deploy/srv-…?key=…`); the ADR018 "Trigger a deploy" and "Secret deploy hook" rows no longer carry an unsigned divergence. Remaining difference, not a divergence: bex's MCP tool accepts `deployMode`, which Render's does not (an extension, as before).
- **t008:** reviewed the diff for reuse: the two refusals were removed, one new verb reuses `openSelectedRelease`, `RollbackEligible`, `BuildStored`, `staticReleaseSelection` and `deferDeploy`; nothing further to fold.
- **t009:** the tests above fail when the change is reverted (the refusals return `400` for every repository-built case).

