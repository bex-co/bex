# w6 · m331 — Agent sandboxes run on a Hetzner bare-metal node under Kata

**Worker:** worker6 **Goal:** sandboxes run in microVMs on one Hetzner dedicated AX42-1 (ordered 2026-11-12; the planned EX44 was out of stock), so a build inside a sandbox runs at close to native speed and the scheduled routines finish, with the gVisor cloud node as overflow. **Status:** done (2026-12-28: closed with a no-go; the bare-metal code is removed, and production was read after the change. t004, t007, t008, t010 and t011 abandoned)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Probe script and an idle gVisor baseline on today's node](done/t001.md) — **DONE** | 1h | — |
| t002 | [Order one AX42-1 and a vSwitch coupled to the `bex` network](done/t002.md) — **DONE** | 2h | — |
| t003 | [Bare-metal machine template with the node image's pinned artifacts](done/t003.md) — **DONE** | 3h | t002 |
| t004 | [The AX42-1 joins the cluster: CCM Robot support, vSwitch node IP, Cilium device and MTU, public-port firewall](done/t004.md) — **ABANDONED** | 4h | t003 |
| t005 | [Kata and runsc installed at bootstrap, behind a trial taint](done/t005.md) — **DONE** | 3h | t004 |
| t006 | [Measure gVisor against each Kata backend and pick the VMM](done/t006.md) — **DONE** | 3h | t001, t005 |
| t007 | [One `sandbox` RuntimeClass whose handler each node maps to its runtime](done/t007.md) — **ABANDONED** | 3h | t006 |
| t008 | [ADR042 sandbox controls and node exposure hold under Kata](done/t008.md) — **ABANDONED** | 3h | t007 |
| t009 | [Record the no-go in ADR105 and remove the bare-metal code](done/t009.md) — **DONE** | 2h | t006 |
| t010 | [Sandboxes prefer the AX42-1 and overflow to the cloud node](done/t010.md) — **ABANDONED** | 3h | t009 |
| t011 | [Production verification and ADR amendments](done/t011.md) — **ABANDONED** | 1h | t010 |
| t012 | [Simplify](done/t012.md) — **DONE** | 15m | t009 |
| t013 | [Test coverage](done/t013.md) — **DONE** | 30m | t012 |
| t014 | [Closeout](done/t014.md) — **DONE** | 10m | t013 |

## Definition of done

The last line is the one that applies since the no-go of 2026-12-28, with ADR105 carrying the comparison and the verdict. The first three describe the "go" path.

- A scheduled `rt-*` routine session in production runs on the AX42-1 under Kata, completes, and opens its draft PR. Its session id and wall time are recorded in ADR105 beside the gVisor baseline.
- With the AX42-1 cordoned, a new agent session still starts on the gVisor cloud node, with no retry or code path in bex-api.
- From the internet, only SSH answers on the AX42-1's public address.
- ADR105 carries the measured comparison and the go or no-go verdict. On go, ADR042 D3, ADR053 and ADR002 § Network are amended.
- On no-go, the node, its pool and its CCM and Cilium settings are removed, the server's and vSwitch's cancellation is requested, and the milestone closes with that verdict.

## Source + Goal linkage

- **Source:** [ADR105](../../../../docs/ADR105-agent-sandbox-hetzner-bare-metal.md) (proposed 2026-11-11), written after all eight scheduled `rt-*` routines failed that day and a probe inside session `ags-dbqdl84o6rds73e87pj0` measured the gVisor cost. Revised the same day: the board now covers joining a dedicated server to a Cloud-network cluster, a runtime seam OpenSandbox can actually use, and a repeatable gate measure.
- **Goal linkage:** ADR008 pillar 5 (hosted agent sandboxes, re-opened 2026-07-27) and Render parity: Render runs each sandbox in its own Firecracker microVM. ADR042 D3 chose Kata first and fell back to gVisor only because the cloud nodes have no `/dev/kvm`.
- **Expected outcome:** process start and small-file I/O inside a sandbox drop from tens of milliseconds to near native, routines complete well inside the turn bound, and compute billed per run falls.
- **Why now:** the turn bound was raised from 30 minutes to 4 hours on 2026-11-11 as a stopgap. The slowness it hides is still there, and every agent session pays for it. `w22/blocked/m312` (Docker in a sandbox) also waits on the same node-pool choice.
- **Render parity task:** omitted. The change is the node pool and runtime under the sandbox, and no REST, GraphQL, MCP or dashboard field changes. One tenant-visible effect is checked in t008: `/tmp` surviving a pause under Kata, which narrows an ADR018 divergence.
- **External gates:**
  - t002 spends $119–$304 a month depending on the server chosen (ADR105 § What can be ordered today), plus a vSwitch, and needs Hetzner Robot access from the account owner.
  - t009 can end the milestone early with a no-go.
  - The single-host exception to the surge-first rule was accepted by the user on 2026-11-11 (ADR105 § Known limits).
  - The scripted replay as the gate measure is ADR105's default, and the user's to change (ADR105 § Decision step 3).

## Unblocked 2026-12-13

- **Affected:** w6/m331, t002 to t014.
- **Source:** verified evidence. The user's park-until date (2026-12-12) has passed. A read-only Robot webservice call (`GET https://robot-ws.your-server.de/server`, with `HETZNER_ROBOT_USER` / `HETZNER_ROBOT_PASSWORD` from `.env`) on 2026-12-13 lists server 3121194: product AX42-1, datacenter FSN1-DC4, status `ready`, `cancelled: false`.
- **Decision:** none needed. The gate was Hetzner's delivery, and the milestone continues as planned from t002's "Next, once it is delivered" list.
- **Remaining gates:** none known at unblock. t004 step 4 still brings a cluster-wide Cilium MTU change to the user if large packets drop between the AX42-1 and a cloud node, and t009 can end the milestone with a no-go.
- **Next:** attach the server to vSwitch 88064, check `/dev/kvm` and `svm` in rescue, ping a cloud node over the VLAN, then store the Robot credentials for CAPH and add the `HetznerBareMetalHost`.

## Parked 2026-12-14

- **Affected:** w6/m331 t004 and t007 to t014.
- **Source:** verified evidence (ADR105 § The AX42-1 in the cluster, § Measured).
- **Done:**
  - `bm-bex-3121194` is a Ready production node behind the trial taint, provisioned by CAPH from `sandbox-metal.yaml` and reprovisioned once cleanly. Kata Cloud Hypervisor, Kata QEMU and runsc all run on it. Shipped in `77133331de`.
  - Every t004 acceptance check holds except the MTU. t005 and t006 are done.
- **Gate 1, the user's (t004 step 4).** Packets over 1,400 bytes from a Cloud node to the vSwitch are dropped silently. The user picks one:
  1. Lower Cilium's MTU to 1400 cluster-wide.
  2. Give every Cloud node a 1400-MTU route to `10.10.64.0/24`.
  3. Accept it: TCP works, and only large UDP and ICMP from the Cloud side are lost.

  The task names lowering the cluster MTU as the user's call, and the other two trade the same risk differently. ADR105 § Large packets from Cloud nodes are dropped has the measurements.
- **Gate 2, the user's (ADR105 Decision step 3, whose threshold the ADR leaves to the user).**
  - The replay ran 1.97 times faster under Kata Cloud Hypervisor (2.01 under QEMU) than under gVisor on the Cloud node, against the 2× gate. runsc on the same server reached 1.96.
  - Continue to t007, which changes every workspace's sandbox RuntimeClass and rolls the Cloud sandbox node, or stop now with t009's no-go: remove the pool and cancel the AX42-1 and the vSwitch.
  - Kata adds nothing to the server's speed, only the microVM boundary.
- **Cost meanwhile.** The AX42-1 bills by the hour, at up to $119 a month, until it is cancelled.
- **Next, on continue:**
  - **First, before a host is provisioned from `sandbox-metal.yaml`:** copy the Cloud pool's gVisor install item, `runsc-docker` handler and gate into it. w9-routine/m1116 moved the Cloud pool to `release-20261102.0-bex.1` with a Docker class, and left the metal template on `release-20260622.0-bex.4`, which `scripts/clusterapi-validate.sh` allows only until then (`metal_waiting`).
  - Apply the MTU choice, then re-run the full-size do-not-fragment ping both ways and close t004.
  - t007 maps the `bex-sandbox` handler to Cloud Hypervisor on the AX42-1 and to runsc on the Cloud node. Its RuntimeClass overhead must be at least 1 GiB (t006).
  - The Cloud node's bootstrap change needs a surge-first roll of `bex-sandbox`. That `cpx42` surge needs 8 of the project's 80 shared vCPUs (w5/m988).
  - Of the trial RuntimeClasses, `bex-trial-kata-clh-oh1g` remains: Cloud Hypervisor with 1 GiB of overhead, behind the trial taint's toleration. The others were deleted. It goes once t007's `sandbox` class exists.
- **Next, on stop:** follow t009 step 3.

## Decision record 2026-12-28: no-go

- **Affected:** t004 and t007 to t014.
- **Source:** decided by the `/loopx w6` orchestrator on 2026-12-28 under the user's delegation of that day ("you make best decisions for the platform based on bex and render"). It is not the user's own choice on this item. ADR105's gate and its threshold were the user's to change; this applies the gate as written.
- **Choice:** the trial ends. bex keeps gVisor on its Cloud sandbox node, removes the bare-metal code, and changes no MTU.
- **Rationale:**
  - The gate asked for twice as fast, and the chosen VMM reached 1.97. runsc on the same server reached 1.96, so the gain was the server's cores, not Kata's.
  - What the trial was for has been met another way: the scheduled routines finish, and Docker runs in a sandbox on gVisor ([w9-routine/m1116](../../../w9-routine/done/m1116/README.md)).
  - Production has no bare-metal node, host object or `CiliumNodeConfig`, and its private network has no vSwitch subnet. Going on would repeat t002 to t006 first.
- **Render:** runs each sandbox in a microVM, and gVisor is the weaker boundary (ADR042). This decision does not settle that. A microVM boundary comes back only as an item of its own, with its own capacity and cost.
- **Abandoned:** t004, t007, t008, t010 and t011, each with its reason.
- **Remaining gate, the account owner's, and it holds up no task:** check in Hetzner Robot whether server 3121194 and vSwitch 88064 are cancelled, and cancel them if not. The board holds no record that they were. They may still be billed. t009 records the answer when it is given.
- **Next (worker):** t009, then t012 to t014.

## Closed 2026-12-28 (`/loopx w6`)

- **Definition of done:** its last line holds. ADR105 is rejected with the measured comparison, the manifest, scripts, checks and Robot settings are gone from the repository (`0eb7f7c950`), and production has no bare-metal node or object left ([t009](done/t009.md#after-the-run-2026-12-28-step-5)).
- **Unchanged:** the Cloud sandbox pool, gVisor, Cilium's MTU, and every node.
- **Still the account owner's:** whether server 3121194 and vSwitch 88064 are cancelled in Hetzner Robot. They may still be billed. The answer goes in t009.
