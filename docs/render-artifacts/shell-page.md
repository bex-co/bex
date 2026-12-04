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

**Filed, not matched here:** the header with its one-line `ssh` command ([w1/198](../../.pm/w1/198.md)); the differences marked †, which are the user's to keep or match ([w1/199](../../.pm/w1/199.md)); and the terminal's size and Maximize ([w1/m763](../../.pm/w1/m763/README.md)). A Free service's dialog is § Free plan.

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

**Filed, not matched here:** keys typed while a session connects are dropped, where Render's terminal sends them once the shell writes ([w1/202](../../.pm/w1/202.md)).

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

- **The Shell** of a Free web service, private service or background worker follows Render's order: a caller the shell decision refuses (`serverActions`' `shell`, w4/726) reads why in the terminal's box, with no dialog. Anyone else gets the sample terminal, in the box the Web Shell draws (430 px, w1/m692), under the dialog. The dialog opens once that decision has answered, so a refused caller never sees it come and go. The tab's description stays above, as on every service tab. A suspended Free service gets the dialog too. A paid service's Shell, suspended or not, is unchanged.
- **The sample terminal** says "Welcome to bex Shell.", and its lines are translated with the rest of the page. The prompt is the service's id.
- **The dialog** says "get more out of bex.", and leaves out One-off jobs (above). Cancel, the close button, Escape and a click outside go to the service's Events, and **Review upgrade options** to its Compute page. It changes nothing by itself: the plan picker asks before it changes a plan.
- **The badge** goes beside Shell and Disk only, since bex has no Jobs item. Its link opens the service's Compute page, which is where bex's `/plan` lands. It is hidden while the sidebar is collapsed to icons.
- **The loading frames** draw the sample terminal's box for a Free service, from the service's cached read (w3/124), and leave the dialog out: it floats over the page and moves nothing.
- **bex-api is unchanged.** It still refuses a Free service's shell ticket (REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`) and its disk (REST `POST /v1/disks`, GraphQL `addDisk`, MCP `add_disk`), and `TestFreeServiceGetsNoShellTicketOrDiskOnAnySurface` holds every one of them to that.
