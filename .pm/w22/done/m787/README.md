# w22 · m787 — An Update Service behind a queued deploy answers at once, and the queued deploy still runs the settings it was requested with

**Worker:** worker22 **Goal:** a REST `PATCH /v1/services/{id}`, an MCP `update_service` or a dashboard Update Source that holds settings for the next deploy answers within a second or two behind a queued deploy, as Render's Update Service does (200 in 0.98 s in its own Terraform recording). Today each held setting waits up to 15 s in the request for the operator to adopt the deploy ahead, so two settings answer 503 after 28 s and leave the service half changed. The queued deploy must still run the settings it was requested with, which is what the wait was added to protect (w6/163, #230). **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The operator runs a stamped release that a later save waits behind with the spec recorded for it, instead of holding it — **DONE** | 2h | — |
| [t002](done/t002.md) | bex-api records the queued release's spec with every held save and stops waiting for its adoption — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | On a dev stack: `TestWebServiceResource_RuntimeUpdate` passes all four steps, the hand reproduction answers at once, and the checklist, ADR018 and ADR004 say so — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, about 6h20m**.

## Definition of done

1. **One fast answer.** Behind a deploy queued in the latest-pending slot (a build in progress, then `POST …/deploys`), and behind a stamped deploy the operator has not adopted yet, a `PATCH /v1/services/{id}` with a new `repo` and `serviceDetails.runtime` answers 200 within 2 s. So does MCP `update_service` with the same two settings, and the dashboard's GraphQL Update Source save. There is no 503, both settings are saved in one App write, and no patch is left half applied.
2. **The queued deploy keeps its settings.** That queued deploy builds and runs the repo and runtime it was requested with, reaches live, and the save stays pending until the next deploy, which applies it. Nothing leaves a deploy `created` or queued for good behind a pending save.
3. **No hold waits in the request.** `rollout.AwaitAdoptionBeforeHold` and `HoldAheadUnadopted` are gone. A held save answers at once even when the operator never adopts the deploy ahead. A save on a suspended service, a save with nothing ahead of it, and a save under the Override policy behave as they do today.
4. **Tested.** A backend test holds a two-setting patch behind an unadopted queued deploy to Render's answer: one response, both settings saved, no 503, no half-applied patch. An operator envtest runs a queued release behind a later held save on its own settings, then applies the save at the next deploy. Each test fails with its half of the fix reverted (recorded in t006).
5. **Seen on a dev stack** (t003). `TF_VERIFY_RUN='^TestWebServiceResource_RuntimeUpdate$' scripts/terraform-provider-verify.sh webservice` passes all four steps. The hand reproduction from w22/037 (repo alone, runtime alone, both together) answers 200 in under 2 s each.
6. **Documented.** The checklist's class 13 and its webservice row say it is fixed. ADR018's Terraform row no longer names w22/037 as open. ADR004's w6/163 paragraph describes the recorded spec instead of the wait.

## What triage found (2026-12-05, `/loopx w22`, at `6ad70960fa`)

The note's premise holds at `origin/main` `6ad70960fa`:

- `apps.Service.ApplyServicePatch` (`lego/backend/internal/apps/settings.go:770`) saves every row only (`rollout.WithSaveOnly`) and runs the rows one after another on a `rollout.Stage`. A row that holds a change for the next deploy waits in `rollout.AwaitAdoptionBeforeHold` (`lego/backend/internal/rollout/adoption.go:163`). It gets there through `Tracker.awaitAdoption` (`rollout.go:118`) when `Snapshot.Stamp` set `pends`, or through `markSourcePending` (`apps/service.go:5867`) for a source change. The wait is up to `DefaultAdoptionWait` (15 s, `adoption.go:130`). Two held rows outlast `core.RequestBudget` (28 s, `core/http.go:312`).
- **Waiting is the wrong tool.** A release waiting in the latest-pending slot behind a build in progress is adopted only once that build ends (`prepareAppReleaseDecision`, `lego/operator/internal/controller/release_identity.go:659-668`). Any build longer than 15 s runs the wait out, and the save then writes through anyway. From then on, the operator never adopts the queued release: its stamp is below the pending save (`sourceUpdatePending`, `release_identity.go:881`), so the settle branch (`:625-645`) holds it. That is the w6/163 failure the wait was added to prevent (by the code; Run K did not read the queued deploy's end state). A shorter or once-per-patch wait cannot meet the definition of done. The operator has to learn the queued release's spec before the save replaces it in the App.
- **Where that spec lives today.** The latest-pending slot is implicit: the operator renders the newer release from `app.Spec` when it adopts it (`release_identity.go:646-658`). It records a release's spec only at adoption (`recordAdoptedRelease`, `release_config_snapshot.go:458`, key `adoptedSpec`). A release in flight, and the current release while a save waits for a deploy, already build and run from that recorded spec (`heldReleaseView` / `pendingReleaseView`, `release_view.go:77`, `:96`; w8-routine/m121, w8-routine/m135). The new work is getting a spec recorded for a release before it is adopted.
- **The same wait sits on other hold paths.** These are a save-only environment write, an Update Source save (`SetSourceAndRegistryCredential` → `markSourcePending`), build-source links (`build_sources.go:760`, `:1241`), a repository-identity hold (`repo_identity.go:135`) and a Blueprint source change (`persistBlueprintIntent`, `apps/deploy.go:4990`, `:5001`). Each waits the same 15 s behind a queued deploy. The fix covers all of them.

## Proposed design (t001 and t002 confirm or replace it, and say which in the item)

- **A record on the App.** A new annotation in `lego/types/v1alpha1` (for example `app.bex.co/requested-release-spec`) holds JSON `{"generation": G, "spec": <AppSpec>}`: the spec the release stamped at `G` was requested with. The first save held behind that release before the operator adopted it writes the annotation, in the same App write as the pending-source marker. The recorded spec is the App's spec just before the save's own change (`Snapshot.spec`, or `markSourcePending`'s `a.Spec`).
- **When bex-api records.** It records when the App carries `AnnotationReleaseGeneration` above `status.releaseGeneration` and there is no record for that generation yet. A record for an older stamp is replaced: the newer rolling write deployed every saved setting. Recording needs no deploy-history read and never waits. A stale status read can only make it record a release that turns out to be adopted already, and the operator ignores that record.
- **What the operator does.** In `prepareAppReleaseDecision`'s `sourceUpdatePending` branch, once no release is in flight, a stamp `G` above `status.releaseGeneration` that has a record for `G` is adopted from the view `releaseView(app.Spec, record.spec)`. That view gives the fingerprints, `ReleaseSettingsFingerprint` and `ReleaseGeneration = G`, and the pass runs on `withViewedRelease`, so `recordAdoptedRelease` stores the record's spec as `G`'s adopted spec. From then on, the existing pinned path (w8-routine/m121) and pending-view path (w8-routine/m135) carry the release and keep the save waiting. While a release is still in flight, the same branch sets `status.pendingReleaseGeneration = G`. Otherwise the settle pass, which writes status only, would schedule no adoption (`owedReleaseRequeue`, `app_controller.go:4034`). A stamp with no record, such as an App written before this change, keeps today's hold.
- **Alternative considered.** The operator could record the latest-pending slot's spec when it coalesces a release (in that release's record), and bex-api would then wait only until `status.pendingReleaseGeneration >= G`, one reconcile. That keeps a wait in the request, and it needs a backfill for releases coalesced before the change. Take it only if the annotation is a problem, for example the API server's 256 KiB cap on all of an object's annotations. An `AppSpec` is a few KiB, and secrets live in Secrets, not the spec.

## Render parity (t004, 2026-12-05)

Measured on dev-10 behind a deploy queued in the latest-pending slot (t003 has the setup):

| Surface | Answer | Time | Afterwards |
| --- | --- | --- | --- |
| REST `PATCH /v1/services/{id}` (Render's Update Service) | 200, the service | repo 0.27 s, runtime 0.17 s, both 0.35 s; Terraform step 3 (repo and runtime) 0.53 s | saved, not deployed: `undeployedChanges: true`, reason `saved`; the queued deploy runs its own settings and goes live; the next deploy runs the save |
| MCP `update_service` | 200, tool result | 0.09 s and 0.36 s (two settings each; it takes no `runtime`) | the same pending state |
| GraphQL `setRepo` / `setImage` with `deploy: true` (the dashboard's Update Source) | 200, the view with `latestDeployId` | 0.23 s | it saves and deploys: its deploy replaces the queued one (closed `canceled`) and goes live after the deploy in flight, as Render's Wait has the most recently triggered deploy run; nothing stays pending |
| Dashboard `server` query in the window | `undeployedChanges: true`, `saved` | — | `undeployedChangesApplying` read `true` until t004 fixed it (the queued deploy does not carry the save); rechecked `false` with the fix |

Render answers the provider's step 3 `PATCH` 200 in 0.98 s and documents a queued trigger as `202 Queued` (its pinned OpenAPI), as bex answers. Render's recording (2024) started every deploy at once, so it shows no deploy queued behind a save and no evidence on which settings such a deploy runs; bex runs the ones it was requested with (w6/163), and nothing is filed. Drift filed: none open. Found on the dev stack and filed: [w22/045](../045.md), [w22/046](../../046.md).

## Coordination

- **w34-routine/416** (open) is the environment write's rollback on an expired request context. Its "Defect 2" is `PatchLocked` running a rolling write's wait again on each retry (`AwaitAdoption`, w8-routine/390). This milestone removes only the hold wait (`AwaitAdoptionBeforeHold`). The rolling-write wait and w34-routine/416 stay as they are, so say in w34-routine/416 which of its paths this milestone removed.
- **w8-routine/390** (`AwaitAdoption` for rolling writes, the dashboard's Settings saves and Blueprint syncs) is unchanged. Behind a build in progress, `DeployAheadUnadopted` does not wait (the executing row is adopted), so those writes already answer at once.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/037](../037.md) (found by w22/m605 t001, Run K, 2026-11-24, checklist class 13) on 2026-12-05 by `/loopx w22`.
- **Goal linkage:** Render parity is the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). Render's Terraform provider is graded in [the checklist](../../../../docs/terraform-compatibility-checklist.md#failure-classes), and class 13 is the only bex-side failure Run K found. ADR018's Terraform row stays ◐ until w22/037 and w22/038 close.
- **Expected outcome:** Terraform, the Render CLI, MCP agents and scripts that change a service and deploy it in quick succession get Render's immediate 200. They no longer get a 503 that leaves the service half changed, and the queued deploy still runs and goes live.
- **Why now:** the provider's own `TestWebServiceResource_RuntimeUpdate` passed in Run H and has failed since w6/163 and #230 (2026-11-23). Any client that deploys and then saves settings inside one build's length meets it, on production as on a dev stack.
- **Render parity task:** included (t004). The behavior is served on REST (`PATCH /v1/services/{id}`), MCP (`update_service`) and GraphQL (the dashboard's Update Source save), all through `apps.Service`.
