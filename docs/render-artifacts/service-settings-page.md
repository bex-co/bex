# Render artifact — a service's Settings page: its sections and their rows, per type

**Captured:** 2026-12-14 from Render's public dashboard bundle, read without sign-in (w1/m1125 t001): the entry `index-DIMk472h.js` on `dashboard.render.com`, 504 chunks, crawled with `scripts/lib/render_dashboard_ops.py`'s `crawl`. The Settings pages are in the chunk `index-C1TLYQNg.js`. Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here: `title:\`Delete or suspend\``occurs twice, once in each Settings`items`array, and both arrays are handed to the page template with`title:\`Settings\``. The `/pm-brainstorm`that filed w1/m1125 read the same chunk on the same day under the entry`index-CyDLP_q0.js`.

The page template (`page-templates-*.js`) draws each item whose `component` is set, in array order, and its index links each one to `#` plus the title with whitespace turned to `-` and lower-cased (`Delete or suspend` → `#delete-or-suspend`). An item set to `null` is dropped (`items.filter(…)`), which is how the conditions below take effect.

## Server: web service, private service, background worker, static site

The `settings` route under a service (search `{path:\`settings\`,Component:()=>{let{server:e}`). In order:

| # | Title | Shown when |
| --- | --- | --- |
| 1 | General | always: Name, Region (not for a static site), Instance Type (not for a static site) with the free-usage notice for a Free plan |
| 2 | Build, or **Image** for an image-backed service | always; rows below |
| 3 | Deploy | always; rows below |
| 4 | Custom Domains | web service or static site (`userFacingTypeSlug` `web` or `static`) |
| 5 | PR Previews | a repo-backed service with a branch, or one linked to a build source (a non-goal in `.pm/DO_NOT_DO.md`) |
| 6 | Networking | web service or static site |
| 7 | Authentication | web service, behind Render's frontend flag `oauth_proxy` ([w1/148](../../.pm/w1/done/148.md)) |
| 8 | Edge Caching | web service ([below](#edge-caching)) |
| 9 | Notifications | always |
| 10 | Log Stream | the workspace's plan has service log streams (`hasServiceLogStreams`), and not a static site |
| 11 | Health Checks | web service |
| 12 | Maintenance Mode | web service; a Free one sees the rows disabled with "Maintenance mode is only available for paid instances." and Upgrade |
| 13 | Delete or suspend | always |

**Build rows, in order** (search `title:u?\`Image\`:\`Build\``):

1. Source: "The build source for your <type>" (or "image source"), with Edit. Hidden on a PR preview instance.
2. A service linked to a build source: the Build Source row ("The build source for this service. …"), then Publish Directory for a static site, and nothing else.
3. Otherwise:
   - Branch (a repo-backed service).
   - Credential, read-only (an image-backed service).
   - Root Directory (not an image-backed service).
   - A Docker build: **Registry Credential** ("If your service pulls private Docker images from a registry, specify a credential that can access those images. Manage your credentials in Settings."), then Dockerfile Path, then Docker Build Context Directory.
   - Build Command (neither a Docker build nor an image).
   - Publish Directory (a static site): "The relative path of the directory containing built assets to publish. Examples: `./build`, `dist` and `frontend/build`." (each example an inline code chip). An editable row saved with `updateServerStaticPublishPath`; it is required ("Required") and must be a safe relative path, its input carries a `<rootDir>/` prefix when a Root Directory is set, and a save opens the deploy it starts.
   - Git Credentials (a repo-backed service; bex has none, `#GIT-WORKSPACE-OWNED` in `.pm/DO_NOT_DO.md`).
   - Build Filters (not an image-backed service).

**Deploy rows, in order** (search `{title:\`Deploy\`,component:`):

1. A Docker build or an image: Docker Command ("Optionally override your Dockerfile's …"), then Pre-Deploy Command.
2. A native build that is not a static site: Pre-Deploy Command, then Start Command ("Render runs this command to start your app with each deploy."); linked to a build source, also Root Directory with the start command.
3. A static site: none of these.
4. Auto-Deploy (a repo-backed service, not a PR preview instance).
5. Deploy Hook ("Your private URL to trigger a deploy for this server. Remember to keep this a secret.", Regenerate hook), drawn `e.deployKey&&`: every server carries a deploy key.

So a static site's Deploy section is Auto-Deploy and Deploy Hook, and an image-backed service's is Docker Command, Pre-Deploy Command and Deploy Hook.

**A member without update permission** (re-read 2026-12-15 for w1/m1200 t001, same entry; search `` title:u?`Deploy`:`Build & Deploy` ``): when the service's `updateServer` permission (`updateCronJob` for a cron job) has `hasPermission === false`, the Build item and the Deploy item each draw `ProtectedElements`' card (chunk `ProtectedElements-*.js`, its `t` export) in place of their rows. The card is a `Block` with no rows whose title is a row (`flex items-center gap-2`) of an `h2` (`type-heading-03 text-strong`) reading **Build & Deploy**, or **Deploy** for an image-backed service, in both places, and the `ProtectedEnvironment` icon (a dashed hexagon with a lock, `aria-hidden`) wrapped in a tooltip (position bottom) carrying the permission's `noPermissionMessage`, by default "You do not have permission to perform this action." The index keeps its Build (or Image) and Deploy entries and their anchors. A cron job's page does the same with `updateCronJob`. The same card stands in for **Custom Domains** (on `updateServer`), **Networking** (on its own inbound-IP permission) and **Maintenance Mode** (on its own permission), each titled with the section's own name. Re-read 2026-12-21 for w1/293 (entry `index-BUhC__N2.js`; search ``{title:`Maintenance Mode`,component:``): Networking draws the card unless the service's `updateServerIPAllowList` has `permissionLevel` `ALLOWED`, and Maintenance Mode unless `updateMaintenanceMode` has; a Free service's Maintenance Mode is the paid-only section whatever the permission, since the plan is asked first.

## Which saves open their deploy

Read 2026-12-28 (w7/m1098/t001) from Render's public dashboard bundle, without sign-in: entry `index-D8BgFBVb.js`, 517 chunks. The Settings pages are in that entry (sha256 `398a1a5dfc6b…`), the shared rows in the chunk it imports as `FieldWithLabel-BTcYbeee.js`, which the page's import map serves as `FieldWithLabel-BTXvdiZg.js` (sha256 `b2c8a8b28a42…`). The plan, Health Check Path and Settings handlers were read again the same day. Nothing was saved on Render.

"Same page" is Render's path guard (`usePathGuard-Zc2-rkuU.js`): the save opens the deploy only while the browser is still on the path where it began.

| Save | Server | Cron job | Source |
| --- | --- | --- | --- |
| Health Check Path | opens, same page | none | bundle |
| Start Command (native) | opens, same page | does not open: the mutation selects no build | bundle |
| Docker Command | opens, no guard seen | opens, no guard seen | bundle |
| Build Command | opens, same page | opens, same page | bundle |
| Pre-Deploy Command | opens, same page | none | bundle |
| Root Directory | opens, no guard seen | opens, no guard seen | bundle |
| Publish Directory | opens, same page | none | bundle |
| Compute plan | opens, same page | opens, same page | bundle |
| Dockerfile Path | does not open: the row gets no completion callback | does not open, same reason | bundle |
| Docker Build Context Directory | does not open, same reason | does not open, same reason | bundle |
| Add Disk, Delete Disk | does not open: the mutations select no deploy, and the page reads the server again | none | bundle |

**While another deploy runs**, a save that waits for it answers a null deploy. A server's plan save then shows the info toast "Deploy will start after the current deploy completes. View service events.", linking to the service's Events, and stays (`updateServerPlan`: `s===null`). Manual Deploy reads a null deploy the same way. A cron job's plan save and the other rows open a deploy only when one is answered, and say nothing without it. That a waiting settings save answers null as these two do is inferred, not observed.

**bex (w7/m1098)** opens and stays as the table says, its "same page" guard included (`dashboard/src/features/services/hooks/use-open-started-deploy.ts`): since w7/120 (2026-12-29) Docker Command and Root Directory open their deploy from any page, as here. A save that opened no deploy (a suspended service, a value already saved) stays too. bex records a waiting deploy at once and names it in `latestDeployId`, so `latestDeployWaits` tells the dashboard to stay; a plan save then shows Render's toast, and any other save's toast says that a deploy started only when it did (w7/122). A repository, branch, image or build source saved with a deploy opens and stays the same way, without the guard (w7/121): Render's source callbacks are `({deploy:n})=>{n&&n.id&&t(…)}`.

## Cron job

The cron job's Settings route (search `{title:\`Compute\`,component:`). In order:

| # | Title | Shown when |
| --- | --- | --- |
| 1 | General | always: Name, Region |
| 2 | Compute | always: the compute plan with Edit |
| 3 | Build, or **Image** for an image-backed cron job | always |
| 4 | Deploy | always |
| 5 | Log Stream | the workspace's plan has service log streams |
| 6 | Notifications | always |
| 7 | Delete or suspend | always |

There is no Deploy Hook: the cron job's GraphQL fragment (`cronJobFields`, chunk `cronjob-*.js`) selects no `deployKey`, which only `serverFields` carries, and no row of the cron arrays draws one. Render's [deploy hook docs](https://render.com/docs/deploy-hooks) say only that "each service" has one.

**Build rows, in order:** Source; then Build Source for a linked cron job; otherwise Branch, Git Credentials, Credential (image), Root Directory (not image), Build Filters (not image), and for a Docker build Registry Credential, Dockerfile Path and Docker Build Context Directory, or for a native build Build Command. Build Filters come before the Docker rows here, where a server's come last.

**Deploy rows, in order:** Schedule ("The schedule for the command as a cron expression."); a native build's Command ("The command to run periodically.") or, linked to a build source, Root Directory with the command; a Docker or image cron job's Docker Command; then **Auto-Deploy** (a repo-backed cron job).

## Notifications row

`Notifications` holds one select, labelled by type (search `` `${a} Notifications` ``):

- a cron job: **Cron Job Notifications**, "Set notifications to receive for your cron job. This setting will override your workspace's default settings."
- every other type: **Service Notifications**, "Set notifications to receive for your service. This setting will override your workspace's default settings."

Options: "Use workspace default" with the workspace's level, "All notifications", "Only failure notifications", "None". A server's section adds a PR preview notifications toggle, which bex does not have (PR Previews are a non-goal).

## Delete or suspend

Re-read 2026-12-15 for w1/m1200 t001 from the same entry `index-DIMk472h.js`; search `` title:`Delete or suspend` `` (the delete button is in the Settings chunk, the suspend button in `bulkResume-*.js`, the dialog in `ConfirmDeleteModal-*.js`, the group in `ButtonGroup-*.js`).

- **The section** is one item whose component is a bare `ButtonGroup`: a `div` with `inline-flex flex-wrap gap-4`, holding the delete button and then the suspend (or resume) button. The page template draws it alone, so there is no card, no heading and no sentence; only the index names it (`#delete-or-suspend`).
- **Delete _Type_** (`kind: critical`, the `Delete` icon at its start, `data-testid` `e2e-service-delete`), where _Type_ is the service's `userFacingType`: Web Service, Private Service, Background Worker, Static Site, Cron Job. Without the `deleteServer` (`deleteCronJob`) permission it is drawn disabled inside a tooltip (position top) carrying the permission's message.
- **Delete dialog** (`ConfirmDeleteModal`, `size: large`): titled **Delete _Type_**; first a Blueprint warning when the service is managed by one ("This resource is managed by a Blueprint", § Read again for w1/294), then "All resources for **_name_** will stop working immediately. This action cannot be undone." and "Are you sure you want to delete this _type_?" (the type lower-cased). Then "Type `sudo delete <type> <name>` below to confirm." (the phrase in a critical-coloured code span) over a text input labelled "Sudo Command" for screen readers only, with autofocus. The footer has **Cancel** (secondary) and a critical submit labelled with the title, **Delete _Type_**, disabled until the typed text matches the phrase once both are trimmed and their runs of whitespace collapsed. A failure shows "Unable to fully delete the service. Try again?" in the dialog. On success Render opens the service's project (`/project/<id>`) when it is in one, else `/`.
- **Suspend _Type_** (`kind: critical-ghost`, the `Suspend` icon), in a dark tooltip (position top) whose content is "You will not be billed for suspended services." (`min-w-[200px] text-center`), shown only while the button is enabled and idle. While the service is suspended the same slot is **Resume _Type_** (`kind: secondary`, the `Resume` icon), with no tooltip. Resume runs `resumeService` on the click, with no dialog; Suspend opens the suspend dialog. Without the `suspendServer`/`resumeServer` (`suspendCronJob`/`resumeCronJob`) permission the button is drawn disabled in the permission's tooltip. The button is drawn disabled while either mutation runs, and while a suspended service is held for a removed payment method. It is not drawn at all while the platform holds the service suspended (billing, quota, free-tier usage or egress, admin), except for a crash loop.
- **Suspend dialog** (`ConfirmDeleteModal`, `size: large`): titled **Suspend _Type_**, "Please confirm you would like to suspend **_name_**.", then the same "Type `sudo suspend <type> <name>` below to confirm." field; its submit reads **Suspend _Type_**.
- **Toasts**: "**_name_** has been suspended." and "**_name_** has been resumed." on success; "An error occurred while suspending **_name_**. Please try again." and "An error occurred while resuming **_name_**. Please try again." on failure. A resume that starts a deploy (or a cron job's build) opens it.

### Read again for w1/294 (2026-12-21, entry `index-BUhC__N2.js`)

- **Blueprint warning:** a stacked `warning` banner, first in the dialog, drawn when the resource has an `iacExecutionSource`: "This resource is managed by a Blueprint" over "To prevent this resource from being recreated after deletion, first remove it from Blueprint _name_ or disconnect the Blueprint entirely.", the name (or its repo's) a link to the Blueprint. The Postgres and Key Value delete dialogs draw the same component; no suspend dialog does.
- **The platform's hold:** Settings' button is `null` when the suspenders hold Billing, Monthly Quota Exceeded, Admin, Free Tier Usage Exceeded or Free Tier High Egress without Stuck Crashlooping, and is disabled for Payment Method Removed. The row menu keeps its item and disables it for the same holders ([w5/206](service-list-bulk-actions.md#the-row-menus-suspend-and-resume-w5206)).
- **Two phrase checks:** `ConfirmDeleteModal`, which nearly every typed confirmation uses, trims both texts, collapses their whitespace and keeps case. `SudoCommand`, on an organization's Members (Remove member) and Settings (Enforce Login Method), sets case aside too.

## Edge Caching

Read 2026-12-14 from Render's entry chunk `index-DIMk472h.js` (w1/m1127 t001); search "Last purged". On a web service only.

- **Heading:** "Edge Caching", described "Serve static content at the edge to improve performance and reduce service load." and "Learn more." to `/web-service-caching`.
- **Cacheable File Types:** a settings row with the help "Specify which file types Render is allowed to cache for your service. You can fine-tune this behavior with `Cache-Control` headers." Its control is a select, read-only until Edit and saved with the row's Save (`updateServerCacheProfile`); a failed save reads "Couldn't save the cache profile. Try again." under it. The options, each with its description: **None** ("Disable edge caching and serve all content directly from your service."), **Common static files** ("Only cache file types that are usually static, such as images and PDFs. Includes JS and CSS, but not HTML or JSON.") and **All files (advanced)** ("Cache all of this service's responses unless prevented by a Cache-Control or Set-Cookie header.").
- **Enable edge caching?** opens when a choice moves the select off None, before Save: "Static assets will be cached at the edge based on your app's Cache-Control headers.", "The cache will be purged automatically on redeploy.", then **Note on Logs and Metrics**: "Cached responses will not reach your application server. These requests:" with "Will not appear in service logs or request metrics", "Will only be logged if they are cache misses or explicitly bypass the cache (e.g., Cache-Control: no-store)" and "May cause request volumes in logs or dashboards to appear lower". **Confirm** closes it; **Cancel** sets the select back to None. Moving between the two caching options opens nothing.
- **Last purged**, drawn while the saved profile is not None: the label with a tooltip, "Purging cache instantly invalidates cached files to display the latest content. Ideal after hotfixes or when content is stale.", and beside it **Purge cache** (secondary, with a purge icon). The value comes from `serverCacheEvents`: `serviceEvents(serviceId, include: ["DeployStarted", "EdgeCachePurged", "EdgeCacheEnabled"], limit: 1)` with each event's `trigger {system manual user {id email avatarDownload {url}}}`. No event, or an `EdgeCacheEnabled`, reads "Never"; an event whose trigger is manual (and not system) and names a user reads "<fromNow> by" and the user's avatar and email; any other reads the time alone.
- **Purge edge cache?:** "This action will remove all cached files from the edge so users receive the latest content. You can't undo this action.", **Confirm and purge** and **Cancel**; it purges (`purgeServerCache`) and re-reads the profile and the event.

What bex does (w1/m1127): `dashboard/src/features/services/components/edge-caching-section.tsx` draws these strings in eight locales, with "bex" for "Render" in the help, through `EditableFieldRow`'s select (each option's description in the open list) and its `confirmDraft` for the enable dialog; `useEdgeCacheLastPurge` sends Render's `include` with `deploy_started`, `edge_cache_purged` and `edge_cache_enabled` and no time bound, and `lastPurgeOf` reads the answer as Render does. The loading frame reserves the Last purged row while the service caches. Since [w1/m1201](../../.pm/w1/done/m1201/README.md) the enable dialog carries Render's whole note, a Restart does not count for Last purged, and a failed save reads Render's sentence under the field. Re-read 2026-12-21 (`index-BUhC__N2.js`): a successful save or purge shows no toast on Render, and none on bex; Render puts a message the server gives for the save before its own sentence, where bex always reads the sentence; Render's component shows nothing for a failed purge, where bex keeps its toast. Left different: there is no "Learn more." link until bex's docs have an edge caching page ([w1/298](../../.pm/w1/blocked/298.md)). bex keeps its pending-plan notes under the field and its role reasons, as elsewhere on the page.

## Paid-only sections on a Free service

Read 2026-12-14 from the same bundle (w1/m1126 t001); search "only available for paid instances". `isFreeTierService` is the plan's name being Free.

- **The section** (`Block`, chunk `Block-*.js`): a section passed `disabled` keeps its heading and description as they are and draws its rows with `opacity-50 pointer-events-none`, `aria-disabled="true"` and `inert`. Its `renderEnd` follows the rows inside the card.
- **The footer** (`BillingPaywallFooter-*.js`): `role="note"`, a strip along the card's bottom edge (its padding cancelled, `border-t`, the secondary page background, rounded bottom corners), `py-4 px-8`. Below its container's small width it stacks the badge, the message and the button; above it the badge and the message sit in one row on the left and the button on the right. The message is `type-body-02 text-strong`, and each action is cloned at `size: small`, `kind: primary`. The whole strip is drawn `opacity-50 pointer-events-none` while the workspace's `billingStatus` is `PAYMENT_METHOD_REMOVED`.
- **The badge** (`Badge-*.js`, its `Paid` export): a small neutral badge in the `pro` tier's colours (`--badge-plan-pro-background: #fce2fe`, text `#b500bf`, icon `#e615f2`; in the dark theme `#b500bf`, `#fef5ff` and `#f79ffe`, read 2026-12-15 from `index-DRFkQ2ca.css`), monospace capitals (`type-mono-00-caps`: 12 px, weight 400, 0.24 px tracking) in a 20 px box (`h-5 px-1.5`), a lightning-bolt icon and the word `Paid`.
- **Edge Caching:** `disabled` with a footer reading "Edge Caching is only available for paid instances." and `Upgrade` to `${service}/plan`.
- **Maintenance Mode:** its two rows (the toggle and the custom page) passed `disabled` inside a `disabled` section, with "Maintenance mode is only available for paid instances." and `Upgrade` to `${service}/plan`.
- **Authentication** (behind `oauth_proxy`, [w1/148](../../.pm/w1/done/148.md)): the same footer with "Authentication is only available for paid instances."
- **Pre-Deploy Command** (`GatedInput`): on a Free plan that is not a static site the input is disabled and its Edit button is too (`editDisabled`), whatever the saved value; a lock icon (`aria-label="Gated feature"`) sits inside the input's right edge, and its tooltip, opening to the left, reads "Pre-Deploy Command is available for paid instances only." (`min-w-[220px] text-center`). The create form's field is the same `GatedInput`.

What bex does (w1/m1126): `dashboard/src/features/services/components/paid-only-section.tsx` draws the section's rows dimmed and inert and the footer with the badge, Render's sentence and **Upgrade**, which opens the service's Compute page (bex's `/plan` lands there). Edge Caching is gated when its saved plan is Free and nothing still runs a cache to purge; Maintenance Mode when its plan is Free. The loading frame draws the same footer.

What bex does since [w1/285](../../.pm/w1/done/285.md) (2026-12-15):

- **The badge** is Render's (`dashboard/src/common/components/paid-badge.tsx`, the Badge's `paid` variant and the `--badge-paid-*` tokens in `style.css`): the `pro` colours of each theme, 12 px monospace capitals in a 20 px box, the bolt in the icon colour. bex keeps its badge's rounded corners. The paid-only footer, the Free Application Metrics banner and a Free Key Value's Disk Activity banner all draw it, and the footer's loading frame reserves its exact box.
- **The footer is dimmed only while the payment method is removed** ([w1/295](../../.pm/w1/done/295.md), 2026-12-24). Render's component (`BillingPaywallFooter-cUe6Pwwp.js`, sha256 `665ab0d7b2ff…`, read 2026-12-23) passes itself `disabled: owner.billingStatus === PAYMENT_METHOD_REMOVED` from a `cache-first` read, so every strip it draws dims: the Settings footers, the Free Application Metrics banner, a Free Key Value's Disk Activity footer and the Hobby Team Members wall. bex does the same on all four from the readiness read's `paymentMethodRemoved` (`usePaymentMethodRemoved`, [ADR046 § 7](../ADR046-payment-onboarding-and-paid-gating.md#7-card-lifecycle-drift-is-dunnings-job)): half opacity and no pointer events. bex also takes Upgrade from the keyboard, which Render's classes leave reachable. The strip stays live in every other state, for a workspace that never added a card (the Compute page opens payment onboarding for a paid plan), and while the answer is unknown. Viewers and Contributors cannot read billing readiness, so theirs stays live ([w1/313](../../.pm/w1/blocked/313.md)); Render's component checks no role, and what its server answers those roles has not been checked.
- **Pre-Deploy Command** on a Free plan is the locked input with Render's tooltip whatever it holds (`EditableFieldRow`'s `gated`), with no Edit, page and frame alike. A command saved before w8/m131 stays readable in the locked input. The API clears it on any plan (`preDeployCommand: ""` on REST `PATCH`, GraphQL `setPreDeployCommand`, MCP `update_service`), and a move from a paid plan to Free clears it too ([w4/762](../../.pm/w4/done/762.md)). Production held no such service on 2026-12-15 (none of its 40 Apps on Free carried a command).
- **The create form's field** is the same lock (`CreateTextField`'s `gated`, sharing `GatedControl` with Settings): empty and disabled, Render's sentence in the lock's tooltip, no note under it.

## No port, no shutdown delay

Read 2026-12-14 from the same bundle (the `/pm-brainstorm` that filed w1/m1128). No service page has a port field: the bundle's only `Port` label is a datastore's read-only connection port. No page has a shutdown delay control: `maxShutdownDelaySeconds` appears only in a Blueprint sync line ("Update … max shutdown delay to …"). Render sets the port with the `PORT` variable ([render.com/docs/web-services](https://render.com/docs/web-services)) and the shutdown delay through its API or `render.yaml` ([render.com/docs/deploys](https://render.com/docs/deploys) § Setting a shutdown delay).

What bex does ([w1/m1128](../../.pm/w1/done/m1128/README.md)): Settings has no Port section and General has no Max shutdown delay row, for any type, in the page and its loading frame alike, and the create form has no Port field and sends no port. A service serves on its `PORT` variable, its image's declared port or the one bex detects. REST, GraphQL, MCP and Blueprint keep `maxShutdownDelaySeconds`; the API's explicit port fields are retired too ([w1/m1203](../../.pm/w1/done/m1203/README.md), [ADR018](../ADR018/services-lifecycle.md#configured-service-port-restrictions)).

## What bex does (w1/m1125)

`dashboard/src/features/services/lib/settings-sections.ts` (`serviceSettingsSections`) lists these sections in this order, and the page, its index and its loading frame draw that one list:

- Build and Deploy are two sections for every type. A repo-backed service's Deploy holds Pre-Deploy Command then Start Command (native) or Docker Command then Pre-Deploy Command (Docker), then Auto-Deploy and Deploy Hook; a static site's holds Auto-Deploy and Deploy Hook; an image-backed service's Docker Command, Pre-Deploy Command and Deploy Hook.
- Build has no Runtime row, as Render's has none: Source's **Edit** changes the runtime in the Update Source dialog ([w4/851](../../.pm/w4/done/851.md)).
- Registry Credential is a row of Build for a repo-backed Docker build, between Root Directory and Dockerfile Path (`#registry-credential` lands on it, or on Build when the build is native).
- Log Stream follows Notifications on a server's page and precedes them on a cron job's; a static site has none.
- Every type ends with **Delete or suspend** (`#delete-or-suspend`), Render's bare button group ([w1/m1200](../../.pm/w1/done/m1200/README.md)): **Delete _Type_** then **Suspend _Type_** or, while suspended, **Resume _Type_**, with no card, heading or sentence (`#danger-zone` and `#suspend` land on the buttons).
- A cron job lists General, Compute, Build (or Image), Deploy with Auto-Deploy, Log Stream, Notifications and Delete or suspend, with no Deploy Hook section, and its Build Filters follow Root Directory. Its hook URL keeps answering; whether it should is filed for the user ([w1/282](../../.pm/w1/blocked/282.md)).
- A static site's Publish Directory is a row of Build after Build Command, with Render's label and help; there is no Static Site section, and `#static-site` lands on the row. Redirects/Rewrites and Headers are pages of the service's sidebar.
- A command row (Build, Pre-Deploy, Start, Docker and a cron job's Command) keeps a stored command's line breaks (`ShellCommandTextarea`, [w3-routine/304](../../.pm/w3-routine/blocked/304.md)): Enter saves and Shift+Enter adds a line. A command of one line looks and saves as in Render's row, which is a single-line input (its bundle, 2026-12-28); what Render does with a stored command of several lines was not tried.
- The notification row reads Render's label and help for a cron job and for a service.

Kept as bex's own, each on its existing item: a card heading on every section but Delete or suspend.

## What bex does (w1/m1200, w1/293, w1/302)

- **Delete or suspend** (`delete-or-suspend-section.tsx`, `delete-service-row.tsx`, `suspend-service-row.tsx`): a bare `inline-flex flex-wrap gap-4` group. **Delete _Type_** is the destructive button with a trash icon; its dialog is titled the same and reads Render's two sentences (the name in bold), then "Type `sudo delete <type> <name>` below to confirm." over a "Sudo Command" input labelled for screen readers only, with **Cancel** and **Delete _Type_**. A failure reads in the dialog, Render's "Unable to fully delete the service. Try again?" unless the server names a reason (the admin-only reason in a protected environment). A delete lands on the service's project, or the services list when it has none. **Suspend _Type_** is a ghost button in the destructive colour with a pause icon and Render's tooltip, "You will not be billed for suspended services."; its dialog is titled **Suspend _Type_**, reads "Please confirm you would like to suspend **_name_**." and waits for `sudo suspend <type> <name>`. **Resume _Type_** is a secondary button with a play icon that resumes on the click. Neither is drawn while billing holds the service with no crash loop beside it, in the loading frame too. A service a Blueprint manages opens its delete dialog on Render's warning (`blueprint-managed-warning.tsx`), as a managed Postgres database and Key Value instance do. The phrases match as Render's do (`sudo-command.ts`), and bex-api still gets the exact phrase (w1/294). A button the role or a protected environment forbids is drawn disabled with the reason in its tooltip. A protected environment's server-issued phrase replaces Render's in the same dialog when the server asks. Toasts read Render's "**_name_** has been suspended." / "has been resumed." and their error sentences.
- **No permission** (`no-permission-card.tsx`): a member whose role is known to lack `can_create` (a Contributor, a Viewer or a Billing member, [ADR024](../ADR024-members.md) § No settings) sees, in place of each of Build (or Image) and Deploy, a card holding only its title, **Build & Deploy** (**Deploy** for an image-backed service), and a lock whose tooltip carries the role's reason. **Custom Domains**, **Networking** and, on a paid plan, **Maintenance Mode** are the same card under their own names (`noPermissionCardTitleKey` in `settings-sections.ts` is the one list). General, Edge Caching, Notifications and Health Checks keep their rows, held, with the reason under each. While the role is still checked, the rows are drawn held, as before. Once the role is known the loading frame draws the same cards and reserves the reason's line under each held row. A Developer in a protected environment sees the card for **Networking** and, on a paid plan, **Maintenance Mode**, whose tooltip reads "This action is limited to admins.": the service's own `update_ip_allow_list` and `toggle_maintenance_mode` decisions choose it (`use-no-permission-card.ts`), read before the page mounts (`service-settings-prefetch.ts`), and rows are drawn held while a decision is unknown or its check failed.
- **Publish Directory**: a row of Build after Build Command (`PublishDirectoryRow`), with Render's label "Publish Directory" and help, its three examples as inline code, its `<rootDir>/` prefix, its validation and a save that republishes. bex links no static site to a build source (`buildSourceLinkTypes` in `lego/backend/internal/apps/build_sources.go`), so the row never follows a Build Source row.

Left different, filed: Resume stays live while a suspended service's payment method is removed, a state bex does not have yet ([w1/306](../../.pm/w1/blocked/306.md)).
