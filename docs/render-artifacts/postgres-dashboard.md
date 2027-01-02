# Render Postgres dashboard: sidebar, routes and pages

Read 2026-11-25 for w3-routine/m641 from Render's public dashboard bundle, without sign-in. Not walked signed in: the bundle is the evidence, as it was for w3-routine/m555 and w3-routine/m556.

**Evidence.** `https://dashboard.render.com/` loads `assets/index-BPMVVQol.js` (sha256 `4eb3557f6970…`), which holds the Postgres layout, its route table and most of its pages. Its imports `AsyncComponents-iAj2RoG_.js` (`40cc59e5dee5…`), `DatabaseMetrics-BTF8-Jmy.js` (`7b9afc7cb5a3…`) and `VersionUpgrade-DGn9cPAO.js` (`e108aafc2e6d…`) hold the Metrics and version-upgrade pages. The hashes change with every Render deploy, so find the layout by its title map, the frozen object holding `"/recovery":"Recovery"`, as [metrics-page.md § Status-code label](metrics-page.md#status-code-label-w3-routine080-2026-11-20) describes the method.

## Title map

`"" Info, /info Info, /metrics Metrics, /logs Logs, /plan Plan, /recovery Recovery, /sharing Sharing, /apps Apps`; `/upgrade`, `/high-availability-upgrade` and `/version-upgrade` map to `null`, so they are sub-pages with no sidebar title.

## Sidebar

The layout hands the shared resource shell `project: "datastores"` and this sidebar:

| Group | Entries, in order | Gate |
| --- | --- | --- |
| top level | **Info** (`/d/<id>/info`, also active on the bare `/d/<id>`) | — |
| Monitor | **Logs**, **Metrics** | Logs with `viewDatabaseLogs`, Metrics with `viewDatabaseMetrics`; the group is empty without both |
| Manage | **Plan** (also active on `/high-availability-upgrade`), **Apps**, Sharing (badged Legacy), **Recovery** | Plan, Apps and Recovery on a primary only; Sharing behind the `share-postgres` and `grandfather-owners-into-sharing` flags |

- Before the database loads, the sidebar already draws Info, Logs and Metrics (`initialSideNav`).
- A read replica gets Info and Monitor only, and its Info is also active on `/plan`.
- The back link reads **Dashboard** (`/`), or **Environment** when the database sits in a project environment.

## Routes

`/d/:id` renders the layout, with these children:

| Path | Page |
| --- | --- |
| `*`, `info` | Info (the bare URL shows Info with the URL unchanged, and so does any unknown sub-path) |
| `apps` | Apps |
| `recovery` | Recovery |
| `metrics`, `metrics/:period` | Metrics |
| `sharing` | Sharing (legacy) |
| `logs` | Logs |
| `plan` | Plan (a replica gets its own plan page) |
| `upgrade` | replaces itself with `/plan`, search and hash kept |
| `high-availability-upgrade` | a primary replaces it with `/plan`, search kept; a replica gets the HA upgrade page |
| `version-upgrade` | the "Postgres Version Upgrades" page |

The layout's document title is `<name> ・ Database` on every page. Its header carries View docs and Connect, and its plan badge links `/plan` (a replica without update permission: `info#postgres-instance`). Its banners are the suspension notice, scheduled maintenance and a Stripe connection.

## Pages

Each page's cards, in Render's order:

- **Info** (`eI`): the clone, expiry and storage-almost-full banners, the title "Info", then **General** (Name, Created, Status, PostgreSQL Version, Region, **Read Replicas** with Add Read Replica, or a replica's Primary link, Storage, Storage Autoscaling, Datadog API key, **Connection Pool**), a replica's compute plan (replicas only), **Connections** (Hostname, Port, Database, Username, Password, Internal and External Database URL, PSQL Command, and the two Connection Pool URLs while pooling is on), **Credential Rotation** (primary; titled **Credentials** while it cannot be used), **Networking** (the IP allow list, primary), a log stream override, **PostgreSQL Configuration Overrides**, and the delete card, which also holds **Restart Database** and **Suspend Database**. The 2026-12-14 reading is in [Info cards](#info-cards-w6m1096).
- **Plan** (`vve`, primary): the storage-almost-full banner, **Compute** (`#compute`: the plan cards, Edit, then "Review your compute and storage selections" and Update compute), **Storage** (`#storage`), **Storage Autoscaling**, **High Availability** (`#high-availability`: the switch and "Manually trigger a failover"). No title heading.
- **Recovery** (`Vve`): the title "Recovery", **Point-in-Time Recovery**, the storage-almost-full banner, **Export**. A replica reads "Backups are only taken for primary databases."
- **Apps**: the title "Apps", pgAdmin and PgHero ([postgres-admin-apps.md](postgres-admin-apps.md)).
- **Logs** (`wve`): the full-screen log viewer.
- **Metrics** (`DatabaseMetricsWithPermission`): the time range and event filters, the Instance, Network and Database metric groups, then **table and index sizes**, **processes** and **top queries** (those three need `viewDatabaseConnectionInfo`).

**The two open points, settled.** Read Replicas render on Info, as a field of the General card. High Availability's controls render on Plan, as its last card.

## Page map (bex, w3-routine/m641)

Each card of bex's former single Postgres page goes to the page whose Render counterpart holds it:

| bex card (old anchor) | Page | Render counterpart |
| --- | --- | --- |
| General, titled Details until [w6/m1096](../../.pm/w6/done/m1096/README.md) (`#metadata`, and Render's `#general`) | Info | General |
| Connections (`#connection`, and Render's `#connections`) | Info | Connections |
| Access control (`#access-control`): credentials, IP allow list | Info, two cards since w6/m1096: Credential Rotation (`#credential-rotation`, which `#access-control` and Render's `#credentials` land on) and Networking (`#networking`) | Credential Rotation, Networking |
| Connection pool switch (in Access control until w6/m1096) | Info, the General card's last field | General's Connection Pool |
| Pooled connection strings (Access control's own reveal until w6/m1096) | Info, Connections, while pooling is on | Connections' Internal and External Connection Pool URL |
| SQL console (`#sql-console`) | Info | none; it sits before the danger zone |
| Danger zone (`#danger-zone`): delete, restart, suspend | Info | the delete card |
| Metrics (`#metrics`) | Metrics | the metric groups |
| Insights (`#insights`): sizes, processes, top queries, table scans, parameters | Metrics | sizes, processes, top queries |
| Plan (`#plan`) with its Storage row | Plan | Compute, Storage |
| Disk autoscaling (was in the Metrics card's disk header) | Plan, a row under Storage | Storage Autoscaling |
| High availability (`#high-availability`): the switch and failover | Plan | High Availability |
| Read replicas (in High availability until [w3-routine/116](../../.pm/w3-routine/done/116.md)) | Info, the General card, after its facts | General's Read Replicas |
| Apps (`#apps`) | Apps | Apps |
| Recovery (`#recovery`) | Recovery | Point-in-Time Recovery, Export |

## What bex does (w3-routine/m641)

- A Postgres database's pages swap the workspace nav for this sidebar: the back link (Dashboard), the name, Info / Monitor: Logs, Metrics / Manage: Plan, Apps, Recovery. A Viewer or a Billing member (denied `can_view_logs`) gets no Logs, a Billing member (denied `can_view_activity`) no Metrics, and an emptied group goes.
- `/databases/<id>` and `/databases/<id>/info` show Info; `/logs`, `/metrics`, `/plan`, `/apps` and `/recovery` show their pages, each with its sidebar label as its heading and a document title led by it ("Recovery ・ orders ・ Database ・ bex Dashboard"). Render's `/d/<id>/<page>` reaches them through the `/d/` alias, query and hash kept.
- `/upgrade` lands on `/plan`, `/high-availability-upgrade` on `/plan#high-availability`, `/metrics/<period>` on `/metrics`, and `/version-upgrade`, `/sharing` and any other sub-path on Info.
- The old single page's links land on their page: `?tab=logs` on `/logs` with its range and filter keys, and each anchor of a card that left Info on that card's page, the hash kept.
- A database's read replicas, with Add read replica and each replica's Remove, are a field of Info's General card, under its facts, as Render's General card lists Read Replicas ([w3-routine/116](../../.pm/w3-routine/done/116.md), 2026-11-27). The Connection Pool switch follows them ([Info cards](#info-cards-w6m1096)). Plan's High Availability card holds only the switch and failover.
- Logs and Metrics draw no database header, as Render's do ([w3-routine/117](../../.pm/w3-routine/done/117.md), 2026-11-27): each opens on its heading, then the log viewer's toolbar or the charts, and so does its loading frame. Render's Postgres layout passes `hideResourceHeader` on those two pages (`index-D5V4ZgbE.js`, through the fluid-layout hook of `CronJob-DioyV2Vf.js`), and a signed-in, read-only walk on 2026-11-25 confirmed it: Info draws the header, Logs (at 1440 and 390) and Metrics (at 1440) do not ([w3-routine/106](../../.pm/w3-routine/done/106.md)). The sidebar and the breadcrumb still name the database there. The clone banner stays above every page, Logs and Metrics included, since Render draws it in the layout's body, not under its header. Every other page keeps the header.

## Still apart

- A Key Value instance keeps its single page ([w3-routine/115](../../.pm/w3-routine/done/115.md), promoted to w3-routine/m649).
- Render's document title has no page name; bex's names the page first, as its service tabs do.
- Render's Sharing page (legacy, flagged) has no bex counterpart.
- The log stream override, which w3-routine/m641 left out while log streams were a non-goal, is built (w2/m1102): the Postgres's Info carries the service's Log Stream section after Networking ([observability-page.md](observability-page.md)). It was walked on production on 2026-12-15 (w6/m1099). A read replica's section is on the replica's own Info, after its Connections, as on Render ([Read replica pages](#read-replica-pages-w6m1158)).
- A read replica's own pages differ from Render's where [Read replica pages](#read-replica-pages-w6m1158) § Still apart says.

## Almost-full warning (w3-routine/m656)

Read 2026-11-25 from Render's public dashboard bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`) holds the rule and the banner, `database-BZ7Tvd7O.js` (`a0a69cc0775a…`) the query, and three of its imports the helpers: `urls-ubVUii_6.js` (`830179d15f15…`) the plan URL, `IntercomHandler-CwplQFZP.js` (`3ad80ad016f2…`) the support link and `plans-wgP2-MCL.js` (`852fd70ad525…`) the custom-plan test. Find the rule by `storageUsedPercent` beside `1073741824`.

- **Data.** The `database(id)` query asks for `storageUsedPercent`, `storageUsed` and `storageTotal` beside `...databaseFields`, whose fragment carries `diskSizeGiB` and `isMaxPlan`. The bundle reads all three through `Number()`, so their wire types are not visible; the byte counts do not fit GraphQL's 32-bit `Int` past 2 GiB.
- **Rule.** `total = Number(storageTotal)` and `percent = Number(storageUsedPercent)`. When both are non-zero, it warns if `percent > 80` and `(1 − percent / 100) × total / 1073741824 < 5`, that is more than 80% used and less than 5 GiB left. A missing or zero number never warns.
- **Copy.** "Your database is almost full. This may lead to errors reading from or writing to your database and can prevent automated backups. Consider clearing some space in your database or ‹ending›." The ending is one of three:

  | When | Ending | Link |
  | --- | --- | --- |
  | `isMaxPlan` | "contact support to update your custom compute plan" on a custom plan (its name matches `/(custom\|dedicated\|w\.)/i`), else "contact support to create a custom compute plan" | "contact support" opens Render's chat (`mailto:support@render.com`) |
  | `diskSizeGiB` is set (flexible storage) | "increase its storage" | `/d/<id>/plan#storage` |
  | otherwise | "upgrade to a compute plan with more storage" | `/d/<id>/plan` |

- **Look and placement.** An inline warning. Info draws it after the clone and expiry banners, above the title "Info"; a primary's Plan draws it first, above Compute; Recovery draws it under Point-in-Time Recovery, above Export.
- **Beside it.** Recovery's Create export is disabled when `Number(storageUsed) > 1099511627776`: "Exports are disabled for databases exceeding 1TB disk used." It is also disabled unless the database's status is `AVAILABLE`, with no tooltip for that (read 2026-12-28).

### What bex does (w3-routine/m656)

- GraphQL's `Database` carries the three fields: `storageTotal` and `storageUsed` as decimal strings, `storageUsedPercent` as a Float. REST and MCP do not carry them, since Render's public `postgres` objects (`diskSizeGB`, `diskAutoscalingEnabled`) and its MCP have no usage field.
- `storageTotal` is the database's logical size, `diskSizeGB` × 2^30 bytes, which is the capacity its Metrics page draws (w4/m91). `storageUsed` is the fullest instance volume's newest `kubelet_volume_stats_used_bytes` sample in the last ten minutes, from the series the Metrics page's disk graph reads: the primary's, the HA standby's and each read replica's volume, since each holds a full copy. `storageUsedPercent` is used over total.
- Writes fail only once the physical volume fills. Below 10 GiB the physical volume (Hetzner's floor) is larger than the logical size, so a small database can keep writing past its line and its percent can pass 100. bex warns at Render's line anyway, since Render's `storageTotal` is the provisioned size too.
- `storageUsed` and `storageUsedPercent` are null without a recent sample, after a failed read or one slower than 3 seconds, and for a member without `can_view_activity` (a Billing member, who cannot open Metrics either). `storageTotal` is always there. A query that selects none of the three makes no usage read.
- The dashboard reads the three in a query of their own (`DatabaseStorage`), so a database page never waits on the usage read. The warning appears once they answer and Render's rule holds.
- The endings: a plan whose storage is fixed (Free) gets "upgrade to a compute plan with more storage", linking `/databases/<id>/plan`. Storage already at its plan's maximum, which no plan grows further, gets "contact support to create a custom compute plan" as plain text. Any other database gets "increase its storage", linking `/databases/<id>/plan#storage`, the Plan page's Storage row. Render's `/d/<id>/plan#storage` lands there through the `/d/` alias, and so does `/databases/<id>#storage`.
- Placement: above Info's and Plan's headings, and on Recovery under its heading, above its one card. bex's Recovery card holds both point-in-time recovery and exports, so the warning cannot sit between them.
- Recovery's Create export reads the same `DatabaseStorage` query and disables the button when `Number(storageUsed) > 1099511627776` (1 TiB) with Render's tooltip ("Exports are disabled for databases exceeding 1TB disk used.") in all eight languages ([w3-routine/130](../../.pm/w3-routine/done/130.md)); null or smaller usage leaves it enabled. Render's REST `POST /postgres/{postgresId}/export` OpenAPI (`create-postgres-export`) and Postgres backup docs specify no 1 TB limit, so the dashboard rule is the whole parity. It is disabled as well while the database is not available, as on Render, and bex's tooltip says why: a suspended database has to be resumed, and any other has to be available first (w3-routine/307). Restore to new instance reads the backups and does not wait for the database.

### Still apart

- Render's "update your custom compute plan": bex has no custom plans.
- Render's "contact support" opens its chat; bex's is text, as bex has no support channel to link.

## Plan review (w3-routine/m674)

Read 2026-11-26 from Render's public dashboard bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`) holds the review component and the three pages that open it, `PlanPickerAddOns__Repricing-qgrymlMa.js` (`c8f0ec934566…`) the add-on price ratios, and `PlanSpec-DBr3UJW1.js` (`c0767418c043…`) the price format. Find the component by "Review your compute and storage selections." and its arithmetic by `billedInstances`.

- **One component** (`BN` in that build), a large modal: the title "Apply changes?", the lead, the line items, a rule, "Total" and its price, then an inline warning when the page passes one and an inline error when the change failed, and the footer's Cancel and the change's button. Each line has a small caps label, its figures (a plan's CPU and RAM, plus its connection limit where it has one), an Edit icon beside the last figure when the line has one, and its monthly price. Cancel and the close button return to editing with the choice kept (`resumeEditing`). Services' and cron jobs' compute changes open it too.
- **Compute change** (the Plan page's Compute section, Save): lead "Review your compute and storage selections."; lines **Compute plan** (the new plan, Edit "Edit compute plan" back to the picker), **High availability** when it is on ("Enabled", Edit "Edit high availability", which resets the change and scrolls to `#high-availability`), **Read replicas** when there are any ("1 replica", "2 replicas") and **Storage** unless the new plan is Free ("25 GB", or "25 GB (x3 instances)" when more than one instance bills); button **Update compute**; warning "Your database[ and its replicas] will be unavailable for a few seconds|minutes while updating.", seconds when high availability is on.
- **Storage change** (the Storage section, Save): lead "Review your storage selection."; the same lines priced at the new size, Compute plan without Edit, Storage with Edit "Edit storage" back to the field; button **Update storage**; no warning.
- **Arithmetic** (`WP`): billed instances = 1 + (HA ? 1 : 0) + replicas. The HA line is ⌊plan price × the HA ratio⌋, 1 in that chunk; replicas are count × plan price; storage is GB × the storage ratio ($0.30 per GB) × billed instances; the total is their sum. Prices print as `$<amount> / month`, with two decimals only when the amount has cents.

### What bex does (w3-routine/m674)

- `ReviewChangesDialog` (`dashboard/src/common/components/review-changes-dialog.tsx`) draws Render's component on the dashboard's `ConfirmDialog`. A Postgres plan change, a Postgres storage change, a Key Value plan change, and a service or cron job compute plan change (w3-routine/132) open it in place of the old confirm and the old direct Save. A service running multiple fixed paid instances lists **Additional instances** and multiplies Total by every running instance, while an autoscaled or Free service lists Compute plan alone; a cron job lists Compute plan alone priced per minute, and neither shows a warning. A failed change shows its error in the dialog and keeps it open.
- Every price comes from bex-api's price sheet through the plan catalogue: `monthlyUsd` for Compute plan, and `storageMonthlyUsdPerGB`, added to GraphQL's `DatabaseInstanceType` for this, for Storage ($0.21, ADR030; "0.00" for Free's included storage). An HA standby is priced like the primary because it meters like one (ADR030), and each read replica's instance and volume meter like the primary's (ADR009), which is Render's arithmetic at bex's prices. `dashboard/src/features/databases/lib/plan-review.ts` computes the lines in whole cents, so they add up to the total they show.
- A compute change's Storage line is the database's own storage, which a plan change leaves alone (w3-routine/298). Until 2026-12-28 a larger plan raised it to that plan's 5 or 10 GB. Like every other bex storage estimate, it prices the provisioned size while bex meters used bytes (ADR030).
- Render's copy, buttons, warnings and Edit targets, in all eight languages. Cancel on the storage review returns to the size field with the size kept, as Render's does.

### Still apart

- Render's prices print as `$55 / month`; bex's as `$55.00/month`, as its plan cards do.
- Render shows the plan picker read-only until Edit; bex's picker is always open, with its own Cancel and Save.

## Header (w3-routine/m675)

Read 2026-11-26 from Render's public dashboard bundle, without sign-in: `index-D5V4ZgbE.js` (sha256 `8d15889ace2d…`) holds the Postgres and Key Value layouts' header props and the Connect menu, `page-templates-TTlbtDSy.js` (`9e445c27098e…`) the resource header every resource page shares, `CronJob-DioyV2Vf.js` (`24992a6b22d2…`) the tabbed dropdown and its sections, `CodeSnippet-OVIRl2YL.js` (`0b982ada9d15…`) the value row, and `freeTierPlans-PE7Ufc9i.js` (`bdeec4934132…`) the Free-plan test. Find the Connect menu by "External traffic not allowed" beside "PSQL Command", and the header by `badge-link-upgrade-instance-path`.

- **Order.** The eyebrow, the Postgres icon and `POSTGRESQL` in small caps. Then one row: the name, the plan badge, an "Upgrade your instance" link on a Free plan, a "Blueprint managed" badge when a Blueprint manages the database, and at the row's end the actions, **View docs** then **Connect**, 24 px apart. Then the **Service ID** row with its copy button, then the banners.
- **What it lacks.** No status badge: the status is a field of Info's General card. No overflow menu: Suspend, Restart and Delete are on Info's delete card.
- **Plan badge.** The plan's name in a large highlight badge, linking `/d/<id>/plan`, or `info#postgres-instance` for a read replica whose viewer cannot update it. "Upgrade your instance" (a highlight link with a forward arrow) shows on a Free plan only and links the same place.
- **View docs.** A highlight link with an external-link icon, opening render.com/docs/postgresql-creating-connecting in a new tab.
- **Connect.** A secondary dropdown button, "Connect" with a chevron, opening a 22 rem panel (30 rem from Render's small breakpoint) aligned to the button's right edge, with two tabs:
  - **Internal**: the title "Internal Database URL", the line "All of your Render services in the same region can communicate internally over their private network." (its link opens the docs' internal connections), and the URL.
  - **External**: the title "External Database URL". With an IP allow list, the line "Connect from services outside of Render." and the URL, then **PSQL Command**, "Connect using the Render CLI", with `render psql <id>`. Without one, "External traffic not allowed. Add IP addresses in the Networking section.", its link going to Info's `#networking`, and neither the URL nor the command.
  - Opening the panel reads the three values in one request. A value already read is not read again until the database's user changes.
  - Each value is a dark 40 px single line with one button at its end: a spinner ("Loading...") while it is read, "Loading failed. Try again?" after an error (it reads again), and Copy ("Copied!", or "Failed to copy") once it is there.
  - A member without `viewDatabaseConnectionInfo` gets the button disabled, with the permission's message in a tooltip.
- **Suspended.** The header does not change: View docs and Connect stay, and the suspension notice is a banner under it.

### What bex does (w3-routine/m675, w3-routine/133)

- Info, Plan, Apps and Recovery have the header (`DatastoreHeader`, `dashboard/src/common/components/datastore-header.tsx`): the `POSTGRESQL` eyebrow with the database icon, then one row with the name, the plan badge (plus "Upgrade your instance" with a forward arrow on a Free plan, linking `/databases/<id>/plan`), and View docs and Connect at the row's end, then the **Service ID** row (`dpg-…`) with its copy button — and no status badge (status lives in Info's General card). At 390 the actions wrap under the name. Logs and Metrics have none, as on Render (w3-routine/117).
- The plan badge shows the plan's catalogue name and opens `/databases/<id>/plan`. View docs opens https://bex.co/docs/platform/postgres in a new tab.
- Connect (`dashboard/src/common/components/datastore-connect-menu.tsx`) has Render's two tabs, titles and lines, with bex's name where Render names itself. Its links go to bex's docs and CLI page. The command is `bex psql <id>`, the CLI's Render-compatible `psql` command.
- The external endpoint admits traffic once the database is public, bex's counterpart of a non-empty allow list. Until then the External tab shows Render's note, linking Info's Networking card (`#networking`), which holds the IP rules (w6/m1096; Access control, `#access-control`, until then, with `#networking` aliased to it, w3-routine/133).
- Opening the menu reads the URLs with the Info card's `databaseConnectionInfo` query, every time it opens. Closing it drops them. A failed read shows Render's retry on each value.
- A member who cannot reveal secrets (`can_view_sensitive`, or an Admin-only verb in a protected environment) gets Connect disabled, with the reason the Info card's Reveal gives.
- The header has no kebab. Suspend, Resume, Restart and Delete stay in Info's danger zone, and the list rows keep their menu.
- The pending frame reserves the eyebrow, the name and plan badge (plus "Upgrade your instance" when a cached Free database is pending), each action's own box with its own label, and the Service ID row (matching ready height at 1440 and 390, 0 px diff).

### Still apart

- Render reads the values once per page and keeps them. bex reads them each time Connect opens and drops them when it closes, as its Info card's Reveal does.

## New Postgres form: the version picker (w3-routine/m748)

Read 2026-12-03 from Render's public dashboard bundle, without signing in: `NewDatabase-BzpwgafQ.js` (sha256 `ff06ed5aafb1…`) and the operations in `database-DTOyNJ9G.js` (`1744b660bd52…`). Chunk names change with every deploy, so find the form by its `PostgreSQL Version` label.

- **Where the versions come from.** The form asks the API, `databasesMajorVersionsForNewInstance(ownerId) { version default warnings }`, and holds no list of its own: no chunk names 19, or any other major, as an option.
- **The picker.** A select labelled "PostgreSQL Version" with one option per returned version, titled with the bare number. It preselects the version marked `default` (the first one when none is), and there is no separate "default" or "latest" entry, so the form always sends the version it shows.
- **Warnings.** Under the select, a warning notice lists the selected version's `warnings`, as bullets when there are several. The strings come from the API, so what Render shows for 19, if anything, is not in the bundle. Its changelog and docs recommend 18 "for sensitive workloads until PostgreSQL 19's first minor release is published upstream and applied by Render".

### What bex does (w3-routine/m748)

- The picker lists 19, 18, 17, 16, 15, 14 and 13 as "PostgreSQL {n}" with 18 preselected, and the form sends the version shown. Its earlier "Default (latest)" entry, which sent no version, is gone: with 19 offered it would have named the wrong major.
- The list is the dashboard's own (`features/databases/lib/versions.ts`), held to the CRD's enum and the API's default major by `versions.test.ts`; bex-api has no `databasesMajorVersionsForNewInstance`.

### Still apart

- Render's per-version warnings. bex shows none for 19, because Render's wording is served by its API and was not read (`w3-routine/186`).
- Render titles an option with the bare number; bex writes "PostgreSQL {n}".
- Versions 11 and 12, which Render offers a workspace that already runs one, are not offered on bex.

## New Postgres form: the price (w3-routine/286)

Read 2026-12-28 from Render's public dashboard bundle, without sign-in: `NewDatabase-Do2278FJ.js` (sha256 `5eb7b65da145…`) holds the form and its action bar, `PlanPickerAddOns__Repricing-Bg5bnBvU.js` (`bb9ad9f3390c…`) the storage and High Availability rows with their arithmetic, and `AddOnTotal__Repricing-CQsfBE89.js` (`572b9c817068…`) the Monthly Total. Find them by "Databases are billed and prorated by the second."

- **Action bar.** The price is the sum of the selected line items and "/ month", or "—" while the storage value is invalid. After it come CPU, RAM and, except on Free, "`<n>` GB Storage", a button that scrolls to the storage field.
- **Beside each control.** High Availability shows the plan's price, whether the switch is on or off (dimmed while off), and nothing on a plan under 1 CPU. Storage shows GB × rate, "—" while invalid and $0 on Free.
  - Each control prices itself alone: the row hands `calcPrice` only its own line item, so the storage field names one instance's storage even with High Availability on. Only the Monthly Total and the bar bill it on every instance.
- **Monthly Total**, the form's last section: "Databases are billed and prorated by the second.", then **Compute** (the plan's name), **Storage** ("500 GB", or "500 GB (x2)" with High Availability on; "—" while invalid), **High Availability** ("Enabled", only while it is on) and **Total**.

### What bex does (w3-routine/286)

- The bar, the two controls and the Monthly Total show the same figures in the same places and order, in all eight languages. Until then the bar showed the plan's price alone, so `1c-2g` with 500 GB and High Availability read $28.00/month and billed $266.00.
- `databaseCreatePricing` (`dashboard/src/features/databases/lib/plan-review.ts`) prices the form with the Plan page's own arithmetic ([Plan review](#plan-review-w3-routinem674)) at bex's rates. An empty storage field prices the plan's own storage, which the create stores. The field takes 1 GB on any paid plan.
- A plan the price sheet does not list shows no price in the bar, and a catalogue without a storage rate shows "—", never the plan's price as the total.
- The loading frame reserves all of it from the cached catalogue.

### Still apart

- The bar's CPU and RAM are text on bex; Render's scroll to the plan list.
- Public Access, which Render's form does not have, stands between High Availability and the Monthly Total.

## New Postgres form: Storage Autoscaling (w3-routine/305)

Read 2026-12-29 from Render's public dashboard bundle, without sign-in: `PlanPickerAddOns__Repricing-Bg5bnBvU.js` (sha256 `bb9ad9f3390c…`) holds the form's rows and `index-D8BgFBVb.js` (`398a1a5dfc6b…`) the Plan page's card. Find both by "When your database is 90% full".

- **New Postgres.** Between Storage and High Availability, off by default: "When your database is 90% full, automatically increase its storage by 50% (rounded up to the nearest 5 GB). Max one increase per 6 hours. Learn more", the link going to its adding-storage docs. The switch has no price. Every paid plan offers it; on Free it is disabled, with no reason given.
- **Plan page.** The same words beside the switch on every plan, Free included.

### What bex does (w3-routine/305)

- Both pages draw one component, `DiskAutoscalingHint`: "At 90% full, storage grows by 50%, rounded up to 5 GB. Increases are permanent and limited to once every 6 hours.", then Learn more, to the storage section of bex's Postgres docs.
- On Free the form's switch is off and disabled and says "Free does not support disk autoscaling. Choose a paid plan.", as High Availability does under 1 CPU. The choice comes back with a paid plan, and a create on Free never sends it.
- The loading frames of both pages reserve the words.

## Info cards (w6/m1096)

Read 2026-12-14 from Render's public dashboard bundle, without sign-in: `index-CyDLP_q0.js` (sha256 `1837e4b2a707…`), which the page's import map serves for `index-C1TLYQNg.js`, holds the Info page and its General, Connections, credentials and Networking cards. `VariablesActionButtons-D-pbiaMI.js` (`bb28d43bc4b6…`) holds General's Created, Status, Region, Storage, Datadog API Key and Connection Pool fields, and `ConfirmDeleteModal-DyA-o-sg.js` (`5cbd1cf73f9e…`) Connection Pool's confirmation. Find the Info page by ``title:`Info` `` beside ``title:`Credentials` ``, and the field by ``label:`Connection Pool` ``.

- **Order.** Under the title "Info": **General**, a replica's compute plan (replicas only), **Connections**, the credentials card (primary), **Networking** (primary), a log stream override (when the workspace has service log streams), **PostgreSQL Configuration Overrides**, and the delete card.
- **General.** Name, Created ("Creating since" while it is created), Status, PostgreSQL Version, Region, Read Replicas (a replica: Primary), Storage, Storage Autoscaling, Datadog API Key (primary only), and **Connection Pool**, its last field.
- **Connection Pool.** The label "Connection Pool", the help "Run a connection pool alongside your instance." (linking the connection pooling docs), and a large switch labelled "Enabled" or "Disabled".
  - The switch is disabled while a change is sent, and on a replica, whose tooltip reads "Replicas mirror the primary database's setting. Change the primary to change this replica." The dashboard has no plan gate of its own.
  - Either click opens a small type-to-confirm modal titled "Enable connection pool" or "Disable connection pool". Its body reads "Enabling the connection pool will **restart the database**." ("Disabling", and **trigger a switchover** with HA). The user types `sudo enable connection pool` (or `disable`), and the buttons are Cancel and the title.
  - Toasts: "Enabling connection pooling." or "Disabling connection pooling.", and "An error occurred while changing connection pooling."
- **Connections.** Hostname, Port, Database and Username, then, for a member with `viewDatabaseConnectionInfo`, Password, Internal Database URL, External Database URL and PSQL Command. While pooling is on, **Internal Connection Pool URL** and **External Connection Pool URL** follow, each read on click like the others. Without an allow list the external values read "External traffic not allowed. Add IP addresses in the Networking section.", linking `#networking`.
- **Credentials.** Titled **Credential Rotation**, with "Create new default credentials and delete the old ones when ready." (linking the credentials docs), the credentials table and "New default credential". It is titled **Credentials** in two states.
  - **Table** (read 2026-12-28 for w6/470: entry `index-D8BgFBVb.js`, sha256 `398a1a5dfc6b…`, with `DataTable-DB87lG9P.js` and `TimeAbbreviated-AOWVc2p4.js`; search ``title:`Open Connections` ``): newest first, and sortable by every column but Password. It becomes a stacked list on a narrow card.
    - Username, whose header carries the row count, with a "Default" badge.
    - Password: twelve dots. The tooltip reads "You can find this password in the **Connections** section." on the default, and "This password is not stored by Render." on the others.
    - Open Connections, a count, and Created, relative, with the local and UTC times in a tooltip.
    - A delete button on every credential but the default, which has none.
  - **Not usable** (read 2026-12-27 for w6/448: entry `index-D8BgFBVb.js`, sha256 `398a1a5dfc6b…`, with `ProtectedElements-BSOmOIuD.js` and `permissions-Box59bTW.js`). While the status is neither available nor maintenance-scheduled, the card holds only the inline notice "Unavailable until database is ready", for every member: this check comes before the permission. Then a member without `manageDatabaseCredentials` gets the no-permission card, which is a title and a lock and nothing else; the lock's tooltip is the permission's message.
  - **List unread:** the warning "We’re sorry, we weren’t able to load these credentials. Please refresh to try again." in place of the table, with "New default credential" still enabled. An error matching `default role … does not exist` reads "Unavailable because the default user has been deleted or renamed." instead.
  - **Delete** (read 2026-12-27 for w6/447: entry `index-D8BgFBVb.js`, dialog `ConfirmDeleteModal-WJwHfbCg.js`; search ``title:`Delete ${``): titled "Delete `<username>`", "This credential will be **permanently deleted**.", "Any services using this credential may not be able to connect to your database and may experience interruptions.", then "Type `sudo delete <username>` below to confirm." (the username trimmed and lower-cased) over a focused field labelled "Sudo Command" for screen readers only. The critical button repeats the title, and Enter in the field submits. The dialog closes on success and on failure alike. Toasts: "Deleted **`<username>`**.", dismissed by itself, or "We weren’t able to delete this credential **`<username>`**. Refresh and try again?", which stays until dismissed.
- **Networking.** Titled **Networking**, with no description: "Inbound IP Restrictions" over the workspace's, the environment's and the database's own rules. A member without `updateDatabaseIPAllowList` gets the same no-permission card, titled Networking. The database's status does not change this card.

### What bex does (w6/m1096)

- Info's first card is titled **General**, as Render's is (`databases.metaTitle`, all eight languages). Its facts are followed by the read replicas and then the **Connection pool** switch (`DatabaseConnectionPoolField`), with Render's help reworded to say where the pooled URLs are. The switch asks for Render's sudo command either way (w6/491) and keeps its `can_create` gate and tooltip, and its plan rule: a plan that cannot pool says so under the label and refuses to turn pooling on, and a pooler left on can always be turned off.
- **Connections** lists the pooled URLs while pooling is on: the internal and external pooled connection, then each read replica's. They come from the card's one Reveal, masked under its one password toggle, and a toggle of the pool remounts the card, so a stale pooled URL is never left copyable. Until the operator publishes the pooler, a note says pooling is starting.
- **While no IP rule admits external traffic**, every external value on **Connections** reads Render's sentence, linking `#networking` (a read replica's card links its Postgres's): the external string, the psql command, the external pooled string and each read replica's external strings (w3-routine/288). The certificate note and the server CA go with them, and the internal strings and the password stay. A revealed card follows the rules: the strings go with the last one and come with the first, and the card then reads once more, 3 seconds later, for the pooled and replica hosts the operator publishes after the save.
- General's **Datadog API Key** (w6/m1098) sits between the read replicas and Connection Pool, as Render's sits between Storage Autoscaling and Connection Pool: a switch reading Configured or Not configured, Render's Add Datadog API Key dialog to turn it on and `sudo delete datadog key` to turn it off ([ADR009 § Datadog monitoring](../ADR009-postgresql-management.md#datadog-monitoring-w6m1097)).
- The Access control card lost its own pooled reveal, and the dashboard's `DatabasePooledConnection` query with it.
- Access control became Render's two cards after Connections (t003, 2026-12-26). **Credential Rotation** (`DatabaseCredentialsCard`, `#credential-rotation`) has Render's title and description, "Create new default credentials and delete the old ones when ready.", with "default credentials" linking [Manage credentials](https://bex.co/docs/platform/postgres#credentials) in bex's docs (w6/449), over the credentials, "+ New default credential" and its New Default Credential dialog (w6/m1093), and Render's delete confirmation with its sudo command (w6/447). The credentials are Render's table since w6/470 (`DatabaseCredentialsTable`, 2026-12-28), a stacked list below 700 px of card. On a login that is not the default, the password's tooltip says bex can't show it, since bex keeps it but shows it nowhere. Open Connections is read in a query of its own, once a visit and after a create or a delete, never by the poll, because counting connects to the database; a database that cannot answer shows a dash. **Networking** (`DatabaseNetworkingCard`, `#networking`) has Render's title and no description, over the workspace's, the environment's and the database's own inbound IP rules and the allow list editor. Each card reads and polls only its own list and is a primary's only. `#access-control` and Render's `#credentials` land on Credential Rotation, and Render's `#general` and `#connections` on General and Connections. The Connect menu's note now reads Render's "Add IP addresses in the Networking section.", linking `#networking`, and so does MCP's `query_render_postgres` refusal ("in the Networking section of the database's page in the bex Dashboard").

- **While they cannot be used** (w6/448, 2026-12-27) both cards read as Render's, and neither reads its list.
  - The credentials card is titled **Credentials** and says "Unavailable until database is ready" while the database is not available, a suspended one included, whoever looks. So the dashboard offers no new credential on a suspended database. bex-api refuses one there too, and the list with it: Render's 404 `not found` (w6/472, 2026-12-29). A list that answers so before the page has read the suspension draws the same notice, not the failed read below.
  - A member who may not manage credentials, or change the rules, gets the no-permission card (`NoPermissionCard`, which a service's Settings draws too): a title and a lock whose tooltip carries bex's reason. The role's denial decides first, then the database's own `manage_credentials` or `update_ip_allow_list` decision, which a protected environment keeps to Admins (`useDatabaseCardGate`).
  - Only a settled refusal swaps a card. While the decision is read, the last answer stands in; with none, the full card is drawn with its controls held. A check that failed holds the controls too.
  - A credentials list that cannot be read says Render's sentence, and "New default credential" stays. The renamed-default message has no bex counterpart: bex reads the list from the database's spec, not from PostgreSQL.
  - Creating or deleting a credential leaves the status at `available` ([ADR009](../ADR009-postgresql-management.md), "Restart is not creation"). Before, it read `config_restart` until the operator saw the write, which would have swapped the card for the notice after every create.

### Still apart

- Render toasts "Deleted **`<username>`**." after a credential delete. bex toasts "Revocation requested for `<username>`.", because the login can still be waiting for its retirement when the delete answers (w6/447).
- Render's switch reads "Enabled" or "Disabled" beside it; bex's switch carries no state text, as its HA and Storage Autoscaling switches do not.
- Render's Connection Pool confirmation warns of a restart or switchover; bex's, under the same title and command (w6/491), says direct connections are unaffected ([bex ahead of Render](../ADR018/bex-ahead-of-render.md), w6/m1093).
- A read replica's own Info has Render's read-only switch with Render's tooltip ([Read replica pages](#read-replica-pages-w6m1158)). The primary's Connections card still lists each replica's pooled URLs after its own, where Render's lists only the primary's; each replica's are on its own Connections card too.

## The delete card while the platform holds the database (w1/305)

Read 2026-12-22 from Render's public dashboard bundle, without sign-in (entry `index-BUhC__N2.js`; search "Error Suspending Database" and "Error Suspending Key Value Instance").

- **Suspend and Resume** are not drawn, on a Postgres or a Key Value instance, while the suspenders hold Billing, Monthly Quota Exceeded, Admin, Free Tier Usage Exceeded or Free Tier High Egress. A service's Settings has a crash-loop exception; these have none.
- **Delete** stays, and so does a Postgres database's **Restart Database**, disabled as in any suspension. A Key Value instance is left with Delete alone.
- **bex** does the same while `suspenders` holds `billing`: an overdue invoice, or an expired Free database, whose way back is a paid plan (`platformLocked`, the service pages' rule). GraphQL `KeyValue.suspenders` was added for it; billing is the one platform hold a Key Value instance can have.
- **Left different:** a database suspended because its storage was full reads `admin` on bex and keeps Resume Database, since Render's docs have its owner click it before adding storage ([ADR009 § Suspender `admin`](../ADR009-postgresql-management.md)).

## Delete (w6/522)

Read 2026-12-30 from Render's public dashboard bundle, without sign-in (entry `index-D8BgFBVb.js`, sha256 `398a1a5dfc6b…`, dialog `ConfirmDeleteModal-WJwHfbCg.js`; search `sudo delete database`).

- **Delete Database** opens the sudo dialog on the click, whether or not the database has replicas. The dialog says nothing about them. It shows the Blueprint warning when a Blueprint manages the database, then "This action cannot be undone.", "Are you sure you want to delete this database?" and "**We do not retain backups** or snapshots for deleted databases.", then `sudo delete database <name>` over the button Delete Database.
- **Delete Replica** is the same dialog on a replica, under that title and button, with the replica's own name in the command.
- **bex** has Render's dialog for a Postgres. For a replica it has Render's title, command and button, from Info's Remove and from the replica's own page. The body is bex's own: the replica is deleted, its connection strings stop working, and the primary is unaffected.

## Suspend and restart (w6/491)

Read 2026-12-29 from Render's public dashboard bundle, without sign-in (entry `index-D8BgFBVb.js`, sha256 `398a1a5dfc6b…`, dialog `ConfirmDeleteModal-WJwHfbCg.js`; search ``title:`Suspend Database` ``).

- **Suspend Database** opens the sudo dialog, from Info and from a list row's menu alike: "Are you sure you want to suspend this database?", "Please confirm you would like to suspend **`<name>`**.", then `sudo suspend database <name>` over the button Suspend Database. Info's adds "This action will also suspend the associated read replica." ("replicas" for several). **Resume Database** runs on the click.
- **Restart Database** asks nothing: it runs on the click, and its tooltip says "Your database will be unavailable for a few minutes while it restarts." ("seconds" with HA).
- **bex** has Render's dialog in both places, and adds what a suspend does: compute stops, the data stays, and a Resume brings it back.
- **Left different:** bex's Restart asks for one confirming click, without a command.

## Read replica pages (w6/m1158)

Read 2026-12-21 from Render's public dashboard bundle, without sign-in. `https://dashboard.render.com/` loads `index-BUhC__N2.js` (sha256 `b0aa227cfef5…`), which the import map serves for `index-C1TLYQNg.js`. It holds the Postgres layout (find it by the title map, the frozen object holding ``"/recovery":`Recovery` ``), its routes, the Info, Plan and Recovery pages, the compute plan card and the delete card. `VariablesActionButtons-bZ3e7buR.js` (`a30c14fe8012…`) holds General's Storage and Connection Pool fields, `DatabaseMetrics-DR08lCq0.js` (`cb1076db20ee…`) the Metrics page, `VersionUpgrade-BENyDdui.js` (`c13ee2e9d6bd…`) the version-upgrade page, `urls-Bv2UsNg4.js` (`d69e17df2dd7…`) the links, `plans-CKzJwRry.js`the card's title and`Block-9V5FsDHe.js`the card anchors (a card titled with a string and no`id`takes the title, slugged, as its id). A replica is a database whose`role`is`REPLICA`; it has a `primary` (`id`, `name`) where a primary has `replicas`.

The reference account (Render CLI, read only) holds no Postgres, so a replica's `dashboardUrl` was not read; it is inferred from the layout's route, `https://dashboard.render.com/d/<replica id>`, as a primary's is `/d/<id>`.

**Sidebar.** Info (`/d/<id>/info`, also active on the bare `/d/<id>` and on `/plan`), then Monitor with Logs and Metrics (each behind its permission, as on a primary). The Manage group is empty: Plan, Apps and Recovery are drawn for a primary only (Sharing stays behind its two flags). Before the database loads the sidebar is Info, Logs and Metrics, for a primary and a replica alike.

**Header.** As a primary's: View docs and Connect, where Connect reveals the replica's own Internal and External URLs and `render psql <replica id>`. The plan badge links `/plan`, or `info#postgres-instance` when the viewer cannot update the database. "Upgrade your instance" shows on a Free plan only, which a replica never has. The suspension notice is a primary's only; the maintenance and Stripe banners show on either.

**Routes a replica id opens:**

| Path | What a replica gets |
| --- | --- |
| bare, `info`, any unknown sub-path | Info, below |
| `plan`, `high-availability-upgrade` | one centred line: "Replicas track their primary database's plan. To upgrade a replica's plan, [upgrade the primary's plan](/d/<primary id>/plan)." |
| `upgrade` | replaces itself with `/plan`, search and hash kept |
| `recovery` | one centred line: "Backups are only taken for primary databases." |
| `apps` | the same Apps page as a primary (pgAdmin, PgHero); no sidebar entry links it |
| `version-upgrade` | the same route as a primary, whose page draws nothing for a replica (below); nothing on a replica's pages links it |
| `logs` | the log viewer for the replica's id |
| `metrics`, `metrics/:period` | the Metrics page for the replica's id |

**Version upgrade on a replica (w6/m1160).** Re-read 2026-12-22: `VersionUpgrade-BENyDdui.js` (same sha256), which the `version-upgrade` route lazy-loads with no wrapper (`AsyncComponents-BWFFnPcK.js`), takes the database from the layout and draws its page only when `plan !== FREE && role === PRIMARY` (export `t` of `utils-DG3eN4QR.js`, served for `utils-LwiApSG4.js`). For a replica it returns `null`. The layout's title map gives `/version-upgrade` no title (`"/version-upgrade":null`), so a replica's URL shows the sidebar and header with nothing under them. Everything else is inside that branch: the version badge, Minor and Major Version Upgrade, the upgrade-failed banner, the page's own reads (`database`, `databaseRecoveryInfo` and `databaseExtensions`, each for the page's id) and its two buttons. **Clone this database** sends `restoreNewDatabase(restore: {restoreName: "<name>-upgrade-clone-<4>", sourceDatabaseId: <page id>, environmentId, restoreTime})`, and **Upgrade to PostgreSQL** (with the target major) sends `upgradeDatabaseVersion(id: <page id>, newVersion)`. A replica's page therefore reads nothing of its own and sends neither write. It is unknown what Render's server would answer either write for a replica id, because the reference account holds no Postgres.

**Apps on a replica (w6/m1160).** The `apps` route in `index-BUhC__N2.js` has no `role` branch. It lists services by the page's id, and it builds each app from the page's database: pgAdmin's host is that database's id, and the service is named `<app>-<id>`.

**Info, in order:**

1. The banners: the version banners are a primary's only (their test is `role === PRIMARY`); the storage-almost-full banner shows on either.
2. The title "Info".
3. **General**: Name (editable, "A unique name for your database."), Created, Status, PostgreSQL Version (the version only: the upgrade link and the end-of-life warning are a primary's), Region, **Primary**, Storage, Storage Autoscaling ("Enabled" or "Disabled"), and **Connection Pool**. No Read Replicas and no Datadog API Key.
   - **Primary** is a highlight link with a forward arrow to `/d/<primary id>` (Info), reading the primary's name, or "Primary database" when it has none; without a primary id the field reads the name or "Primary database not found".
   - **Connection Pool** shows the primary's setting ("Enabled" or "Disabled"); the switch is disabled, with the tooltip "Replicas mirror the primary database's setting. Change the primary to change this replica."
4. **Postgres Instance** (anchor `#postgres-instance`, replicas only): one row labelled **Compute Plan** holding the plan's name, then its RAM, CPU and Storage (the database's own size, "<n> GB"). Where a primary would have an Update button, a replica has an info tooltip: "Replicas track their primary database's compute plan. If you want to upgrade a replica, upgrade the primary." A workspace without an active billing status also gets "A credit card is required to change compute plans."
5. **Connections**, for the replica's own id: its hostname, port, database, username, password, URLs and PSQL command.
6. No Credential Rotation and no Networking: both are a primary's only.
7. **Log Stream** (anchor `#service-log-stream`), when the workspace has service log streams, for the replica's own id.
8. **PostgreSQL Configuration Overrides**, for the replica's own id.
9. The delete card: **Delete Replica** (its dialog is titled "Delete Replica" and asks for `sudo delete database <name>`) and **Restart Replica**, whose tooltip reads "Your replica will be unavailable for a few minutes while it restarts." No Suspend: Suspend Database is a primary's only, and its dialog says "This action will also suspend the associated read replica(s)."

**Metrics.** The same page as a primary's, for the replica's id: the instance, network and database groups, and **Replication Lag** filtered to this replica (`parentId` the primary's id, `replicaId` its own). Table and index sizes, processes and top queries show for a member with `viewDatabaseConnectionInfo`, as on a primary. There is no replica selector, on a replica's page or on a primary's: a primary's Replication Lag draws every replica's series.

**Elsewhere.** A primary's Read Replicas field lists each replica (Replica name, Status, Created) with its name linking `/d/<replica id>`. The Observability page's Overrides list links each resource's `settings#service-log-stream`, which a database's routes answer with Info, so a replica's row lands on the replica's Info at its Log Stream section. Deleting a replica returns to its primary's page.

### What bex does (w6/m1158)

- `/databases/<replica id>` (and Render's `/d/<replica id>`) opens the replica through the database layout. A replica's id names it (`<database id>-ro-<key>`, its name unless a rename kept its former one, below), so its sidebar is Info, then Monitor (Logs, Metrics), with Info also open on `/plan`, before the replica loads and after.
- **Info**: General (the name, editable as below, then status, the version without its upgrade link, database name and user, storage, public access, data center and created, then **Primary**, linking the Postgres's Info by its name, and the Connection Pool switch, showing the primary's setting, disabled, with Render's tooltip), **Postgres Instance** (`#postgres-instance`: Compute Plan, the plan's name, RAM, CPU and storage, and Render's note), Connections for the replica's own id (without the logical replication note, a primary's), its Log Stream section (`#service-log-stream`, its own override, or its Postgres's while it has none), and **Delete Replica** and **Restart Replica**. No Access control, no SQL console, no Datadog API Key, no Suspend.
- **Delete Replica** drops the replica from its Postgres's replica set (`setDatabaseReadReplicas` on the Postgres, the write bex-api takes for it) after `sudo delete database <name>` is typed (w6/522), then opens the Postgres's Info, as Render returns to the primary. **Restart Replica** restarts the replica alone (w5/m1055).
- `/plan` and `/recovery` draw Render's one line each; `/high-availability-upgrade` and `/upgrade` land on `/plan`.
- **Name (w6/m1160).** General's Name is editable as a primary's is, for a member who can update the database, under Render's helper "A unique name for your database.", and saves with `renameDatabase` on the replica's id. REST `PATCH /v1/postgres/{replica id}` and MCP `update_postgres` rename it with the same `{name}`; any other field on a replica id stays `400 POSTGRES_REPLICA_PRIMARY_ONLY`. The name is a free-form label, as a primary's is, and has to be unique among the Postgres's replicas: a taken one answers `409 CONFLICT`, which the field shows under it. The first rename stores the replica's former name as its key (`spec.readReplicas[].key`), from which its id, hosts, CNPG cluster, Services, PgBouncer, certificate names, metering and Datadog ids and log stream override derive, so the URL that was open, its connection strings, its Logs and its Metrics stay, and no instance restarts. The save re-reads the Postgres, whose Read Replicas field shows the new name. Walked on production on 2026-12-22 ([w6/m1160/t007](../../.pm/w6/done/m1160/done/t007.md)): four renames, from Info at 1440 and 390 px, REST and MCP, kept every object the replica had, its hosts, connection strings, override, Logs and Metrics, and an open `psql` session. PgHero deployed from its Apps page connected to the replica, and its version-upgrade page drew nothing and sent no request of its own.
- **Apps (w6/m1160).** `/apps` draws the Apps page for the replica's id, still with no sidebar entry. `postgresAdminApps` and `deployPostgresAdminApp` take a replica's id, authorized as its Postgres: Deploy app connects pgAdmin or PgHero to the replica's own internal host with its Postgres's credential, names the service `<app>-<replica id>`, and links it to the replica, whose page then shows it as deployed and whose Postgres's page does not. A replica that is not provisioned yet answers `503` as a Postgres without its address does.
- **Version upgrade (w6/m1160).** `/version-upgrade` keeps its URL and draws the sidebar and header with nothing under them, as Render's page draws nothing for a replica: no reads and no writes.
- **Logs** reads the replica's own id, which bex-api answers with the replica's CNPG cluster's lines alone, authorized as its Postgres, on REST, GraphQL, MCP and the live tail. **Metrics** reads the replica's id and draws its Replication Lag, with no replica selector; the Postgres's `?replica=<name>` links from w6/m871's selector land on that replica's Metrics.
- The Postgres's Read Replicas field links each name to the replica's Info, the Observability page's Overrides row names a replica by its own name, as Render's row reads the resource's own name ([w6/340](../../.pm/w6/done/340.md), ADR129 D8d), and links its Info at `#service-log-stream`, and the old `#service-log-stream-<replica id>` anchor on the Postgres's Info lands there too.
- A replica's `dashboardUrl` is `<dashboard>/d/<replica id>` on REST, GraphQL and MCP.

### Still apart

- A taken replica name shows under the field, and a taken Postgres name in a toast, where Render's Name field says "Name in use" under the field for both ([w3-routine/410](../../.pm/w3-routine/410.md)).
- Render's PostgreSQL Configuration Overrides card has no bex counterpart on Info, for a primary or a replica.
- The plan badge opens `/plan` for every viewer, where Render opens `info#postgres-instance` for a viewer who cannot update the database.
- Render's Postgres Instance note is a tooltip; bex's is a line under the plan.
- A Postgres's own Logs read keeps its replicas' lines beside its own and its standby's; the bundle cannot show which lines Render's primary Logs page reads.
