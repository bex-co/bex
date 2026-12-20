# w1 · m691 — A service's Shell always opens on a named instance, picked as Render's picker picks it

**Worker:** worker1 **Goal:** the Shell page attaches to one named instance, chosen, kept in the URL and announced as Render's Shell does, and its `ssh` command names that instance. **Status:** done (2026-12-15: t001–t005 and t007–t009 shipped in `0a10ed6847`; t006's paid part held on production pin `8332ebf9be91`, [§ Paid part](#paid-part-2026-12-15-pin-8332ebf9be91), and t010 closed it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's Shell instance rules in `docs/render-artifacts/shell-page.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | The picker: no "Any ready instance", Render's default, a read-only picker with Render's tooltip for one instance — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The URL `/services/{id}/shell/{suffix}`, which Render's link and bex's own SSH into instance links open — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The "{instance} is not available. Now connected to {instance}." toast — **DONE** | 45m | t002 |
| [t005](done/t005.md) | The `ssh` command names the selected instance — **DONE** | 30m | t002 |
| [t006](done/t006.md) | Walk a 2-instance and a 1-instance service on dev-1 and production — **DONE** | 45m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 6h15m**.

## Definition of done

1. The Shell page never offers "Any ready instance". It opens on the instance its URL names when that instance is running, and otherwise on the first running instance.
2. A service with more than one running instance keeps the selected instance in the path, `/services/{id}/shell/{suffix}`. A service with one shows a read-only picker with Render's tooltip, and its URL stays `/services/{id}/shell`.
3. Render's `/web/srv-…/shell/{suffix}` link, and bex's Logs and Metrics SSH into instance, open the Shell on that instance. The old `?instance=` form still works.
4. A URL naming an instance that is not running, or a selected instance that stops, shows Render's toast and connects to the first running instance. As on Render, there is no toast when the one that stopped was the last in the list (corrected 2026-12-01, [shell-page.md](../../../../docs/render-artifacts/shell-page.md)).
5. With more than one instance, the page's `ssh` command is `ssh srv-…-{suffix}@…` for the selected instance, and it connects to that pod. With one instance it is `ssh srv-…@…`, as on Render, whose command takes the instance from the URL (corrected 2026-12-01).
6. All of the above walked on production at 1440 and 390 px, in all eight locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w1` (2026-11-26), item 1, verified before filing.
  - Render's public dashboard bundle was read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`, 459 chunks). Chunk hashes change with every Render deploy, so find the code by the names and strings quoted here.
  - `ServiceShellStarter` defines the Shell page.
  - `server-instances` chooses the instance: of the instances whose status is running, the URL's one when listed, else the first. It reports a "not available" instance when the URL's instance is not running at load, or when the selected one disappears.
  - `urls` gives the URL suffix as the id's last `-` part.
  - `useSSHAddress` builds `${serviceId}-${instance}@ssh.${region}.render.com`.
  - No flag gates any of it. The page's only flag is `shell_local_echo`, which the ledger already records as flagged.
- **bex today (checked 2026-11-26):**
  - `dashboard/src/features/services/components/web-shell-panel.tsx` defaults to "Any ready instance" (`ANY_INSTANCE`, `:18`, `:49`, `:92`). It quietly falls back to it when the selected instance is gone (`:66-71`).
  - The route takes `?instance=` (`dashboard/src/routes/services.$serviceId.shell.tsx:15`).
  - Render's `/web/srv-…/shell/{suffix}` redirects to `/services/srv-…/shell/{suffix}` (`dashboard/src/common/lib/render-alias.ts`), which no route serves.
  - `service-shell-page.tsx:43` prints `ssh {sshAddress}` with no instance.
  - The gateway already takes a complete instance id as the SSH user ([ADR035](../../../../docs/ADR035-ssh.md) step 5).
- **Not a duplicate of:**
  - w2/m55, which built the picker with "any" as its default.
  - w3-routine/m528, which added the log line's SSH into instance link.
  - w4/501, which gave the picker its accessible name.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the Shell chooses, shows and remembers an instance as Render's does, and Render's own deep links to an instance work on bex.
- **Why now:** Render's links to an instance land on a page that does not exist. [w1/m692](../m692/README.md) (reconnect) builds on this milestone's not-available rule.
- **Render parity task:** included (t007). The dashboard Shell page and its `ssh` command change. REST, GraphQL and MCP do not.

## What changed from the plan (2026-11-30 to 2026-12-02)

Render's bundle was read again on 2026-11-30. Its entry chunk was still the one this milestone was filed from. No flag gates any of this, and Render's changelog of 2025-09-11 documents it, so it was built.

- **t001:** Render also re-reads the list when the tab is shown again, at most once every 30 seconds, and has no timer. `docs/AGENTS.md` has no list of artifacts, so [shell-page.md](../../../../docs/render-artifacts/shell-page.md) is linked from ADR018's SSH row, ADR035, `dashboard-routes.md` and `dashboard-operations.md` instead.
- **t002:** with no running instance, Render draws no picker, and its shell names no instance. bex does the same, so the server still says why, such as "wait for the current deploy to go live". "The first running instance" means the first one that a shell opens on. During a rollout, the new release's pods are `running` before the SSH gateway accepts them, and bex lists newest first. So GraphQL `serviceInstances` gained `acceptsShell`, which follows the gateway's own rule, and the SSH into instance links use it too. REST and MCP are unchanged.
- **t003:** since this was filed, w3-routine/m707 had pointed Render's path at `?instance=`. The path now has its own route, under the Shell route. It draws nothing itself, so the page and its open session stay mounted while the URL changes. `?instance=` moves into the path. The tab's heading and the hidden service header both depended on the exact path `/shell`, so both now cover the new one.
- **t004:** asking for a ticket does not check that the instance's pod exists. The gateway checks that, and when it refused at connect it gave no reason, so the browser could not have known. It now gives `instance_gone`, only after its authorization checks and only when the ticket names an instance ([ADR035](../../../../docs/ADR035-ssh.md#sessions-across-a-deploy-w4m352)). Render announces nothing when the instance that stopped was the last in the list, so DoD 4 now says so.
- **t005:** Render's command takes the instance from the URL, and with one instance the URL names none. DoD 5 now says so.
- **Found by the review and fixed:** if a second instance was found gone before the first one's list read returned, Apollo answered both with the first read. The new list was never read, and the Shell fell back to a shell that named no instance. Each read now starts after the one before it, with a test that fails without the fix.
- **Also changed:** the line under the `ssh` command no longer says that the command selects a ready instance, because it can now name one.
- **After the rebase (2026-12-02):** main had moved to 5-character instance ids (w4/m736), and the picker now shows that slug as logs and metrics do. A link with an older, longer id still opens the instance it begins, as the gateway reads it. Main also refuses a shell before a service's first release goes live (`d93321f1c3`), so with no instance the page now shows that reason before any terminal opens. That refused page is smaller than its loading frame, which is [w1/201](../../done/201.md).

## Local walk (t006, 2026-11-30 to 2026-12-02)

**Where:** a `dev-9` stack on the local mock cluster, torn down afterwards. These are not production results.

**Real:** bex-api, the operator, Kratos, an OpenFGA of its own loaded with the platform's authorization model, the `ssh-gateway` binary built from this change (with its login-requirement and key-grant checks against bex-api), the pods, the browser, and OpenSSH.

**Different from production:** the gateway ran on this machine and listened only on loopback. It re-checked each open shell every 5 seconds, and used the database owner's role. `ssh` was pointed at that gateway. There was no TLS edge, and no billing. The services were made for this run: two instances, one, and one whose health check never passes. All three were on Starter, which costs nothing locally.

**The server, over the API, the gateway and the pods:**

- A shell that names either instance reports that instance's id as its hostname. The id also comes from a real pod's name. A shell that names none opens on one of the two.
- A running instance of another service is refused when the ticket is requested: "instance does not belong to this service". That service's suffix under this service's id gets a ticket, and the gateway then refuses it with `instance_gone`. So is an instance that never existed. Nothing ran, and no session was recorded.
- `ssh <instance id>@…` runs on that instance, and `ssh <service id>@…` reaches the only one. Another service's suffix is refused, with the same bare "Permission denied (publickey)" as before.
- After the first browser walk, 32 sessions had 32 `StartShellEvent` and 32 `EndShellEvent` rows. None was still open, and none named another service's instance.
- While both services first rolled out, their pods were `running` before they accepted a shell. Render's filter alone would have opened the Shell on one of those.

**The browser, on the code before the rebase (English, 1440 and 390 px):** all 43 checks passed, with each shell's instance read from its own hostname.

- **Choosing:** the bare URL opened on the first instance. The picker offered the two instances and nothing else. A pick opened that instance's pod, changed the URL and the `ssh` command, and added no history.
- **Links:** `/web/{id}/shell/{suffix}`, `/services/{id}/shell/{suffix}`, the same with the whole id, and `?instance={instance id}` all opened the instance they named. The tab kept its heading, and the service header stayed hidden. Logs', Metrics' and Events' links were covered only by component tests.
- **Not available:** another service's suffix showed one toast, with a close button, and the first instance opened. A sentence in the URL was ignored.
- **One and none:** with one instance, the URL was bare, the picker was read-only and showed its tooltip, and the command named the service. With none, there was no picker and no toast, and the page showed the server's reason: "The service has no running instance yet; wait for the current deploy to go live".
- **Stopping (1440 px only):** after the pod behind an open Shell was deleted, the toast named it, and the Shell moved to the instance the toast named. After a service's only pod was deleted, the Shell moved to its replacement with no toast, as on Render.
- The window never scrolled sideways.

**Rejected runs.** None of these count. The cause of the first is unknown, and the rest come from this test setup.

- **The first browser walk** had one failed check, at 1440 px: the combined check for another service's suffix. The toast was right, so the URL or the terminal failed. **The cause was not proven.** The likely one was found later: keystrokes typed at a fresh shell's first prompt can be eaten (see the walk after the rebase, below). That walk ran before the review's changes. On the code before the rebase, that case passed at both widths, and in a separate probe at 1440 px. In all 24 loads of that probe, one ticket named the first instance, one socket opened, the URL had already moved when the toast appeared, and the terminal was on that instance.
- **The probe** was redone until it was clean. Four attempts ended with a `429`, and one timed out at the same point with no code recorded. The only code recorded was `AUTH_OVERLOADED`, and bex-api's metric named the cause: its limit on uncached session checks for one credential, 60 a minute. Opening pages quickly one after another uses that up. The final runs raised this limit and the request limit on dev-9 only, so neither was under test.
- **Kratos's port-forward** kept sticking. It refused one live check, and one probe couldn't load its page. At one point 22 of 24 session checks hung. Only that port-forward was restarted, and then 60 of 60 answered. The refused check was redone.
- **The first layout pass** threw out its six direct-load samples, because they were taken before the held read had started. It was redone in full.

**Layout, on the code before the rebase: 144 runs, all accepted.** That is eight languages, 1440 and 390 px, one, several and no instances, and three ways of opening the page: a direct load, a real hover and click from Logs, and an in-app navigation with the service's own read held. The direct loads and the hovers held the instance list. Requests are batched, so each hold also held the reads sent with it. Each sample was taken on a visible page, with its read confirmed held before and after. The sources' fingerprint matched before and after the sweep. The boxes compared were the tab's heading, both cards, the picker and the terminal.

- **The frame against the finished page, with one or several instances:** 0 px in all 96 runs.
- **With none:** the Web Shell card was 40 px taller at 1440 px and 72 px taller at 390 px in all 48 runs, because the refused shell shows a Reconnect button and its reason. The picker was left out of this comparison, because the finished page has none. This change did not touch that part of the terminal ([w1/200](../../done/200.md)).
- **Movement after the sample, with one or several instances (direct loads):** none in 22 of the 32 runs. The other 10 were all at 390 px, with layout-shift scores of at most 0.0129. A follow-up probe, one direct load each in English, German, Japanese and Russian with several instances, asked the browser what moved. In German, the connecting status wraps to two lines, so the terminal moves down 20 px and then back ([w1/200](../../done/200.md)). In the other three, the browser no longer had the element that moved. Its box was 48 px tall at the very top of the window, where the top bar is, so it was probably there and not in the Shell. That is a guess from its position. Chinese, Spanish and Portuguese had the same 0.0012 score but were not probed.
- **Movement after the sample, for the two entries that start with a click:** the score was 0 in all 64 runs, but **that does not show that nothing moved.** The script left out every shift the browser marks as following recent input, which covers about the first half second after a click. Only totals were saved, so what it left out cannot be recovered. The frame comparison above does not use this score.
- **Movement with none:** up to 0.0450, the growth above.
- **Sideways scroll:** none in any run.

After the sweep, 250 sessions had 250 start rows and 250 end rows. None was still open, and none named another service's instance. The follow-up probe opened more shells after that count, and they were not counted before the stack was deleted.

The service with no healthy instance had never had a live release, and its first deploy later failed. It then listed no instances but still had an `ssh` address, so it stayed the "none" case throughout.

**Cleanup:** the three services were deleted by recorded id after a name check, and each id then answered 404. The `dev-9` stack, its workspace's namespaces, its OpenFGA container, the gateway and the dashboard server are gone.

**Not checked:**

- Anything on production, or through the production TLS edge.
- The functional walk in any language but English. The other languages were checked only for layout.
- Movement in the first half second after a click, and while switching instances.
- Stopping an instance at 390 px.
- A Developer in a protected environment in a browser. Component tests cover this, and the server's protected-environment check was not changed.
- The SSH into instance links in Logs, Metrics and Events in a browser. Component tests cover these.
- A rolling deploy with the Shell open. A Go test checks that `acceptsShell` agrees with the gateway's resolver while a deploy is in progress.

### Again, after the rebase onto main (2026-12-02)

While this change waited to land, main gained 114 commits. Three of them changed what the Shell does: the 5-character instance ids (w4/m736, `78f2b678a0`), `ssh srv-…-<slug>` (w4/m733, `fe6c44514c`), and the shell verbs' runtime blockers (`d93321f1c3`), which refuse a shell before a service's first release goes live. Merging them needed real changes, so everything above was checked again on the merged code (`0a10ed6847`), on a new `dev-9` stack, which was then torn down. These are not production results.

- **The merge:** the picker shows main's 5-character slug, as logs and metrics do. A URL or a stored event's link that still carries an older, longer id opens the listed instance whose id it begins, as the gateway reads it (ADR035 step 5). A shorter form that two instances share names neither. The `ssh` command and the URL name the listed id. On the page, a refused or blocked shell shows its reason, and the `ssh` command gives way to it.
- **The server (10 of 10 checks):** each named instance opened that very pod, a shell that names none opened one of the two, each listed id begins exactly one pod's 20-character id, another service's instance was refused at the mint ("instance does not belong to this service"), and that service's suffix under this service's id, a 20-character id that never existed and a 5-character one (`00000`) all got `instance_gone` from the gateway.
- **Native `ssh` (4 of 4):** each 5-character id landed on its own pod, `ssh <service id>@…` reached the only pod, and another service's suffix under this service's id got the same bare "Permission denied (publickey)".
- **The browser (45 of 45 checks, English, 1440 and 390 px; stopping pods at 1440 px only):** the same walk as above, plus a pod's real 20-character id from before w4/m736, which opened that pod with no toast at both widths. With no instance able to take a shell, the page now shows the blocked reason, "The service has no running instance yet. Wait for the current deploy to go live.", with no picker, no toast and no terminal.
- **In this environment:** the shared cluster's operator predates w4/m736, so each pod's hostname was still its 20-character id. The checks therefore matched a hostname to the listed id it begins, and to no other.
- **What the walk had to work around:** busybox `ash`, the shell in the test image, asks the terminal where its cursor is when it draws its first prompt. Keystrokes that arrive while it reads the answer can be eaten: across my tries, a command typed at the first prompt lost its first 10 characters 5 times in 33, though the browser had sent every one, and typed at a second prompt it never did (8 of 8, and then the whole walk). The walk now presses Enter once and types at the second prompt. That race is the likely cause of the first walk's unexplained failure above. Also, a pick hands focus back to the picker as its list closes, as a Radix Select does, so the walk clicks into the terminal, as a person would, before it types.
- **Layout:** 144 runs, all accepted, in eight languages at 1440 and 390 px, on a direct load, after a hover and with the service's read held; the sources' fingerprint matched before and after. With one or several instances, the frame and the finished page matched to 0 px in all 96 runs, as before the rebase. Movement after the sample: 9 of those runs moved, all at 390 px, with scores up to 0.0148; the held entries never did, and the score still leaves out the first half second after a click. With none, the page is now refused before any terminal and is smaller than its frame in all 48 runs: the Web Shell card by 32 px at 1440 px and 32 to 52 px at 390 px, the SSH card by 130 px at 1440 px and 142 to 182 px at 390 px, by language. That comes from `d93321f1c3`, not from this change, and is filed as [w1/201](../../done/201.md). It replaces what [w1/200](../../done/200.md) measured before the rebase for this service. The window never scrolled sideways.
- **Audit rows:** after every check above, 239 sessions had 239 start rows and 239 end rows. None was still open, and none named another service's instance.

## Production walk (t006)

The Shell opens only on a paid service, and a worker may not spend money. So the walk has a free part and a part that needs the user's permission. Run both as the QA user in `bex-canary`, at 1440 and 390 px. Create disposable services only, record each id, check that id before every connection, and delete the services at the end. Record the pin before and after. Type nothing but `echo` and `hostname` in a shell.

**Free, once production carries the commit (run on 2026-12-03 at pin `97dadfd94331`, and all three held: [Free part](#free-part-2026-12-03-pin-97dadfd94331)):**

1. Create a disposable Free web service.
2. Its `/services/{id}/shell`, `/services/{id}/shell/{any suffix}`, `/web/{id}/shell/{any suffix}` and `?instance=` each show the "Shell access isn't available" card. The tab heading stays, the service header stays hidden, and nothing is announced. The loading frames match the page in all eight languages.
3. GraphQL `serviceInstances` answers `acceptsShell`, true for its running instance. `GET /v1/services/{id}/instances` still answers `{id, createdAt}` alone.

**With the user's permission (about 3 cents an hour):** allow a worker to create, for at most two hours, three disposable Starter web services in `bex-canary`: A with two instances, B with one, and C with one instance whose health check never passes. That is four Starter instances at $4.90 a month each, billed by the second, so at most 6 cents. It changes no plan and adds no payment details.

1. **DoD 1:** A's bare Shell URL opens on the first instance in the list. A's URL for the second opens on the second. `hostname` in the shell prints that instance's id: click into the terminal and type at its second prompt, since a busybox shell can eat keys at its first, and a pick leaves focus on the picker. The picker offers the two instances and nothing else.
2. **DoD 2:** a pick replaces A's URL and adds no history. B's URL stays bare, and its picker is read-only with the tooltip. C has no picker, and the page says why; record how far C's page moves from its frame, for [w1/201](../../done/201.md).
3. **DoD 3:** `/web/{A}/shell/{suffix}`, `/services/{A}/shell/{suffix}`, the same with the whole id, and `?instance={instance id}` each open that instance. So do Logs', Metrics' and Events' SSH into instance, including an event from before w4/m736 whose link carries a 20-character id.
4. **DoD 4:** A's URL with B's suffix opens A's first instance, with the toast. With the Shell open on A's second instance, restart A. The Shell moves to a live instance, with the toast when another instance was listed. A ticket for B's instance through A is refused.
5. **DoD 5:** the copied command, run with a key the run registers and then removes, reaches the instance it names. B's command names the service alone.
6. **DoD 6:** repeat steps 1 to 4 in the other seven languages, and compare the loading frames with the page in each: A, B and C, after a real hover, with the read held, and on a direct load. The window never scrolls sideways. Report movement after the frame separately, and count the layout shifts marked `hadRecentInput` too, because the local sweep left those out.

### Free part (2026-12-03, pin `97dadfd94331`)

**Where:** production, as the QA user (an Admin) in `bex-canary` (Scale), in Chromium, 2026-12-03 07:16–07:37Z. Production serves m691 without w1/m692.

**One pin.** It was read before and after each sweep (07:16, 07:18, 07:23, 07:30, 07:34 and 07:36Z) and was `97dadfd94331` every time. Each time, the live sign-in page's 11 script and style files were all in that pin's dashboard image ([Unblock record](#unblock-2026-12-03-pin-97dadfd94331-the-pin-gate-only)).

**The fixture:** `qa-20261203-m691-free` (disposable, `srv-dc8helkucr9c739l3s70`), a Free web service from `docker.io/traefik/whoami:v1.10.3` on port 80, created with GraphQL `createService`. Its first deploy went live within a minute, with one running instance, `…-v9dqj`.

1. **Step 1 holds:** the fixture above.
2. **Step 2 holds.**
   - **The URLs (English, 1440 and 390 px, a direct load each, 10 of 10):** `/services/{id}/shell`, `/services/{id}/shell/v9dqj` (its own instance's suffix), `/services/{id}/shell/zzzzz` (a suffix no instance has), `/web/{id}/shell/v9dqj` and `/services/{id}/shell?instance={instance id}`.
     - Each showed the "Shell access isn't available" card: "SSH needs a paid compute plan. Free services don't include shell access.", with "Change compute plan" linking to the service's Compute page.
     - The tab heading "Shell" stayed, and the service header stayed hidden.
     - No toast appeared, and no live region said anything. There was no picker and no terminal, and the page sent no instance-list read and asked for no shell ticket.
     - `/web/…` and `?instance=` landed on `/services/{id}/shell/v9dqj`. The other URLs kept their paths. The window never scrolled sideways.
   - **The server agrees:** the service's `sshAddress` is empty, and a ticket for it (`createShellSession`) was refused with "shell access needs a paid compute plan; Free services have no SSH or shell".
   - **Frames, 64 runs, all accepted.** Eight languages at 1440 and 390 px. Each sample was taken on a visible page, with its read confirmed held before and after. The boxes compared were the tab heading, the description, the card, its header, its button and the whole column.
     - **On `/services/{id}/shell`, three ways in (48 runs):** a direct load with every read the browser sends held; a real hover over the sidebar's Shell link from Logs, with the hover's `Server` read held, then a click; and an in-app navigation from the Services page with the service's `Server` read held (the router's `navigate`, as the local sweep did).
     - **On `/services/{id}/shell/v9dqj`, the held navigation (16 runs).**
     - **The frame against the finished page:** 0 px in all 64 runs. A direct load is drawn on the server with the card, and the click after a hover mounts the page from the cache, so neither shows a loading frame. What those runs sampled is the page itself, before the held reads returned. Only the held navigation shows the route's frame: the card's skeleton, which knows from the Services list's cache that the service is Free.
     - **Movement after the sample:** none in 62 of the 64 runs, counting the shifts marked `hadRecentInput` too (there were none). The other two moved the top bar, not the Shell page, both on a direct load: 0.0017 in Chinese at 390 px (an element 47.5 px tall at the very top of the window) and 0.0001 in Spanish at 1440 px (the top bar's buttons).
     - The service header stayed hidden, and the window never scrolled sideways, in all 64.
3. **Step 3 holds:** GraphQL `serviceInstances` answered one instance, `srv-dc8helkucr9c739l3s70-v9dqj`, with `status: running`, `acceptsShell: true` and its `deployId`. `GET /v1/services/{id}/instances` answered `[{id, createdAt}]` and nothing else.

**Rejected runs.** No request was refused: no `429` and no `AUTH_OVERLOADED`. The only errors were the expected ones: the refused ticket, and `NOT_FOUND` after the delete. Nine frame runs were thrown out for faults in the sweep script itself and redone: it called two helpers its sandbox lacks, and one measure read the outgoing page's hidden copy. Between the Spanish and the Portuguese runs, the browser tab was replaced for a reason not found. No run was in flight then, and the sweep went on in a new tab with the same session.

**Not checked:**

- Anything a Shell does on a paid service. That is the part that needs the user's decision.
- The frames of `/web/…` and `?instance=`, which redirect to the path whose frame was measured, and a direct load or a hover on `/shell/{suffix}` (the sidebar links to the bare path).
- The URL checks in any language but English. The other seven were checked for the frames only.
- Shifts before the sample, while the starting page loaded and, at 390 px, while the sidebar sheet opened and closed. Their sources were not recorded.
- A suspended service.

**Cleanup:** the fixture was deleted by its recorded id after a name check. Then REST `GET /v1/services/{id}` answered 404, GraphQL `server` answered `NOT_FOUND`, and the workspace no longer listed it. The QA session was logged out (`qa-login.sh --logout`), and Kratos `whoami` and bex-api then answered 401. The browser's language was set back to English.

### Paid part (2026-12-15, pin `8332ebf9be91`)

**Where:** production, as the QA user (an Admin) in `bex-canary`, in headless Chromium 160 driven by a Playwright script, 2026-12-15 07:30–09:23Z. Production serves m691 together with w1/m692's reconnecting Shell.

**One pin.** Production's newest pin was `8332ebf9be91` (`24477b2f38`) before the walk and after it. bex-api and the SSH gateway ran its `bex-operator@sha256:82f2faa1…` image, and the dashboard its `bex-dashboard@sha256:5db92efd…`, read from the cluster.

**Fixtures**, created with GraphQL `createService` at 07:31:36Z: three Starter web services from `docker.io/library/nginx:alpine` on port 80 in Oregon, whose busybox `ash` is the Shell's `/bin/sh`.

- **A:** `qa-20261215-m691-a` (disposable, `srv-dcgepm2ra4rs73999j1g`), two instances.
- **B:** `qa-20261215-m691-b` (disposable, `srv-dcgepmara4rs73999j3g`), one instance.
- **C:** `qa-20261215-m691-c` (disposable, `srv-dcgepmara4rs73999j5g`), one instance whose health check, `/qa-never-healthy`, nginx answers 404, so its first release never went live.
- **A2:** `qa-20261215-m691-a2` (disposable, `srv-dcgfr4giqnes73dt4f30`), two instances, created at 08:42:58Z once the first three were gone, for the restart at 390 px in the seven languages other than English and for Logs' and Metrics' links in all eight.
- An SSH key made for the run, `qa-20261215-m691`, added with GraphQL `createSSHKey`.
- **Cost:** Starter instances at $4.90 a month each at list price: four for 69 minutes (07:31:36 to 08:40:02Z) and two for A2's 38 minutes (08:42:58 to 09:21:18Z), about 4 cents in all, inside the user's $1, and no fixture lived two hours. No plan or payment method changed.

**How each shell was read.** The terminal draws with WebGL, so the script read the gateway's frames: it clicked into the terminal, pressed Enter, typed `hostname` at the second prompt and took the line that came back. On production a pod's hostname is its instance id (`renderenv.PublicInstanceID`, stamped by the operator's webhook). Nothing but Enter and `hostname` was typed in a shell.

**Steps 1 to 4, in eight languages at 1440 and 390 px: 16 runs, all 620 checks passed.** Each run read A's and B's instances from GraphQL `serviceInstances` first and compared everything with that list.

1. **DoD 1 holds.** A's bare `/services/{A}/shell` moved to `/shell/{first suffix}` and its shell printed the first listed instance's id. A's URL for the second stayed put, and its shell printed the second's id. The picker offered the two suffixes and nothing else.
2. **DoD 2 holds.** Picking the first instance replaced the URL with its suffix, left `history.length` unchanged, and opened a new shell that printed its id; the `ssh` command followed the pick. B's URL stayed `/services/{B}/shell`, its picker was disabled and named B's instance, and hovering it showed Render's tooltip in each language ("This service only has one instance. If it scales up, you can SSH into different instances."). C had no picker and opened no socket. Its page said why in each language: "Run commands inside your service without setting up SSH. Redeploy your service to enable SSH access." over the refusal's "The service has no running instance yet." C's frames are under step 6.
3. **DoD 3 holds.** `/web/{A}/shell/{suffix}`, `/services/{A}/shell/{whole instance id}`, `/services/{A}/shell?instance={instance id}`, and the 20-character forms `/shell/{A}-{20 characters}` and `/shell/{20 characters}` each opened the second instance with no toast and landed on `/services/{A}/shell/{suffix}`. The 20-character id was computed from the pod's name, as w4/m736 derives it, and began with the listed suffix.
   - **Logs' and Metrics' SSH into instance (eight languages at 1440 and 390 px, on A2; English also on A):** for each of the two instances, a Logs row's menu and the Memory chart's instance card (opened with the arrow keys and Enter) opened a new tab on `/services/{id}/shell/{that suffix}`, with no toast, whose shell printed that instance's id. Logs needed traffic first: requests to the service's `onbex.co` URL just before each run gave both instances a fresh row.
   - **Events' SSH into instance** was not checked: it is offered only on a `server_failed` row whose instance still runs, and no fixture had one.
4. **DoD 4 holds.**
   - A's URL with B's suffix opened A's first instance, moved the URL to its suffix, and showed one toast, Render's two lines in each language: "{B's suffix} is not available. Now connected to {A's first}."
   - GraphQL `createShellSession` for A naming B's instance was refused: "bad request: instance does not belong to this service".
   - **Restart (sixteen times, every language at 1440 and 390 px; at 390 px in the seven languages other than English on A2):** with the Shell open on the second instance, GraphQL `restartServer`. About 58 seconds later the rolling restart stopped that instance. The Shell showed "{second} is not available. Now connected to {first}." and asked for a ticket there. Within a second the restart stopped the first instance too, and a second toast, "{first} is not available. Now connected to {new}.", moved the Shell to a new instance. In each run the Shell ended on a listed instance whose shell printed its id, the URL named it, and the last ticket requested named it. The first run, English at 1440 px, recorded only the first toast and no tickets; its Shell also ended on a new, listed instance named by the URL.
5. **DoD 5 holds.** The page's Copy button put `ssh srv-dcgepm2ra4rs73999j1g-kl3tr@ssh.bex.co` on the clipboard for A's second instance. Run with the run's key (OpenSSH 10, `ssh … hostname`), it printed `srv-dcgepm2ra4rs73999j1g-kl3tr`. B's copied command, `ssh srv-dcgepmara4rs73999j3g@ssh.bex.co`, named the service alone and printed B's only instance id. A's other instance id, run three times, printed itself each time.

**Step 6, the frames: 144 runs, 143 accepted.** Eight languages at 1440 and 390 px, for A, B and C, three ways in, in a browser whose selected workspace was `bex-canary`:

- a direct load with every read the browser sends held. The server draws the page, so this samples the page before its reads return;
- a real hover over the sidebar's Shell link from the service's Logs page, at 390 px after opening the sidebar sheet, with the reads of the hover and the click held (`ServerActions`, `ServiceInstances`), then a click;
- an in-app navigation from `bex-canary`'s Services page, which listed the fixture, with the service's `Server` read held, and the `Projects` and `Services` reads batched with it: the route's frame.

Each sample was taken on a visible page, with its read confirmed held before and after. Then the reads were released and the finished page was measured: the picker, the `ssh` command and the terminal for A and B, the refusal with its reason for C. The boxes compared were the tab heading, its description, "Web Shell" and its header, the `ssh` line, the Shell's box, the picker's row, the picker, Maximize, the divider, the terminal's box and C's refusal.

- **The frame against the finished page:** 0 px for every box in all 143 accepted runs, and no box was in one and not the other. C's frames draw the refused Shell as its page does, with no picker bar and no Maximize, so its page does not move from its frame ([w1/201](../../done/201.md)).
- **Movement after the sample:** none in 119 runs. The other 24 were every held navigation at 1440 px, and each moved only the top bar's breadcrumb menu sideways when the project's name arrived, with scores up to 0.0002. No shift in any run was marked `hadRecentInput`, so none was left out of these totals.
- The window never scrolled sideways.
- **From another workspace's page,** before the sweep: navigating to C from the overview of a workspace whose list has no row for C, the frame cannot know that C has no live release. It draws the full Shell, with the picker's bar and a disabled Maximize, where the page then draws the refused one. Every box stayed where it was. That is the frame's rule for a service it does not know yet (`ServiceShellSkeleton`: "Unknown access draws the terminal").

**Rejected runs.** None of these count.

- **An overloaded session check:** a first attempt ran two sweeps side by side. bex-api began answering `429 AUTH_OVERLOADED` ("authentication upstream overloaded; retry shortly"), its limit on uncached session checks for one credential, and some runs started before A's restart had finished. Both sweeps were stopped, and everything above was run again one run at a time. After that no request was shed (the script counted none).
- **The first Spanish run at 1440 px** failed one check, the script's own: both restart toasts arrived within one poll, and the script read the newest first as the first. The toast for the instance on screen was there. The check was corrected and the run repeated, with its own restart.
- **The Logs check's first passes** opened the menu of the wrong row: at 390 px a row stayed focused from the instance before. Each instance now loads the page afresh.
- **The Japanese hover on A at 1440 px:** its reads had already returned when it sampled, so it sampled the page, not a frame. Its boxes matched the page too.
- **One English hover on B at 390 px** timed out loading the Logs page (`net::ERR_TIMED_OUT`). It was run again after the sweep, held, at 0 px.
- **The first link runs on A2** found no row menu: the script never filled in the menu's localized label. At 390 px the current instances' rows had also left the list's rendered window after seven restarts, so the script now sends ten requests before each run. One English run at 1440 px then timed out waiting for the Metrics card's link to open a tab, and was run again.
- **The frame script's first trials** measured the outgoing page's hidden copy, and later started from the overview of another workspace (above). Both were fixed before the sweep.

**Not checked:**

- Events' SSH into instance (above).
- What a stopped instance's toast looks like when it was the last in the list: a rolling restart always lists another.

**Cleanup:** at 08:40Z, each fixture was deleted by its recorded id after a name check (GraphQL `deleteService`), and the run's key with `deleteSSHKey`. Then REST `GET /v1/services/{id}` answered 404 and GraphQL `server` answered `NOT_FOUND` for each, the workspace listed none of them, and the account had no key of that name. By 08:42Z the cluster had no pod of theirs. A2 was deleted the same way at 09:21Z, and then answered 404 and `NOT_FOUND` too; its pods were gone by 09:23Z. Each of the run's two QA sessions was logged out (`qa-login.sh --logout`), and bex-api and Kratos `whoami` then answered 401.

## Unblock (2026-12-03, pin `97dadfd94331`): the pin gate only

- **Affected:** w1/m691 t006 (the free part of [§ Production walk](#production-walk-t006)) and t010.
- **Source:** verified evidence for the pin. The user has not chosen A or B for the paid part, and nothing here assumes a choice.
  - **The pin carries m691.** Production's newest pin, `chore(deploy): pin platform images to 97dadfd94331` (`03e7b9f5e1`, 2026-12-03 06:16:53Z), carries `0a10ed6847` (`git merge-base --is-ancestor 0a10ed6847 97dadfd94331` exits 0). It does not carry w1/m692's `fb1d118078`, so production serves m691 without m692's reconnecting Shell.
  - **Its `deploy.yml` run (47045369123) deployed it.** The `deploy` job ran and succeeded. It rolled bex-api onto the pushed image (done 06:20:55Z), then the dashboard (done 06:21:13Z). The three runs after it, for `c28b0c2c32`, `fb1d118078` and `6799cf3644`, skipped their `build` and `deploy` jobs.
  - **Production serves this pin's dashboard.** The live sign-in page loads 11 script and style files. All 11 are in the pinned image (`bex-dashboard@sha256:cf447be7…`, read from its amd64 layer), and 8 of them are not in the previous pin's image (`sha256:50944d70…`). bex-api has no endpoint that names its build, so its version rests on the rollout above.
- **Next:** the free part of § Production walk as the QA user in `bex-canary`, on a disposable Free web service, with every result tied to one pin. No paid service, no plan or billing change, no payment details. Then park again with the user's A-or-B decision as the only gate, if the free part holds.
- **Outcome (2026-12-03):** the free part held ([Free part](#free-part-2026-12-03-pin-97dadfd94331)), and it found no defect of m691's own, so nothing waits for a deploy. The milestone stays parked on the user's choice between A and B for the paid part. DoD 6 and t006 are unchanged, and t010 has not run.

## Unblock (2026-12-14, `/pm`): the user's paid-walk decision

- **Affected:** t006 (its paid part), then t010.
- **Source:** explicit user decision, 2026-12-14, answering `/pm-brainstorm one aspect of render parity` item 1 ("同意，上限 $1"): a worker may create disposable paid resources for a production walk only in `bex-canary`, at most $1 in all at list price per walk (a cron job's minimum month charge included), deleted within 2 hours and each checked gone (`404`), with no workspace plan or payment-method change. [w4/850](../../../w4/done/850.md) writes the rule into `.claude/skills/loopx/worker.md`.
- **Chosen:** option A of § Production walk: three disposable Starter web services in `bex-canary` (four instances, at most two hours, at most 6 cents), the paid part of the walk, then deletion.
- **Remaining gates:** none that needs a person; production already carries `0a10ed6847`.
- **Next:** the worker runs the walk as written, records each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total under the public-board rules, and closes the milestone when its definition of done holds.

## Parked (2026-12-15): no QA sign-in in this checkout

- **Affected:** t006 (its paid part), then t010.
- **Checked first:** production's newest pin, `8332ebf9be91` (`24477b2f38`, 2026-12-15 03:11Z), carries `0a10ed6847` and also w1/m692's `fb1d118078` (`git merge-base --is-ancestor`), so the walk will meet m692's reconnecting Shell as well. The user's decision above still covers the fixtures.
- **What stopped it:** `bash scripts/qa-login.sh` exits 2 in the checkout `/loopx w1` dispatched this from: it holds neither `.env` nor `muse.env`, and the environment has no `QA_EMAIL`/`QA_PASSWORD`. The worker rule makes that a gate for a person, and every step of § Production walk is signed in as the QA user. No fixture was created, nothing was spent, and no session was opened.
- **Gate (the user's, `/unblock w1`):** the QA user's `QA_EMAIL`/`QA_PASSWORD` in that checkout's `.env` or `muse.env`, or `/loopx w1` run from a clone that has them. Then the walk as written, then t010.
- **For the walker, found while preparing (2026-12-15):**
  - **The fixtures need an image with `/bin/sh`.** The Shell runs `/bin/sh` in the pod (`lego/backend/internal/sshgateway/webshell/websocket.go:595`). The free part's `traefik/whoami` is built `FROM scratch`, so its Shell would end with "this image has no /bin/sh". An Alpine image serving HTTP, such as `nginx:alpine` on port 80, has busybox `ash`. A health-check path it answers 404 gives C its never-passing check.
  - **Register the run's SSH key before opening any Shell.** The header draws the `ssh` command only for a caller with a key (`RequiresSshKey`, `dashboard/src/features/services/components/service-shell-page.tsx:336`). GraphQL `createSSHKey` and `deleteSSHKey` add and remove it.
  - **Read `hostname` from the WebSocket, not the page.** The terminal draws with WebGL (`dashboard/src/common/components/shell-terminal.tsx:136`), so its text is not in the DOM. The frames the gateway sends carry the output.
  - **Events' SSH into instance** is offered only on a `server_failed` row whose instance is still running (`dashboard/src/features/events/lib/instance-debug-links.ts:80`). A fixture made on the day of the walk has no event from before w4/m736. The 20-character form can still be checked through the Shell URL, computed from the pod's name as w4/m736 derives it. DoD 3 names Logs and Metrics only.

## Unblock (2026-12-15, `/pm`): the QA user's sign-in

- **Affected:** t006 (its paid part), then t010.
- **Source:** verified evidence. The QA user's `QA_EMAIL` and `QA_PASSWORD` are kept in a 0600 file outside the repository, and `/loopx w1` now passes them to `scripts/qa-login.sh` as environment variables, which the script reads first. Run so at 07:30Z, it exited 0 and printed only its `ok` and `logout` lines. `scripts/ops/fetch-app-kubeconfig.sh` took `HCLOUD_TOKEN` the same way.
- **Pin:** production's newest pin is still `8332ebf9be91` (`24477b2f38`). It carries `0a10ed6847` and `fb1d118078`, and bex-api, the SSH gateway and the dashboard run its images (`bex-operator@sha256:82f2faa1…`, `bex-dashboard@sha256:5db92efd…`).
- **Remaining gates:** none. The user's decision of 2026-12-14 ([§ Unblock](#unblock-2026-12-14-pm-the-users-paid-walk-decision)) still covers the fixtures.
- **Next:** the paid part of [§ Production walk](#production-walk-t006) as written, with the preparation notes above, then t010.
- **Outcome (2026-12-15):** the paid part held ([§ Paid part](#paid-part-2026-12-15-pin-8332ebf9be91)), and t010 closed the milestone.
