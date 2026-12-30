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
- switchable Project / Environment / resource breadcrumbs on service, Postgres, Key Value, environment group and sandbox group pages, a project switcher on project pages, and a switcher on a deploy's, a Blueprint's and a webhook's crumb ([the resource switcher](#the-resource-switcher), [the other crumbs' menus](#the-other-crumbs-menus));
- lazy workspace-wide command search over pages, projects, services, Postgres, Key Value, and environment groups, opened by `⌘K` / `Ctrl+K`;
- a persistent create menu for the supported service, Postgres, Key Value, project, and webhook flows;
- help links plus the existing account menu;
- responsive compaction to icons and the current sidebar trigger on narrow screens.

Resource search queries mount only while the command dialog is open. This keeps the persistent topbar from adding API traffic to every normal page load. The topbar retains bex's established compact `h-12` chrome instead of copying Render's dimensions literally.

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
- Below 1024px a Postgres's or Key Value's trail shows its own crumb alone, as a service's does.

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
- Below 1024px an environment group or sandbox group in an environment shows its own crumb alone, as a service does. From 768px to 1023px, beside the sidebar, the crumb of a section (Webhooks, Environment Groups) is its icon, because its text cut the name after it.

Two things on Render's trail are not on bex's yet: the open page as its last crumb ([w3-routine/346](../../.pm/w3-routine/346.md)), and a crumb's name as a link ([w3-routine/347](../../.pm/w3-routine/347.md)).

## The sidebar

Read without signing in on 2026-12-26 from Render's entry chunk `index-D8BgFBVb.js` and the `utils` chunk it imports (w39/004). Nobody watched a signed-in Render session. Find the code by `Click to collapse` and by `wasSideNavToggledByKeyboardRecently`.

- **`[`** toggles the sidebar. It is ignored while focus is in an input, a textarea or a contenteditable, while Ctrl, Cmd, Alt or Shift is held, while a modal is open, and on a small screen.
- **Every toggle** (key, edge or foot item) within 200 ms of the last is dropped.
- **The edge** is a separator that drags to resize and toggles on one click. Its tooltip shows after 100 ms beside the pointer and follows it, or halfway down on focus: "Drag to resize" and "Click to collapse `[`", or "Expand sidebar `[`" while collapsed. Enter and Space toggle, and the arrows resize by 16px. Its name is "Resize sidebar", or "Expand sidebar" while collapsed.
- **The foot** of the sidebar ends with Collapse, or Expand with `[` in its tooltip while collapsed. The mobile menu has no such item.
- **The state** is in local storage without an expiry and survives a sign-out (w39/004's filing, 2026-12-24).

bex does the same, with these differences: the state is a cookie, because the server draws the first paint from it, kept for a year and renewed on each load; dragging the edge past its narrowest width collapses the sidebar, and dragging it out expands it (w2/m63); Ctrl/Cmd-B and a button at the top toggle too.
