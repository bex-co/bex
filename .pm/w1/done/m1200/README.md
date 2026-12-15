# w1 · m1200 — Delete or suspend, a member's view without permission, and a static site's Publish Directory read as Render's

**Worker:** worker1 **Goal:** the three parts of a service's Settings page that [w1/m1125](../m1125/README.md) left different from Render's read as Render's: Delete or suspend is Render's bare button group with Render's dialogs, a member who may not change settings sees Render's one card in place of each of Build and Deploy, and a static site's Publish Directory is a row of Build. **Status:** done (t001–t006 and t008–t010 in `732a442d2f` and `6891292baf`; t007 walked on production pin `6891292baf61` in eight locales at 1440 and 390 px on 2026-12-15)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's button group, dialogs, no-permission card and Publish Directory row in the Settings artifact — **DONE** | 30m | — |
| [t002](done/t002.md) | Delete or suspend is Render's button group: Delete _Type_, then Suspend _Type_ or Resume _Type_, with no card and no sentences — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The Delete _Type_ and Suspend _Type_ dialogs are Render's, and Resume resumes on click — **DONE** | 1h | t002 |
| [t004](done/t004.md) | A member who may not change settings sees Render's "Build & Deploy" card in place of each of Build and Deploy — **DONE** | 1h15m | t001 |
| [t005](done/t005.md) | A static site's Publish Directory is a row of Build, and the Static Site section goes — **DONE** | 1h | t001 |
| [t006](done/t006.md) | Index, loading frames, anchors and eight locales, walked on dev-1 — **DONE** | 1h | t003, t004, t005 |
| [t007](done/t007.md) | Production walk as the QA user in `bex-canary` — **DONE** | 45m | t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t006 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 45m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t007, t009, t010 |

Total: **11 tasks, about 8h**.

## Definition of done

1. Every service type's Settings ends with Render's Delete or suspend: no card, heading or sentence, one row of **Delete _Type_** (destructive) then **Suspend _Type_** (tooltip "You will not be billed for suspended services.") or, while suspended, **Resume _Type_**. Delete opens "Delete _Type_" with Render's two sentences and `sudo delete <type> <name>` to type; Suspend opens "Suspend _Type_" with "Please confirm you would like to suspend _name_." and `sudo suspend <type> <name>` to type; Resume resumes on the click. A role or a protected environment that forbids one of them draws it disabled, its reason in the tooltip. `#delete-or-suspend`, `#danger-zone` and `#suspend` land on it.
2. A member whose role may not change a service's settings (a Contributor, a Viewer or a Billing member, ADR024 § No settings) sees, in place of each of Build and Deploy, a card titled **Build & Deploy** (**Deploy** for an image-backed service) holding only the protected icon, whose tooltip carries the role's reason. The index still lists Build and Deploy. An Admin or a Developer sees the rows as before.
3. A static site's Publish Directory is a row of Build after Build Command (after Build Source for one linked to a build source), with Render's label and help. There is no Static Site section; `#static-site` lands on the row, and Redirects/Rewrites and Headers stay in the service's sidebar.
4. Each changed section's loading frame matches the page at 1440 and 390 px in all eight locales, walked on dev-1 as an Admin and as a Contributor, and on production as the QA user in `bex-canary` for a disposable Free web service and a disposable static site. REST, GraphQL and MCP are unchanged.

## Source + Goal linkage

- **Source:** promoted from [w1/283](../../done/283.md) on 2026-12-15 by `/loopx w1`; filed by [w1/m1125](../m1125/README.md) t006 from [service-settings-page](../../../../docs/render-artifacts/service-settings-page.md).
- **Evidence (2026-12-15):** Render's public dashboard bundle, read without sign-in (entry `index-DIMk472h.js`, 504 chunks, the Settings pages in `index-C1TLYQNg.js`). Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here.
  - `title:\`Delete or suspend\``'s component is a bare `ButtonGroup` (`inline-flex flex-wrap gap-4`) of the delete button then the suspend button. The page template draws each item's component alone, so the section has no card and no heading; only the index names it.
  - Delete: `kind:\`critical\``, a delete icon, `Delete ${userFacingType}`. Its dialog is titled the same, `size: large`, `sudoCommand: sudo delete ${type.toLowerCase()} ${name}`, and reads "All resources for **_name_** will stop working immediately. This action cannot be undone." then "Are you sure you want to delete this _type_?". A failure reads "Unable to fully delete the service. Try again?". On success Render opens the service's project, or `/` when it is in none. Without permission: the same button disabled, in a tooltip carrying the permission's message.
  - Suspend (chunk `bulkResume-*.js`): `Suspend ${type}` (`critical-ghost`, suspend icon), with a dark tooltip "You will not be billed for suspended services."; while suspended, `Resume ${type}` (`secondary`, resume icon), which resumes on the click with no dialog. The suspend dialog is titled `Suspend ${type}`, `sudo suspend ${type.toLowerCase()} ${name}`, "Please confirm you would like to suspend **_name_**." Toasts: "_name_ has been suspended.", "_name_ has been resumed.", "An error occurred while suspending _name_. Please try again."
  - No permission: Build's and Deploy's items each draw `ProtectedElements`' card when `updateServer.hasPermission === false`: a `Block` whose title is an `h2` (`type-heading-03`) reading "Build & Deploy" (or "Deploy" for an image) beside a ProtectedEnvironment icon whose tooltip is the permission's message, by default "You do not have permission to perform this action.", and no rows.
  - Publish Directory, in Build after Build Command: "The relative path of the directory containing built assets to publish. Examples: `./build`, `dist` and `frontend/build`." (mutation `updateServerStaticPublishPath`).
  - bex at `39a1595b19`: `delete-or-suspend-section.tsx` is a card titled "Delete or suspend"; `delete-service-row.tsx` draws a sentence above "Delete Service" and a "Delete {name}?" dialog; `suspend-service-row.tsx` a sentence above "Suspend" or "Resume" and a confirmation with no phrase to type; every Build and Deploy row is held by `useCapabilityGate("canCreate")` with the role's reason; `settings-sections.ts` pushes `static-site` after Deploy, whose `StaticSiteSection` holds `PublishPathRow` and links to Redirects and Headers.
- **Not a duplicate of:** [w1/m1125](../m1125/README.md), which put the sections in Render's order and left these three as they were; [w21/056](../../../w21/blocked/056.md), which is about refusing a publish directory that leaves the checkout, not where the row sits. No open item covers them.
- **Left out:** the services list's row Suspend and Delete ([`service-row-actions.tsx`](../../../../dashboard/src/features/services/components/service-row-actions.tsx)); t008 checks them against Render's list and files what differs. Datastores' and env groups' delete sections. Any API change.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** someone moving from Render finds Delete, Suspend and Publish Directory where Render puts them, and a member without permission sees what Render shows them.
- **Why now:** w1/m1125 just set the page's sections, and [w1/m1128](../../done/m1128/README.md) and [w1/284](../284.md) rework the same page and its frame; doing these three now saves walking the frames again later.
- **Render parity:** included: dashboard changes only, no REST, GraphQL or MCP change.

## Triage (2026-12-15, `/loopx w1`)

**Promote.** Every premise of w1/283 held on `main` at `39a1595b19` (the paths in the evidence above), and Render's bundle, read again the same day under the same entry, still draws all three as w1/m1125's artifact records. Three separate surfaces, each with its loading frame, eight locales and a production walk, are more than an hour across more than one task, as the note itself said.

## Unblock (2026-12-15, `/loopx w1`)

- **Affected:** t007 (the production walk) and t011.
- **Source:** verified evidence, no user decision. The newest pin on `origin/main` is `196bbabe0e` (`chore(deploy): pin platform images to 6891292baf61`), and `git merge-base --is-ancestor 6891292baf 6891292baf61` succeeds, as does `732a442d2f`'s. Production's `dashboard` Deployment runs the image that pin names (`bex-dashboard@sha256:a79a8c6e262f…`, 1/1 ready), and `bex-api` the pinned `bex-operator@sha256:3cd3a89186aa…`.
- **Remaining gates:** none. The walk creates only Free fixtures in `bex-canary`, so it spends nothing, and no cron job.
- **Next:** t007's walk as written: a disposable Free web service and a disposable static site in eight locales at 1440 and 390 px, then each deleted through its own dialog and checked `404`; then t011 closes the milestone when the definition of done holds.
- **Outcome (same day):** the walk held ([t007](done/t007.md)). A disposable Free web service and a disposable static site in eight locales at 1440 and 390 px, live and suspended: 64 frame-against-page runs matched, the group read Delete _Type_ then Suspend _Type_ or Resume _Type_ with no card, the tooltip and both dialogs read Render's words and armed only on the exact phrase, 32 suspends and resumes toasted Render's sentences, Publish Directory sat in Build after Build Command and two saves republished, and `#delete-or-suspend`, `#danger-zone`, `#suspend` and `#static-site` landed on a direct load. Both fixtures were deleted through their own dialogs and answered `404`. The no-permission card rests on t006's dev-1 walk, as `bex-canary`'s only member is the QA user, an Admin. The definition of done holds, and the milestone closed.

