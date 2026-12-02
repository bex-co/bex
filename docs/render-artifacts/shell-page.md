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
| What the gateway says | When the instance a ticket names is gone, the gateway gives the reason `instance_gone`, both at connect and when a live session's pod stops. Both count as Render's `instance not found`. | The ticket does not check that the pod exists; the gateway does, once. Render's reconnect reaches the same rule. bex's is [w1/m692](../../.pm/w1/m692/README.md). |
| Text from the URL † | Text that cannot be part of an instance id names none. The `ssh` command names only an instance the server listed. | A link could otherwise put its own words in the toast, or into a command a user copies. |
| The URL † | Also follows a service scaled past one instance, and one that names another instance while the page is open. | The URL always names the instance on screen. Render changes it only when the selection changes. |
| A caller who may not open a shell † | The picker is disabled, and no toast is shown. | Render draws no picker there but still shows the toast, though nothing is connected. |
| The label † | "Instance" beside the picker, which shows the suffix. | As [w4/501](../../.pm/w4/done/501.md) named it. |

Every form of the URL opens its instance: `/services/{id}/shell/{suffix}`, the same with the whole id, Render's `/web/{id}/shell/{suffix}` (and `pserv`, `worker`), and the older `?instance={instance id}`, which is moved into the path. Whatever the URL names is read as an instance of the service in it, so another service's id is only an instance that is not available. Since w4/m736 an instance id ends in Render's 5-character slug, which the picker shows as logs and metrics do. An older or longer form, such as the 20-character id an old link or a stored event carries, opens the listed instance whose id it begins, as the gateway reads it (ADR035 step 5); a shorter form two instances share names neither. The server checks this again: a ticket for another service's instance is refused, and the gateway matches only the service's own pods.

**Filed, not matched here:** the header with its one-line `ssh` command ([w1/198](../../.pm/w1/198.md)); the differences marked †, which are the user's to keep or match ([w1/199](../../.pm/w1/199.md)); why a shell could not open ([w1/174](../../.pm/w1/174.md)); the terminal's size and Maximize ([w1/175](../../.pm/w1/175.md)); and a Free service's dialog ([w1/m693](../../.pm/w1/m693/README.md)).
