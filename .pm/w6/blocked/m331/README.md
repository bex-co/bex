# w6 · m331 — Agent sandboxes run on a Hetzner bare-metal node under Kata

**Worker:** worker6 **Goal:** sandboxes run in microVMs on one Hetzner dedicated AX42-1 (ordered 2026-11-12; the planned EX44 was out of stock), so a build inside a sandbox runs at close to native speed and the scheduled routines finish, with the gVisor cloud node as overflow. **Status:** blocked — t001 to t003, t005 and t006 done; t004 waits on the user's MTU choice, and the user decides whether the measured 1.97× continues the trial (§ Parked 2026-12-14).

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Probe script and an idle gVisor baseline on today's node](done/t001.md) — **DONE** | 1h | — |
| t002 | [Order one AX42-1 and a vSwitch coupled to the `bex` network](done/t002.md) — **DONE** | 2h | — |
| t003 | [Bare-metal machine template with the node image's pinned artifacts](done/t003.md) — **DONE** | 3h | t002 |
| t004 | [The AX42-1 joins the cluster: CCM Robot support, vSwitch node IP, Cilium device and MTU, public-port firewall](t004.md) | 4h | t003 |
| t005 | [Kata and runsc installed at bootstrap, behind a trial taint](done/t005.md) — **DONE** | 3h | t004 |
| t006 | [Measure gVisor against each Kata backend and pick the VMM](done/t006.md) — **DONE** | 3h | t001, t005 |
| t007 | [One `sandbox` RuntimeClass whose handler each node maps to its runtime](t007.md) | 3h | t006 |
| t008 | [ADR042 sandbox controls and node exposure hold under Kata](t008.md) | 3h | t007 |
| t009 | [Go or no-go, recorded in ADR105](t009.md) | 30m | t006, t008 |
| t010 | [Sandboxes prefer the AX42-1 and overflow to the cloud node](t010.md) | 3h | t009 |
| t011 | [Production verification and ADR amendments](t011.md) | 1h | t010 |
| t012 | [Simplify](t012.md) | 15m | t011 |
| t013 | [Test coverage](t013.md) | 30m | t012 |
| t014 | [Closeout](t014.md) | 10m | t013 |

## Definition of done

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
