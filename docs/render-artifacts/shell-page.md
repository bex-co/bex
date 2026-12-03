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

The Shell follows every rule above (`use-shell-instance.ts`, `lib/shell-instance.ts`, `web-shell-panel.tsx`), except as listed here. [w1/199](../../.pm/w1/199.md) asks the user about the rows marked †.

| Point | bex | Why |
| --- | --- | --- |
| What counts as running † | `serviceInstances`' `acceptsShell`: a Ready pod of the release that serves, the rule the SSH gateway applies. | During a deploy the new release's pods are Ready before they serve, and bex lists newest first. The gateway refuses them ([ADR035 § Sessions across a deploy](../ADR035-ssh.md#sessions-across-a-deploy-w4m352)), so Render's filter alone would open each Shell on one refused instance after another. |
| Keeping the selected instance † | It is kept while its pod is listed, even if it stops accepting a shell. The gateway decides when a live session ends. | bex's "running" also needs a passing health check. One failed check must not end a session that its pod still serves. |
| When the list is read † | On load, when the picker opens, after an instance is found gone, and every 25 seconds while the tab is visible. Nothing extra is read when the tab is shown again. | bex's pages poll (`RESOURCE_POLL_INTERVAL_MS`). A change therefore shows sooner than on Render. So does Render's move from a shell that names no instance, such as one opened after a failed first read, to the first instance in the list, which starts a new session. |
| What the gateway says | When the instance a ticket names is gone, the gateway gives the reason `instance_gone`, both at connect and when a live session's pod stops. Both count as Render's `instance not found`. | The ticket does not check that the pod exists; the gateway does, once. Render's reconnect reaches the same rule. bex's is [w1/m692](../../.pm/w1/blocked/m692/README.md). |
| Text from the URL † | Text that cannot be part of an instance id names none. The `ssh` command names only an instance the server listed. | A link could otherwise put its own words in the toast, or into a command a user copies. |
| The URL † | Also follows a service scaled past one instance, and one that names another instance while the page is open. | The URL always names the instance on screen. Render changes it only when the selection changes. |
| A caller who may not open a shell † | The picker is disabled, and no toast is shown. | Render draws no picker there but still shows the toast, though nothing is connected. |
| The label † | "Instance" beside the picker, which shows the suffix. | As [w4/501](../../.pm/w4/done/501.md) named it. |

Every form of the URL opens its instance: `/services/{id}/shell/{suffix}`, the same with the whole id, Render's `/web/{id}/shell/{suffix}` (and `pserv`, `worker`), and the older `?instance={instance id}`, which is moved into the path. Whatever the URL names is read as an instance of the service in it, so another service's id is only an instance that is not available. Since w4/m736 an instance id ends in Render's 5-character slug, which the picker shows as logs and metrics do. An older or longer form, such as the 20-character id an old link or a stored event carries, opens the listed instance whose id it begins, as the gateway reads it (ADR035 step 5); a shorter form two instances share names neither. The server checks this again: a ticket for another service's instance is refused, and the gateway matches only the service's own pods.

**Filed, not matched here:** the header with its one-line `ssh` command ([w1/198](../../.pm/w1/198.md)); the differences marked †, which are the user's to keep or match ([w1/199](../../.pm/w1/199.md)); why a shell could not open ([w1/174](../../.pm/w1/174.md)); the terminal's size and Maximize ([w1/175](../../.pm/w1/175.md)); and a Free service's dialog ([w1/m693](../../.pm/w1/m693/README.md)).

## Reconnecting (w1/m692)

**Read** 2026-12-02 from Render's public dashboard bundle, without signing in. Its entry chunk is now `index-cUtRrPdm.js`, which replaced the one above, and the reconnect code is the same in both. `ServiceShellStarter` holds the socket and the retry; the terminal and its status bar are in `index`. No flag gates any of it: the chunk's only flag is still `shell_local_echo`.

### When a session ends

When the socket closes, the session ends only if all three hold. Every other close tries again.

- The shell wrote output in this session.
- Its status frame did not say the container is gone: `cannot exec in a (deleted|stopped) state`, `cannot exec in a stopped container`, `task … not found`, `no running task found` or `container not created: not found`.
- The exit was clean: an exit code other than 137 and 143, or, with no exit code, close code 1000.

So an exit of 137 or 143 (a signal, such as the container stopping) tries again, and so does a close before the shell wrote anything. These end it whatever the socket does:

- A status frame saying the image has no `/bin/sh`: "This image has no /bin/sh, so the shell can't start." ([w1/174](../../.pm/w1/174.md)).
- `startShell` failing, which is never tried again. The page shows the error in the terminal's place: "You don't have permission to open a shell for this service." when it is forbidden, and otherwise "We were unable to launch your shell. Try refreshing the page or manually deploying your service again." over `Error: {message}`. `instance not found` moves to another instance instead (§ Instances).
- `startShell` answering nothing: "The shell couldn't start."
- A suspended service, or one on a free plan, shows its own page instead of the shell, from the service's state.

### The retry

- Up to 5 tries. Try n, counted from 0, waits min(1 s × 2ⁿ, 30 s): 1, 2, 4, 8 and 16 s. The close after the fifth ends the session with "The shell disconnected."
- Each try calls `startShell` again and opens a new socket.
- A try that comes due while the tab is hidden (`document.visibilityState`) waits until the tab is shown, then runs.
- Any key typed into the terminal resets the count, and so does "Start a new shell". A connection that opens does not.
- The terminal and its scrollback stay across tries and restarts. Before a new session it leaves the alternate screen, turns mouse reporting off, soft-resets (`\x1b[?1047l`, `\x1b[?1000l` … `\x1b[!p`) and starts a new line, so a shell that dropped inside a full-screen program comes back clean.
- Each socket sends a keep-alive every 30 seconds.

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
| `error` with `timeout` (the gateway's drain bound), `unverified` (an access check with no answer), a reason it does not know, or no reason (a start failure, a lost stream, the session limit) | not clean | tries again |
| a refused ticket mint (`createShellSession`) | `startShell` failing | ends, with the mint's reason (w4/506, w4/728), or "The shell couldn't start." when it gives none |

Each try mints a new ticket, so bex-api authorizes it again (`can_view_sensitive`, and Admin in a protected environment), the gateway re-runs `ResolveSSHSession` and spends the ticket's nonce, and the try is a session of its own, with its own audit rows and its own slot under the session limit ([ADR035 § Fail-closed behavior](../ADR035-ssh.md#fail-closed-behavior)). bex's gateway pings the browser every 50 s, where Render's browser sends its keep-alive.

Differences, which [w1/203](../../.pm/w1/203.md) asks the user to keep or match:

- **The bar is always there.** It also says "Connecting to a running instance…" and "Connected", which bex said above the terminal before. Render shows its bar only while it reconnects or after an end, and a spinner at the cursor while a shell starts. The bar keeps its height, so neither the terminal nor the page moves when a status comes or goes.
- **"Connected" shows once the shell writes,** as Render's bar clears then, not when the socket opens: the gateway can still refuse after that.
- **A refused mint shows in the bar,** with its reason and "Start a new shell", under the terminal. Render puts its error page in the terminal's place, with no button.
- **bex's named ends keep their sentences** (w4/m352), and a key typed after one does not start a new shell. Render's pages for those cases have no terminal to type into.
- **A refused ticket with no reason of its own** says "The shell couldn't start.", the line Render shows when `startShell` answers nothing, not its longer sentence for a failed `startShell`.
- **On a phone** (narrower than 640 px), "Start a new shell" shows only its icon, with its label as its accessible name and tooltip, so an end line keeps room beside it.

**Filed, not matched here:** keys typed while a session connects are dropped, where Render's terminal sends them once the shell writes ([w1/202](../../.pm/w1/202.md)); the no-`/bin/sh` line and why a start failed ([w1/174](../../.pm/w1/174.md)).
