# w4 · m991 — A `deploy_only` deploy goes live on the last successful build without building, and a deploy hook answers on Render's `/deploy/srv-…?key=` URL

**Worker:** worker4 **Goal:** `deployMode: deploy_only` redeploys the service's last successful build with no build step for Git-backed, static and Build-Source-linked services on REST, GraphQL and MCP, as Render's create-deploy contract says, and a deploy hook works at Render's URL shape **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Choose the build a `deploy_only` deploy runs | 30m | — |
| [t002](t002.md) | Backend: `deploy_only` redeploys the chosen build for Git-backed, static and Build-Source-linked services | 1h30m | t001 |
| [t003](t003.md) | A `deploy_only` deploy waits and cancels under the workspace's overlap policy like a selected release | 45m | t002 |
| [t004](t004.md) | REST, GraphQL and MCP agree on `deploy_only`, and the ledger says so | 45m | t002 |
| [t005](done/t005.md) | A deploy hook answers on Render's `/deploy/{serviceId}?key=` URL — **DONE** | 45m | — |
| [t006](t006.md) | Walk both on dev-4 | 30m | t003, t004, t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 15m | t008, t009 |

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
