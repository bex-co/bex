# w1 · m756 — Who created a webhook or registry credential, and who triggered a deploy, shows with their avatar, as on Render

**Worker:** worker1 **Goal:** the rows that name a person in Render's dashboard with an avatar read the same in bex. A webhook's "Created by" line, the registry credentials list's "Created by" column (which bex does not have yet), and the deploy page's Trigger fact each show the person's upload, else their Gravatar, else their monogram, beside their email, at Render's size and place. The API Keys every-member view, which Render does not have, follows the same rule. **Status:** done (2026-12-04: every task done; t007's production step held at pin `04a6aac342e2`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | GraphQL: a deploy's `triggerDetails { user { id email avatarDownload } }`, under Render's names — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Dashboard: the deploy page's Trigger fact names who triggered it with their avatar, or "by you", as Render's does — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | GraphQL: a registry credential's `createdByEmail`, under Render's name — **DONE** | 1h | — |
| [t004](done/t004.md) | Dashboard: the registry credentials list gains Render's "Created by" column — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Dashboard: the webhook header's "Created by" line carries the creator's avatar — **DONE** | 45m | — |
| [t006](done/t006.md) | Dashboard: the API Keys every-member view's creator line carries the creator's avatar — **DONE** | 30m | — |
| [t007](done/t007.md) | Verify in a real browser: locally, and on production read-only — **DONE** | 1h | t002, t004, t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 45m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

Total: **11 tasks, about 8h25m**.

## Definition of done

1. GraphQL answers `deploy(serviceId, deployId) { triggerDetails { user { id email avatarDownload { url } } } }` for a deploy a person triggered, and `null` for `user` when nobody did (auto-deploy, Blueprint sync, an API key client). `registryCredential(s) { createdByEmail }` answers the creator's email. Each new field's scoped-API-key access is decided with least privilege, recorded in `lego/backend/internal/api/key_permission_ops.go` (or in the resolver, when the field sits under an operation that already has an entry) and in the item, and tested: allowed, refused or `null`, and a key with All.
2. The deploy page's Trigger fact reads as Render's: someone else's deploy shows a small avatar and their email, with a tooltip of what they did ("Manually deployed via Dashboard", "Deployed via API"); the viewer's own reads "Manually deployed by you via Dashboard"; a deploy nobody triggered keeps today's label.
3. Workspace Settings' registry credentials list has a "Created by" column: a small avatar and the creator's email, truncated at Render's width.
4. The webhook header reads "Created by", the creator's avatar and email, then "on \<date>", as Render's does. The API Keys every-member view puts a small avatar before each creator's email.
5. At every site, the avatar is the member's upload (from the row's own `avatarDownload`, or the roster's by email), else their Gravatar, else their monogram. Component tests cover all three cases at each site. A creator the viewer cannot resolve to an email (a former member whose subject no longer resolves) shows no avatar and no Gravatar request, and the text stays what it is today. No new read reveals whether someone is a member.
6. Every string is in all eight locales. Each changed page's loading frame matches its ready state at 1440 and 390 px (the avatar's circle is reserved), nothing moves when the avatar or the Gravatar answers, and the window cannot scroll sideways. `yarn lint`, `yarn test`, `cd lego/backend && go test ./...` and `make lint` pass.
7. [webhooks-ui.md](../../../../docs/render-artifacts/webhooks-ui.md)'s Created-by row no longer lists a divergence, [avatars.md § Where Render shows avatars](../../../../docs/render-artifacts/avatars.md#where-render-shows-avatars) says which bex sites now match, and ADR018's Avatars row names this milestone.
8. Production serves the commits, and the QA user sees each site with its Gravatar or monogram (read-only: no avatar uploaded, nothing created that costs money).

## What Render does

Read 2026-12-03 from Render's public dashboard bundle (an untrusted copy, grepped, never executed). Chunk hashes change with every deploy, so find the code by the strings below.

- **Its `Avatar` component** (`Avatar-*.js`) draws the avatar and, unless `avatarOnly`, the email beside it: `space-x-1` at `small`, `space-x-2` otherwise, the email in `type-interface-00 text-primary truncate` with `title` set to the email. The three cases and their alt texts are in [avatars.md](../../../../docs/render-artifacts/avatars.md#defaults).
- **A webhook's header** (`page-templates-*.js`, the `__typename === "Webhook"` branch): a line in `type-body-01 text-secondary`: "Created by" in `type-label-01 text-primary`, then `Avatar` at `small` with `email: createdUserEmail` and `imageURL` from `createdUserAvatarDownload` (`className: "mx-2"`), then "on" and the date. A workflow service's header has the same line from `createdUser`.
- **Registry credentials** (`WorkspaceSettings-*.js`, the "Container Registry Credentials" block): the table's headers are Name, Registry, **Created by** (`max-w-[180px] w-[180px]`), Created, Updated and the overflow menu. The cell is `Avatar` at `small` with the email (so the avatar and the email). Its image is the upload of the workspace member whose `user.email` equals `createdByEmail` (`owner.team.members`), else the Gravatar or monogram. The column is hidden only when the workspace's owner is the user (`hideCreatedByColumn: user.id === owner.id`, Render's legacy personal owner); every bex workspace is a team owner, so it always shows. The fragment `registryCredentialFields` reads `createdByEmail` and `createdByName`.
- **A deploy's page** (`DeployDetailsHeader-*.js`): the Trigger fact (`label: "Trigger"`) has three forms, from `triggerUser` (`triggerDetails.user`, with `avatarDownload.url`) and the viewer's email:
  - someone else: a tooltip whose trigger is `Avatar` `avatarOnly` at `small` plus the email (`flex items-center gap-x-1`, `CancelReasonText-*.js`'s user component), whose content is the action and the channel, capitalized: "Deployed", "Manually deployed", "Environment updated" or "Rolled back" (Render's `built` for a build), then "via Dashboard" (a manual deploy or rollback) or "via \<userAgent>" / "via API" (an API trigger);
  - the viewer: "\<Action> by you \<channel>", no avatar;
  - nobody: Render's trigger label.
- **The deploy's query** (`useDeployDetails-*.js`, fragment `deployWithTriggerFields`): `triggerDetails { type clearCache … userAgent … user { id email avatarDownload { url } } }`.
- **API keys** are the user's own (`query apiTokens { user { apiTokens { … } } }`): Render has no creator column. `ApiTokenHeader-*.js`'s `avatarDownload` is the _workspace's_ avatar beside a scoped key's workspace, not a creator's.

## bex today

Verified 2026-12-03 on main `097934672f`.

- **Webhook header:** `dashboard/src/features/webhooks/components/webhook-detail-header.tsx:99-108` renders one string, `webhooks.createdByOn` ("Created by {creator} on {date}"). `creator` is the stored subject resolved to the member's email by `useWorkspaceSubjectLabel` (`dashboard/src/common/hooks/use-workspace-subject-label.ts`, called at `dashboard/src/routes/webhook.$webhookId.tsx:109`), which falls back to the raw subject when the roster has no match.
- **Registry credentials:** the list's columns are Name, Username, Status, Created and the actions (`dashboard/src/features/registry-credentials/components/registry-credentials-panel.tsx:86-94`, `registry-credential-row.tsx`). bex-api stores the creator's subject (`lego/backend/internal/registrycreds/service.go:103`, `toView` at `:126`), but the `RegistryCredential` GraphQL type does not expose it (`lego/backend/internal/registrycreds/graphql.go:28-45`). REST does not either, and Render's public REST registry credential has no creator.
- **API keys:** an Admin's every-member view names the creator under the key's name (`dashboard/src/features/api-keys/components/api-key-row.tsx:52-66`, `namesCreator`), resolved the same way as the webhook's. The frame reserves that line (`api-keys-panel-skeleton.tsx:41-44`, `api-key-creator-placeholder`).
- **Deploy page:** the Trigger fact is `deployTriggerLabel(deploy.trigger, deploy.rollbackOf, t)` (`dashboard/src/features/deploys/components/deploy-header.tsx:169-171`). The `Deploy` GraphQL type has `trigger` as a string and no user (`lego/backend/internal/deploys/graphql.go`, `DeployView` at `lego/backend/internal/deploys/service.go:125`), though the row stores who triggered it (`store.Deploy.TriggeredBy`, migration `0119_deploy_triggered_by`). The events feed already resolves the same subject to Render's `{ id email avatarDownload }` (`lego/backend/internal/events/service.go:1201-1270`, `userRefGQLType` in `lego/backend/internal/events/graphql.go:40-45`) under `serviceEvents`, which a scoped key reaches with `KeyMonitoringEvents`; `deploy` needs `KeyDeploysView`.
- **Building blocks from w1/m648:** `UserAvatar` (`dashboard/src/features/avatars/components/avatar.tsx`) takes `email`, `imageURL` and `size`; `useMemberAvatarURL` (`features/avatars/hooks/use-member-avatar.ts`) finds a current member's upload by email in the shared roster read; the cron runs section's `useViewerEmail` (`dashboard/src/features/services/components/cron-runs-section.tsx:426`) and its "by you" line are the pattern for the viewer case.

## Identity and privacy

An avatar carries identity, so these rules hold at every site:

- Show an avatar only where the viewer may already see that person's email. Never resolve someone outside the current workspace.
- Never send an email to Gravatar for someone the viewer could not otherwise identify. A subject that does not resolve to an email gets no avatar: no Gravatar, and no monogram of an id.
- An email that is not a current member's (a former member named by `createdByEmail` or a deploy's trigger) follows w1/m648's rule, Gravatar or monogram, and the dashboard adds no read that reveals membership: it uses the row's own `avatarDownload`, or the roster it already reads.
- A new field that returns a person's email or avatar gets a least-privilege decision for scoped API keys, recorded and tested (DoD 1).

## Safety

Do not upload an avatar to the QA account or to `bex-canary`; both are shared. A check that needs an upload runs locally on a `dev-N` stack and is labelled so. Do not create anything that costs money. A fixture (a webhook, a registry credential, an API key) uses disposable values, is recorded by id, and is deleted or revoked by id with the deletion confirmed.

## Source + Goal linkage

- **Source:** [w1/159](../../done/159.md), found by w1/m648 t004 (2026-11-26). Promoted 2026-12-03 by `/loopx w1`: two of the four sites need a new GraphQL field with a scoped-key decision, and all four need a frame and eight locales, more than one sitting.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). Avatars are w1/m648's ([ADR018 identity-workspaces-account.md](../../../../docs/ADR018/identity-workspaces-account.md), Avatars row).
- **Expected outcome:** every row in bex that Render draws with a person's avatar draws one too, and the registry credentials list says who added each credential, as Render's does.
- **Why now:** w1/m648 left these as its only remaining display sites, and webhooks-ui.md's divergence row cites a reason ("no avatar field exists in the current member contract") that m648 removed.
- **Render parity task included:** the milestone adds GraphQL fields and changes the dashboard. Render's REST API and MCP server have no avatar, deploy trigger user or registry credential creator, so t008 checks GraphQL and the dashboard, and checks the adjacent sites Render also draws with an avatar (a deploy's "Canceled by", the Deploys list) for follow-ups.
- **Not duplicated (checked 2026-12-03 across every workstream, open, blocked and done):** w1/m659 and w1/m661 edited the same deploy header (both done); no open item touches the registry credentials list's columns or the webhook header.

## Unblock (2026-12-04, pin `04a6aac342e2`)

- **Affected:** w1/m756 t007 (step 3, production) and t011.
- **Source:** verified evidence for the pin.
  - **The pin carries m756.** Production's newest pin, `chore(deploy): pin platform images to 04a6aac342e2` (`3771e9ce75`, 2026-12-04 02:13:16Z), carries `7a01b2c5a5` (`git merge-base --is-ancestor 7a01b2c5a5 04a6aac342e2` exits 0). The previous pin, `818bc30a9576`, did not.
  - **Its `deploy.yml` run (47246317937) deployed it.** The `build` job ran 01:47:23–02:12:00Z and the `deploy` job 02:12:07–02:19:36Z, both successful. The four `deploy.yml` runs since, up to `d727e4db65`, skipped their `build` and `deploy` jobs, and none was in flight at any read.
  - **Production serves this pin's dashboard.** At four reads from 02:56:57Z to 03:04:14Z, the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:2c7c7357…`, its 299 asset files read from its amd64 layers), 8 of them not in the previous pin's image (`sha256:7047522e…`). After the walk, so were all 70 files the browser had loaded, 64 of them not in the previous pin's image. `deploy-detail-page-ePLEAToC.js` carries the Trigger fact's person (`deploy-trigger-user`, `triggerDetails`), and `index-te48ND8L.js` the webhook's line (`webhook-provenance`), the credentials' `RegistryCredentialsWithCreators` read and the API Keys frame's creator line.
- **Next:** t007 step 3 as the QA user in `bex-canary`, one page at a time, then the logout (401). Then t011 if the definition of done holds.
- **Outcome (2026-12-04):** t007 step 3 held at pin `04a6aac342e2` ([t007 § Result, step 3](done/t007.md#result-step-3-2026-12-04-production)). The QA user's own deploys read "Manually deployed by you via Dashboard" and "Deployed by you via API", and an API key's deploy "API Deploy". A disposable registry credential and a disposable, disabled webhook, each deleted by id afterwards with the deletion confirmed, showed the QA user's Gravatar at 20 px and their email in the Created by column (180 px) and in the header's "Created by … on \<date>" line. The API Keys every-member view put the 16 px Gravatar before each creator's email. Nothing else was written, no avatar was uploaded, and the logout was confirmed (401). The definition of done holds, so t011 closed the milestone.
