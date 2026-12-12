# Render cron job dashboard: Runs, Deploys and Settings

Captured 2026-11-13 for w2/m360 from Render's docs alone, then walked signed in and read from Render's dashboard bundle on 2026-11-21 for w3-routine/m554. The walk settled the points the docs could not; where the two disagree, the dashboard wins.

## What Render documents

- **Changelog, 2026-09-03** ("See your service's deploys on a new page"): "Services now have a new **Deploys** page … Cron jobs also have new **Builds** and **Runs** pages that separate build and run history." Its screenshot (taken in 2026-08) shows Runs above Builds.
- **[render.com/docs/cronjobs](https://render.com/docs/cronjobs)** (read 2026-11-13, re-read 2026-11-21 unchanged):
  - "After creating your cron job, you can track build progress and history on the **Builds** page."
  - "Your cron job's **Runs** page shows run history and logs for each run."
  - "To trigger a run manually, go to its **Runs** page in the Render Dashboard and click **Trigger Run**." A manual trigger during an active run "first _cancels_ the active run".

The docs and the changelog still say Builds. The signed-in dashboard says **Deploys**: the order held, the name changed after the changelog.

## The dashboard, walked and read (2026-11-21, w3-routine/m554)

**Evidence.** A signed-in, read-only walk of four cron jobs in one Render workspace (nothing that acts was clicked), and Render's public dashboard bundle read the same day without sign-in: `index-BR2q8yex.js` (sha256 `f19b12ced9c1…`), `CronJob-D3WeWa8V.js` (`23d3ad7d7c97…`), `urls-B5ihPFNO.js` (`3ab9b8053a93…`), `helpers-C_tFPHBn.js` (`302444d539f3…`) and `AsyncComponents-DgBnhTX5.js`. The hashes change with every Render deploy, so find the chunks by name: `https://dashboard.render.com/` loads `assets/index-*.js`, which imports the others ([metrics-page.md § Status-code label](metrics-page.md#status-code-label-w3-routine080-2026-11-20) describes the method). Commands, names and ids from the walked workspace are not recorded here.

**Sidebar** (walk and `CronJob-*.js`):

| Group | Entries, in order |
| --- | --- |
| top level | **Runs**, **Deploys**, **Settings** |
| Monitor | **Events**, **Logs**, **Metrics** |
| Manage | **Environment**, **Shell**, **One-Off Jobs** (and Sharing, badged Legacy, for some workspaces) |

- The cron title map is `"" Events, /runs Runs, /events Events, /logs Logs, /deploys Deploys, /metrics Metrics, /env Environment, /shell Shell, /jobs One-Off Jobs, /sharing Sharing, /settings Settings, /plan null`. It has no `/builds` and no `/compute`; the Server map has `/compute` and `/scaling`. A cron job has no Compute entry and no Compute page.
- Runs links `/cron/<id>/runs` and is also highlighted on `/cron/<id>` (`hrefPattern: /cron/:id`).
- Deploys links `/cron/<id>/deploys` and is highlighted on `/cron/:id/deploys/*` and `/cron/:id/builds/*`, so a deploy's or a build's detail keeps Deploys selected.

**Routes** (the cron route table in `index-*.js`, and the walk):

- `/cron/<id>` renders the Runs page with the URL unchanged (the `*` route renders Runs on the bare path and sends any unknown sub-path back to it; without permission to view events it sends you to Settings).
- `/cron/<id>/builds` replaces itself with `/cron/<id>/deploys` (a `Navigate … replace`), and the walk landed there.
- A build's detail stays at `/cron/<id>/builds/<buildId>` and a deploy's at `/cron/<id>/deploys/<deployId>` (`urls-*.js` builds both).
- `/cron/<id>/plan` is still a route (`CronJobUpdatePlan-*.js`): the plan cards with Cancel (back to Settings) and a change-plan action, no sidebar title, and no link to it from the header or the upgrade dialog. A suspended cron job's redirects to Settings.
  - Re-read on 2026-11-25 for w3-routine/105 (`CronJobUpdatePlan-DTFzWcJp.js`, 2,130 bytes, fetched without sign-in). A suspended cron job's page renders `<Navigate to="/cron/<id>/settings" replace>`. Cancel navigates to `/cron/<id>/settings`, with no `#compute`. Change plan runs `updateCronJobPlan`, behind the preauth consent when the plan needs one. When the mutation returns a `build`, the page navigates to that build's URL. When it returns none, the page stays where it is.

**Settings** (walk and `index-*.js`): General (name, then the read-only region), then **Compute** (`id="compute"`: the plan cards, read-only until Edit, then "Review your compute selection" and Update compute), then Build or Image, Deploy, Log Stream, Notifications, and Delete or suspend. The header's plan badge links `settings#compute` (`upgradeInstancePath`), and the upgrade dialog's "Review upgrade options" goes to `settings#compute` for a cron job and `/compute` for every other type (one helper picks by type).

**The points w2/m360 left unverified, answered:**

| Point | Answer | Source |
| --- | --- | --- |
| Order of Builds and Runs | Runs, then Deploys, then Settings | walk, bundle |
| Does a cron job keep Events | Yes, first under Monitor, beside Logs and Metrics | walk, bundle |
| Runs page columns | RUN (with the count), TRIGGER, DURATION; rows read "Cron job run" with the run's age; w3-routine/m556 records the page in full | walk |
| Run logs in place or on Logs | On Logs: each row links to the Logs page from a minute before the run to a minute after it | walk |
| Builds page vs a Deploys page | There is no Builds page: the cron job's Deploys page is the deploy list, with "Search deploys and commits" and, for a repo-backed job, Manual Build (w3-routine/m555 records the header and actions) | walk, bundle |

## The header and its actions (2026-11-22, w3-routine/m555)

**Evidence.** The 2026-11-21 walk above (four cron jobs, nothing that acts clicked), and the same public bundle re-read on 2026-11-22 without sign-in: `CronJob-*.js` (`ka` Connect, `Aa` the failure text, `ja` and `Ma` Trigger Run, `Fr`, `Lr`, `Mr` and `Pr` the suspension notice, `resourceHeaderProps` the header), `page-templates-*.js` (`Vn` the command, `Fn` the last run, `CronJobRunMetadata`), `AuthContext-*.js` (`z` the schedule in words, `H` the date), `cronjob-*.js` (the `cronJobFields` fragment and the `runCronJob` and `buildCronJob` mutations), `suspension-*.js` (the notice's title), `envs-*.js` (`docker` and `image`) and `index-*.js` (`She` and `Ohe`, the Deploys page and Manual Build). Each source below is **walk** (seen signed in) or **bundle** (read in code only).

**The header's actions.**

| Fact | Source |
| --- | --- |
| A running cron job's header has one action, **Trigger Run**, and no Manual Deploy menu: `actions: state === "Running" && [Connect, Trigger Run]` | walk, bundle |
| Connect (`ka`) renders only when the cron job has an internal address, SSH or outbound IPs (`items.length > 0 ? … : null`); none of the four walked cron jobs showed it | walk, bundle |
| A suspended cron job's header has no action. Under the facts a notice (`Fr`, informative) reads **Manually suspended** (**Suspended by you** for one account tier, `TIER1`), "You are not billed for suspended services.", and an inline **Resume service** link. The link resumes at once, toasts "`<name>` has been resumed.", and opens the new build when the answer carries one; a failure toasts "An error occurred while resuming `<name>`. Please try again." | walk (the notice and its link), bundle (the rest) |
| Other suspensions (billing, a removed card, crash loops, Render's own) get their own banners from `Lr`; the fallback reads **Suspended** with the same not-billed line | bundle |
| Re-read on 2026-11-25 for w3-routine/107 (`index-D5V4ZgbE.js`, `CronJob-DioyV2Vf.js`, `suspension-CuMMXxIN.js`, fetched without sign-in). The Server page (web, private, worker and static site) passes `actions: state === "Running" && [Connect (not for a static site), Manual Deploy]` and, while suspended, the same banner (`index-*.js` imports `Lr` from `CronJob-*.js`). `Lr` checks the suspenders in this order: `Billing` ("Suspended by Render", an invalid card, Update payment); `Monthly Quota Exceeded` ("Service suspended by Render", the Hobby bandwidth); `Free Tier Usage Exceeded` ("Free usage limit reached", Upgrade compute plan); `Free Tier High Egress` ("Service suspended", Upgrade compute plan); `Stuck Crashlooping` ("This service has been suspended in response to repeated crashes", a message on the logs and Clear build cache & deploy, View Service Logs and Resume); `Payment Method Removed` (the manual title, "Service suspended as a result of your credit card being removed."); `Parent Service` ("Suspended" and the not-billed line); a user's (`Fr`, above); anything else "Suspended by Render" for `Admin` and the other platform suspenders, else "Suspended", both with the not-billed line | bundle |
| Render hides the whole header on Logs, Metrics and Shell (`fluidWidth`) and on a deploy's or a build's detail (`hideResourceHeader`); every other cron page has it. Walked signed in on 2026-11-25 for w3-routine/106, on a cron job's Logs and a deploy's page, and on a web service's and a static site's pages: none drew the header, and the topbar's breadcrumb named the service and the page | walk (2026-11-25), bundle |

**Trigger Run** (`ja`, `Ma`).

| Fact | Source |
| --- | --- |
| A primary button labelled Trigger Run | walk |
| A click calls `runCronJob` at once, with no confirm, then opens `<cron>/logs?r=live` (Logs on Live tail), or `<cron>/events` when the mutation answers no run | bundle |
| Disabled with a tooltip, in this order: without permission (the permission's own message); while suspended, "Resume this cron job to trigger a run." (seen on the walk, on a suspended cron job's Runs page); for a cron job that is not image-backed whose build has not succeeded, "No successful build detected. View Deploys." with Deploys linked. Until the build succeeds the page polls it every 2 s | walk (the suspended reason), bundle |
| A failure raises an error toast that stays until dismissed (`autoDismiss: false`): "You don't have permission to run this cron job." for a permission error, else the server's message, else "Couldn't trigger a run. Try again in a moment." | bundle |
| Render's docs: a manual trigger during an active run first cancels it; they show no confirm ([render.com/docs/cronjobs](https://render.com/docs/cronjobs)) | docs |

**The facts under the source.**

| Fact | Source |
| --- | --- |
| First line: "Runs `<command>` `<schedule in words>`", the command as inline code | walk |
| The command is `dockerCommand` or `command`. A Docker or image cron job with neither reads "Runs `CMD` in `Dockerfile`" (the Dockerfile path, or `Dockerfile`): the image-backed case says Dockerfile too | bundle |
| The schedule in words is `cronstrue.toString(schedule)` with its first letter lowercased and " UTC" after AM or PM: "at 09:00 AM UTC", "every minute", "every 2 minutes", "every hour", "at 5 minutes past the hour", "at 0 minutes past the hour, every 2 hours", "at 09:00 AM UTC, only on Monday", "at 09:00 AM UTC, on day 1 of the month". A schedule `cron-validator` refuses, or one that never fires, reads nothing | walk ("at 09:00 AM UTC", "every minute"), bundle (the rest; the phrases from cronstrue 2.50.0) |
| Second line: "Last successful run `<date>`", the date local as "November 21, 2026 at 9:00 AM" plus the zone's name, with "UTC: `<date>`" in a tooltip when the viewer's zone is not UTC; "No successful runs yet." before the first | walk (the line), bundle (the format and the empty text) |
| No next-run line | walk, bundle |

**The Deploys page** (`She`, `Ohe`).

| Fact | Source |
| --- | --- |
| A "Search deploys and commits" field, and for a cron job that is not image-backed a secondary **Manual Build** button beside it; an image-backed cron job has none | walk, bundle |
| Manual Build calls `buildCronJob` at once, with no confirm or menu, and opens the new build. A failure toasts the server's message until dismissed | bundle |
| Disabled without permission (the run permission's message, in a tooltip), and while the workspace's pipeline minutes are spent, with "You've used up the maximum number of pipeline minutes specified by your spend limit. Learn more." | bundle |
| Every other type's Deploys page has the same "Search deploys and commits" placeholder | bundle |
| A row has no action: no Rollback and no Cancel (the cron row is drawn with `isRollbackSupported` false and no menu). The cron deploy page (`CronJobDeployContainer-*.js`) has neither control, and the cron routes have no `deploys/:deployId/rollback`, so Render's catch-all sends that URL to the cron job's page (read 2026-11-26, w1/157) | bundle |

## How bex maps it

| Render | bex (w3-routine/m554) |
| --- | --- |
| Sidebar: Runs, Deploys, Settings / Events, Logs, Metrics / Environment, Shell, One-Off Jobs | `service-nav.tsx`: a cron job's top level is Runs, Deploys, Settings; Monitor is Events, Logs, Metrics; Manage is Environment, Shell (a temporary instance of the cron job with its latest build and configuration, deleted when the shell closes, w6/m1001, walked on production 2026-12-12 at pin `09b9f37289bc`). One-Off Jobs stays out (`.pm/DO_NOT_DO.md`), and a cron job has no Disk and no Compute entry |
| `/cron/<id>` shows Runs | `/services/<id>` (and the alias `/cron/<id>`) redirects to `/services/<id>/runs`; bex lands every bare service URL on its type's primary tab (w5/m57), so the sidebar highlights Runs either way |
| Runs page | `/services/<id>/runs`: the run list and cancel (w2/m360; its rows are w3-routine/m556's); Trigger Run is the header's since w3-routine/m555 |
| Deploys page | `/services/<id>/deploys`: the deploy history every compute type has, titled Deploys; rows open `/services/<id>/deploys/<dep>`, with Deploys highlighted |
| `/cron/<id>/builds` lands on `…/deploys` | `/services/<id>/builds` lands on `/services/<id>/deploys` with its query (the filters w4/284 put in the URL), and `/services/<id>/builds/<dep>` on that deploy's detail; the w5/m39 alias maps `/cron/<id>/<rest>` to `/services/<id>/<rest>`, so Render's URLs land the same way. Another type's `/builds` lands on its primary tab |
| Settings' Compute section, `settings#compute` | A cron job's Settings has a Compute section after General, `id="compute"`, with its plan and Edit (the Compute page's section). The header's plan badge links `settings#compute`, and a cron job's `/services/<id>/compute` lands there. Since w22/m849, repo-backed cron jobs also expose editable **Build Command** (native) or **Dockerfile Path** and **Docker Build Context Directory** (Docker) in Settings → Build (with cron-specific rebuild confirmation copy, while keeping Pre-Deploy and Start Command hidden); Build-Source-linked cron jobs expose an editable **On / Off** Auto-Deploy select in Settings → Deploy without leaking repo-only Build fields; and `/cron/new` submits native repo-backed cron jobs with `startCommand` alone (`command: undefined`), matching REST `POST /v1/services` so Settings → Deploy opens clean |
| `/cron/<id>/plan`: the plan cards, Cancel to Settings, and a change that opens the new build; a suspended cron job's lands on Settings | w3-routine/105: a cron job's `/services/<id>/plan` (and the alias `/cron/<id>/plan`) renders `CronPlanPage`. It shows the Compute section with its cards already open, the current plan picked and Save disabled until another is picked. Cancel goes to `/services/<id>/settings`. A saved change opens the deploy it started (`updateServicePlan` returns it as `latestDeployId`; a cron job's build is its deploy), or goes to Settings when it started none. bex goes to Settings there because staying would leave a picker with nothing left to save. A suspended cron job's `/plan` lands on `/services/<id>/settings` with its query. The page has no sidebar entry and no title of its own, and nothing links to it. Every other type's `/plan` still lands on its Compute page (w6/m483) |
| Runs and Deploys under Render's names in the docs ("Builds page") | bex follows the dashboard. Render's docs still say Builds |

| Render (header and actions) | bex (w3-routine/m555) |
| --- | --- |
| A running cron job's one header action, Trigger Run; no Connect, no Manual Deploy | `service-detail-header.tsx`: a cron job's action slot holds `CronTriggerRunButton` (`cron-header-actions.tsx`) while it runs, on every cron page. A cron job has no SSH (it is refused over SSH as on Render; its Shell page opens a temporary instance instead, w6/m1001) and no internal address, so Render's rule for Connect (render it only with something to show) leaves none. Every other type's header is unchanged |
| Trigger Run: no confirm, then `logs?r=live`, or Events without a run | `useTriggerCronRun`: `runCronJob` at once, then `/services/<id>/logs?range=live` (bex's spelling of Render's `r=live`, w3-routine/m537), or `/services/<id>/events` when no run comes back. The server cancels an active run first, as Render's docs say. The confirm w4/m114 t003 added and the Runs card's own Trigger Run are gone. **Bundle only: Render's click was not tried on Render** (the walked cron jobs do real work; a disposable Render cron job costs at least $1 a month) |
| Disabled: permission, suspended, no successful build (Deploys linked) | The server's `cron_run_now` decision (permission, suspended, billing, `no_successful_build` — w22/m845) with its reason; when `no_successful_build` is projected (or `!hasServed(service)` on a legacy snapshot), "No successful build detected. View Deploys." with Deploys linked across repo, Build-Source, and unserved image cron jobs alike. `TriggerCronRun` refuses the same unserved state with `409 CRON_NO_SUCCESSFUL_BUILD` on REST, GraphQL, and MCP |
| A failure toasts until dismissed: the permission text, the server's message, or "Couldn't trigger a run. Try again in a moment." | The same, kept until dismissed (`duration: Infinity`, with a close button); a suspended refusal reads as its localized reason (w4/203) |
| Suspended: no header action; "Manually suspended · You are not billed for suspended services. · Resume service" | `ServiceSuspendedNotice` (`service-suspended-notice.tsx`) under the facts, on every type since w3-routine/107, chosen as Render's `Lr` chooses it since w3-routine/125: an owner's ("Manually suspended", or "Suspended by you" in a Hobby workspace, Render's `TIER1`, since w3-routine/m643), an unnamed billing fallback ("Suspended by bex") and an unknown suspender ("Suspended") show the not-billed line and the gated `resume` verb (which since w3-routine/m643 toasts Render's "`<name>` has been resumed." and opens the deploy the resume opened, [below](#the-resumes-deploy-2026-11-25-w3-routinem643)); `stuck_crashlooping` shows Render's critical crash-loop banner with its logs/Clear build cache & deploy message, View Service Logs and Resume `<type>`; spent Free instance hours (`billingSuspension: "free_tier_usage_exceeded"`) show "Free usage limit reached" and Upgrade compute plan; and spent Hobby bandwidth (`"monthly_quota_exceeded"`) shows "Service suspended by bex" and the Hobby bandwidth message with no action |
| "Runs `<command>` `<schedule in words>`" | `CronRunFacts`: the command override, else a native runtime's start command, else "`CMD` in `<Dockerfile path>`" (Render's wording, the image-backed case included); since w3-routine/m643 every schedule in Render's words: `describeCronRun` (`cron-schedule-words.ts`) gates on bex-api's own check and on the forms Render's `cron-validator` refuses, then words it with `cronstrue` 2.50.0, the first letter lowered and " UTC" after each time ("every 40 minutes", "at 09:00 AM UTC, Monday through Friday"). Other languages read cronstrue's locale for that language with the zone where their phrases put it. A schedule Render reads nothing for reads nothing (the expression fallback is gone) |
| "Last successful run `<local date>`", "No successful runs yet." | Since w3-routine/m643, "Last successful run November 22, 2026 at 1:00 AM PST" in the viewer's zone with the zone's short name, and off UTC Render's "UTC: Nov 22 09:00:00 AM" tooltip on the date (underlined on hover); no tooltip on UTC. Both wait for hydration. "No successful runs yet." before the first. The header's next run is gone (`nextRunAt` stays a REST, GraphQL and MCP extension) |
| Deploys rows and the deploy page: no Rollback, no `/rollback` route | w1/157: a cron job's Deploys rows, Events rows and deploy page offer no Rollback (`offersDashboardRollback` in `deploy-status.ts`), and `/services/<id>/deploys/<dep>/rollback` lands on that deploy's page (`redirectCronRollback`). REST, GraphQL and MCP still roll one back, as Render's API reference documents the verb for every service ([ADR018 § Rollback](../ADR018/deploys.md)) |
| Deploys: "Search deploys and commits"; Manual Build for a cron job that is not image-backed | Every Deploys page's search reads "Search deploys and commits". A repo-backed cron job's has `ManualBuildButton` beside the search and filter once the list is wide, on the count's line on a phone: the deploy trigger at once, then the new deploy's page with no toast, and a failure's message in a toast that stays until closed (w3-routine/m643); disabled with the `deploy` decision's reason, and since w3-routine/108 with Render's pipeline-minutes notice first while the workspace's minutes are spent (`pipelineMinutesExceeded` on `workspaceLimits`). Since w22/m849, a Build-Source-linked cron job renders `ManualDeployButton` (`Deploy latest build` / `Deploy a specific build…`, no Restart or commit items, honoring permission, protected-environment confirmation, and `pipelineMinutesExceeded`) in that same slot with matching `DeploysListSkeleton` geometry, while keeping the header's single **Trigger Run** button intact. An image-backed cron job has neither |

## The Runs page (2026-11-22, w3-routine/m556)

**Evidence.** The 2026-11-21 walk above (four cron jobs, nothing that acts clicked), and Render's public dashboard bundle re-read on 2026-11-22 without sign-in: `index-BR2q8yex.js` (`PF` the Runs page, `lhe` its state and cancel dispatch, `ohe` empty-state selection, `ahe` the 30-run slice with `build: void 0`, `vhe` and `jF` the list and header, `ghe` one row with `hhe = false` (`data-has-menu: false`), `yF` the relative timestamp line), `CronJob-D3WeWa8V.js` (`Hr`/`Sre` the Logs window URL, `Ur`/`Wr`/`Gr`/`xre` status icons and tooltips, `gi`/`Ere` client-side search, `li`/`si` search fields), `helpers-C_tFPHBn.js` (`Nv` trigger labels, `Pv` trigger user), `Duration-DvaXAync.js` / `LiveDuration-lHQuOv8Z.js`, and `CancelReasonText-Bio2zVo0.js`. Each source below is **walk** (seen signed in) or **bundle** (read in code only).

**Note on the earlier brainstorm's row menu.** `Copy run ID` and `Cancel run` in `index-*.js` belong to Render Workflows' `taskRun` table (`resource_type: "taskRun"`, `source: "table_row_menu"`), not cron job runs. On a cron job's Runs page (`ghe`), `hhe` is hardcoded `false` (`data-has-menu: false`) and the row's only action is an inline `Cancel` button while the run can be canceled.

**The list and rows** (`PF`, `vhe`, `jF`, `ghe`, `Gr`).

| Fact | Source |
| --- | --- |
| Search input above the list: placeholder "Search cron job runs", with an inline clear button once non-empty | walk (field), bundle (clear) |
| List header: **RUN** with a count badge (`t.toLocaleString()`), **TRIGGER**, **DURATION**; Trigger and Duration are columns from container width `50rem` (`@container(min-width:50rem)`) and fold under the run below that | walk, bundle |
| Each row: status icon with tooltip, title **"Cron job run"** (`ahe` passes `build: void 0`, so `e.build?.commit` is never populated for cron runs), subtitle "Run `<relative time>`" (with timestamp tooltip) plus `by you` / `by <email>` when manually triggered and `• Canceled …` when canceled, Trigger (`Scheduled`, `Manual`, `API`, …), and Duration (`14.5s`, `1m 5s`, `1h 2m`, `1d 4h`, live per-second while running, `—` before start) | walk (title, age, Scheduled, 14.5s), bundle (the rest) |
| Status icons and tooltips (`Gr`, `Ur`, `Wr`): filled green check **"Last successful run"** on the newest successful run only, outline green check **"Run succeeded"** on older successes, red X **"Run failed"** (`unsuccessful`), neutral X **"Canceled"** (`canceled`), spinner **"In progress"** (`pending`) | bundle |
| Both the status icon and the row link to `<cron>/logs?r=<start-1m>~<end+1m>` (or `now + 1m` while running; `end - 1h ~ end + 1m` if the run never started) | walk (row link), bundle (`Hr` formula) |
| Row action: inline destructive-ghost **Cancel** button (close icon) shown only when `canCancel` is true; clicks dispatch `cancelCronJobRun` immediately with no confirm dialog, silent on success and persistent error toast (`autoDismiss: false`) on failure. No row menu and no Copy run ID | bundle (`ghe`, `lhe`) |
| Loaded slice: Render slices the newest **30** runs (`ihe({allRuns, limit: 30})`) | walk (count 30), bundle (`ahe`) |

**Search** (`Ere`/`gi`, `li`, `si`).

| Fact | Source |
| --- | --- |
| Filters the loaded runs client-side on: status tooltip + API status word (`__search__statusText`, e.g. `Run failed failed`), `"Last successful run"` on the newest success (`__search__latestLabel`), trigger label (`__search__triggerLabel`), trigger user email (`__search__triggerUserEmail`), image ref/SHA when present, and run ID (`id`) when the query matches an ID shape | bundle |
| No matches: **"No matching results"** / "Not finding what you're looking for? Try adjusting your search and checking for typos." and a **Reset search** button | bundle |

**Empty and error states** (`PF`, `ohe`).

| Fact | Source |
| --- | --- |
| Built cron job with no runs (`empty-data`): **"This cron job hasn't run in the last 90 days."** / "You can trigger a run manually, or wait for the next scheduled run." over Trigger Run (disabled while suspended with "Resume this cron job to trigger a run.") | walk (suspended empty state), bundle |
| Unbuilt cron job with no runs (`empty-never-run`): **"This cron job hasn't run yet."** / "It will run once its first build finishes, or you can trigger a run manually." over Trigger Run | bundle |
| Both empty states keep the search input above the empty box | walk, bundle |
| Load failure (`!i.runs && !loading`): standalone warning banner **"We're sorry. We weren't able to load runs for this cron job. Refresh and try again?"** with no search input | bundle |

| Render (Runs page) | bex (w3-routine/m556) |
| --- | --- |
| "Search cron job runs" over the loaded runs (30); fuzzysort ranking | `cron-runs-section.tsx`, `cron-run-list.ts`: "Search cron job runs" with inline clear button; matches whitespace/slash-separated words across status label, API status word, "Last successful run", trigger label, trigger user email, and a full `crr-…` run ID (exact word matching, matching bex's Deploys search). Page size is Render's 30; bex keeps **Load more** (even while a search has no match) because bex's durable run history (w3-routine/m366) extends past 30 runs and past 90 days |
| RUN (count), TRIGGER, DURATION; rows of icon, "Cron job run", relative time + actor + cancel reason, Trigger, Duration | `cron-runs-frame.tsx`, `cron-runs-section.tsx`: shared container-query grid (`@3xl/runs`, 48rem vs Render's 50rem) used by both ready rows and skeleton placeholders. Status icons share `StatusKindIcon` with Deploys; newest success gets the filled check and "Last successful run". Whole row and icon link to `/services/<id>/logs?range=custom&rangeStart=<start-1m>&rangeEnd=<end+1m>` (`now+1m` while running; `end-1h..end+1m` if never started) |
| Inline Cancel on in-progress runs, no confirm, persistent error toast, no row menu | Inline destructive-ghost **Cancel** button gated by `cron_cancel_run` (re-read when active runs change, w4/249); cancels at once with no dialog, silent on success, `duration: Infinity` error toast on failure. No row menu or Copy run ID (matches Render's `hhe = false`) |
| Never-run, 90-day empty states over Trigger Run (with suspended tooltip); standalone load error | Exact Render copy in 8 languages; `CronTriggerRunButton` reused with `"Resume this cron job to trigger a run."` when suspended (`cron-header-actions.tsx`) and `"No successful build detected. View Deploys."` when unbuilt. Standalone amber alert on initial load error; preserves loaded runs if a background poll fails. Old single-run expand detail (`use-cron-run.ts`, `CronJobRun` query) removed |
| Pending skeleton matches ready geometry | `CronRunsFrameSkeleton` (`cron-runs-frame.tsx`) / `ServiceCronRunsSkeleton` (`route-skeletons.tsx`): search box + header + 30 row placeholders + reserved Load more slot |

## The resume's deploy (2026-11-25, w3-routine/m643)

**Evidence.** Render's public API spec as pinned in `lego/backend/internal/api/openapi/render-public-api-1.json`, and Render's public dashboard bundle read without sign-in on 2026-11-25 (`service-*.js` `resumeService`, `CronJob-*.js` `Pr`; the chunk hashes are in [w3-routine/m643](../../.pm/w3-routine/done/m643/README.md#what-render-does)). Render's docs and changelog say nothing about what a resume deploys: the API reference's "Resume service" reads only "Resume the service with the provided ID (if it's currently suspended)" and answers 202 with no body, and the webhook docs list `service_resumed` under service availability, beside the deploy events. No Render service was resumed for this record.

| Fact | Source |
| --- | --- |
| The deploy object's `trigger` enum carries `service_resumed`, beside `api`, `blueprint_sync`, `deploy_hook`, `deployed_by_render`, `manual`, `other`, `new_commit`, `rollback` and `service_updated`: a resume is one of the causes a deploy records | API spec |
| The dashboard's `resumeService` mutation selects `... on CronJob { build { ...buildFields } }` and `... on Server { deploy { ...deployFields } }`, and `Pr` opens that build or deploy when the answer carries one, after its "`<name>` has been resumed." toast | bundle |
| A deploy's started event (`Build Started`'s `trigger` object: `firstBuild`, `envUpdated`, `manual`, `deployedByRender`, `clearCache`, `rollback`, `user`, …) has no resume flag | API spec |
| Not established: which commit or image the deploy runs, and whether a cron job's resume rebuilds. The spec and the bundle name the deploy, not its content | — |

| Render | bex (w3-routine/m643) |
| --- | --- |
| A resume opens a deploy, trigger `service_resumed` | `apps.Service.Resume` resumes through `deploys.Service.ResumeDeploy`: a new deploy, trigger `service_resumed`, of the latest commit on the branch (an image service's saved image reference), with the changes saved while it was suspended, as Render's MCP server describes it since `e293e857` (w5/m773). The service stays suspended until that deploy is live, when the control plane lifts the suspension; a Free web service resumes without one. A cron job's resume opens one too (Render's answers a build). REST and MCP report `service_resumed` (Render's spelling), GraphQL the same, and the dashboard's Deploys list labels it **Service Resumed** |
| `resumeService` answers the deploy, which the dashboard opens | GraphQL `resumeService` answers it as `latestDeployId`; Resume service (the header notice, the Settings card, a row menu) opens `/services/<id>/deploys/<dep>` (`/static/…` for a static site), and stays on the page when it answers none |
| Render's `deploy_started` carries no resume flag | bex's `deploy_started` for it carries every flag false and the caller as `user`, on REST, GraphQL, MCP and webhooks |
| Unknown: what Render's resume deploys when it cannot re-release anything | bex opens no deploy, and resumes as before, when the service never went live, its serving release predates the records a Restart selects from, or opening the deploy fails. A deploy in flight does not bring a suspended service back: the resume opens its own beside it (w37/m977). The platform's own resumes (spent Free instance hours or included bandwidth lifting at the month's turn) and an idle wake open none either |
