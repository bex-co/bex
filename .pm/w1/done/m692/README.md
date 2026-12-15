# w1 · m692 — A service's Shell reconnects by itself when its connection drops or a deploy ends its instance, as Render's does

**Worker:** worker1 **Goal:** a service's Web Shell recovers by itself from a dropped connection or a stopped instance. Each try opens a fresh, re-authorized session. It ends only for the reasons Render's ends, with Render's status bar under the terminal. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's reconnect rule and status bar in `docs/render-artifacts/shell-page.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | A reconnect policy in `ShellTerminal`, on for the service Shell only — **DONE** | 2h | t001 |
| [t003](done/t003.md) | What ends a session and what retries it — **DONE** | 1h | t002, w1/m691/t004 |
| [t004](done/t004.md) | Render's status bar: "Reconnecting…", the end lines and "Start a new shell" — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Amend ADR035 § Fail-closed behavior and the ADR018 SSH row — **DONE** | 20m | t003 |
| [t006](done/t006.md) | Walk a deploy, a gateway restart and a hidden tab on dev-1, then production — **DONE** | 1h | t003, t004 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 6h50m**. Starts after [w1/m691](../m691/README.md): a reconnect to an instance that has gone follows m691's not-available rule.

## Definition of done

1. An open Shell whose instance a deploy replaces reconnects to a running instance by itself, without a click, and shows m691's toast. As w1/m691's DoD 4 says, there is no toast when the instance that stopped was the last one the page listed, which during a rollout depends on when the list was last read (corrected 2026-12-02).
2. A dropped connection (for example, the gateway pod restarting) reconnects by itself. The retries follow Render's rule: up to 5 tries, at min(1 s × 2ⁿ, 30 s), with typing resetting the count. A tab hidden at the drop reconnects when it is shown again.
3. The session ends for good, in Render's words (the access, suspension and plan or type ends in bex's own, which [w1/203](../203.md) asks the user to keep or match; 2026-12-02), after:
   - an exit (`exit`, `exit 3`, but not 137 or 143);
   - a revoked access;
   - a suspension;
   - a plan or type that no longer allows a shell;
   - the fifth failed try.
4. Every try mints a new ticket, so authorization is checked again. The old stream still ends at its pod, as ADR035 says, and ADR035 and ADR018 say so.
5. The agent session's Terminal behaves as before.
6. Walked on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w1` (2026-11-26), item 2, verified before filing.
  - Render's public dashboard bundle was read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`). Find the code by the strings quoted here.
  - `ServiceShellStarter`'s socket `onclose` ends the session only when output was seen, the container is not gone, and the exit was clean: close code 1000 with no exit code, or an exit code other than 137 and 143. Every other close reconnects.
  - The retry: up to 5 tries (`lt=5`), at `Math.min(1e3*2**n, 3e4)` ms. Typing resets the count. A hidden tab (`document.visibilityState`) waits until it is shown. Each try calls the `startShell` mutation again.
  - "Container gone" means Render's patterns `cannot exec in a (deleted|stopped) state`, `cannot exec in a stopped container`, `task … not found`, `no running task found` and `container not created: not found`. These reconnect.
  - `index` holds the status bar: a spinner with "Reconnecting…", and the end lines "The shell disconnected." (after the last try), "The shell couldn't start.", "The shell exited." and "The shell exited with code {n}.", each beside a "Start a new shell" button.
  - No flag gates it.
- **bex today (checked 2026-11-26):**
  - `dashboard/src/common/components/shell-terminal.tsx` turns any close into "Session closed" (`:206-209`), and ends on any error frame (`:249-256`). Only the Reconnect button (`:279`) recovers.
  - The gateway ends a stream whose pod stopped (a deploy's old instance) as `instance_gone`, "the instance this session ran on stopped" (`lego/backend/internal/sshgateway/webshell/websocket.go:450-457`).
  - With auto-deploy, every push leaves each open Shell dead once its old instance stops.
  - `ShellTerminal` is shared with the agent session's Terminal (`dashboard/src/features/agent-sessions/components/session-terminal-sheet.tsx`), whose reference product is Devin, so the policy stays on the service Shell only.
- **Not a duplicate of:**
  - w4/m352, which keeps a session alive through a deploy until its old instance stops, and names the end.
  - w4/m352's end reasons, which this milestone keeps for the cases Render ends.
  - w1/m658, whose sandbox Shell is unbuilt and behind Render's `sandbox_shell` flag.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** deploys and gateway releases no longer end anyone's Shell. A user sees "Reconnecting…" and keeps working.
- **Why now:** every deploy of a service with an open Shell hits this today. It needs m691's always-named instance for the not-available hand-off.
- **Render parity task:** included (t007). The dashboard Shell changes, the gateway's end reasons are read differently, and ADR035 is amended. REST, GraphQL and MCP do not change.

## What changed from the plan (2026-12-02)

Render's bundle was read again on 2026-12-02. Its entry chunk is now `index-cUtRrPdm.js`, and the reconnect code is the one this milestone was filed from. No flag gates it, so it was built. The rule and every string are in [shell-page.md § Reconnecting](../../../../docs/render-artifacts/shell-page.md#reconnecting-w1m692).

- **t002:** the agent session's Terminal keeps its own component, `ShellTerminal`, unchanged. The service Shell uses a new `ReconnectingShellTerminal` beside it, which shares its xterm.js setup, its socket and its frame parsing. The rule itself is `common/lib/shell-reconnect.ts`. As on Render, one terminal and its scrollback stay across tries and restarts, and before a new session it leaves a full-screen program's screen, stops mouse reporting and soft-resets.
- **t003:** how each end reads is in shell-page.md's table. Two points the plan left open, decided by Render's rule: an error frame with no reason, or one the dashboard does not know, tries again (Render retries every close that is not a clean exit), and a refused ticket mint is never tried again (Render's `startShell` failure is not). So a caller whose access ended stops at the first try the mint refuses, or after the fifth. The gateway's own sentence for a reasonless error, such as "session limit reached; close another shell and try again", is therefore no longer shown: after five tries the bar says "The shell disconnected." [w1/174](../174.md) plans reasons for the start failures.
- **t004:** the status row above the terminal and the line under it moved into one bar under the terminal, inside the terminal's box. The bar is always there: it also says "Connecting to a running instance…" and "Connected", which bex showed above the terminal before, where Render shows its bar only while it reconnects or after an end. "Connected" now shows once the shell writes, as Render's bar clears then. The box has a fixed height (430 px, what the row, its gap and the terminal took before), and the page's waits, its refusal and its loading frame draw the same box, so a status that comes, goes or wraps never moves the page. That also removes, for the service Shell, the movement [w1/200](../200.md) measured when a shell cannot open, ends, or connects in German. A mint that gives no reason of its own now says Render's "The shell couldn't start." in all eight languages, and seven copy keys that nothing shows any more were removed. As on Render, a key typed after the shell exited or gave up starts a new shell; one typed after bex's named ends (access, suspension, plan or type) does not. On a phone (below 640 px) the button shows only its icon: with its label, a Russian end line at 390 px was left a column about 15 rows tall that took most of the terminal.
- **t005:** ADR035 § Fail-closed behavior and the ADR018 SSH row say the stream still never moves, and that the browser opens a new, re-authorized session, on Render's rule. `docs/` said nowhere that a deploy ends an open Web Shell; the SSH card's line about restarts and deploys is about native SSH, which still ends there, as Render's does.
- **t006:** walked on a `dev-9` stack, not `dev-1`, which this run may not use. Its production walk ran in two parts: the free part on 2026-12-03, and the paid part on 2026-12-15 on one disposable Starter service, under the user's paid-walk rule (§ Production walk).
- **t007:** REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`, the gateway, native SSH and `render ssh` are unchanged. Two notes were filed: keys typed while a session connects are dropped, where Render's terminal sends them once the shell writes ([w1/202](../202.md)); and six ways the status bar differs from Render's, for the user to keep or match ([w1/203](../203.md)).
- **t009:** component tests under fake timers and a fake socket cover the schedule and its cap, the count reset, the hidden tab, each end or retry (137 and 143 included), a new ticket per try, the bar's lines in English and Chinese, a refused ticket after a drop, "Start a new shell", a key that restarts and the reset sequence, and the agent session's Terminal not reconnecting. Breaking the code each covers, eight ways, failed the suite each time. A gateway test and a mint test show that a try after a revocation is refused: the old ticket is spent, a new one is refused at connect with no exec and no session row, and the mint refuses a new ticket. The dashboard's poll-cadence invariant now lists the 30 s cap on the wait between tries, which five tries never reach.

## Local walk (t006, 2026-12-02)

**Where:** a `dev-9` stack on the local mock cluster, torn down afterwards. These are not production results. The code was `32130013ca` plus this change; it shipped rebased onto a main 137 commits later (`c28b0c2c32`), none of which changed a Shell file (they changed other keys in the services' locales and another row of the same ADR018 file). The functional walk ran before two last changes to the status bar's look (its desktop minimum height, by 1 px, and the button showing only its icon on a phone); the layout sweeps ran on the final source, whose fingerprint matched before and after them, and the dev server did not reload during them.

**Real:** bex-api, the operator, Kratos, an OpenFGA of its own loaded with the platform's authorization model, the `ssh-gateway` binary built from the tree, the pods, the browser and the gateway's database rows.

**Different from production:** the gateway ran on this machine, on loopback only, and was started and stopped by the walk itself. It re-checked each open shell every 5 seconds, its drain bound was 4 seconds instead of an hour, and it used the database owner's role. dev-9's request and auth-failure limits were raised for the run, and went away with the stack. There was no TLS edge and no billing. The three services were made for this run (disposable): two Starter instances, one, and one whose health check never passes; Starter costs nothing locally.

**The functional walk (English, 1440 px; all 17 checks passed in one run):**

- **DoD 1, a deploy:** with the Shell open on the first of two instances and a `date` loop running, a deploy of the service replaced both. 24 s later, without a click, the toast said "{old} is not available. Now connected to {new}.", the bar went "Connecting to a running instance…", then "Connected", and `hostname` named a running instance of the new release. One ticket was minted; here the page's own list re-read found the old instance gone before the gateway did. With one instance, the gateway ended the session with `instance_gone` 15 s after the deploy, and the Shell moved to the new pod with no toast, as on Render: the box waited empty for the new list, then connected, with one ticket. Two separate probes of the two-instance deploy, one with the `date` loop, also moved with the toast after 24 s and one ticket each.
- **DoD 2, the gateway:** a SIGTERM, with the 4-second drain bound ending the shell with `timeout`, and a SIGKILL, each showed "Reconnecting…" and then "Connected" once a new gateway listened, with no click, after one try each. With the gateway left down, the page tried five times, 1, 2, 4, 8 and 16 s apart (measured gaps after the first: 2.0, 4.0, 8.0 and 16.1 s), then said "The shell disconnected." with "Start a new shell", and made no further try in the next 20 s. "Start a new shell" then opened a session, with one terminal on the page; the component tests show it is the same terminal.
- **A hidden tab (simulated):** headless Chromium kept the page visible behind another tab, so the page was told it was hidden (`document.visibilityState`). Across a dropped connection it made no try in 15 s while hidden, and one once it was shown. Not checked with a really hidden tab.
- **DoD 3, the ends:** `exit` showed "The shell exited." and made no try; "Start a new shell" opened a new session, with one terminal on the page (the component tests show it is the same one). `exit 3` showed "The shell exited with code 3." and made no try; a key typed into the terminal then started a new shell. Suspending the service ended the session with "The service was suspended, which ended this session. Resume it to open a new one." and no try. A revoked access was not walked in a browser (it needs a second member); the component, gateway and mint tests cover it.
- **DoD 4:** the walk minted 15 tickets, one for each session it opened and each try, all different, on 15 sockets. Each try is a session of its own on the gateway. That a try after a revocation is refused is shown by the gateway and mint tests (t009 above), not in a browser.
- **Audit rows:** the walk opened 10 sessions on the gateway, and each has a start row (`ssh_sessions` and StartShellEvent alike). 7 have an end row. The other 3 are the sessions that were live when the walk killed the gateway with SIGKILL, which leaves a process no time to write its rows; a SIGTERM ended its session with its row. No session named another service's instance.
- The window never scrolled sideways.

**Layout: the states this milestone adds (16 runs, all accepted).** Eight languages at 1440 and 390 px, each on a direct load of the two-instance service's Shell. Each run sampled the page while connecting (the first ticket held), connected, reconnecting (the page's own socket closed, the next ticket held), connected again, exited (`exit 3`) and gave up (every socket refused until the fifth try). Each held sample was taken with its ticket confirmed held before and after. The page did not move: in all 96 samples the heading, both cards, the picker and the terminal's box were where they were when connected, to 0 px. Nor did anything inside the box: the bar was 49 px on a desktop and 61 px on a phone in every state and language, and the terminal 363 px and 351 px. Each give-up was the first try and five more. The window never scrolled sideways. The layout-shift score was at most 0.0001 at 1440 px; at 390 px it was 0.0012 to 0.0018 (0.0025 counting shifts marked as following input), in runs where nothing in the box changed size. A probe that asked the browser what moved (English and Chinese at 390 px) found one shift as the page loads, of an element 48 px tall at the very top of the window, where the top bar is, as w1/m691's probe did, and no shift at all across a reconnect.

**Layout: the loading frame against the page (144 runs, all accepted).** Eight languages, 1440 and 390 px, the services with one, several and no instances, and three ways in: a direct load, a real hover and click from Logs, and an in-app navigation with the service's own read held. The direct loads and the hovers held the instance list. Each sample was taken on a visible page, with its read confirmed held before and after. The user had an SSH public key registered, as in w1/m691's sweep: without one, the SSH card shows the add-key prompt and is 30 px (1440) or 34 px (390) shorter than its frame, which previews the `ssh` command; [w1/198](../198.md) redraws that card and its frame. The boxes compared were the tab's heading, both cards, the picker, the terminal's box and its status bar (not with none, where the page refuses the shell in the box, with no bar). With one or several instances, the frame and the finished page matched to 0 px in all 96 runs, the terminal's box and its bar included. After the sample nothing moved at 1440 px; at 390 px 21 of the 48 runs moved, with layout-shift scores of at most 0.0015, the same counting shifts marked as following input (the top bar, as above). With none, the page is smaller than its frame, as [w1/201](../201.md) recorded after w1/m691, and by the same amounts: the Web Shell card is 32 px shorter at 1440 px and 32 to 52 px at 390, and the SSH card 130 px shorter at 1440 and 142 to 182 px at 390, with scores up to 0.0103 at 1440 and 0.0322 at 390 (0.0409 counting input-marked shifts); in one of those runs the heading also sat 2 px lower. The window never scrolled sideways in any run.

**Rejected runs:** three walks before the reported one did not count. The first sent a body with its suspend request, which bex-api refuses (400), and the second could not read the tickets from the dashboard's batched answers; every other check passed in both. The third waited for the toast alone after the deploy, and none came in 5 minutes. Its rows show the gateway ending the session as the old instance stopped, then 4 more sessions that ended as `failed`, with no refusal at the gateway. The dev server's log explains 3 of them: while the walk waited, my own test runs rewrote the dashboard's generated route tree, and the dev server reloaded the page three times, each time opening a new terminal. The page was not recorded, so the missing toast is not proven; the likely cause is w1/m691's rule that announces nothing when the instance that stopped was the last the page listed, since the page re-reads its list every 25 s. The reported walk and two probes waited for the Shell to come back on the new release instead, and recorded the toast. Earlier layout passes were not counted either: a first states sweep stopped on a fault in its script; a second lost two runs to the same kind of reload (Portuguese at 390 px, Russian at 1440 px), and also showed a Russian end line at 390 px taking 317 px of the box beside a wide button, which led to the button's phone layout; and a frames sweep was stopped for that change. Both sweeps were then run again in full on the final source, and no reload happened during them. A last probe of three deploys in a row did not count either: dev-9 accepted each deploy, but no new pod started within 6 minutes of any of them, so the Shell, still connected, had nothing to move to; by the next day the stack's bex-api could no longer reach its database. It was not run again.

**Cleanup:** the three services were deleted by recorded id after a name check, and each id then answered 404; dev-9 had lost its database connection by then, so its connections were restarted once, only for that. The `dev-9` stack, its workspace's namespaces, its OpenFGA container, the gateway and the dashboard server are gone.

**Not checked:**

- Anything on production, or through the production TLS edge.
- A really hidden tab; a revoked access in a browser (tests only); a protected environment in a browser.
- The functional walk at 390 px and in other languages, except what the layout sweep of the states exercises.
- The functional walk on the final source: it ran before the bar's last two layout changes, which the sweeps measured.
- A Shell opened from Logs', Metrics' or Events' SSH into instance link, through a reconnect.

## Production walk (t006)

Production served `97dadfd94331` on 2026-12-03, which carries w1/m691's `0a10ed6847` but not this change. A Shell opens only on a paid service, and a worker may not spend money, so the walk has a free part and a part that needs the user's permission. Run both as the QA user in `bex-canary`, at 1440 and 390 px. Create disposable services only, record each id, check that id before every connection, and delete the services at the end. Record the pin before and after, and tie every result to one pin. Type nothing but `echo`, `hostname`, `exit` and `exit 3` in a shell, and the `date` loop below.

**Free, once production carries the commit (run on 2026-12-03 at pin `6b838aba67fc`, and both steps held: [Free part](#free-part-2026-12-03-pin-6b838aba67fc)):**

1. Confirm the pin carries the commit the gate names in `.pm/w1/README.md` (which carries w1/m691's `0a10ed6847`), and that the deploy run that put it there ran its `deploy` job and finished.
2. Create a disposable Free web service. Its `/services/{id}/shell` shows the "Shell access isn't available" card, and the loading frame matches it in all eight languages. Nothing of the reconnecting Shell is reachable on Free. (Since w1/m693, on the same pin, a Free service's Shell opens Render's upgrade dialog over a sample terminal instead of that card, so the walk matched the frame against that page; 2026-12-03.)

**With the user's permission (about 1.3 cents):** allow a worker to create, for at most one hour, one disposable Starter web service in `bex-canary` with two instances. That is two Starter instances at $4.90 a month each, billed by the second, so about 1.3 cents for the hour. It changes no plan and adds no payment details.

1. **DoD 1:** open its Shell, run `while true; do date -u +%T; sleep 5; done`, and deploy it. Without a click, the Shell opens on a running instance of the new release, whose `hostname` names it, and shows "{suffix} is not available. Now connected to {suffix}." unless the instance that stopped was the last one the page listed. Record which, and how many tickets the move took.
2. **DoD 2:** production's gateway rolls on every deploy (`kubectl rollout restart deploy/bex-ssh-gateway`), and its old pods drain for up to an hour, so a gateway release does not drop an open shell at once. Leave a Shell open across one platform deploy if one happens within the hour, and record whether it stayed or reconnected; otherwise record that none happened. The gateway restart itself was walked on dev-9 only.
3. **DoD 3:** `exit` shows "The shell exited."; "Start a new shell" opens a new session. `exit 3` shows "The shell exited with code 3."; a key opens a new one.
4. **DoD 4:** the workspace audit log shows a StartShellEvent and an EndShellEvent for every session the walk opened, reconnects included.
5. **Layout:** in all eight languages at 1440 and 390 px, after a real hover, with the read held and on a direct load, the loading frame matches the page; and connecting, connected, reconnecting (close the page's socket with the next mint held) and exited do not move the page. Count the layout shifts marked `hadRecentInput` too. The window never scrolls sideways.

### Free part (2026-12-03, pin `6b838aba67fc`)

**Where:** production, as the QA user (an Admin) in `bex-canary` (Scale), in headless Chromium, 2026-12-03 13:21–13:47Z. Production serves w1/m691, this milestone and w1/m693 together.

**One pin.** It was read after the deploy finished, then before and after each check, sweep, redo and the cleanup (13:19 to 13:46Z), and was `6b838aba67fc` every time, with no deploy since: the three `deploy.yml` runs after it, for `78f4e8ef5f`, `bb793b3101` and `d7085d42d0`, skipped their `build` and `deploy` jobs. Each time, the live sign-in page's 11 script and style files were byte for byte those of the pinned dashboard image ([Unblock record](#unblock-2026-12-03-pin-6b838aba67fc-the-pin-gate-only)). After the frames sweep, so were all 49 files its browser loaded, 45 of them not in the previous pin's image.

**The fixture:** `qa-20261203-m692-free` (disposable, `srv-dc8mq00a165c73emekcg`), a Free web service from `docker.io/traefik/whoami:v1.10.3` on port 80, created with GraphQL `createService` at 13:22:08Z. Its first deploy went live within 20 seconds, with one running instance, `…-qifha`.

**What w1/m693 changes.** w1/m693 (`4f85ccb539`) is on the same pin, and on a Free service it replaces the card step 2 names. The Shell no longer shows "Shell access isn't available". It shows w1/m693's "Enable Shell Access" dialog over a sample terminal, drawn in the Shell's 430 px box with no status bar, and the route's frame draws that box. So step 2 was walked as follows: the page a Free service reaches is the sample terminal under the dialog; the frame is matched against that; and nothing of the reconnecting Shell is reachable. Step 1 does not change. The dialog itself (its words, its buttons and where they lead, the sidebar badge, the Disk tab, a suspended service) is w1/m693's own walk, and was not checked here.

1. **Step 1 holds:** [Unblock record](#unblock-2026-12-03-pin-6b838aba67fc-the-pin-gate-only).
2. **Step 2 holds, with w1/m693's dialog in place of the card.**
   - **The page (English, 1440 and 390 px, a direct load each, 4 of 4):** `/services/{id}/shell` and `/services/{id}/shell/qifha` each showed the tab heading "Shell", the sample terminal ending at `srv-dc8mq00a165c73emekcg:/#` in a 430 px box, and the "Enable Shell Access" dialog over it. There was no "Shell access isn't available" card, no Web Shell card, no picker, no terminal (xterm.js) and no status bar. The service header stayed hidden, and the window never scrolled sideways.
   - **Nothing of the reconnecting Shell is reachable.** In those 4 loads and the 48 frame runs below, the page asked for no shell ticket (no `CreateShellSession`, no REST `shell-ticket`), opened no WebSocket, and read no instance list (`ServiceInstances`).
   - **The server agrees:** the service's `sshAddress` is empty. After a check of its id and name, a ticket for it was refused both ways with "conflict: shell access needs a paid compute plan; Free services have no SSH or shell": GraphQL `createShellSession` as an error, and REST `POST /v1/services/{id}/shell-ticket` as 409.
   - **Frames: 48 runs, all accepted.** Eight languages at 1440 and 390 px, on `/services/{id}/shell`, three ways in. Each sample was taken on a visible page, with its read confirmed held before and after. The boxes compared were the tab heading, its description, the terminal's box and the tab's column, each from the column's top.
     - **The three ways (16 runs each):** a direct load with the shell decision (`ServerActions`) held; a real hover over the sidebar's Shell link from Logs, until the browser had fetched the Shell route's code, then a click, with `ServerActions` held; and an in-app navigation from the Services list, once the fixture's row was drawn, with the service's `Server` read held (through the router's history). The dashboard batches its reads, so a hold also held what was sent with it.
     - **The frame against the finished page: 0 px in all 48 runs.** Only the held navigation shows the route's frame: the sample terminal's box, which knows from the Services list's cache that the service is Free. A direct load is drawn on the server, and the click after a hover mounts the page from the cache, so neither shows a frame: what those runs sampled is the page itself, the sample terminal before the dialog opened. The dialog floats over the page, so the finished page (with the dialog open) and the sample match.
     - **Movement after the sample:** none in any of the 48 runs: a layout-shift score of 0, and still 0 counting the shifts marked `hadRecentInput`. The column's top did not move either.
     - **Sizes:** the terminal's box was 430 px tall in every run (1136 px wide at 1440, 358 at 390), and the description 20 px tall at 1440 px in all eight languages; at 390 px it was 48 px (two lines) in six and 24 px (one line) in Chinese and Korean, in the frame as on the page.
     - The window and the page's scroller never scrolled sideways, in all 48.

**Not counted.** No request was refused: no `429` and no `AUTH_OVERLOADED`. The only errors were the expected ones: the two refused tickets, and the 404 and `NOT_FOUND` after the delete. One frame run did not count: Korean at 1440 px from Logs, where one of the sweep script's waits timed out after 60 s, at a step it did not record. It was run again with each wait named and bounded, and accepted. A first try of that redo had stalled in the script's own wait for no request in flight, and was stopped. Three more tries showed why: the Logs page's live log stream (`/v1/logs/subscribe`, an EventSource, open by design) can already be open at that wait, which then never ends. It was, once in three; the other two were accepted and are not among the 48. That is the script's fault, not the page's. Two English passes before the sweep did not count either. The first read a router field this build does not have, and its held navigations found no row, because the browser had not selected `bex-canary`. The second was clean, and the sweep repeated it.

**Not checked:**

- Anything a Shell does on a paid service: that is the part that needs the user's decision.
- w1/m693's dialog beyond its title (its own walk runs next), and a caller the shell decision refuses, who on a Free service reads why in the terminal's box with no dialog (the QA user is an Admin).
- The page checks in any language but English; the other seven were checked through the frames sweep only.
- Shifts before the sample, while the starting page loaded and, at 390 px, while the sidebar sheet opened and closed.
- The frames of `/services/{id}/shell/{suffix}`, which draws the same page.

**Cleanup:** the fixture was deleted by its recorded id after a check of its id, name and workspace (REST `DELETE` answered 204 at 13:46:31Z). Then REST `GET /v1/services/{id}` answered 404, GraphQL `server` answered `NOT_FOUND`, and the workspace listed no service by its name. The QA session was logged out (`qa-login.sh --logout`), and Kratos `whoami`, REST and GraphQL then answered 401 to its old cookie. The account's language was not touched: each run set its language in its own browser context only.

### Paid part (2026-12-15, pin `8332ebf9be91`)

**Where:** production, as the QA user (an Admin) in `bex-canary`, in headless Chromium driven by a Playwright script, 2026-12-15 09:34–10:11Z, one run at a time.

**Pins.** Steps 1 to 5 ran from 09:34 to 09:51Z on production pin `8332ebf9be91` (`24477b2f38`). bex-api and the SSH gateway ran its `bex-operator@sha256:82f2faa1…` image, and the dashboard its `bex-dashboard@sha256:5db92efd…`, read from the cluster at 09:28Z, and the next deploy's `deploy` job started only at 09:58:46Z. That deploy is the platform deploy in step 2. The suspension in step 3 ran after it, on `e65ee82b85b8` (`02e4a6c9e7`, `bex-operator@sha256:f2672a87…` and `bex-dashboard@sha256:cc677e70…`), where `git diff` shows no change to the Shell's components or the gateway's web-shell code since `8332ebf9be91`. Both pins carry w1/202 (`6784a93064`) and w1/203 (`32fbeaa193`), so the Shell walked is w1/203's: Render's spinner at the cursor while a session starts, and the status bar only while a try is under way or after an end. The bar no longer says "Connecting to a running instance…" or "Connected", as § Local walk saw.

**The fixture:** `qa-20261215-m692` (disposable, `srv-dcggj7qra4rs73999t6g`), a Starter web service from `docker.io/library/nginx:alpine` on port 80 in Oregon with two instances, created with GraphQL `createService` at 09:34:23Z. Its first deploy went live at 09:34:38Z. The image's busybox `ash` is the Shell's `/bin/sh`. The QA account already had an SSH key, so the header drew the `ssh` command and no key was added for the run.

**Cost:** the fixture lived 36 minutes (09:34:23 to 10:10:10Z), suspended for its last minute. Two Starter instances at $4.90 a month each at list price, plus the deploy's two new instances for the minute they overlapped the old ones, come to about 0.8 cents, inside the user's $1. No plan or payment method changed.

**How each shell was read.** As in w1/m691's paid walk, from the gateway's frames: the script clicked into the terminal, pressed Enter and typed `hostname` at the second prompt. On production a pod's hostname is its instance id. Nothing but Enter, `hostname`, the `date` loop, `exit` and `exit 3` was typed in a shell.

1. **DoD 1 holds** (English, 1440 px, without a click).
   - `/services/{id}/shell` moved to `/shell/2gr73`, the first listed instance, and its shell printed that id. The `date` loop then printed every 5 seconds, and GraphQL `triggerDeploy` started a deploy at 09:35:12Z.
   - The loop went on until the old instance stopped: 12 lines, the last at 09:35:57. 47.5 s after the deploy, the gateway ended the stream with `instance_gone` ("the instance this session ran on stopped") and close code 1000.
   - The Shell showed "2gr73 is not available. Now connected to l2jeb.", since the page still listed the old release's other instance. 0.3 s later, as that one stopped too, it showed "l2jeb is not available. Now connected to 85n3i." and opened on `85n3i`, one of the new release's two instances (its `deployId` was the deploy's). Its `hostname` printed that id, and the URL named it.
   - **Which, and how many tickets:** the instance that stopped was not the last one the page listed, so the toast showed, twice. The move took two tickets, for `l2jeb` and then `85n3i`, and one socket: `l2jeb`'s ticket opened none. The new shell wrote 1.5 s after the stop. While it started, Render's labelled spinner sat at the cursor, and there was no bar. By 61 s after it started, the deploy was live and the list held only the new release's instances.
2. **DoD 2 holds, as far as production allows.**
   - **A dropped connection:** the script closed the page's socket (code 4000). As it closed, the bar said "Reconnecting…", with the unlabelled spinner at the cursor. One ticket was minted 1.2 s after the drop, for the same instance. The new shell wrote at 2.2 s, the bar went, and `hostname` printed the same instance.
   - **A hidden tab** (simulated, as on dev-9: the page was told it was hidden through `document.visibilityState`): across a drop, the page made no try in 15 s while the bar said "Reconnecting…". Once it was shown, it minted one ticket 13 ms later, and the shell came back.
   - **The fifth try:** the page's next sockets were made to fail in the page, as an unreachable gateway's do (close code 1006), so they never reached the gateway. After a drop, the page minted five tickets, 1.2, 3.5, 7.8, 16.1 and 32.4 s after it. The gaps were 2.3, 4.3, 8.3 and 16.3 s: Render's 2, 4, 8 and 16 s, each plus the ticket's round trip and the failed socket's 30 ms. At 32.7 s the bar said "The shell disconnected." with "Start a new shell", and no try followed in the next 20 s. "Start a new shell" then opened a session on the same instance.
   - **A platform deploy:** one happened. Production's next pin, `e65ee82b85b8`, went out in `deploy.yml` run 49507234541, whose `deploy` job ran from 09:58:46 to 10:07:33Z. A Shell opened at 09:52:10Z on `85n3i` stayed open through it. The gateway's two old pods were replaced at 10:04 to 10:05Z, and their replacements again at 10:06 to 10:07Z. One old pod exited at once; the other stayed, draining, with its deletion set an hour on (11:06Z), so the session was on that one. Its socket never closed, the gateway sent it no frame, no ticket was minted and no bar showed, until the walk closed the page at 10:08:27Z. So a gateway release does not drop an open shell at once, as § Production walk expected.
   - The gateway restart itself was walked on dev-9 only.
3. **DoD 3 holds.**
   - `exit` (the gateway's frame `{"type":"exit"}`) showed "The shell exited." with "Start a new shell", and the page made no try in the next 5 s. The button minted one ticket and opened a new session on the same instance.
   - `exit 3` (`{"type":"exit","code":3}`) showed "The shell exited with code 3.", and the page made no try in the next 5 s. Enter then minted one ticket and opened a new session.
   - **A suspension** (beyond § Production walk's steps; on `e65ee82b85b8`): with a Shell open on `85n3i`, GraphQL `suspendService` at 10:09:05Z. 21 s later the page replaced the Shell with the "Shell access isn't available" card, "This service is suspended. Resume it to connect over SSH." with "Resume service", and its socket closed (code 1005) with no frame from the gateway. The page minted no ticket and made no try. As on Render, a suspended service shows its own page instead of the shell.
4. **DoD 4 holds.** The workspace audit log (GraphQL `auditLogs` for `bex-canary`, 09:34:50 to 10:10:30Z) holds 91 StartShellEvent and 91 EndShellEvent rows for the fixture, all `success` and each naming its instance: one pair for every session the walk opened.
   - The functional run's 7 sessions, reconnects included: one on `2gr73` (09:34:59 to 09:35:59Z, ended as the instance stopped), then six on `85n3i`, after the deploy's move, the drop, the hidden tab, "Start a new shell", the key, and "Start a new shell" again. None names `l2jeb`, whose ticket opened no socket, and the five failed tries, which never reached the gateway, wrote none.
   - The states sweep's 34 (two in each run, the rejected run's included), the frames sweep's 48, the platform deploy's Shell (09:52:10 to 10:08:27Z) and the suspension's.
5. **Layout holds.**
   - **States: 16 runs, all accepted (128 of 128 checks).** Eight languages at 1440 and 390 px, each a direct load of `/services/{id}/shell/{first suffix}`. Each run sampled the page connecting (the first ticket held), connected, reconnecting (the page's socket closed, with the next ticket held), connected again, and exited (`exit 3`). Each held sample was taken with its ticket confirmed held before and after.
     - Every box compared (the tab heading, its description, "Web Shell" and its header, the `ssh` line, the Shell's window, the picker's row, the picker, Maximize, the divider and the terminal's box) was where it was when connected, to 0 px, in all 64 comparisons.
     - Inside the box: no bar while connecting or connected. While reconnecting and after the exit, the bar was 49 px at 1440 px and 61 px at 390 px, and the terminal refit to the room it left: from 510 to 450 px at 1440, and from 450 to 390 px at 390 (480 to 420 in Korean and Chinese, whose box is 498 px tall, where the others' is 474). The box kept its height in every state.
     - The bar's lines were the language's own, for example "Verbindung wird wiederhergestellt…" and "Die Shell wurde mit Code 3 beendet." beside "Neue Shell starten" in German, and "Новая оболочка" on Russian's button.
     - **Movement:** no layout shift after the connecting sample in any of the 16, counting the shifts marked `hadRecentInput` too (there were none). Counted from the page's load: at most 0.0001 at 1440 px and 0.0016 at 390 px, none following input.
     - The window and the page's scroller never scrolled sideways.
   - **Frames: 48 runs, all accepted.** Eight languages at 1440 and 390 px, three ways in, as w1/m691's paid walk did: a direct load with every read the browser sends held; a real hover over the sidebar's Shell link from the service's Logs page (at 390 px after opening the sidebar sheet), with `ServerActions` and `ServiceInstances` held, then a click; and an in-app navigation from `bex-canary`'s Services page, which listed the fixture, with the service's `Server` read held (and the `Projects` and `Services` reads batched with it). Each sample was taken on a visible page, with its reads confirmed held before and after. Then the reads were released and the finished page was measured.
     - **The frame against the finished page:** 0 px for every box in all 48 runs, and no box was in one and not the other. Each sample drew the picker and the starting spinner in the terminal's box.
     - **Movement after the sample:** none in 40 runs. The other 8 were every held navigation at 1440 px, and each moved only the top bar's breadcrumb menu, with scores up to 0.0002, as in w1/m691's walk. No shift was marked `hadRecentInput`.
     - The window never scrolled sideways.

**Rejected runs.** The first states run, English at 1440 px (09:38:08Z), stopped in the script's own comparison, which read a text field as a box, after it had taken all five samples. It was run again. No request was shed: the scripts counted no `429` and no `AUTH_OVERLOADED`.

**Not checked:**

- A really hidden tab (simulated, as on dev-9), the gateway restart (dev-9 only), and the end of an old gateway pod's hour-long drain.
- A revoked access, and a plan or type that no longer allows a shell, in a browser: the component, gateway and mint tests cover them.
- That typing resets the count of tries: the component tests cover it.
- The functional walk in other languages and at 390 px, except the drop and `exit 3` the states sweep made in all 16 runs.

**Cleanup:** at 10:10:10Z the fixture was deleted by its recorded id after a check of its id, name and workspace (GraphQL `deleteService`). Then REST `GET /v1/services/{id}` answered 404, GraphQL `server` answered `NOT_FOUND`, the workspace listed no service by its name, and the cluster had no pod of its. The QA session was logged out (`qa-login.sh --logout`), and Kratos `whoami`, REST and GraphQL then answered 401.

## Unblock (2026-12-03, pin `6b838aba67fc`): the pin gate only

- **Affected:** w1/m692 t006 (the free part of [§ Production walk](#production-walk-t006)) and t010.
- **Source:** verified evidence for the pin. The user has not chosen A or B for the paid part, and nothing here assumes a choice.
  - **The pin carries m692.** Production's newest pin, `chore(deploy): pin platform images to 6b838aba67fc` (`eacbda8178`, 2026-12-03 13:12:04Z), carries `fb1d118078` (`git merge-base --is-ancestor fb1d118078 6b838aba67fc` exits 0), and with it w1/m691's `0a10ed6847` and w1/m693's `4f85ccb539`.
  - **Its `deploy.yml` run (47107812823) deployed it.** The `deploy` job ran 13:10:39–13:19:00Z and succeeded. It rolled bex-api (done 13:18:26Z) and the SSH gateway (13:18:39Z) onto the pushed image, then the dashboard (13:18:57Z).
  - **Production serves this pin's dashboard.** The live sign-in page loads 11 script and style files. All 11 are byte for byte in the pinned image (`bex-dashboard@sha256:51ff2a2d…`, read from its amd64 layers), and 8 of them are not in the previous pin's image (`sha256:cf447be7…`). bex-api has no endpoint that names its build, so its version rests on the rollout above.
- **Next:** the free part of § Production walk as the QA user in `bex-canary`, on a disposable Free web service, with every result tied to one pin. No paid service, no plan or billing change, no payment details. Then park again with the user's A-or-B decision as the only gate, if the free part holds.
- **Outcome (2026-12-03):** the free part held ([Free part](#free-part-2026-12-03-pin-6b838aba67fc)), and it found no defect of m692's own, so nothing waits for a deploy. The milestone stays parked on the user's choice between A and B for the paid part. DoD 6 and t006 are unchanged, and t010 has not run.

## Unblock (2026-12-14, `/pm`): the user's paid-walk decision

- **Affected:** t006 (its paid part), then t010.
- **Source:** explicit user decision, 2026-12-14, answering `/pm-brainstorm one aspect of render parity` item 1 ("同意，上限 $1"): a worker may create disposable paid resources for a production walk only in `bex-canary`, at most $1 in all at list price per walk (a cron job's minimum month charge included), deleted within 2 hours and each checked gone (`404`), with no workspace plan or payment-method change. [w4/850](../../../w4/done/850.md) writes the rule into `.claude/skills/loopx/worker.md`.
- **Chosen:** option A of § Production walk: one disposable Starter web service with two instances in `bex-canary` (at most one hour, about 1.3 cents), a deploy, the exits and the layouts on it, then deletion.
- **Remaining gates:** none that needs a person; production already carries `fb1d118078`.
- **Next:** the worker runs the walk as written, records each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total under the public-board rules, and closes the milestone when its definition of done holds.
- **Outcome (2026-12-15):** the paid part held ([§ Paid part](#paid-part-2026-12-15-pin-8332ebf9be91)), and t010 closed the milestone.
