# w22 · m1231 — `bex-tenant-0` overflows onto cpx42 by itself, and hands the nodes back once the eight cx43 have room

**Worker:** worker22 **Goal:** a service that outgrows the eight cx43 gets a node at once from whatever Hetzner has in stock, and that node goes away again as soon as the cx nodes can hold its pods, with no one acting. **Status:** todo (t001–t006, t009 and t010 done; next t007 from the stash `loopx/w22/m1231`, then t011, t008's probe and t012)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Check what the overflow pool needs before it is built — **DONE** | 30m | — |
| [t002](done/t002.md) | The operator gives eligible services the overflow toleration — **DONE** | 2h | t001 |
| [t003](done/t003.md) | Admission allows the overflow toleration only where ADR053 says — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The node agents run on overflow nodes — **DONE** | 45m | t001 |
| [t005](done/t005.md) | A pod waiting for a node the autoscaler is adding says so — **DONE** | 1h | t001 |
| [t006](done/t006.md) | Add `bex-tenant-0-overflow` to the overlay, with the validator and the rollout wait — **DONE** | 2h | t002, t003, t004 |
| [t007](t007.md) | Alerts, dashboards and the records that describe the general pool | 1h | t006 |
| [t008](t008.md) | Prove on production that the pool grows and hands back | 1h30m | t005, t006, t007 |
| [t009](done/t009.md) | Render parity — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Simplify — **DONE** | 10m | t009 |
| [t011](t011.md) | Test coverage | 20m | t009 |
| [t012](t012.md) | Closeout | 15m | t010, t011 |

Total: **12 tasks, ~10h40m**.

## Definition of done

1. [ADR053 § Overflow onto cpx](../../../docs/ADR053-node-instance-types.md#overflow-onto-cpx-2026-12-27-w22m1231) describes what is built, and the overlay, operator, admission, DaemonSets, alerts and validator match it. Where building it showed the record wrong, the record was amended in the same commit.
2. On production, a disposable eligible service that does not fit on the eight cx43 makes the autoscaler add a cpx42 in `bex-tenant-0-overflow`, its pod runs there with the egress meter, listener reader, OIDC CSI node plugin and node-exporter beside it, and no Postgres, Key Value, disk, edge-cache, build or `tenant-headroom` pod lands there.
3. Once the service is deleted, or the cx nodes have room for its pods, the autoscaler removes the overflow node within about 15 minutes and the pool returns to zero.
4. `scripts/clusterapi-validate.sh` passes and pins the pool as ADR053 § Pools says. `TenantOverflowInUse` and `TenantOverflowPersistent` exist, and `TenantGeneralPoolAtCeiling` and the general-room panels no longer count the overflow pool.

## Source + Goal linkage

- **Source:** the user's decisions of 2026-12-27 in the w22 orchestrator session. First the principle: "auto scale 的时候开总是有货的机器，扩容的时候总是开 cx 的机器，cx 有货的时候把非 cx 的机器换成 cx" (autoscaling opens whatever is in stock, planned growth opens cx, cx replaces the rest when it can). Then: "先改 ADR053，然后 compact 它，然后 use agent teams to refine it until in great shape，最后放上看板做". The design is [ADR053 § Overflow onto cpx](../../../docs/ADR053-node-instance-types.md#overflow-onto-cpx-2026-12-27-w22m1231), amended and reviewed in three rounds before this milestone was filed.
- **What it changes from w22/m1230:** It held `bex-tenant-0` at eight cx43 and considered, then did not choose, a cpx42 pool behind a priority expander that would stand in for the eight. This pool grows past the eight instead, and needs no expander, because `bex-tenant-0` is never a scale-up option.
- **Assistant proposals accepted with the plan:** max 3 overflow nodes (at most about $248 a month with their IPv4); alerts at 24 and 72 hours; `maxnodeprovisiontime` 5m.
- **Goal linkage:** Render parity: a service that scales or deploys finds room, as on Render, whatever Hetzner's cx stock is that day.
- **Expected outcome:** pending eligible pods get a node within minutes, the overflow pool is empty whenever the eight cx43 have room, and a pool in use for three days tells the user to plan more cx.
- **Why now:** `bex-tenant-0` reached eight on 2026-12-27 at 23:40Z, and Hetzner had no cx line for sale that evening; until this pool exists, any load past the eight waits for a person.
- **Render parity task kept:** the operator's stall reason for a pod waiting on a node (t005) is user-visible on REST, GraphQL, MCP and the dashboard.
- **Not decided by the user, so out of scope:** whether a Kubernetes hop of `bex-tenant-0` may use cpx42; whether something should watch for cx stock and move the control plane back from cpx32; any overflow for `bex-tenant-xl`.

## Unblocked (2026-12-28)

- **Gate cleared (verified evidence).** Production's pin `b7bae1633e48` (pinned at 08:34Z) carries `7813fc8e7a`: `git merge-base --is-ancestor 7813fc8e7a b7bae1633e48` holds, and `bex-controller-manager` and `bex-api` run that pin's operator digest. An eligible service now gets the overflow toleration. `bex-tenant-0-overflow` still stands at 0 desired and 0 current.
- **The ship gate can start its suites.** The local disk has about 69 GiB free, above gate 29's 20 GiB floor.
- **Since the park:** w22/m1232 moved the control plane to cx33 and the sandbox node to cx53. The overflow pool and the eight cx43 of `bex-tenant-0` are as the park left them.
- **Next, in order:** ship t007 from the stash `loopx/w22/m1231`; then t011; then t008's probe in `bex-canary` as t008 plans it, its fixtures deleted by id and checked gone; then t012.
