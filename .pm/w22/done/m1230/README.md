# w22 · m1230 — `bex-tenant-0` is held at eight cx43 nodes, so capacity bought during a stock-out is kept

**Worker:** worker22 **Goal:** the general tenant pool keeps every cx43 it gets instead of handing it back to Hetzner, so an HA standby, a read replica or a Pro deploy finds a second node with room even while Hetzner has no cx stock to sell. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Check what a fixed pool of eight needs before it ships — **DONE** | 30m | — |
| [t002](done/t002.md) | Fix `bex-tenant-0` at eight, and let the autoscaler raise it there — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Watch the pool reach eight Ready cx43 on production — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 10m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 20m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 15m | t004, t005 |

Total: **6 tasks, ~3h15m**.

## Definition of done

1. In `infra/clusterapi/overlays/hetzner-caph/cluster.yaml` the `bex-tenant-0` MachineDeployment has autoscaler min 8 and max 8, still on `bex-tenant-0-k135-cx43-ipv4` in spread group `tenant-0`. The cluster autoscaler raises a pool to its min by itself (`enforce-node-group-min-size`), so no `kubectl scale` by hand is needed to get there or to get back there.
2. On production `bex-tenant-0` has eight cx43 Machines, each node Ready, and the autoscaler's status shows the pool at eight with no scale-down candidate.
3. `scripts/clusterapi-validate.sh` pins the pool at min 8, max 8 and passes. The `app-cluster.yml` run for the milestone's push is green.
4. ADR053, ADR060, ADR010 § Tenant capacity, ADR002's pool table and the overlay README describe the pool as fixed at eight, with the reason and the cost.

## Source + Goal linkage

- **Source:** the user's decision on 2026-12-27 in the w22 orchestrator session: "好的，固定开到 8 台，放上看板做" (fix it at eight, put it on the board).
- **What led to it:** on 2026-12-27 the Hetzner API (`/v1/server_types`, each location's `available`) listed cx23, cx33, cx43 and cx53 as unavailable in fsn1, nbg1 and hel1, while the cpx and ccx lines were available. The cx line has been short again and again: the 2026-07 stock-out that moved every pool to cpx32, cx53 since 2026-11-02, the `bex-tenant-lg` roll stalled on 2026-11-12, the control plane on cpx32 since 2026-12-11, and about 30 refused creates during w22/m1229's roll ([ADR053](../../../../docs/ADR053-node-instance-types.md)). After [w22/144](../144.md) the autoscaler removed the pool's sixth node; forty minutes later [w22/145](../../blocked/145.md)'s HA standby needed a second node and the autoscaler's new cx43 was refused with `resource_unavailable`. A node handed back during a stock-out may not come back.
- **What was decided:** hold `bex-tenant-0` at its ceiling of eight cx43 rather than letting the autoscaler size it between one and eight. At fsn1's net prices on 2026-12-27 (cx43 €18.49, a Primary IPv4 €0.60 a month) that is about €153 a month, the ceiling cost the user approved for w22/m1229, and about €57 a month more than the five nodes the pool held that evening. Three spare cx43 cost less than one cpx42 (€81.99).
- **Considered and not chosen:** a cpx42 fallback MachineDeployment at min 0 behind a priority expander. Over-provisioning on cx is cheaper and needs no new mechanism. _Later the same day the user chose a different cpx42 pool: one that grows past the eight rather than standing in for them, with no expander ([w22/m1231](../../blocked/m1231/README.md))._ Pre-staging a cpx42 template for Kubernetes upgrade rolls during a stock-out was mentioned but not decided, so it is not part of this milestone.
- **Goal linkage:** Render parity for Render's sizes: Pro services and `basic_4gb` / `pro_4gb` Postgres with HA and read replicas deploy, as they do on Render, whatever Hetzner's stock is that day.
- **Expected outcome:** eight cx43 in the pool at all times, 64 CPU and 128 GB, of which the load uses about half; a database's standby lands on an idle node instead of waiting for a server Hetzner may not have.
- **Why now:** w22/145 is parked on exactly this, and while Hetzner has no cx stock the pool can grow only by keeping what it has. Raising the floor now also queues the three missing nodes, so they are taken as soon as stock returns.
- **Render parity task omitted:** this is pure infrastructure; no REST, GraphQL, MCP or dashboard surface changes.
