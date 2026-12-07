# Render's project page: one section per environment

Read 2026-11-26 for w1/m682 from Render's public dashboard bundle (entry `index-D5V4ZgbE.js`, read without sign-in and never executed), and from [render.com/docs/projects](https://render.com/docs/projects). It is the record w1/m682 (the project page) built from, and the one w1/m683 (environment settings), w1/m684 (the New menu) and w1/m685 (Move Services) start from. It supersedes the July walk's "one selected Environment" ([dashboard-walk/workspace.md](dashboard-walk/workspace.md#populated-project-comparison--2026-07-17)): Render has since replaced that layout.

**Evidence.** Chunk hashes change with every Render deploy, so find the code by the strings quoted here: the `Project-*.js` chunk (the page, its sections, the New menu, the Move Services modal, the environment's ••• menu), `page-templates-*.js` (the header and its paywall), `urls-*.js` (the URL builders) and the entry `index-*.js` (the route table and the environment settings page). Neither `Project-*.js` nor the header imports Render's `featureflags` hooks: every Render workspace has this page.

## The page

- `/project/:projId` draws Render's header over `x.environments.map(…)`: **every environment of the project, in the project's order, each a `section` of its own**. There is no environment picker and no project-wide resource table.
- A project with exactly one environment shows an **Add environment** card (a wide button with a `New` icon) under it, which opens the new-environment modal.
- After creating an environment the page outlines the new section for two seconds (`onCreate` sets the focused id, then clears it after `$=2e3`).

### The header (`page-templates`)

- A `Project` eyebrow (`type-mono-01-caps text-faint`).
- The project's name as the `h1`, inside a link to `${projectSettings(id)}?edit=name` with a `Settings` (gear) icon and `<span class="sr-only">Edit project name</span>`.
- **Add environment** (`kind: secondary`, a `New` icon) on the right. It opens the new-environment modal, unless:
  - the caller lacks `createEnvironment`: the button is disabled, with the permission's message in a tooltip;
  - the project is at the plan's environment limit (`environments.length >= limit`, the tier's `projectEnvironments`, unlimited from Pro): the button carries a count badge `<count>/<limit>` and opens Render's paywall popover instead: title `Get more environments with <tier 2 title>`, description `Upgrade to get unlimited environments and all <tier 2 title> plan features.`, a Pro badge, and the buttons `Upgrade` (to `/billing/update-plan`) and `Learn more` (to `/docs/projects`).
- Project Settings opens its Name card editing for `?edit=name` ("Project Name — A unique name for your project").

### One environment's section (`Project`)

- `<section>` whose header is the environment's name as an `h2`, followed for a protected environment by the `ProtectedEnvironment` icon (`aria-hidden`), and, under it, the description `Protected environment`.
- One row: the counted switcher on the left; on the right the static-IP badge link (only when the environment has dedicated static IPs) and the environment's ••• menu.
- **The switcher** (`ContentSwitcher`, size small) has three options: `All (<n>)`, `Services (<n>)` and `Env Groups (<n>)`. Services counts `services`, `databases`, `redises`, `workflowServices` and `sandboxGroups`; Env Groups counts `envGroups`; All is their sum. Counts are the section's own, before search. The choice is kept **per environment** in `localStorage`, as one JSON object from environment id to choice; an unreadable or unknown stored value falls back to All.
- **The search** under it: placeholder `Search resources in <env>`, matching each row's name (and its id when the query looks like one). It filters only its own section.
- With All or Services chosen:
  - when the environment has resources, its resource table (`ServicesForUserList`, with selection and Move), then a trailing `New` row that opens the New menu when the caller may create here;
  - when it has none, the empty state (below).
- With Env Groups chosen and no env groups: `This environment has no env groups.`, with a create link.
- With All or Env Groups chosen and env groups present: the Env Groups list table with its `environment` column hidden (Name, Env Vars, Secret Files, Updated).
- A search that matches nothing shows the search's no-results state.

### The empty state

- Title `<env> is empty` (an `h3`).
- Body `Kickstart your environment by creating a new service or by moving an existing one.` when the workspace has any resource (services, Postgres, Key Value, workflows, sandbox groups), else `Kickstart your environment by creating a new service.`
- Buttons `Create new service` (primary, to `/project/<id>/environment/<envId>/new`) and, only when the workspace has a resource, `Move existing services` (secondary, opens the Move Services modal). Each is disabled with the permission's message (`createEnvironmentResource`, `moveEnvironmentResources`) for a caller who may not.
- While the workspace's resources load, a spinner holds the state's height (`min-h-[19.75rem]`).

### `/project/:projId/environment/:envId`

- The same page. The named section scrolls into view (`scrollIntoView({behavior: "smooth", block: "start"})`) and is outlined (`outline outline-1 outline-offset-8 outline-status-highlight`, fading with `motion-safe:transition duration-500`).
- After two seconds the outline clears, and the user's next scroll replaces the address with `/project/:projId` (`history.replaceState`, only while the path is still the environment's).
- An id that names no section outlines nothing.

## For w1/m683: the environment's ••• menu and settings page

Read in full for w1/m683 (2026-11-27) from the same bundle: the menu in the `Project` chunk, the page (`eV`'s environment branch) and its cards in the entry chunk.

- **The ••• menu** (`OverflowMenu`, bottom-right), on every section:
  - `Block cross-environment connections` with `Prevent private network traffic from crossing the environment boundary.` and a toggle, shown only when `updateEnvironmentIsolated` is allowed or denied for the tier. Below Pro the toggle is disabled, with a Pro badge whose popover reads `Upgrade to unlock this feature` (`Upgrade` links to the change-plan page). Toggling opens the isolation dialog below; on success it toasts `Cross-environment connections allowed|blocked for <env>.`, and a refusal stays in the dialog.
  - `All settings`, to `/project/<id>/environment/<envId>/settings`.
- **The route** is `/project/:projectId/environment/:environmentId/:environmentPage`: `settings` draws the page, any other page navigates to `/project/<id>`. The title is `<project> / <env> / Settings`, the breadcrumbs Project › Environment, the back link `Environment` (to the environment's URL), with the sidebar's Overview open.
- **The page** (`Environment settings`, sections in a side list; the anchors are the card titles' slugs: `#permissions`, `#cross-environment-connections`, `#dedicated-ips`, `#networking`):
  - **Name** — `A unique name for your environment`; Edit (disabled with the permission's message for a member who may not), then Cancel / Save (Save off until the name changes); `Environment name is required`, `Name is already used by another environment in this project`, else `An error occurred while updating the environment. Please try again.`
  - **Permissions** — `By default, all team members can delete and suspend resources, move services, and manage database networking.` and `If marked as a protected environment, only admins can delete and suspend resources, move services, and manage database networking.`; radio `Default` (`For staging and development`) / `Protected` (`Best for production`), Edit / Cancel / Save. Saving while the saved value is Protected first asks `Remove restrictions`: `Removing restrictions for the <env> environment will allow all team members to perform destructive actions. Are you sure you want to do this?`, `Yes, remove restrictions`. Below Pro the card is disabled with `Protected environments and team collaboration are available on the Pro plan.` and Upgrade. Shown only when `updateEnvironmentProtected` is allowed or denied for the tier.
  - **Cross-Environment Connections** (side-list title `Connections`) — `Prevent private network traffic from crossing the environment boundary, while allowing traffic between services in this environment.` and `Services in this environment will not be able to communicate with Render services outside of it.`; radio `Allowed` (`Default for new environments`) / `Blocked` (`Recommended for production environments`). Save always confirms in the isolation dialog: title `Restrict connections` or `Remove restrictions`, description `Confirm you want to isolate connections for <project / env>`; restricting says `Block private network traffic to and from your Render services outside this environment. This may disrupt services that rely on cross-boundary traffic.`, `Existing open network connections will not be affected. Restart services in this environment to ensure all existing connections are closed.` and `Are you sure you want to do this?`; removing says `Private network traffic to and from your Render services outside this environment will no longer be blocked.` and the question; the buttons are Cancel and `Restrict connections` / `Yes, remove restrictions`. No toast. Below Pro: disabled with `Block cross-environment connections by upgrading to the Pro plan.` and Upgrade.
  - **Environment Groups** — `New Env Group` (to `…/environment/<envId>/new/env-group`, disabled with the permission's message), a `Search Environment Groups` search, `No environment groups found`, and the env groups table without its Environment column.
  - **Dedicated IPs** — the environment's dedicated static IPs (not on Hobby).
  - **Networking** — the shared inbound IP rules editor, or a `Networking` card with the plan's message below the plan.
  - **Delete Environment** — `This environment, including its services, will be permanently deleted. This action cannot be undone.` and `Delete environment`; for a project's only environment, an informative notice `This environment cannot be deleted as projects require at least one environment. Consider deleting the project instead.` (`project` links to Project Settings) and the button disabled. The sudo modal is titled `Delete environment`, asks for `sudo delete environment <name>` and says `This environment will be permanently deleted, along with all of its services. To keep any services, please move them out of the environment first.` On success: `Deleted environment <env> successfully.` and the browser goes to Project Settings. A server error matching `project contains only this environment` reads `Cannot delete the last environment in a project. You can still delete the entire project.`; any other `Couldn't delete environment. Please try again in a bit. Sorry!`. The form sends GraphQL `mutation deleteEnvironment($id: String!) { deleteEnvironment(id: $id) }` (the `environment-*.js` chunk), and the match is the regular expression `/project contains only this environment/` on that mutation's error (re-read 2026-12-04 for w1/181, entry `index-uNvfmGEn.js`). A member who may not delete it sees an `Environment Deletion` card with the permission's message instead.

## For w1/m684: the New menu and the environment create URLs

Re-read for w1/m684 (2026-11-27) from the same bundle.

- **One trigger.** The `Project` chunk draws the menu once: a full-width, 48px `New` row under the resource table, only while the environment has resources and the caller has `createEnvironmentResource`. `Add services to environment` is the component's default label, which that one call replaces, so **no Render page shows it**. The switcher row holds only the static-IP link and the ••• menu. An empty environment has its empty state instead of the row.
- **Items**, under one `Create new` header: Static Site, Web Service, Private Service, Workflow, Sandbox Group (Beta), Background Worker, Cron Job, Postgres, Key Value and `Env Group`. The environment menu drops the create list's own dividers; the one divider follows Env Group. Then `Move existing services` and, when the environment holds a service, datastore or workflow, `Generate Blueprint` (navigating with `source: "project environment menu"`).
- **Gates.** Without `moveEnvironmentResources` the create and move items are disabled with a `Protected` icon; Generate Blueprint follows `createBlueprint`. At the plan's service limit the row is disabled with a `<limit>/<limit>` badge and opens the paywall `Create more services with a Pro plan`, `Upgrade to create unlimited services and all Professional plan features.`, with Upgrade and Learn more. Both strings were the same on 2026-12-04 (w1/183), when render.com/pricing named the plans Hobby, Pro, Scale and Enterprise: Professional is the Pro plan's former name, which the paywall's body still uses and its URL keeps (`/billing/update-plan?plan=professional`).
- **No env groups.** The Env Groups view's `This environment has no env groups.` has the body `Environment groups are collections of environment variables and secret files that you can share across multiple services within <env>.` and a `New Environment Group` button.
- **The chooser** (`…/environment/<envId>/new`, `NewResource`), titled `Add new service / <project> / <env>`: `Create a new Service`, whose last word becomes the type under the pointer, `Select the type of service you'd like to create`, and one card per type with its icon, name, description and a link such as `New Static Site`. `/new` is the same page outside an environment.
  - Re-read 2026-12-04 for w1/183 (the entry's `SK` cards): the links read `New Static Site`, `New Web Service`, `New Private Service`, `New Worker`, `New Cron Job`, `New Postgres`, `New Key Value Instance` and `New Sandbox Group`. Each card's `data-item-title` is its link without `New `, and that is the word the heading takes, so `Worker` and `Key Value Instance`. The Private Services card ends `accessible only from your other Render services.`
- **New Environment Group** (`NewEnvGroup`): Group Name, Environment Variables with one empty row, Secret Files and `Create Environment Group`; no environment or service picker. From an environment it creates the group there and goes to the environment's URL; from `/new/env-group` it creates a workspace group and goes to `/env-groups`. A project or environment it cannot read goes to `/`.
- **Routes** in the entry chunk, after `/project/:projId/environment/:envId`: `/new`, `/:serviceTypeSlug/new`, `/new/database`, `/new/redis`, `/new/env-group`, `/sandbox-group/new` and `/select-repo`. `/new/:serviceTypeSlug` is only a breadcrumb pattern. An aliased or unknown slug goes to the create page **outside** the environment (`/new/database`, `/new`).
  - Re-read 2026-12-04 for w1/183 (entry `index-N7T1WV1W.js`). One loader, `NK` calling `MK` over the `jK` table, serves `/:serviceTypeSlug/new` at the workspace, in a project and in an environment. It renders a service type's own slug. Another case of one it rewrites in place, in the environment, with the query kept (`/WEB/new` → `/web/new`). Any other name returns `jK`'s page (`background-worker` `/worker/new`, `blueprint` `/blueprint/new`, `postgres` `/new/database`, `env-group` `/new/env-group`, `kv` `/new/redis`) or `/new`, with no query.
  - No route draws `…/new/:serviceTypeSlug`, so such a URL falls to the root's `*` route, which draws the home page at that URL.

## For w1/m685: the Move Services modal

Re-read for w1/m685 (2026-11-29) from the same entry chunk: the modal and its picker in `Project`, the multi-select in `MultiSelect-*.js` and `multi-select-utils-*.js` (react-select), and the move and its toast in `submit-*.js`.

- **Head.** Title `Move Services`, description `Move the following services into my <environment badge> environment.`; the badge has the environment's icon and opens its URL in a new tab. A click outside does not close the modal.
- **The field.** `Services`, a multi-select with the placeholder `Search services to move…`.
  - It opens on a click, typing or an arrow key, not on focus. Choosing one keeps it open and takes it out of the list. Escape closes the list, not the modal.
  - **Candidates:** every service, Postgres, Key Value, workflow and sandbox group of the workspace that is not in this environment, the same project's other environments included. Three placeholder rows show while they load.
  - **Order:** `Ungrouped services` first, by name, then each project by name, its resources by environment and then by name (a numeric collator).
  - **Each option** shows its icon, its name and, on the right, its environment.
  - **Each chosen chip** has the tooltip `From <project> / <environment>`, or `Ungrouped`. The options have none.
  - **Search** matches names with fuzzysort (threshold 0.4), ignoring the spaces and slashes typed, or a whole id.
  - **Nothing to list:** `No available services`, or `No services matching "<query>"`.
- **Submit** reads `Move service`, or `Move <n> services` for two or more, and is disabled with none.
- **The move** is one mutation, `changeEnvironmentForResources(resourceIDs, environmentID)`. On success the modal closes and a toast says `Moved <resource | n services> into the <env> environment of <project>.`, with a lone resource and the project linked.
- **An error** shows `An error occurred.` with `Error: <message>`, and the selection stays. The message is `Couldn't move service. Please try again in a bit. Sorry!` (`services` for several), or, when the server answers `cannot move service out of environment with linked env groups`, `Cannot move service with linked environment groups. Consider creating a new service instead.`
- **Where Render moves things out.** The action bar's Move (entry chunk) offers, on a `/project/…` page, the workspace's name above the projects, which ungroups the selection: `Moved <…> out of <project>.` An env group moves from its own page: Manage, then `Move group`, to another environment or to the workspace. Re-read 2026-12-04 for w1/177 (entry `index-uNvfmGEn.js`): the `EditableEnvGroup-*.js` header's `Manage` dropdown lists `Move group`, `Clone group` and `Delete group`, and the section draws its env groups table with only `hiddenColumnKeys` and `envGroups`, so no env group is ever in the action bar's selection.

## For w1/m686: a workspace's first resource

Re-read for w1/m686 (2026-11-29) from the same bundle: the hook in the entry chunk (`My project`, `Production`, `autoGenerateProject`), its callers, and the query in `owner-*.js`. On that day Render served the same entry chunk, with the query in it. No feature flag is read on the way, and render.com/docs does not describe the behavior.

- **The query** is `firstServiceCreationCompleted($ownerId: String!)`, a Boolean. The bundle does not say what Render's server counts. All the forms below share one answer, so a first Postgres or Key Value must count too.
- **When it applies.** The answer is exactly `false`, the projects have loaded, and there are none. The form reads both when it opens, and does not read them again before it submits.
- **Who uses it.** One form serves web, static and private services and workers (`NewServiceSourceCode`). Cron jobs, Workflows, Postgres and Key Value have their own. A Postgres recovery uses the Postgres form.
- **The fields.** The service, cron job, Postgres and Key Value forms leave out their Project and Environment fields while the answer is `false` and no project is known. While the projects load, the fields are left out too.
- **The submit.** After the plan's paywall and the payment check, and only when no environment is chosen, the form creates the project `My project` with one environment, `Production`. It puts both in its own fields, reads the projects again and creates the resource in that environment. Once made, the project is reused for as long as the form is open, so a retry makes no second one.
- **Failures.** The project and the resource are created in one `try`, so when the project is refused, the resource is not created. When the resource is refused, the project stays. A reloaded form then shows its fields, because the workspace has a project.

## For w1/m764: the row menu's Move

Read 2026-12-04 for w1/m764 from Render's public dashboard bundle, without signing in and never executed. The HTML loads the entry `index-uNvfmGEn.js` and maps each chunk name the entry imports to the file served (an import map in the HTML: `submit-DqGCy0z5.js` is served as `submit-CuOF6bws.js`). The row menu is in the entry, found by the Generate Blueprint navigation's `source: "table row menu"`; its Move panel is `OverflowMove` (its `displayName`), and the picker it shares with the action bar's Move is found by `selectUngrouped`. The projects query is in `project-*.js` (`query projects($filter: ProjectFilterInput!)`), the move in `environment-*.js` (`changeEnvironmentForResources`), and the toast and the error words in `submit-*.js`.

- **The item.** The service, Postgres and Key Value row menus have `Move` after Settings, left out under `disableMove` (a Blueprint's Resources). It is disabled, with the Protected icon, without the row's `moveEnvironmentResources` permission.
- **A panel, not a submenu.** `Move` keeps the row menu open and opens a panel beside it (`OverflowMove`), which reads the workspace's projects (`id`, `name`, and each environment's `id`, `name`, `protected` and `moveEnvironmentResources` permission) cache-and-network. A spinner shows while they load, and an error state if the read fails.
- **First the projects.** On a `/project/…` page only, the first item is the workspace, by its name with the Sharing icon (`No project` when the name is unknown), above a rule; choosing it ungroups the resource. Then the heading `Projects`, `Create new project` (at the plan's limit, disabled under `Project limit reached`: `Your current plan is limited to <n> projects. Upgrade to create more.`), and each project with its icon and a `›`.
- **Then its environments.** Choosing a project shows a back item (`‹` and the project's name), the heading `Environments`, `Create new environment` (or `Environment limit reached`), and the project's environments in the project's order. The one the resource is in is left out. A protected one has the lock icon (`Protected environment`), and one the caller may not move into is disabled, with the permission's message as its tooltip. The chosen one has a check.
- **The footer.** `Close`, and `Move service` (`Move <n> services` from the action bar), disabled until an environment or the workspace is chosen.
- **The move.** Into a protected environment, a service that uses a Build Source is confirmed first (`The following service will be moved to the <environment> protected environment.`, with a warning that it `can’t be fully protected because it’s using a Build Source`). Otherwise it is one `changeEnvironmentForResources(resourceIDs, environmentID)`, with `""` for the workspace.
- **The toast.** `Moved <name> into the <environment> environment of <project>.`, or out of a project `Moved <name> out of <project>.` (`Moved <name> to be ungrouped.` when the project is unknown). After New project or New environment: `into a new project, <project>` or `into a new environment, <environment>`. An error toast shows the server's message, `Couldn't move service. Please try again in a bit. Sorry!`, or, for linked env groups, `Cannot move service with linked environment groups. Consider creating a new service instead.`
- **New project and New environment** close the panel and open Render's New Project or New Environment modal with the resource, which moves it there once made.

## For w1/191: an env group and the services it links leave an environment together or not at all

Read 2026-12-05 for w1/191 from Render's public dashboard bundle (entry `index-N7T1WV1W.js`, `submit-*.js` and `EditableEnvGroup-*.js`, read without signing in and never executed), and found by the strings below.

- **The server's words.** The entry's list of server errors shown as they are holds `cannot move service out of environment with linked env groups` and `cannot move env group out of environment with linked services`, with workflow variants of each. So Render's backend refuses both moves.
- **A service.** `submit-*.js` sends `changeEnvironmentForResources(resourceIDs, environmentID)` and maps the first to `Cannot move service with linked environment groups. Consider creating a new service instead.` (Move Services, the action bar's Move and each row's Move, as read above).
- **An env group.** `EditableEnvGroup-*.js`'s Move group sends `updateEnvGroup(id, patch: {environmentId})`, `environmentId` empty for the workspace, and maps the second to `Cannot move environment group since it has linked services in this environment. Consider cloning the environment group into the environment instead.` as an inline error on its form. Any other failure reads `We’re sorry. We weren’t able to move this environment group. Try again?`.
- **Not read.** Render's public API was not probed: its REST status and body for these refusals, whether a workspace group holds a service, whether one request that moves a service and its group together is refused, and what a Blueprint sync does ([w1/248](../../.pm/w1/248.md)). The pinned spec (`render-public-api-1.json`) lists 400 as the only refusal of `POST` and `DELETE /v1/environments/{id}/resources`, which move both kinds.

## What bex does (w1/m682)

The dashboard's project page draws this page, with these differences:

- **Every project resource is in one of its environments**, as on Render ([w1/m764](../../.pm/w1/blocked/m764/README.md)), so the page has only its environments' sections. A resource that a read still returns in the project but in none of its environments is not drawn.
- **Plan.** bex's environment limit is Hobby's two (ADR030); the paywall's Upgrade opens Render's plan page on Pro, `/billing/update-plan?plan=professional&next=<page>` (w3-routine/m708), and Learn more opens bex's projects and environments docs.
- **Old links.** `?env=<id>` redirects to the environment's URL, and `?q=` and `?kind=` are dropped. An id the project has no environment for, the retired `unassigned` included, lands on the project's page.

## What bex does (w1/m683)

The section's ••• menu and `/project/<id>/environment/<envId>/settings` are Render's, as read above, with these differences:

- **Who sees what.** Render's permission levels become bex roles: Permissions, Connections and Networking (and the menu's toggle) show only to an Admin, the one role bex-api lets change them; Name and the delete card follow `can_create`, and deleting a protected, isolated or IP-restricted environment needs an Admin.
- **Plans.** Isolation is Pro and higher and inbound IP rules Scale and higher (ADR030); an already isolated environment can always turn it off, and below Scale the rules stay listed with Render's reset to allow all. Protection has no plan gate on bex (w1/180).
- **No Dedicated IPs card**: dedicated IPs are a recorded non-goal.
- **Delete.** The dialog adds that the environment's env groups are kept (bex detaches them). bex-api does not refuse deleting a project's last environment; the dashboard does (w1/181).
- **Other environment pages**: one path segment, as Render's `:environmentPage`; a deeper path gets the not-found page.

## What bex does (w1/m684)

The New row and its menu, the create URLs, the chooser and the New Environment Group page are Render's, as read above, with these differences:

- **Reasons.** A non-Admin in a protected environment reads the reason under the menu's `Create new` header, beside Render's protected icons. A Viewer has no New row, as on Render.
- **No Workflow** (a non-goal), and Sandbox Group is in every workspace's menu, where Render's is behind its `sandboxes` flag.
- **Sandbox Group** opens `NewSandboxGroupPage` directly at `/project/<id>/environment/<envId>/sandbox-group/new` with the project and environment chosen (w3-routine/156).
- **Slugs** are Render's since w1/183: a service type's own slug, in any case, opens its page in the environment, an alias its page outside it (`…/postgres/new` on `/new/database`), and any other name `/new` (`environmentSlugCreatePath`). The query and hash follow Render's loader since w1/244: another case of a type's own slug keeps the query (`…/WEB/new?x=1#h` → `…/web/new?x=1`), and an alias or unknown name opens its page bare ([w1/244](../../.pm/w1/done/244.md)). `…/new/<type>` has no route, as on Render, and draws the home page (`routes/$.tsx`). An environment the project does not have lands on the project's page.
- **The chooser** serves both `/new` (`routes/new.index.tsx`, w3-routine/154) and `/project/<id>/environment/<envId>/new`. Its links and the heading's words on hover are Render's in all eight languages, `New Worker` and `New Key Value Instance` included (w1/183). The Private Services card says `your other bex services`, with bex's name where Render's names Render, as bex's other copies of Render's words do.
- **The paywall** counts the workspace's listed services against Hobby's 25 (ADR030), and its Learn more opens bex's pricing page. Its title and body both name the plan Pro, the name bex's plans and Render's plans page give it, where Render's body keeps the former name, `all Professional plan features` (w1/183).
- **Env groups.** The page keeps bex's Generate, `.env` import and row editors. A service's Environment page keeps its quick-create dialog, which links the new group to that service; the list and the environment settings page use the page. A `?new=env-group` link to the list (w3-routine/m705) redirects to it.

## What bex does (w1/m685)

The Move Services modal is Render's, as read above, from both entries, and the Manage resources checklist is gone. Each of its jobs that Render has too has Render's control: the modal brings resources in, sandbox groups included; each row's Move (Render's project and environment menu since w1/m764) and the toolbar's Move take them out; and an env group moves from its own page, the only place it moves, since the env groups table has no checkboxes, as on Render (w1/177). Every project resource is in one of its environments ([w1/m764](../../.pm/w1/blocked/m764/README.md)). The toolbar's Move had no way out of a project, so it now offers the workspace on a project's page, as Render's does. The differences:

- **A refusal is per resource.** What can move moves, and each refused resource stays chosen with its own reason (`<name>: <reason>`), because the refusal depends on the environment it leaves. Render's one mutation moves all or none. Only a failure that moved nothing reads `Error: <message>`.
- **Full replacement.** The modal uses bex's `setEnvironment*` writes, which replace a whole member list. It first reads where everything is, and writes nothing when it cannot. A member another session added after the page was read is therefore kept. It writes each kind once per source environment, and after a write that failed it reads the members again before the next. A last read settles any write whose answer was lost.
- **Env groups left behind.** A service that an env group in its environment links is refused, as on Render, since w1/191 ([below](#what-bex-does-w1191)). Before that bex moved it after a confirmation (w4/m238).
- **Where the keys are.** The option the arrow keys are on also has bex's focus ring (the tint alone is too faint), and the pointer's has only the tint.
- **Search** has fuzzysort's two main rules: a name that contains the text, and one that has its letters in order, each next to the last or at the start of a word. It keeps no score, so a match deep in a long name is listed here and not on Render.
- **No Workflow** (a non-goal), and the modal cannot be closed while it moves.
- **The toolbar's Move** shares `OverflowMovePanel` with each row's Move since w2/m814 ([below](#what-bex-does-w1m764)), opening the two-step Projects → Environments panel across all workspace projects with inline `Create new project` / `Create new environment`, plan-limit upsells, and Build Source protected-environment confirmation.

## What bex does (w1/m686)

The seven create forms follow the rule above. Their Postgres and Key Value loading frames follow it too: they leave the Project row out when the form does. An environment's create URL keeps its row and its choice. REST, MCP, the CLI and Blueprints create resources as before. The differences:

- **What counts.** A service of any type, a Postgres or a Key Value, from any surface (a Blueprint included), once its create has succeeded, and after it is deleted. A build source, sandbox group, bucket, env group or project does not count. The record is `tenants.first_service_created` (migration 0358). Any member can read it, over GraphQL only, as on Render.
- **Existing workspaces answer true.** Nothing durable records what a workspace created and then deleted, so every workspace from before the migration answers true, including one that never created anything. Their forms are unchanged.
- **A missing record is repaired.** A create never fails because its record did not. When the record is false, the read also checks what the workspace holds, and saves true if it finds a resource. A read that fails is an error, never false, and the form then shows its row.
- **The form checks again when it submits.** If the workspace has gained a resource or a project since the form opened, it makes nothing. If `My project` with `Production` is there by then, the resource goes into it. Otherwise it is created outside any project, as with the row's default. It reads the record before the projects, so it also sees a project that another form made, with its resource, between the two reads. Render uses what the form read when it opened.
- **Two first creates at the same moment make one project.** Project names are unique in a bex workspace, so one `createProject` is refused as a conflict. That form finds the other's `My project` / `Production` and creates its resource there. Render's forms do nothing about this, and the bundle does not show what its server does with the second name.
- **After a refusal.** The row comes back once the resource is refused, with `My project` / `Production` chosen. Render fills its fields before it creates the resource, so they can appear while that request runs. If the project was made but its environment could not be read, the next submit finds and uses that project.
- **No Workflow** (a non-goal). A Postgres recovery is never a first resource, because its source database is in the same workspace.
- **Payment before the project ([w1/192](../../.pm/w1/done/192.md)).** Render's form runs its paywall and payment checks before it makes the project, and bex-api decides payment on the create itself. So the form first sends the same create as a dry run (`dryRun`), which bex-api refuses for payment exactly as it refuses the create (w8-routine/045). A refusal opens the payment dialog: closing it makes nothing, and paying lets the submit make `My project` / `Production` and create the resource there. Any other refusal of the dry run is left to the create, after the project is made, where Render's form meets it too. Telemetry counts the dry run as `CreateServiceDryRun` (or `CreateDatabaseDryRun`, `CreateKeyValueDryRun`), never as a creation.

## What bex does (w1/m764)

Each service, Postgres and Key Value row's Move — and since w2/m814 the selection toolbar's bulk Move — opens Render's two-step `OverflowMove` panel (`OverflowMovePanel`) on the Overview, in a project's sections, and in each resource list. Nothing in the dashboard writes a project's member list to add a resource. Every project resource is in one of its environments: the project page has no `Unassigned` section and Move Services' list no `Unassigned` label.

Since w2/m814 (2026-12-07), the previous w1/m764 differences are closed:

- **Two-step panel with explicit Move button.** `Move` opens `OverflowMovePanel` (`Projects` → `‹ <project>` + `Environments` → `Close` / `Move service` or `Move <n> services` footer); selecting an environment or workspace checks it without mutating until the footer button is clicked.
- **Current environment omitted.** The environment holding the resource (or all selected bulk resources) is omitted from its project's environment list.
- **Inline `Create new project` and `Create new environment` with plan caps.** Both close the panel and open the creation modal bound to the pending resource(s), moving them automatically upon creation with Render's `into a new project, <project>` / `into a new environment, <environment>` toasts (and preserving the created target in cache if a follow-up move refuses). At Hobby's 2-environment cap `Create new environment` is disabled under `Environment limit reached` with Render's limit copy and Upgrade link (`Project limit reached` is wired the same way whenever a plan caps projects; current plans allow unlimited projects per ADR030).
- **Build Source protected-environment confirmation.** Moving one or more Build-Source-linked services into a protected environment opens Render's confirmation dialog naming the services and protected environment with the Build Source protection warning before mutating.
- **Workspace fallback and ungrouped toast.** Unknown workspace names render `No project`, and ungrouping from an unknown project toasts `Moved <name> to be ungrouped.`.
- **Env groups left behind.** A service that an env group in its environment links is refused with Render's words (`Cannot move service with linked environment groups. Consider creating a new service instead.`, w1/191).

Remaining differences:

- **Who may move.** Move is disabled with the role's reason for a role without `can_create`, which bex-api checks. A non-Admin can neither move a resource out of a protected environment nor into one (w3-routine/m281): Move, or that environment, is disabled with the reason. Render reads each environment's `moveEnvironmentResources` permission.
- **Per-resource bulk outcomes.** Bulk moves run through `useMoveServices` (grouping by source environment and retrying around linked-env-group refusals), deselecting moved rows and leaving refused rows selected for a one-click retry, whereas Render's single mutation is all-or-none.

## What bex does (w1/191)

bex-api refuses both moves with Render's server words, and the dashboard shows Render's sentences for them. w4/m238's confirmation before a move that left a linked group behind is gone.

- **A service** does not leave an environment while an env group scoped to that environment links it: `SERVICE_MOVE_LINKED_ENV_GROUPS`, `cannot move service out of environment with linked env groups`, with `serviceIds` and `envGroupIds`. Every placement write checks it inside its transaction (`store.placementDiffAround`): an environment's add, removal and full list, and a project's list. That covers REST `POST` and `DELETE /v1/environments/{id}/resources` and the `…-links` lists, GraphQL `setEnvironmentServices` and `setProjectServices`, and MCP `update_environment` and `update_project`. A workspace group holds no service.
- **An env group** does not leave its environment, for another one or for the workspace, while a service in it links the group: `ENV_GROUP_MOVE_LINKED_SERVICES`, `cannot move env group out of environment with linked services`, with `serviceIds` and `environmentId`. It is checked before `ENV_GROUP_MOVE_INCOMPATIBLE_SERVICES`, which still refuses a move into an environment while a linked service is elsewhere. That covers REST `POST` and `DELETE /v1/environments/{id}/resources` and `PATCH /v1/env-groups/{id}/environment`, GraphQL `moveEnvGroup` and `setEnvironmentEnvGroups`, and MCP `move_env_group` and `update_environment`.
- **REST answers 400**, the only refusal Render's spec lists for these writes, with Render's error body. GraphQL and MCP carry the code.
- **Both in one request** are refused: the service is judged with its group still where it is, so `POST /v1/environments/{id}/resources` naming both moves neither.
- **The dashboard.** Move Services, the toolbar's Move and each row's Move ask nothing first and show `Cannot move service with linked environment groups. Consider creating a new service instead.` when bex-api refuses. In Move Services a refused service stays chosen with that reason, and the others its write named are sent again without it, so they move. An env group's Move group shows `Cannot move environment group since it has linked services in this environment. Consider cloning the environment group into the environment instead.` under `Couldn't move the group`, in a toast where Render shows it on its form.
- **Blueprints** keep moving a service and its env group as before: a sync moves the services first, so a group the file moves along follows. A sync that moves only a group out of its environment while a linked service stays is refused with `ENV_GROUP_MOVE_LINKED_SERVICES` at plan and apply. One that moves only the service still leaves its group behind ([w1/248](../../.pm/w1/248.md)).
