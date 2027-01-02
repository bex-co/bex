# Render artifact — a service's Shell page

**Captured:** 2026-11-30 from Render's public dashboard bundle (459 chunks, read without signing in, as text), for [w1/m691](../../.pm/w1/done/m691/README.md). The entry chunk is the one the item was filed from on 2026-11-26. Chunk hashes change with every Render deploy, so find the code by the names and strings below. Render documents choosing an instance in its [changelog](https://render.com/changelog/ssh-into-a-specific-instance-of-a-scaled-service) (2025-09-11).

**No flag gates any of this.** The page's one flag is `shell_local_echo` ([dashboard-operations.md](dashboard-operations.md)). The instance code also imports from the `frontendFlag` chunk, but what it takes is the refetch on tab focus, not a flag.

## Instances

`ServiceShellStarter` draws the page, for the routes `shell` and `shell/:instanceId`, which share one component. `server-instances` chooses the instance. Logs, Metrics and Events use the same list for their SSH into instance links.

### The list

- **What is in it:** the `serverInstances` query's instances whose status is `RUNNING`, in the order the API answers, less any that `startShell` found gone during this visit (`INSTANCE_NOT_FOUND`).
- **When it is read:** on load; when the picker opens, unless a read is in flight; after an instance is found gone; and when the tab is shown again, at most once every 30 seconds. It is not polled.
- **A read that fails** keeps the list. If it was the first read, the terminal opens without naming an instance.

### The instance

- **On load:** `${serviceId}-${instanceId}` from the URL when it is in the list, else the first in the list.
- **After that:** the one selected is kept while it is in the list, whatever else changes. Once it is not, the first in the list replaces it.
- **None in the list:** nothing is selected, no picker is drawn, and the terminal opens without naming an instance (`startShell` with a null `instanceId`).
- **A selected instance found gone** (`startShell` answers `instance not found`) leaves the list for the rest of the visit, and the list is read again. If another instance is left, the first replaces it. If none is, nothing is selected and the page returns to its loading frame until the new list arrives.
- Each instance has its own terminal (its React key), so choosing another starts a new session.

### The picker

- **Label:** "Select an instance", visually hidden. The button reads "Instance {suffix}", and each choice is a suffix: the id's last `-` part (`urls`).
- **One instance:** the same picker, read-only, with the tooltip "This service only has one instance. If it scales up, you can SSH into different instances."

### The URL

Each time the selection is made, the URL is replaced (no new history entry): `/shell/{suffix}` with more than one instance, or bare `/shell` with one or none.

### The toast

"**{suffix} is not available.**" on its own line, then "Now connected to {suffix}." It has the info style and stays until dismissed. Render shows it when:

- the URL's instance is not in the first list, and another is;
- the selected instance leaves the list, or is found gone, and another is left.

It is not shown when there is no instance to move to. An instance found gone that was the last in the list clears the selection, so the one that replaces it is not announced.

### The `ssh` command

`ssh ${serviceId}-${instanceId}@ssh.${region}.render.com`, where `instanceId` comes from the URL (`useSSHAddress`). With one instance the URL names none, so the command is `ssh ${serviceId}@…`.

## bex (w1/m691)

The Shell follows every rule above (`use-shell-instance.ts`, `lib/shell-instance.ts`, `web-shell-panel.tsx`), except as listed here. [w1/199](../../.pm/w1/blocked/199.md) asks the user about the rows marked †.

| Point | bex | Why |
| --- | --- | --- |
| What counts as running † | `serviceInstances`' `acceptsShell`: a Ready pod of the release that serves, the rule the SSH gateway applies. | During a deploy the new release's pods are Ready before they serve, and bex lists newest first. The gateway refuses them ([ADR035 § Sessions across a deploy](../ADR035-ssh.md#sessions-across-a-deploy-w4m352)), so Render's filter alone would open each Shell on one refused instance after another. |
| Keeping the selected instance † | It is kept while its pod is listed, even if it stops accepting a shell. The gateway decides when a live session ends. | bex's "running" also needs a passing health check. One failed check must not end a session that its pod still serves. |
| What the gateway says | When the instance a ticket names is gone, the gateway gives the reason `instance_gone`, both at connect and when a live session's pod stops. Both count as Render's `instance not found`. | The ticket does not check that the pod exists; the gateway does, once. Render's reconnect reaches the same rule. bex's is [w1/m692](../../.pm/w1/done/m692/README.md). |
| Text from the URL † | Text that cannot be part of an instance id names none. The `ssh` command names only an instance the server listed. | A link could otherwise put its own words in the toast, or into a command a user copies. |
| The URL † | Also follows a service scaled past one instance, and one that names another instance while the page is open. | The URL always names the instance on screen. Render changes it only when the selection changes. |
| A caller who may not open a shell † | No toast is shown. As on Render, no picker is drawn; its row stays empty above the refusal. | Render shows the toast though nothing is connected. The row is drawn before the shell decision answers, so keeping it means nothing moves when a refusal arrives. |

Every form of the URL opens its instance: `/services/{id}/shell/{suffix}`, the same with the whole id, Render's `/web/{id}/shell/{suffix}` (and `pserv`, `worker`), and the older `?instance={instance id}`, which is moved into the path. Whatever the URL names is read as an instance of the service in it, so another service's id is only an instance that is not available. Since w4/m736 an instance id ends in Render's 5-character slug, which the picker shows as logs and metrics do. An older or longer form, such as the 20-character id an old link or a stored event carries, opens the listed instance whose id it begins, as the gateway reads it (ADR035 step 5); a shorter form two instances share names neither. The server checks this again: a ticket for another service's instance is refused, and the gateway matches only the service's own pods.

**Matched since (w1/199, 2026-12-05):** the picker's words, as Render's: the button reads "Instance {suffix}", and "Select an instance" is its visually hidden label, in all eight languages, and the route's frame draws the picker alone. The list is read as Render reads it (§ The list): no longer polled, and read again when the tab is shown, at most once every 30 seconds, counted from when the page opened. A caller who may not open a shell gets no picker.

**Filed, not matched here:** the differences marked †, which are the user's to keep or match ([w1/199](../../.pm/w1/blocked/199.md)). The terminal's size and Maximize were matched by [w1/m763](../../.pm/w1/done/m763/README.md) (§ Size and Maximize), and the header with its `ssh` command by [w1/198](../../.pm/w1/done/198.md) and [w1/250](../../.pm/w1/done/250.md) (§ The header). A Free service's dialog is § Free plan.

## The header (w1/198)

**Read** 2026-12-05 from Render's public dashboard bundle, without signing in: entry chunk `index-N7T1WV1W.js`, with `ServiceShellStarter-D5-ZgJ2R.js` and `useSSHAddress-BxyhggW7.js`. Render now serves its chunks through an import map, so a chunk's name in the code is mapped to the file served. The copy was grepped, never run. No flag gates any of it: `ServiceShellStarter`'s only flag is still `shell_local_echo`.

### Render

`useSSHAddress` draws it (its export `a`): a `header` (`mb-4`) with the heading "Web Shell" (`h2`, `type-heading-03`) over one line (`p`, `type-body-01 text-secondary`). The line is one of:

- **While the account's SSH keys load:** a placeholder bar (`h-4 w-96 max-w-full`).
- **SSH available:** "SSH command:", a space, then the command with a copy button (`CopyableText`: the text, then a small icon button whose tooltip says "Copy", and "Copied!" after a click).
- **Otherwise:** "Run commands inside your service without setting up SSH.", then, when there is one, the reason after a space. With no key on the account (`SSH_KEY_NEEDED`): "To make SSH available, add an SSH public key.", its last words a link to the key form in Account Settings (`?add-ssh-key=1`). The other reasons are `DEPLOY_NEEDED` ("Redeploy your service to enable SSH access."), `OFFLINE` ("You can only SSH into a running service. Your service is not currently running.") and `NOT_SUPPORTED_SHARED` (a service shared with you by another owner).

What `ServiceShellStarter` passes it:

- **A caller whose `accessShell` is not `ALLOWED`:** nothing, so the sentence alone, over the refusal.
- **A Free plan:** no header (§ Free plan).
- **A running service:** the bar while the keys load; the command (§ The `ssh` command) when SSH is available; else the sentence and the reason. A plan or type with no SSH (`NOT_SUPPORTED`, `PAID_PLAN_NEEDED`) reads the sentence alone.
- **The loading frame** (export `o`): the header with the bar, over the frame in § Size and Maximize.

The page has no other SSH copy: no card for the command, no line about what ends a session and no link to manage keys.

**Which reason a service with no live release gets** (w1/251), read 2026-12-07 from the same public bundle, without signing in (entry `index-oEQgs4-r.js`, `useSSHAddress-BHb4v7hY.js`, `ServiceShellStarter-vccnOy5U.js`, `serviceStatus-Hakh_4pU.js`):

- The header carries a reason only while the service's `state` is `Running`. Otherwise the page is "The shell is unavailable for suspended services." alone.
- The order is a service shared by another owner, no SSH key, the server's `sshServiceAvailable` being `DEPLOY_NEEDED`, then `isOffline`, then the server's value. `NOT_SUPPORTED` and `PAID_PLAN_NEEDED` read the sentence alone.
- `isOffline` is only the status labels `SERVICE_FAILED` ("Failed service") and `UNAVAILABLE`. A first deploy that failed or still runs is labelled `DEPLOY_FAILED` or `DEPLOY_IN_PROGRESS`, so `OFFLINE` is not what it gets. Of the two, only `DEPLOY_NEEDED` can reach it, and its "SSH" links Render's SSH docs.
- **Not verified:** the server's rule for `sshServiceAvailable`, and the label it gives such a service, are not in the bundle, and none was seen live (Render's Shell needs a paid service). The label is read from the dashboard's own copy, whose Logs page expects `DEPLOY_FAILED` on a service with no logs. If Render's server answered `AVAILABLE`, its header would show the `ssh` command there.

### bex

`ShellHeader` (`dashboard/src/features/services/components/shell-header.tsx`) draws "Web Shell" over the line, bare, above Render's frame (`ShellWindow`, `common/components/shell-frame.tsx`), which holds the picker, Maximize, the divider and the terminal's box (`service-shell-page.tsx`). The route's frame and the service layout's frame draw both with the bar, except before the service's first release goes live (below).

| What bex knows | The line |
| --- | --- |
| The shell decision (`serverActions`' `shell`, w4/726) has not answered yet, or the caller's SSH keys (`SSHKeys`) are loading. For the command, also while the instance list is unread, so it is drawn once, naming its instance (w1/250) | Render's bar |
| The decision refuses the caller: denied, or blocked for a reason other than the next row's | "Run commands inside your service without setting up SSH." |
| The decision lets the caller use the shell but blocks it with `no_running_instance` (w1/251) | That sentence, then Render's reason: with no SSH key the add-key one below, else "Redeploy your service to enable SSH access.", "SSH" linking [bex's SSH docs](https://bex.co/docs/platform/ssh). The sentence stays alone while the keys load |
| The service's read names an empty `revision`, so no release has gone live yet, and the decision has not answered | The sentence, as the decision can only refuse (below) |
| The caller has no SSH key | That sentence, then "To make SSH available, add an SSH public key.". The link opens the add-key form in Settings and comes back to this Shell, on its instance (`returnTo`, w2/m66). |
| Anything else, a failed read of the keys included | "SSH command:", the command on the instance the picker shows (w1/m691), and Render's copy button |

- **A re-check of the decision** (on focus, or the capabilities poll) keeps the line it has. A refusal it returns drops the command.
- **Before the first release goes live** (w1/201), bex-api refuses the shell: `no_running_instance` for a caller who may use it, and the caller's own denial otherwise. The service's read says so first, by an empty `revision`, which the operator sets only once a release serves and never clears. The page then draws the refused Shell while the decision is awaited: the sentence, the picker's row empty at its height with no Maximize, and the refusal's box with no status bar, a bar where the reason will be, in the page whatever `?mode` says. The route's frame and the service layout's frame draw the same, from the read or the services list in the cache (`shellAccess`), with the sentence laid out under a bar. Before, the page waited as the full Shell and lost its Maximize, its status bar and, at 390 px, 20 px of its box to the sentence's second line when the refusal arrived, and a frame that knew the revision drew the "Shell access isn't available" card instead, 570 to 590 px shorter at 1440 px. Render's page for such a service opens a terminal that names no instance under that header; bex's refusal box was already in place (`d93321f1c3`).
- **Room for the reason** (w1/251): the header reserves the longer add-key and redeploy messages in the loading frames and while the shell decision and SSH keys load. When the shorter introductory sentence is shown, the rest of that space stays blank. The unreleased header uses one row at 1440 px in all eight languages. At 390 px it uses two rows in English, Korean and Chinese, and three in German, Spanish, Japanese, Portuguese and Russian.
- **After a release goes live** (w1/271), the Shell header shows the offline reason for a Failed service or a Running service with zero ready instances. A missing key comes first. The word “SSH” links to the bex SSH docs. Both the page and its loading frames reserve the offline and add-key messages from the service data when available.
- **The box under it keeps bex's own reason** ("The service has no running instance yet."), where Render's Connect → SSH shows the header's. It gives no advice, because the same decision comes back whether the first deploy still runs or has failed. **Manual Deploy → Restart service** has a sentence of its own for that state (w42-routine/030).
- **A refused caller on a Free service** reads the sentence under the header, over the refusal, as Render's permission branch draws it. Anyone else on Free gets the sample terminal and the dialog, with no header.
- **What is gone:** the "Connect with SSH" card under the terminal, with its description, the line about what ends a session and the "Manage SSH public keys" link, and the Web Shell card's own description and its pointer to that card. A service with no shell keeps its "Shell access isn't available" card (w4/143).
- **Height:** the line is one 20 px line in every state at 1440 px, in all eight languages. A header narrower than 32rem (a phone, or 768 to 815 px beside the sidebar) always holds two, whatever the line says, so nothing moves when the command, or a refusal's sentence, takes the bar's place. With no key the sentence needs a third line at 390 px in German, Spanish, Portuguese and Russian, and the frame under it then moves down 20 px when the keys' answer arrives; so does a command naming an instance at 320 px.
- **Connect before the first release** (w1/272): the SSH section uses the same guidance as the Shell header. An authorized caller without a key gets the add-key link. A caller with a key gets the redeploy message and SSH documentation link. The Shell's terminal box reports that the service has no running instance yet during both a failed and an in-progress first deploy.
- **Shared services:** Render uses `NOT_SUPPORTED_SHARED` for resources shared by another owner. bex services belong to a workspace.

**Matched since (w1/250, 2026-12-07),** read again that day from the same public bundle (`useSSHAddress-BHb4v7hY.js`, `CopyableText-BoGHvCQR.js`, `OverflowMenuItem-CJ4Zze4S.js` for its copy state, `ServiceShellStarter-vccnOy5U.js`), without signing in:

- **No card and no icon.** Until w1/250 the header and the terminal sat in a card, with a terminal icon before "Web Shell". Render's header is bare, over one bordered box that is dark whatever the page's theme (`theme="dark"`, `page-primary pt-3 border`): the picker and Maximize 12 px in, the divider across it, and the terminal right under the line with no border of its own. Its maximized overlay (`fixed … page-primary p-4`) is inside that theme, so bex's is dark too. A refused caller's box keeps bex's frame and its empty picker row (w1/199), where Render draws a plain bordered box.
- **The command wraps** as Render's `CopyableText` does: the text and its button are one box, which moves under "SSH command:" when both don't fit on a line, and wraps inside itself when it alone doesn't. Until w1/250 it kept one line and scrolled sideways on a phone. Under 22rem of header (a phone narrower than 384 px) bex sets it at 11 px, so a command naming an instance still takes one line there. It stays in the dashboard's monospace.
- **The copy button** is Render's: a 24 px icon button whose tooltip says "Copy", then "Copied!" for 2 s after a click, with no toast, and "Copy" as its accessible name (`common/components/copy-tooltip-button.tsx`). Render's falls back to `execCommand` and says "Copied!" when the clipboard refuses; bex toasts "Couldn't copy the SSH command" instead, and says "Copied!" to a screen reader too. Connect has used the shared tooltip since [w1/m878](../../.pm/w1/done/m878/README.md).

The tab's "Shell" heading and description stay above the header, as on every bex service tab; Render's breadcrumb names the page instead ([ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md), Get service).

Unchanged: the command's text and its instance (w1/m691), REST, GraphQL, MCP, the gateway and native SSH.

## The permission block (w1/253)

### Render

**Read** 2026-12-07 from Render's public dashboard bundle, without signing in: the entry chunk `index-oEQgs4-r.js` (the block), `ServiceShellStarter-vccnOy5U.js` (its two uses) and `app-icons-CEeFQVzN.js` (its icons). The copy was read as text, never run. No flag gates it.

One component draws it, in a dark block at least 300 px tall with 16 px of padding: a centred column at most 384 px wide, with a 20 px icon in a secondary colour, then a title in the medium weight, then the message in a secondary colour. The permission level picks the icon and the title:

| Level | Icon: its name in Render's set, and what it draws | Title |
| --- | --- | --- |
| `DENY_PROTECTED_ENVIRONMENT` | `ProtectedEnvironment`: a dashed hexagon with a small padlock | "Protected environment" |
| `DENY_INSUFFICIENT_ROLE`, any other, or none | `Protected`: a padlock (not a shield, whatever its name suggests) | "Shell access is limited" |

The message is the server's, or "You don't have permission to open a shell." when it gives none. The Shell draws the block in two places:

- **A caller whose `accessShell` is anything but `ALLOWED`** (`DENY_INTERNAL_ERROR` included): under the header, in a bordered box at least `calc(100vh - 15rem)` tall, with the server's level and message.
- **A `startShell` refused as forbidden:** in the terminal's place, with no level passed, so the padlock and "Shell access is limited", a protected environment included, over "You don't have permission to open a shell for this service.".

### bex

`ShellPermissionBlock` (`dashboard/src/features/services/components/shell-refusal.tsx`) draws it, centred in the terminal's box, in eight languages:

| What refused | What the box shows |
| --- | --- |
| The shell decision denies for `protected_environment_admin_required` | `LockKeyhole`, "Protected environment", "This action is limited to admins." |
| It denies for any other reason | `Lock`, "Shell access is limited", "Your role can’t perform this action. Ask a workspace admin." |
| The permission could not be checked (`unavailable`), which is Render's `DENY_INTERNAL_ERROR` | `Lock`, "Shell access is limited", "The server could not confirm this action right now. Try again." |
| A forbidden ticket, a protected environment's included | `Lock`, "Shell access is limited", "You don't have permission to open a shell for this service." |
| The decision allows the caller, and a state blocks the shell (no release yet, a billing hold and the like) | No block: a lock and the sentence on one line, with no title. It is not a permission refusal, and Render has no block for it. |

- **The protected environment's icon** is the one the dashboard marks a protected environment with, as on the project page (`LockKeyhole`), not Render's dashed hexagon.
- **The box** is unchanged: the terminal's, under the picker's empty row for a refused caller (w1/199) and 300 px on a Free page (w1/m763), so the page's loading frames match it as before.

## Reconnecting (w1/m692)

**Read** 2026-12-02 from Render's public dashboard bundle, without signing in. Its entry chunk is now `index-cUtRrPdm.js`, which replaced the one above, and the reconnect code is the same in both. `ServiceShellStarter` holds the socket and the retry; the terminal and its status bar are in `index`. No flag gates any of it: the chunk's only flag is still `shell_local_echo`.

### When a session ends

When the socket closes, the session ends only if all three hold. Every other close tries again.

- The shell wrote output in this session.
- Its status frame did not say the container is gone: `cannot exec in a (deleted|stopped) state`, `cannot exec in a stopped container`, `task … not found`, `no running task found` or `container not created: not found`.
- The exit was clean: an exit code other than 137 and 143, or, with no exit code, close code 1000.

So an exit of 137 or 143 (a signal, such as the container stopping) tries again, and so does a close before the shell wrote anything. These end it whatever the socket does:

- A status frame saying the image has no `/bin/sh`: "This image has no /bin/sh, so the shell can't start." (critical). It matches `stat /bin/sh: no such file or directory` and `exec: "/bin/sh": executable file not found`, with the quotes escaped or not (§ Why a shell failed).
- `startShell` failing, which is never tried again. The page hides the terminal, draws no Maximize and shows the error in the terminal's place, with no button. When it is forbidden (a 403), that is the permission block (§ The permission block): its icon, "Shell access is limited" and "You don't have permission to open a shell for this service.". Otherwise it is a dark block with "We were unable to launch your shell. Try refreshing the page or manually deploying your service again." and "We're also available to help at community.render.com.", over a critical notice `Error: {message}` with the error's own message (read 2026-12-05, `ServiceShellStarter-BaEnUDUd.js`). `instance not found` moves to another instance instead (§ Instances).
- `startShell` answering nothing: "The shell couldn't start."
- A suspended service, or one on a free plan, shows its own page instead of the shell, from the service's state.

### The retry

- Up to 5 tries. Try n, counted from 0, waits min(1 s × 2ⁿ, 30 s): 1, 2, 4, 8 and 16 s. The close after the fifth ends the session with "The shell disconnected."
- Each try calls `startShell` again and opens a new socket.
- A try that comes due while the tab is hidden (`document.visibilityState`) waits until the tab is shown, then runs.
- Any key typed into the terminal resets the count, and so does "Start a new shell". A connection that opens does not.
- The terminal and its scrollback stay across tries and restarts. When a try starts to wait, and again before a new session, it leaves the alternate screen, turns mouse reporting off, soft-resets (`\x1b[?1047l`, `\x1b[?1000l` … `\x1b[!p`) and starts a new line, so a shell that dropped inside a full-screen program comes back clean (the first of these read 2026-12-05, w1/202).
- Each socket sends a keep-alive every 30 seconds.

### Keys typed before the shell writes (w1/202)

**Read** 2026-12-05 from Render's public dashboard bundle, without signing in: entry chunk `index-N7T1WV1W.js`, in the terminal hook a service's and a sandbox's Shell share. No flag gates it.

- A key typed before the session's shell first writes, or while its socket is not open, is kept, in order. That covers a session that is connecting and a try that waits ("Reconnecting…"). A try that closes before its shell writes keeps them for the next.
- With the session's first output, before that output reaches the terminal, the kept keys are sent and forgotten. A shell that asks the terminal something in its first output (busybox `ash` asks where the cursor is) gets the keys before the answer.
- A session that ends drops them. A key after an end starts a new shell and is not sent (§ The status bar).

### The focus (w3-routine/378)

**Read** 2027-01-01 from Render's public dashboard bundle, without signing in: entry chunk `index-Df17s-O2.js`, in the terminal hook a service's and a sandbox's Shell share, and `ServiceShellStarter-qThdLtkm.js`. No flag gates it.

- **The terminal takes the focus as it comes on the page,** before its shell opens, whatever has the focus then. "Start a new shell" and a toggle of Maximize give it the focus again. A sandbox's takes it once more as its socket opens.
- **bex's does the same** since w3-routine/378. Until then a service's Shell needed a click before it took a key. Choosing an instance leads to that instance's terminal too, by mouse or by keyboard.
- **bex's leaves the focus** in a field, a menu or a dialog, and with a control that Tab went to while the page was loading.

### The way out by keyboard (w3-routine/383)

- **Render's terminal has none.** Tab, Shift+Tab and Escape go to the shell, and no line on the page is about it (the same bundle, read 2027-01-01). The browser's own keys still lead out.
- **bex's has Ctrl+Shift+M,** which goes to Maximize, or to Minimize in a maximized terminal. From there Shift+Tab reaches the instance picker and the rest of the page. It takes nothing from Render's behavior, as xterm.js sends the shell nothing for that key.
- **Only a screen reader is told,** with the terminal, so the page looks as Render's does. An agent session's Terminal and a sandbox's Shell have the same key and show a line about it ([ADR054 D10](../ADR054-open-in-zed.md)).
- **After an end that no key restarts** (no `/bin/sh`, or a cron job's instance that did not start), Tab and Escape are the page's: Tab goes on to "Start a new shell", and Escape minimizes. Render starts a new shell on any key there (§ Why a shell failed).

### Starting (w1/203)

**Read** 2026-12-05 from Render's public dashboard bundle, without signing in: entry chunk `index-N7T1WV1W.js` (the terminal hook and its box), `useSSHAddress-BHb4v7hY.js` (the indicator, served for `useSSHAddress-BxyhggW7.js`) and the stylesheet `index-Eqk3oW93.css` (its animations). No flag gates it.

- **The cursor.** The terminal hides its cursor (`\x1b[?25l`) before it first draws, and again whenever a session starts or a try starts to wait. It shows it again (`\x1b[?25h`) with the session's first visible output, or when the session ends.
- **The indicator** sits in the terminal's cursor cell, measured from xterm.js's screen, cell size and cursor, and placed again when the terminal resizes. Until then it sits in the first cell. It is a braille spinner (`⣾⣽⣻⢿⡿⣟⣯⣷`, stepped across one cell, 8 frames per 1.2 s, still for reduced motion) in the terminal's monospace and a secondary colour, and, two cells to its right, "Connecting…", which gives way to "Still connecting…" after 6 s. Assistive technology reads "Connecting…". The whole fades in over 0.2 s after 0.15 s, so a quick start never shows it.
- **While a try waits or connects,** the indicator has no words beside it, and the status bar says "Reconnecting…" (§ The status bar).
- **It goes** with the first output that draws something. Output before it that draws nothing (escape sequences that only set modes or move the cursor, and carriage returns) is held and written with it. The indicator hides as that output is written, and the "Reconnecting…" bar goes on the next frame.
- **One clock.** Every copy of the indicator starts its animations from the time the first one showed, so the loading frame's spinner (`useSSHAddress`' frame draws the indicator in its box, with its words) and the terminal's go on as one, and "Still connecting…" comes 6 s after the frame showed. The clock starts again with each new start.

### The status bar

It sits under the terminal, inside its frame, and the terminal refits to the space left whenever the bar comes or goes. It is one line high: the line is cut to one line with an ellipsis (`truncate`), beside the button.

- While a try waits or connects: a spinner and "Reconnecting…", until the new session writes or ends.
- When the session ends: an icon for its tone, the line, and a "Start a new shell" button.
  - "The shell disconnected." (warning), after the last try.
  - "The shell exited." (neutral), a clean exit with no code.
  - "The shell exited with code {n}." (neutral for 0, warning otherwise).
  - "The shell couldn't start." (critical).
  - "This image has no /bin/sh, so the shell can't start." (critical).
- "Start a new shell" reads its label at every width, with no tooltip.
- After an end, a key typed into the terminal starts a new shell, as the button does. The key is not sent to it.
- Otherwise there is no bar: not while the first session connects (§ Starting), and not while a shell runs.

### bex (w1/m692)

The service Shell follows every rule above (`ReconnectingShellTerminal` in `dashboard/src/common/components/shell-terminal.tsx`, the rule in `common/lib/shell-reconnect.ts`), except as listed here. bex's gateway sends frames of its own, each read by the rule:

| The gateway sends | Render's rule reads it as | bex |
| --- | --- | --- |
| `exit` other than 137 and 143, after output | a clean exit | ends: "The shell exited." for 0, "The shell exited with code {n}." otherwise |
| `exit` 137 or 143, or any `exit` before output | not clean | tries again |
| a close with no frame | clean only for 1000 after output | the same |
| `error` with `revoked`, `suspended` or `ineligible` (w4/m352) | not clean; Render's page draws what the service's state says | tries again, and the page reads the shell decision and the service again (w1/203), so it draws the refusal, the "Shell access isn't available" card or the Free dialog, as on a fresh load; the next try's refused ticket shows as below |
| `error` with `instance_gone` | the container is gone, and the next try's `startShell` answers `instance not found` | a named instance moves to another at once (§ Instances, w1/m691); a shell that names none tries again |
| `error` with `no_shell` (the image has no `/bin/sh`, w1/174) | the no-`/bin/sh` status frame | ends: "This image has no /bin/sh, so the shell can't start." (critical) |
| `error` with `stream_lost` (the stream failed after the shell wrote output, w1/174) | not clean | tries again; after the fifth try, "The shell disconnected." |
| `error` with `start_failed` (the exec failed before the shell wrote anything, w1/174) | a close before output | tries again; when the fifth try also could not start, "The shell couldn't start." (critical) |
| `error` with `timeout` (the gateway's drain bound), `unverified` (an access check with no answer), a reason it does not know, or no reason (the session limit) | not clean | tries again |
| a refused ticket mint (`createShellSession`) | `startShell` failing | ends, in the terminal's place, with no button and no Maximize (w1/203): "You don't have permission to open a shell for this service." for a `FORBIDDEN` or `PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` refusal; otherwise "We were unable to launch your shell. Try refreshing the page or manually deploying your service again." over "Error: {message}", the mint's reason (w4/506), when it gives one |

Each try mints a new ticket, so bex-api authorizes it again (`can_view_sensitive`, and Admin in a protected environment), the gateway re-runs `ResolveSSHSession` and spends the ticket's nonce, and the try is a session of its own, with its own audit rows and its own slot under the session limit ([ADR035 § Fail-closed behavior](../ADR035-ssh.md#fail-closed-behavior)). bex's gateway pings the browser every 50 s, where Render's browser sends its keep-alive.

**Matched since (w1/203, 2026-12-05):** six differences the w1/m692 Shell had are now Render's ([w1/203](../../.pm/w1/done/203.md)):

- **Starting** (§ Starting). Render's spinner, "Connecting…" and "Still connecting…" sit at the cursor while a session starts, and the cursor is hidden. The route's frames and the panel's waits draw the indicator in the first cell, where the terminal's starts, on one clock. The bar no longer says "Connecting to a running instance…" or "Connected": there is no bar while a session starts or runs. bex's terminal sits 8 px in from the box's edge, so its first cell is there, and the indicator uses the terminal's 13 px monospace, where Render's uses its own at 12 px.
- **The bar** shows only while a try waits or connects and after an end, and the terminal refits to the room it leaves, as Render's does. Its height when it shows is still w1/200's: 49 px with a mouse from 1024 px wide, and 61 px otherwise, for the 44 px touch button, border included. Its line is cut to one line with an ellipsis, as Render's `truncate` is, where w1/200 allowed two and gave the line a tooltip (w1/200 read Render's bar as growing with its line; it does not). The box keeps its size in every state and in the frames, so the page never moves.
- **"Start a new shell"** reads its label at every width, with no tooltip, as Render's does. On a phone the end line keeps only what the button leaves: measured locally at 390 px after an exit with code 1, 141 px beside English's 151 px button ("The shell exited wit…"). Russian's button says "Новая оболочка" ("New shell"), because "Запустить новую оболочку" left its line no room at 320 px ([w1/252](../../.pm/w1/done/252.md)).
- **A refused ticket** shows Render's error page in the terminal's place (table above), with no button, so the only way to try again is the page itself, as on Render. The mint's reason is its `Error:` line. bex has no community forum, so Render's line pointing to one is left out. A refusal with no reason of its own (a transport failure, or bex-api's redacted `internal error`) has no `Error:` line, as the dashboard never shows those messages. A raced protected-environment refusal reads Render's permission sentence, where w4/728 had "This action is limited to admins.".
- **An end of access** (`revoked`, `suspended`, `ineligible`) tries again and has the page read the service again (table above). bex's own end sentences for them are gone.

The refused caller's box (§ The header, w4/726) and a forbidden ticket draw Render's permission block (§ The permission block, w1/253).

**Keys typed before the shell writes** (w1/202, 2026-12-05) are kept and sent as § Keys typed before the shell writes says, each as the binary stdin frame it was typed as. The agent session's Terminal (`ShellTerminal`) still drops a key typed before its socket opens; its reference is Devin, not Render. Checked locally against busybox `ash` that asks where the cursor is: the keys reached the shell ahead of the terminal's answer, and ran ([w1/202](../../.pm/w1/done/202.md)).

### Why a shell failed (w1/174)

**Read** 2026-12-04 from Render's public dashboard bundle, without signing in: entry chunk `index-BKQZv9BH.js`, `ServiceShellStarter-Co7beW02.js`. No flag gates it.

- **Render's browser reads the stream's status frame** (channel 3 of `base64.channel.k8s.io`). Two patterns there end the session with "This image has no /bin/sh, so the shell can't start." (critical): `/\bstat \/bin\/sh: no such file or directory\b/` and `/\bexec: \\?"\/bin\/sh\\?": executable file not found\b/`. They are checked before the reconnect rule, so they end it before or after output.
- **Any other failure of the stream** is a close, which the rule in § When a session ends reads: before output it tries again, and after the fifth try the line is "The shell disconnected.".
- **"The shell couldn't start."** (critical) is the line for a `startShell` that answers nothing. Render's sandbox Shell, in `index`, also uses it for a socket that closed before it opened.
- **A key typed after any end,** the no-`/bin/sh` one included, starts a new shell, as the button does.

**bex.** The gateway does the matching, on the exec error it gets from Kubernetes, and sends only the class as the error frame's `reason`, never the error's text (`execFailure` in `lego/backend/internal/sshgateway/webshell/websocket.go`). For an exec that fails for a cause no other reason names:

- `no_shell` when the error matches Render's two patterns, before or after output;
- `stream_lost` when the shell had already written output;
- `start_failed` otherwise.

The Shell reads them as the table above says, in all eight languages. An agent session's Terminal gets the frame with no reason, as before, since its page reads any reason as a named end; its English sentence now names the class too. Native SSH keeps its line, "unable to start /bin/sh in this image", and exit status 126.

Differences from Render, beside those above:

- **A key after the no-`/bin/sh` line does not start a new shell;** "Start a new shell" still does. Render starts one on a key after any end. A new shell in the same image fails the same way, so bex keeps a stray key from opening another session.
- **A last try that could not start says "The shell couldn't start."** (critical), where Render says "The shell disconnected." after every fifth try. A try that fails before the shell writes anything is still tried again, as on Render, and a last try that drops in any other way still says "The shell disconnected.".

## Size and Maximize (w1/m763)

**Read** 2026-12-04 from Render's public dashboard bundle, without signing in: entry chunk `index-BKQZv9BH.js`, with `ServiceShellStarter-Co7beW02.js`, `useSSHAddress-aR7vpZir.js` and `utils-BUZs2TEw.js`. The copy was grepped, never run. Chunk hashes change with every deploy, so find the code by the strings below. No flag gates any of it: `ServiceShellStarter`'s only flag is still `shell_local_echo`.

### The height

`useSSHAddress` exports the rule (its export `c`): `({top, windowHeight, isFullscreen}) => Math.min(Math.max(avail, 300), max)`, where `top` is the terminal container's `getBoundingClientRect().top`.

| Where       | `avail`                        | `max`               |
| ----------- | ------------------------------ | ------------------- |
| In the page | `windowHeight − top − 48 − 48` | `windowHeight − 96` |
| Maximized   | `windowHeight − top`           | `windowHeight`      |

So the terminal reaches 96 px above the window's bottom in the page, or the bottom itself maximized, and is never shorter than 300 px. Render's terminal is the last thing on its page.

### When it runs

`ServiceShellStarter`:

- The height starts at 300, and a layout effect sets it on mount.
- The window's `resize` and a `ResizeObserver` on the terminal's container call the rule through lodash's `debounce` at 100 ms.
- Each new height refits the terminal (`fit`), which sends its size to the server.
- On a toggle of Maximize the pending call is cancelled. On the next animation frame the rule runs again, the terminal refits, and the terminal is focused.

### Maximize

- **The button** reads "Maximize" with a Maximize icon (kind `secondary`), or "Minimize" with a Minimize icon (kind `ghost`), size `medium`, with its label at every width.
- **In the page** it sits at the right end of the instance picker's row (`row-start-1`, `[grid-column:-3/-2]`, `justify-self-end`), over a divider (`border-t`, `mt-3`) above the terminal.
- **Maximized,** the button and the terminal move into `fixed z-above-all top-0 left-0 w-full h-screen page-primary p-4`: the page's background, 16 px in from each edge. The button is in a right-aligned row with `mb-3` above the terminal. The picker and the page's header stay behind.
- **It is not drawn** when `startShell` failed. The terminal is hidden then too, and the error shows in its place.
- **The URL:** on mount it reads `?mode=maximize`. On each change it sets or deletes `mode`, keeps the other params, and calls `history.replaceState` only when the state changed, so no history entry is added.
- **Escape:** while maximized, a `document` `keydown` listener (utils' shared one) minimizes on `Escape`, with no other check. xterm.js cancels the keys it handles (`preventDefault` and `stopPropagation`), so an Escape typed into the focused terminal never reaches the listener and goes to the program, as `vim` needs.

### The loading frame

`useSSHAddress` draws it:

- a placeholder for the picker (`h-10 w-44`) when the service can have instances;
- a disabled secondary "Maximize" with its icon;
- the divider;
- a box measured by the same rule, not maximized, starting at 300 and following `resize` without the debounce.

It does not read `?mode=maximize`, so a maximized load draws the frame in the page and jumps when the page lands.

### The Free plan's sample terminal

The block under the upgrade dialog (`index`, `min-h-[300px] page-primary p-4`) is 300 px. Its lines are absolutely placed and the dialog floats over it. It does not use the rule (§ Free plan).

### bex (w1/m763)

The Shell follows every rule above (the rule in `dashboard/src/common/hooks/use-shell-box-height.ts`, the box in `common/components/shell-frame.tsx`, the button in `common/components/maximize-button.tsx`, the panel in `features/services/components/web-shell-panel.tsx`), except as listed here. Each difference keeps Render's behaviour where bex's page has a counterpart, and is a decision reported with the milestone. [w1/235](../../.pm/w1/blocked/235.md) asks the user to keep or match the frames' overlay; the gap under the box, the button's label and the divider match Render's since w1/235:

- **The gap under the box** (w1/235): Render's 96 px, from the window's bottom to the box's, at every width. Until w1/235 the box grew until the Web Shell card's bottom sat at the window's bottom less the page's padding, 45 px under the box at 1440 px and 37 at 390, because an SSH line and card once followed the terminal. Since w1/250 there is no card, only the frame's 1 px border under the box (at 1440×900 the box is 526 px, from its top at 278). The box measures its top with the page unscrolled, as the logs' panel does, so a scrolled page computes the same; Render's `max` only matters for a scrolled terminal.
- **What is watched.** The window's `resize`, and a `ResizeObserver` on the page's content rather than on the terminal's container, so a description that wraps anew above the box moves it too. Both are debounced 100 ms. A toggle measures at once, before the first paint, and the terminal refits on the next frame and takes focus.
- **The status bar.** The box is w1/m692's: the terminal over Render's status bar, which shows only while a try is under way or after an end (§ Reconnecting, [w1/203](../../.pm/w1/done/203.md)). The rule sizes the whole box, and the terminal refits to what the bar leaves, as Render's does. The bar's height is fixed when it shows (w1/200), so nothing outside the box moves.
- **The label** (w1/235): "Maximize" and "Minimize" show at every width, as Render's do. Until w1/235 the button showed only its icon below 640 px, to leave the picker room beside a visible "Instance" label; since w1/199 that word is inside the picker's button, and at 390 px the picker still reads "Instance {suffix}" whole beside the labelled button in all eight languages. The picker gives way first (`min-w-0`), its suffix before "Instance".
- **The divider** (w1/235): Render's `border-t`, 12 px under the picker's row, across the frame, with the terminal starting at the line (since w1/250, when the box lost its own border inside the frame). The page, the refusal in the terminal's place (under the picker's empty row, w1/199), the route's frame and the service layout's frame all draw it, so nothing moves when the page or a refusal arrives. Maximized, it stays behind the overlay with the row, as Render's maximized Shell draws none.
- **The words.** "Maximize" is the logs' `logs.maximize`; "Minimize" is Render's word, a new key (`services.shellMinimize`) in eight languages. The log explorers keep their icon button, its `M` key and "Exit full screen" (w9-routine/003): one `MaximizeButton` serves both.
- **Where no terminal can open,** the button is not drawn: the refusal in the terminal's place (w4/726), and a refused ticket mint, which shows Render's error page in the terminal's place (§ Reconnecting, w1/203). A refused mint while maximized brings the box back into the page, with the error page in it. While the panel waits for the shell decision or the instance list, Maximize is drawn disabled.
- **The toggle shows at once.** bex writes `mode` through a router navigation with a replace, which waits for the root's session read whenever its one-minute memo has lapsed (250 to 640 ms on production, w1/m763 t005). The page reads `mode` from the location the router has already moved to, not from the route's match, so the box goes over the window, or back, on the click or the Escape, as Render's state change does. On production it moves 12 to 30 ms after the click or the key, in the same frame as the URL, also on the first toggle after a load or a minute's idle (w1/m763 t005, pin `34931b9411e2`).
- **The overlay** is `fixed inset-0 z-50` at the page's background with `p-4`, over the top bar and the sidebar. The w1/m691 "{suffix} is not available" toast still shows over it.
- **The frames draw the maximized overlay** on `?mode=maximize` (both the route's frame and the service layout's), with a disabled Minimize, so a maximized load does not jump. Render's frame ignores `mode`. The frames draw the disabled Maximize at the end of the picker's row and the box at the computed height, in the same frame, so the frame and the page match.
- **The server render** cannot measure, so the box draws Render's rule in CSS (`max(300px, calc(100dvh − N))`) with the top and gap a page with one-line copy has at each width, and the header's two lines where it is narrow (w1/250). Where a language's copy wraps onto other line counts, a direct load's box changes height once, when it is measured after hydration: on production at 390 px it grew 24 px in Korean and 64 px in Chinese, moving only what lies under it (w1/m763 t005). Since w1/198 the header's line holds one height in every language, so only the tab's description still wraps differently: measured locally, the estimate equals the box at 1440 and 390 px in every language but Korean and Chinese at 390 px, where the box grows 24 px. A service with no live release has a third header row at 390 px in German, Spanish, Japanese, Portuguese and Russian (w1/251, § The header), so there its box settles 20 px shorter instead, its centred reason moving 10 px.
- **The Free plan.** The sample terminal is Render's 300 px, down from w1/m693's 430 px box. The refusal a refused caller reads on a Free page is 300 px too, so the two still match. A paid service's refusal keeps the measured box.

Unchanged: REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`, the gateway, MCP and native SSH. An agent session's Terminal (`ShellTerminal fill`) still fills its sheet.

## Free plan (w1/m693)

**Read** 2026-12-03 from Render's public dashboard bundle, without signing in (453 chunks; the entry chunk is still the one § Reconnecting read). Find the code by the names and strings below. **No flag gates any of it:** `ServiceShellStarter`'s only flag is still `shell_local_echo`, the Disk page, the dialog and the sidebar badge read none, and [dashboard-operations.md](dashboard-operations.md) lists none for them. The analytics events they send (`Upsell Upgrade Modal Opened`, `Upsell Upgrade Modal Closed`, `Review Upgrade Options Clicked`, `Upsell Badge Upgrade Link Clicked`) are not part of this.

### The order

`ServiceShellStarter` decides what the Shell page draws, in this order:

1. **The permission.** When the service's `accessShell` permission is anything but `ALLOWED`, the header and "Shell access is limited" (or "Protected environment") with the server's message.
2. **The plan.** When `freeTierPlans` names the plan Free (`plan-srv-012`), the sample terminal under the upgrade dialog, and nothing else: no header and no `ssh` command.
3. **Running.** The terminal (§ Instances).
4. **Otherwise** "The shell is unavailable for suspended services." and "Please resume your service to access the shell."

So a suspended Free service gets the dialog, not the suspended page.

### The sample terminal

A dark block, at least 300 px tall, in the terminal's monospace and white. Its lines start at the top left, and the last one has a pulsing block cursor:

```
==> Welcome to Render Shell.
(blank)
Here are some things you can do with the shell:
 - Remotely interact with your service
 - ...
(blank)
🧑‍🚀 Be careful, astronaut! You are now in a live production environment.
(blank)
{service id}:/#
```

`==>` is green. The prompt is the service's own id.

### The dialog

One component serves the Shell, Disk and One-Off Jobs tabs. Each passes it the feature, its sentence and the tab's name. It is open from the moment the tab renders, and has no closed state.

- **Title:** `Enable ${feature}`, so "Enable Shell Access", "Enable Disk Access" and "Enable One-Off Jobs".
- **Description:** "Upgrade your instance and get more out of Render."
- **Body:** the tab's sentence, then "Upgrading to the **Starter** compute plan also includes:", over a list. Each line has a check icon: Zero downtime, Web shell and SSH access, Persistent Disks, One-off jobs, Scaling.
- **The sentences:** "Shell is not supported for free compute plans.", "Disks are not supported for free compute plans." and "One-off jobs are not supported for free compute plans."
- **Footer:** Cancel, and **Review upgrade options**, a link to the service's `/compute` (a cron job's `/settings#compute`).
- **Leaving:** Cancel, the close button, Escape and a click outside all go to the service's `/events`.

### The sidebar badge

The service sidebar draws the Shell, Disk and One-Off Jobs items' titles through `renderTitle`, which on a Free plan puts a small bolt badge after the title. When the pointer rests on the badge for 600 ms, a popover opens to its right: "[Upgrade your compute plan] to use this feature.", the link going to the service's `/plan`. It stays open until a click elsewhere, Escape, or another badge opening.

### What Starter adds in bex

Each line of the list, checked against bex's Starter plan on 2026-12-03:

| Line | Kept | Evidence |
| --- | --- | --- |
| Zero downtime | yes | Render's [Free instances](https://render.com/docs/free) "spin down" after 15 minutes without traffic, and "Render might restart a Free web service at any time". bex's Free web services hibernate after their idle window the same way, and "Paid tiers are always-on and never auto-hibernate" (`lego/operator/internal/controller/app_controller.go`). A deploy keeps every old instance until its replacement is healthy on every plan (w6/m633), so what Starter adds is the same as on Render: no spin-down. |
| Web shell and SSH access | yes | bex-api refuses a Free service's shell ticket and SSH session: "shell access needs a paid compute plan; Free services have no SSH or shell" (`sshSessionReady`, `lego/backend/internal/apps/service.go`). |
| Persistent Disks | yes | `validateDisk` refuses a disk on Free: "disks require a paid compute plan" (`lego/backend/internal/apps/disks.go`). |
| One-off jobs | yes | A Free service's job is refused: `POST /v1/services/{id}/jobs` answers with a named error on a Free plan (w6/m998). Listing it was held back while one-off jobs were an anti-goal; [w1/204](../../.pm/w1/done/204.md) chose B on 2026-12-10, and w6/m999 t004 restored the line. |
| Scaling | yes | Free is capped at one instance (`maxInstances: 1`, `lego/types/tiers/tiers.yaml`), and autoscaling needs a paid plan. Starter scales up to 100 instances. |

### bex (w1/m693)

- **The Shell** of a Free web service, private service or background worker follows Render's order: a caller the shell decision refuses (`serverActions`' `shell`, w4/726) reads why in the terminal's box, under Render's header and its sentence (§ The header, w1/198), with no dialog. Anyone else gets the sample terminal, Render's 300 px (w1/m763), under the dialog. The dialog opens once that decision has answered, so a refused caller never sees it come and go. The tab's description stays above, as on every service tab. A suspended Free service gets the dialog too. A paid service's Shell, suspended or not, is unchanged.
- **The sample terminal** says "Welcome to bex Shell.", and its lines are translated with the rest of the page. The prompt is the service's id.
- **The dialog** says "get more out of bex.", and lists Render's five lines, One-off jobs among them (w6/m999). Cancel, the close button, Escape and a click outside go to the service's Events, and **Review upgrade options** to its Compute page. It changes nothing by itself: the plan picker asks before it changes a plan.
- **The badge** goes beside Shell, Disk and One-Off Jobs (w6/m999), as Render's `renderTitle` does. Its link opens the service's Compute page, which is where bex's `/plan` lands. It is hidden while the sidebar is collapsed to icons.
- **The loading frames** draw the sample terminal's box for a Free service, from the service's cached read (w3-routine/124), and leave the dialog out: it floats over the page and moves nothing.
- **bex-api is unchanged.** It still refuses a Free service's shell ticket (REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`) and its disk (REST `POST /v1/disks`, GraphQL `addDisk`, MCP `add_disk`), and `TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface` holds every one of them to that.
