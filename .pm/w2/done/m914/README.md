# w2 · m914 — Link several services to a build source in one call, as Render's `POST /build-sources/{buildSourceId}/services`

**Worker:** worker2 **Goal:** Render's `link-services-to-build-source` answers on bex: each service links on its own, the batch refuses as a whole past 150 linked services or with an invalid `deploy`, the services that deploy share one build (or reuse an up-to-date one), and every service gets Render's per-service status. The dashboard's Link services modal uses that one call. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A core `LinkServices` verb: one outcome per requested service, on the existing link path — **DONE** | 60m | — |
| [t002](done/t002.md) | The batch refuses as a whole past 150 linked services or with an invalid `deploy` — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Deploy scope, one shared build, reuse of an up-to-date build, and Render's four statuses — **DONE** | 75m | t002 |
| [t004](done/t004.md) | REST route and GraphQL `linkServicesToBuildSource`; drop the omission — **DONE** | 45m | t003, w2/m910/t001 |
| [t005](done/t005.md) | The dashboard's Link services modal sends the one call instead of its client fan-out — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~5h55m**.

## Definition of done

1. On `dev-2`, `POST /v1/build-sources/<bds-id>/services` with `serviceIds` [A with auto-deploy on, B with auto-deploy off, C suspended with auto-deploy on, A again, D in another workspace] and no `deploy` answers 200 with four entries in request order:
   - A is `linked` with a `deployId`.
   - B is `linked` with no deploy.
   - C is `linked_deploy_not_started` with `deploySkippedReason` and `error`.
   - D is `not_linked` with `error`.
   - Exactly one build ran for A's deploy, or none if the source already had an up-to-date build, which A then deploys.
2. The same call against a source with 149 linked services and two new IDs links nothing and answers 400. `deploy: {"serviceScope": "custom"}` with no `serviceIds`, or with an ID outside `serviceIds`, links nothing and answers 400.
3. `deploy: {"serviceScope": "none"}` links all and deploys none. With `custom`, only the listed services deploy, regardless of their auto-deploy setting. A caller without deploy permission on a listed service is refused before anything links.
4. The dashboard's Link services modal sends one request and shows the same per-service results it shows today; `linkable-services.ts` no longer fans out per service.
5. The operation ID is out of `renderOperationOmissions`; `go test ./...` in `lego/backend` and `yarn lint && yarn test` in `dashboard/` pass.

## Outcome (2026-12-10)

Render's `link-services-to-build-source` is served on REST and GraphQL by one verb, `deploys.LinkServices` (ADR097 § Linking several services in one call), and the Link services modal sends it once.

**Definition of done, item by item:**

1. **Holds on dev-2** (two disposable workspaces, a git Docker build source on `bex-co/bex`'s `examples/hello-go`). `[A auto-deploy on, B off, C suspended with auto-deploy on, A again, D in the other workspace]` answered 200 with four entries in request order: A `linked` with a `deployId`, B `linked`, C `linked_deploy_not_started` with `deploySkippedReason: suspended` and an error, and D `not_linked` with an error. The call opened exactly one build, and A's deploy waited for it and shipped it. A later call against a source whose build was of the branch head opened no build and deployed that build (3 builds before and after).
2. **Holds.** On dev-2, `custom` with no `serviceIds`, `custom` with an id outside `serviceIds`, and an unknown scope each answered 400, and the service stayed unlinked. The 149 + 2 ceiling is proven by `TestCheckBuildSourceLinksCountsTheBatch` and `TestLinkServicesRefusesTheWholeBatchBeforeLinking`, not by creating 149 services on dev-2.
3. **Holds.** On dev-2, `none` linked two services and deployed neither. `custom: [G]` over `[G, B]` deployed G (auto-deploy off) and not B. The refusal for a caller without deploy permission is proven by `TestLinkServicesRefusesTheWholeBatchBeforeLinking`, since dev-2 runs authorization fail-open.
4. **Holds.** The modal sends one request (`build-source-services-tab.test.tsx`), and `linkable-services.ts` has no fan-out.
5. **Holds.** The operation is out of `renderOperationOmissions`. `go test ./...` in `lego/backend`, `make lint`, and `yarn lint` and `yarn test` in `dashboard/` pass.

**Found on the walk:** a link that lands while the source's first build is still running opens a second build of the same commit, and the waiting service deploys from both. Filed as `w2/107`. Render's own modal still links one service per request; the user sees the same outcome (t006).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-09, item 5), filed by `/pmx them all to w2`. Evidence: Render's live OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, re-fetched 2026-12-09: sha256 `909eb0a01beb…`, 275 operations) against bex's round-10 pin (`lego/backend/internal/api/openapi/render-public-api-1.json`, sha256 `8965bb50…`, 267 operations), and `bash scripts/render-schema-drift.sh` run on `origin/main@b1ad143f65` the same evening. Render's `link-services-to-build-source`:
  - "Each service links on its own: a service that fails to link doesn't stop the others … Nothing links when the build source would pass 150 linked services, or when `deploy` is invalid … The services that deploy share one build. If the build source has an up-to-date build, they deploy it instead of starting a new one."
  - `services` is "One entry per requested service, in request order. A repeated ID has one entry", and `status` is one of `linked`, `linked_deploy_queued`, `linked_deploy_not_started` and `not_linked`.
  - `deploy` is the same schema object as trigger-build's (a `$ref` to it), and `deploySkippedReason` is trigger-build's `skippedServices[].reason`.
- **Board state:**
  - [w2/m910](../m910/README.md) t001 pins the operation as an omission owned here.
  - [w36/m838](../../../w36/done/m838/README.md) built the 150 cap: `MaxBuildSourceLinkedServices` (`lego/backend/internal/apps/build_sources.go:184`), with `checkBuildSourceLinkedServicesCap` (`:1342`) on both link paths (`:1561`, `service.go:2850`). It also built the dashboard's Link services modal, which links one service at a time from the browser: `runBatchLinkServices`, `dashboard/src/features/build-sources/lib/linkable-services.ts:442`, links one auto-deploying service first and then fans out six at a time.
  - Trigger-build already parses and resolves the same `deploy` object: `parseBuildDeployScope` and `resolveBuildDeployTargets`, `lego/backend/internal/deploys/build_sources.go:156,334`.
  - [w2/m862](../m862/README.md) deploys a chosen build to picked services.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR006, one Core and three adapters; [ADR097](../../../../docs/ADR097-build-sources.md) (Build Sources); the ADR018 [Services lifecycle](../../../../docs/ADR018/services-lifecycle.md) row "Build Sources".
- **Expected outcome:** a script or Render client links many services to a build source in one call and gets one shared build. The dashboard's modal stops reimplementing that logic in the browser.
- **Why now:** Render published the operation on 2026-12-09. bex already has every part (the cap, the scope parser, the build fan-out), so this milestone composes them instead of adding a fourth client-side path.
- **Decision state:**
  - The modal switching to the one call is this proposal's recommendation under ADR006: one Core verb rather than a browser-side reimplementation, with the same results shown. It is not a user decision, and the parity task confirms Render's own modal behaves the same.
  - Whether `linked_deploy_queued` applies is decided by how bex queues a deploy behind one in progress. t003 maps bex's queue to it.
- **Render parity task:** included (t006). REST, GraphQL and the dashboard change. bex's MCP has no build-source tool, and the parity task confirms Render's MCP has none either.
