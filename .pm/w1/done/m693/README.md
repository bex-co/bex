# w1 · m693 — A Free service's Shell and Disk tabs open Render's upgrade dialog

**Worker:** worker1 **Goal:** on a Free web service, private service or background worker, the Shell and Disk tabs open Render's "Enable Shell Access" / "Enable Disk Access" dialog. The Shell shows its sample terminal behind it. The dialog lists only what bex's Starter plan really adds. **Status:** done (all 11 tasks; walked on a local dev-9 stack and on production pin `6b838aba67fc`, 2026-12-03)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's dialog, and check each "also includes" line against bex's Starter plan — **DONE** | 30m | — |
| [t002](done/t002.md) | The shared upgrade dialog: Cancel goes to Events, Review upgrade options goes to Compute — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | The Shell tab on Free: Render's sample terminal behind the dialog — **DONE** | 45m | t002 |
| [t004](done/t004.md) | The Disk tab on Free: the dialog in place of the tab's contents — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Eight locales, and the Shell and Disk loading frames for a Free service — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | Walk a Free service's Shell and Disk tabs on dev-1 and production — **DONE** | 45m | t005 |
| [t011](done/t011.md) | The sidebar's Shell and Disk items on a Free service carry Render's upgrade badge — **DONE** | 45m | t001 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006, t011 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **11 tasks, about 6h30m**.

## Definition of done

1. Opening Shell or Disk on a Free service opens a dialog titled "Enable Shell Access" or "Enable Disk Access", with Render's description and Render's sentence ("Shell is not supported for free compute plans." / "Disks are not supported for free compute plans.").
2. The dialog lists what upgrading to Starter "also includes", leaving out any line bex's Starter does not add. One-off jobs is left out (see the divergence below).
3. Cancel or close goes to the service's Events, and **Review upgrade options** goes to its Compute page.
4. Behind the Shell's dialog sits Render's sample terminal, ending at the service's `{id}:/#` prompt.
5. A paid service's tabs are unchanged, and so is a suspended paid service's. The loading frames match the Free ready state.
6. Walked on production at 1440 and 390 px in all eight locales.
7. On a Free service, the sidebar's Shell and Disk items carry Render's upgrade badge, whose popover links to Compute (t011, added 2026-11-30 by `/pmx them to w4`).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w1` (2026-11-26), item 3, verified before filing.
  - Render's public dashboard bundle was read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`). Find the code by the strings quoted here.
  - `index` defines the dialog (`unsupportedMessage`, `feature`, `referringTab`): title `Enable ${feature}`, description "Upgrade your instance and get more out of Render.".
  - Its body is the unsupported sentence, then "Upgrading to the **Starter** compute plan also includes:" over ✓ Zero downtime, Web shell and SSH access, Persistent Disks, One-off jobs, Scaling.
  - Its footer: Cancel goes to `${servicePath}/events`, and **Review upgrade options** goes to `/compute` (`/settings#compute` for a cron job).
  - The Disk tab renders only the dialog when the plan is `Free` (`freeTierPlans`).
  - `ServiceShellStarter` checks the shell permission first, then Free (sample terminal plus dialog), then running, else "The shell is unavailable for suspended services.". The sample terminal reads "==> Welcome to Render Shell.", "Here are some things you can do with the shell:", " - Remotely interact with your service", " - ...", "🧑‍🚀 Be careful, astronaut! You are now in a live production environment." and `{id}:/#`.
  - No flag gates it. The analytics events it fires (`Upsell Upgrade Modal Opened`) are not part of this work.
- **bex today (checked 2026-11-26):**
  - The Shell tab shows a "Shell access isn't available" card with "SSH needs a paid compute plan. Free services don't include shell access." and a Change compute plan link (`dashboard/src/features/services/components/service-shell-page.tsx`, `lib/ssh-remedy.ts`, w4/143).
  - The Disk tab shows `services.diskPaidOnly` (`components/disk-section.tsx:118-120`).
  - bex's Free plan is limited to one instance (`lego/backend/internal/apps/service.go:5191`), and refuses autoscaling, disks and SSH. Free web services sleep.
- **Divergence for the user's sign-off:** the list omits "One-off jobs", because one-off jobs are an anti-goal ([`.pm/DO_NOT_DO.md`](../../../DO_NOT_DO.md), "One-off jobs … and ephemeral shell instances"). Listing a feature bex will not ship would be false. t007 records it in ADR018. If the user wants it listed, that needs the anti-goal reversed first.
- **Not a duplicate of:**
  - w4/143, which shows the Free and suspended reasons and remedy links that this dialog replaces on Free.
  - w3-routine/124, which fixes the Shell and Metrics loading frames. t005 coordinates with it.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a Free user who opens Shell or Disk sees what Render shows: why the feature is unavailable, what Starter adds, and one click to the plan picker.
- **Why now:** every Free service's Shell and Disk tabs differ from Render's today, and this is independent of w1/m691–m692.
- **Render parity task:** included (t007). Dashboard pages change. REST, GraphQL and MCP do not.
## What changed from the plan (2026-12-03)

Render's public dashboard bundle was read again on 2026-12-03, without signing in (453 chunks; the entry chunk is the one w1/m692 read on 2026-12-02, not the one this was filed from). The dialog, the sample terminal, the Disk page and the sidebar badge are the code this milestone was filed from, and no flag gates any of them: neither the flag tables in [dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md) nor the code that draws them names one. Every string is in [shell-page.md § Free plan](../../../../docs/render-artifacts/shell-page.md#free-plan-w1m693).

- **t001:** `shell-page.md` already existed (w1/m691). Its new § Free plan records Render's order, the sample terminal, the dialog and the badge, and decides each list line with its evidence: Zero downtime, Web shell and SSH access, Persistent Disks and Scaling stay; One-off jobs goes. `disks.md` § Free plan records the Disk page.
- **t002:** `ServiceUpgradeDialog` (`dashboard/src/features/services/components/service-upgrade-dialog.tsx`), with the rule and the list in `lib/free-upgrade.ts`. It is open from the first render and has no closed state, as Render's: Cancel, the close button, Escape and a click outside go to Events, and **Review upgrade options** is a link to Compute. It sends nothing.
- **t003:** the sample terminal is drawn in the Web Shell's own box (430 px, w1/m692), not Render's 300 px block, so every Shell state has the same outer size. Its lines are translated, and say "Welcome to bex Shell.". Render's order holds: a caller the shell decision (`serverActions`, w4/726) refuses reads why in that box, with no dialog; the dialog opens once the decision has answered (or could not be read), so a refused caller never sees it come and go. The tab's description stays above it, as on every bex tab. A suspended Free service gets the dialog, as on Render; a suspended paid one keeps its Resume card.
- **t004:** the Disk tab on Free is its description under the dialog, and reads no disk (`useDisk(…, { skip })`).
- **t005:** all eight languages carry the 17 new strings, with Render's English in `en`. The Shell frame draws the sample terminal's box for a Free service, and the Disk frame leaves out the disk card, from the service's cached read (the Services list's or its own) or the parent's loader. The dialog floats over the page, so no frame draws it. **Also changed:** the Disk frame's description was two fixed bars, which the sweep found 24 px shorter than the page's two-line description at 1440 px and 36 px at 390 px. It now lays out the page's own line invisibly, as the Shell's does, which also stops a paid service's disk card moving by that much.
- **t011:** the badge is a bolt after the item's name, opened by the pointer resting 600 ms on it, as Render's. Its link opens the service's Compute page, where bex's `/plan` lands anyway. Only Shell and Disk carry it: bex has no Jobs item. It is hidden while the sidebar is collapsed to icons, and, as Render's, it is hover only.
- **t007:** ADR018's SSH and Persistent disks rows say what changed, and record the One-off jobs omission as awaiting the user's sign-off, filed as [w1/204](../../blocked/204.md). `deploy-detail-page.md`'s "Hard non-goal" row no longer lists the browser Shell or persistent disks. REST, GraphQL and MCP are unchanged; the shell ticket and the disk are refused on Free as before.
- **t008:** `/simplify` moved the Disk tab's Free branch above a comment it had split from its code, and made `opensUpgradeDialog` reuse `diskEligibleType` instead of a third copy of the three service types.
- **t009:** dashboard tests cover the dialog's words and list on both tabs (One-off jobs absent), where Cancel, close and Escape and Review upgrade options land, the sample terminal's prompt, Render's order (refused, then Free, then suspended), a refused decision with no dialog, a decision still checking, the frames for Free and paid, the badge on Free only and its popover's link, and the paid and wrong-type tabs unchanged. `TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface` shows a Free service still gets no shell ticket (REST, GraphQL) and no disk (REST, GraphQL, MCP), with nothing written, while the same service on Starter gets both; breaking either server check fails it.
- **t006:** walked on a `dev-9` stack, not `dev-1`, which this run may not use, then on production once it carried the commit ([§ Production walk](#production-walk-t006)).

## Local walk (t006, 2026-12-03)

**Where:** a `dev-9` stack on the local mock cluster, started for this run and torn down after it. These are not production results. The code was `0890412a78` plus this change, unchanged during the sweeps (its sources' fingerprint matched before and after). It shipped rebased onto `e45f234c55`, whose commits since `0890412a78` change no dashboard file.

**Real:** bex-api, the operator, Kratos, an OpenFGA of its own loaded with the platform's authorization model, the dashboard's dev server, the pods and the browser. **Different from production:** no SSH gateway ran (no Free service can open a shell, and the paid contrast needs only its card), there was no TLS edge and no billing, and dev-9's request and auth-failure limits were raised for the run and went away with the stack. The services were made for this run (disposable): two Free web services, one of them suspended, and a Starter one for the paid contrast, which costs nothing locally.

**The functional walk (English at 1440 px, and Chinese at 390 px; all 24 checks passed in one run):**

- A Free service's Shell opens "Enable Shell Access" with Render's description in bex's words, "Shell is not supported for free compute plans. Upgrading to the Starter compute plan also includes:" and the four lines, over the sample terminal, whose nine lines end at `{id}:/#`. No "Shell access isn't available" card.
- Its Disk tab opens "Enable Disk Access" with its own sentence and the same four lines, and no disk card.
- On both tabs, Cancel, the close button, Escape and a click outside each landed on `/services/{id}/events`, and **Review upgrade options** on `/services/{id}/compute`, where nothing was touched.
- The sidebar's Disk and Shell, and nothing else, carry the badge. Resting the pointer on it opened "Upgrade your compute plan to use this feature.", and its link landed on Compute, not the Shell.
- A suspended Free service's Shell and Disk open the dialog.
- The Starter service's Shell shows the Web Shell card and its Disk tab the Add disk card, with no dialog and no badge. Suspended, its Shell shows the Resume card and its Disk tab the Add disk card, with no dialog.
- In Chinese at 390 px the dialog fits the window, and 取消 lands on Events.
- The dashboard sent no GraphQL mutation during the walk.

**bex-api (all 11 checks passed):** for both Free services, GraphQL `createShellSession` and REST `POST /v1/services/{id}/shell-ticket` were refused ("shell access needs a paid compute plan", or the suspension first for the suspended one), REST `POST /v1/disks` was refused ("disks require a paid compute plan"), no disk was listed, and the plan stayed Free. The Starter service's ticket was minted, as the contrast.

**Layout: 96 runs, all accepted.** Eight languages, 1440 and 390 px, the Shell and the Disk tab of the Free service, and three ways of opening each: a direct load, a real hover over the sidebar item from Logs and then a click, and a navigation from the Services list, once its row was drawn, with the service's own read held. The direct loads and the hovers held `serverActions` (the Shell's shell decision; on Disk the header's). Requests are batched, so a hold also held the reads sent with it. Each sample was taken on a visible page, with its read confirmed held before and after it. The boxes compared were the tab's heading, its description, the sample terminal and the tab's column, each from the column's top.

- **The frame against the finished page: 0 px in all 96 runs.** The held navigation is the one that shows the route's frame: the sample terminal's box for the Shell, and the description alone for the Disk tab, from the Services list's cache. The direct loads and the hovers sample the page itself before the held read returned: the Shell's sample terminal with no dialog yet, and the Disk tab with its dialog already open, as it waits for no read.
- **The dialog moves nothing:** the Shell's samples have no dialog and its finished pages do, and they match to 0 px; the body's margin and padding stayed 0 px with the dialog open in every run.
- **Movement after the sample:** none in any of the 96 runs (a layout-shift score of 0).
- **The header above the Disk tab** moved the tab's column down 28 px at 1440 px and 40 px at 390 px after the held navigation, in every language. The Free service had gone to sleep, and the service header's frame leaves out the "Sleeping to save resources" line the finished header adds. That is the header's frame, not this change's, and is filed as [w1/205](../205.md). The Shell has no header.
- **Sideways and fit:** in all 96 runs, and in 32 more with the dialog open on a direct load (eight languages, both widths, both tabs), neither the window nor the page's scroller could scroll sideways, and the dialog fitted the window with no scroll of its own. The tallest, in Japanese, is 412 px at 390 px, with 16 px either side and 244 px above and below.

**Not measured here:** production, which waits for the deploy (below); a member the shell decision refuses on a Free service, which component tests cover; a Free private service or background worker, which bex does not sell (component tests cover the three types).

**Runs that did not count:** two earlier full sweeps were discarded and run again. In the first, this run's own `yarn test` regenerated the route tree, which reloaded the dev server under the sweep: one run met the reload, and later ones drew frames before the Services list had loaded. The second showed that race on its own, and measured the column from the window's top, so the header's sleeping line counted as the tab's. The sweep above waits for the list's row before the held navigation, and measures the tab from its column's top. The first functional walk stopped where it hovered the badge before the page had hydrated, which opens nothing; the walk was run again from the start. No request was refused (no `429` or `AUTH_OVERLOADED`).

## Production walk (t006)

**Gate (cleared 2026-12-03, [Unblock](#unblock-2026-12-03-pin-6b838aba67fc)):** pin must carry `4f85ccb539`, the commit that shipped t001–t005, t007–t009 and t011. Production's pin was `97dadfd94331` when it landed, which does not carry it.

Everything here is free: one disposable Free web service, no paid service, no plan, billing or payment change. A paid service's tabs are unchanged by this milestone's code, and the local walk took that contrast on dev-9 (§ Local walk); it needs no paid service on production.

**Before:** production must serve the commit. Check that the newest `chore(deploy): pin platform images to <sha>` on `origin/main` contains it, that the `deploy.yml` run which put that pin there ran its `deploy` job and finished, and that the assets `dashboard.bex.co` serves are that image's. Record the pin before and after the walk, tie every result to it, and redo the walk if it moves.

**As the QA user in `bex-canary`** (`scripts/qa-login.sh`), loading pages one at a time, stopping at the first `429` or `AUTH_OVERLOADED` for 10 minutes, and redoing any run that met a refusal:

1. Create one disposable Free web service, `qa-YYYYMMDD-m693-free` (disposable), from `docker.io/traefik/whoami:v1.10.3` on port 80, with GraphQL `createService`. Record its id, and wait until its first deploy is live.
2. Open `/services/{id}/shell` and `/services/{id}/disk` at 1440 and 390 px in all eight languages, on a direct load, after a real hover over the sidebar item from Logs, and with the service's read held from the Services list. Each opens "Enable Shell Access" or "Enable Disk Access" with Render's sentence, "Upgrading to the Starter compute plan also includes:" and Zero downtime, Web shell and SSH access, Persistent Disks and Scaling (no One-off jobs). The Shell's sample terminal ends at `{id}:/#`. Sample frames only while the read is confirmed held, before and after. The frame matches the finished page, the dialog moves nothing, the window never scrolls sideways, and the dialog fits at 390 px.
3. On each tab, Cancel, the close button, Escape and a click outside land on the service's Events, and **Review upgrade options** on its Compute page. Stop there: touch nothing on Compute. No GraphQL mutation is sent.
4. The sidebar's Shell and Disk carry the badge, and nothing else does. Resting the pointer on one opens "Upgrade your compute plan to use this feature.", whose link lands on Compute.
5. bex-api refuses the service's shell ticket (GraphQL `createShellSession`, "shell access needs a paid compute plan") and a disk (REST `POST /v1/disks`, "disks require a paid compute plan"), and lists no disk. The service's plan is still Free.
6. Suspend the service. Both tabs still open the dialog.
7. Delete the service by its recorded id after a name check, and confirm it answers 404. Log out, and confirm a read answers 401.

### Run (2026-12-03, pin `6b838aba67fc`): every step held

**Where:** production, as the QA user (an Admin) in `bex-canary` (Scale), in headless Chromium, 13:51–14:26Z.

**One pin.** The newest pin on `origin/main` was `6b838aba67fc` at all 14 reads, from 13:51Z to 14:25:49Z: before and after each sweep, around the walk and after the cleanup. No deploy ran in that time: the one `deploy.yml` run, for `e95359800e`, skipped its `build` and `deploy` jobs. At each read, the live sign-in page's 11 script and style files were byte for byte the pinned image's. So were all 46 to 49 files each sweep's browser loaded, 42 to 45 of them not in the previous pin's image.

**The fixture:** `qa-20261203-m693-free` (disposable, `srv-dc8n8k0a165c73emela0`), a Free web service from `docker.io/traefik/whoami:v1.10.3` on port 80. It was created with GraphQL `createService` at 13:53:20Z, and its first deploy was live at 13:53:38Z. It fell asleep at about 14:08Z, after 15 minutes with no request, and stayed asleep. Each run says which it met.

1. **Step 1 holds** (above).
2. **Step 2 holds: 192 frame runs, all accepted.** Each sample was taken on a visible page, with its read confirmed held before and after it. The boxes compared were the tab's heading, its description, the Shell's sample terminal and the tab's column, each from the column's top.
   - **The ways in:** a direct load with `ServerActions` held. A real hover over the sidebar item from Logs, until the browser had fetched the tab's code (all 48 such runs saw it), then a click, with `ServerActions` held. An in-app navigation from the Services list, once the fixture's row was drawn, with its `Server` read held.
   - **The runs:** awake, the Shell (48) and the Disk tab (48) in eight languages at 1440 and 390 px, three ways in each, 13:56–14:07Z. Then `/services/{id}/shell/{suffix}` (32), by a direct load and the held navigation: 10 awake, 22 asleep. Then, asleep, the Disk tab's 48 again, and the Shell's 16 held navigations, 14:11–14:21Z.
   - **The frame against the finished page: 0 px in all 192.** The held navigation shows the route's frame: the sample terminal's box for the Shell, and the description alone for the Disk tab, with no disk card. A direct load and a click after a hover sample the page before the held read returns: the Shell's sample terminal before its dialog opens, and the Disk tab with its dialog already open.
   - **The dialog's words in every language:** in all 192 finished pages, the title, its description, the sentence with **Starter** in bold, the four lines (Zero downtime, Web shell and SSH access, Persistent Disks, Scaling; no One-off jobs), Cancel, **Review upgrade options** (a link to `/services/{id}/compute`) and the close button's name were the pinned locale files' words for the page's language. The Shell's sample terminal was its nine lines, ending at `srv-dc8n8k0a165c73emela0:/#`.
   - **Movement after the sample:** the tab's column did not move in 176 runs. In the 16 held navigations to the sleeping service's Disk tab, it moved down 28 px at 1440 and 40 px at 390, in every language, when the header's read landed. That is the header's frame leaving out its "Sleeping to save resources" line, [w1/205](../205.md), seen on production as on dev-9. The tab itself still matched its frame to 0 px, and the Shell has no header. The browser's layout-shift score was 0 in 190 runs, those 16 included, so their move was measured from the column's top alone. Two Disk runs from Logs at 390 px (Chinese, Russian) scored 0.0001 and 0.0002, all of it marked as following the click and in the service header above the column.
   - **Sideways and fit:** in all 192, neither the window nor the page's scroller could scroll sideways. The dialog fitted the window with no scroll of its own, and the body kept 0 px margin and padding while it was open. The tallest at 390 px was Japanese, 412 px, with 16 px either side and 244 px above and below. At 1440 px it was 512 px wide and 288–328 px tall.
   - **Nothing else:** no run sent a mutation, a write or a shell ticket request, opened a WebSocket, read the instance list or read a disk.
3. **Step 3 holds, 20 of 20.** In English at 1440 px and Chinese at 390 px, on a direct load of each tab, asleep: Cancel (取消), the close button, Escape and a click outside each landed on `/services/{id}/events` with the dialog gone. **Review upgrade options** landed on `/services/{id}/compute` (heading Compute, 计算), where nothing was pressed. No mutation and no write was sent.
4. **Step 4 holds, 4 of 4.** In English at 1440 px, and in Chinese at 390 px in the sidebar's sheet, Disk and Shell carried the badge, and no other sidebar item did. Resting the pointer on each badge opened "Upgrade your compute plan to use this feature." (升级你的计算套餐即可使用此功能。), and its link landed on Compute, not on the tab.
5. **Step 5 holds.** After a check of the fixture's id, name and plan, GraphQL `createShellSession` answered "conflict: shell access needs a paid compute plan; Free services have no SSH or shell", and REST `POST /v1/services/{id}/shell-ticket` the same with 409. REST `POST /v1/disks` answered 400 "bad request: disks require a paid compute plan". `GET /v1/disks?serviceId=` listed none, and REST and GraphQL both read the plan as `free`.
6. **Step 6 holds.** `POST /v1/services/{id}/suspend` answered 202 at 14:25:11Z, and bex-api reported the service suspended at once. Its Shell and Disk, in English at 1440 px and Chinese at 390 px, opened their dialogs, the Shell's over the sample terminal, with no Resume card and no other card. The plan was still `free`.
7. **Step 7 holds.** After a check of its id, name, workspace and plan (`free`), the fixture was deleted by its recorded id (REST `DELETE` 204 at 14:25:37Z). Then REST `GET` answered 404, GraphQL `server` `NOT_FOUND`, and the workspace listed no service by its name. The QA session was logged out (`qa-login.sh --logout`), and Kratos `whoami`, REST and GraphQL answered 401 to its old cookie. The account's language was not touched: each run set its language in its own browser context.

**The fixture stayed Free** at every read, from its creation to the check before the delete.

**Refusals and runs that did not count:** no request was refused (no `429` and no `AUTH_OVERLOADED`). Six trial runs in English at 1440 px, before the sweeps, are not counted. The walk's first chain stopped at its pin check before the suspension, where fetching one dashboard file timed out in its TLS handshake, a network error and not a refusal. That check and every step after it ran again, and the service was suspended once.

**Not checked on production:**

- DoD 5's paid and suspended paid tabs. A paid service costs money, which needs the user's permission, and the walk may touch no service it did not create. They rest on the dev-9 walk (§ Local walk) and the component tests, as this section planned.
- A caller the shell decision refuses (the QA user is an Admin), a Free private service or background worker, and the badge hidden while the sidebar is collapsed to icons. Component tests cover them.
- The exits, the badge and the suspended tabs in the other six languages. The dialog's words in all eight come from the frame runs' finished pages.
- Focus and the keyboard inside the dialog, beyond Escape.

t010 closed the milestone the same day.

## Unblock (2026-12-03, pin `6b838aba67fc`)

- **Affected:** w1/m693 t006 (§ Production walk) and t010.
- **Source:** verified evidence; the gate was the pin alone.
  - **The pin carries m693.** Production's newest pin, `chore(deploy): pin platform images to 6b838aba67fc` (`eacbda8178`, 2026-12-03 13:12:04Z), carries `4f85ccb539` (`git merge-base --is-ancestor 4f85ccb539 6b838aba67fc` exits 0).
  - **Its `deploy.yml` run (47107812823) deployed it.** The `deploy` job ran 13:10:39–13:19:00Z and succeeded, rolling bex-api (13:18:39Z) and then the dashboard (13:18:57Z) onto the pushed image. The four `deploy.yml` runs since, for `78f4e8ef5f`, `bb793b3101`, `d7085d42d0` and `550cb2586b`, skipped their `build` and `deploy` jobs.
  - **Production serves this pin's dashboard.** At 13:51Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:51ff2a2d…`), 8 of them not in the previous pin's.
- **Next:** § Production walk as the QA user in `bex-canary`, on one disposable Free web service, at no cost, with every result tied to one pin. Then t010, if the definition of done holds there.
- **Outcome (2026-12-03):** every step held at pin `6b838aba67fc` ([Run](#run-2026-12-03-pin-6b838aba67fc-every-step-held)), and the walk found no defect of m693's own, so t006 and t010 are done and the milestone is closed.
