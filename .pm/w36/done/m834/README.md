# w36 · m834 — Build-source deploy security, operator `Wait` overlap policy, deferred `serviceScope`, and historical build/deploy provenance

**Worker:** worker36 **Goal:** Close four production-reproduced runtime and data-integrity defects on build-source builds and linked-service deploys: block arbitrary OCI `imageUrl` execution and invalid trigger params on linked services, restore Render's `Wait` overlap policy and cancel-survivor preservation in the operator, preserve `deploy.serviceScope` across deferred builds, and render historical build/deploy records from immutable row provenance rather than mutable current `Spec`. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                             | est   | depends_on             |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ---------------------- |
| t001 | Fail closed on `imageUrl`, `commitId`, and `deployMode: "deploy_only"` for build-source-linked services and harden operator `verifiedLinkedImage` — **DONE** | 1h    | —                      |
| t002 | Include `spec.BuildSource != nil` releases in operator `pinnableRelease`/`survivorInFlight` and `deploys.Service.cancelSurvivor` — **DONE**       | 1h    | t001                   |
| t003 | Persist and propagate `build_deploy_scope` in `PGStore.CreateDeferredDeploy`, `DeferredRequest`, and `promoteDeferredDeploy` — **DONE**           | 45m   | —                      |
| t004 | Classify historical build-source builds and service deploys from immutable deploy-row provenance instead of current `Spec` — **DONE**             | 1h15m | —                      |
| t005 | Clear stale `AnnotationGitHubRepoID` and `<app>-clone` Secrets and reconcile `spec.PortMode` on build-source link transitions — **DONE**          | 45m   | t001                   |
| t006 | Render parity — **DONE**                                                                                                                          | 25m   | t002, t003, t004, t005 |
| t007 | Simplify — **DONE**                                                                                                                               | 20m   | t006                   |
| t008 | Test coverage — **DONE**                                                                                                                          | 35m   | t006, t007             |
| t009 | Closeout — **DONE**                                                                                                                               | 15m   | t008                   |

## Definition of done

- Calling REST `POST /v1/services/{id}/deploys`, GraphQL `triggerDeploy`, MCP `trigger_deploy`, or the deploy hook `?imgURL=…` with `imageUrl`, `commitId`, or `deployMode: "deploy_only"` on a build-source-linked service returns `400 bad_request`, `sameImageRepository("", requested)` fails closed, and the operator rejects any `spec.releaseConfig.image` outside the linked build source or the App's own copied digest (while `Rollback` and `Restart` continue to work).
- An overlapping rolling write against an in-flight build-source-linked deploy queues under Render's `Wait` policy instead of canceling the active deploy, records `adoptedSpec` at adoption, and canceling a queued deploy preserves the in-flight survivor.
- Concurrent `triggerBuild` calls with `deploy.serviceScope` `"none"`, `"custom"`, and `"autodeploy_only"` that hit `CreateDeferredDeploy` preserve `build_deploy_scope` after promotion: `"none"` triggers zero deploys, and `"custom"` / `"autodeploy_only"` promote only their planned `awaiting_build` rows without stranding them.
- Switching a build source or service between `image` and `git` (or changing `git.runtime` / `git.repoUrl`) leaves historical image builds as `image`, historical Git builds as `buildRun` with their original `runtime` and `commitUrl`, and historical image deploys/events with their `image.{ref,sha}` intact (while Git rollbacks reusing internal built images still omit `image`).
- Linking a repo-backed service to a build source clears stale `AnnotationGitHubRepoID` and `<app>-clone` Secret and reconciles `spec.PortMode`.
- `go test ./internal/store/... ./internal/deploys/... ./internal/apps/... ./internal/events/...` (`lego/backend/`) and `make test lint` (`lego/operator/`) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs [`w34-routine/070`](../../../w34-routine/done/070.md), [`296`](../../../w34-routine/done/296.md), [`323`](../../../w34-routine/done/323.md), [`507`](../../../w34-routine/done/507.md) and the build-source slices of [`w34-routine/373`](../../../w33/done/025.md), [`489`](../../../w34-routine/done/489.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`), [ADR097](../../../../docs/ADR097-build-sources.md), and tenant execution security.
- **Expected outcome:** Linked services can no longer execute arbitrary untrusted OCI images via deploy triggers/hooks, honor Render's `Wait` overlap policy and cancel survivors, honor `deploy.serviceScope` under concurrent build triggers, and preserve accurate historical build/deploy provenance across source switches.
- **Why now:** `w34-routine/070` is a live blocker-severity arbitrary-image execution bypass on `main`, and `296`/`507`/`323` were all reproduced live on production in `bex-canary`.
- **Open recommendation (not user sign-off):** For `t004`, Render's pinned OpenAPI description for `GET /build-sources/{id}/builds/{buildId}` says `buildRun` is *"Present when the build source is currently build-based"* and `image` is *"Present when the build source is currently image-based"*, while live Render history behavior across `image ↔ git` transitions is uncaptured. Under `ADR008 § Render parity first`, `t004` recommends preserving immutable row provenance (never fabricating a nonexistent `buildRun` for an image build, never mutating a historical Git build's `runtime`/`commitUrl` on later edits, and never stripping `image.{ref,sha}` from a live/historical image deploy after a service switches to Git); revisit if a future live Render capture demonstrates otherwise.
- **Render parity task:** Included (`t006`) because this milestone changes REST, GraphQL, MCP, deploy-hook, and operator customer-facing behavior.
