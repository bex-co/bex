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
| 8 | Edge Caching | web service |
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
   - Publish Directory (a static site).
   - Git Credentials (a repo-backed service; bex has none, `#GIT-WORKSPACE-OWNED` in `.pm/DO_NOT_DO.md`).
   - Build Filters (not an image-backed service).

**Deploy rows, in order** (search `{title:\`Deploy\`,component:`):

1. A Docker build or an image: Docker Command ("Optionally override your Dockerfile's …"), then Pre-Deploy Command.
2. A native build that is not a static site: Pre-Deploy Command, then Start Command ("Render runs this command to start your app with each deploy."); linked to a build source, also Root Directory with the start command.
3. A static site: none of these.
4. Auto-Deploy (a repo-backed service, not a PR preview instance).
5. Deploy Hook ("Your private URL to trigger a deploy for this server. Remember to keep this a secret.", Regenerate hook), drawn `e.deployKey&&`: every server carries a deploy key.

So a static site's Deploy section is Auto-Deploy and Deploy Hook, and an image-backed service's is Docker Command, Pre-Deploy Command and Deploy Hook.

**A member without update permission** sees, for each of Build and Deploy, a card titled **Build & Deploy** (or **Deploy** for an image-backed service) holding the no-permission message, in place of the section's rows. The index still lists Build and Deploy.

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

One item, with no card heading of its own: a button group holding **Delete <Type>** (critical) and then **Suspend <Type>** (critical-ghost, tooltip "You will not be billed for suspended services."), or **Resume <Type>** while suspended. Delete opens "Delete <Type>" with the sudo command `sudo delete <type> <name>`, "All resources for <name> will stop working immediately. This action cannot be undone." Suspend opens "Suspend <Type>" with `sudo suspend <type> <name>`.

## What bex does (w1/m1125)

`dashboard/src/features/services/lib/settings-sections.ts` (`serviceSettingsSections`) lists these sections in this order, and the page, its index and its loading frame draw that one list:

- Build and Deploy are two sections for every type. A repo-backed service's Deploy holds Pre-Deploy Command then Start Command (native) or Docker Command then Pre-Deploy Command (Docker), then Auto-Deploy and Deploy Hook; a static site's holds Auto-Deploy and Deploy Hook; an image-backed service's Docker Command, Pre-Deploy Command and Deploy Hook.
- Registry Credential is a row of Build for a repo-backed Docker build, between Root Directory and Dockerfile Path (`#registry-credential` lands on it, or on Build when the build is native).
- Log Stream follows Notifications on a server's page and precedes them on a cron job's; a static site has none.
- Every type ends with one **Delete or suspend** section (`#delete-or-suspend`): its delete row, then its suspend or resume row (`#danger-zone` and `#suspend` land on them).
- A cron job lists General, Compute, Build (or Image), Deploy with Auto-Deploy, Log Stream, Notifications and Delete or suspend, with no Deploy Hook section, and its Build Filters follow Root Directory. Its hook URL keeps answering; whether it should is filed for the user ([w1/282](../../.pm/w1/blocked/282.md)); the rows that still differ are [w1/283](../../.pm/w1/283.md).
- The notification row reads Render's label and help for a cron job and for a service.

Kept as bex's own, each on its existing item: the Runtime row under Branch (Render changes a runtime from Source's Edit, w3-routine/241), the Static Site section with Publish Directory and the edge-rule pages after Deploy (Render puts Publish Directory in Build and Redirects/Rewrites and Headers on their own pages), the Port section just before Health Checks until [w1/m1128](../../.pm/w1/m1128/README.md) removes it, a card heading on every section ("Delete or suspend" included), the delete and suspend rows' own descriptions and buttons ("Delete Service", then "Suspend" or "Resume") where Render has a bare button group, and a member without permission seeing each row disabled with the reason.
