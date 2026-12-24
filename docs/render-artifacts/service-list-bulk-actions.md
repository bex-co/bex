# Service-list bulk actions — Render's dashboard bundle, 2026-11-21

## Sources

Read without signing in, on 2026-11-21, from Render's public dashboard bundle (`https://dashboard.render.com/` → `assets/index-BR2q8yex.js` and the chunks it imports), for w4/m550. The hashes change with every Render deploy, so find the code by the strings quoted below:

- `index-BR2q8yex.js`: the selection provider (`selectedResources`, `isSuspendModalOpen`, `resetSelectedResources`), the floating action bar (`data-testid: "action-bar"`), its toolbar (`Move`, `Generate Blueprint`, `Resume`, `Suspend`), the **Suspend services** and **Resume services** modals, and the bulk-suspend hook (`Bulk Service Suspension Completed`).
- `bulkResume-Cr00qjEY.js`: the bulk-resume hook (`Bulk Service Resumption Completed`) and the per-kind resume permission check.
- `suspension-BEDZ7oXL.js`: which resources are suspendable and which count as suspended by the user.
- `service-TN0K5kvW.js`, `database-BZ7Tvd7O.js`, `redis-CJe-1R61.js`: the GraphQL mutations the bulk hooks call.
- `ServicesForUserList-DqyVV6wL.js`: the Overview page, whose **Ungrouped Services** table selects rows through the same provider.

The 2025-08-27 changelog entry ("Suspend and resume services in bulk from the Render Dashboard") and [render.com/docs/projects](https://render.com/docs/projects) describe the same feature in prose.

## Render's behaviour

### Where rows can be selected

- One selection provider wraps the whole signed-in dashboard. Every service table (the Overview's **Ungrouped Services**, each project environment's table) has row checkboxes, and each table shows the selected rows that are its own.
- The selection empties when the workspace changes and on navigation. A Blueprint page mounts the provider with Move turned off.
- A row checkbox exists for every resource the table lists: services of every type, Postgres databases, Key Value instances, and sandbox groups.

### The action bar

- A bar floating at the bottom centre of the page appears while anything is selected: `<N> service selected:` or `<N> services selected:`, then the actions, then a close button (`aria-label` **Close actions**). Escape clears the selection too.
- **Move**: shown unless the provider turned it off; disabled without the `moveResource` permission. It opens a project and environment picker, with **New project** and **New environment** entries.
- **Generate Blueprint**: shown while a resource is selected; disabled without `createBlueprint`.
- **Resume** (a ghost button): shown only when a selected suspendable resource is suspended by the user.
- **Suspend** (a critical ghost button): shown only when a selected suspendable resource is not suspended.
- A mixed selection shows both Resume and Suspend.

### Which resources Suspend and Resume act on

- Suspendable means anything but a workflow (`__typename !== "WorkflowService"`): a `Server` (web service, private service, background worker, static site), a `CronJob`, a `Database` (Postgres) and a `Redis` (Key Value).
- Suspended by the user means its `suspenders` include `User` (or the legacy `Suspended`). A resource the platform suspended for billing, abuse or a crash loop is not offered to Resume.
- **Suspend** lists the selected suspendable resources that are not suspended. Those already suspended are left out, not reported.
- **Resume** lists the selected suspendable resources that are suspended by the user. Running ones are left out.

### Permission gating

- Suspend is enabled only when every selected suspendable resource allows it: `suspendServer`, `suspendCronJob`, `suspendDatabase` or `suspendRedis` at `permissionLevel ALLOWED`. Resume is the same over `resumeServer`, `resumeCronJob`, `resumeDatabase` and `resumeRedis`.
- When any selected resource refuses, the button stays visible and disabled, with the tooltip **This action is limited to admins.** One refusing resource disables the action for the whole selection; rows are not dropped from it.
- The docs' rule behind it: in a protected environment, only Admins may suspend or resume a service.

### The Suspend services modal

- Title **Suspend services**. Body: _"The following services will be suspended and stop working immediately. This action can be undone by resuming the services."_
- Then the list, capped at 12.5rem and scrolling: each row is the resource's icon and name, with its state on the right. Running shows nothing, suspending a spinner, suspended a check mark, and an error a small **Retry** button.
- A typed confirmation: `sudo suspend <N> service[s]`, or `sudo suspend <N> service[s] and <M> database[s]` when Postgres is selected. Key Value instances count as services.
- Buttons **Cancel** and **Suspend services** (critical). Once every row is suspended, the footer is a single **Close**.
- An outside click does not close it.

### The Resume services modal

- Title **Resume services**. Body: _"The following services will be resumed:"_, then the same list. Suspended shows nothing, resuming a spinner, resumed a check mark, and an error **Retry**.
- No typed confirmation. Buttons **Cancel** and **Resume services** (primary), then a single **Close** once every row is running.

### What submitting does

- One GraphQL mutation per resource, never a batch operation: `suspendService(id)` / `resumeService(id)` for a `Server` or `CronJob`, `suspendDatabase(id)` / `resumeDatabase(id)`, and `suspendRedis(id)` / `resumeRedis(id)`.
- At most 10 run at once (`Math.min(10, n)` workers drain one queue).
- A resolved call marks its row suspended (or active), and a rejected one marks it error. The modal shows no error message: the row's Retry runs that one call again.
- When the batch settles, the dashboard refetches `servicesForOwnerOverview` and logs an analytics event with the count that succeeded. It shows no toast.
- Closing the modal after every row succeeded clears the selection. Closing it with a failure left keeps the whole selection.

### Not present in the bundle

- No bulk delete, bulk restart or bulk deploy.
- No batch mutation: Render's public REST API and MCP server have no bulk suspend or resume either.

## What bex had before w4/m550

- A project environment's card had row checkboxes and an inline toolbar (`Selected: <N>`, an environment picker, **Move**), with no Suspend or Resume.
- The Overview's ungrouped table had per-row menus and no checkboxes.

## What bex has since w4/m550

- Both lists share one selection (`useResourceSelection`) and one toolbar (`BulkResourceToolbar`).
- The Overview's ungrouped list moves its selection into any of the workspace's environments, listed as `<project> / <environment>`.
- On a project's page, Move also offers the workspace, as Render's picker does there (`selectUngrouped`), which takes the selection out of its environment and project (w1/m685). Render's success words are used: `Moved web out of shop.`
- Move is disabled for a role without `can_create` (a Viewer), with the role's reason, as Render disables it without `moveResource`. bex-api refuses that role's placement write.
- The toolbar offers Resume and Suspend under Render's rules: when they show, the kinds they act on, the modals' copy, Render's typed phrase on Suspend, one call per resource with 10 at a time, per-row states and Retry, and **This action is limited to admins.** for a non-Admin in a protected environment.
- What bex builds differently is recorded in [ADR018](../ADR018-render-parity.md)'s Suspend / Resume row.
- Since w3-routine/m681 the toolbar also offers **Generate Blueprint** after Move, as Render's bar does, while a resource it can export is selected (a sandbox group alone is not one), disabled with the role's reason without `can_create`. It opens the Create Blueprint page with the selection ([blueprint-pages.md § Create Blueprint](blueprint-pages.md#create-blueprint-w3-routinem681)); each service, Postgres and Key Value row's menu offers it for that resource.

## Resource table, row menu and Env Groups table (w3-routine/m721)

Read 2026-11-29 without sign-in from Render's public dashboard bundle (`https://dashboard.render.com/` → `assets/index-D5V4ZgbE.js`, `assets/submit-Dltz6kNl.js`, `assets/DataTable-DNu53DH5.js`, `assets/resource-table-utils-RZQuZlK4.js`, `assets/page-templates-TTlbtDSy.js`, `assets/localStorage-BZvcZ8QJ.js`, `assets/ServicesForUserList-B_bH_OQM.js`, `assets/Project-C36VVmJD.js`, and `assets/EnvGroupsForUser-CaQ_RAkR.js`). Find the code by `ServicesTable` (`eL`), the row menu (`yxe`), `EnvGroupsTable` (`JI`), `render-services-table-sort-options`, and `render-env-group-table-sort-options`.

### Unified `ServicesTable` (`eL`)

Overview (`ServicesForUserList`), every project environment (`Project`), and every Blueprint's Resources page (`Wxe`) render the exact same `ServicesTable` (`eL` / `tL`) component with one shared column set:

| # | Column key | Header | Cell | Sort comparator |
| --- | --- | --- | --- | --- |
| 1 | — | Select-all checkbox | Row checkbox (when selectable) | Not sortable |
| 2 | `id` (`anchorIcon: true`) | Visually hidden label (`Type`) | `ResourceIcon` (`w-4 h-4`) with tooltip showing `userFacingType` (`Web Service`, `Private Service`, `Background Worker`, `Cron Job`, `Static Site`, `PostgreSQL`, `Key Value`, `Sandbox Group`) | `userFacingType` |
| 3 | `name` | **Service Name** | Linked resource name (`truncate`), followed inline by the `Default` badge (default Sandbox Group only) and the **Blueprint** badge (`Rn` / `rg`, shown when managed by a Blueprint, linking to `/blueprint/<id>` with tooltip) | Case-insensitive name |
| 4 | `serviceStatus` | **Status** | Status badge (`Ready` success badge for Sandbox Groups; suspension/status badge for services, Postgres, Key Value) | State rank: `1` creating/deploying/building, `2` error/unavailable/failed, `3` warning/maintenance/degraded, `4` suspended/paused/unknown, `5` live/available/ready; `null` (Sandbox Group) sorted last |
| 5 | `runtime` | **Runtime** | Outlined pill badge (`Badge variant="pill"`, truncated with `title`) or `—`: `Static` for static sites, runtime name for other services, `PostgreSQL <major>` for Postgres, `Key Value <major>` for Key Value, `—` (not applicable) for Sandbox Groups | String |
| 6 | `regionId` | **Region** | Capitalized region label or `—` | Region label / id |
| 7 | `updatedAt` | **Updated** | Relative age (`lastDeployedAt ?? updatedAt` for services, `updatedAt` for Postgres/Key Value/Sandbox Group) with full timestamp tooltip, or `—` | Timestamp |
| 8 | `overflow` (`emptyColumn: true`) | Visually hidden (`Actions`) | Row menu (`yxe`) for services, Postgres, and Key Value; empty cell for Sandbox Groups | Not sortable |

### Sorting and persistence (`DataTable` + `resource-table-utils`)

- Default sort: `updatedAt` `descending`.
- Clicking an inactive sortable column sorts `"ascending"`; clicking the active column toggles `"ascending"` ↔ `"descending"`.
- Every sortable `<th>` carries `aria-sort="ascending" | "descending" | "none"`. Null/unavailable values always sort last regardless of direction.
- The active `{ sortKey, sortDirection }` is persisted in `localStorage` (`render-services-table-sort-options` in Render; `bex-services-table-sort-options` in bex) and restored across Overview, project environments, and Blueprint Resources.

### Per-row menu (`yxe`)

Every service (all five types: `web_service`, `private_service`, `background_worker`, `cron_job`, `static_site`), Postgres (`Database`), and Key Value (`Redis`) row opens one menu in this exact order (Sandbox Groups have no row menu):

| # | Item | Target / Action | Divider after | Notes |
| --- | --- | --- | --- | --- |
| 1 | **Metrics** | `<base>/metrics` (`/services/<id>/metrics`, `/static/<id>/metrics`, `/databases/<id>/metrics`, `/keyvalue/<id>/metrics`) | No | Included for all five service types, Postgres, and Key Value (Render omits only `WorkflowService`). |
| 2 | **Settings** | `<base>/settings` for services (`/services/<id>/settings`, `/static/<id>/settings`); `<base>` (`/databases/<id>`, `/keyvalue/<id>`) for Postgres and Key Value | Yes | Postgres and Key Value Settings live on their base Info/Settings route. |
| 3 | **Move** | Opens project/environment move menu | No | Omitted on Blueprint Resources (`disableMove`); disabled with permission tooltip without move permission. |
| 4 | **Generate Blueprint** | Navigates to `/blueprint/generate` with `{ resources: [row], source: "table row menu" }` | Yes (before Suspend/Resume) | Disabled with permission tooltip without `createBlueprint` / `can_create`. |
| 5 | **Suspend** / **Resume** | Suspends (destructive, confirm modal) or resumes the resource | No | Resume only when a user holds the suspension, Suspend otherwise; gated on per-resource suspend/resume permission (admin-only in protected environments) and disabled while a billing hold has no crash loop beside it ([below](#the-row-menus-suspend-and-resume-w5206)). |

Render's table row menu (`yxe`) has **no Restart** (lives in the detail header's Manual Deploy / actions menu) and **no Delete** (lives in Settings / Danger Zone).

### The row menu's Suspend and Resume (w5/206)

Read 2026-12-05 without sign-in from Render's public dashboard bundle: `assets/index-N7T1WV1W.js` (the row menu, found by `source:\`table row menu\``and`Service Resumed from Overview`), `assets/suspension-DoHIroC8.js`(served for the imported`suspension-BF16r15e.js`through the page's import map; the`Stuck Crashlooping`and`Free Tier High Egress`strings) and`assets/bulkResume-CwmgsFHH.js`(the per-kind resume permission,`resumeServer`). The item's rule, with the suspension chunk's helpers spelled out:

- **Label:** **Resume** when the resource's `suspenders` include `User` or the legacy `Suspended`, otherwise **Suspend**. The label reads the holders, not the state: a service only the platform suspended (a crash loop, a billing hold) offers **Suspend**, whose confirm modal and `suspendService` call add the user's hold beside the platform's.
- **Disabled** when any of these holds: the resource is a workflow; the role lacks the kind's suspend permission (`suspendServer`, …) or its resume permission (`resumeServer`, …), both are needed for either label; a platform hold Render's helper lists (`Billing`, `Monthly Quota Exceeded`, `Free Tier Usage Exceeded`, `Free Tier High Egress`, `Admin`) is among the suspenders with no `Stuck Crashlooping` beside it; a suspend or resume from this row is in flight; or the label is Resume and `Payment Method Removed` is among the suspenders.
- **No tooltip:** the menu's items carry a title, an icon and `disabled` only. A missing permission swaps the icon for the lock (`Protected`); a platform hold leaves the icon and gives no reason.
- **The service header** (`bulkResume`'s Suspend / Resume button) uses the same billing rule but hides the button instead of disabling it, and labels it by state: a crash-loop-only service's header offers **Resume Web Service**.

| `suspenders`                            | Row menu item         |
| --------------------------------------- | --------------------- |
| none (running)                          | **Suspend**           |
| `User`                                  | **Resume**            |
| `Stuck Crashlooping`                    | **Suspend**           |
| `Billing` (or another billing hold)     | **Suspend**, disabled |
| `User`, `Billing`                       | **Resume**, disabled  |
| `User`, `Stuck Crashlooping`            | **Resume**            |
| `Billing`, `Stuck Crashlooping`         | **Suspend**           |
| `User`, `Billing`, `Stuck Crashlooping` | **Resume**            |

### `EnvGroupsTable` (`JI`)

Used on `/env-groups`, Blueprint Resources, and project environments (`hiddenColumnKeys: ["environment"]`):

- Columns: **Env Group Name**, **Environment** (hidden inside a project environment), **Env Vars**, **Secret Files**, **Updated**.
- **Conditional count columns:** **Env Vars** is omitted whenever every listed group has 0 env vars (`envVarKeys.length === 0`); **Secret Files** is omitted whenever every listed group has 0 secret files (`secretFileNames.length === 0`).
- **Sorting:** All visible columns are sortable (`name`, `environment`, `varKeys`, `fileKeys`, `updatedAt`), defaulting to `updatedAt` `descending`, persisted in `localStorage` (`render-env-group-table-sort-options` in Render; `bex-env-group-table-sort-options` in bex).

## What bex has since w3-routine/m721

- Overview (`/`), every project environment (`/project/<id>`), and every Blueprint's Resources page (`/blueprints/<id>/resources`) share one `ResourceTable` layout matching Render's `ServicesTable` (`eL`): select checkbox, leading resource type icon with localized tooltip (`role="img"` + `aria-label`), **Service Name** with inline `Default` (default Sandbox Group) and linked **Blueprint** badge (linking to `/blueprints/<id>` whenever `blueprintId` is present; shows the compact icon pill below 640 px and icon + `Blueprint` label from 640 px), **Status**, **Runtime** rounded pill (`PostgreSQL <major>`, `Valkey <major>`, `Static`, runtime label, or `—`), **Region**, **Updated**, and row **Actions**.
- GraphQL `Services`, `Databases`, `PostgresAdminApps`, and `KeyValues` list queries select `blueprintId`, matching REST and MCP without backend schema changes (`EnvGroup` has no `blueprintId` field in bex's schema yet).
- Every `ResourceTable` and `EnvGroupsTable` column is sortable via native `<button type="button">` headers with `aria-sort` (`"ascending" | "descending" | "none"`), default `updatedAt` `descending`, null/missing values always sorted last (since w34-routine/595 a service's **Updated** is `lastDeployedAt ?? updatedAt`, as in column 7), and remembered `localStorage` state (`bex-services-table-sort-options` and `bex-env-group-table-sort-options`) shared across Overview, project environments, Blueprint Resources, and Environment Groups.
- Every service, Postgres, and Key Value row menu follows Render's `yxe` order: **Metrics**, **Settings**, divider, **Move** (omitted on Blueprint Resources), **Generate Blueprint**, divider, **Suspend** / **Resume** — with no Restart and no Delete in table row menus.
- Since w5/206 a service row's last item follows Render's holders rule above: **Resume** only when a user holds the suspension (`userSuspended`, the predicate the bulk Resume uses), **Suspend** otherwise, a service only a crash loop or a billing hold suspended included, and disabled with no reason while a billing hold has no crash loop beside it (`platformLocked`). bex-api projects that Suspend ready, since the verb adds the user's hold beside the platform's. bex's billing holds are `billing` (spent Free instance hours, the included bandwidth, high egress, an unpaid invoice); bex has no `Admin` or `Payment Method Removed` suspender. Where bex-api's projection also refuses the action (a billing hold's Resume), the row keeps that reason's tooltip, as bex's row menu shows every projection reason.
- `EnvGroupsTable` (and `ResourceTable` in `envGroupColumns` mode inside project environments) omits **Env Vars** when every listed group has 0 env vars and omits **Secret Files** when every listed group has 0 secret files.
- Overview, project environment, and Blueprint Resources pending frames share one `ResourceTablePreviewSkeleton` matching the live table's single-line columns and heights at 1440 and 390 px.
- Still apart: the selection toolbar sits inline above the table where Render's floats at the bottom of the viewport, and Key Value's Runtime pill reads `Valkey <major>` (bex's engine name) where Render's reads `Key Value <major>`.
