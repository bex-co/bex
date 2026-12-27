# ADR053 — Node instance-type policy (Hetzner cx33 default, cpx32 fallback)

**Status:** Accepted (2026-08-08)

## Context

Every node in the production `hetzner-prod` cluster is a Hetzner Cloud shared-vCPU server provisioned by Cluster API + CAPH from immutable `HCloudMachineTemplate` objects in [`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`](../infra/clusterapi/overlays/hetzner-caph/cluster.yaml). There are four pools: control-plane (3, etcd quorum), platform (min 3 for the anti-affined OpenBao Raft members), tenant-0 (warm baseline, 1), and tenant-burst (cold scale-out, 0→2). A separate sandbox pool is defined in `sandbox-pool.yaml`.

The intended baseline shape is **cx33** — Hetzner's Intel shared-vCPU line, **4 vCPU / 8 GB**. During a window around 2026-07-09 the Intel `cx` line was **create-blocked / out of stock in fsn1**, so every pool was rotated to the AMD **cpx32** (also 4 vCPU / 8 GB, x86_64) as a fallback. The baked worker snapshot is x86, so it boots unchanged on either shape. That fallback is why the live cluster ran entirely on cpx32.

As of **2026-08-08** the Hetzner API reports cx33 (and cx23) **available and available-for-migration in fsn1-dc14** again. The price gap is large:

| Type             | id  | Spec                   | fsn1 gross €/mo |
| ---------------- | --- | ---------------------- | --------------- |
| **cx33**         | 115 | 4 vCPU / 8 GB / 80 GB  | **€8.99**       |
| cx23             | 114 | 2 vCPU / 4 GB / 40 GB  | €6.49           |
| cpx32 (fallback) | 110 | 4 vCPU / 8 GB / 160 GB | €41.99          |

cx33 is the same core/RAM as cpx32 for **~4.7× less** in fsn1. Across ten nodes that is roughly €420/mo → €90/mo.

## Decision

1. **cx33 is the default instance type for every pool** (control-plane, platform, tenant-0, tenant-burst). Same 4 vCPU / 8 GB, same amd64 baked snapshot — no image rebuild, no application changes. **One deliberate exception**: the `bex-tenant-lg` pool is cx43 — see § Large tenant pool below. _Amended 2026-12-27 (w22/m1229):_ `bex-tenant-0` is cx43 too, see § General tenant pool on cx43.
2. **cpx32 is the documented fallback**, used only while fsn1 cannot create the `cx` line. The cpx32 templates are retained in the overlay for a fast flip. _Amended 2026-12-21 (w5/m988/t009):_ the worker pools' cpx32 templates were Kubernetes 1.33 and 1.34 templates. The 2026-12-18 rebuild deleted their snapshots, so no server could boot from them, and they were pruned with every other unreferenced 1.32–1.34 template. A worker flip now adds the pool's cpx32 template on the current snapshot in the same commit as its repoint (§ Fallback). The control plane keeps its cx33 and cpx32 pair, `bex-control-plane-k135` and `bex-control-plane-cpx32-k135`.
3. **The control plane stays on 8 GB cx33, never the 4 GB cx23.** CP live memory is ~3.8 GiB; a 4 GB node has no headroom. cx23 is not used by any pool today.
4. Before switching, confirm fsn1 stock: `GET https://api.hetzner.cloud/v1/datacenters` → `fsn1-dc14.server_types.available_for_migration` must contain the cx33 id (115). During a stock-out, reverse the decision (see Fallback).

## Mechanism — immutable-template rotation

`HCloudMachineTemplate.Spec` is immutable (CAPH v1.1.7 rejects any spec update), so changing a pool's server type is **not** an in-place edit. Each pool gets a **new** template with a distinct name, and the pool's `infrastructureRef` is repointed to it. That repoint is what triggers the rolling node replacement.

- Workers (`bex-tenant-0`, `bex-tenant-burst`, `bex-platform`) each gained a new `…-k134-cx33` template; their MachineDeployments repoint to it.
- The control plane repoints its `KubeadmControlPlane.machineTemplate` to the pre-existing `bex-control-plane` (cx33) template.
- The `cpx32` templates are left in place, unreferenced, ready for a fallback flip (the workers' until 2026-12-21, Decision 2).

The guard in [`scripts/clusterapi-validate.sh`](../scripts/clusterapi-validate.sh) enforces the current default: control-plane and burst templates must be `cx33`. On a fallback, flip the guard's expected type to `cpx32` alongside the overlay. Since 2026-12-11 the control plane is on that fallback: fsn1 refused every `cx33` for the Kubernetes 1.35 hop (w5/m988), so the guard expects `cpx32` for it until `cx33` can be created again. The burst pool keeps `cx33`.

## Rollout order (apply-time, not file-time)

Editing the overlay does not touch the cluster. Applying it does — a rolling replacement of production nodes. Stage the apply; do **not** roll everything at once:

1. **Workers first** (low risk — drain + replace): apply the tenant-burst, tenant-0, and platform template + MachineDeployment changes. CAPI replaces each node; the autoscaler and MachineHealthChecks tolerate the churn.
2. **Control plane last** (sensitive — rolling etcd-member replacement): apply the KCP repoint. CAPI replaces **one** control-plane machine at a time, preserving the 3-member etcd quorum. Watch each member rejoin healthy before the next.

Between steps, verify with `kubectl get machines` / `kubectl top nodes` that the new cx33 nodes are Ready and workloads rescheduled.

## Large tenant pool — `bex-tenant-lg` (cx43, added 2026-08-11)

A fifth pool, **additive**: one always-on cx43 (8 vCPU / 16 GB, €18.49/mo gross fsn1). No existing pool or node was rotated to create it.

**Why a bigger shape rather than more cx33s.** A build Job requests **2 CPU + 7Gi** ([`lego/operator/internal/build/build.go`](../lego/operator/internal/build/build.go), sized node-exclusive on purpose), while a cx33 has ~7.46 GiB allocatable. A build therefore only fits on a node that is _essentially empty_ — adding cx33s does not help once a node carries any tenant workload, because the 7Gi request cannot coexist with it. Raising `bex-tenant-burst`'s max would have bought concurrency but kept every build waiting on a cold scale-from-zero.

16 GB changes the arithmetic: one build leaves ~8 GB for ordinary workloads, or **two builds fit side by side**. `min=max=1` keeps the node warm so a build never waits for provisioning.

**What prompted it (2026-08-11).** A `beancount-cms-v2` build sat `Pending` **22 minutes** — 0/10 nodes could fit it, `bex-tenant-burst` was at `max=2`, and the autoscaler reported `2 max node group size reached`. Two tenants building at once starved each other. The deploy was then closed `build_failed` by bex-api's 35-minute build gate **while the build itself was healthy and still running** — the queueing time counted against the build budget. The build subsequently completed and the operator rolled it out, leaving the deploy record contradicting the live revision. The capacity here removes the trigger; the gate's start-point is a separate defect.

**cx43, not the cx53 originally requested — cx53 is not creatable.** Hetzner's `/v1/datacenters` `server_types.available` list is **unreliable for the whole cx line**: on 2026-08-11 it reported cx33, cx43 _and_ cx53 unavailable in all six datacenters, while cx33 nodes were demonstrably being created that same hour. Each type was therefore probed empirically (create → inspect → delete):

| type | spec | fsn1 €/mo | probe result |
| --- | --- | --- | --- |
| cx53 | 16 vCPU / 32 GB | 34.99 | ❌ `resource_unavailable — error during placement` |
| cx43 | 8 vCPU / 16 GB | 18.49 | ✅ created |
| cx33 | 4 vCPU / 8 GB | 8.99 | ✅ created |
| cpx42 | 8 vCPU / 16 GB | 81.00 | ✅ created (AMD fallback, 4.4× cx43) |

**Do not trust the `available` list for the cx line — probe before concluding.** If cx53 returns, moving this pool to it follows the immutable-template rotation above (new `…-cx53` template + `infrastructureRef` repoint). `cpx42` is the fallback if cx43 stocks out, mirroring the cx→cpx path already documented below.

The guard in `clusterapi-validate.sh` pins control-plane and tenant-burst to cx33 and deliberately does **not** constrain this pool's type, so the exception cannot silently spread to the pools whose cost profile the guard exists to protect.

## Serving pools for large tiers — `bex-tenant-xl` and `bex-tenant-xxl` (added 2026-11-02, w2/m250)

Every serving node is a cx33 (4 vCPU / ~7.47 GiB allocatable), so the compute tiers `pro-plus` (4 CPU / 8Gi), `pro-max` (4 CPU / 16Gi) and `pro-ultra` (8 CPU / 32Gi), all Guaranteed, could never schedule on any plan; a Scale customer's services had already failed. Render sells and starts all three. User decision 2026-11-02 ("A, two pools"):

| pool | type | spec | fsn1 €/mo | autoscaler | tiers |
| --- | --- | --- | --- | --- | --- |
| `bex-tenant-xl` | cx53 | 16 shared vCPU / 32 GB | 34.99 | min 0 / max 4 | pro-plus, pro-max |
| `bex-tenant-xxl` | ccx43 | 16 dedicated vCPU / 64 GB | 325.49 | min 0 / max 2 | pro-ultra (no 32 GB node can hold 32Gi after reservations) |

- **Placement:** each pool registers `bex.co/serving-pool=<xl|xxl>:NoSchedule` and the matching label (nodes keep `bex.co/pool=tenant`). `lego/types/tiers/tiers.yaml` names the pool per tier (`servingPool`); the operator gives those tiers' serving, cron, one-off and pre-deploy pods the toleration plus a required node affinity, and admission allows the toleration only on App-owned workloads. Smaller tiers, builds and datastores never land there, so a pool node exists, and is billed, only while such a service runs.
- **Placement group:** both pools share their own spread group `tenant-large`, because Hetzner caps a spread group at 10 servers and tenant-0's pools can already reach 11.
- **Guards:** `clusterapi-validate.sh` fails when a tier no longer fits its pool (or `bex-tenant-0`), a pool loses its taint, label, min 0, max or placement group, or its bootstrap template drifts from `bex-tenant-0`. The cx53/ccx43 allocatable values in it are estimates until the first nodes join.
- **Status (2026-11-02/03):** the autoscaler scales each pool from 0 on a pending pod, but Hetzner refuses both servers: **cx53 has no stock in fsn1** (`resource_unavailable`, as on 2026-08-11 above; cpx62 at €152.99 was creatable, the user chose to wait for cx53) and **ccx43 exceeds the project's dedicated-vCPU limit** (`resource_limit_exceeded`). Until the limit is raised to at least 32, `pro-ultra` is paused at create (ADR018). Until cx53 returns, pro-plus/pro-max services wait with the stall reason "no node currently has room…".

## Spread placement groups (2026-11-19, w6/143)

Hetzner holds at most 10 servers in a spread placement group and refuses the 11th with `placement_group_member_limit_reached`. CAPH then retries that Machine, while the cluster autoscaler counts it as capacity it already added, so a pool ceiling its group cannot hold fails silently. That happened on 2026-11-18: `tenant-0` held seven `bex-tenant-0` nodes, the two `bex-tenant-burst` nodes and the `bex-tenant-lg` node, so the eighth `bex-tenant-0` node, which the user approved on 2026-10-29 (ADR060), was never created. A `basic-4gb` database's instances stayed Pending (w6/143).

| group | pools at their ceilings | servers + one surge |
| --- | --- | --- |
| `control-plane` | control plane 3 | 4 |
| `platform` | `bex-platform` 3 | 4 |
| `tenant-0` | `bex-tenant-0` 8, `bex-tenant-lg` 1 | 10 |
| `tenant-build` | `bex-tenant-burst` 2 | 3 |
| `tenant-large` | `bex-tenant-xl` 4, `bex-tenant-xxl` 2, `bex-sandbox` 1 | 8 |

- **Move:** `bex-tenant-burst` boots from `bex-tenant-burst-k134-cx33-build` in its own group, `tenant-build`. The repoint rolls its two nodes once, and builds ride out the eviction (ADR060). `bex-tenant-lg` stays in `tenant-0`, because rolling it needs cx43 stock in fsn1, which stalled its 2026-11-12 roll.
- **Guard:** `clusterapi-validate.sh` adds up every pool in each spread group at its ceiling (the autoscaler max-size, otherwise replicas), plus one machine for a rolling replacement. It fails above 10, and it fails when a template names a group the `HetznerCluster` does not declare.
- **Raising `bex-tenant-0` above 8** therefore also needs room in a group: `tenant-0` has none left. Two ways to get it are moving `bex-tenant-lg` out, or adding a second cx33 serving pool in its own group. Since 2026-12-27 the pool grows by node size instead (§ General tenant pool on cx43).

## General tenant pool on cx43 (2026-12-27, w22/m1229)

`bex-tenant-0` runs on cx43 (8 shared vCPU / 16 GB), IPv4 only, in spread group `tenant-0`, with max 8 as before. The user decided it on 2026-12-27, answering w6/143's spend gate. The same evening the user fixed the pool at eight (min 8, max 8), so it keeps every cx43 it gets (§ Fixed at eight below).

- **Size, not count.** `tenant-0` holds ten servers at most and is full at the pool's ceiling (8, `bex-tenant-lg` and one rollout surge), so the pool grows by node size. A cx33 holds one 2-CPU instance (a Pro service, a `basic_4gb` Postgres instance, an HA standby or a read replica) after its DaemonSets, a cx43 three. Eight cx43 hold 64 CPU where eight cx33 held 32. On cx33, a `basic_4gb` database with HA and two read replicas could not be placed (w6/143), and seven Pro deploys found no room between 2026-12-07 and 2026-12-13.
- **Cost.** At fsn1's net prices on 2026-12-27 (cx33 €9.99, cx43 €18.49, a Primary IPv4 €0.60 a month), about €153 a month at the ceiling of eight, against about €144 for the ten cx33 and two cx43 that served tenants that day. Since the pool is fixed at eight, it costs the full €153 whatever the load.
- **The stopgaps it retired.** On 2026-12-26 the user added `bex-tenant-0-extra` (2 × cx33) and `bex-tenant-0-cx43` (2 × cx43) beside the pool, outside any placement group. Both were scaled to zero during the move and removed on 2026-12-27, which took the project from 24 servers, 136 shared vCPU and 46 Primary IPs to 18, 128 and 32.
- **The move.** The roll ran from 10:02 to 11:09Z. Hetzner placed six cx43 in `tenant-0` and refused about 30 creates with `resource_unavailable`, in runs of up to 12 minutes. It went down-first, so no create passed the vCPU and Primary IPs the project already held. The pool ended at six: the scheduler packs every tenant pod onto four nodes. The other two carried the autoscaler's `scale-down-disabled` annotation, set by hand, and kept the room the stopgaps kept until `tenant-headroom` took it over at 12:13Z ([w22/144](../.pm/w22/done/144.md)). The autoscaler then removed one of them and settled at five, the last holding two placeholders it cannot move.
- **Room.** The scheduler packs tenant pods tight, so the room `TenantGeneralCapacityLow` asks for (three standard instances) is held by `tenant-headroom`'s three placeholders at priority -1, which any tenant pod preempts at once ([ADR010 § Tenant capacity](ADR010-observability.md#tenant-capacity)). At a fixed eight the autoscaler adds no node for a preempted placeholder: it waits for room on one of the eight, and the page says when there is none.
- **Fallback.** During a cx43 stock-out in fsn1, `cpx42` (8 vCPU / 16 GB, AMD) takes its place as § Fallback describes for cx33, and `bex-tenant-0-k135-cx33-ipv4` stays in the overlay for a rollback to cx33.

### Fixed at eight (2026-12-27, w22/m1230)

The user fixed `bex-tenant-0` at eight cx43 on 2026-12-27 ("好的，固定开到 8 台"): min 8, max 8, where the autoscaler had sized it between one and eight.

- **Why.** Hetzner's cx line keeps selling out: every pool moved to cpx32 in the 2026-07 stock-out, cx53 has been out since 2026-11-02, the `bex-tenant-lg` roll stalled on 2026-11-12, the control plane has run on cpx32 since 2026-12-11, and the move to cx43 met about 30 refused creates. On 2026-12-27 the API listed no cx23, cx33, cx43 or cx53 in fsn1, nbg1 or hel1. After [w22/144](../.pm/w22/done/144.md) the autoscaler removed the pool's sixth node at 12:13Z, and at 13:01Z an HA standby needed a second node and Hetzner refused the new cx43 (`resource_unavailable`, [w22/145](../.pm/w22/blocked/145.md)). A node handed back during a stock-out may not come back.
- **Cost.** About €153 a month at fsn1's net prices that day (eight cx43 at €18.49 and eight Primary IPv4 at €0.60), about €57 more than the five nodes the pool held that evening. Three idle cx43 cost less than one cpx42 (€81.99). A cpx42 fallback pool at min 0 behind a priority expander was considered and not chosen: over-provisioning on cx is cheaper and needs no new mechanism.
- **How the pool gets to eight.** A MachineDeployment's replicas follow its min only when it is created (CAPI's defaulting webhook), so the autoscaler runs with `--enforce-node-group-min-size` (`infra/clusterapi/autoscaler-values.yaml`) and raises a pool below its min to it. Every other pool sat at or above its min when this shipped.
- **How a refused server is retried.** At its min, nothing else would try again. CAPH marks a Machine whose server Hetzner refused `ServerCreateFailedIrrecoverableError` and never retries it, its `HCloudRemediation` skips such a Machine ("irrecoverable creation failure", seen at 13:11Z that day), and the autoscaler removes an unregistered node only above a pool's min (its clusterapi provider has no forced delete). Before the floor, that removal at 15 minutes was the retry: it took the refused 13:01Z Machine away at 13:17Z. So `bex-tenant-0-joining-ready-10m` carries no remediation template: CAPI's own remediation deletes a Machine with no Ready node after 10 minutes, and its MachineSet creates it again, a new server create about every ten minutes while Hetzner has no stock. A joining node that has a server is replaced without the one reboot CAPH's template tried first; no such reboot ran between 2026-12-18 and 2026-12-27. `HetznerServerCreateRefused` keeps naming the refusals in the warning digest meanwhile.
- **The rollout wait.** `scripts/ops/wait-capi-rollout.sh` no longer waits for a MachineDeployment's Machines that have no server yet, when its other Machines all run the desired version: they are a scale-up, not a rollout, and waiting for them during a stock-out turned `app-cluster` red after an hour.
- **Quota.** Eight cx43 bring the project to about 144 shared vCPU (17 servers and 120 vCPU on 2026-12-27, before the three). It has run 136; the quota itself is on the console's Limits page, not in the API. A create refused with `resource_limit_exceeded` is a quota for the user to raise.
- **Held by** `scripts/clusterapi-validate.sh`: min 8 and max 8, the autoscaler flag, and the joining check without a remediation template.

## Fallback (fsn1 cx stock-out)

If cx33 becomes uncreatable in fsn1 again:

1. Add a `cpx32` template for each worker pool, named for the current minor (`bex-tenant-0-k135-cpx32-ipv4`, for example) and on the snapshot its cx33 template boots, IPv4-only as `scripts/clusterapi-validate.sh` requires of a new worker template (w5/m1151). Repoint each worker MachineDeployment to it, and the KCP to `bex-control-plane-cpx32-k135`.
2. Flip the two `clusterapi-validate.sh` guards back to expect `cpx32`.
3. Apply, workers first then control plane, as above.

This is exactly the rotation performed in the 2026-07 outage, in reverse.

## Consequences

- ~4.7× lower per-node compute cost with zero capability change (same specs, same arch, same image).
- **The same specs, not the same speed (amended 2026-12-25, w22/134).** The Hetzner API lists cx33 in its `cost_optimized` category, and Hetzner places it on more than one processor. Of production's three cx33 platform nodes, `/proc/cpuinfo` shows Intel Xeon Skylake on one and AMD EPYC Rome on two. The same work costs about twice the CPU on Skylake:
  - In each of the 16 bex-api pairs with a pod on the Skylake node from 2026-12-18 to 2026-12-25, that pod spent 1.90 to 2.51 times its sibling's CPU. The 8 pairs on the two EPYC nodes read 1.01 to 1.06×.
  - Prometheus also costs about twice the CPU there ([ADR010](ADR010-observability.md), w27/002).
  - The control plane's three cpx32 servers all show AMD EPYC Genoa.
  - Whether the platform pool leaves cx33 is open, and the user decides it (w22/134).
- The control plane keeps one extra immutable template, its cpx32 fallback beside its cx33 default. Unreferenced templates from earlier minors are pruned once a hop is verified: removed from the overlay, then deleted from the cluster by hand, because `app-cluster.yml` applies the overlay without pruning (w5/m988/t009 removed 21 on 2026-12-21).
- The sandbox pool (`sandbox-pool.yaml`) is out of scope here and remains cpx32; it can be rotated to cx33 with the same pattern when convenient, or left to scale-to-zero.
