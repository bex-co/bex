# ADR053 — Node instance-type policy (cx by default; cpx overflow and fallback)

**Status:** Accepted (2026-08-08). Amended 2026-12-27 by the user: `bex-tenant-0` is cx43 (w22/m1229) and held at eight (w22/m1230), and it overflows onto cpx42 (w22/m1231, checked on production on 2026-12-28). Amended 2026-12-28 by the user: the control plane is back on cx33 and `bex-sandbox` is on cx53, each moved only after a probe create of its type succeeded (w22/m1232, § Fallback). Amended 2026-12-28 by the user: a pool on its cpx fallback returns to cx by itself, moved by the cx-return CronJob in the cluster, not by GitHub Actions (w22/m1235, § Fallback).

## Context

Every production node is a Hetzner Cloud server in fsn1, created by Cluster API and CAPH from an immutable `HCloudMachineTemplate` in [`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`](../infra/clusterapi/overlays/hetzner-caph/cluster.yaml) (the sandbox pool in `sandbox-pool.yaml`). The cluster autoscaler (v1.35.3, Cluster API provider) sizes the pools that have a range.

Hetzner sells two shared-vCPU x86 lines in matching sizes. The `cx` line (`cost_optimized`) costs under a quarter of the `cpx` line (`regular_purpose`), which has twice the disk. Net monthly prices in fsn1 on 2026-12-27, read again unchanged on 2026-12-28, in US dollars, the account's currency (`GET /v1/pricing` answers `currency: USD`, as [ADR082's pre-GA cost check](ADR082-persistent-disks.md) found):

| vCPU / memory | cx                      | cpx                    |
| ------------- | ----------------------- | ---------------------- |
| 4 / 8 GB      | cx33, 80 GB disk, $9.99 | cpx32, 160 GB, $41.99  |
| 8 / 16 GB     | cx43, 160 GB, $18.49    | cpx42, 320 GB, $81.99  |
| 16 / 32 GB    | cx53, 320 GB, $34.99    | cpx62, 640 GB, $152.99 |

A Primary IPv4 adds $0.60. `ccx43` (16 dedicated vCPU / 64 GB / 360 GB) is $325.49.

**The cx line is often out of stock.** Hetzner refuses the create with `resource_unavailable` (CAPH: `ServerCreateFailedIrrecoverableError`) while cpx and ccx can still be created:

- 2026-07-09: no cx in fsn1; every pool ran on cpx32 until 2026-08-08.
- 2026-08-11 and 2026-11-02: no cx53.
- 2026-11-12: the `bex-tenant-lg` roll stalled on cx43.
- 2026-12-11: no cx33 for the Kubernetes 1.35 hop; the control plane ran on cpx32 until 2026-12-28 (w5/m988, w22/m1232).
- 2026-12-28: 19 of 21 cx53 probes between 03:14 and 04:13Z were refused, and so were 16 cx53 surges between 04:13 and 04:40Z before the 17th was created (w22/m1232).
- 2026-12-27: about 30 cx43 creates refused during w22/m1229's roll. That evening the API listed no cx type in fsn1, nbg1 or hel1, and a cx43 the autoscaler asked for at 13:01Z was refused (w22/145); at 23:38Z all three cx43 for the fixed eight were created at once (w22/m1230).

**Read stock from a create, not from a list.** `GET /v1/server_types` listed cx43 as unavailable in fsn1, nbg1 and hel1 at 23:16Z on 2026-12-27, and three cx43 were created in fsn1 at 23:38Z (w22/m1230); it was as wrong on 2026-12-14 (w5/m988), and the older datacenter list on 2026-08-11. The authority is the newest `HCloudMachine`'s `ServerCreateSucceeded` condition (`ServerCreateFailedIrrecoverableError` means refused), or a probe server created and deleted.

## Decision

1. **cx is the default type of every pool.** cpx and ccx are used only where this record says so (§ Pools).
2. **The user's principle (2026-12-27): autoscaling opens whatever type is in stock, planned growth opens cx, and cx replaces the rest once it can.** Only `bex-tenant-0` applies it. Its eight cx43 are the planned capacity, its reactive growth is cpx42 overflow whatever is in stock, the overflow is handed back as soon as the eight have room, and an overflow in use for 72 hours is the signal to plan more cx.
3. **`bex-tenant-0` is held at eight cx43** (§ Fixed at eight), because a node handed back during a stock-out may not come back.
4. **`bex-tenant-0` overflows onto up to three cpx42, which the autoscaler adds and removes** (§ Overflow onto cpx). Only pods the autoscaler can move back go there.
5. **`bex-tenant-xl` stays on cx53 and has no overflow** (the user, 2026-11-02, kept on 2026-12-27). It has run two cx53 since 2026-12-20 (w4/761). While cx53 has no stock, `pro-plus` and `pro-max` services wait for a node.
6. **The control plane, `bex-platform`, `bex-tenant-lg`, `bex-tenant-burst` and `bex-sandbox` fall back to cpx by hand, and return to cx by themselves** (§ Fallback). The fallback is the same size, except `bex-sandbox`'s: a cpx42 for its cx53, half the vCPU and memory on the 320 GB disk its images need. These pools are fixed in size, so a stock-out matters only when a node must be replaced or a Kubernetes hop rolls the pool. Git names each pool's cx template throughout; the fallback is chosen in the cluster, and the cx-return CronJob moves the pool back once a probe create of its cx type succeeds (the user, 2026-12-28, w22/m1235).
7. **The control plane never runs on the 4 GB cx23.** Its live memory is about 3.8 GiB.

## Pools

Since 23:40Z on 2026-12-27 `bex-tenant-0` has run eight Ready cx43 (w22/m1230). The overflow pool is in the overlay since w22/m1231 and holds no node while the eight have room.

| pool | type | nodes | spread group | what it runs |
| --- | --- | --- | --- | --- |
| control plane | cx33 | 3 | `control-plane` | etcd and the API server; back from its cpx32 fallback (2026-12-11) on 2026-12-28 (w22/m1232) |
| `bex-platform` | cx33 | 3 | `platform` | platform services, with the three OpenBao Raft members apart |
| `bex-tenant-0` | cx43 | 8, fixed | `tenant-0` | every untainted tenant pod |
| `bex-tenant-0-overflow` | cpx42 | 0–3 | `tenant-overflow` | the services that outgrow `bex-tenant-0` |
| `bex-tenant-lg` | cx43 | 1 | `tenant-0` | two builds side by side |
| `bex-tenant-burst` | cx33 | 2, fixed | `tenant-build` | builds 3 and 4 without a cold start ([ADR060](ADR060-build-worker-reliability-and-performance.md)) |
| `bex-tenant-xl` | cx53 | 0–4 | `tenant-large` | `pro-plus`, `pro-max` and the Key Value tiers of that size |
| `bex-tenant-xxl` | ccx43 | 0–2 | `tenant-large` | `pro-ultra` |
| `bex-sandbox` | cx53 | 1 | `tenant-large` | gVisor sandboxes; on cpx42 from 2026-11-12 to 2026-12-28 (w22/m1232), and not on cx43, whose 160 GB disk its images outgrew ([ADR105](ADR105-agent-sandbox-hetzner-bare-metal.md#until-the-ax42-1-arrives-the-cloud-sandbox-node-2026-11-12)) |

`scripts/clusterapi-validate.sh` holds this table:

- It pins the types of the control plane (cx33, since w22/m1232), `bex-tenant-burst` (cx33), `bex-sandbox` (cx53, IPv4 only, since w22/m1232) and the overflow pool (cpx42).
- It pins the ranges of `bex-platform`, `bex-tenant-0`, `bex-tenant-burst`, the serving pools and the overflow pool.
- It pins the spread group of `bex-tenant-0`, the serving pools and the overflow pool, and checks every group's total (§ Spread placement groups).
- It fails when git names a cpx or ccx template for a pool other than the overflow pool and `bex-tenant-xxl`, and it checks each fallback's `bex.co/returns-to` (§ Fallback).

## General tenant pool on cx43 (2026-12-27, w22/m1229)

- **Size, not count.** Spread group `tenant-0` holds ten servers and is full at eight `bex-tenant-0`, `bex-tenant-lg` and one rollout surge, so the pool grows by node size. After its DaemonSets a cx33 holds one 2-CPU instance (a Pro service, a `basic_4gb` Postgres instance, an HA standby or a read replica), a cx43 three.
- **Room.** `tenant-headroom`'s three placeholders hold the room `TenantGeneralCapacityLow` asks for ([ADR010 § Tenant capacity](ADR010-observability.md#tenant-capacity)). At a fixed eight the autoscaler adds no node for a preempted placeholder, and placeholders never go to the overflow pool, so they cost nothing beyond the eight.
- `bex-tenant-0-k135-cx33-ipv4` stays in the overlay for a rollback to cx33.

### Fixed at eight (2026-12-27, w22/m1230)

- **Why.** The stock-outs in § Context. After w22/144 the autoscaler removed the pool's sixth node at 12:13Z, and at 13:01Z w22/145's HA standby needed a second node and Hetzner refused the new cx43.
- **Cost.** About $153 a month (eight cx43 and eight Primary IPv4), about $57 more than the five nodes the pool held that evening. Three idle cx43 cost less than one cpx42.
- **Reaching eight.** A MachineDeployment's replicas follow its min only when it is created, so the autoscaler runs with `--enforce-node-group-min-size` (`infra/clusterapi/autoscaler-values.yaml`), which raises a pool's replicas to its min.
- **Retrying a refused server.** CAPH never retries a Machine Hetzner refused, its `HCloudRemediation` skips one, and the autoscaler removes an unregistered node only above a pool's min. So `bex-tenant-0-joining-ready-10m` has no remediation template: CAPI's own remediation deletes a Machine with no Ready node after 10 minutes and its MachineSet creates it again, about one server create every ten minutes while Hetzner has no stock. `HetznerServerCreateRefused` names the refusals in the warning digest.
- **The rollout wait.** `scripts/ops/wait-capi-rollout.sh` does not wait for a MachineDeployment's Machines that have no server while its other Machines run the desired version: they are a scale-up, not a rollout. w22/m1231 extends this to a pool whose Machines all lack a server when the autoscaler may take it to zero (`bex-tenant-0-overflow`): such a pool proves no template at a deploy anyway. A pool with a floor still needs one Machine running, which proves its template boots.
- **Held by** `scripts/clusterapi-validate.sh`: min 8 and max 8, the autoscaler flag, and the joining check without a remediation template.

## Overflow onto cpx (2026-12-27, w22/m1231)

`bex-tenant-0-overflow` is a MachineDeployment beside `bex-tenant-0` that the autoscaler alone sizes. It replaces the cpx42 pool behind a priority expander that w22/m1230 considered and did not choose: that pool stood in for the eight, this one grows past them, and it needs no expander because `bex-tenant-0` is never a scale-up option.

**Who goes there.** Services the autoscaler can move back: a web service, private service, background worker or cron job with no disk, whose plan has no serving pool (`servingPool` in `lego/types/tiers/tiers.yaml`), and whose pods have no `persistentVolumeClaim` and no `emptyDir`. Their Deployment pods go there, and so do their Jobs (pre-deploy, cron and one-off runs). Cron and one-off runs already carry `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` (`pinCronPodAgainstScaleDown`); w22/m1231 adds it to the pre-deploy Job, which never retries a migration, so a hand-back waits for all three to finish. Postgres (CNPG), Key Value, services with a disk, the edge cache, builds and `tenant-headroom` never go there: CNPG pods have no owner the autoscaler moves and carry an `emptyDir`, Key Value and disk services are marked `safe-to-evict: "false"`, and any one of them would keep an overflow node from being handed back. At 00:30Z on 2026-12-28, 20 of the 55 running pods in tenant namespaces qualified; the others were 13 services with a disk, 7 Postgres and 5 Key Value instances, 5 Key Value proxies, 3 services on `bex-tenant-xl`, a sandbox and an ACME solver.

- **Taints.** Overflow nodes register `bex.co/overflow=true:NoSchedule`, which keeps every other pod off, and `bex.co/overflow=true:PreferNoSchedule`, so an eligible pod still prefers a cx node with room (TaintToleration weighs 3 against 1 for each scoring plugin the profile keeps).
- **Toleration.** The operator adds `bex.co/overflow`, `Equal`, `true`, `NoSchedule` (`execution.TolerateOverflow`) to an eligible service's pod template after `PlaceOnServingPool` sets its tolerations and the last volume is in place, so a one-off shell whose helper is installed into an `emptyDir` (a cluster without image volumes) gets none. Admission allows that toleration only in that exact form, only in the pod template of an App-owned workload (`appOwnedWorkload` in `deploy/gitops/base/operator-workload-admission.yaml`) that has no `persistentVolumeClaim` and no `emptyDir`. A Deployment takes it with its next deploy, restart or settings change, as the other values an operator release moves (`keepStoredTemplate`, [ADR004 § Rollout headroom](ADR004-app-deployment.md#rollout-headroom--why-a-deploy-must-not-mint-a-node-2026-09-12)), so the release that added it rolled no service; until then a service's new instances wait for room on the eight. Cron runs, one-off jobs and pre-deploy Jobs are built afresh each time and carry it at once.
- **Node agents.** The egress meter, listener reader, OIDC CSI node plugin and node-exporter tolerate the `NoSchedule` taint, and `EgressMeterTargetMissing` expects a meter on overflow nodes. The cluster-wide agents (Cilium, kube-proxy, hcloud-csi-node, the log shipper, seccomp profiles) already tolerate every taint. `build-image-prewarm` does not: builds never run there.
- **Shape.** cpx42 (the cx43's vCPU and memory), from template `bex-tenant-0-overflow-k135-cpx42-ipv4` (IPv4 only, `bex-tenant-0`'s snapshot), booting from KubeadmConfigTemplate `bex-tenant-0-overflow`: `bex-tenant-0`'s plus the two taints.
- **Scale-from-zero hints.** `cpu: "8"`, `memory: "16G"`, `ephemeral-disk: "200G"`, `labels: "bex.co/pool=tenant"`, `taints: "bex.co/overflow=true:NoSchedule,bex.co/overflow=true:PreferNoSchedule"`. Without the label and ephemeral-disk hints the autoscaler matches no pod to the empty pool. Without the taint hint it matches every pending tenant pod, the placeholders included, and starts nodes nothing can use.
- **Same pool to the controllers.** Its MachineDeployment and Machines carry `nodepool: bex-tenant-0` (a Machine label), which `bex-tenant-0`'s MachineHealthChecks, drain-guard ([ADR004](ADR004-app-deployment.md)) and the node fence select. Its nodes register `bex.co/pool=tenant` through the kubelet.
- **Spread group** `tenant-overflow`, because `tenant-0` is full.
- **Range** min 0, max 3: at most about $248 a month with the IPv4, nothing while it is empty.

**Growing.** `bex-tenant-0`'s replicas stay at eight, so an eligible pod that finds no room on the eight makes the autoscaler add an overflow node. Any other pod waits for room on the eight, and `TenantGeneralCapacityLow` pages. While a `bex-tenant-0` Machine is being replaced, the autoscaler counts it as an upcoming node and pods that fit it wait. `cluster.x-k8s.io/autoscaling-options-maxnodeprovisiontime: "5m"` on `bex-tenant-0` bounds that wait (the default 15 minutes held w22/145's scale-up for 15m20s); The first overflow node registered 37 s after its Machine was created and went Ready 20 s later (2026-12-28), and the eight register in 34 to 53 s, so 5m stands. The overflow pool carries the same 5m, so the autoscaler removes an overflow server Hetzner refused and backs off before `bex-tenant-0-joining-ready-10m` would recreate it. While the autoscaler is adding a node for a pod (its newest scale-up event is a `TriggeredScaleUp`, under 15 minutes old), the operator reports that pod as waiting for a new node, which usually takes a few minutes, not as finding no room; a `NotTriggerScaleUp` after it, as when the pool backs off from a refused server, brings the no-room reason back.

**Handing back.** The overflow pool carries `cluster.x-k8s.io/autoscaling-options-scaledownutilizationthreshold: "1.0"`, so the autoscaler counts every overflow node as removable. It deletes one once its pods fit on the eight cx nodes without displacing the three placeholders (at priority -1 they sit above the autoscaler's expendable cutoff, so it counts their room as taken), about fifteen minutes later: once the autoscaler finds it unneeded, it waits `scale-down-unneeded-time` and then `node-delete-delay-after-taint`, 5m each. The delete goes through drain-guard like any `bex-tenant-0` node, and each moved service restarts once. Measured on 2026-12-28 (w22/m1231's probe): the node was a deletion candidate 4m21s after its last service was deleted, marked for deletion 5m15s later, removed 5m after that, and the pool read 0 at 15m24s.

**Alerts.** `TenantOverflowInUse` (warning) fires when the overflow pool's target size has been above zero for 24 hours, and `TenantOverflowPersistent` (warning) after 72 hours. Only movable pods run there, so a pool in use that long means the eight are full: at 72 hours the user decides whether to add a second cx pool in its own spread group. `TenantGeneralPoolAtCeiling` and the general-room dashboard panels read the general pool as `bex-tenant-0` alone (until w22/m1231 they read `bex-tenant-0(-.+)?`, which takes in the overflow pool), because room on the overflow pool places no database. That alert, `TenantGeneralCapacityLow` and ADR010 § Tenant capacity name a second cx pool in its own spread group as the planned answer.

**Quota.** With the overflow pool full and every other pool as it ran on 2026-12-27 (`bex-tenant-0` at eight, `bex-tenant-xl` at two), the project needs 168 shared vCPU; every pool at its ceiling needs 200. The limits are on the console's Limits page, not in the API. Read there at about 01:15Z on 2026-12-28: shared vCPUs 144 of 256, dedicated vCPUs 0 of 96, Primary IPs 34 of 100. So the full overflow pool and every pool at its ceiling fit, and so do the pool's three Primary IPv4. (The 144 that w22/m1230 recorded was the project's use, not its limit.) A create past a limit is refused with `resource_limit_exceeded`.

## Large tenant pool — `bex-tenant-lg` (cx43, 2026-08-11)

One always-on cx43 in spread group `tenant-0`. A build Job requests 2 CPU and 7Gi ([`build.go`](../lego/operator/internal/build/build.go)), so a cx33 (about 7.46 GiB allocatable) holds a build only when it is empty, while a cx43 holds two side by side. Its fallback is cpx42 by hand (§ Fallback). The validator does not pin its type.

## Serving pools for large tiers — `bex-tenant-xl` and `bex-tenant-xxl` (2026-11-02, w2/m250)

`pro-plus` (4 CPU / 8Gi), `pro-max` (4 CPU / 16Gi) and `pro-ultra` (8 CPU / 32Gi) fit no cx33, which the general pool ran until 2026-12-27; `pro-max` and `pro-ultra` still fit no general node. The user chose two pools on 2026-11-02:

- `bex-tenant-xl`: cx53, min 0, max 4, for `pro-plus`, `pro-max` and the Key Value tiers of that size.
- `bex-tenant-xxl`: ccx43, min 0, max 2, for `pro-ultra`, because no 32 GB node holds 32Gi after reservations. On 2026-11-03 ccx43 was over the project's dedicated-vCPU limit, which must reach at least 32, so `pro-ultra` is paused at create ([ADR018](ADR018/services-lifecycle.md)). The limit read 96 on 2026-12-28 (§ Overflow onto cpx, Quota); lifting the pause is [w2/m250](../.pm/w2/blocked/m250/README.md)'s.
- Each pool registers `bex.co/serving-pool=<xl|xxl>:NoSchedule` and the matching label. `tiers.yaml` names each tier's pool (`servingPool`), and the operator gives those tiers' pods the toleration and a required node affinity, so nothing else lands there.
- **No overflow for xl.** When cx53 had no stock on 2026-11-02, cpx62 ($152.99) could be created and the user chose to wait for cx53. That choice stands. The pool has run two cx53 since 2026-12-20 (w4/761).

## Spread placement groups (2026-11-19, w6/143)

Hetzner holds at most 10 servers in a spread group and refuses the 11th with `placement_group_member_limit_reached`. CAPH then retries the Machine while the autoscaler counts it as added, so a ceiling the group cannot hold fails silently: on 2026-11-18 `bex-tenant-0`'s approved eighth node was never created (w6/143).

| group | pools at their ceilings | servers with one surge |
| --- | --- | --- |
| `control-plane` | control plane 3 | 4 |
| `platform` | `bex-platform` 3 | 4 |
| `tenant-0` | `bex-tenant-0` 8, `bex-tenant-lg` 1 | 10 |
| `tenant-overflow` | `bex-tenant-0-overflow` 3 | 4 |
| `tenant-build` | `bex-tenant-burst` 2 | 3 |
| `tenant-large` | `bex-tenant-xl` 4, `bex-tenant-xxl` 2, `bex-sandbox` 1 | 8 |

`clusterapi-validate.sh` adds up each group's pools at their ceilings (the autoscaler max, otherwise replicas) plus one surge, fails above 10, and fails when a template names a group the `HetznerCluster` does not declare.

## Changing a pool's type

`HCloudMachineTemplate.Spec` is immutable, so a type change is a new template with its own name and a repoint of the pool's `infrastructureRef` (the KCP's `machineTemplate` for the control plane), which rolls the pool one surge node at a time. Workers go first and the control plane last, one member at a time so etcd keeps quorum; check that the new nodes are Ready before the next step. Unreferenced templates from earlier minors are removed from the overlay and then deleted from the cluster by hand, because `app-cluster.yml` applies without pruning.

## Fallback (fsn1 cx stock-out)

Git names each pool's cx template, during a stock-out too. A pool's fallback is a cpx template beside it whose `bex.co/returns-to` annotation names that cx template, and which of the two the pool runs is chosen in the cluster (the user, 2026-12-28, w22/m1235). So the cluster only ever runs a template git declares for the pool, and nothing is committed to move a pool either way. `scripts/clusterapi-validate.sh` holds the pairs: git must name a cx template for every fixed pool and the control plane, and a fallback must name a cx template in its own file, on the same snapshot, placement group and network, one fallback per cx template.

For a fixed pool or the control plane that must replace nodes while Hetzner has no cx:

1. Add a cpx template of the same size for the pool, on the snapshot its cx template boots, named for the current minor (`bex-platform-k135-cpx32-ipv4`, for example), IPv4 only as `scripts/clusterapi-validate.sh` requires of a new worker template, and with `bex.co/returns-to` naming the cx template. Two pairs are in the overlay: `bex-control-plane-cpx32-k135` returns to `bex-control-plane-k135`, and `bex-sandbox-k135-cpx42-ipv4` (a cpx42, because the node's images outgrew a cx43's disk) to `bex-sandbox-k135-cx53-ipv4`. A push applies `cluster.yaml`; a template in `sandbox-pool.yaml` is applied by hand ([the overlay's README](../infra/clusterapi/overlays/hetzner-caph/README.md#changing-a-machine-template-production), step 2).
2. Move the pool in the cluster: `python3 deploy/gitops/charts/cx-return/cx_return.py fallback <pool>` with the production kubeconfig points its `infrastructureRef` (the KubeadmControlPlane's `machineTemplate` for the control plane) at the fallback, only if it still names the cx template. `app-cluster.yml` applies `cluster.yaml` with `scripts/ops/capi-apply.sh`, which keeps a pool on the fallback the cluster chose, so a later push neither moves it back while Hetzner refuses cx nor undoes the CronJob's move.
3. The pool rolls as § Changing a pool's type says.

**Moving back to cx (the user, 2026-12-28, w22/m1232 and w22/m1235).** The cx-return CronJob (`deploy/gitops/charts/cx-return/`, daily at 06:17 UTC in `bex-capi`) moves a pool on its fallback back, behind a create:

1. **Probe with a real create**, because `available` is unreliable (§ Context): one server of the type in fsn1, IPv6 only, with no placement group and `start_after_create: false`, so it takes no Primary IPv4 and costs a few cents. It is deleted by id as soon as it exists, and a 404 confirms the delete. A refused create (`412 resource_unavailable`) costs nothing. Any other answer is an error: the run fails and counts no refusal. A run first deletes any probe server (label `bex.co/stock-probe=true`) an earlier run left.
2. **Move only after the probe succeeds**, right after it: the CronJob points the pool back at the cx template git names, with a replace that fails if the pool changed since it was read.
3. **A stock-out mid-roll leaves the old nodes serving.** The roll surges first. The CronJob waits up to 50 minutes for it, deleting each Machine Hetzner refused a server for so that its MachineSet or KubeadmControlPlane asks again, as `scripts/ops/wait-capi-rollout.sh` does; the next day's run waits again. It moves the pool back to the fallback only if the pool has no Ready node, or the control plane fewer than three healthy etcd members.
4. **While Hetzner refuses the probe, the next is 24 hours later**; a run that starts up to two hours early on the next day still probes. After seven refusals in a row, a week of daily probes, the move goes to the user: the run lists the seven dates, the pool is not probed again, and every run exits 3, so `CxReturnNeedsYou` fires once the CronJob has not succeeded for 26 hours. `cx_return.py clear <pool>` starts the probes again.

**Order.** One pool at a time: nothing starts while any pool's Machines run a template other than the one the pool names. Worker pools go first, by name, then the control plane, which replaces one member at a time so etcd keeps quorum. A worker whose probe was refused, or that went to the user, does not hold the control plane back: its cx type is not the control plane's.

**A move of `bex-sandbox` waits for its sandboxes (2026-12-30).** Its one node runs every customer's sandboxes and agent sessions, and a drain ends them: the turn fails and undelivered work is lost. The moves before this were held by hand (w22/m1232/t001, w4/m1209/t003). Now drain-guard holds the old node's drain, whatever deleted its Machine: the CronJob, `fallback`, a template change or a Kubernetes hop.

- **What holds.** Every running sandbox on the old node, those started while Hetzner was still refusing the new server included. One that finished, or was suspended and saved, does not. Nothing holds a node that is gone or not Ready.
- **Why not in the CronJob.** A check before the move is stale by the time it matters: a surge has waited 27 to 68 minutes for its server, and sessions start meanwhile. The CronJob also starts only one of the four kinds of roll.
- **New sandboxes always have a node.** drain-guard cordons the old node only once another node of the pool is Ready and takes them. A rollout guarantees that (`maxSurge: 1`, `maxUnavailable: 0`: the old Machine is deleted after the new one is Ready). A Machine deleted by hand does not, because its MachineSet counts it as a replica until it is gone; that node stays open while it is held.
- **Six hours at most**, from the Machine's deletion: the 4 h a turn may run, then the longest idle close, 2 h. A sandbox still running then ends with the node, and `BexDrainGuardHoldTimedOut` fires. The bound is `BEX_DRAIN_GUARD_SANDBOX_MAX_HOLD` in `lego/operator/config/drain-guard/deployment.yaml`.
- **What waits meanwhile.** Both servers are paid for (a cx53 is about $0.05 an hour), and the CronJob starts no other pool's move, since the pool still has a Machine on the old template; a run that finds the hold ends after its 50 minutes, without failing, and the next day's goes on.

Operating it: [runbooks/drain-guard.md § Sandbox node rolls](runbooks/drain-guard.md#sandbox-node-rolls).

**History.** Each pool's refusals are in ConfigMap `bex-capi/cx-return-history`, one JSON value per pool. A pool back on cx, by the CronJob or by hand, drops its entry.

**Where it runs (the user, 2026-12-28).** In the cluster, because the user asked to use GitHub Actions as little as possible ("尽量少用 github actions"). A scheduled workflow would have needed a `GITHUB_TOKEN` that pushes to `main` and dispatches `app-cluster.yml`, and the production credentials on a runner. A `/loopx w22` routine on the user's machine was not chosen either: it runs only while that machine and a session are up, so a daily probe could be missed for days, and it would have needed the same commit-and-dispatch path. The CronJob runs beside the pools with what the node fence already holds:

- CAPH's own Hetzner token (`bex-capi/hetzner`, its `hcloud` key alone), so no new secret.
- A Role in `bex-capi` and nothing cluster-wide: read the pools, their Machines and templates; update a MachineDeployment or the KubeadmControlPlane; delete a Machine; its own ConfigMap.
- Egress to `api.hetzner.cloud` and the API server only.

`cx_return.py plan [--pretend-fallback POOL]` prints what a run would do and sends only reads; `scripts/test_cx_return.py` tests the decision, the probe and the moves.

The control plane moved back to cx33 by hand on 2026-12-28, as steps 1 to 3 describe: five probes were refused between 03:16 and 03:26Z, the sixth was created at 03:27Z, and the repoint pushed 93 seconds later rolled all three members onto cx33 by 03:41Z, each surge created at the first ask (w22/m1232/t002). `bex-sandbox` followed from cpx42 to cx53 (w22/m1232/t001). Eleven probes were refused between 03:14 and 03:54Z and the twelfth created at 03:57Z. Its overlay was applied by hand, so the apply waited for another successful probe, the ninth after it, at 04:13Z; Hetzner refused the surge cx53 itself 16 times in a row, each retried after a minute by `scripts/ops/wait-capi-rollout.sh` run by hand, and created it at 04:40Z. A pre-drain hook on the old Machine held its drain until it ran no sandbox, so the roll ended no session. The user decided on 2026-12-28 that something watches for cx stock and makes such moves ("做和 land"), and that it runs in the cluster rather than in GitHub Actions ("尽量少用 github actions", w22/m1235).

Until the user decides whether a Kubernetes hop of `bex-tenant-0` may use cpx42 (open since w22/m1230), a hop rolls it one surge cx43 at a time and, while Hetzner has none, waits with the old nodes still serving.

## Consequences

- General tenant capacity costs about $153 a month for the eight cx43, about $57 of it idle at the 2026-12-27 load, plus up to about $248 for three cpx42: at most about $400. Reactive growth is always cpx42, even while cx is in stock, because the cx pool is fixed.
- A service on an overflow node restarts once when it moves back.
- An overflow node's IPv4 joins the outbound IPs bex lists for tenant traffic while it runs, as `bex-tenant-0`'s nodes did while the autoscaler sized that pool.
- **The same specs, not the same speed (w22/134).** Hetzner places cx33 on more than one processor: of the three cx33 platform nodes on 2026-12-25, one was Intel Xeon Skylake and two AMD EPYC Rome. On the Skylake node a bex-api pod spent 1.90 to 2.51 times the CPU of its sibling (16 pairs), and Prometheus about twice ([ADR010](ADR010-observability.md), w27/002); on the EPYC nodes 1.01 to 1.06×. The three cpx32 control-plane servers were AMD EPYC Genoa. The user chose on 2026-12-28 to keep the platform pool on cx33 whichever processor Hetzner places it on, and accepted that a pod on Skylake spends about twice the CPU it would on EPYC (w22/134). Instead of: moving the pool to cpx32 (about $96 a month more), or replacing the Skylake node until Hetzner places it on EPYC.
- The control plane on cx33 costs about $96 a month less than on its cpx32 fallback, which it ran from 2026-12-11 to 2026-12-28, and the sandbox node on cx53 about $47 less than on cpx42: about $143 a month in all. Hetzner places cx33 on more than one processor (the bullet above), so a member may land on a slower one than the cpx32's EPYC Genoa.
