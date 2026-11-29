# w1 · m658 — A sandbox group's page lists its sandboxes, snapshots and custom images, with each sandbox's details and events, as on Render

**Worker:** worker1 **Goal:** bex's sandbox group page becomes Render's: a Sandboxes list (the group's index) with live status, search, a time range, the group's run summary and terminate; a sandbox details drawer with its events, snapshots and details; a Snapshots page with snapshot details and delete; and a Custom images page with each image's versions. **Status:** done (2026-11-29; shipped in `945a49fbcc`–`7b1b5f12e9`, with fixes `a07bbe305e` and `72a9d9d839`; walked on dev-1 and on production: DoD 1–5 on pin `410850e80281`, DoD 6 in the last check on pin `a55c5c8850e2`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's group pages in `sandbox-groups.md` and settle the details the bundle leaves open — **DONE** | 45m | — |
| [t002](done/t002.md) | GraphQL: a group's sandboxes with Render's filters, paging and run summary, and the sandbox fields Render's drawer reads — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | GraphQL `sandboxEvents`: one sandbox's lifecycle, execution and snapshot events, newest first — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | The group page's navigation and its Sandboxes list — **DONE** | 2h | t002 |
| [t005](done/t005.md) | The sandbox details drawer: Events, Snapshots, Logs and Details, and Terminate sandbox — **DONE** | 1h45m | t003, t004 |
| [t006](done/t006.md) | The group's Snapshots page: list, snapshot drawer, Delete snapshot — **DONE** | 1h15m | t004 |
| [t007](done/t007.md) | The group's Custom images page: images by name, each with its versions and sandboxes — **DONE** | 1h30m | t004 |
| [t008](done/t008.md) | Links to a sandbox or a snapshot by id resolve to its group's drawer — **DONE** | 30m | t005, t006 |
| [t009](done/t009.md) | Verify in a real browser and over the API, on dev-1 and on production — **DONE** | 1h | t005, t006, t007, t008 |
| [t010](done/t010.md) | Render parity — **DONE** | 30m | t009 |
| [t011](done/t011.md) | Simplify — **DONE** | 15m | t010 |
| [t012](done/t012.md) | Test coverage — **DONE** | 45m | t010 |
| [t013](done/t013.md) | Closeout — **DONE** | 10m | t011, t012 |

Total: **13 tasks, about 13h15m**.

## What Render does

Read 2026-11-26 from Render's public dashboard bundle (the entry chunk, plus the `deploy`, `sandboxGroup` and `ResourceRedirector` chunks; Rollup renames chunk hashes every deploy, so find the code by the operation names and strings below) and from render.com/docs. Not walked signed in.

- **Routes and navigation.** A group lives at `/sandbox-group/<sbg-id>`. Its index and `sandboxes/*` show the Sandboxes list (a sandbox's drawer is a sub-path with a tab), and it has `settings`, `snapshots/*` and `builds/*` pages. Each route's loader sends the browser away unless the frontend flag `sandboxes` is on. The sidebar's **Custom images** entry (the `builds` page) shows only with the frontend flag `sandbox_builds`. The group's delete confirmation lists what goes with it: Sandboxes, Snapshots, Custom images (with `sandbox_builds`) and Brokered credentials.
- **Sandboxes list.** `sandboxesForGroup(input)` answers `cursor`, `hasMore`, `sandboxes`, `sortField` and `sortDirection`; the input carries statuses, a search, and `createdAfter` / `createdBefore` from the time range (All time and shorter ranges). Search reads "Search by name, sandbox ID, or status"; a status word becomes a status filter. A summary over the range shows **Total**, **Errored** ("Share of sandboxes in the time range that ended in an error.", `<0.1%` for a small share) and **Running** ("Creating, running, resuming, or suspending now, whatever the time range. These count against the concurrency limit."), over a chart of ended runs split Succeeded / Errored ("Couldn't load sandbox runs" on error). `SandboxGroupRunningCount` reads `sandboxGroup { runningSandboxCount }`. Rows update live (`sandboxesForGroupUpdated`, `sandboxUpdated`), with **Pause live updates** / **Resume live updates**. Columns can be shown or hidden. Selected sandboxes can be terminated together ("Failed to terminate N sandboxes. Please try again."). Empty states: "Create your first sandbox" with CLI and SDK starter code (Homebrew, direct download, Python 3.10+, Node.js 18+), "No matching sandboxes" ("Try another search, or widen the time range.", Clear filters), and "Couldn't load sandboxes" with Try again.
- **Sandbox fields** (`sandboxListFields`): `id name status createdAt startedAt endedAt errorReason networkPolicy allowedDomains timeoutSeconds timeoutAt idleTimeoutSeconds sourceSnapshotId sourceBuildId sourceBuild { id name } source { … on SandboxEmailSource { email } … on SandboxTemplateSource { templateId } } region { id description } image { name registryUrl } plan { name cpus memoryGb storageGb }`. Statuses Creating, Resuming, Running, Errored, Suspended, Suspending, Terminated.
- **Sandbox details drawer.** Tabs **Events**, **Snapshots**, **Logs** (only with the group permission `viewSandboxLogs`; Render's log explorer filtered to the sandbox) and **Shell** (only with `sandbox_shell`; not built here, see below). Details: Sandbox ID, Group, Plan, Cost, Duration, Timeout, Idle timeout, Network (Policy: Allow all, Deny all, Allow list; Allowed domains), Region, Snapshot or Image it started from ("Imported image" / "Base image", Go to snapshot, Go to image), Trigger (Dashboard, User, API key), Tags, Usage limits (Memory, Storage). The menu has **Terminate sandbox** (`terminateSandbox` answers `id status endedAt`). When the open sandbox stops: "Your selected sandbox stopped. Switched to a running one."
- **Events** (`sandboxEvents(sandboxId, before, beforeId, limit)` answers `hasMore` and events; `sandboxEventsSubscription` streams new ones). Every event has `id timestamp outcome label`. A lifecycle event adds `lifecycleType trigger` (Created, Resumed, …); an execution event `summary executionId executionType operation fullCommand exitCode startedAt completedAt` ("New command or file transfer"; Path, Full command, Exit code, Execution ID, View in logs); a snapshot event its snapshot `id kind status failureCode requestedAt capturedAt sizeBytes` (View snapshot). Strings: "Loading events", "Loading earlier events", "No events yet.", "Couldn't load events. Try again shortly.".
- **Snapshots page.** `SandboxSnapshots(input)` pages `snapshots` (`id sandboxGroupId name kind status sourceSandboxId plan { name cpus memoryGb } sizeBytes failureCode requestedAt capturedAt expiresAt`), with "Search snapshots" and the time range; `SandboxSnapshotsForGroupUpdated` keeps it live. Statuses Capturing, Available, Failed, with failure texts ("An internal error stopped the capture.", "This capture timed out.", "The source sandbox was terminated before the capture finished.", "The source sandbox errored before the capture finished.", then "Create a new snapshot to try again." / "New sandboxes can't start from it."). The drawer ("Snapshot details") has Details (Type, Resource constraint, Source sandbox, Size, Captured, Lifecycle, Expires or Never) and Sandboxes (started from it), starter code to restore it, and **Delete snapshot** ("This permanently deletes …", `DeleteSandboxSnapshot(sandboxGroupId, id)`; "Couldn't delete the snapshot. Try again."). Empty: "Create your first snapshot" ("You need a running sandbox to create a snapshot.").
- **Custom images page** (`sandbox_builds`). `SandboxBuildSources(input)` lists one row per image name: `name source { repository image reference } latestBuild latestSucceededBuild`; `SandboxBuilds(input)` lists one image's versions (`id sandboxGroupId name source sourceDigest status failureReason createdAt finishedAt`); `SandboxBuildsForGroupUpdated` keeps both live. "Search images"; statuses Queued, Importing, Available, Unavailable, with failure texts ("Render couldn't pull the image. Check the registry credentials.", "Render couldn't find the image. Check the image name and tag.", "The import took too long.", …). The drawer's tabs are Versions, Details (Latest available version, Source, Image, Digest, Version ID) and Sandboxes. Empty: "Import your first image" with CLI and SDK starter code ("Import an image (linux/amd64)"). The dashboard imports and deletes nothing: import is CLI and SDK only.
- **Links by id.** `resourceTypeBySandboxId` and `resourceTypeBySandboxSnapshotId` (the `ResourceRedirector` chunk) read a sandbox's or snapshot's `sandboxGroupId` so a bare id resolves to its group's page.
- **Docs and flags.** render.com/docs/sandboxes-creating (read 2026-11-26) names the dashboard for one thing: "You can also create groups from the + New > Sandbox Group menu in the Render Dashboard. In the Dashboard, you can optionally place a group in a project environment." Creating a group lands on its page, whose index is the Sandboxes list, so the `sandboxes` flag is a staged rollout of a documented public beta ("Render Sandboxes is in public beta."), as `artifact_reuse` was for Build Sources. Custom images are documented too (render.com/docs/sandboxes-creating § Providing a custom image) and were announced in Render's changelog on 2026-11-25 ("Use custom base images with Render Sandboxes"), so `sandbox_builds` is the same kind of rollout. Both pages are therefore built here (the w1/149 rule, not w1/148's).

### The shell (not built)

The drawer's **Shell** tab renders only when the frontend flag `sandbox_shell` is on. render.com/docs (the sandbox pages and the CLI reference: `render sandboxes copy, create, exec, list, snapshots, stop`) and the changelog have nothing on an interactive sandbox shell as of 2026-11-26, so it closes as w1/148 closed `oauth_proxy`: the ledger rows `CreateSandboxShellSession` and `sandboxGroupShellPermission` are `flagged` on `sandbox_shell`. Building it would also need the user: `.pm/DO_NOT_DO.md`'s one-off jobs and ephemeral shells line forbids expanding the service shell milestones into "hosted sandboxes". For a later build:

- `mutation CreateSandboxShellSession($sandboxId) { createSandboxShellSession(sandboxId) { url expiresAt } }` returns a URL the terminal connects to; `query sandboxGroupShellPermission($id) { sandboxGroup(id) { permissions { accessShell { permissionLevel message } } } }` gates it.
- Strings: "Start a new shell", "Reconnecting…", "The shell disconnected.", "The shell couldn't start.", "The shell couldn't start. Try again shortly.", "The shell exited.", "A shell isn't available for this sandbox. It may have ended.", "Shell access is limited" with "Protected environment" and "You don't have permission to open a shell." / "You don't have permission to open a shell in this sandbox.". The terminal is xterm.js (WebGL with `shell_webgl_renderer`).
- bex already has the mechanism: an agent session's web Shell reaches its sandbox through the ssh-gateway's `pods/exec` with a TTY ([ADR104 § Terminals in a sandbox](../../../../docs/ADR104-sandbox-render-parity.md#terminals-in-a-sandbox-w4m545-w4m574-w4m598)).

## bex today

Verified 2026-11-26 on main `33f407ff55`.

- **Dashboard:** `dashboard/src/routes/sandbox-groups_.$sandboxGroupId.tsx` shows the group's name, id, Default badge, three cards (Region, Concurrency limit, Default) and `SandboxGroupCredentialsPanel`; `dashboard/src/features/sandbox-groups/` also has the create dialog and the environment field. No sandbox, snapshot or image is shown anywhere in the dashboard.
- **GraphQL** (`lego/backend/internal/api/testdata/schema.graphql`): `sandboxes(sandboxGroupId, name, status)` returns a whole unpaged list with no time range or search; `Sandbox` has `id name status createdAt terminatedAt image plan region networkPolicy timeoutSeconds idleTimeoutSeconds sandboxGroupId` and none of `startedAt`, `errorReason`, `timeoutAt`, the snapshot or image it started from, or who created it. `SandboxGroup` has no running count. `sandboxExecutions(id)`, `sandboxSnapshots` / `sandboxSnapshot` / `deleteSandboxSnapshot`, `sandboxImages` / `sandboxImage` / `deleteSandboxImage` and `terminateSandbox` exist. There is no `sandboxEvents` and no GraphQL subscription: the dashboard polls for live data.
- **Logs:** `GET /v1/logs` refuses Render's `sandbox` filter by name ("sandbox output is not served by the logs API", `unsupportedLogFilters` in `lego/backend/internal/logs/rest.go`); a command's output is read from the sandbox's run stream.
- **Service code:** `lego/backend/internal/sandbox/` (`graphql.go`, `executions.go`, `snapshots.go`, `images.go`, `groups.go`).
- **Ledger:** the `gap` rows in [dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md#sandboxes) and the `sandbox_builds` and `sandboxes` flag rows name this milestone; the shell's two rows are `flagged` on `sandbox_shell`.

## What shipped (2026-11-26)

- **Backend:** GraphQL `sandboxesForGroup(input)` (statuses, search by id or name, created range, the snapshot or image versions a sandbox started from, cursor paging), `sandboxGroupRuns` (Total, Errored, Succeeded and 30 buckets over a range), `SandboxGroup.runningSandboxCount`, `sandboxEvents(sandboxId, before, beforeId, limit)` over lifecycle, execution and snapshot events, `sandboxSnapshotsForGroup(input)`, `sandboxBuildSources(input)`, `sandboxSnapshot` by id alone, and the drawer's `Sandbox` fields (`startedAt endedAt errorReason timeoutAt sourceSnapshotId sourceBuildId sourceBuild source trigger planSpec`) and `SandboxSnapshot.failureCode`/`planSpec`. Lifecycle events are a new store (migration 0350, `sandbox_lifecycle_events`), recorded at create, suspend (verb and idle sweeper), resume (verb and for a command), terminate and group delete. One GraphQL document lists the group once for all its fields (`core.WithRequestMemo` per document). Backend tests: `lego/backend/internal/sandbox/group_pages_test.go` (real Postgres).
- **Dashboard:** `/sandbox-groups/<id>` is a layout with the group's sidebar (Sandboxes, Snapshots, Custom images, Settings); Sandboxes is the index with search (a status word filters), the time range, Total/Errored/Running and the run chart, Pause/Resume live updates, Show or hide columns, select-and-terminate, paging and Render's three empty states; the sandbox drawer (`?sandbox=<id>&tab=`) has Events (Load earlier events), Snapshots and Details with Terminate sandbox; Snapshots has its drawer and Delete snapshot (sudo phrase); Custom images has its Versions, Details and Sandboxes drawer; Settings holds the region, Make default, the concurrency limit, the brokered credentials and Delete sandbox group; `/sandboxes/<sbx-id>` and `/sandbox-snapshots/<snp-id>` resolve a bare id. Strings in all eight locales; skeletons in `group-page-skeletons.tsx`.
- **Decisions and follow-ups:** recorded in [sandbox-groups.md § What bex does](../../../../docs/render-artifacts/sandbox-groups.md#what-bex-does-w1m658). Follow-ups: [w1/162](../../162.md) (the Logs tab and the `sandbox` logs filter), [w1/163](../../163.md) (a sandbox's Cost), [w1/164](../../164.md) (renaming a group; the ledger had `updateSandboxGroupName` as matched).

## Definition of done

1. A group's page opens on its Sandboxes list, with Render's navigation (Sandboxes, Snapshots, Custom images, Settings). The list pages, searches by name, id or status, filters by time range, shows Total, Errored and Running over the range, updates while live updates are on and holds still when paused, and terminates one or several selected sandboxes.
2. A sandbox's drawer shows its events newest first with earlier pages on demand, its snapshots, and Render's details (where it started from, who started it, plan, cost, duration, timeouts, network), and Terminate sandbox ends it. A Logs tab shows the sandbox's output, or t001 has filed the `sandbox` logs filter as its own item and the drawer leaves the tab out until it ships.
3. The Snapshots page lists the group's snapshots with Render's statuses and failure texts, its drawer shows a snapshot's details and the sandboxes started from it, and Delete snapshot removes it after confirmation.
4. The Custom images page lists the group's images by name with their latest and latest available versions, and its drawer lists an image's versions and the sandboxes started from it.
5. A link to a sandbox or a snapshot by id lands on its group's page with its drawer open; another workspace's id finds nothing.
6. Every new page and drawer has a pending frame that matches its ready state at 1440 and 390 px, and fits at 390 px with no sideways scroll, in all eight locales.
7. The ledger rows in `dashboard-operations.md`, `docs/render-artifacts/sandbox-groups.md`, ADR104 and ADR018's sandbox rows say what bex does.
8. Walked on dev-1 and, once a production pin carries the milestone, on production as the QA user in a disposable group.

## Unblock (2026-11-26)

- **Affects:** t009 (step 3, the production walk), then t013.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to 410850e80281` (`918667a83f`), carries `7b1b5f12e9` (`git merge-base --is-ancestor 7b1b5f12e9 410850e80281` exits 0), so the gate `pin must carry 7b1b5f12e9` holds. No decision was needed and none was made.
- **Next:** t009 step 3 as the QA user in a disposable group of `bex-canary`, which the walk deletes afterwards; every pending frame (route skeletons and in-page loading states) compared with its ready state at 1440 and 390 px on production; then t013.

## Production walk (2026-11-26)

t009 step 3 ran on pin `410850e80281` as the QA user in `bex-canary`, in a group `qa-20261126-m658-g` (disposable) it deleted afterwards ([t009](done/t009.md#production-walk-2026-11-26-pin-410850e80281)). DoD 1–5 held. DoD 6 did not: nothing scrolled sideways at 390, but the layout's header, the Sandboxes skeleton's summary and rows, the sandbox and image drawers' skeletons, the Events, Snapshots and Sandboxes tabs' one-line "Loading" texts and the credentials panel's header were shorter than what replaced them, and a sandbox ended from its drawer showed its Terminated event only after a reload. The fix draws each frame as the ready markup's line boxes and reads the events again when the status changes; on dev-1 each frame now matches its ready state at 1440 and 390 px. Production checks the frames again once a pin carries the fix (`a07bbe305e`), then t013 closes. Follow-up: [w1/170](../../170.md).

## Source + Goal linkage

- **Source:** promoted from [w1/152](../152.md) on 2026-11-26 by `/loopx w1`; the note was filed from w1/m645's dashboard ledger ([done/m645](../m645/README.md)). Its own estimate said "more than an hour: promote to a milestone".
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). bex already shows sandbox groups in every workspace ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md)) and serves everything these pages read on REST, GraphQL and MCP, but a user who creates a group in the dashboard lands on a page that shows none of its sandboxes, snapshots or images.
- **Expected outcome:** a user sees and manages a group's sandboxes, snapshots and imported images in the dashboard, as on Render, without the CLI.
- **Why now:** the ledger just made the gap checkable, sandbox snapshots (w32/m285), images (w2/m358) and suspend (w4/m596) are shipped and verified, and Render's 2026-11-25 custom images announcement widened the surface.
- **Triage notes (2026-11-26):** the note's "no flag" was wrong (the w1/148 worker reported it). Every page here sits behind `sandboxes`, the Custom images page also behind `sandbox_builds`, and the Shell tab behind `sandbox_shell`. Render documents sandboxes, the dashboard's group create and custom images, so the first two are staged rollouts of a documented beta and are built. Nothing documents the shell, so it is left out and its rows are `flagged`, as w1/148 ruled. The note did not mention the drawer's Logs tab; t001 settles it.
- **Render parity task:** included (t010), because the milestone adds GraphQL fields and dashboard pages.

## Parked (2026-11-26)

**Gate:** pin must carry `a07bbe305e`. Nothing is needed from the user. Then a worker signs in as the QA user (`bash scripts/qa-login.sh`), makes a disposable group in `bex-canary` with a sandbox that has run a command and a snapshot, and an imported image with a sandbox started from it, and compares each frame t009 lists with its ready state at 1440 and 390 px, holding GraphQL to keep it pending: the layout's header, the Sandboxes, Snapshots, Custom images and Settings skeletons, the sandbox drawer (cold, and its Events, Snapshots and Details tabs), the snapshot drawer's and image drawer's Sandboxes, and the image drawer's versions. It also ends a sandbox from its drawer and sees its Terminated event without a reload. Then it deletes the group, signs out, and runs t013.


## Unblock (2026-11-26, second)

- **Affects:** t009 (DoD 6's loading frames on production, left from the walk on pin `410850e80281`), then t013.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to 6ba91ca5b72f` (`9c76d4ae72`), carries `a07bbe305e` (`git merge-base --is-ancestor a07bbe305e 6ba91ca5b72f` exits 0), so the gate `pin must carry a07bbe305e` holds. No decision was needed and none was made.
- **Next:** as the QA user in a new disposable group of `bex-canary`, each frame the park lists against its ready state at 1440 and 390 px with GraphQL held, the window itself not scrolling while a frame is held (the w1/m657 lesson; its fix `83a2ff4630` is not on this pin), and a sandbox ended from its drawer showing its Terminated event without a reload; then the group deleted, the session signed out, and t013.

## Production check (2026-11-26, pin `6ba91ca5b72f`)

t009's frames ran again on pin `6ba91ca5b72f` as the QA user in `bex-canary`, in a group `qa-20261126-m658-f` (disposable) that the check deleted afterwards ([t009](done/t009.md#production-check-2026-11-26-pin-6ba91ca5b72f)).

- **English held.** At 1440 and 390 every frame the park listed matched its ready state, except where the data decides (row counts, an event's kind, the credentials body, a suspended sandbox's Timeout). The window could not scroll in any held frame or ready state.
- **Terminate sandbox** showed its Terminated event in the drawer without a reload.
- **Two locales failed at 390.** In Russian the Sandboxes page scrolled sideways by 49 px, because the live-updates button outgrew the column. In Spanish and Portuguese the drawer's snapshot row wrapped its date and size and outgrew its frame by 24 px.
- **The fix:** the button's label ends in an ellipsis. The row puts its badge on the name's line, with the date and size on one line under it, and the row's frame does the same. On dev-1, in all eight locales at 1440 and 390, nothing scrolls sideways and the row is 66 px loading and ready.

## Parked (2026-11-26, second)

**Gate:** pin must carry `72a9d9d839`. Nothing is needed from the user. Then a worker signs in as the QA user, makes a disposable group in `bex-canary` with a sandbox that has a snapshot, and checks two surfaces in all eight locales (`?lang=`) at 1440 and 390 px. The Sandboxes page must not scroll sideways, loading or ready, where Russian scrolled 49 px. The sandbox drawer's Snapshots tab row must match its loading frame, with GraphQL `SandboxSnapshotsForGroup` held, where Spanish and Portuguese grew 24 px. The worker then deletes the group, signs out and runs t013. Every other frame t009 lists already matched on pin `6ba91ca5b72f`. The fix changed nothing else, so re-checking those frames in English is enough.

## Unblock (2026-11-28, third)

- **Affects:** t009 (DoD 6's two locale fixes on production, left from the check on pin `6ba91ca5b72f`), then t013.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to a55c5c8850e2` (`1fa5985cc2`), carries `72a9d9d839` (`git merge-base --is-ancestor 72a9d9d839 a55c5c8850e2` exits 0), so the gate `pin must carry 72a9d9d839` holds. No decision was needed and none was made.
- **Next:** as the QA user in a new disposable group of `bex-canary` with a sandbox that has a snapshot, in all eight locales at 1440 and 390 px: the Sandboxes page must not scroll sideways, loading or ready, and neither may the window; the sandbox drawer's Snapshots tab row must match its loading frame with `SandboxSnapshotsForGroup` held. The other frames t009 lists are checked again in English. Then the group is deleted, the session signed out, and t013 runs.

## Production check and closeout (2026-11-28 to 29, pin `a55c5c8850e2`)

t009's last check ran as the QA user in `bex-canary`, in a group `qa-20261128-m658-c` (disposable) that it deleted afterwards ([t009](done/t009.md#production-check-2026-11-28-to-29-pin-a55c5c8850e2)).

- **Both fixes hold** in all eight locales at 1440 and 390 px. The Sandboxes page does not scroll sideways in its loading frames, ready or paused, and neither does the window. The drawer's snapshot row is 66 px loading and ready. Putting the old styles back on the Russian page brought back the 49 px scroll, so the check can see the bug.
- **English again:** every other frame t009 lists matches its ready state at both widths.
- **The definition of done holds.** DoD 1–5 were walked on production pin `410850e80281`, where a terminated sandbox's Terminated event appeared only after a reload; since `a07bbe305e` it appears without one, on this pin too. DoD 6 holds on this pin. DoD 7's rows are in `dashboard-operations.md`, `sandbox-groups.md`, ADR104 and `docs/ADR018/render-operation-omissions.md`. DoD 8 is t009's dev-1 and production walks.
- **Follow-up:** [w1/186](../../186.md), the Russian Running label cut mid-letter at 390 px, found in this check. It does not make the page scroll or move anything when data loads.
