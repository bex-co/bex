# w37 · m1150 — A tenant or sandbox server joining or leaving cuts no edge connection

**Worker:** worker37 **Goal:** the edge load balancer `bex-traefik` targets only the servers that can run an edge pod, the platform pool's, so a tenant, build or sandbox server coming or going leaves its target set alone. Today every such change reloads the load balancer, and 300 s later every connection older than the change is closed, on all three edge pods at once: 53 times in the 7 days to 2026-12-28. **Status:** done (2026-12-30: t003's walk held long connections through the edge across a `bex-sandbox` server's creation and deletion, and the load balancer reset at neither)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The node fence labels the platform pool's servers `bex.co/edge=true` — **DONE** | 2h | — |
| [t002](done/t002.md) | The load balancer targets only the labelled servers, with no moment without a target — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Live check: long connections outlast a tenant server's change — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t001, t002 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t001, t002 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t003, t004, t005 |

Total: **6 tasks, ~5h45m**, plus the waits for t001's deploy and for a server change during t003.

## Why the load balancer cuts (measured 2026-12-28, read-only)

Read from Hetzner's API (the load balancer, its actions, its `open_connections` and `connections_per_second` metrics at full resolution in one-hour windows from 2026-12-21, the project's servers) and from the cluster (nodes, Machines, the edge pods' access logs, the hcloud CCM's log).

- **Every change to the target set reloads the load balancer.**
  - Its targets come from one label selector, `caph-cluster-bex=owned,machine_type=worker`, with `use_private_ip` (`hcloud_load_balancer_target.traefik_workers`, `infra/terraform/main.tf`). On 2026-12-28 it matched 17 servers. The three platform servers passed the health checks; the other 14 are `unhealthy` (`externalTrafficPolicy: Local`).
  - Within 6 to 33 s of a server joining or leaving the selector, `open_connections` falls to 0–3 and then counts only connections opened since. That held for the new sandbox server created at 04:40:27Z (74 → 0 between 04:40:32Z and 04:40:34Z) and for the old one deleted at 04:44:30Z (31 → 0 at 04:44:42Z). It held for the tenant servers created on 2026-12-27 at 10:12:31Z, 10:18:28Z, 10:57:44Z and 23:39:02Z, and on 2026-12-22 at 01:12:54Z and 01:15:58Z.
  - Changes outside the target set reset nothing. The three control-plane servers created from 03:31:45Z on 2026-12-28 carry `machine_type=control_plane`. The edge roll of 04:13:36Z to 04:15:47Z kept every target's health as it was.
  - Hetzner records no action for these changes (`GET /v1/load_balancers/{id}/actions` lists nothing after 2026-12-18's `add_target`). The reload follows the selector's own re-evaluation.
- **The old configuration's connections are closed 300 s later.**
  - w37/063's eight connections, all opened at 04:16:05Z, ended at 04:45:32.3Z. That is 298–300 s after the reset of 04:40:33Z, which the new sandbox server's creation caused. The deletion at 04:44:30Z, 62 s before the cut, was not its cause.
  - Over the 53 resets from 2026-12-21 to 2026-12-28, open connections jump by a median of 12 between 290 s and 310 s after the reset, in 44 of 53 cases: the clients that were cut reconnect. At 240, 270, 360, 420 and 480 s the median jump is −1 to 3.
  - Hetzner documents neither the reload nor the 300 s.
- **Not the cause.**
  - The hcloud CCM manages no load balancer here. The cluster has no `LoadBalancer` Service, the CCM's log since 03:40Z holds only the new node's initialization, and its route controller is off ("cloud provider does not support routes").
  - The target type and `use_private_ip` only decide how membership follows the servers' labels.
  - A target's health changing does not reload the load balancer.
- **CAPH cannot label a pool.** CAPH v1.1.7 gives every worker server the same three labels, `caph-cluster-bex=owned`, `machine.caph-name=<machine>` and `machine_type=worker` (`createLabels`, `pkg/services/hcloud/server/server.go`). It sets them only at creation. Its `HCloudMachineTemplate` has no labels field, in v1.1.7 or on upstream `main`. So no selector today tells a platform server from a tenant one.
- **The cap.** `lb11` allows 25 targets (`GET /v1/load_balancer_types`). The pools' autoscaler maxima add up to about 24 workers before a roll's surge, so the broad selector also nears the cap as the tenant pools grow.

## The change

- **t001.** The node fence adds `bex.co/edge=true` to the server behind each Machine of the `bex-platform` pool. The fence already holds CAPH's Hetzner token and may reach only `api.hetzner.cloud` ([ADR127](../../../../docs/ADR127-security-review-node-fence.md) F8).
  - The pool comes from the Machine, not the Node. A kubelet may set `bex.co/pool` on its own Node, so a tenant node could otherwise make itself a target.
  - Hetzner's `PUT /servers/{id}` replaces the whole label set. The fence reads the server's labels and writes them back with the one label added. It never touches another server and never removes a label.
- **t002.** The target's selector becomes `caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true`, once all three platform servers carry the label.
  - The provider's `label_selector` is `ForceNew` (`internal/loadbalancertarget/resource.go` in terraform-provider-hcloud). A plain edit would delete the target before adding the new one, leaving the edge with no target in between.
  - t002 adds the narrow target first and removes the broad one in a later apply, if Hetzner accepts two selectors that share servers. If it refuses, the cutover's gap (seconds, one reload) is the user's decision, and the item parks with it.
- **What stays.** A platform server's own change still reloads the load balancer and cuts every connection older than it, 300 s later. A platform server changes only in a platform roll or a failed node's replacement, and both also move an edge pod.

## Definition of done

1. `GET /v1/load_balancers/{id}` for `bex-traefik` lists as targets exactly the servers of the `bex-platform` Machines (three), each healthy on all five listeners.
2. On production, a tenant, build or sandbox server is created and one is deleted, and the load balancer's `open_connections` shows no reset at either change. Across them, a pinged WebSocket, a dripping answer and a `/hang` request are held through the edge to a disposable Free web service in `bex-canary`, and each is still open 300 s after each change.
3. A test shows that the fence labels a platform Machine's server and keeps CAPH's labels. It leaves a tenant Machine's server alone, including one whose Node claims `bex.co/pool=platform`. It fails with the label write reverted.
4. The docs record the change:
   - [ADR002](../../../../docs/ADR002-architecture.md)'s edge section, which today names an "autoscaling-safe worker label selector";
   - [the node-fence runbook](../../../../docs/runbooks/node-fence.md) and ADR127, for the fence's new write;
   - [ADR022](../../../../docs/ADR022-tenant-isolation.md), for the cut that remains.

## Source + Goal linkage

- **Source:** [w37/074](../074.md), filed 2026-12-28 from [w37/063](../../blocked/063.md)'s walk, which the load balancer cut at 1,767 s. The walk's eight connections and two other long WebSockets through the edge ended in the same second.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). On Render a connection ends with its instance, its edge's release, the app or the client. This load balancer carries every `*.onbex.co` host and custom domain, SSH, and external Postgres and Key Value connections.
- **Expected outcome:** autoscaling, node replacements and sandbox churn no longer cut long-lived connections. Those cuts came about 7 times a day: WebSockets, long answers, uploads, SSH sessions and external database connections, for every tenant at once.
- **Why now:** w37/063's 100-minute walk and w37/m1148's 6,600 s trickle are parked behind cuts like this, and a walk cannot dodge the server changes of seven pools.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard surface changes. t003 checks the live edge against Render's behavior instead.

## Unblocked 2026-12-28

- **Affected:** w37/m1150/t001, t002, t003.
- **Source:** verified evidence. The pin gate cleared by itself: production's pin `b7bae1633e48` (`3a3f8c5341`) carries `8c363475cc`.
- **Finding (read-only, 12:38Z):**
  - `GET /v1/servers?label_selector=caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true` lists exactly 181476546, 181476561 and 181476562. These are the servers behind the three `bex-platform` Machines (`hcloud://…` in their `spec.providerID`), and each still carries CAPH's three labels. None of the other 14 workers carries the label.
  - The fence runs with `BEX_NODE_FENCE_EDGE_POOL=bex-platform` and logged `labelled the server an edge target` once per Machine at 08:41:21Z.
  - `bex-traefik` (lb11) still has its one broad target, 17 servers: the three platform servers healthy on all five listeners, the other 14 unhealthy.
- **Next:** t002's one-push cutover with `create_before_destroy`, as its Research section says. It parks for the user only if Hetzner refuses the overlapping target. Then t003's live walk.
- **2026-12-28, 13:19Z: the cutover.** `f9e6ee5f7a`'s apply added the narrow target beside the broad one (Hetzner accepts two selectors that share servers), waited 6 s for the new target's own health checks, and removed the broad one. The edge was never without a healthy target, and it answered every probe ([t002](done/t002.md#result-2026-12-28)).

## Parked 2026-12-28: no server changed during the walk

- **What holds.** Since `f9e6ee5f7a`'s apply, the edge targets only the three `bex-platform` servers, each healthy on all five listeners, and the daily drift plan is clean ([t002](done/t002.md#result-2026-12-28)). The docs record the change: ADR002, the node-fence runbook, ADR127 and ADR022.
- **What waits.** The second part of the definition of done, [t003](done/t003.md)'s walk. A walk from 13:25Z to 16:41Z saw no server created or deleted. The tenant pools now hold fixed sizes, except `bex-tenant-0-overflow` (0 to 3), `bex-tenant-xl` (0 to 4) and `bex-tenant-xxl` (0 to 2), and the autoscaler reported no activity. A change now comes from an autoscaler step, a MachineHealthCheck remediation or a template change on `main`. None of those was due.
- **Gate.** `date gate: 2026-12-29T00:00Z`, which only spaces the retry. Then the walk t003 names, held until 300 s after one non-platform server's creation and one's deletion. A worker may wait for them, or use a pool change already due on `main`. Then w37/m1150/t006.


## Unblocked 2026-12-29: the date gate passed, and no server change is due

- **Affected:** w37/m1150/t003 and w37/m1150/t006.
- **Source:** verified evidence, read-only, 00:10Z to 00:30Z. The date gate, 2026-12-29T00:00Z, has passed.
- **Finding.**
  - `bex-traefik`'s one target, `caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true`, lists 181476546, 181476561 and 181476562, each healthy on all five listeners: the definition of done's first part still holds.
  - The project holds the same 20 servers as the walk of 2026-12-28. Hetzner's newest server action is the deletion of 183342948 at 2026-12-28T09:38:57Z, before the cutover. The autoscaler logged no scale-up or scale-down in its pod's whole log (since 2026-12-27T23:38Z), and every pool it may shrink sits at its minimum.
  - `app-cluster.yml` applied the Cluster API overlay four times after the walk (21:35Z, 22:15Z, 22:34Z and 23:52Z on 2026-12-28) and rolled no pool: every MachineDeployment still names the same templates, and an edit inside a template reaches only new Machines.
  - The `cx-return` CronJob (06:17Z daily) probes with a server that carries only `bex.co/stock-probe`, in neither selector, and the pool it may move, `bex-tenant-0-overflow`, has 0 replicas. No open item plans a tenant, build or sandbox roll: w33/041's templates were applied with no restart, and w4/806, w21/m616 and w4/m717 wait for the user.
- **Remaining gate:** a non-platform server change, which now comes only from the cluster's own autoscaling or remediation. The worker holds the walk's connections and waits for one for a few hours, creating and deleting no server itself. If none comes, the item parks again with a checkable gate.
- **Next:** [t003](done/t003.md)'s walk, then w37/m1150/t006.

## Parked again 2026-12-29: no server changed in the walk's 3 h 50 min

- **What holds.** The edge still targets only the three `bex-platform` servers, each healthy on all five listeners. A walk from 00:18:50Z to 04:09:02Z held WebSockets, `/drip` and `/hang` through the edge, and `open_connections` never reset ([t003](done/t003.md#progress)).
- **What waits.** No non-platform server was created or deleted during the walk, so the definition of done's second part is still unchecked. Since `bex-tenant-0` was fixed at eight servers on 2026-12-27, the cluster's own lasting non-platform changes have been two:
  - the sandbox server's replacement at 04:40Z and 04:44Z on 2026-12-28, for a template change on `main`;
  - one server that lived from 09:21:14Z to 09:38:57Z on 2026-12-28.
- **When changes come.** The one server since then that no roll made came in the European morning, and so did four servers on 2026-12-23, each created and deleted again between 05:33Z and 09:21Z. Other changes in the ten days of actions Hetzner lists came at all hours.
- **The edge rolled three times during the walk.** Argo rolled it at 02:20Z, 03:06Z and 03:22Z, each time for an edge change on `main`. Every roll ended its old pods' connections ([w37/m1149](../../blocked/m1149/README.md)'s cut). A change's check counts only connections opened after the edge's newest roll.
- **Gate.** `date gate: 2026-12-29T08:00Z`, so the next walk covers the European morning. A worker then does three things:
  1. Reads Hetzner's server actions since 2026-12-29T04:09Z. Any non-platform creation or deletion since then settles the metric half if `open_connections` shows no reset at it.
  2. Walks as t003 names, from 08:00Z for a few hours, creating and deleting no server itself.
  3. Closes with w37/m1150/t006 once a creation and a deletion have both been held, or parks again with the next morning's date gate if no server changes.

## Unblocked 2026-12-29, 10:35Z: five sandbox servers came and went in the morning

- **Affected:** w37/m1150/t003 and w37/m1150/t006.
- **Source:** verified evidence, read-only, 10:28Z to 10:35Z. The date gate, 2026-12-29T08:00Z, has passed.
- **Finding.**
  - Hetzner's server actions since 04:09Z list five servers, each created and deleted again within 33 s: 183524093 (07:01:55Z to 07:02:27Z), 183524198 (07:02:35Z to 07:03:02Z), 183524282 (07:03:14Z to 07:03:42Z), 183533823 (08:18:53Z to 08:19:26Z) and 183533875 (created 08:19:30Z, its create and start ending in error, deleted by 08:19:53Z). All five were `bex-sandbox` servers. w4/m1209/t003 scaled that pool to two at 06:04Z for a new sandbox node, and Hetzner refused a cx53 in fsn1 until the pool went back to one at 08:24:27Z. CAPH created these five for Machines that `scripts/ops/wait-capi-rollout.sh` was already deleting: CAPH logged `BootState changed` for a `bex-sandbox-pjr7k-*` HCloudMachine at each creation, and Cluster API created 171 such Machines.
  - `open_connections` reset at none of the ten changes. From 06:50Z to 07:20Z it stayed between 62 and 243, and from 08:10Z to 08:40Z between 41 and 114; Hetzner's series moves every 30 s. Before the cutover, every such change took it to 0–3 within 6 to 33 s. The 41 at 08:23:42Z came 75 s after the edge roll's new pods at 08:22:27Z, which is [w37/m1149](../../blocked/m1149/README.md)'s drain.
  - No walk was open across them: the last one ended at 04:09Z. So these ten changes settle the metric half only, and the held connections of the definition of done's second part are still to show.
  - The edge rolled eight times since 04:09Z, at 04:20:46Z, 05:12:44Z, 07:43:08Z, 08:22:27Z, 09:10:47Z, 09:38:25Z, 10:20:31Z and 10:26:52Z.
- **The next change due.** w4/m1209 tries the sandbox node again from its date gate, 2026-12-29T14:05Z. That adds a `bex-sandbox` server and later deletes the old one, or repeats the morning's create-and-delete cycles if Hetzner still has no cx53.
- **Next:** [t003](done/t003.md)'s walk from 10:37Z, held until 300 s after one non-platform server's creation and one's deletion, creating and deleting no server itself. Then w37/m1150/t006, or a park with a checkable gate if no server changes.

## Parked again 2026-12-29: no server changed in the walk of 10:37Z to 15:35Z

- **What holds.** The edge still targets only the three `bex-platform` servers, each healthy on all five listeners. The ten sandbox server changes of 07:01Z to 08:19Z reset `open_connections` at none of them (above). A third walk, from 10:37:48Z to 15:35:43Z, held WebSockets, `/drip` and `/hang` through the edge, and `open_connections` never reset: it stayed between 52 and 308 ([t003](done/t003.md#progress)).
- **What waits.** The held connections of the definition of done's second part. During the walk no server was created or deleted. w4/m1209/t003 scaled `bex-sandbox` to two again at 14:07Z, and Cluster API made 111 Machines until 15:23Z, but Hetzner placed no cx53 in fsn1, so no server came. The pool is back to one.
- **The edge rolled eight times during the walk**, at 11:20Z, 11:24Z, 12:27Z, 12:52Z, 13:08Z, 13:21Z, 14:08Z and 15:04Z. Each roll ended its old pods' connections 60 to 100 s later, which is [w37/m1149](../../blocked/m1149/README.md)'s cut.
- **The next change due.** w4/m1209 tries the sandbox node a third time from its date gate, 2026-12-30T03:00Z. Its new server, or a create-and-delete cycle like 07:01Z's, is a non-platform server change.
- **Gate.** `date gate: 2026-12-30T02:30Z`, so a walk is open before w4/m1209's third try. A worker then does three things:
  1. Reads Hetzner's server actions since 2026-12-29T15:35Z. A non-platform creation or deletion since then settles the metric half if `open_connections` shows no reset at it.
  2. Walks as t003 names, from 02:30Z for a few hours, creating and deleting no server itself. A connection counts only if it opened after the edge's newest roll.
  3. Closes with w37/m1150/t006 once a creation and a deletion have both been held. Otherwise it parks again with the date of the next change due.

## Unblocked 2026-12-30, 02:57Z: the date gate passed, and no server changed since 15:35Z

- **Affected:** w37/m1150/t003 and w37/m1150/t006.
- **Source:** verified evidence, read-only, 02:55Z to 02:59Z. The date gate, 2026-12-30T02:30Z, has passed.
- **Finding.**
  - `bex-traefik`'s one target, `caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true`, lists 181476546, 181476561 and 181476562, each healthy on all five listeners.
  - Hetzner's server actions (`GET /v1/servers/actions?sort=started:desc`) list none after the deletion of 183533875 at 2026-12-29T08:19:30Z, so no non-platform server was created or deleted since 15:35Z, and there is no new change for the metric half. The project holds the same 20 servers.
  - Every MachineDeployment sits at its size: `bex-sandbox` at one, w4/m1209's third try not yet started. The edge's newest roll made its pods at 02:38:53Z.
- **Remaining gate:** a non-platform server change while a walk is open. It stays in `blocked/` until one has been held.
- **Next:** t003's walk from 02:58Z, held across w4/m1209's third try, creating and deleting no server itself. Then w37/m1150/t006, or a park with the date of the next change due.

## Done 2026-12-30: a sandbox server came and went, and no connection was cut

- **Affected:** w37/m1150/t003 and w37/m1150/t006.
- **The definition of done holds.**
  1. `bex-traefik`'s one target lists 181476546, 181476561 and 181476562, the three `bex-platform` servers, each healthy on all five listeners (read at 02:56Z and 04:12Z).
  2. w4/m1209/t003's third try created `bex-sandbox-pjr7k-hjnd6` (183715453) at 04:10:50Z and deleted the old `bex-sandbox-pjr7k-qh8sr` (183308428) at 04:52:25Z. `open_connections` reset at neither. A walk held a disposable Free web service's pinged WebSockets, `/drip` and `/hang` over HTTP/1.1 and HTTP/2 through the edge, and every connection opened after the edge's newest roll was still open 300 s after each change: 16 at the creation, 12 at the deletion ([t003](done/t003.md#progress)). Under the old selector, the same pool's server creation at 2026-12-28T04:40:27Z took `open_connections` from 81 to 2.
  3. [t005](done/t005.md)'s tests.
  4. ADR002, the node-fence runbook, ADR127 and ADR022 record the change, and ADR022 the walk's result.
- **A correction.** The record of 2026-12-29, 10:35Z, above, says the ten sandbox server changes of that morning settle the metric half. They do not: each of those servers was deleted within 33 s, and two such servers before the cutover, at 2026-12-28T04:15:26Z and 04:22:25Z, each deleted 26 s later, reset nothing under the old selector either. Only a server that stays tells the two selectors apart, as 04:10:50Z's did.
- **What remains** is ADR022's: a platform server's own change still cuts every older connection 300 s later, and an edge roll's drain ends its old pods' connections ([w37/m1149](../../blocked/m1149/README.md)).
