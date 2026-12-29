# ADR105 — Agent sandboxes on Hetzner bare metal: unit economics and a first production node

**Status:** rejected on 2026-12-28 (§ Verdict: no-go). Proposed on 2026-11-11 and revised the same day. The first server was an AX42-1, ordered on 2026-11-12 by user decision because the planned EX44 was out of stock; it ran in the production cluster behind a trial taint from 2026-12-13. § Until the AX42-1 arrives, on the Cloud sandbox node, stays in force. · **Extends:** [ADR042](ADR042-sandbox-cluster-substrate.md) (D3 — gVisor because the cloud nodes have no KVM), [ADR044](ADR044-sandbox-runtime-comparison.md) (watch item 2 — Kata on bare metal), [ADR047](ADR047-cloud-coding-agent-sessions.md), [ADR053](ADR053-node-instance-types.md) · **Amends:** nothing. ADR042 D3, ADR053 and [ADR002](ADR002-architecture.md) § Network stand as they were.

## Verdict (2026-12-28): no-go

bex keeps gVisor on its Cloud sandbox node. No sandbox runs on bare metal or under Kata.

**The measured basis** is the replay of § Decision step 3, which had to finish at least twice as fast under Kata on the AX42-1 as under gVisor on the Cloud node (§ Measured has every step):

| Runtime | Replay | Cloud gVisor ÷ this |
| --- | --- | --- |
| gVisor, Cloud `cpx42` | 337.6 s | 1 |
| Kata with Cloud Hypervisor, AX42-1 (the chosen VMM) | 171.0 s | **1.97** |
| Kata with QEMU, AX42-1 | 168.4 s | 2.01 |
| runsc (gVisor), AX42-1 | 172.3 s | 1.96 |

- **The gate was missed.** The chosen VMM reached 1.97 against 2.
- **The gain was the server's, not Kata's.** gVisor on the same server was as fast.
- **The need was met another way.** The scheduled routines finish on the Cloud node, and Docker runs in a sandbox under gVisor (w9-routine/m1116).
- **Going on meant starting over.** The production cluster rebuilt on 2026-12-18 has no bare-metal node, no `HetznerBareMetalHost` and no `CiliumNodeConfig`, and its private network has no vSwitch subnet.

**Who decided.** The `/loopx w6` orchestrator, on 2026-12-28, under the user's delegation of that day. It applied the gate as written; the user did not choose the outcome of this item.

**What it does not settle.** Render runs each sandbox in a microVM, and gVisor is the weaker boundary ([ADR042](ADR042-sandbox-cluster-substrate.md) D3). A microVM boundary comes back only as an item of its own, with its own capacity and cost.

**What was removed** (w6/m331/t009): the bare-metal manifest, its two host scripts and their checks, the cloud controller's Robot support, and the Robot credentials in the workflow and the secret list. `scripts/sandbox-probe.sh` stays, because it measures any node. The removed files are in git: `git show 2833e000d8:infra/clusterapi/overlays/hetzner-caph/sandbox-metal.yaml`.

**The server.** Cancelling server 3121194 and vSwitch 88064 was asked of the account owner on 2026-12-28. This record has no answer yet, so both may still be billed.

## Context

![The agent sandbox today, and the layers this ADR proposes to replace](assets/ADR105-agent-sandbox-hetzner-bare-metal.svg)

The upper part of the figure is the sandbox as it runs. The band at the bottom is the proposal, which was tried and not built (§ Verdict): the node, the isolation layer, the file path and scheduling would have changed, and everything else stayed.

On 2026-11-11 all eight scheduled `rt-*` routines failed on their first day with `ACP turn exceeded 1800000ms`. Raising the production turn bound to 4h ([ADR047](ADR047-cloud-coding-agent-sessions.md), amended the same day) lets them finish, but it does not make them fast. A probe inside a live agent sandbox (`ags-dbqdl84o6rds73e87pj0`, 2 vCPU / 4 GiB, gVisor `systrap`, rootfs through the gofer) measured why:

| Operation in the sandbox | Measured | Usual order on plain Linux (not measured here) |
| --- | --- | --- |
| Start 300 processes (`/bin/true`) | 19.9 s, about 66 ms each | under 1 s |
| Read 3,000 source files | 22.6 s, about 7.5 ms each | about 0.1 s |
| Create 2,000 small files | 10.9 s | about 0.1 s |
| Sequential write, 200 MB | 2.0 s | similar |

The probe ran while the agent was running two `go test` commands and a `tsc`, so the numbers include CPU contention: the sandbox had averaged 1.68 of its 2 cores over 54 minutes. Sequential I/O is fine. The cost is in system calls and file opens, which is what compilers, test runners and `node_modules` do all day. One `go build ./...` took 5 to 8 minutes; the same routine could not finish in 30.

The probe measured gVisor as bex runs it, not gVisor's floor. Two other costs sit in the same numbers:

- **A shared-vCPU node under load.** The sandbox pool is one `cx33` (`bex-sandbox-cx33`, shared vCPU), and the probe ran beside three builds. Steal time on the node was not read.
- **`overlay2 = "none"`.** The sandbox nodes turn off runsc's memory-backed rootfs overlay so that tenant writes reach the host rw layer the pause commit Job reads ([ADR042](ADR042-sandbox-cluster-substrate.md) D5). Every file open and write therefore crosses the gofer. That is the price bex chose for correct pause and resume. Kata does not have to pay it: the container rootfs is the host overlay snapshot shared into the guest over virtio-fs, so writes land where the commit Job already reads them.

### The probe re-run on today's node (m331 t001, 2026-11-12)

The probe was re-run with `scripts/sandbox-probe.sh` in two benchmark Pods on the production `cx33` sandbox node (`bex-sandbox-cgqq6-p8wcg`). Both used the agent image (`ghcr.io/bex-co/bex-agent-sandbox@sha256:2383…054f`) and the agent shape: 2 vCPU and 4 GiB limits, with requests at a quarter. One Pod ran under `runtimeClassName: gvisor`, with the pool's `overlay2 = "none"`. The other ran under runc, as the native floor on the same node at the same time.

The node was not idle. Session `ags-dbqdl84o6rds73e87pj0`, the source of the original probe, was still running on it and used 1.2 to 1.4 cores. The node ran at 48 to 67% CPU, and steal time read 0.0% over 30 s from the runc Pod's `/proc/stat`. Steal cannot be read any other way: node-exporter does not run on the tainted sandbox node, and gVisor virtualises `/proc/stat`.

The file probes use shell builtins on the rootfs (`/var/tmp`), not `/tmp`, which gVisor kept in memory until w4/m819. Times are the median of three runs.

| Probe | Original probe, inside the busy session | gVisor, own 2 vCPU | runc, same node |
| --- | --- | --- | --- |
| Start 300 processes | 19.9 s | 5.18 s (17 ms each) | 0.47 s (1.6 ms each) |
| Read 3,000 files | 22.6 s | 1.30 s (0.43 ms each) | 0.15 s |
| Create 2,000 files | 10.9 s | 0.82 s | 0.28 s |
| Sequential write, 200 MB | 2.0 s | 0.38 s | 0.38 s |

The replay ran once per runtime from cold Go, module and yarn caches. The Go half covers the four `lego/` workspace modules; the dashboard half is `yarn install` and `yarn typecheck`.

| Replay step | gVisor | runc | gVisor ÷ runc |
| --- | --- | --- | --- |
| `go mod download`, network-bound | 189 s (436 s in an earlier attempt) | 137 s | — |
| `go build`, four modules | 1,236 s | 767 s | 1.61 |
| `go vet`, four modules | 706 s | 366 s | 1.93 |
| `go test ./...` in `lego/types` | 44 s | 17 s | 2.6 |
| dashboard `yarn install` | 75 s | 45 s | 1.65 |
| dashboard `yarn typecheck` | 187 s | 166 s | 1.13 |
| **Total without the download** | **2,248 s** | **1,361 s** | **1.65** |

What this changes:

- **Contention made most of the original numbers.** In a sandbox of its own, gVisor starts processes 4 times faster and reads files 17 times faster than the original probe recorded.
- **gVisor's own cost is real but narrow.** On the same node it is 9 to 11 times runc for process start and file open, about 3 times for file create, and equal for sequential writes.
- **A cold build is mostly CPU.** The replay is 1.65 times slower under gVisor than runc on the same node. Even under runc, the Go half takes 19 minutes on 2 vCPU of a `cx33`.
  - So the runtime alone does not reach the step 3 gate of twice as fast. The gate compares Kata on the AX42-1 with gVisor on the `cx33`, so it can pass only with the AX42-1's faster cores. t006 separates the two with runc and runsc on the AX42-1.
  - The vCPU count and cold caches cost as much as the runtime. That is why the larger-template and warm-cache alternatives below were re-weighed.
- **Every session also downloads a Go toolchain.** The agent image ships Go 1.26.10, and `lego/go.work` requires 1.27.3 because `lego/cli/go.mod` does. So `go mod download` fetched go1.27.3 before the first build. Fixed since by w6/120: the image ships Go 1.27.4.

Render runs each sandbox in its own Firecracker microVM. bex chose Kata first and fell back to gVisor only because Hetzner Cloud nodes expose no `/dev/kvm` (ADR042 D3, verified on `cpx32` on 2026-07-28). ADR042 already says Kata "remains the choice if KVM-capable nodes (Hetzner dedicated/bare-metal) ever join". This ADR prices that step.

## Inputs

**Revenue.** The sandbox meter bills the allocated shape while running, at the AgentCore reference ([ADR030](ADR030-pricing.md), `pricing.yaml`): $0.0895 per vCPU-hour and $0.00945 per GB-hour. An agent sandbox is 2 vCPU / 4 GiB, so it bills **$0.2168 per sandbox-hour**. The session above confirms it: $0.116 of compute for a 32-minute turn.

**Cost.** These are Hetzner dedicated servers as the bex account's Robot order page sells them, read 2026-11-12. The account is Stargately, Inc., billed in USD with 0% VAT.

- Each price is the most a month can cost; below that cap the server bills by the hour.
- Setup fees are one-off and not refunded.
- Thread counts and CPU generations are the CPUs' public specifications, not read from Hetzner.

| Server | CPU | Threads | RAM | Disks | Max per month | Setup | Orderable on 2026-11-12 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| AX41-1-LTD | Ryzen 5 3600 (Zen 2, 2019) | 12 | 64 GB DDR4 | 2 × 512 GB | $69 | $0 | no |
| EX44-1-LTD | Core i5-13500 (2023), 6 performance + 8 efficiency cores | 20 | 64 GB DDR4 | 2 × 512 GB | $74 | $0 | no |
| AX42-1-LTD | Ryzen 7 PRO 8700GE (Zen 4) | 16 | 64 GB DDR5 | 2 × 512 GB | $89 | $39 | no |
| **AX42-1** | Ryzen 7 PRO 8700GE (Zen 4) | 16 | 64 GB DDR5, non-ECC | 2 × 512 GB NVMe Gen 4 | **$119** | $59 | yes |
| **EX63-1** | Core Ultra 7 265, 8 performance + 12 efficiency cores | 20 | 64 GB DDR5 | 2 × 1 TB NVMe | **$174** | $84 | yes |
| **AX102-1** | Ryzen 9 7950X3D (Zen 4) | 32 | 128 GB DDR5, non-ECC | 2 × 1.92 TB NVMe Datacenter Gen 4 | **$304** | $149 | yes |
| AX162-1-LTD | EPYC 9454P (Zen 4) | 96 | 128 GB DDR5 ECC | 2 × 3.84 TB NVMe Datacenter | $374 | $39 | not checked |

The stock-limited `-LTD` models are the cheapest. On 2026-11-12, every one checked was "Not available", including this ADR's EX44. ECC memory on a 64 GB node is AX42-2, at $219 a month plus $109 setup.

**Capacity model.** One slot is one agent sandbox: 2 vCPU and 4 GiB, plus 0.25 GiB assumed for the guest kernel and VMM. The host keeps 2 threads and 8 GiB.

- **Memory is never overcommitted.** A build inside the sandbox touches the memory it was given, so memory sets the ceiling: 13 slots in 64 GB, 28 in 128 GB.
- **The 0.25 GiB holds only if Kata is configured for it.** Kata sizes each VM as its `default_memory` plus the container's memory limit, and `default_memory` ships at 2048 MiB. Left at the default, an agent sandbox becomes a 6 GiB VM and a 64 GB node holds 9, not 13. The node sets `default_memory` small and declares the measured remainder as the RuntimeClass `overhead`, so the scheduler counts it and the pod cgroup contains it.
- **CPU is overcommitted up to that ceiling.** An agent session spends much of its life waiting on the model. The 84% CPU use measured above came from three parallel builds under gVisor's own overhead, which is the worst case and not the microVM case. The safe ratio is an assumption until measured on the node.

## Unit economics

| Server | Kind | Max per month | Slots without CPU overcommit | Slots at the memory ceiling | CPU overcommit at the ceiling | Cost per slot-hour at full use | Break-even sandbox-hours per month | Break-even use | Setup fee recovered after |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| AX41-1-LTD | dedicated | $69 | 5 | 13 | 2.6 : 1 | $0.0073 | 318 | 3.4% | — |
| **EX44-1-LTD** | dedicated | $74 | 9 | 13 | 1.4 : 1 | $0.0078 | 341 | 3.6% | — |
| AX42-1-LTD | dedicated | $89 | 7 | 13 | 1.9 : 1 | $0.0094 | 411 | 4.3% | 180 sandbox-hours |
| **AX42-1** (ordered) | dedicated | $119 | 7 | 13 | 1.9 : 1 | $0.0125 | 549 | 5.8% | 272 sandbox-hours |
| EX63-1 | dedicated | $174 | 9 | 13 | 1.4 : 1 | $0.0183 | 803 | 8.5% | 387 sandbox-hours |
| AX102-1 | dedicated | $304 | 15 | 28 | 1.9 : 1 | $0.0149 | 1,402 | 6.9% | 687 sandbox-hours |
| AX162-1-LTD | dedicated | $374 | 47 | 28 | none needed | $0.0183 | 1,725 | 8.4% | 180 sandbox-hours |
| `cx33` (today's node, out of stock) | cloud | $9.99 | 1 | 1 | none needed | $0.0137 | 46 | 6.3% | — |
| `cpx42` | cloud | $81.99 | 3 | 3 | none needed | $0.0374 | 378 | 17.3% | — |
| `cpx52` | cloud | $118.99 | 5 | 5 | none needed | $0.0326 | 549 | 15.0% | — |
| `cpx62` | cloud | $152.99 | 7 | 7 | none needed | $0.0299 | 706 | 13.8% | — |

- **Cost per slot-hour** is the monthly cap over 730 hours and the slots at the memory ceiling. Against $0.2168 of revenue, the compute margin at full use is 92% to 97% on the dedicated servers, 94% on the `cx33`, and 83% to 86% on the `cpx` nodes.
- **The cloud rows use the cloud node's capacity, not the bare-metal host's.** The `cpx` and `cx` prices are the Hetzner Cloud API's for fsn1, read 2026-11-12, with no setup fee and hourly billing. A cloud node runs gVisor, so a slot carries no VMM overhead (gVisor's own memory is not counted). The node keeps 1 vCPU and about 2 GiB for the system, the kubelet and the eviction threshold, and Hetzner's "GB" gives 0.946 GiB of capacity, as measured on the `cx33`. Their 2 GB per vCPU matches the slot's 4 GiB per 2 vCPU, so a cloud node fills its memory and its cores together and never needs CPU overcommit. A 4 vCPU / 8 GiB routine sandbox (§ Until the AX42-1 arrives) takes two slots.
- **Cloud against bare metal.** A `cpx` slot-hour costs 2.4 to 3 times the AX42-1's. The `cpx52` and the AX42-1 have the same monthly cap and the same 549 break-even hours, but the AX42-1 holds 13 slots to the `cpx52`'s 5, so it breaks even at 5.8% use where the `cpx52` needs 15.0%. The cloud node's advantages are hourly billing with no setup fee, delivery in minutes, and replacement surge-first.
- **Break-even** is where paid compute revenue covers the server. It depends only on the monthly cap: 341 paid sandbox-hours a month for the EX44 as planned (about 11 a day), and 549 for the AX42-1.
- **EX44 against AX41, $5 apart.** The EX44 has 20 threads to the AX41's 12 and a CPU four years newer. It reaches the memory ceiling at 1.4 : 1, where the AX41 needs 2.6 : 1. Its efficiency cores are slower than its performance cores, so once the node is busy a sandbox's speed depends on where the host scheduler places it.
- **Two servers for redundancy** double the break-even hours. A single server is a single point of failure for every session on it.
- **Today's pool for comparison.** One `cx33` cloud node costs $9.99 a month and breaks even at about 46 sandbox-hours a month. The EX44 as planned costs 7.4 times as much a month, and the AX42-1 about 12 times. That fixed cost was the whole downside while the `cx33` could be bought; on 2026-11-12 the whole `cx` line was out of stock, and the cloud nodes that can be bought cost more per slot than the AX42-1.

### What can be ordered today (2026-11-12)

- **The planned node is not orderable.** The cheapest servers sold now are AX42-1 ($119 + $59 setup), EX63-1 ($174 + $84) and AX102-1 ($304 + $149). Which of them to order, if any, is the user's to decide; the other path is to wait for `-LTD` stock. Until then m331 t002 stays blocked.
- **Break-even rises with the price.** It is 549 paid sandbox-hours a month for AX42-1, against 341 for the EX44.
- **Disk.** AX42-1's 2 × 512 GB has the EX44's limit: thirteen sandboxes at the 40 GB writable limit do not fit. EX63-1's 2 × 1 TB holds 13 of them, and AX102-1's 2 × 1.92 TB holds 28.
- **CPU.** The t001 replay showed a cold build is mostly CPU, so per-core speed matters more than thread count for one session. AX42-1 and AX102-1 are Zen 4 with every core alike. EX63-1 mixes performance and efficiency cores, so a session's speed depends on where the host scheduler places it.
- **ECC.** None of the three has ECC memory.

### What the numbers do not show

- **Break-even counts paid hours only.** The steady load today is bex's own eight daily routines: about 240 sandbox-hours a month at one hour each, worth $52 at list price, and not revenue. Platform-wide agent sandbox-hours were not measured for this ADR.
- **A faster sandbox bills fewer seconds.** If a routine drops from 60 minutes to 20, its compute revenue drops from $0.22 to $0.07, and the same break-even hours take about three times as many runs. That is acceptable: the same runs carried $0.30 to $0.67 of model cost per 30-minute turn, and the 30% model margin ([ADR091](ADR091-agent-model-pricing.md)) already exceeds the whole compute line. Compute is the minor revenue line of an agent session.
- **The real loss today is failed runs.** Nine of nine runs on 2026-11-11 billed compute and model usage and delivered nothing. Speed is worth more as completion rate than as margin.
- **Bare metal does not scale to zero.** A dedicated server is paid for the month and needs manual registration in Hetzner Robot before Cluster API can use it.
- **Not costed:** engineering time, the extra IPv4 address, free allowances and discounts, and further Hetzner price changes.

## Decision

The goal is to try bare metal and serve real agent sessions from it, not to run a throwaway benchmark.

1. **Rent one AX42-1 as the first production sandbox node** (user decision, 2026-11-12). The planned EX44 was out of stock; § What can be ordered today lists the options. The AX42-1 was ordered in Robot on 2026-11-12: FSN1, rescue system, one primary IPv4, and the `bex` SSH key. It costs at most $119 a month, billed hourly, plus a $59 setup fee that is not refunded. If the gate in step 3 fails, it is cancelled and only the hours used and the setup fee are lost.
2. **Run Kata Containers on it behind one neutral `sandbox` RuntimeClass whose handler each node maps to its own runtime.** The RuntimeClass names handler `bex-sandbox`. The cloud sandbox node's containerd maps `bex-sandbox` to runsc and the AX42-1's maps it to Kata, so the node a Pod lands on decides its runtime. OpenSandbox and bex-api do not choose a runtime. They cannot today: the OpenSandbox server takes one runtime class for every sandbox (`[secure_runtime] k8s_runtime_class` in `deploy/opensandbox/sandbox-cluster.toml`) and one BatchSandbox template. Each node carries a `bex.co/sandbox-runtime` label (`gvisor` or `kata`), so it is always visible which runtime a sandbox ran under. The `gvisor` class stays until no Pod uses it.
3. **Gate real traffic on evidence.** Until the gate passes, the AX42-1 carries a trial taint that no sandbox template tolerates, so no customer session lands on it. Measure the four probe operations and a scripted replay of the `rt-unify-duplicates` routine's build and test commands on every substrate. The replay is the gate measure because it is repeatable: a routine's wall time also moves with the model's choices and latency. Proceed when the replay finishes at least twice as fast and the ADR042 controls listed below hold under Kata. Otherwise keep gVisor, cancel the server, and close this ADR as rejected. One real routine run on the node is the production check after the gate.
4. **Every sandbox prefers the AX42-1, and the cloud node takes the overflow through the scheduler.** Removing the trial taint opens the node to every workspace at once. There is no per-workspace switch, because nothing in the create path knows the node. Preference comes from scheduling alone. The sandbox template gets a preferred node affinity for the `kata` runtime label, and the cloud sandbox node gets a `PreferNoSchedule` taint. The scheduler scores with `MostAllocated` (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`), which favours the fuller, smaller cloud node, and `ImageLocality` favours whichever node has the image cached. The default plugin weights are TaintToleration 3 and NodeAffinity 2, against 1 each for those two, so the preference wins. When the AX42-1 is full, cordoned or down, a new sandbox lands on the cloud node under gVisor with no retry in bex-api. Base sandboxes follow the same template, so they move too. That matches Render, which runs every sandbox in a microVM. Keeping the node for agent sandboxes only would need a per-create scheduling knob. The OpenSandbox create request has none: it carries image, entrypoint, limits, requests, env, metadata and timeout (`lego/backend/internal/sandbox/client.go`). That variant is a follow-up if base sandboxes crowd agent sessions off the node. Rollback is restoring the trial taint: running sandboxes keep running and new ones go to the cloud node.
5. **Size the node conservatively, and let allocatable memory be the cap.**
   - **Memory request equals the limit for every sandbox.** That is a change. bex-api requests a quarter of both limits today (`requestFor`, `lego/backend/internal/sandbox/meter.go`), so an agent sandbox asks for 500m CPU and 1 GiB against limits of 2 vCPU and 4 GiB. At that request the scheduler would place about 40 agent sandboxes on the AX42-1. Under Kata that is unsafe: the page cache a build fills stays inside the guest, where the host cannot reclaim it, so each VM grows toward its full size. Base sandboxes share the template and can land on the AX42-1 too, so the rule covers them as well. The cost is density on the cloud node, where a `cx33` then holds one agent sandbox or three base ones by request.
   - **The CPU request stays at a quarter of the limit**, as today. CPU pressure measured at 12 concurrent sandboxes decides whether it rises.
   - **Kata `default_memory` is set small,** with the remainder declared as RuntimeClass `overhead` and `sandbox_cgroup_only` on, so the VMM and virtiofsd are charged to the pod.
   - **Kubelet reservations are set so allocatable memory holds 12 agent sandboxes.** No separate counter exists. Raise the cap only after measuring CPU pressure with real sessions.
6. **Grow by memory before cores.** When sustained use passes half the slots, add a second server for redundancy or move to an EX63, which adds ECC memory, up to 192 GB, and 1 TB disks.

### Known limits of the AX42-1 as a production node

- **Non-ECC memory.** Bit errors are not corrected. Accepted for ephemeral sandboxes whose work is pushed to git; not acceptable for durable state.
- **Disk.** Mirrored, the two 512 GB disks give about 512 GB, and thirteen sandboxes at Render's 40 GB writable limit do not fit. The node needs a per-sandbox quota or a disk-pressure alert.
- **Fewer threads.** The AX42-1 has 16 threads to the EX44's 20, every core alike (Zen 4). At the 13-sandbox memory ceiling, CPU is overcommitted 1.9 : 1 instead of 1.4 : 1. The 12-sandbox cap in step 5 stays until CPU pressure is measured.
- **Stock.** The EX44 is only sold as the stock-limited EX44-1-LTD. It was not orderable on 2026-11-12; § What can be ordered today lists what was.
- **One host cannot be replaced surge-first.** The production rule (user rule 2026-11-04, `infra/clusterapi/overlays/hetzner-caph/README.md`) adds a machine before removing one. A one-server pool has no second machine, so a template change or a remediation reprovisions the AX42-1 in place. Sandboxes running on it end, and new ones overflow to the cloud node until it is back. The user accepted this exception on 2026-11-11 for the single agent sandbox server. A second server is the way out of it, under step 6.

### What joining the cluster takes

The cloud nodes rely on four things a dedicated server does not have. Each one needs its own step before the node is Ready.

- **The private network.** Every cluster-internal path rides CAPH's `bex` Cloud Network (`10.10.0.0/16`): kubeadm advertises private IPs, Cilium's `devices` and `direct-routing-device` are pinned cluster-wide to `enp7s0`, and the WireGuard and VXLAN tunnels run between private node IPs ([ADR002](ADR002-architecture.md) § Network, `.github/workflows/app-cluster.yml`). A dedicated server reaches it only through a Robot vSwitch coupled to the `bex` network as a vSwitch subnet. The VLAN interface is limited to MTU 1400, where Cloud servers get 1450. Three consequences follow:
  - The node needs a per-node Cilium device setting (`CiliumNodeConfig`).
  - Large packets between the two kinds of node must be tested, and if they drop, Cilium's MTU must come down cluster-wide.
  - The `bex` network is CAPH-owned and treated as immutable. A subnet added outside CAPH must survive CAPH's reconcile.
- **The cloud controller manager.** The installed hcloud CCM has no Robot support. Without it, the node keeps the `node.cloudprovider.kubernetes.io/uninitialized` taint and nothing schedules there. Robot support needs `robot.enabled`, Robot credentials in the CCM secret, and a node the CCM can match by its `hrobot://` provider ID or by a hostname equal to the server's Robot name. The CCM does not report vSwitch IPs. It forwards the kubelet's `--node-ip` as the InternalIP, so the kubelet sets `--node-ip` to the vSwitch address. Hetzner's guide for Robot servers on a private network also sets the chart's `networking.enabled` to false with `HCLOUD_NETWORK` passed directly; bex sets it to true today.
- **The node firewall.** Cloud nodes expose only SSH and ICMP on their public interface through the `bex-app-nodes` Cloud Firewall (`infra/terraform/main.tf`), which notes that VXLAN on `:8472` is unauthenticated. Cloud Firewalls do not apply to dedicated servers. The AX42-1 drops every other inbound port on its public interface with host nftables from bootstrap, and the Robot firewall is a second layer.
- **The node image.** Cloud nodes boot a baked Cloud snapshot (`infra/packer/`) that carries pinned runc, containerd and kubeadm, the patched kubelet behind `kubectl logs` record framing (w4/m200), and a pinned kernel. A dedicated server cannot boot a Cloud snapshot. Its bootstrap installs the same pinned artifacts against the same digests, and a validator keeps the two in step.

Three smaller items:

- The hcloud-csi node plugin must not run on the node, because Cloud volumes cannot attach to a dedicated server. No sandbox uses a volume today.
- CAPH's CSR controller must approve the kubelet-serving certificate for the vSwitch address. The API server verifies kubelet certificates, and session exec rides that path.
- The edge Load Balancer selects targets by the CAPH Cloud label, so the AX42-1 is never an ingress target. That stays true only while the CCM owns no `LoadBalancer` Service.

### What the first weeks must also answer

- **Hypervisor backend.** Kata with Firecracker needs the devmapper snapshotter and cannot resize after boot. On devmapper the rootfs is a block device inside the guest, so the kubelet cannot account the sandbox's ephemeral storage, and the pause commit Job may not read a consistent rootfs. Cloud Hypervisor and QEMU share the host overlay over virtio-fs and keep both working. Measure those two first; measure Firecracker only if commit and storage accounting are shown to work on devmapper.
- **ADR042 controls under Kata.** The sandbox admission policy, the per-workspace egress deny, and the rootfs-commit pause and resume were all verified on gVisor and need the same verification on Kata. Pause on one runtime and resume on the other must work in both directions, because overflow can move a resumed sandbox between them.
- **`/tmp` across a pause.** gVisor mounted `/tmp` as an internal tmpfs, so it was lost on pause, until w4/m819 kept that tmpfs off `/tmp` with a read-only mount under it ([ADR104 D4](ADR104-sandbox-render-parity.md#d4--snapshots)); `/tmp` is now part of the rootfs the commit captures under gVisor. Under Kata it is too; verify that it stays so on the AX42-1.
- **Density.** The 0.25 GiB per-VM overhead and the CPU overcommit ratio are assumptions. Measure idle and build-time memory per microVM, and CPU pressure at the 12-sandbox cap.
- **Memory snapshots.** Firecracker can snapshot memory, which is the gap behind ADR104 D5 (`runtime` snapshots). Out of scope here, but record whether the chosen backend keeps that door open.

## The AX42-1 in the cluster (w6/m331, 2026-12-13)

This section records the trial as it ran. The manifest and scripts it names were removed on 2026-12-28 (§ Verdict), and nothing in it is still running.

Hetzner delivered the AX42-1 on or before 2026-12-13 (Robot server 3121194, FSN1-DC4). It joined the production cluster the same day as `bm-bex-3121194`, tainted so that nothing but DaemonSets and hand-made benchmark Pods runs on it.

### How it joins

- **Provisioning.** CAPH provisions it from a `HetznerBareMetalHost` (`infra/clusterapi/overlays/hetzner-caph/sandbox-metal.yaml`). It boots the rescue system, installs Ubuntu 24.04 with installimage on a RAID 1 over both NVMe disks, and runs the KubeadmConfig through cloud-init. Hetzner's image ships cloud-init disabled, so the post-install script installs and enables it.
- **The node image.** The same post-install script installs what the packer bake does, at the same pins and digests: kernel 6.8.0-155, runc 1.5.1, containerd 2.3.3, kubeadm 1.35.12 and the patched kubelet. `scripts/clusterapi-validate.sh` fails when the two drift. The kernel's own grub hook does not run in installimage's chroot, so the script regenerates the menu itself; the first install booted the image's 6.8.0-149 until it did.
- **The vSwitch.** The node's InternalIP is its vSwitch address, `10.10.64.10`, on VLAN 4000 at MTU 1400, and the kubelet's `--node-ip` is that address.
- **The CCM and CAPH.** The CCM, now with Robot support, matches the node by its Robot name. CAPH sets that name to the constant hostname `bm-bex-3121194`. The CCM sets the provider ID `hrobot://3121194`, which CAPH expects through the HetznerCluster's `use-hrobot-provider-id-for-baremetal` annotation.
- **Serving certificates.** CAPH approves a kubelet's serving certificate only for addresses it recorded in the rescue system, which has no VLAN. `scripts/capi-metal-host-vswitch.sh` adds the vSwitch address once; without it CAPH would deny every serving CSR, and `kubectl exec` and `logs` would fail.
- **Cilium.** A `CiliumNodeConfig` sets the node's `devices` and `direct-routing-device` to the VLAN and its MTU to 1400. Cilium health reaches all 17 nodes, and WireGuard has 16 peers.
- **The public interface.** Host nftables drop every inbound port on it except SSH and ICMP. A full TCP scan from outside finds only 22; UDP to 8472 and 51871 is counted and dropped. The Robot firewall is a second, stateless layer (`scripts/metal-robot-firewall.sh`). It also filters the vSwitch, so its first rule admits `10.10.0.0/16`: a first version without that rule cut the API server off the kubelet for about eight minutes.
- **No Cloud volumes.** The hcloud-csi node plugin stays off the node through its own chart's affinity, which excludes `instance.hetzner.cloud/provided-by=robot`.

### Large packets from Cloud nodes are dropped

**No decision is needed.** The node is gone, and no MTU was changed anywhere. Whoever joins a dedicated server to the `bex` network again meets this limit first: 1,400 bytes from a Cloud node to the vSwitch, where Cloud nodes send 1,450.

The vSwitch carries at most 1,400-byte packets. Hetzner's gateway between the Cloud network and the vSwitch drops anything larger arriving from a Cloud node, with or without the don't-fragment bit, and sends no ICMP back. So path MTU discovery cannot find the limit.

| From | To | Result |
| --- | --- | --- |
| a Cloud node, 1,400-byte packet | the AX42-1's vSwitch address | delivered |
| a Cloud node, 1,428 or 1,450 bytes | the AX42-1's vSwitch address | dropped silently |
| a Pod on the AX42-1, its full route MTU (1,255) | a Pod on the Cloud sandbox node | delivered |
| a Pod on the Cloud sandbox node, its full route MTU (1,305) | a Pod on the AX42-1 | dropped silently |
| the same, up to 1,255 bytes | a Pod on the AX42-1 | delivered |
| 10 MB over TCP, either way |  | delivered, 84 Mbit/s |

- **TCP works.** Each side advertises an MSS from its own route MTU, so the Cloud side sends segments that fit.
- **What breaks.** Any packet from a Cloud node toward a Pod on the AX42-1 whose tunnelled size passes 1,400 bytes. That covers ICMP, unfragmented UDP and a DNS reply larger than about 1,230 bytes from CoreDNS. CoreDNS's default 1,232-byte EDNS buffer allows such replies.
- **The options** as they stood, none taken:
  1. **Lower Cilium's MTU cluster-wide to 1400** (`mtu: 1400` in `app-cluster.yml`). Every Pod's route MTU falls by 50 bytes, and each Cilium agent restarts once. Pods created before the change keep their old route MTU until they restart.
  2. **Keep the cluster MTU, and give every Cloud node a route to `10.10.64.0/24` with MTU 1400**, through a DaemonSet or the node bootstrap. Only traffic to the vSwitch changes: the Cloud kernel then fragments the tunnel packets, which carry no don't-fragment bit. This is not yet tested.
  3. **Accept it.** TCP works and the sandboxes' own traffic is TCP, but the DNS edge stays.

### Kata on the node

- **The release.** Kata Containers 4.4.0 is installed from the static release, verified against a SHA-256 pinned in the repository. It is the rust runtime (`/opt/kata/runtime-rs`), with handlers `kata-clh` (Cloud Hypervisor) and `kata-qemu`. runsc is installed beside them with the Cloud pool's digests and `overlay2 = "none"`.
- **A guest kernel each.** A Pod under either Kata handler reports guest kernel 6.18.62; one under runsc reports `4.19.0-gvisor`; the host runs 6.8.0-155.
- **VM sizing.** `default_memory` is 256 MiB rather than the shipped 2,048, so a Pod with a 4 GiB limit is a 4,128 MiB VM. With `static_sandbox_resource_mgmt` the VM also gets one vCPU beyond the Pod's CPU limit.
- **The VMMs cannot share the guest image at once.** Cloud Hypervisor holds a read lock over the whole guest image, and QEMU refuses to start beside it: "Failed to get "consistent read" lock". Two Cloud Hypervisor VMs share it fine. Whichever VMM t006 picks is the only one the node will map, so this matters only for measurements, which run one VMM at a time.

### Measured: gVisor against each Kata backend (t006, 2026-12-14)

`scripts/sandbox-probe.sh` ran in hand-made benchmark Pods, each with:

- the deployed agent image (`ghcr.io/bex-co/bex-agent-sandbox@sha256:9ade13…cab9`);
- the routines' `agent-4c-8g` shape: 4 CPU and 8 GiB limits, 1 CPU and 2 GiB requests;
- the warm Go cache (`PROBE_WARM=1`), as § What the interim setup measured;
- a clone of `bex` at `2fce26c595`.

Every run had a fresh Pod, so no run reused another's build cache. Each figure is the median of three runs; runc ran six probe runs. One Pod ran at a time on the AX42-1, which carried nothing else but DaemonSets.

The Cloud baseline ran on the new `cpx42` sandbox node `bex-sandbox-625vp-vqhxm`, w5/m988's 1.35 roll of that pool, before any session had landed on it.

`dashboard typecheck` now outgrows Node's default heap at this size, so every counted run sets `NODE_OPTIONS=--max-old-space-size=6144`. Four earlier runs without it, three runc and one runsc, are left out.

| Step | gVisor, Cloud `cpx42` | runc, AX42-1 | runsc, AX42-1 | Kata Cloud Hypervisor | Kata QEMU |
| --- | --- | --- | --- | --- | --- |
| Start 300 processes | 2.28 s | 0.18 s | 0.62 s | 0.39 s | 0.38 s |
| Read 3,000 files | 0.240 s | 0.042 s | 0.094 s | 0.298 s | 0.293 s |
| Create 2,000 files | 0.47 s | 0.085 s | 0.142 s | 0.30 s | 0.31 s |
| Sequential write, 200 MB | 0.35 s | 0.19 s | 0.21 s | 0.41 s | 0.40 s |
| `go build`, four modules | 78.1 s | 37.9 s | 49.9 s | 48.6 s | 47.9 s |
| `go vet`, four modules | 75.4 s | 31.4 s | 44.5 s | 39.7 s | 38.9 s |
| `go test ./...` in `lego/types` | 11.2 s | 3.1 s | 6.1 s | 5.6 s | 5.4 s |
| dashboard `yarn install` | 22.6 s | 8.2 s | 11.3 s | 13.1 s | 12.7 s |
| dashboard `yarn typecheck` | 148.9 s | 54.7 s | 60.6 s | 63.8 s | 63.4 s |
| **Replay** | **337.6 s** | **135.2 s** | **172.3 s** | **171.0 s** | **168.4 s** |
| Cloud gVisor ÷ this | 1 | 2.50 | 1.96 | 1.97 | 2.01 |

- **The gain is the host's cores, not the runtime.** Kata on the AX42-1 is no faster than runsc on the same server (171 s against 172 s), and both are 1.27 times runc. gVisor on the `cpx42` is 2.5 times runc on the AX42-1.
- **The step 3 gate sits on the line.** It asks for the replay at least twice as fast under Kata on the AX42-1 as under gVisor on the Cloud node. QEMU reaches 2.01 and Cloud Hypervisor 1.97; the three runs of each spread less than 1%.
  - The Kata VM gets one more vCPU than the Pod's limit, five against four, and still does not beat runsc.
  - It was applied as written on 2026-12-28, to the chosen VMM's 1.97: no-go (§ Verdict).
- **The kinds of cost differ.**
  - Kata starts processes in 0.39 s, against 0.62 s for runsc and 0.18 s for runc.
  - Small-file opens and creates over virtio-fs are the slowest of all: reading 3,000 files takes 0.30 s, more than gVisor's gofer on either host.
  - Builds are CPU-bound enough that it evens out.
- **Memory per VM, idle.** A 2 CPU / 4 GiB agent-shaped Pod idles at 298 MiB in its pod cgroup under Cloud Hypervisor, against 316 MiB under QEMU. That covers the VMM, virtiofsd, the shim and the guest memory touched so far; `sandbox_cgroup_only` puts all of them in the pod cgroup.
- **QEMU's guest memory lives on `/dev/shm`.** Its file backend is capped at half the host's RAM (31 GiB), which is seven agent sandboxes. Cloud Hypervisor's is not on that tmpfs.
- **Chosen VMM: Cloud Hypervisor.** Its replay is within 2% of QEMU's, it idles lower, and it has no `/dev/shm` cap. It is the smaller, Rust device model. QEMU cannot run beside it on the same guest image anyway (§ Kata on the node), so the node maps one VMM.
- **Twelve agent sandboxes at once.** Twelve 2 CPU / 4 GiB Pods under Cloud Hypervisor ran the replay at the same moment, each a 3-vCPU, 4,352 MiB VM.
  - **Memory overhead.** A full replay fills the guest's memory, and the host never gets it back: `reclaim_guest_freed_memory` is off.
    - With no RuntimeClass overhead, and again with 384 MiB, the host's memcg OOM killer ended every VM partway. The pod cgroup holds the guest's memory, the VMM, virtiofsd and their kernel memory, and the container limit alone does not cover them.
    - With `overhead.podFixed.memory: 1Gi` all twelve finished. Each VM held 4.4 GiB afterwards, and each pod cgroup peaked at its 5 GiB limit by reclaiming page cache.
    - So the RuntimeClass overhead is **1 GiB**, not the 0.25 GiB § Inputs assumed. An idle VM takes about 0.3 GiB.
  - **Slots.** Twelve slots then need 60 GiB, and today's reservations leave about 58 GiB allocatable, so 11 fit. Step 5 sets the reservations for twelve, and 52.5 GiB was in use with all twelve at their peak.
  - **CPU.** Host CPU pressure (`some avg10`) held at about 72% and the load average near 34 on 16 threads. Each VM's replay took about 1,070 s against 171 s alone, 6.3 times longer. That is the worst case: twelve builds at once.
  - The AX42-1's cores are all alike, so no sandbox lands on a slower core.
- **Not measured:** gVisor's KVM platform on the AX42-1 (§ Alternatives considered), and Firecracker, which needs devmapper.

## Until the AX42-1 arrives: the cloud sandbox node (2026-11-12)

m331 is parked until 2026-12-12, because Hetzner's delivery is expected to take weeks. Meanwhile the routines fail on the cloud sandbox node's capacity, not on gVisor's speed.

**What the routines did on 2026-11-12,** under the 4 h turn bound. Read from production `agent_automation_runs`, joined to each session's first turn:

| Outcome | Runs | Routines, with the time each ran |
| --- | --- | --- |
| Completed | 2 | `rt-fix-logic-bugs` (3 h 34 min), `rt-fix-prod-crashes` (3 h 06 min) |
| Sandbox terminated before completion | 3 | `rt-normalize-abstractions` (1 h 26 min), `rt-remove-dead-code` (6 min), `rt-simplify-logic` (1 h 28 min) |
| Sandbox status unavailable beyond the retry window | 1 | `rt-flatten-abstractions` (2 h 24 min) |
| Ran out of memory | 1 | `rt-unify-duplicates` (2 h 26 min) |
| Not created | 1 | `rt-prune-useless-tests`: trust tier T0 allows the workspace two platform-model sessions at once |

- **They overlap.** The eight routines start hourly from 08:00 to 15:00 UTC and run 1.5 to 4 hours. Four ran at once from 11:00 to 11:34 UTC.
- **On one small node.** Each agent sandbox has limits of 2 vCPU and 4 GiB and requests a quarter of that. The only sandbox node is a `cx33`: 4 vCPU and 7.5 GiB allocatable, with no kubelet reservations. Four sandboxes hold 16 GiB of memory limits on it, 2.1 times what it has.
- **w9-routine/m349 t006 waits on the same choice.** It names the fix: kubelet reservations, a longer not-ready toleration for sandbox pods, and a larger pool.

**The cheap cloud line is out of stock.** Read from the Hetzner Cloud API on 2026-11-12:

| Type | vCPU / RAM | $ per month | fsn1 | nbg1 | hel1 |
| ---- | ---------- | ----------- | ---- | ---- | ---- |
| cx23 | 2 / 4 GB   | 6.49        | no   | yes  | yes  |
| cx33 | 4 / 8 GB   | 9.99        | no   | no   | no   |
| cx43 | 8 / 16 GB  | 18.49       | no   | no   | no   |
| cx53 | 16 / 32 GB | 34.99       | no   | no   | no   |

Since 09:30 UTC, three machines in other pools (two `cx33`, one `cx43`) have failed in fsn1 with `resource_unavailable`. All three locations are in the `eu-central` network zone, so a node outside fsn1 could join the cluster, but they have no stock either.

**Options for the sandbox node now.** The table assumes:

- Hetzner's "GB" gives 0.946 GiB of node capacity, as on today's `cx33` (7.57 GiB of "8 GB").
- Kubelet reservations and the eviction threshold take about 2 GiB, until t006 sets them.
- The routines move to a 4 vCPU / 8 GiB template; customers' agent sessions stay at 2 vCPU / 4 GiB.
- gVisor's own memory per sandbox is not counted.

| Type | vCPU / RAM | $ per month | Times today's node | Memory after reservations | Fits at full memory limits |
| --- | --- | --- | --- | --- | --- |
| cpx42 | 8 shared / 16 GB | 81.99 | 8.2 | about 13 GiB | one routine and one customer session (12 GiB); two routines hold 16 GiB, 1.2 times it |
| cpx52 | 12 shared / 24 GB | 118.99 | 11.9 | about 20.7 GiB | two routines and one customer session (20 GiB) |
| cpx62 | 16 shared / 32 GB | 152.99 | 15.3 | about 28.3 GiB | three routines and one customer session (28 GiB); four routines, as at 11:00, hold 32 GiB |

- **cpx42** costs least. It has `cx43`'s shape, so the pool can return to `cx43` ($18.49) when stock does, and what fits stays the same. _Amended 2026-12-28 (the user, w22/m1232): the pool runs one `cx53` ($34.99) instead, since 04:41Z that day. On 2026-12-28 the node's root filesystem held 224 GiB of 300, 152 GiB of it images, and a `cx43`'s disk is 160 GB; a `cx53` has the cpx42's 320 GB disk and twice its memory, 16 vCPU / 32 GB. It moved once a probe create of a `cx53` succeeded in fsn1 ([ADR053 § Fallback](ADR053-node-instance-types.md#fallback-fsn1-cx-stock-out)). The new node pulled the 2.5 GB agent image in 2 minutes 3 seconds, and the first agent session on it started 42 seconds after it was scheduled._
- **cpx52** holds two routines at the larger size and a customer session with no memory overcommit. With the schedule spread so that at most two routines overlap, that covers them. It costs the same as the AX42-1's monthly cap, which buys 16 dedicated threads and 64 GB.
- **cpx62** is the option for more concurrency: a trust tier above T0, or the schedule left as it is.
- **Unit economics.** § Unit economics carries the three options as rows beside the dedicated servers. With the `cx` line out of stock, every cloud option costs more per slot than the AX42-1: $0.0299 to $0.0374 a slot-hour against $0.0125.
- **Choice:** cpx42, the user's decision on 2026-11-12 (§ What the interim setup measured).
- **The signal for growing the pool (w10/m497, 2026-11-18).** On 2026-11-17 and 18, seven sessions failed because their pods could not be placed on the cpx42 for lack of memory (requests at 99.9% of allocatable). Such a session now waits up to an hour for a machine instead of failing ([ADR047 § w10/m497](ADR047-cloud-coding-agent-sessions.md#w10m497--a-full-sandbox-pool-waits-for-a-machine-every-other-start-failure-names-its-cause-2026-11-18)). Waiting changes no capacity, so the pool's size stays this decision. Its evidence is the `AgentSandboxPoolFull` alert, which fires when sessions have waited 15 minutes, `bex_agent_session_sandbox_waiting` and `bex_agent_session_sandbox_wait_seconds{outcome}` (the `gave_up` count is the sessions the pool still failed). They sit on the bex-api dashboard's "Agent sessions waiting for a sandbox machine" panel.

**Independent of the choice:**

- **Spread the schedule.** Moving the routines' start times so that at most two overlap costs nothing and lowers the peak on any node.
- **Warm build caches** (§ Alternatives considered: do it regardless). Done in w6/m354 t006 for Go, in the agent image itself rather than a separate template: the third-party packages of the four `lego/` modules, their module trees and their vet facts, in a layer that changes only with the dependencies (`lego/agent-image/README.md` § Warm Go dependency cache). Locally, `go build` over the four modules fell from 29 s to 17 s and `go vet` from 35 s to 10 s, and the module download (137 to 436 s in the sandbox) is gone. The repo is public, so the cache exposes nothing; it adds about 3.4 GB to the image, pulled once per dependency change. The dashboard's yarn cache is not included.
- **A larger routine template.** An automation already names its template (`agentConfig.template`). The routines can move to 4 vCPU / 8 GiB without changing customers' sessions or their price.
- **How to re-measure.** `POST /v1/agent-automations/{id}/run` starts a routine on demand. Time it from its first turn's `started_at` to `completed_at`. A run's `settledAt` is when the session was accepted, not when it finished.

**What the interim setup measured (w6/m354, 2026-11-13).** The user chose the cpx42 on 2026-11-12. The pool has run one since 00:02 UTC on 2026-11-13, with kubelet reservations, the routines on `agent-4c-8g`, a three-hour schedule, a warm Go dependency cache in the agent image and 30Gi of ephemeral storage. The t001 replay (`scripts/sandbox-probe.sh`; `PROBE_WARM=1` keeps the image's cache) ran in a sandbox-shaped Pod on it: gVisor, 4 CPU / 8Gi, the deployed agent image.

| Replay step | t001: `cx33`, 2 vCPU, cold | cpx42, 4 vCPU, cold | cpx42, 4 vCPU, warm cache |
| --- | --- | --- | --- |
| `go mod download` | 189 s | 117 s | none (in the image) |
| `go build`, four modules | 1,236 s | 428 s | 101 s |
| `go vet`, four modules | 706 s | 249 s | 89 s |
| `go test ./...` in `lego/types` | 44 s | 15 s | 15 s |
| dashboard `yarn install` | 75 s | 42 s | 42 s |
| dashboard `yarn typecheck` | 187 s | 121 s | 121 s |
| **Total** | **2,437 s** | **971 s** | **367 s** |

- **The replay is 6.6 times faster**, still under gVisor. Twice the CPUs on a less contended node account for 2.5 times, and the warm cache for the rest: `go build` is 12 times and `go vet` 8 times faster than on the `cx33`.
- **It beats runc on the old node.** t001's runc replay took 1,361 s without the download; the warm gVisor replay takes 367 s in all. This is the step 3 gate's comparison, and it now favours the cloud node: on the AX42-1, Kata has to beat 367 s, not 2,437 s. t006 measures it.
- **The dashboard half is now the larger part** (163 of 367 s). Its yarn cache is not baked.

**What the routines did on the interim setup (2026-11-13 UTC).** Each turn is timed from its `started_at` to `completed_at`:

| Run | Setup | Turn | End |
| --- | --- | --- | --- |
| `rt-unify-duplicates`, on demand | cold, 10Gi | 49 min 34 s | evicted: ephemeral storage over 10Gi (t009 raised it to 30Gi) |
| `rt-simplify-logic`, scheduled 02:00 | warm, 10Gi | 22 min 27 s | `AGENT_MODEL_SPEND_CAP_REACHED`; disk at 4.6Gi |
| `rt-unify-duplicates`, on demand | warm, 30Gi | 7 min 47 s | `AGENT_MODEL_SPEND_CAP_REACHED` |
| `rt-unify-duplicates`, on demand 07:02 | warm, 30Gi | 68 min 24 s | out of memory at 8 GiB: the go command's work directory was in gVisor's memory-backed `/tmp` (w6/124 moved it to `/var/tmp`) |
| `rt-fix-logic-bugs`, scheduled 08:00 | warm, 30Gi | **41 min 43 s** | completed: PR #142 (3 h 34 min on 2026-11-12) |
| `rt-unify-duplicates`, on demand 09:47 | warm, 30Gi, `/var/tmp` | **61 min 56 s** | completed: PR #143 (out of memory after 2 h 26 min on 2026-11-12) |

- **The first two completed routines are 2.6 to 5 times faster than on the `cx33`.** `rt-fix-logic-bugs` took 41 min 43 s against 3 h 34 min. `rt-unify-duplicates`, which ran out of memory after 2 h 26 min on 2026-11-12, completed in 61 min 56 s, with 82 s more before the turn for the sandbox to start.
- **CPU is now the bound, not memory or disk.** The 09:47 run, sampled every two minutes: about 11 minutes reading code at 0.5 to 1.4 cores, then 48 minutes at 3.8 to 4.0 of its 4 cores while it ran `go test ./...`, `go vet` and the linters over and over. Its memory peaked at 6.2 of 8 GiB and its disk at 4.9 of 30 GiB. A larger template (6 or 7 of the cpx42's 7 allocatable cores) would shorten that part, at one routine per node; so would a routine that tests only the packages it changed.
- **Model spend is small.** The 09:47 run cost $0.25 of platform-model spend in 62 minutes.
- **The spend cap no longer stops them.** The bex workspace (Scale plan, never paid before) sat at trust tier T0's $10 until 09:50:32, when its 09:47 run's first model request found $10.50 unbilled. bex charged the card $10.50 in that request (paid 4.9 s later, ADR091 D10.2a, w6/m362), the workspace moved to T1 with the $100 cap set on 2026-11-13, and the session continued.

**The first full day with the cap cleared (2026-11-13 08:00 to 2026-11-14 08:00 UTC).** Read on 2026-11-16 from `agent_automation_runs`, joined to each session's turns. By then migration 0256 had repaired the turns the idle reap re-stamped (w6/126), so each `completed_at` equals the turn's last transcript row. A feedback turn is one that bex's PR feedback (ADR047 D11) started after a check failed or a review arrived on the routine's pull request.

| Routine, scheduled UTC | Turn 1 | Feedback turns | End | 2026-11-12 on the `cx33` |
| --- | --- | --- | --- | --- |
| `rt-fix-logic-bugs`, 08:00 | 41 min 43 s | 4 min 51 s | PR #142 | completed, 3 h 34 min |
| `rt-fix-prod-crashes`, 11:00 | 53 min 44 s | 8 min 51 s | PR #144 | completed, 3 h 06 min |
| `rt-flatten-abstractions`, 14:00 | 1 h 24 min 56 s | none | out of memory at 8 GiB | status unavailable, 2 h 24 min |
| `rt-normalize-abstractions`, 17:00 | 1 h 19 min 58 s | 12 min 20 s | PR #145 | terminated, 1 h 26 min |
| `rt-prune-useless-tests`, 20:00 | 1 h 45 min 49 s | 37 min 55 s | PR #146 | not created (T0) |
| `rt-remove-dead-code`, 23:00 | 1 h 45 min 53 s | none | PR #148 | terminated, 6 min |
| `rt-simplify-logic`, 02:00 | 10 min 23 s | none | PR #149 | terminated, 1 h 28 min |
| `rt-unify-duplicates`, 05:00 | 19 min 58 s | 17 min 56 s, 32 min 33 s | PR #150 | out of memory, 2 h 26 min |

- **Seven of eight completed with a pull request**, against two on 2026-11-12. No sandbox was terminated or lost its status, and the cpx42 has been Ready since 00:02:34 on 2026-11-13.
- **The one failure ran out of memory.** `rt-flatten-abstractions` reached its 8 GiB limit after 1 h 25 min. Its transcript did not survive (w6/m398), so the cause is not proven. Claude Code's task output still sat in gVisor's memory-backed `/tmp` then (w6/127).
- **The module-wide suites took the time.** The first six runs ran `make lint`, the dashboard's `yarn test` and the backend's `go test ./...`, about 10 minutes each on 4 cores and often more than once, two or three at a time. Their first turns took 42 min to 1 h 46 min. Five of their six pull requests, counting the on-demand `rt-unify-duplicates` (#143), then failed CI. Four of those failures were main's own red `scripts (test)`, a ShellCheck warning, so their feedback turns went to main's failure; the fifth was `prettier`.

**Targeted checks (from 2026-11-14 01:05 UTC).** On 2026-11-14 the user decided that the routines run targeted checks only and leave the full suites to the pull request's CI (`a0c8c6fad`). The production prompt now ends turn 1 at the draft PR. The last two runs above were the first under it. The next 36 hours of runs, still on Claude Code (`deepseek/deepseek-v4.1-flash-1017` through OpenRouter):

| Routine | From 08:00 on 2026-11-14 | From 08:00 on 2026-11-15 |
| --- | --- | --- |
| `rt-fix-logic-bugs` | 53 min 37 s, PR #154 | 31 min 52 s, PR #162 |
| `rt-fix-prod-crashes` | 22 min 19 s, PR #155 | 37 min 36 s, PR #163 |
| `rt-flatten-abstractions` | 22 min 58 s and three feedback turns (6 min 22 s, 29 min 22 s, 7 min 3 s), PR #158 | 21 min 28 s, PR #164 |
| `rt-normalize-abstractions` | 18 min 43 s and a feedback turn of 7 min 51 s, PR #159 | 15 min 41 s, PR #166 |
| `rt-prune-useless-tests` | failed after 2 min 41 s: OpenRouter answered 402, out of credits | 29 min 1 s, PR #168 |
| `rt-remove-dead-code` | 23 min 29 s, PR #160 | next run on muse |
| `rt-simplify-logic` | 30 min 42 s, PR #161 | next run on muse |
| `rt-unify-duplicates` | failed after 27 min 42 s: the model API answered 403, "Failed to authenticate" | next run on muse |

- **The median first turn fell from 1 h 20 min to 23 min.** That compares the five runs that completed under the full suites with the 13 that completed under targeted checks (10 min 23 s to 53 min 37 s).
- **A whole run is now about an hour at most.** The longest, `rt-unify-duplicates` at 05:00 on 2026-11-14, took 70 min 27 s across its three turns.
- **Both failures came from the model provider, not the sandbox.**

**Since 2026-11-15 22:41 UTC: another agent and a twice-daily schedule.** The automations were changed on production, outside this repository:

- The agent is now `muse`, with model `muse-spark-1.3-contributor` (updated to `muse-ember-1.1` on 2026-12-12, [ADR108](ADR108-muse-code-agent.md) D4; the automations omit `model` so they pick up the profile's model automatically).
- Each routine runs every 12 hours, and the starts are 90 minutes apart.
- `rt-fix-prod-crashes` was disabled at 01:57 UTC on 2026-11-16.
- All eight still name `agent-4c-8g`.

Thirteen runs through 12:30 UTC on 2026-11-16:

| End | Runs | Turn 1 |
| --- | --- | --- |
| A pull request (#169, #170, #171) | 3 | 9 min 53 s to 17 min 42 s |
| The skill's report that it had nothing to change | 5 | 4 min 26 s to 13 min 49 s |
| The turn ended while a background `workflow` still ran | 3 | 2 min 21 s to 2 min 30 s |
| `sandbox create failed` | 2 | none |

- **A muse turn ends when its agent starts a workflow.** Every muse session that called the `workflow` tool had its turn closed 2 to 3 s later, while the workflow and its subagents still read `inProgress`. That left the routine with nothing done. Filed as w6/129: Muse's Workflow tool is now off ([ADR108](ADR108-muse-code-agent.md) D8).
- **The two create failures came from the OpenSandbox server.** At 05:00:05 and 06:30:04 it answered 500 `KUBERNETES::API_ERROR`: "Connection aborted, RemoteDisconnected" from the Kubernetes API. The next creates, at 05:57 and 08:00, succeeded. w3-routine/m405 retries a transient create.

**Memory after `TMPDIR=/var/tmp` (w6/127).**

- **Task output moved off `/tmp`.** Claude Code's task-output paths in the routines' transcripts sit under `/tmp/claude-10001` in seven runs through 05:00 on 2026-11-14 (190 mentions). From the 14:00 run on, eight runs put them under `/var/tmp/claude-10001` (82 mentions). The only `/tmp` ones left are three quotes of w6/127's own text. The image reached production between those two runs.
- **No agent session has run out of memory since 14:00 UTC on 2026-11-13.** That covers the 22 routine runs that got a sandbox from 2026-11-14 14:00 to 2026-11-16 12:30 UTC.
- **A live sandbox confirms it.** The muse sandboxes at 12:45 UTC on 2026-11-16 read `TMPDIR=/var/tmp` and keep the agent's temporary directories under `/var/tmp`. `/tmp` holds only files the agent named there itself, such as a 3 MB `yarn.cjs`.
- **Temporary files now grow on disk, not in memory.** A muse routine for another repository in the bex workspace (`beancount-rt-dup-unifier`, `agent-4c-8g`) was sampled once a minute from 12:47 to 12:56 UTC on 2026-11-16. It held 3.7 to 4.0 cores and 1.4 to 5.2 GiB of memory, peaking while its checks ran. Over the same ten minutes `/var/tmp` grew from 110 to 138 MB and `/tmp` stayed at 2 MB. For comparison, the 2026-11-13 09:47 run peaked at 6.2 GiB, and `rt-simplify-logic` at 1.3 GiB under targeted checks on 2026-11-14. Prometheus holds no memory series for sandbox pods, so these comparisons rest on live `kubectl top` samples.

**A week of routine CPU and peak memory on `agent-4c-8g` (w6/167, 2026-11-24 to 2026-12-01 UTC).** Since 2026-11-23 (`6d5b219bd3`), Prometheus keeps each `*-sandbox` pod cgroup's working set as `sandbox_pod_memory_working_set_bytes` alongside `sandbox_pod_cpu_usage_seconds_total` (ADR104 § Scrape). In the `bex` workspace's sandbox namespace (`tea-d98210cbbpdc73dcrkvg-sandbox`), CPU samples start at `2026-11-17T05:02:59Z`, memory samples start at `2026-11-23T22:25:14Z`, and `usage_hourly` (`sandbox_cpu_seconds`) for `bex` automation sandboxes starts at `2026-11-23T18:00:00Z`. The table below covers the full 7-day UTC window `2026-11-24T00:00:00Z` to `2026-12-01T00:00:00Z` across all 18 production automations (all in `bex`, all on `agent-4c-8g` with `muse`; no other workspace has automations): 208 timed turns across 17 enabled routines, 40.00 sandbox-hours, zero OOM kills, and zero sandbox-pool waits (`bex_agent_session_sandbox_waiting` stayed 0 all week). Two additional `rt-fix-logic-bugs` sessions failed during sandbox provisioning before creating a pod; disabled `rt-fix-prod-crashes` had 0 runs.

- **How the columns were read.** CPU cores (`p50 / p95`) are `rate(sandbox_pod_cpu_usage_seconds_total[1m])` sampled every 15 s over each turn's `[started_at, completed_at]` window (9,221 samples). Cross-check: Prometheus pod CPU totals sum to 150,875 CPU-seconds against 150,737 CPU-seconds in `usage_hourly` `sandbox_cpu_seconds` (ratio 0.9991). Peak memory is `max_over_time(sandbox_pod_memory_working_set_bytes{namespace,pod}[turn])` (matching raw scrape maxima and pod-lifetime maxima on all 208 turns). **Because Prometheus scrapes cAdvisor every 15 s, a memory spike shorter than 15 s can be missed.** 7d spend applies billed-on-use rates (`$0.084` / CPU-hour used + `$0.0133` / GiB-hour allocated, `pricing.yaml` `sandboxUsage`).

| Routine | Repo | Turns (PRs) | CPU cores (p50 / p95) | Peak memory (p50 / max) | Turn duration (p50 / max) | 7d spend | Peak < 4 GiB |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `rt-fix-logic-bugs` | `bex` | 142 (65) | 0.69 / 3.09 | 1.48 / 6.18 GiB | 10m 36s / 32m 42s | $5.72 | no — keep `agent-4c-8g` |
| `rt-flatten-abstractions` | `bex` | 1 (0) | 0.94 / 2.16 | 0.72 GiB | 4m 26s | $0.02 | yes |
| `rt-normalize-abstractions` | `bex` | 1 (0) | 0.35 / 2.02 | 0.37 GiB | 4m 41s | $0.01 | yes |
| `rt-prune-useless-tests` | `bex` | 1 (0) | 0.92 / 2.50 | 1.80 GiB | 10m 16s | $0.03 | yes |
| `rt-remove-dead-code` | `bex` | 1 (0) | 2.71 / 3.83 | 5.65 GiB | 11m 03s | $0.06 | no — keep `agent-4c-8g` |
| `rt-security-audit` | `bex` | 2 (1) | 0.98 / 3.07 | 2.13 / 2.46 GiB | 14m 23s / 18m 49s | $0.10 | yes |
| `rt-simplify-logic` | `bex` | 1 (1) | 0.54 / 2.28 | 1.05 GiB | 9m 27s | $0.03 | yes |
| `rt-unify-duplicates` | `bex` | 3 (2) | 0.99 / 2.71 | 0.77 / 1.22 GiB | 9m 12s / 10m 27s | $0.08 | yes |
| `beancount-rt-abstraction-improver` | `beancount-io` | 1 (0) | 0.23 / 0.41 | 0.34 GiB | 11m 55s | $0.03 | yes |
| `beancount-rt-abstraction-police` | `beancount-io` | 1 (1) | 0.71 / 2.11 | 2.04 GiB | 7m 57s | $0.03 | yes |
| `beancount-rt-dead-code-removal` | `beancount-io` | 1 (1) | 0.99 / 1.96 | 0.54 GiB | 6m 42s | $0.02 | yes |
| `beancount-rt-dup-unifier` | `beancount-io` | 2 (2) | 0.69 / 2.26 | 0.78 / 0.97 GiB | 11m 57s / 15m 27s | $0.07 | yes |
| `beancount-rt-flaky-test-fixer` | `beancount-io` | 2 (0) | 1.73 / 3.87 | 2.18 / 2.46 GiB | 18m 12s / 20m 41s | $0.16 | yes |
| `beancount-rt-logic-bugfixer` | `beancount-io` | 46 (19) | 0.37 / 2.36 | 0.72 / 5.58 GiB | 10m 36s / 23m 43s | $1.39 | no — keep `agent-4c-8g` |
| `beancount-rt-logic-simplifier` | `beancount-io` | 1 (0) | 0.44 / 0.71 | 0.33 GiB | 2m 57s | $0.01 | yes |
| `beancount-rt-shipped-feature-inliner` | `beancount-io` | 1 (0) | 0.64 / 0.94 | 0.32 GiB | 2m 11s | $0.01 | yes |
| `beancount-rt-useless-test-pruner` | `beancount-io` | 1 (0) | 0.38 / 0.79 | 0.31 GiB | 3m 01s | $0.01 | yes |

- **Three routines crossed 4 GiB and must stay on `agent-4c-8g`.** `rt-fix-logic-bugs` (hourly, 6.18 GiB max, 4.74 GiB p95 peak; 11 of 142 turns ≥ 4 GiB), `beancount-rt-logic-bugfixer` (every 4 h, 5.58 GiB max, 3.77 GiB p95 peak; 3 of 46 turns ≥ 4 GiB), and `rt-remove-dead-code` (weekly, 5.65 GiB, 62.8% of turn > 2 cores). Together these three account for **37.05 of 40.00 sandbox-hours (92.6%)** and **$7.17 of $7.78/week (92.2%)**.
- **Spikes above 4 GiB occur exclusively on PR-opening turns.** On `rt-fix-logic-bugs`, all 11 turns ≥ 4 GiB were PR turns (11/74 = 14.9%, median 1.95 GiB), while 0/68 no-PR turns exceeded 2.46 GiB (median 1.11 GiB). On `beancount-rt-logic-bugfixer`, all 3 turns ≥ 4 GiB were PR turns (3/20 = 15.0%, median 1.87 GiB), while 0/26 no-PR turns exceeded 1.88 GiB (median 0.40 GiB).
- **The other 14 enabled routines stayed at 0.31–2.46 GiB, but moving them saves at most $0.16/week ($0.67/month).** Under m563 (immediate close) + m566 (billed on use), total routine sandbox spend fell to $7.78/week ($33.34/month), and the 14 weekly/twice-weekly routines are only 2.95 h/week ($0.61/week: $0.29 CPU + $0.31 memory). Nine of the 14 opened no PR this week (`n = 1`–`3` turns), so their light peaks mostly reflect read-only runs (`beancount-rt-dup-unifier` peaked at 0.97 GiB here yet hit 5.2 GiB on 2026-11-16 when its checks ran; in the prior week, `beancount-rt-flaky-test-fixer` and `beancount-rt-abstraction-police` ran up to 140.7 and 126.8 min). Three also spent 20–39% of turn time above 2 cores (`beancount-rt-flaky-test-fixer` 38.7%, `rt-security-audit` 23.7%, `rt-unify-duplicates` 19.6%), so capping at 2 cores could lengthen turns and erode the $0.67/month memory saving.
- **Decision (2026-12-28, by the `/loopx w6` orchestrator under the user's delegation of that day; w6/167):** all 18 automations stay on `agent-4c-8g`, and none was changed. The alternative not taken was moving the 14 enabled routines whose 7-day peak stayed under 4 GiB (or the 10 that neither bursted heavily past 2 cores nor previously hit 5.2 GiB) to `agent` (2 vCPU / 4 GiB) to save up to $0.67/month, while keeping `rt-fix-logic-bugs`, `rt-remove-dead-code`, and `beancount-rt-logic-bugfixer` on `agent-4c-8g` and leaving disabled `rt-fix-prod-crashes` unchanged.

**Rolling the pool.**

- The MachineDeployment adds the new machine before it removes the `cx33`. Removing the `cx33` ends any sandbox running on it, so the roll waits for an idle node.
- The new machine belongs in an empty placement group: `tenant-large` holds 0 of 10 servers, `tenant-0` holds 9.
- It boots on the kernel 6.8.0-149 image, which also closes the sandbox pool's part of w1/144.
- The AX42-1 did not stay (§ Verdict), so this node is the whole sandbox pool. It moved to a `cx53` on 2026-12-28, once stock returned (w22/m1232).

## Alternatives considered

- **gVisor with the KVM platform on bare metal.** Keeps the runtime and removes most of the system-call interception cost. It needs the same server and leaves the gofer file path in place, so it is worth one extra run at the step 3 gate, not a separate project.
- **AX41 as the first node.** $5 a month cheaper ($69 against $74), with the same 13-slot memory ceiling, with every core alike, which makes benchmarks cleaner. Rejected because the CPU is two generations behind the AX42 and AX102, it has 12 threads to the EX44's 20, and the node is meant to carry real sessions. It was also out of stock on 2026-11-12.
- **AX42 as the first node — chosen (2026-11-12).** It is the same generation as the AX102, so its numbers transfer to a larger AMD fleet. AX42-1 costs $119 a month plus $59 setup, $45 a month more than the EX44 would have, and its memory is not ECC. ECC is AX42-2, at $219 plus $109. It became the first node when the EX44 was out of stock.
- **A larger agent template on the current pool (4 vCPU / 8 GiB).** Relieves CPU contention for no infrastructure work, and raises revenue per hour. It does not touch the per-syscall cost, and a 4 vCPU sandbox would fill a whole `cx33`. The t001 replay shows a cold build is mostly CPU: 19 minutes for the Go half under runc on 2 vCPU. CPU is therefore at least as large a lever as the runtime. The EX44's 20 threads serve both, and t006 measures how much of its gain each one gives.
- **Build caches on tmpfs or baked into the image.** Cheap, helps cold builds, and is compatible with every option above. Do it regardless of this decision. The t001 replay starts from cold caches, as every session does today, and its build and vet steps are most of its time.
- **Choosing the runtime per sandbox in OpenSandbox.** This means patching the server to take a runtime class per create, or running a second OpenSandbox server with its own store for Kata. Either way, falling back needs bex-api to notice an unschedulable Pod, delete it and create it again under gVisor, which adds the wait to every overflowed session start. The by-id lookups would also have to learn which server holds a sandbox. Rejected for one handler name mapped per node, where overflow is ordinary scheduling.
- **A per-workspace canary before every workspace.** Nothing in the create path knows the node, so a canary needs a mutating admission step or an OpenSandbox change. The trial taint, the replay and the controls check carry the risk instead, and restoring the taint is the rollback.
- **Hetzner Cloud dedicated-vCPU (CCX) nodes.** Third-party reports say Hetzner Cloud offers no nested virtualisation on any line; not verified on a CCX instance. One `ls -l /dev/kvm` on a CCX node would settle it.
- **Another provider with nested virtualisation.** Not priced. It would split the cluster across providers for one node pool.

## Sources

- Hetzner Robot order page for the bex account (USD, VAT 0%), read 2026-11-12. Hetzner Cloud pricing API (`GET /v1/pricing`, USD), read 2026-11-12.
- Render sandbox plans and isolation: <https://render.com/docs/sandboxes-limits>, <https://render.com/blog/introducing-render-sandboxes>
- hcloud CCM Robot support, read 2026-11-11: <https://github.com/hetznercloud/hcloud-cloud-controller-manager/blob/main/docs/explanation/robot-support.md>, <https://github.com/hetznercloud/hcloud-cloud-controller-manager/blob/main/docs/guides/robot/private-networks.md>
- Hetzner vSwitch and its MTU: <https://docs.hetzner.com/robot/dedicated-server/network/vswitch/>
- Cluster wiring that a dedicated server must match: `.github/workflows/app-cluster.yml` (CCM and Cilium flags), `infra/terraform/main.tf` (`bex-app-nodes` firewall), `infra/packer/README.md` (node image), `deploy/opensandbox/sandbox-cluster.toml` (one runtime class), `deploy/gitops/base/sandbox-pod-admission.yaml`
- Sandbox meter rate: `lego/backend/internal/pricing/pricing.yaml` (`sandbox.usdPerWeightedSecond`); agent template size: `lego/backend/cmd/api/main.go`
- Probe data: agent session `ags-dbqdl84o6rds73e87pj0`, turn 3, 2026-11-12 01:20 to 01:30 UTC
