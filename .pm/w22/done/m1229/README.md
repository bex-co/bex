# w22 · m1229 — `bex-tenant-0` runs on cx43, and the two stopgap pools are gone

**Worker:** worker22 **Goal:** a 2-CPU instance (a Pro service, a `basic_4gb` Postgres instance, an HA standby or read replica) finds room in the general tenant pool, inside the same ten-server spread group, and the pool is one pool again. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Check what the move needs before it starts — **DONE** | 30m | — |
| [t002](done/t002.md) | Point `bex-tenant-0` at an IPv4-only cx43 template — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Watch the pool move onto cx43 on production — **DONE** | 2h | t002 |
| [t004](done/t004.md) | Retire `bex-tenant-0-extra` and `bex-tenant-0-cx43` — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Run w6/143's probe and close it — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 20m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

Total: **8 tasks, ~5h45m**.

## Definition of done

1. The `bex-tenant-0` MachineDeployment in `infra/clusterapi/overlays/hetzner-caph/cluster.yaml` uses a cx43 template that takes one Primary IP (IPv4 only) and sits in spread group `tenant-0`. Its autoscaler range stays min 1, max 8, and its capacity hints say 8 CPU and 16G.
2. On production every `bex-tenant-0` Machine is cx43 and its node Ready, and no cx33 is left in the pool.
3. `bex-tenant-0-extra` and `bex-tenant-0-cx43` are gone from the overlay, from the cluster and from Hetzner.
4. During the move no tenant pod stayed unschedulable past the 900 s deploy window, `BexDrainGuardHoldTimedOut` did not fire, and each disk-attached service went down at most once.
5. [w6/143](../../../w6/done/143.md)'s done-when probe passes on production: a `basic_4gb` Postgres with HA and two read replicas reaches `available` with all four instances Running, and is then deleted by ID. w6/143 is closed with that evidence.
6. `scripts/clusterapi-validate.sh` passes. ADR053, ADR060 and the overlay README describe the pool as it now is. The project holds fewer Primary IPs than the 46 it held on 2026-12-27.

## Source + Goal linkage

- **Source:** the user's decision on 2026-12-27 in the w22 orchestrator session, after it laid out the trade-offs: "好的换" (go ahead and switch). It answers [w6/143](../../../w6/done/143.md)'s spend gate.
- **What was decided:** `bex-tenant-0` moves from cx33 (4 vCPU / 8 GB) to cx43 (8 vCPU / 16 GB), stays in spread group `tenant-0` and keeps min 1, max 8. At fsn1's net prices on 2026-12-27 (cx33 €9.99, cx43 €18.49, a Primary IPv4 €0.60 a month) the ceiling of eight costs about €153 a month, against about €144 for the ten cx33 and two cx43 serving tenants that day. The autoscaler is expected to settle below eight, about six at that day's load.
- **Why cx43 and not more cx33:** Hetzner holds at most ten servers in a spread placement group, and `tenant-0` is full at the pool's ceiling (8, plus `bex-tenant-lg` and one rollout surge). Larger nodes are the only way to grow inside it: eight cx43 hold 64 CPU where eight cx33 hold 32. A cx33 also holds only one 2-CPU instance after its DaemonSets, a cx43 three, which is why w6/143's HA database could not be placed and why seven Pro deploys found no room between 2026-12-07 and 2026-12-13.
- **The stopgaps this retires:** on 2026-12-26 the user added `bex-tenant-0-extra` (2 × cx33) and `bex-tenant-0-cx43` (2 × cx43) outside any placement group, min = max = 2, labelled `nodepool: bex-tenant-0`. The scheduler bin-packs (`MostAllocated`), so on 2026-12-27 the two cx43 held no tenant pod while the eight cx33 sat at 79–97% of their CPU requests. The pool asked for 32.1 CPU and 55 GiB of the 56 CPU and 105 GiB its twelve nodes offer.
- **Goal linkage:** Render parity for Render's sizes: Pro services and `basic_4gb` Postgres with HA and read replicas deploy, as they do on Render.
- **Expected outcome:** one general tenant pool of cx43 nodes, which the autoscaler sizes; four fewer servers outside a placement group; about fourteen fewer Primary IPs.
- **Why now:** the stopgaps are paid for and mostly idle, and they sit outside any placement group, so two of them can share a host. w6/143 has waited on this decision since 2026-11-19.
- **Render parity task omitted:** this is pure infrastructure; no REST, GraphQL, MCP or dashboard surface changes.

## Outcome 2026-12-27

- **Shipped:** `2bc552ffcd` (the cx43 template and the repoint) and `c090a599fc` (the stopgaps leave the overlay; the validator keeps `bex-tenant-0` in `tenant-0` on one Primary IP).
- **On production:** six cx43, all Ready, since 11:09Z; the stopgaps gone from the cluster and Hetzner; 18 servers, 128 shared vCPU, 32 Primary IPs. Hetzner refused about 30 cx43 creates during the roll, which went down-first and lost no tenant pod. w6/143's probe placed four 2-CPU instances on two nodes and is closed.
- **Follow-up:** [w22/144](../../144.md). The two nodes the scheduler left empty keep the autoscaler's `scale-down-disabled` annotation until `tenant-headroom` keeps that room.
