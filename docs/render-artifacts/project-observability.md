# Render's project Observability views — captured layout, data model and queries

Captured 2026-11-19 in a headed browser signed in to the user's own Render workspace, on a project with eight resources in one environment: two Node web services, three cron jobs, a suspended web service, a static site and a Postgres 17. It is read-only: every dialog was closed without saving, and no view was created, duplicated or deleted. Log text, client addresses, request ids and every resource id below are replaced with shapes (`prj-…`, `svs-…`). Filed with `w3-routine/m505`–`w3-routine/m509`.

This is the project's own **Observability** group. It is not the workspace page `dashboard.render.com/observability`, which holds log and metric streams; bex builds that page at `/observability` ([observability-page.md](observability-page.md), `w6/m1004`).

## Routes

From the dashboard bundle's route table:

| page | path |
| --- | --- |
| Project overview | `/project/{prj}` |
| Observability (any) | `/project/{prj}/observability/*` |
| Application Logs | `/project/{prj}/observability/logs/application?savedSearchId=svs-…&r=1h` |
| Request Logs | `/project/{prj}/observability/logs/request?savedSearchId=svs-…&r=1h` |
| Service Metrics | `/project/{prj}/observability/metrics` |
| Workflow Runs | `/project/{prj}/observability/workflow-runs` (Render Workflows, a non-goal) |
| Project settings | `/project/{prj}/settings` |
| Environment | `/project/{prj}/environment/{evm}` (+ `/settings`, `/new`) |

`r` is the time range (`1h`); `savedSearchId` names the view. The bundle keeps `savedSearchId` when it rewrites a URL under `/project/{prj}/observability/`. There are no separate environment observability pages: a view is narrowed to an environment by its `Environment is …` filter.

## Sharing a project log search

[Render’s project guide](https://render.com/docs/projects#view-logs-metrics-and-task-runs) describes the saved views. On 2026-12-15 the public dashboard’s `ProjectLogs-CHTwRsn1.js` passed `searchInUrl` and the saved filter document into the log explorer. `Logs-CMwHyb-y.js` and `log-filters-Dng1Pow1.js` use `q` for search text, `l` for JSON label pairs and `r` for the range. A custom interval uses UTC, for example `2026-12-01@01:02:03~2026-12-01@02:03:04`.

In bex, a submitted search replaces the current history entry. Application Logs accepts level and instance. Request Logs also accepts method, status code, host and path. A range change retains these filters. View in context opens the saved view around the marked line without the temporary filters. Older `r=custom` links with separate bounds still open. New links use whole seconds and keep at least one second for a shorter window. Service Metrics keeps its own URL behavior.

For [w33/m1186](../../.pm/w33/done/m1186/README.md), local Chromium at 1280 and 390 px exercised both routes with a saved environment, a temporary level and search text. A reload issued one history query with the same variables. Live tail sent the same saved document and temporary filters. A simulated conflict cleared when the extra chip was removed. These runs used disposable GraphQL and stream fixtures. Go tests separately exercised the server’s project scope, conflicting field refusals, live subscription and unchanged REST and MCP reads and errors. No hosted session was used.

## Sidebar

The project sidebar reads, top to bottom: a back link and the project's name, **Overview**, then the group **OBSERVABILITY** with one link per saved view (**Application Logs**, **Request Logs**) and a **+ New View** button, then the group **MANAGE** with **Settings**.

**New View** opens a menu headed **TYPE**: Application Logs, Request Logs, Workflow Runs.

## Every view is a saved search

The default views are saved searches too. The page loads them with Render's private GraphQL:

```graphql
query savedSearches($projectId: String!, $type: SavedSearchType) {
  savedSearches(projectId: $projectId, type: $type) {
    id
    name
    type
    filters
  }
}
query savedSearch($id: String!) {
  savedSearch(id: $id) {
    id
    name
    type
    filters
  }
}
```

The project's answer held three, created for it by Render:

| name             | type               | filters                         |
| ---------------- | ------------------ | ------------------------------- |
| Application Logs | `APPLICATION_LOGS` | `{"filters": [], "version": 1}` |
| Request Logs     | `REQUEST_LOGS`     | `{"filters": [], "version": 1}` |
| Service Metrics  | `METRICS`          | `{"filters": [], "version": 1}` |

- `SavedSearchType` is `APPLICATION_LOGS | METRICS | REQUEST_LOGS | WORKFLOW_RUNS`; the filter operators are `CONTAINS | IS | IS_NOT`; a metrics group-by is `NONE | RESOURCE | STATUS_CODE` (all from the bundle; the operators re-read in [§ Edit view](#edit-view)).
- Render's public OpenAPI (the pinned `render-public-api-1.json`) has no saved-search operation, but its audit log records `CreateSavedSearchEvent` and `DeleteSavedSearchEvent`, and its error codes include `duplicate_saved_search_name`.
- **Service Metrics is not shown in this workspace.** The `METRICS` saved search exists, but the sidebar does not list it, New View does not offer it, and `/project/{prj}/observability/metrics?savedSearchId=…` redirects to `/`. [render.com/docs/projects](https://render.com/docs/projects) and [render.com/docs/service-metrics](https://render.com/docs/service-metrics) describe it ("Projects and environments display metrics for _all_ of their services on the _Service Metrics_ page"), so it looks gated rather than removed.

## The view page

- **Header:** the eyebrow `OBSERVABILITY VIEW`, the view's name, and **Edit view**, **Duplicate** and a trash **Delete view** button. The default views have all three.
  - **Duplicate** (read from `SavedViewFiltersModal-HHLwnhNt.js` on 2026-12-09, w2/098) re-reads the project's views, then calls `createSavedSearch` with the view's type and filters under the first name the project does not hold of `<name> copy`, `<name> copy 2`, `<name> copy 3`, …, and opens the copy (`?savedSearchId=` of it). There is no success toast; any failure toasts _"Couldn't duplicate this view. Try again?"_ (an error toast). **bex** matches it since w2/098; its name is cut to fit a label's 100 characters, and a refusal bex-api explains (its own 100-view bound) toasts that reason instead of the sentence.
- **A view it cannot load, no resources, a failed delete** (read from the bundle on 2026-12-08, w2/086: `ProjectLogs-B3yy5fun.js`, `ProjectMetrics-Bb5ZL441.js` and `SavedViewFiltersModal-BCrxvG2Y.js`):
  - The page reads its view with `savedSearch(id)`. When that read fails, a log view shows all of the project's logs (no filter document) under an inline warning, _"Couldn't load that saved search. Showing all logs."_, and Service Metrics opens on its default filters with an info toast, _"Couldn't load that saved search. Showing default filters."_ Either is headed by the type's name (`Application Logs`, `Request Logs`, `Service Metrics`) with no Edit view, Duplicate or Delete. A URL with no `savedSearchId` reads the same way with no warning.
  - A log view of a project with no resources, so no region to read, is one centred sentence in place of the page: _"This project has no resources with logs yet."_ Service Metrics draws its own empty state instead.
  - The trash button's confirmation (re-read from `SavedViewFiltersModal-HHLwnhNt.js` on 2026-12-09, w2/093) is a modal titled **Delete view** with one sentence, _"“<name>” will be removed for everyone on the project. This can’t be undone."_, then **Cancel** and a critical **Delete** that shows a spinner while the delete runs. Nothing is typed. A deleted view's page goes, replacing the URL, to the sidebar's next view, else the one before it, else the project's overview, with no toast (bex since w2/098).
  - A delete that fails keeps the confirmation open and says why inside it: the error's message, else _"Something went wrong deleting this view."_
  - Edit view's single-value pickers read `Select…` while empty; the multi-value ones are a react-select with its default `Select...`.
  - **bex** matches it since w2/086 (2026-12-08). It finds the view in the project's list, so an id it does not hold, a view of another type and a list it could not read all fall back the same way. Its no-resources test was `projectRegions` coming back empty until w10/m1021, which removed the Region picker (ADR128 D7); it now counts the project's own resource ids. Both pickers read `Select…`. bex's delete confirmation reads as Render's, with a plain Delete and no typed phrase, since w2/093 (2026-12-09).
- **Toolbar:** a **Search logs** box, a time-range button, a **Maximize** button, an **Options** (…) menu and a **Region** picker.
  - Time range: Live tail, Last hour, Last 4 hours, Last 24 hours, Last 2 days, Last 7 days, Last 14 days, Last 30 days (disabled past the plan's retention), Custom.
  - Options: **Copy logs** (`⌘ ⇧ C`), **Order by** Ascending / Descending, **Display: Expand everything**, and **Theme Settings** (below). In Live tail, while a clear is offered (`onClearLogs`), **Clear logs** (a `Reset` icon, the `Shift L` hint) sits between Order by and Display (read from `Logs-DOHYAXbe.js` on 2026-11-20, w3-routine/m528; bex w3-routine/092).
  - **Display** (read from the bundle on 2026-11-20, `Logs-kRP_JevQ.js`, w3-routine/088): `Display: <choice>` opens a submenu headed **Display settings** with **Expand everything** (`expand-all`, the default: every line wrapped whole, `whitespace-pre-wrap break-words`), **Expand errors** (`expand-errors`: lines whose level is `error`, `critical`, `alert` or `emergency` wrapped whole, every other line on one) and **Collapse everything** (`collapse-all`: every line on one line, `overflow-hidden text-ellipsis whitespace-nowrap`). There is no per-row Show more. The choice is kept in `localStorage` under `render-log-truncation-mode`, one for every explorer, and an unknown value reads as Expand everything; Order by is kept the same way under `render-log-direction-setting`.
  - Region: the regions the project's own resources are in, each labeled from `activeRegions(ownerId)` (`Oregon (US West)`) and `global` as `Global`; the workspace's other active regions are not listed. Re-read from the bundle on 2026-12-02 (w8-routine/427; `project-metrics-config-C3SnkihQ.js`, `ProjectLogs-BUbzHQQ2.js`, `ProjectMetrics-Cwf9VAQY.js`): the list counts the project's services, databases and Key Value per region, puts every region but `global` first and then the one holding the most, ties in the project's order, and the view opens on the first. The choice is page state, kept per project and not in the URL; a picked region the project no longer has falls back to the first. The picker draws only while there are two regions or more, and the button's accessible name is `Region: <label>`. The Service Metrics page lists no `global`. The Edit view's value pickers read `logValues` with `{project, region}`.
  - Search: focusing the box lists **Add a filter** suggestions, `level:` (`info, debug, warning, error, …`) and `instance:` (the instances seen), with a **Syntax tips** link. Typing narrows them. There is no service filter in the box; a view narrows services through its own filters.
- **Lines:** a date separator row (`Nov 19`), then per line a level icon gutter (the info icon appears only on hover; a warning line shows a warning icon and a tinted row; see § Levels), the time (`12:15:03 AM`), a colored dot and `[service name]` (one color per service), the short instance (`[rstgn]`) when there is one, then the message. Lines from web services, cron jobs and the Postgres database interleave in time order.
- **Request lines:** `[GET]`, the status as a colored chip (`200` green, `404` orange), the host and path, then the message fields (`clientIP`, `requestID`, `responseTimeMS`, `responseBytes`, `userAgent`).
- **Row menu, Return button, new-log buttons and Theme Settings** (read from Render's dashboard bundle on 2026-11-20, chunks `Logs-DOHYAXbe.js` and `UserSettings-3jrn6Tc2.js`, w3-routine/m528; the hashes change with each Render deploy, so find them by the component names):
  - **Row menu** (`LogLineOverflowMenu`): a 24 px **…** button at the row's top right, rendered while the row is hovered or its menu is open, and the row is highlighted while it is open. It is not rendered when the line is blank and neither of the last two items applies. Its items:
    - **Copy log line**, disabled on a blank line. It copies `[label] METHOD STATUS host+path` and then the text with ANSI stripped, with the parts the line has, and no time (`En`). `label` is the resource's name in a project view and absent on one service's log; the instance is not copied. The item reads **Copied!** after it copies.
    - **View in context**, shown while the explorer is narrowed (`hasActiveSearchFilters`: the log type is not `all`, a search, or a label filter). A `target="_blank"` link to the same explorer with its default filters (no search, no labels), `contextLogId` the line, the range from 10 minutes before the line to 10 minutes after it, and `centeredTimestamp` its time. The opened explorer highlights that line and scrolls it into view.
    - **SSH into instance**, shown when the explorer has `serverInstances` and a `servicePath` and the line has an instance. It links (`target="_blank"`) to `${servicePath}/shell/${instance}` when the instance is one of the running server instances, and is otherwise disabled with the tooltip _"You can only SSH into running instances. This one is not available."_ A project view passes `servicePath: null`, so its lines offer no SSH.
  - **Return button** (`LogViewerReturnButton`): a small icon-only button at `right-6` (`bottom-4` ascending), named **Return to Bottom** (`MoveDown`) ascending and **Return to Top** (`MoveUp`) descending. It shows while the reader is away from the newest line and returns them to it.
  - **Held lines** (`BufferedLogsButton`): in Live tail, for runtime logs (`isRuntimeServiceLogs`, every log type `app` or `request`), while the reader is scrolled away, new lines are held instead of joining the list. A centred button with an arrow reads **New logs** below 10 held lines, else `${Math.ceil(Math.min(n, 100) / 5) * 5}+ new logs` (**10+**, **25+**, … **100+**). Clicking it adds them and scrolls to the newest line; reaching the newest edge adds them too.
  - **New logs in Live Tail** (`NewLogsAvailableButton`): on a relative range (`1h` … `30d`) the page keeps a `logAdded` subscription open, and its first line sets `hasNewLogsAvailable`. A centred split button shows a `Refresh` icon and **New logs in Live Tail**, with the tooltip **Switch to Live Tail** and a secondary `Close` icon named **Dismiss**. Clicking it sets the range to Live tail; Dismiss hides it. The flag resets when the range or the filters change.
  - **Theme Settings**: Options' last item, `{title: "Theme Settings", IconLeft: Settings, href: "/u/settings#appearance"}`. Render's account settings list Profile, **Appearance**, Account Security, Stripe, CLI Tokens, API Keys, Connections, SSH Public Keys, PR Requests and Delete Account. Appearance holds **Dashboard Theme** (System, Light, Dark, the default marked `(Default)`, so **System (Default)**), **Log Explorer Theme** (`Match Dashboard (Default)`, `Light`, `Dark`) and **High Contrast Mode** (_"Increase the visibility of interactive elements."_). The Appearance section itself, its two enums, the mutations, High Contrast's twins and the log theme mapping are recorded in [account-appearance.md](account-appearance.md) (w3-routine/m531).
- **Live tail is a range** (read from Render's dashboard bundle on 2026-11-20, chunks `Logs-CxB-g50N.js`, `log-filters-1FeMUC1z.js`, `ServerLogs-C_kS751Q.js`, `ProjectLogs-WVVPlTWd.js` and `index-BR2q8yex.js`, w3-routine/m537; and [render.com/docs/logging](https://render.com/docs/logging): _"select Live tail to view a live feed of recent logs. The default displayed range is Last hour"_):
  - **Spelling.** The explorer keeps one `timeRange`: `live`, a relative range (`1h`, `4h`, `24h`, `2d`, `7d`, `14d`, `30d`) or a custom `{start, end}`. `logTimeRangeIntervals` lists `live` first. The URL key is `r`: `r=live`, `r=1h`, or a custom `r=YYYY-MM-DD@HH:mm:ss~YYYY-MM-DD@HH:mm:ss` in UTC. Runtime logs (every log type `app` or `request`: a service's Logs, a Postgres or Key Value Logs page, a project view; `isRuntimeServiceLogs`) always write `r`, `r=live` included; a deploy's or build's log, where Live tail is the default, writes no `r` for it. The explorer tails exactly while `timeRange === "live"` (`liveMode`).
  - **Defaults.** With no `r`, runtime logs open on `1h` (Last hour), and the other explorers on `live`. A service's Logs (`ServerLogs`), a Postgres and a Key Value Logs page pass no initial range, so each opens on Last hour. A project view opens on its saved search's `timeRange.relative` when the URL names no `r` (it writes it into the URL as it opens), else on Last hour. A running job or build opens on Live tail, a finished job on its run's window.
  - **What Live tail reads.** Before new lines arrive, the last 4 hours (`live` maps to 4 in the same range-to-hours table that maps `1h` to 1), backward, 50 lines a page, older pages loading on scroll from the result's `nextStartTime`/`nextEndTime`; new lines then arrive over the `logAdded` subscription. Watched live on 2026-12-31 on a web service's Logs tab: one `logs` read and one `logAdded` subscription at the open, and no other log read in 75 seconds.
  - **The picker.** The time range dropdown lists Live tail, the relative ranges (those past the plan's retention disabled) and Custom. Picking Live tail records `Live Tail Switched` with `source: "time range dropdown"`, and New logs in Live Tail does the same with `source: "new logs button"`, setting `timeRange` to `live` with the filters kept. A custom range is never live, ended or not: nothing tails it, and New logs in Live Tail is offered on a relative range only. Clear logs (`Shift L`) is offered while `timeRange === "live"`.
  - **Edit view.** The Time Range field lists the relative ranges only (`value !== "live" && value !== "custom"`), so a saved view never names Live tail.
- **The opening log type** (read from Render's dashboard bundle on 2026-11-25, chunks `Logs-B1PgKi0H.js`, `log-filters-B4QxydRn.js`, `ServerLogs-BfHfeFcl.js` and `CronJobLogs-DEKeNgWq.js`, w3-routine/101; not walked on a signed-in Render web service, as no Render session was available to the run):
  - **Types offered.** A service's Logs passes the types for its `userFacingTypeSlug`: `web` gets `[{logType: "app"}, {logType: "request", restrictedTiers: tiersRequestOnly}]`, and every other slug (a private service, a worker, a cron job) `[{logType: "app"}]`. A deploy's log gets `app` and `build`, a build's `build`.
  - **The type dropdown.** With more than one type it lists **All logs** (`all`, first, with a divider) and then each type, so a web service's reads **All logs**, **Application logs**, **Request logs**. A type outside its plan's tiers is disabled behind an upgrade tooltip. With one type the dropdown is not drawn.
  - **The upgrade tooltip** (re-read 2026-11-27, w3-routine/122, adding `owner-8j4iQInY.js` and `navigation-E2xrz99E.js`). The plan is the current workspace's (`availableLogTypes: Me(owner.tier, types)`), and Request logs' `restrictedTiers` are `TIER2` and `TIER3`, so it is disabled on Hobby. Hovering the disabled item shows `Requires ${titleWithArticle} plan or higher.` and an inline link **Upgrade your plan** to `/billing/update-plan`, whose navigation state `afterPlanUpdate` is the current path. `titleWithArticle` is "a Pro" under Render's FY2027 plans (Hobby, Pro, Scale) and "a Professional" under its legacy ones.
  - **What it opens on.** The explorer reads its filters from the URL (`t` is the type, beside `q`, `l`, `m`, `r`, `c` and `p`): `t` counts when it names an offered, enabled type or `all`, and anything else reads as `all`. The result then passes `e => !t && xe && e.logType === "all" ? {...e, logType: "app"} : e`, where `xe` is true when the types include both `app` and `request` (disabled or not) and `t` is `URLSearchParams.has("logType")`, a key Render's URL writer never sets. So a web service's Logs opens on Application logs with no `t`, with `t=all`, and with a `t` naming a type its plan disables. `t=app` opens Application logs and `t=request` Request logs. A private service, worker or cron job keeps `all`, which shows its one type. Only a link carrying a `logType` key, whatever its value, opens a web service on All logs.
  - **The URL it writes.** A service's Logs (`searchInUrl`) replaces the URL with its filters on every change and on its first render: `t` is set for every type but `all`, and deleted for `all`. A web service's Logs URL reads `t=app` once it opens. Picking All logs deletes `t`, so a reload or a copied link opens Application logs again. View in context writes the default filters, `all`, so its tab opens on Application logs too.
  - **A type is not a search.** **No matching logs** (with **Edit query** and **Clear query**) shows only for a search value or labels. An empty view narrowed only by its type shows the range's own empty state. View in context, though, counts the type (`hasActiveSearchFilters`: the type is not `all`, a search, or a label), so a web service's opening Application logs offers it on every line.
  - **bex** matches it since w3-routine/101 (2026-11-25). A web service's Logs tab opens on Application logs when its URL names no type, Render's `t=all` included, and a link naming `app` or `request` (bex's `type` or Render's `t`) opens on it. All logs picked from the dropdown writes no type, so a reload opens Application logs again. A private service, worker or cron job keeps All logs. bex writes `type=app` on the first change, not on opening, because a write while the page hydrates reloads it under TanStack Start. An empty view narrowed only by its type reads as an empty range, with no Clear filters. Since w3-routine/122 (2026-11-27) a private service, worker or cron job has no type dropdown, and on a plan without request logs a web service's lists Request logs disabled behind Render's tooltip, in its FY2027 words, and a `t=request` link there opens Application logs.

## Edit view

A modal titled **Edit view**: a **Name** field, a **Filters** list with an add (+) button, and one row per condition with **Field**, **Operator** and **Values** dropdowns and a trash button. Below the rows: _"Editing filters will update the view for everyone on the project."_ Then **Close** and **Done**. A view is shared by the whole project, not kept per person.

| view type | fields |
| --- | --- |
| Application Logs | Environment, Resource, Resource Type, Level, Instance, Text Search, Time Range |
| Request Logs | Environment, Resource, Resource Type, Level, Instance, Method, Status Code, Host, Path, Time Range |

Key Value and Postgres logs belong to the project's Application Logs.

### The modal's rows (re-read 2026-12-09, w2/090)

Read without sign-in from Render's public dashboard bundle through the entry page's import map: `SavedViewFiltersModal-HHLwnhNt.js` draws the rows, `ProjectLogs-DRxGBPPk.js` and `ProjectMetrics-d_Dhzvxh.js` build each view type's fields, `Logs-CvqnX_sT.js` holds the log ranges and `metrics-BA0vEV3n.js` the Resource type menu.

- **Opening.** The rows are the view's stored conditions (`Z`) or, with none, one empty row of the type's first field with its first operator (`n.slice(0,1)`): Environment for a log view, Resource Type for a metrics view. The empty text shows only once every row is removed: _"No filters. Showing all logs."_ for a log view, _"No filters. Showing all metrics with default settings."_ for a metrics view.
- **A stored value a field no longer lists.** A one-value field keeps a stored value only when its options list it, and a row left with none is not opened. A log view's environment the project no longer has, and a range off the view's ladder, are left out. A metrics view's Environment adds its own stored environment as `Unknown environment` when the project no longer has it, so that row opens and saves as stored. A many-value field (Resource, Resource Type, the line fields) keeps every stored value and shows an unlisted one by itself.
- **Done** saves the conditions that hold a value (`filter(e => e.values.length > 0)`): a row left empty is dropped, never refused.
- **Add filter** shows while a field is left for a row, and adds the first such field. It stands above the rows and moves no focus, so Tab goes on from it into them (`SavedViewGate-CjwvAZbW.js`, read 2027-01-01, w3-routine/375). bex's does the same; once the last field has a row and the button has gone, bex's keyboard is on the first row's Field.
- **The log view's Time Range** lists the log ranges with no plan gate: Last hour, Last 4 hours, Last 24 hours, Last 2 days and Last 7 days (`b.flatMap(e => … e.value !== "live" && e.value !== "custom" && !e.ownerTiers …)` in `ProjectLogs-*.js`). Last 14 days and Last 30 days carry `ownerTiers` (`[TIER2, TIER3]` and `[TIER3]` in `Logs-*.js`), which the Edit view leaves out, so a view stored with either opens its editor without a Time Range row and Done saves it with no `timeRange`.
- **The page's range** (re-read 2026-12-09, w2/097: `ProjectLogs-DRxGBPPk.js`, `SavedViewFiltersModal-BmxmjhT7.js`, `Logs-ddldkzCG.js`, `log-filters-iXMQk8_B.js`). The view page writes the stored `timeRange.relative` into its URL's `r` only when the URL names none and it is one of those five (`V(P)`), and Done writes the saved range into `r`. Any other stored range is not read: the explorer, with no `r`, opens runtime logs on Last hour. So a view stored with `14d`, `30d` or Metrics' `12h` opens on Last hour, and a link's own `r=14d` still opens on Last 14 days.
- **Text Search** is one text box (`values: {pick: "text"}`): it shows the row's first value (`values[0] ?? ""`) and an edit writes the text as typed, untrimmed, or no value while it is blank (`value.trim() ? [value] : []`). A row stored with several terms keeps them all when it opens (`Z` filters only a `one` field's values), shows the first, and saves them all on Done until the box is edited; an edit leaves the one text typed.
- **Enter submits** (re-read 2026-12-09, w2/102: `SavedViewFiltersModal-BmxmjhT7.js`, `ProjectLogs-DRxGBPPk.js`, `ProjectMetrics-CqJCuaET.js`). The modal is a `<form method="dialog">` whose Done is `type: "submit"`, so Enter in Name or Text Search saves the view as Done does. A log view's save (`se`) writes the saved `timeRange.relative` into the URL's `r` (`n && (R(n), B(e => e + 1))`, replacing the history entry) and remounts the explorer, so the page shows the range just saved even when the URL named another; a view saved with no range keeps the URL's `r`. The Service Metrics page's save only closes the modal and remounts the page, which reads no `r`.
- **bex** matches the opening, the values a field no longer lists, Done, Add filter and both empty texts since [w2/090](../../.pm/w2/done/090.md) (2026-12-09), a log view's Time Range, its page's range and Text Search since [w2/097](../../.pm/w2/done/097.md) (2026-12-09), and Enter and Done's range since [w2/102](../../.pm/w2/done/102.md) (2026-12-09): the modal is a form, a log view's page writes the view's stored range into `r` when the URL names none and the range Done saves, and Service Metrics writes no `r`. The explorer keeps the committed temporary search in the URL when the saved view’s range changes. It waits for the project's environments before it opens the rows, as Render opens the modal once its project is read, and keeps a stored environment by its id when they cannot be read.

### Operators per field (read from the bundle, 2026-11-19, w3-routine/m523)

Read without sign-in from Render's public dashboard bundle: `https://dashboard.render.com/` loads `assets/index-*.js`, and following its `./*.js` imports to a fixpoint fetches about 450 chunks. `ProjectLogs-*.js` builds the fields (`ProjectLogs-DdJvXDu8.js` that day), `SavedViewFiltersModal-*.js` draws the rows and builds the saved document (`SavedViewFiltersModal-C9MBDKkv.js`), and `git-*.js` holds the generated GraphQL enums (`git-DtnyV415.js`). The hashes change with every Render deploy, so find the chunks by name.

| field | operators | values | view types |
| --- | --- | --- | --- |
| Environment | `IS` | one of the project's environments | both |
| Resource | `IS`, `IS_NOT` | the project's resources | both |
| Resource Type | `IS`, `IS_NOT` | Services, Cron jobs, Postgres, Key Value | both |
| Level | `IS`, `IS_NOT` | the label's values in the project's logs | both |
| Instance | `IS`, `IS_NOT` | the label's values | both |
| Text Search | `CONTAINS` | free text | Application Logs |
| Method | `IS`, `IS_NOT` | the label's values | Request Logs |
| Status Code | `IS`, `IS_NOT` | the label's values | Request Logs |
| Host | `IS`, `IS_NOT` | the label's values | Request Logs |
| Path | `IS`, `IS_NOT` | the label's values | Request Logs |
| Time Range | `IS` | one preset, Last hour … Last 7 days ([re-read 2026-12-09](#the-modals-rows-re-read-2026-12-09-w2090)) | both |

- **Labels.** A field that takes many values labels its operators `is one of` (`IS`) and `is not one of` (`IS_NOT`). A field that takes one labels them `is`, `is not` and `contains`. Environment and Time Range declare no `operators`, so the modal draws them as `is` with one value.
- **Values.** Level, Instance, Method, Status Code, Host and Path list the values Render's `logValues(input: {label, logQuery: {project, ownerId, region, …}})` answers for the project, many at a time.
- **The saved document** is `{"version": 1, "filters": [{"field", "operator", "values"}], "timeRange": {"relative": "<preset>"}, "display": {…}}`. The time range is not a filter row: it is the top-level `timeRange.relative`. `display` holds a metrics view's `aggregationMethod`, `requestGroupBy`, `groupBy` and `rootTasksOnly`.
- **The enums.** The saved-search filter field is `ENVIRONMENT | HOST | INSTANCE | LEVEL | METHOD | PATH | RESOURCE | RESOURCE_TYPE | RUN_ID | STATUS | STATUS_CODE | TASK | TASK_TYPE | TEXT_SEARCH | VERSION` (`RUN_ID`, `STATUS`, `TASK`, `TASK_TYPE` and `VERSION` serve Render Workflows, a non-goal: the Workflow Runs view, `ProjectWorkflowRuns-*.js`, filters on `RUN_ID`, `STATUS` and `VERSION`). Its operator is `CONTAINS | IS | IS_NOT`. The log query's own filter operator is `INCLUDES | EXCLUDES`.
- **bex's document.** Until [w3-routine/083](../../.pm/w3-routine/done/083.md) (2026-11-20) bex spelled every field Render's way but two and wrote no `display`: Text Search was `TEXT` with `IS`, not `TEXT_SEARCH` with `CONTAINS`, and the time range a `TIME_RANGE` filter row, not `timeRange.relative`. bex now stores and answers Render's shape, keeps `display` as written, and still reads its earlier spellings ([ADR010 § Project views](../ADR010-observability.md#project-views-one-stream-for-a-whole-project-w3-routinem505-2026-11-19)).

## Service Metrics (re-checked 2026-11-19, w3-routine/m508)

Render's own page could not be looked at again: the capture above is the last read of the reference workspace, and it hid the view (no sidebar entry, no New View option, `/project/{prj}/observability/metrics?savedSearchId=…` redirecting to `/`). Everything below comes from Render's docs and its dashboard bundle, read 2026-11-19.

- **Docs.** [render.com/docs/projects](https://render.com/docs/projects) § View logs, metrics, and task runs lists **Service Metrics** among the default views, under **Observability** in the left pane of a project or environment: "View and aggregate service metrics". [render.com/docs/service-metrics](https://render.com/docs/service-metrics) § Metrics across a project or environment: "Projects and environments display metrics for all of their services on the Service Metrics page." Services must be in the same region to appear. Neither page names the page's charts, its group-by or a plan gate for the page itself.
- **Charts.** The docs name the service metrics only per service: CPU and memory (every service but static sites), HTTP requests and response times (web services; response times on Pro and higher), outbound bandwidth (every service type), and database activity for Postgres and Key Value. Render's per-service Metrics page draws CPU, Memory, Total Instances, Total Requests, Response Times and Outbound Bandwidth ([metrics-page.md](metrics-page.md)).
- **Group-by.** The bundle's metrics-view group-by is `NONE | RESOURCE | STATUS_CODE`. A view's filter document is the same `{filters, version}` as a log view's, and the default `METRICS` view's is empty.
- **What bex builds from it (w3-routine/m508).** One page per `METRICS` view at Render's route, listed in the sidebar and offered by New View: CPU, Memory and Total Instances (one line per resource, its instances added up), Total Requests (group by resource, status code or none), Response Times (one line per resource, Pro and higher) and Outbound Bandwidth, every resource the view's filters keep in one read. Which chart reads which resource type, and every choice the docs leave open, is recorded in [ADR010 § Project views](../ADR010-observability.md) and the [ADR018](../ADR018-render-parity.md) Projects row. Its chart set, its group-by's place and whether Postgres and Key Value appear were unverified until the page's gate left ([below](#service-metrics-once-the-gate-left-2026-12-07-w1257)).

## Service Metrics, once the gate left (2026-12-07, w1/257)

The `project_metrics` gate has left Render's bundle: the route has no loader, and every project's sidebar and New View list Service Metrics. This comes from the page's code (the `ProjectMetrics` and `project-metrics-config` chunks, read as text with no sign-in), not from a look at a running page.

- **Toolbar:** time range, Environment (only with two or more), a Resource type multi-select (Services, Cron jobs, Postgres, Key Value) and the Region picker.
- **Sections,** each drawn only when the project has a resource of its kind:
  - Application Metrics (a service other than a static site, or a cron job): Memory, CPU and Disk Usage, with an Aggregation selector (None by default, Min, Average, Max).
  - Network Metrics (a service other than a cron job): Total Requests, with **Group by** on its title (Resource, Status code); Response Times at p90 only (Pro and higher); Outbound Bandwidth.
  - Postgres Metrics: Active Connections, Memory, CPU, Disk Usage.
  - Key Value Metrics: Active Connections, Memory, CPU.
- **View:** a `METRICS` saved search keeps the time range, the Environment and Resource Type filters and the display choices (`display.aggregationMethod`, `display.requestGroupBy`). Edit view offers those five fields.
- **The page's choices** (re-read 2026-12-08, w2/m854, from `ProjectMetrics-DWnEm021.js`, `project-metrics-config-Wtie0srt.js`, `metrics-DAZN1FxS.js` and `SavedViewFiltersModal-BlXT4CLi.js`, resolved through the entry page's import map):
  - **Page state, not the URL.** The page reads only `savedSearchId` from its URL. Its range, Environment, Resource types, Aggregation and Group by are React state, opened on the view's stored choices (its `pt`) or on the defaults (`D`: Last 12 hours, no environment, no type, None, Resource), so a reload or a shared link opens the view's choices again. The page remounts after Edit view saves, opening on the new ones.
  - **Reading a view.** Time Range is `timeRange.relative` when it is a preset; Environment the first `ENVIRONMENT` row with `IS`; Resource types every `RESOURCE_TYPE` row with `IS`, kept to `server`, `cron_job`, `postgres` and `redis`; Aggregation `display.aggregationMethod` when it is a value of the aggregation enum; Group by `display.requestGroupBy` when it is `RESOURCE` or `STATUS_CODE`. Anything else reads as the default, and an environment the project no longer has as All.
  - **Environment** is a select titled `Environment`, offered with two environments or more: `All` and each environment. It adds `{field: ENVIRONMENT, values: [evm]}` to every chart's `filters`. It does not hide a section: sections count the project's resources in the region, whatever the environment.
  - **Resource type** is a multi-select titled `Resource type`. Its button reads `All` with none picked, the type's label with one, and the count with more; its menu has a `Filter` box, **Clear filters** while a type is picked, and the four types (Services, Cron jobs, Postgres, Key Value).
  - **Aggregation** is a ghost select titled `Aggregation` on Application Metrics' header: None, Min, Average, Max (`NONE`, `MIN`, `AVG`, `MAX`). Under None its three charts read each instance; under the others they send `aggregateBy: [RESOURCE]`. Postgres and Key Value keep `NONE`.
  - **Edit view** for a `METRICS` view lists Resource Type (`is one of`, Render's spelling), Environment (`is`, one, or `Unknown environment` for one the project no longer has), Time Range (the presets), Aggregation (None, Min, Average, Max) and Request Grouping (Resource, Status code), each `is` one value but Resource Type. With no rows it reads _"No filters. Showing all metrics with default settings."_ Saving writes `display` from the Aggregation and Request Grouping rows (a value of the aggregation enum, and of the group-by enum `NONE | RESOURCE | STATUS_CODE`), and no `display` when neither row holds one.
- **Empty states and refusals,** verbatim, each with its button:

  | when | title | body | button |
  | --- | --- | --- | --- |
  | the project has no section in the region (no toolbar drawn) | Nothing to chart yet | This project doesn't have any services, cron jobs, or data stores yet. Metrics will appear here once you add one. | Back to project |
  | the Resource type control keeps no section | No resources match the filters | This project doesn't have any resources of the selected types. Reset the filters to chart everything in the project. | Reset filters |
  | every drawn chart answered, none failed, none has a point | No metrics yet | None of this project's resources have reported metrics for the selected time range and filters. If everything was just created, data usually appears shortly after a resource starts running; otherwise, try resetting the filters below. | Reset filters |
  | `multiple_regions`, no region picked, the project query failed (`regions_unavailable`) | Metrics aren't available for this project | This project's resources span more than one region, and its regions couldn't be loaded. Reload the page to try again. | Back to project |
  | `multiple_regions`, no region picked | Metrics aren't available for this project | This project's resources are hosted separately from each other, and metrics can only be charted for resources hosted together. Combining them isn't supported yet. | Back to project |
  | `unsupported_region`, or `multiple_regions` with a region picked | Metrics aren't available for this region | Some of this region's resources are hosted separately from the rest, and metrics can only be charted for resources hosted together. Combining them isn't supported yet. | Back to project |
  | `too_many_resources` | Metrics aren't available for this project | This project has too many resources for metrics to cover in one view yet. | Back to project |

  Back to project links the project's overview; Reset filters returns every control to the defaults (`D`), the range too. A refusal is read from the drawn charts' errors and comes first, then No resources match, then No metrics yet.

- **bex's page** draws these sections and charts since `w2/m853`, each from the queries [below](#queries-read-2026-12-08-w2m852), and since `w2/m854` its toolbar, Aggregation, Edit view fields, choices and empty states as above, in eight locales: the range, Environment, Resource type and Region; Application Metrics' Aggregation; Total Requests' Group by on Resource or Status code; a view opening on its stored choices and nothing kept in the URL; Render's words for every empty state and refusal. bex-api names a refusal's code in `extensions.code`, which bex's page reads, and since [w2/087](../../.pm/w2/done/087.md) in `extensions.errorCode` too, where Render's page reads it. Its Edit view writes Resource Type in Render's spelling since [w2/088](../../.pm/w2/done/088.md). Since [w2/090](../../.pm/w2/done/090.md) its Resource type menu has Render's `Filter` box, with Clear filters and the picked types first and No results, and its Edit view opens with one empty row, drops a row left empty and names a gone environment `Unknown environment`; until then the menu had no Filter box, and the Edit view started with no rows, asked for a value in every row and showed a gone environment by its id. Each chart named its series in a legend under it, where Render's line charts name them only on hover, until [w2/089](../../.pm/w2/done/089.md) dropped the legend under bex's line charts and gave a series the hue its key picks ([§ Series hues and legends](metrics-page.md#series-hues-and-legends-w2089-2026-12-09)).

### Queries (read 2026-12-08, w2/m852)

Read as text with no sign-in from Render's public dashboard bundle, entry `index-oEQgs4-r.js`: `ProjectMetrics-Bb5ZL441.js` builds each chart's input, `project-metrics-config-B9dSc5PE.js` holds the sections and resource types, `metrics-nvF-N9iM.js` the GraphQL document and the time ranges, and `git-CJzHfYPX.js` the generated enums. The hashes change with every Render deploy, so find the chunks by name. Nothing here comes from a running page or a signed-in session.

- **The document.** Every chart sends the query Render's service Metrics page sends too, and reads its series under `series`. `metrics` answers a `MetricsResult`, not a list (the bundle's `__typename`s are `MetricsResult`, `MetricSeries`, `MetricResultLabel`, `MetricResultParameters` and `MetricValue`):

  ```graphql
  query metrics($query: MetricsQueryInput!) {
    metrics(query: $query) {
      series {
        unit
        labels {
          field
          value
        }
        parameters {
          quantile
        }
        values {
          time
          value
        }
      }
    }
  }
  ```

- **Filters.** Every chart's `filters` are, in order: `{field: PROJECT, values: [prj]}`; `{field: REGION, values: [region]}` when the Region picker holds one; `{field: ENVIRONMENT, values: [evm]}` when an environment is picked; and `{field: RESOURCE_TYPE, values: [...]}`, the section's types.
- **Resource types** are spelled `server` (every service, a static site included), `cron_job`, `postgres` and `redis`, labelled Services, Cron jobs, Postgres and Key Value. A section's types are Application `server`, `cron_job`; Network `server`; Postgres `postgres`; Key Value `redis`, narrowed to those the Resource type control picks. A section left with none is not read. The same values go into a view's saved document, a log view's too: `ProjectLogs` takes its Resource Type options from the same map.
- **`filterDocument`** is sent beside `filters` on every preset range (a custom range sends none). It is the document the page would save from its current controls: `{version: 1, timeRange: {relative: "12h"}, filters: [{field: ENVIRONMENT, operator: IS, values: [evm]}, {field: RESOURCE_TYPE, operator: IS, values: [...picked]}], display: {aggregationMethod: "NONE", requestGroupBy: "RESOURCE"}}`. Each filter row is there only when its control is set. Its `display` holds the defaults, not the current choices, so the document scopes the read and the query's own fields aggregate it. Its `RESOURCE_TYPE` is what the control picked, while `filters` names the section's share of it.
- **Window.** `start` and `end` are ISO times: the preset back from the end of the current minute (`30m`, `1h`, `4h`, `12h` by default, `24h`, `2d`, `7d`, `14d`, `30d`), or the custom range. The app resolution is 30 s up to 12 hours, 60 s up to 2 days, 600 s up to 7 days and 3600 s beyond. The request resolution is 240 s up to 12 hours, 1800 s up to 2 days and 86400 s beyond.
- **The 13 charts.** "app" and "request" are the two resolutions above.

  | section | chart | `name` | `aggregationMethod` | `aggregateBy` | `parameters` | resolution |
  | --- | --- | --- | --- | --- | --- | --- |
  | Application | Memory | `MEMORY` | the Aggregation control: `NONE` (default), `MIN`, `AVG` or `MAX` | `[RESOURCE]`, except under `NONE` | — | app |
  | Application | CPU | `CPU` | as Memory | as Memory | — | app |
  | Application | Disk Usage | `DISK_USAGE` | as Memory | as Memory | — | app |
  | Network | Total Requests | `HTTP_REQUESTS` | `SUM` | Group by: `[RESOURCE]` (default) or `[STATUS_CODE]` | — | request |
  | Network | Response Times (p90) | `HTTP_LATENCY` | `QUANTILE` | `[RESOURCE]` | `[{quantile: 0.9}]` | request |
  | Network | Outbound Bandwidth | `BANDWIDTH` | `NONE` | — | — | app |
  | Postgres | Active Connections | `ACTIVE_CONNECTIONS` | `NONE` | — | — | app |
  | Postgres | Memory | `MEMORY` | `NONE` | — | — | app |
  | Postgres | CPU | `CPU` | `NONE` | — | — | app |
  | Postgres | Disk Usage | `DISK_USAGE` | `NONE` | — | — | app |
  | Key Value | Active Connections | `ACTIVE_CONNECTIONS` | `NONE` | — | — | app |
  | Key Value | Memory | `MEMORY` | `NONE` | — | — | app |
  | Key Value | CPU | `CPU` | `NONE` | — | — | app |

  Response Times is not read at all on a plan without response times; the chart shows the upgrade prompt instead. Outbound Bandwidth is asked at the app resolution, 30 s on the default range, where the service page asks 3600 s.

- **Labels the page reads.** Every chart but Total Requests keys a series by `RESOURCE`. `RESOURCE` alone names the resource. `RESOURCE` with `INSTANCE` is `<resource>-<the instance's last "-" segment>`, drawn as `<resource name> · <segment>`. A resource's name gains its environment when a resource in another environment has the same name, and its kind (the service type, Postgres or Key Value) when another resource in its own environment has it: `<name> (<environment>)`, `<name> (<kind>)` or `<name> (<environment>, <kind>)` (its `We`, re-read 2026-12-08, w2/m853). A resource the page has no name for keeps its key. Total Requests keys by its group, `RESOURCE` or `STATUS_CODE`, and draws a status code as it is. The aggregation enum is `AVG | MAX | MIN | NONE | QUANTILE | SUM`. The filter field enum is `BUILD | CUSTOM | DEFINITION_TYPE | ENVIRONMENT | HOST | INSTANCE | IS_ROOT_TASK | LEVEL | METHOD | PATH | PROJECT | REGION | RESOURCE | RESOURCE_TYPE | RUN_ID | SANDBOX_STATE | SERVICE | STATUS_CODE | TASK_NAME | TASK_STATE | TRAFFIC_DIRECTION | TRAFFIC_SOURCE | WORKFLOW_VERSION_NAME`.
- **Refusals the page reads** come from `graphQLErrors[].extensions.errorCode`: `multiple_regions`, `unsupported_region` and `too_many_resources`, each an empty state with its own reason. `multiple_regions` reads as `unsupported_region` once a region is picked. The shared errors helper accepts only a code on its list (46 codes in `errors-DdfrP68_.js`, re-read 2026-12-08 by w2/087) and reads `extensions.code` as a number, the HTTP status (403, 404, 429, 502 to 504).
- **Sections.** The page counts a section from its project query's resources in the picked region (its `Ot`): Application for a service other than a static site, or a cron job; Network for a service other than a cron job; Postgres and Key Value for one of their own. On a failed project query it draws Application and Network. A project with none says "Nothing to chart yet"; sections the Resource type control leaves none of say "No resources match the filters".
- **bex** answers each of these queries since w2/m852, and its page sends them since w2/m853, as recorded in [ADR010 § Project views: Service Metrics](../ADR010-observability.md#project-views-service-metrics-w3-routinem508-2026-11-19). Its GraphQL errors carry the code as `extensions.errorCode` beside bex's own `extensions.code` since [w2/087](../../.pm/w2/done/087.md), so `multiple_regions` and `too_many_resources` reach a client of Render's shape ([ADR018 § API contract](../ADR018/api-contract.md)).

## Levels (re-read 2026-11-20, w3-routine/086)

Read-only, from the same signed-in workspace's private GraphQL and dashboard bundle (`Logs-*.js`, `log-filters-*.js`), for w3-routine/086.

- **Values.** `logValues(input: {label: LEVEL, logQuery: {project, ownerId, region, filters: [LOG_TYPE], filterDocument, …}})` answers `["debug","info","notice","warning","error","critical","alert","emergency"]` for `app` and for `request` logs, in two projects, whatever they logged: the eight [render.com/docs/logging](https://render.com/docs/logging) lists for the level mark and the `level` filter. The search box's `level:` examples are the same eight (`info, debug, warning, error, notice, critical, alert, emergency`).
- **Lines.** A JSON line with `"level":"warn"` carries `LEVEL` `warning`; one with `"level":"info"` and the word `fatal:` in its message carries `info`. No line in the 30 days read carried `notice`, `critical`, `alert` or `emergency`. A line whose `LEVEL` is not one of the eight is drawn as `info`.
- **Marks.** The level mark is the info icon for `info` and `notice`, a debug icon for `debug`, the warning icon for `warning` and the error icon for `error`, `critical`, `alert` and `emergency`. Its colour is info's purple for `info`, debug's grey (`--logs-v2-log-line-icon-debug`, `#8f8f8f` light, `#c7c7c7` dark) for `debug` and `notice`, orange for `warning` and red for the error four. The `debug`, `info` and `notice` marks show only while the row is hovered or highlighted. Rows take debug's, info's, warning's or error's tint by the same grouping, `notice` with `debug`.

## Line detail view (read 2026-11-22, w4/m552)

Render's changelog of 2025-12-17, "Improved logs UX in the Render dashboard and CLI", says _"Click individual log lines to open a detail view"_. Render's dashboard no longer has one. This section was read without sign-in from Render's public dashboard bundle on 2026-11-22: `index-BR2q8yex.js` and its imports followed to a fixpoint, 457 chunks, with the log explorer in `Logs-CxB-g50N.js`.

- **What the changelog showed.** The entry's dashboard GIF (`8993b320…-908x720.gif`, recorded 2025-12-18) shows a panel over the right part of the explorer. Clicking a line opens it, and the line stays highlighted in the list.
  - The header holds the level (`INFO`), the local date and time (`Dec 18, 2025 at 10:41:32 EST`), a `…` menu and a close `×`.
  - **Log data** is a table of the line's labels as `name value` rows, each with its own `…`. An app line has `level` and `instance_id`. A request line has `level`, `method`, `status_code`, `host` and `path`.
  - **Raw log** is the message in a box with a copy button.
  - The footer reads _Press ↑ ↓ to navigate logs_ and links **Docs**.
  - The same GIF's Options menu (Copy logs, Share log view, Newest last, Display) is not today's (Copy logs, Order by, Display, Theme Settings; [§ The view page](#the-view-page)), so the explorer has been rebuilt since.
- **What the bundle has now: no detail view.**
  - A row (`data-testid="log-line"`, `role="option"`) has no click handler. The list (`role="listbox"`) handles only scroll, mouse move and mouse leave, which track the hovered row for its row menu. A row is `aria-selected` only while it is the View in context line or its row menu is open.
  - No chunk of the 457 contains `Raw log`, `Log data` or `navigate logs`.
  - The arrow keys, Page Up/Down, Home and End (`NAVIGATE_VIEWER`) scroll the list by 50 px, by 200 px or to an end. There is no row cursor to open a line from.
  - The one trace left is `LogViewerDateHeader`'s `isLogLineSelected` prop, which the list passes as `false` on every date row.
  - [render.com/docs/logging](https://render.com/docs/logging) § Inspecting a log line names no detail view. The time shows the full timestamp on hover, and the service and instance add a search filter on click.
- **So every point w4/m552 set out to record is absent:** what opens the view, how a click is told from a text selection, its layout at each width, its fields with their labels and order, its actions, how it closes, and whether it follows Live tail. bex builds no detail view ([ADR018](../ADR018-render-parity.md) "Log explorer display and shortcuts").
- **What a line offers instead** (the same chunk):
  - the row menu ([§ The view page](#the-view-page));
  - a click on the instance (`LogLineInstanceId`, tooltip _Click to filter to instance `<id>`_), which adds it as a filter;
  - in a project view, the `[resource]` tag's hover card, `name (id)` (`LogLineFieldLabel`);
  - the time's hover card (`TimestampTooltipContent`), described in [§ The time card](#the-time-card-re-read-2026-11-23-w4716).

## The time card (re-read 2026-11-23, w4/716)

Re-read without sign-in from the same bundle (`index-BR2q8yex.js`, 457 chunks): `TimestampTooltipContent` in `Logs-CxB-g50N.js`, its duration format in `utils-BdmSGzxa.js` and its copy button in `CopyableText-punsDGpP.js`.

- **Rows.** A `dl` of `label:` and value pairs, in this order. Each value sits in a copy button whose accessible name is `Copy <label>`; its tooltip reads _Copy_, then _Copied!_ for 2 seconds after a click.
  - The viewer's zone, named by en-US's short zone name (`PST`, `GMT+8`, `UTC`; `Local` when there is none). It shows `MMM D hh:mm:ss A` on the viewer's clock (`Nov 22 06:41:32 PM`) and copies `YYYY-MM-DDTHH:mm:ss.SSSZ` (`2026-11-22T10:41:32.123-08:00`).
  - **UTC**, left out when the zone row is already `UTC`. It shows `MMM D hh:mm:ss A` in UTC and copies the ISO string (`2026-11-22T18:41:32.123Z`).
  - **Timestamp**, the instant's Unix milliseconds, shown and copied.
  - **From previous**, the time since the line before. The list passes each line its predecessor in the loaded logs, which run oldest first whichever order is shown, so it is the older neighbour, and the oldest loaded line has none.
  - **From start**, the time since the `startedAt` the explorer is given. A service's deploy page and a cron job's deploy page pass `new Date(deploy.createdAt)` whatever range is picked, and a cron job's build page (`buildForCronJobWithTrigger`) and the build-source drawer pass `new Date(build.createdAt)`. Runtime, project, job and datastore logs pass none.
- **The gaps** use Render's duration format, the one its cron runs use: under 1 ms one significant digit (`0ms`), whole milliseconds under 100 ms (`42ms`), tenths of a second under a minute (`1.2s`, `59.9s`), then whole seconds as `3m 4s`, minutes as `2h 5m` and hours as `1d 3h`, a zero second part dropped (`1m`). A negative span reads `-` and its size.
- **The same card behind other times.** The chunk's generic `TimestampTooltip` wraps any trigger in this card without the gaps. Render shows it behind a deploy's, build's or run's `<n> ago`, a Postgres snapshot's and restore's time, the build-source drawer's time and the inspector timeline.
- **bex** has shown these rows since [w4/716](../../.pm/w4/done/716.md) (2026-11-23). A log line adds From previous and, on a deploy's log, From start. The time reads in the dashboard language (`11月22日 下午06:41:32`). The zone name and copied strings match Render's. Since [w1/m878](../../.pm/w1/done/m878/README.md), the most recent row copy confirms in its tooltip for two seconds while the time card stays open.

## The log query

The page asks Render's private GraphQL for the whole project in one query, not one per service:

```graphql
query logs($query: LogQueryInput!) {
  logs(query: $query) {
    logs {
      id
      labels {
        label
        value
      }
      timestamp
      text
    }
    nextEndTime
    nextStartTime
    hasMore
  }
}
```

```json
{
  "query": {
    "start": "2026-11-19T07:15:26.843Z",
    "end": "2026-11-19T08:15:26.843Z",
    "filters": [
      { "field": "LOG_TYPE", "operator": "INCLUDES", "values": ["app"] }
    ],
    "ownerId": "tea-…",
    "pageSize": 50,
    "region": "oregon",
    "project": "prj-…",
    "filterDocument": { "filters": [], "version": 1 },
    "direction": "BACKWARD"
  }
}
```

- The view's filter document travels as `filterDocument`; the server resolves the project's resources.
- Each line's labels are a subset of `SERVICE`, `DEPLOY`, `INSTANCE`, `LEVEL` and `LOG_TYPE`, in that order. A cron run's own `==> Cron job run started` line has only `SERVICE` and `LOG_TYPE`.
- 50 lines a page; `hasMore` with `nextStartTime`/`nextEndTime` for the next page.

## What bex had before w3-routine/m505 (2026-11-19)

Per-service Logs and Metrics pages, and datastore Logs and Metrics tabs. The project sidebar (`dashboard/src/common/components/dashboard-layout/project-sidebar.tsx`) has only Overview and Settings, and the project routes are only `project.$projectId.index.tsx` and `project.$projectId.settings.tsx`. REST `GET /v1/logs` and `/v1/logs/subscribe` already take up to 20 `resource` values (`maxLogResources`); GraphQL `logs` takes one `resource`; GraphQL `metrics` already fans out over several `RESOURCE` values (`checkFanOut`).
