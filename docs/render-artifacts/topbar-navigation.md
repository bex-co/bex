# Render topbar navigation — research and bex decision

Reviewed 2026-07-18 against the user-supplied Render service-settings target using the repository's authenticated Render walk screenshots and Render's official [dashboard guide](https://render.com/docs/render-dashboard). The relevant retained captures are `.playwright-mcp/render-walk-service-{settings,deploys,events,logs}.png`, `.playwright-mcp/render-walk-projects.png`, and `.playwright-mcp/render-walk-workspace-overview.png` (gitignored).

## Observed Render pattern

Render keeps one topbar across workspace, project, and resource pages. It has two stable zones:

- **Context on the left.** Workspace pages name the current section (for example, Projects). Project pages name the current project. A resource page shows a clickable `Project / Environment / Service` hierarchy. Each hierarchy segment opens a switcher, so the breadcrumb is navigation rather than decorative location text.
- **Global actions on the right.** Workspace-wide Search (`⌘K` / `Ctrl+K`), `+ New`, help, and the account menu stay in the same location on every page. Search jumps directly to resources; `+ New` does not depend on first returning to the workspace overview.

The contextual left sidebar remains important and changes with scope: workspace-wide links at the root, project navigation on project pages, and service navigation on service pages. The topbar complements that sidebar by making cross-resource movement fast. Render documents both the workspace-wide shortcut and the resource breadcrumbs, and its [enhanced-navigation changelog](https://render.com/changelog/enhanced-navigation-in-the-render-dashboard) describes the same division of responsibility.

## Problems in the previous bex shell

The bex sidebar already followed Render's contextual switching, but the shared 48px header contained only the account avatar. That left several gaps:

- no visible page or resource context above the content;
- no direct switch between a service, its environment, and its project;
- no workspace-wide keyboard navigation;
- creation was available only where an individual page happened to add a button;
- the blank header consumed vertical space without helping navigation.

## Implemented bex shape

The shared `DashboardLayout` now supplies the navigation on every authenticated page:

- route-aware page labels for workspace, settings, creation, and resource pages;
- an icon that leads to where the page is listed ([the first crumb](#the-first-crumb)), then switchable Project / Environment / resource breadcrumbs on service, Postgres, Key Value, environment group and sandbox group pages, a project switcher on project pages, and a switcher on a deploy's, a Blueprint's and a webhook's crumb ([the resource switcher](#the-resource-switcher), [the other crumbs' menus](#the-other-crumbs-menus)), then the resource's open page with a menu of its pages ([the open page](#the-open-page)). A crumb's name is a link and the arrow after it opens the menu ([a crumb's name and arrow](#a-crumbs-name-and-arrow));
- lazy workspace-wide command search over pages, projects, services, Postgres, Key Value, and environment groups, opened by `⌘K` / `Ctrl+K`;
- a persistent create menu for the supported service, Postgres, Key Value, project, and webhook flows;
- help links plus the existing account menu;
- on narrow screens, the trail in a row of its own under the bar ([the trail's width](#the-trails-width)), and the sidebar trigger on a phone.

Resource search queries mount only while the command dialog is open. This keeps the persistent topbar from adding API traffic to every normal page load. The bar and the row are both 48px tall.

## A crumb's name and arrow

Read without signing in on 2026-12-30 from Render's entry chunk `index-D8BgFBVb.js` and its `Breadcrumbs` and `useDeployDetails` chunks ([w3-routine/347](../../.pm/w3-routine/done/347.md)). Nobody watched a signed-in Render session. Find the code by `hideNavigationSeparator:n.menu`.

- **The name**, with its icon, is a link to the crumb's own page. While that page is the open one it is plain text. So a deploy's crumb is text on the deploy's page and a link on its Confirm Rollback page.
- **The arrow** after it is a button of its own, named by its menu ("Switch Service"), so Tab goes from the name to the menu. It stands where the separator would, points on to the next crumb and turns down while its menu is open. The last crumb's points down and turns up. Only a crumb without a menu has a plain separator after it.
- **A create page's crumb**, "New Web Service", is always text, and its menu is "Choose a service type".

bex does the same. What is its own:

- The service types' menu does not end with Render's "Which to use?".
- Reaching the name, not only the arrow, fetches the rows' chunk and reads the deploy and Blueprint lists.

## The first crumb

Read without signing in on 2026-12-30 from Render's entry chunk `index-D8BgFBVb.js` and `Breadcrumbs-v0clClFV.js`, as the `Breadcrumbs` chunk it names answered 404 that day ([w3-routine/348](../../.pm/w3-routine/done/348.md)). Nobody watched a signed-in Render session. Find the code by `Switch page`, which builds the last crumb, and read on.

- **Every trail** starts with the open entry of the workspace's navigation, or with Projects where none is open. A trail that already starts there does not get it twice.
- **It is an icon alone**, a link whose name only a screen reader gets, at every width. It has its name in view where nothing follows it, as on Projects itself.
- **Projects** starts the trail of a project, a service, a cron job, a Postgres, a Key Value and a sandbox group, whether they are in a project or not: `Projects › orders › Info` for a Postgres in none. So does a create page's, the account settings' and an organization's. A webhook's reads `Projects › Webhooks › name`, as the Webhooks entry is open on the list alone.
- **Environment Groups** starts an environment group's, also in a project: `Environment Groups › project › environment › group`. Blueprints, Build Sources and Billing start the trails of the pages under them.

bex does the same. What is its own:

- The trail of a sandbox group in no project starts with Sandbox Groups. bex's navigation has that entry and Render's does not.
- New Automation starts with bex's own Automations entry.
- New Workspace ends with its name, as bex's other create pages do. Render's page sets no trail, so its bar has Projects alone, by name, still a link ([w3-routine/355](../../.pm/w3-routine/done/355.md)).

## The resource switcher

Read without signing in on 2026-12-30 from Render's entry chunk `index-D8BgFBVb.js` and the `OverflowMenuItem`, `menu-utils` and `ResourceIcon` chunks it imports (w3-routine/337). Nobody watched a signed-in Render session. Find the code by `Switch Service`.

- **The crumb** of a service, a cron job, a Postgres, a Key Value or a workflow has its type's icon and opens one menu, "Switch Service".
- **The rows**, each with its own type's icon: the services, Postgres, Key Value and workflows of the resource's environment. For a resource in no environment, those of the workspace that are in none, then with every sandbox group of the workspace, the ones in an environment too (`minimalSandboxGroupsForOwner` has no filter).
- **The order** is the last deploy, or the last change where there is none, newest first.
- **The lists** are read each time the menu opens. The rows of the last read stay meanwhile. A failure reads "Unable to load results. Close and reopen to retry.", and an empty list "No results".
- **The current resource** has a check mark and takes the focus as the menu opens, so the list scrolls to it and the arrow keys start from it.

bex does the same on all four of its kinds (it has no workflows). What is its own:

- The menu ends with All resources, a link to the workspace's Overview.
- When some lists were read and one failed, the rows that were read stay and one line says the rest is missing. A list the member may not read is left out without a word.
- The rows and their reads are a chunk of their own, fetched when the crumb is hovered or focused. A page load asks for neither the chunk nor the lists.

## The other crumbs' menus

Read in the same chunk on the same day ([w3-routine/342](../../.pm/w3-routine/done/342.md)). Every menu marks the current row and starts on it. A list is read each time its menu opens, and one that fails reads as the resource switcher's does.

| Menu | Rows | Order | The crumb's icon |
| --- | --- | --- | --- |
| Switch Sandbox Group | the resource switcher's for a resource in no environment, wherever the group is | last deployed or changed first | a sandbox group's |
| Switch Webhook | the workspace's webhooks | last created first | none |
| Switch Environment Groups | those of the group's environment, or all the workspace's for a group in none | last changed first | a group's when it is in an environment, else none |
| Switch Project | the workspace's projects | by name | a project's |
| Switch Environment | the project's environments, each with the plain icon | as the project lists them | an environment's, and another for a protected one |

bex does the same, and its deploy and Blueprint menus open on the current row too. What is its own:

- The project and environment menus are drawn from the lists the page has already read to name their crumbs.
- The project menu ends with Projects and Create project.
- A protected environment's crumb has a lock.

## The open page

Read in the same chunk on the same day, with the `DeployContainer`, `CronJobDeployContainer` and `useDeployDetails` chunks for a deploy's page ([w3-routine/346](../../.pm/w3-routine/done/346.md)). Find the code by `Switch page`.

- **The last crumb** is the open entry of the side navigation, with its name and icon: `project › environment › service › Logs`. A page the navigation does not hold adds none.
- **The menu**, "Switch page", lists the navigation's entries in their order across its groups, and starts on the open one. With one entry there is a crumb and no menu.
- **The kinds** that have it: a service, a cron job, a Postgres, a Key Value, a project, a Blueprint, a webhook, a sandbox group, a build source, a workflow and its tasks, a private link, a dedicated IP, and an organization. An environment group has one page and no such crumb.
- **An environment's settings** read `project › environment › Overview`, and an environment's own URL `project › Overview`.
- **An organization's pages** ([w3-routine/349](../../.pm/w3-routine/done/349.md)) read `Projects › Members`, without the organization's name, also for one that cannot be read. The menu lists Workspaces, Members, Billing and Settings. Billing is there for an owner, behind the flag `org_default_payment_method`.
- **A deploy's page** has the Deploys crumb before the deploy's: `service › Deploys › dep-…`.
- **The upgrade badge** of a Free service's Shell, Disk and One-Off Jobs is in the crumb and the rows too.

bex does the same on all of these that it has, from the lists its sidebars and tabs draw. What is its own:

- An organization's menu has no Billing, as bex has no such page: each workspace pays for its own ([ADR115](../ADR115-organizations.md)).
- The crumb is in the chunk of the sidebar that draws the same list, loaded before the page is drawn, and not in the entry chunk. Those of a webhook, a build source and an organization, whose pages are tabs, share one.

## The trail's width

Read in the same chunk and its stylesheet, and the `Breadcrumbs` and `AppContext` chunks (w3-routine/346).

- **When the trail does not fit**, the crumbs give way from the left: each label shrinks to its icon and arrow before the next one gives up a pixel. The last crumb's label never goes.
- **Shrunk, a crumb** is a link about 36px wide and an arrow of 24px.
- **At 768px and narrower** the crumbs leave the bar for a row of their own under it, 48px tall. The row does not scroll in practice: the same rule shrinks the labels. A trail of one crumb without a menu has no row.

bex does the same. What is its own:

- The row starts at 1023px, not 768px: beside bex's sidebar the bar has 281px for the trail at 768px, about one crumb.
- A page with one crumb and no menu (Billing, Projects) keeps it in the bar at every width.
- In the row, every link and arrow takes a touch over the row's whole 48px of height. An arrow is 44px wide while the names leave it that. In a full trail it narrows to 24px, as Render's is, before any name is cut; a shrunk link is 30px wide, and the first crumb 28px. The last arrow takes a touch 44px wide always, over the end of its name.
- So a deploy's six crumbs fit a phone 360px wide, and adding the first crumb cut no last name further ([w3-routine/348](../../.pm/w3-routine/done/348.md)).
- The row is in the server's page and is CSS alone, so nothing moves once a page has loaded.
- A crumb with no icon (a Blueprint's or webhook's name) keeps about eight letters. A name with no room for a letter and an ellipsis goes whole.

## The sidebar

Read without signing in on 2026-12-26 from Render's entry chunk `index-D8BgFBVb.js` and the `utils` chunk it imports (w39/004). Nobody watched a signed-in Render session. Find the code by `Click to collapse` and by `wasSideNavToggledByKeyboardRecently`.

- **`[`** toggles the sidebar. It is ignored while focus is in an input, a textarea or a contenteditable, while Ctrl, Cmd, Alt or Shift is held, while a modal is open, and on a small screen.
- **Every toggle** (key, edge or foot item) within 200 ms of the last is dropped.
- **The edge** is a separator that drags to resize and toggles on one click. Its tooltip shows after 100 ms beside the pointer and follows it, or halfway down on focus: "Drag to resize" and "Click to collapse `[`", or "Expand sidebar `[`" while collapsed. Enter and Space toggle, and the arrows resize by 16px. Its name is "Resize sidebar", or "Expand sidebar" while collapsed.
- **The foot** of the sidebar ends with Collapse, or Expand with `[` in its tooltip while collapsed. The mobile menu has no such item.
- **The state** is in local storage without an expiry and survives a sign-out (w39/004's filing, 2026-12-24).

bex does the same, with these differences: the state is a cookie, because the server draws the first paint from it, kept for a year and renewed on each load; dragging the edge past its narrowest width collapses the sidebar, and dragging it out expands it (w2/m63); Ctrl/Cmd-B and a button at the top toggle too.
