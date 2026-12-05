# Render artifact — a service's Shell page

**Captured:** 2026-11-30 from Render's public dashboard bundle (459 chunks, read without signing in, as text), for [w1/m691](../../.pm/w1/blocked/m691/README.md). The entry chunk is the one the item was filed from on 2026-11-26. Chunk hashes change with every Render deploy, so find the code by the names and strings below. Render documents choosing an instance in its [changelog](https://render.com/changelog/ssh-into-a-specific-instance-of-a-scaled-service) (2025-09-11).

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
| What the gateway says | When the instance a ticket names is gone, the gateway gives the reason `instance_gone`, both at connect and when a live session's pod stops. Both count as Render's `instance not found`. | The ticket does not check that the pod exists; the gateway does, once. Render's reconnect reaches the same rule. bex's is [w1/m692](../../.pm/w1/blocked/m692/README.md). |
| Text from the URL † | Text that cannot be part of an instance id names none. The `ssh` command names only an instance the server listed. | A link could otherwise put its own words in the toast, or into a command a user copies. |
| The URL † | Also follows a service scaled past one instance, and one that names another instance while the page is open. | The URL always names the instance on screen. Render changes it only when the selection changes. |
| A caller who may not open a shell † | No toast is shown. As on Render, no picker is drawn; its row stays empty above the refusal. | Render shows the toast though nothing is connected. The row is drawn before the shell decision answers, so keeping it means nothing moves when a refusal arrives. |

Every form of the URL opens its instance: `/services/{id}/shell/{suffix}`, the same with the whole id, Render's `/web/{id}/shell/{suffix}` (and `pserv`, `worker`), and the older `?instance={instance id}`, which is moved into the path. Whatever the URL names is read as an instance of the service in it, so another service's id is only an instance that is not available. Since w4/m736 an instance id ends in Render's 5-character slug, which the picker shows as logs and metrics do. An older or longer form, such as the 20-character id an old link or a stored event carries, opens the listed instance whose id it begins, as the gateway reads it (ADR035 step 5); a shorter form two instances share names neither. The server checks this again: a ticket for another service's instance is refused, and the gateway matches only the service's own pods.

**Matched since (w1/199, 2026-12-05):** the picker's words, as Render's: the button reads "Instance {suffix}", and "Select an instance" is its visually hidden label, in all eight languages, and the route's frame draws the picker alone. The list is read as Render reads it (§ The list): no longer polled, and read again when the tab is shown, at most once every 30 seconds, counted from when the page opened. A caller who may not open a shell gets no picker.

**Filed, not matched here:** the differences marked †, which are the user's to keep or match ([w1/199](../../.pm/w1/blocked/199.md)). The terminal's size and Maximize were matched by [w1/m763](../../.pm/w1/done/m763/README.md) (§ Size and Maximize), and the header with its one-line `ssh` command by [w1/198](../../.pm/w1/done/198.md) (§ The header). A Free service's dialog is § Free plan.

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

### bex

`ShellHeader` (`dashboard/src/features/services/components/shell-header.tsx`) draws "Web Shell" over the line, at the top of the card that holds the terminal (`service-shell-page.tsx`). The route's frame and the service layout's frame draw it with the bar, except before the service's first release goes live (below).

| What bex knows | The line |
| --- | --- |
| The shell decision (`serverActions`' `shell`, w4/726) has not answered yet, or the caller's SSH keys (`SSHKeys`) are loading | Render's bar |
| The decision refuses the caller (denied or blocked) | "Run commands inside your service without setting up SSH." |
| The service's read names an empty `revision`, so no release has gone live yet, and the decision has not answered | That sentence too, as the decision can only refuse (below) |
| The caller has no SSH key | That sentence, then "To make SSH available, add an SSH public key.". The link opens the add-key form in Settings and comes back to this Shell, on its instance (`returnTo`, w2/m66). |
| Anything else, a failed read of the keys included | "SSH command:", the command on the instance the picker shows (w1/m691), and its copy button |

- **A re-check of the decision** (on focus, or the capabilities poll) keeps the line it has. A refusal it returns drops the command.
- **Before the first release goes live** (w1/201), bex-api refuses the shell: `no_running_instance` for a caller who may use it, and the caller's own denial otherwise. The service's read says so first, by an empty `revision`, which the operator sets only once a release serves and never clears. The page then draws the refused card while the decision is awaited: the sentence, the picker's row empty at its height with no Maximize, and the refusal's box with no status bar, a bar where the reason will be, in the page whatever `?mode` says. The route's frame and the service layout's frame draw the same card, from the read or the services list in the cache (`shellAccess`), with the sentence laid out under a bar. Before, the page waited as the full Shell and lost its Maximize, its status bar and, at 390 px, 20 px of its box to the sentence's second line when the refusal arrived, and a frame that knew the revision drew the "Shell access isn't available" card instead, 570 to 590 px shorter at 1440 px. Render's page for such a service opens a terminal that names no instance, and its header's line adds a reason after the sentence (`DEPLOY_NEEDED` or `OFFLINE`), which [w1/251](../../.pm/w1/251.md) asks to match or sign off; bex's refusal was already in place (`d93321f1c3`).
- **A refused caller on a Free service** reads the sentence under the header, over the refusal, as Render's permission branch draws it. Anyone else on Free gets the sample terminal and the dialog, with no header.
- **What is gone:** the "Connect with SSH" card under the terminal, with its description, the line about what ends a session and the "Manage SSH public keys" link, and the Web Shell card's own description and its pointer to that card. A service with no shell keeps its "Shell access isn't available" card (w4/143).
- **Height:** the line is one 20 px line in every state at 1440 px, in all eight languages. With no key it wraps on a phone: at 390 px three lines in six languages and two in Korean and Chinese, so the picker's row and the box move down 40 or 20 px when the keys' answer arrives, and the box shrinks by as much to keep the card at the fold.
- **Render's other reasons** have no bex counterpart. bex's Shell draws the terminal only for a running service with an SSH address, and bex has no services shared from another owner.

Differences, which [w1/250](../../.pm/w1/250.md) asks the user to keep or match:

- **The command keeps one line** at every width, in the terminal's monospace, and scrolls sideways inside itself on a phone, so the line is the bar's height and nothing under it moves when it lands. Render's wraps.
- **The copy button** is bex's own: a check for two seconds and the toast "SSH command copied", with "Copy SSH command" as its accessible name. Render's tooltip says "Copy", then "Copied!".
- **The header sits in a card**, under the tab's heading and description, with a terminal icon before "Web Shell", as every service tab's sections do. Render's is a bare heading over its framed terminal.

Unchanged: the command's text and its instance (w1/m691), REST, GraphQL, MCP, the gateway and native SSH.

## Reconnecting (w1/m692)

**Read** 2026-12-02 from Render's public dashboard bundle, without signing in. Its entry chunk is now `index-cUtRrPdm.js`, which replaced the one above, and the reconnect code is the same in both. `ServiceShellStarter` holds the socket and the retry; the terminal and its status bar are in `index`. No flag gates any of it: the chunk's only flag is still `shell_local_echo`.

### When a session ends

When the socket closes, the session ends only if all three hold. Every other close tries again.

- The shell wrote output in this session.
- Its status frame did not say the container is gone: `cannot exec in a (deleted|stopped) state`, `cannot exec in a stopped container`, `task … not found`, `no running task found` or `container not created: not found`.
- The exit was clean: an exit code other than 137 and 143, or, with no exit code, close code 1000.

So an exit of 137 or 143 (a signal, such as the container stopping) tries again, and so does a close before the shell wrote anything. These end it whatever the socket does:

- A status frame saying the image has no `/bin/sh`: "This image has no /bin/sh, so the shell can't start." (critical). It matches `stat /bin/sh: no such file or directory` and `exec: "/bin/sh": executable file not found`, with the quotes escaped or not (§ Why a shell failed).
- `startShell` failing, which is never tried again. The page shows the error in the terminal's place: "You don't have permission to open a shell for this service." when it is forbidden, and otherwise "We were unable to launch your shell. Try refreshing the page or manually deploying your service again." over `Error: {message}`. `instance not found` moves to another instance instead (§ Instances).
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

### The status bar

It sits under the terminal, inside its frame, and the terminal refits to the space left.

- While a try waits or connects: a spinner and "Reconnecting…", until the new session writes or ends.
- When the session ends: an icon for its tone, the line, and a "Start a new shell" button.
  - "The shell disconnected." (warning), after the last try.
  - "The shell exited." (neutral), a clean exit with no code.
  - "The shell exited with code {n}." (neutral for 0, warning otherwise).
  - "The shell couldn't start." (critical).
  - "This image has no /bin/sh, so the shell can't start." (critical).
- After an end, a key typed into the terminal starts a new shell, as the button does. The key is not sent to it.
- Otherwise there is no bar: not while the first session connects, and not while a shell runs.

### bex (w1/m692)

The service Shell follows every rule above (`ReconnectingShellTerminal` in `dashboard/src/common/components/shell-terminal.tsx`, the rule in `common/lib/shell-reconnect.ts`), except as listed here. bex's gateway sends frames of its own, each read by the rule:

| The gateway sends | Render's rule reads it as | bex |
| --- | --- | --- |
| `exit` other than 137 and 143, after output | a clean exit | ends: "The shell exited." for 0, "The shell exited with code {n}." otherwise |
| `exit` 137 or 143, or any `exit` before output | not clean | tries again |
| a close with no frame | clean only for 1000 after output | the same |
| `error` with `revoked`, `suspended` or `ineligible` | Render ends these through `startShell` or the service's state | ends, with bex's own sentence (w4/m352) |
| `error` with `instance_gone` | the container is gone, and the next try's `startShell` answers `instance not found` | a named instance moves to another at once (§ Instances, w1/m691); a shell that names none tries again |
| `error` with `no_shell` (the image has no `/bin/sh`, w1/174) | the no-`/bin/sh` status frame | ends: "This image has no /bin/sh, so the shell can't start." (critical) |
| `error` with `stream_lost` (the stream failed after the shell wrote output, w1/174) | not clean | tries again; after the fifth try, "The shell disconnected." |
| `error` with `start_failed` (the exec failed before the shell wrote anything, w1/174) | a close before output | tries again; when the fifth try also could not start, "The shell couldn't start." (critical) |
| `error` with `timeout` (the gateway's drain bound), `unverified` (an access check with no answer), a reason it does not know, or no reason (the session limit) | not clean | tries again |
| a refused ticket mint (`createShellSession`) | `startShell` failing | ends, with the mint's reason (w4/506, w4/728), or "The shell couldn't start." when it gives none |

Each try mints a new ticket, so bex-api authorizes it again (`can_view_sensitive`, and Admin in a protected environment), the gateway re-runs `ResolveSSHSession` and spends the ticket's nonce, and the try is a session of its own, with its own audit rows and its own slot under the session limit ([ADR035 § Fail-closed behavior](../ADR035-ssh.md#fail-closed-behavior)). bex's gateway pings the browser every 50 s, where Render's browser sends its keep-alive.

Differences, which [w1/203](../../.pm/w1/203.md) asks the user to keep or match:

- **The bar is always there.** It also says "Connecting to a running instance…" and "Connected", which bex said above the terminal before. Render shows its bar only while it reconnects or after an end, and a spinner at the cursor while a shell starts. The bar keeps its height, so neither the terminal nor the page moves when a status comes or goes.
- **"Connected" shows once the shell writes,** as Render's bar clears then, not when the socket opens: the gateway can still refuse after that.
- **A refused mint shows in the bar,** with its reason and "Start a new shell", under the terminal. Render puts its error page in the terminal's place, with no button.
- **bex's named ends keep their sentences** (w4/m352), and a key typed after one does not start a new shell. Render's pages for those cases have no terminal to type into.
- **A refused ticket with no reason of its own** says "The shell couldn't start.", the line Render shows when `startShell` answers nothing, not its longer sentence for a failed `startShell`.
- **On a phone** (narrower than 640 px), "Start a new shell" shows only its icon, with its label as its accessible name and tooltip, so an end line keeps room beside it.

**The bar's height** (w1/200) is fixed, which the first difference above calls for: 49 px with a mouse from 1024 px wide, and 61 px otherwise, for the 44 px touch button, border included, in every state and in the route's frames. It holds two lines beside the button. A longer line is clamped there with an ellipsis, and its tooltip and assistive technology read all of it. Render's bar grows with its line instead, and its terminal refits. Measured locally on 2026-12-05 at 390 px, the clamped lines take three or four: a session ended by a suspension (all languages but Chinese) or by a plan or type change (all), the browser shell not enabled (all but Chinese), a ticket refused with bex-api's English reason, and the no-`/bin/sh` line in German, Portuguese and Russian. Every other line takes one or two, and at 1440 px every line takes one.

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

The Shell follows every rule above (the rule in `dashboard/src/common/hooks/use-shell-box-height.ts`, the box in `common/components/shell-frame.tsx`, the button in `common/components/maximize-button.tsx`, the panel in `features/services/components/web-shell-panel.tsx`), except as listed here. Each difference keeps Render's behaviour where bex's page has a counterpart, and is a decision reported with the milestone. [w1/235](../../.pm/w1/235.md) asks the user to keep or match the gap, the phone's icon, the divider and the frames' overlay:

- **The gap under the box.** bex's terminal sits in the Web Shell card, whose padding is under it. The box grows until the card's bottom sits at the window's bottom less the page's bottom padding (24 px, or 16 px below 640 px), so the card is not sliced at the fold: 45 px under the box at 1440 px, 37 px at 390, where Render leaves 96. What sits under the box is measured (`data-shell-card`). Until w1/198 that was also a line pointing to the SSH command, and an SSH card followed the Web Shell card; since then the header above the terminal holds the command (§ The header), and nothing follows the box in its card. The box measures its top with the page unscrolled, as the logs' panel does, so a scrolled page computes the same; Render's `max` only matters for a scrolled terminal.
- **What is watched.** The window's `resize`, and a `ResizeObserver` on the page's content rather than on the terminal's container, so a description that wraps anew above the box moves it too. Both are debounced 100 ms. A toggle measures at once, before the first paint, and the terminal refits on the next frame and takes focus.
- **The status bar.** The box is w1/m692's: the terminal over its always-present status bar (§ Reconnecting, [w1/203](../../.pm/w1/203.md)). The rule sizes the whole box, and the terminal refits to what the bar leaves. The bar's height is fixed (w1/200, § Reconnecting), so the terminal changes size only with the box.
- **On a phone** (narrower than 640 px), the button shows only its icon, with its label as its accessible name and tooltip, as "Start a new shell" does (§ Reconnecting), so "Instance", the picker and the button keep one row at 360 px. The picker gives way to the button there; "Instance" keeps its word. Render shows the label at every width.
- **No divider.** The picker's row sits 12 px above the box with no `border-t`, as it did before this change.
- **The words.** "Maximize" is the logs' `logs.maximize`; "Minimize" is Render's word, a new key (`services.shellMinimize`) in eight languages. The log explorers keep their icon button, its `M` key and "Exit full screen" (w9/003): one `MaximizeButton` serves both.
- **Where no terminal can open,** the button is not drawn: the refusal in the terminal's place (w4/726), and a refused ticket mint (§ Reconnecting: bex shows that in the status bar, with "Start a new shell", where Render shows an error page). A refused mint while maximized brings the box back into the page, with the reason in its bar; "Start a new shell" tries again and the box goes back over the window. While the panel waits for the shell decision or the instance list, Maximize is drawn disabled.
- **The toggle shows at once.** bex writes `mode` through a router navigation with a replace, which waits for the root's session read whenever its one-minute memo has lapsed (250 to 640 ms on production, w1/m763 t005). The page reads `mode` from the location the router has already moved to, not from the route's match, so the box goes over the window, or back, on the click or the Escape, as Render's state change does. On production it moves 12 to 30 ms after the click or the key, in the same frame as the URL, also on the first toggle after a load or a minute's idle (w1/m763 t005, pin `34931b9411e2`).
- **The overlay** is `fixed inset-0 z-50` at the page's background with `p-4`, over the top bar and the sidebar. The w1/m691 "{suffix} is not available" toast still shows over it.
- **The frames draw the maximized overlay** on `?mode=maximize` (both the route's frame and the service layout's), with a disabled Minimize, so a maximized load does not jump. Render's frame ignores `mode`. The frames draw the disabled Maximize at the end of the picker's row and the box at the computed height, in the same marked card, so the frame and the page match.
- **The server render** cannot measure, so the box draws Render's rule in CSS (`max(300px, calc(100dvh − N))`) with the top and gap a page with one-line copy has at each width. Where a language's copy wraps onto other line counts, a direct load's box changes height once, when it is measured after hydration: on production at 390 px it grew 24 px in Korean and 64 px in Chinese, moving only what lies under it (w1/m763 t005). Since w1/198 the header's line is the one-line bar in every language, so only the tab's description still wraps differently: measured locally, the estimate equals the box at 1440 and 390 px in every language but Korean and Chinese at 390 px, where the box grows 24 px.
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
| One-off jobs | **no** | One-off jobs are an anti-goal ([`.pm/DO_NOT_DO.md`](../../.pm/DO_NOT_DO.md), "One-off jobs … and ephemeral shell instances"), so bex has none on any plan. Listing it would promise a feature bex will not ship. [ADR018's SSH row](../ADR018/services-lifecycle.md) records the divergence for the user's sign-off. |
| Scaling | yes | Free is capped at one instance (`maxInstances: 1`, `lego/types/tiers/tiers.yaml`), and autoscaling needs a paid plan. Starter scales up to 100 instances. |

### bex (w1/m693)

- **The Shell** of a Free web service, private service or background worker follows Render's order: a caller the shell decision refuses (`serverActions`' `shell`, w4/726) reads why in the terminal's box, under Render's header and its sentence (§ The header, w1/198), with no dialog. Anyone else gets the sample terminal, Render's 300 px (w1/m763), under the dialog. The dialog opens once that decision has answered, so a refused caller never sees it come and go. The tab's description stays above, as on every service tab. A suspended Free service gets the dialog too. A paid service's Shell, suspended or not, is unchanged.
- **The sample terminal** says "Welcome to bex Shell.", and its lines are translated with the rest of the page. The prompt is the service's id.
- **The dialog** says "get more out of bex.", and leaves out One-off jobs (above). Cancel, the close button, Escape and a click outside go to the service's Events, and **Review upgrade options** to its Compute page. It changes nothing by itself: the plan picker asks before it changes a plan.
- **The badge** goes beside Shell and Disk only, since bex has no Jobs item. Its link opens the service's Compute page, which is where bex's `/plan` lands. It is hidden while the sidebar is collapsed to icons.
- **The loading frames** draw the sample terminal's box for a Free service, from the service's cached read (w3/124), and leave the dialog out: it floats over the page and moves nothing.
- **bex-api is unchanged.** It still refuses a Free service's shell ticket (REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`) and its disk (REST `POST /v1/disks`, GraphQL `addDisk`, MCP `add_disk`), and `TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface` holds every one of them to that.
