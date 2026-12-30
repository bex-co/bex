# Render persistent disks capture

Captured 2026-08-23 from a live authenticated walk of the Render dashboard's **Disk** tab on a real paid web service (`srv-d2rnr3jipnbc73deuvgg`, Node runtime, Starter instance, no disk attached), cross-checked against Render's public docs (render.com/docs/disks, blueprint-spec) and API reference (api-docs.render.com), both captured 2026-08-22. This record pins the product copy and form contract that [ADR082](../ADR082-persistent-disks.md) replicates. The with-disk page state was **walked separately on 2026-08-24** once a real disk existed on that service — see § Live walk, with a disk attached below. The 2026-08-23 pass could not reach it (it needs a billable disk and a downtime deploy), so the original record pinned those behaviors from the docs/API rows instead; the newer walk supersedes that guess where the two disagree.

## Live dashboard walk (2026-08-23)

| Concern | Render behavior (verbatim where quoted) | Evidence |
| --- | --- | --- |
| Sidebar placement | Resource-scoped sidebar, **Manage** group, entry labeled **"Disk"** (singular), URL `/web/{srv-id}/disks`, ordered between Previews and One-Off Jobs. | Live snapshot of `/web/srv-…/disks` |
| Empty state | Card headed **"Add Disk"**: "Attach an SSD to persist your service's filesystem data across deploys. Disks are charged at $0.25/GB per month. Learn more." (links to docs/disks) + an **Add Disk** button. | Live snapshot; screenshot `render-disks-empty-state.png` (session-local, `.playwright-mcp/`) |
| Price shown in product | **$0.25/GB per month** in the empty-state copy — confirms the docs/articles rate in-product. | Same empty-state card |
| Add Disk form | Inline form (replaces the card, not a modal): "Configure specifications for your disk." | Live snapshot; screenshot `render-disks-add-form.png` (session-local) |
| Warning list on the form | "Note the following:" — 1. "Attaching a disk disables zero-downtime deploys for the service." 2. "Services with an attached disk can't scale to multiple instances." 3. **"You can attach a maximum of one disk per service."** 4. "Only files under your disk's mount path are persisted." 5. "Other services can't access this service's disk." | Same form. Bullet 3 is the first place Render states the one-disk limit explicitly — the docs/Blueprint only imply it via the singular `disk` field. |
| Mount path field | Label "Mount path"; helper "The absolute mount path for the disk. Only files under this path are persisted across deploys. Cannot be the root directory (`/`)."; placeholder `/var/data`. | Same form |
| Size field | Helper "You can increase the size later, but you can't decrease it. We recommend starting with the lowest value that serves your use case." Quick-select chips **1 GB / 5 GB / 10 GB / 50 GB / 100 GB** plus a free-text box **defaulting to `10`** (GB). | Same form |
| No name field | The dashboard form has **no disk name input** — mount path + size only. `name` exists only in the Blueprint/API contract ("not currently displayed in the Render Dashboard"). | Same form; blueprint-spec |
| Form actions | Cancel / Add Disk. (Not submitted — see header note.) | Same form |
| Scaling tab interplay | On this disk-less service, Scaling shows the Autoscaling toggle + Manual Scaling slider (1–100) with **no disk mention**; the disk↔scaling constraint is surfaced on the Add Disk form (and per docs blocks scaling once a disk exists). | Live snapshot of `/web/srv-…/scaling` |

## Live walk, with a disk attached (2026-08-24)

Same service (`srv-d2rnr3jipnbc73deuvgg`), after a 1 GB disk was attached at `/var/data`. This is the state the 2026-08-23 pass could not reach.

**The page is four separate cards, in this order:**

| # | Card | Contents |
| --- | --- | --- |
| 1 | **Recent Metrics** | "Showing metrics for the past 48 hours. [View all metrics.]" — then a **Disk Usage** sub-heading, a `Size 1 GB` line, and the chart. Empty state is a clock icon over "No data captured in the the past 48 hours" (Render's own duplicated "the"). |
| 2 | **Disk Configuration** | "Configure specifications for your [disk]." Two-column rows: label + explanation on the left, control on the right. **Mount path** → `readOnly` input showing `/var/data`, help "The absolute path to mount this disk. Cannot be the root (/) directory." **Size** → **`disabled`** input showing `1` with a `GB` suffix, help "You can increase the size later, but you can't decrease it. We recommend starting with the lowest value that serves your use case.", and a **✎ Edit** button below-right that unlocks it. |
| 3 | **Snapshots** | "Restore a disk to a previously captured state. Render captures a [snapshot] of each disk once every 24 hours. Snapshots are available for seven days after capture. **All changes to your disk that occurred after the selected snapshot will be lost!**" (that last clause bold in Render's own markup) — then an info banner: ⓘ "Disk snapshots are taken every 24 hours." |
| 4 | **Delete Disk** | "Disk will be removed from the associated instance and all disk data will be deleted." — then a red **Delete Disk** button. |

**The three load-bearing observations**, all adopted by bex in w1/m86:

1. **Metrics lead the page.** "Is it filling up?" is the question a tenant opens this tab to answer, so it is answered before any control is offered.
2. **Both configuration fields are inert by default** — mount path permanently (`readOnly`), size until Edit is pressed (`disabled`). A page opened to read cannot be nudged into an irreversible grow.
3. **Deletion gets its own card at the bottom, with a sentence saying what is lost** — not an icon button in a header. Both the distance and the explanation are deliberate.

DOM evidence: headings `["Recent Metrics", "Disk Usage", "Disk Configuration", "Snapshots", "Delete Disk"]`; inputs `[{value:"/var/data", readOnly:true}, {value:"1", disabled:true}]`; buttons `["Edit", "Delete Disk"]`.

## Docs/API contract (captured 2026-08-22, pinned for ADR082)

| Concern | Render behavior | Evidence |
| --- | --- | --- |
| Eligible services | Paid web services, private services, background workers. No cron jobs, static sites, or free instance types. | render.com/docs/disks, docs/free |
| Blueprint schema | `disk: {name (required), mountPath (required), sizeGB (optional, default 10)}` on web/pserv/worker; `name`/`mountPath` mutable; `sizeGB` grow-only on sync (a declared shrink answers `services[0].disk.sizeGB`: "cannot decrease disk size from 50 to 10", quoted in public `render.yaml` fixes, read 2026-12-25; what an omitted `sizeGB` does to an existing disk is not documented); "You can't scale a service with an attached persistent disk." | render.com/docs/blueprint-spec |
| Mount-path denylist | Exact paths refused (subdirectories allowed): `/`, `/opt`, `/opt/render`, `/opt/render/project`, `/opt/render/project/src`, `/home`, `/home/render`, `/etc`, `/etc/secrets`. | render.com/docs/disks |
| Deploy semantics | Adding a disk triggers a deploy; thereafter deploys stop the old instance before starting the new one ("a few seconds, during which your service is unavailable"). | render.com/docs/disks |
| Build/pre-deploy | Disk not accessible during build or pre-deploy commands (separate compute), nor from one-off jobs. | render.com/docs/disks |
| Resize | Grow-only, online ("available within a few seconds"), no restart; API PATCH requires new size > current. | render.com/docs/disks, api-docs (update-disk) |
| Size limit (read 2026-11-26, w4/732) | The docs and the OpenAPI spec state no maximum (`sizeGB: integer`), but self-serve sizes stop at **1000 GB**. Both dashboard forms (the Disk page's add and edit, and the create form) use a stepper with `max: 1e3` whose validation says "For sizes larger than 1 TB, please contact support" (a link to `mailto:support@render.com` that opens Intercom); the edit form's floor is the current size, so a disk already past 1 TB cannot be grown there. The Disk page's add form maps the server error `/disk size cannot exceed 1TB/i` to "Disk size cannot exceed 1TB (1000GB)." on the size field. Render's Terraform provider validates `size_gb` with `int64validator.Between(1, 1000)`. | public dashboard bundle `index-D5V4ZgbE.js` and `IntercomHandler-CwplQFZP.js`, fetched without sign-in; `render-oss/terraform-provider-render` `internal/provider/types/resource/services.go:368` at `06af456d9bdb` |
| Snapshots | Automatic daily, retained ≥7 days, full-disk restore only, restore discards post-snapshot writes and restarts the service; snapshot keys expire after 24 h; explicit warning against disk restore for database recovery; disks + snapshots encrypted at rest; no documented snapshot charge. | render.com/docs/disks, api-docs (snapshots) |
| API surface | `GET/POST /v1/disks`, `GET/PATCH/DELETE /v1/disks/{diskId}`, `GET /v1/disks/{diskId}/snapshots`, `POST /v1/disks/{diskId}/snapshots/restore`; ids `^dsk-[0-9a-z]{20}$`; delete: "All data on the disk will be lost." | api-docs.render.com |
| CLI | The official Render CLI has no disk commands (disks are dashboard/API/Blueprint only). | render.com/docs/cli-reference |
| Billing | $0.25/GB-month on **provisioned** size, prorated by the second, creation → removal. | render.com/articles (hosting-cost), render-oss/skills `render-disks` |

## bex implementation and explicit divergences

[ADR082](../ADR082-persistent-disks.md) is the design record; its § D2 behavior table maps every row above. Live-walk consequences for bex's dashboard Disks tab (ADR082 § D6):

- Mirror the form contract exactly: mount path + size only (no name input — bex auto-derives the API-level `name`), the `/var/data` placeholder, the five-bullet warning list, and the 1/5/10/50/100 GB quick-select with a 10 GB default.
- Mirror the empty-state card with bex's rate: **$0.175/GB per month** (30% off, ADR082 § D8) in place of Render's $0.25.
- Sidebar: add **"Disk"** (singular label) to the Manage group between the existing entries, replacing its current deliberate omission ([ADR018](../ADR018-render-parity.md) w1/m45 note).
- Divergences stay as ADR082 records them: grow may complete on the next restart (Hetzner CSI offline-expansion caveat), snapshots are file-level (no Hetzner volume snapshots). SCP/SFTP transfer, once excluded by ADR035, was reopened by the user on 2026-12-10 and matches Render since [w6/m996](../../.pm/w6/done/m996/README.md) (verified on production pin `e1dcd4c3be0e`, 2026-12-11).

## Free plan (w1/m693)

**Read** 2026-12-03 from Render's public dashboard bundle, without signing in, in its `index` chunk (find it by the strings below; no flag gates it). On a plan `freeTierPlans` names Free, Render's Disk page draws nothing but its upgrade dialog, before it reads any disk: "Enable Disk Access", "Upgrade your instance and get more out of Render.", then "Disks are not supported for free compute plans. Upgrading to the **Starter** compute plan also includes:" over Zero downtime, Web shell and SSH access, Persistent Disks, One-off jobs and Scaling. Cancel, the close button, Escape and a click outside go to the service's `/events`, and **Review upgrade options** to its `/compute`. The sidebar's Disk item carries the upgrade badge. The dialog is the Shell's, recorded with the decision on each list line in [shell-page.md § Free plan](shell-page.md#free-plan-w1m693).

**bex (w1/m693):** a Free web service, private service or background worker's Disk tab is its description under that dialog, with bex's name; its One-off jobs line came with w6/m999. It reads no disk. A paid service's tab, and a type that cannot have a disk (which says so whatever its plan), are unchanged. bex-api still refuses a disk on Free on every surface (`TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface`).

## Changing the size (w3-routine/325)

**Read** 2026-12-29 from Render's public dashboard bundle (the form in `index-D8BgFBVb.js`; its size rules in `FieldWithLabel-BTXvdiZg.js` and its number stepper in `NumberStepper-81BKs4Y4.js`, both of the build before, as the newer two answered 404). Disk Configuration is one form: Enter submits it, and it checks the size as you type. The first rule broken is named under the field, in this order:

| Size | What Render says |
| --- | --- |
| not a whole number, or no number at all | "Must be an integer" |
| below the current size | "Size must be at least {current} GB" |
| over 1000 | the 1 TB line above |

- A blank field says "Must be an integer" too. The rules also hold "Size is required", but the stepper turns a blank field into `NaN`, so that line never shows (the rules run through yup 1, 2026-12-29).
- "Save changes" is off while the size is wrong or is the current one.
- An accepted size closes the form with the toast "Updating disk size to **N GB**."

**bex (w3-routine/325):** the same rules in the same order (`diskGrowError`, `dashboard/src/features/services/lib/disk.ts`), the same words with a full stop, Enter, and the toast. The button keeps bex's label, "Increase size". On a disk already past 1 TB the support line shows as soon as Edit is pressed (w4/732), where Render waits for a change.

## Recent Metrics (w37/018)

**Read** 2026-12-10 and verified 2026-12-13 from Render's public dashboard bundle (`index-C1TLYQNg.js` and `metrics-nvF-N9iM.js`, crawled from `dashboard.render.com` without sign-in): the Disk tab's Recent Metrics card (`Ave`, formerly `ibe`) reads `DISK_USAGE` and `DISK_CAPACITY` over `Bt("2d")`, the card's own 48-hour state. It is titled **"Recent Metrics"** with the note **"Showing metrics for the past 48 hours. [View all metrics.]"** (linking to the service's Metrics tab), has no range picker and no range in the Disk URL, and holds one chart: **"Disk Usage"**, subtitled **"Size"** and `<sizeGB> GB`, keying lines by `INSTANCE`, with a clock icon over **"No data captured in the past 48 hours"** when empty (Render's own string repeats "the"). It passes its uPlot chart no `onSelectRange`: a drag zooms only uPlot's own view (`drag.setScale`), a double-click resets it, and the card's "Reset zoom" button never shows.

**bex (w37/018):** `DiskRecentMetrics` (`dashboard/src/features/services/components/disk-recent-metrics.tsx`, rendered by `DiskSection` behind `ActivityGate`) matches Render's card: titled "Recent Metrics" with Render's 48-hour note and "View all metrics." link, drawing Disk Usage alone (`disk` and `disk_capacity`, no Disk Activity or Disk Operations) over its own live 48-hour window, subtitled "Size `<sizeGB>` GB", empty as a clock icon over "No data captured in the past 48 hours", with no range picker and no range query parameters on `/services/$serviceId/disk` or `/static/$serviceId/disk`. A mouse drag zooms only the chart's own x viewport (`SvgLineChart` `viewDomain`) without refetching or touching the URL and shows no Reset zoom, and double-clicking the chart resets the view. Pinned by `disk-recent-metrics.test.tsx`, `disk-section.test.tsx`, `svg-line-chart.test.tsx` and `services.$serviceId.disk.test.tsx`.
