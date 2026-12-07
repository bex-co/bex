# w1 · m762 — A deploy a person canceled says who, as Render's "Canceled by you" does

**Worker:** worker1 **Goal:** a canceled deploy's page says who canceled it, as Render's does: "Canceled by you" to the person who canceled it, "Canceled by \<avatar> \<email>" to everyone else who may read members, and "… via API" when an API key did it. bex-api records the canceler on the deploy row and serves it under Render's names, `canceledBy` and `canceledWithApiKey`, on GraphQL `Deploy` and on the `deploy_ended` event's reason. **Status:** done (2026-12-04: shipped in `7d1f10fac8` and `0d8a55fd19`, walked on production at pin `ff009a4e12d5`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Store: a person's cancel records who canceled the deploy, and whether with an API key — **DONE** | 1h | — |
| [t002](done/t002.md) | GraphQL: `Deploy.canceledBy` and `Deploy.canceledWithApiKey`, resolved by w1/m756's trigger-user path — **DONE** | 1h | t001 |
| [t003](done/t003.md) | GraphQL: the `deploy_ended` event's reason gains Render's `canceledBy` and `canceledWithApiKey` — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Dashboard: the Notices' cancel entry says who canceled the deploy, with their avatar, in eight locales — **DONE** | 1h15m | t002 |
| [t005](done/t005.md) | Verify in a real browser: locally, then on production in `bex-canary` — **DONE** | 1h15m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h10m**.

## Definition of done

1. Every cancel a caller asks for through `deploys.Cancel` (REST `POST …/deploys/{id}/cancel`, GraphQL `cancelDeploy`, MCP), whichever of its three paths closes the row (a deferred deploy, one waiting on its build, one with a release), records the caller's subject and whether the caller is an API key, in the same write that closes the row. A cancel nobody asked for (a supersede, a suspend, the platform's own) records no canceler. The columns come from a new migration; no old one is edited.
2. GraphQL `deploy` and `deploys` answer `canceledBy { id email avatarDownload { url } }` and `canceledWithApiKey` for a deploy a person canceled, and `canceledBy: null` otherwise, resolved through w1/m756's path (`lego/backend/internal/deploys/trigger_user.go`): one lookup per page for trigger and canceler together, a former member still named by email, an API key's client never named, and `null` for a scoped key without View workspace members. The `deploy_ended` event's GraphQL `details.reason` answers the same two fields. REST and MCP are unchanged, as Render's public API has neither.
3. Backend tests prove the email never reaches a caller who cannot read members: a scoped key with the deploys permissions only reads `canceledBy: null` on `deploy`, `deploys`, the cancel mutation's answer and the event's reason; a key that also has View workspace members, and a key with All, read the person.
4. A canceled deploy's Notices read "Canceled by you" to its canceler, "Canceled by \<avatar> \<email>" to another member, and add "via API" when `canceledWithApiKey`, in all eight locales; a canceled deploy with no named canceler and no other cancel reason has no cancel entry, as on Render. Component tests cover each form and the avatar's three cases.
5. The deploy page's loading frame matches its ready state at 1440 and 390 px in all eight locales (the avatar's circle reserved), nothing moves after mounting when the avatar or the Gravatar answers, and the window cannot scroll sideways. The loader still waits for the Notices' reads (w1/m659): the canceler arrives on the deploy's own read, so no read is added.
6. `cd lego/backend && go test ./...`, `make lint` (all modules), `yarn lint` and `yarn test` pass.
7. Production serves the commits, and the QA user in `bex-canary` cancels a disposable deploy and reads "Canceled by you" on its page.

## What Render does

Read 2026-12-04 from Render's public dashboard bundle (entry `index-BKQZv9BH.js`; an untrusted copy, grepped, never executed). Chunk hashes change with every deploy, so find the code by the strings below.

- **The read.** The entry chunk's `ServerDeployEndedEvents` query reads `serviceEvents(serviceId, include: ["DeployEnded"], limit: 30) { events { id … on DeployEnded { deployId reason { newDeploy { id } canceledBy { id email avatarDownload { url } } canceledWithApiKey suspended } } } }`, keyed by `deployId`.
- **The kind** (`FailureReasonFragment-*.js`, the reason mapper): when `canceledBy` resolves to a user, the kind is `api` if `canceledWithApiKey` else `user`; otherwise `superseded` for a `newDeploy`, `suspended` for `suspended`, else `unknown`. So "via API" never stands without a person.
- **The sentence** (`CancelReasonText-*.js`): `user` and `api` read "Canceled by", then "you" when the user's email is the viewer's, else `Avatar` `avatarOnly` at `small` (20 px) and the email in a `flex items-center gap-x-1` span, then "via API" for `api`; the whole line is `flex flex-wrap items-center gap-x-1`. `suspended` reads "Canceled when the service was suspended", `unknown` "Canceled".
- **The Notices** (`DeployContainer-*.js`): the cancel entry stands only for the kinds `user`, `api` and `suspended`, after "Synced from" and before "Another deploy started". An `unknown` cancel has no entry. This is entry 10 of [deploy-detail-page.md § Notices](../../../../docs/render-artifacts/deploy-detail-page.md#notices) (entry 9 when w1/167 was filed, before w3-routine/177 added the Rebuild and deploy entry).
- **Render's API keys belong to a user**, so its "via API" names the key's owner. bex's do not yet name anyone: see § Identity and privacy.

## bex today

Verified 2026-12-04 on main `75296f6e15`.

- **The cancel.** `deploys.Cancel` (`lego/backend/internal/deploys/service.go:1272`) closes the row through `CancelDeferredDeploy(ctx, id, "")` (`lego/backend/internal/store/store.go:3293`), `CancelAwaitingBuildDeploy(ctx, id, "")` (`lego/backend/internal/store/build_fanout.go:115`) or `CloseDeploy(ctx, id, DeployCanceled, "")` (`store.go:4062`). None records who asked, and `cancel_reason` stays empty for a person's cancel (w6/m52). REST (`deploys/rest.go:304`), MCP (`deploys/mcp.go:169`) and GraphQL (`deploys/graphql.go:413`) all call it.
- **The trigger's precedent.** A deploy records its opener as `deploys.triggered_by` from `core.SubjectFrom(ctx)` (migration `0119_deploy_triggered_by`). w1/m756 serves it as `Deploy.triggerDetails.user` through `withTriggerUsers` (`lego/backend/internal/deploys/trigger_user.go`): `core.ResolveUserRefs` (`lego/backend/internal/core/userids.go:71`), one lookup per page, only when the selection asks; a person only for a person's subject with an email; `null` for a scoped key without `core.KeyWorkspaceMembers` (`s.KeyGrantAllows`). The rule is recorded in the header of `lego/backend/internal/api/key_permission_ops.go`.
- **The event.** `deployEndReason` (`lego/backend/internal/events/service.go`) maps a canceled row to `newDeploy` for a supersede and to an empty reason otherwise. `EndReason` is shared with REST's JSON, so a GraphQL-only member must stay out of REST and MCP. The feed resolves its users in `resolveUsers` (`events/service.go:1199`), which degrades to `usr-` ids with empty emails for a key without View workspace members.
- **The page.** `deployNotices` (`dashboard/src/features/deploys/lib/deploy-notices.ts`) adds the `cancel` entry only when `deploy.cancelReason` is set, and `deploy-notices.tsx:397` words that reason. A person's cancel has none, so its page has no cancel entry. `DeployTriggerValue` (`dashboard/src/features/deploys/components/deploy-trigger.tsx`) is m756's "by you" / avatar-and-email pattern, with `useViewerEmail` / `isViewerEmail` and `UserAvatar`.
- **Cron runs** already record their canceler (`cron_run_actors.canceled_by`, migration `0259`), from `core.SubjectFrom(ctx)` as well.

## Identity and privacy

These follow w1/m756, which decided how a deploy's trigger person is exposed. The canceler reuses that path; a second resolver is not added.

- **A scoped key reads the person only with View workspace members.** `Deploy.canceledBy` is `null` without it, as `triggerDetails.user` is. The event's reason follows the events feed's own mode. Either way the email never reaches a caller who cannot read members, and backend tests prove it on every operation that returns a deploy and on the event (DoD 3).
- **An API key's cancel names nobody**, as an API key's deploy does: the row stores the key's client as the subject, which has no user id, so `canceledBy` is `null` and, as Render's mapper does with no person, the Notices have no cancel entry. `canceledWithApiKey` is still recorded and served, so the "via API" form appears as soon as a key's cancel resolves to a person. Naming a key's creator is a privacy decision w1/221 owns for the trigger ("Decide first", ADR018 § Avatars); when it lands, the same resolver names the creator for both the trigger and the cancel. Never serve a key's raw client id as a user id (w34-routine/142).
- **A former member still shows with their email**, resolved from the stored subject as the trigger is, with their own `avatarDownload`, else their Gravatar or monogram (w1/m648).
- **The dashboard adds no read** that reveals membership: the canceler comes on the deploy's own read.

## Safety

- A production check uses the QA user (`scripts/qa-login.sh`, account language English) in `bex-canary` only, with disposable fixtures recorded by id and deleted by id after a name and workspace check, the deletion confirmed. Re-check that `bex-canary`'s billing is still `excluded` before creating anything that would otherwise cost money; if it is not, park with the cost stated. Never change a plan, billing, spend or role, and never upload an avatar to a shared account. Log out and confirm 401. On the first `429`, stop and back off.
- Locally, use an unused `dev-N` stack or the offline stub; never another workstream's.

## Source + Goal linkage

- **Source:** [w1/167](../../done/167.md), found by w1/m659 t007 (2026-11-26). Promoted 2026-12-04 by `/loopx w1`: a new migration and a write on all three cancel paths, two GraphQL surfaces with a scoped-key decision and tests, and a Notices entry with an avatar in eight locales, a frame and a production walk, more than one sitting.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). It finishes the people Render's deploy page names with an avatar, after w1/m756's trigger.
- **Expected outcome:** a member who opens a deploy someone canceled sees who did it, as on Render, and a teammate sees that it was them.
- **Why now:** w1/m756 just built the resolver, the scoped-key rule and the "by you" pattern this needs, so the canceler reuses them instead of growing its own. Every cancel until this ships is lost for good, since the row does not record it.
- **Render parity task included:** the milestone changes GraphQL and the dashboard. Render's public REST deploy, its `deploy_ended` reason and its MCP server carry no canceler, so t006 checks that REST and MCP did not gain one.
- **Not duplicated (checked 2026-12-04 across every workstream, open, blocked and done):** w1/221 names an API key's creator on the trigger and mentions this cancel; w34-routine/142 is the raw client id that API-key rows record; w34-routine/454 is the cron runs' canceler withheld from scoped keys. None records a deploy's canceler.

## Unblock (2026-12-04, pin `3c628aa47aea`)

- **Affected:** w1/m762 t005 (step 3, production) and t009.
- **Source:** verified evidence for the pin.
  - **The pin carries m762.** Production's newest pin, `chore(deploy): pin platform images to 3c628aa47aea` (`2bcc8dd147`, 2026-12-04 15:16:13Z), carries `7d1f10fac8` (`git merge-base --is-ancestor 7d1f10fac8 3c628aa47aea` exits 0).
  - **Its `deploy.yml` run (47358038375) deployed it.** The `build` job ran 14:50:11–15:14:51Z and the `deploy` job 15:15:05–15:22:41Z, both successful. Of the three `deploy.yml` runs since, up to `a1ba45eb1a`, two skipped their `build` and `deploy` jobs and one was cancelled before either, and none was in flight at the read.
  - **Production serves this pin's dashboard.** At 15:27:48Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:c2bc747c…`, its 302 asset files read from its amd64 layer), 10 of them not in the previous pin's image (`sha256:25b1c234…`). `deploy-detail-page-Cub0zno3.js` and `index-ch331vIX.js` carry `canceledWithApiKey`, and `index-ch331vIX.js` "Canceled by".
- **Next:** t005 step 3 as the QA user in `bex-canary`: re-check its billing is `excluded`, create a disposable image-backed service from a public image (not built from a build source, w1/215), cancel one of its deploys from the dashboard while it is open, read "Canceled by you" at 1440 and 390 px and `canceledBy` / `canceledWithApiKey` through GraphQL `deploy` and the `deploy_ended` event's reason, delete the service by its recorded id after a name and workspace check and confirm it is gone, log out (401). Then t009 if the definition of done holds.
- **Outcome (2026-12-04):** t005's production walk ([t005 § Production walk](done/t005.md#production-walk-2026-12-04-pin-3c628aa47aea)) held on the API and on a loaded page: after the QA user canceled a disposable deploy from its open page, GraphQL `deploy`, `deploys` and the `deploy_ended` event's reason named the QA user with `canceledWithApiKey: false`, REST named nobody, and the deploy page loaded at 1440 and 390 px read "Canceled by you". But the open page itself did not: `CancelDeploy` answered only `id` and `status`, and the page stops reading a canceled deploy, so its Notices stayed empty until a reload. The mutation now answers the canceler too ([t005 § The defect](done/t005.md#the-defect-a-cancel-from-the-open-page-did-not-name-the-canceler-until-a-reload)). The fixture was deleted by id (404) and the session logged out (401).

## Unblock (2026-12-04, pin `ff009a4e12d5`)

- **Affected:** w1/m762 t005 (the production re-walk of a cancel from the open deploy page) and t009.
- **Source:** verified evidence for the pin.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to ff009a4e12d5` (`4278f65466`, 2026-12-04 21:54:39Z), carries `0d8a55fd19` (`git merge-base --is-ancestor 0d8a55fd19 ff009a4e12d5` exits 0).
  - **Its `deploy.yml` run (47428430591) deployed it.** The `build` job ran 21:27:52–21:45:30Z and the `deploy` job 21:53:16–22:01:03Z, both successful. The six `deploy.yml` runs since, up to `fb51440dd5`, skipped their `build` and `deploy` jobs, and none was in flight at 22:37Z.
  - **Production serves this pin's dashboard.** At 22:37:18Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:e4b14cd9…`, its 300 asset files read from its amd64 layer), as was `deploy-detail-page-Dlqn2e0V.js`. The sign-in page's `index-afR0mT-f.js`, not in the previous pin's image, carries the `CancelDeploy` document that now selects `canceledBy`, `canceledWithApiKey`, `finishedAt` and `preDeployStatus`.
- **Next:** t005's re-walk as the QA user in `bex-canary`: re-check its billing is `excluded`, create a disposable image-backed service from a public image (not built from a build source, w1/215) whose deploy waits, cancel that deploy from its open deploy page and read "Canceled by you" there without a reload at 1440 px and on a direct load at 390 px, delete the service by its recorded id after a name and workspace check and confirm it is gone, log out (401). Then t009 if the definition of done holds.
- **Outcome (2026-12-04):** t005's re-walk ([t005 § Production re-walk](done/t005.md#production-re-walk-2026-12-04-pin-ff009a4e12d5)) held: the QA user canceled a disposable deploy from its open page at 1440 px and its Notices read "Canceled by you" 1.03 s after Proceed, with no reload and no further deploy read, and again on a direct load at 1440 and 390 px. The fixture was deleted by id (404) and the session logged out (401). t009 closed the milestone.
