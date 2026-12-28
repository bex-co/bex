# w41 · m15 — A tenant node that cannot pull through the image pull proxy at boot is replaced without a person

**Worker:** worker41 **Goal:** a new tenant node whose containerd cannot pull through `bex-image-pull-proxy` reports it on its own Node, and Cluster API replaces it within minutes, while a fault that hits many nodes at once replaces at most two. **Status:** done (t001 to t007 in `d291dab52a`; t008 read `BexImagePullReady=True` on every new production tenant node, 2026-12-28)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The proxy activator asks containerd to pull through the proxy and writes `BexImagePullReady` on its own Node — **DONE** | 1h | — |
| [t002](done/t002.md) | The tenant pools' joined MachineHealthChecks replace a node whose `BexImagePullReady` stays False — **DONE** | 20m | t001 |
| [t003](done/t003.md) | `scripts/clusterapi-validate.sh` pins the check in every tenant template and MachineHealthCheck — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Prove it on CAPD: a refused node is replaced, a healthy one is not, and a fault on three is held — **DONE** | 2h | t003 |
| [t005](done/t005.md) | ADR125, ADR022 and the node-fence runbook say the node is replaced — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Production: the next new tenant node reports `BexImagePullReady=True`, and no Machine is remediated by it — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 6h**.

## Definition of done

- **Probe.** Every tenant `KubeadmConfigTemplate` (`bex-tenant-0`, `bex-tenant-build`, `bex-tenant-xl`, `bex-tenant-xxl`) has `bex-image-proxy-activate.sh` ask containerd's daemon to pull an external image once containerd runs with the proxy, so the request leaves from containerd's cgroup through `bex_containerd_egress`. It writes `BexImagePullReady` on its own Node with the kubelet's credentials: `True` on success, `False` with the error while it keeps retrying.
- **Remediation.** Every tenant pool's `*-joined-ready-2m` MachineHealthCheck lists `BexImagePullReady` `False` with a timeout of a few minutes and keeps `maxUnhealthy: 2`. The platform pool and the control plane are unchanged. A node that has no such condition (every node created before this lands) is never remediated for it.
- **CAPD.** On the CAPD mock or a CAPD cluster on a GitHub runner: a worker whose containerd chain refuses its proxy traffic gets the condition `False` and Cluster API replaces it; a healthy worker and the replacement get `True`; three workers `False` at once (a proxy that answers `/readyz` but relays nothing) are not remediated.
- **Pinned.** `scripts/clusterapi-validate.sh` fails when a tenant template loses the probe or the condition write, when the four templates' activators drift apart, or when a tenant pool's joined check loses the condition or its brake.
- **Records.** ADR125 D12's bootstrap paragraph, ADR022 § Image pulls from the node network and the node-fence runbook's "A Ready node that cannot pull images" say how the node is now found and replaced.
- **Live.** After `app-cluster.yml` applies the overlay, no Machine is remediated for the condition, and the next tenant node created reports `BexImagePullReady=True`.

## Source + Goal linkage

- **Source:** [w41/031](../../done/031.md), found by [w41/030](../../done/030.md) (2026-12-25), promoted 2026-12-25 by `/loopx w41` at `f2ab761f3f`.
- **bex today:** `bex-image-proxy-activate.sh` switches containerd to `HTTPS_PROXY=http://127.0.0.1:30501` once `curl` reaches `/readyz`. That `curl` runs outside containerd's cgroup, so it never meets `bex_containerd_egress`, the chain that refused containerd's VXLAN packets on `bex-tenant-0-gk6gs-2rmhl` for 12 hours (w41/030). The tenant MachineHealthChecks look only at `Ready`, and `NodeCannotPullImages` waits for a person.
- **Shape, checked against the alternatives:**
  - A host-side probe written as a node condition is the only signal that does not need a pulled image. A DaemonSet checker (node-problem-detector, an exporter) cannot start on a node that cannot pull.
  - CAPI's MachineHealthCheck already replaces tenant nodes, reboots first through CAPH's `worker-remediation-request` and stops at `maxUnhealthy`. A condition in `unhealthyConditions` reuses that machinery and its brake, and CAPI skips a condition a node does not carry, so existing nodes are untouched.
  - The kubelet's own credential (`/etc/kubernetes/kubelet.conf`) can patch only its own Node's status (Node authorizer and NodeRestriction), so the probe needs no new grant.
  - Not taken: an Alertmanager webhook that cordons on `NodeCannotPullImages` (a new receiver holding cluster write rights, acting after a 10-minute alert, and a cordon replaces nothing); a node-fence or drain-guard extension (both carry fail-closed admission policies and a security review, ADR127, which a new right reopens).
  - The condition goes in the joined checks, not the joining ones: the probe runs only after Cilium serves NodePort 30501, by which time the node is `Ready` and the node fence has stamped `bex.co/node-joined`. The joining checks' `maxUnhealthy: 100%` would let a template bug replace every new node. A separate check is not an option: two checks selecting one Machine are undefined in CAPI (`app-cluster.yml`, "retire the renamed MachineHealthChecks").
- **Rollout:** a `KubeadmConfigTemplate` edited in place reaches new Machines only; nothing rolls the pools (91d0af6df2: "The template reaches new machines only"; the nodes created before 689f845d4c kept their older chain, w41/030). The MachineHealthCheck change applies at once, but only to nodes that carry the condition. A push of `infra/clusterapi/overlays/hetzner-caph/**` runs `app-cluster.yml` and applies both, so t004's CAPD proof comes before the push.
- **Goal linkage:** reliable hosting at Render parity ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). An instance placed on such a node never starts, and Argo's syncs wait on its DaemonSets, so deploys stall.
- **Expected outcome:** a node like `bex-tenant-0-gk6gs-2rmhl` is rebooted and then replaced about 10 minutes after the probe first fails, instead of waiting hours for someone to read an alert.
- **Why now:** w41/030 found the fault and added the alert the same day. The next template change that breaks pulls repeats it on every node the autoscaler adds.
- **Render parity:** omitted. The change is node bootstrap and Cluster API configuration, with no REST, GraphQL, MCP or dashboard surface.

## Parked (2026-12-26)

- **Shipped:** `d291dab52a` (w41/m15/t001 to w41/m15/t007), applied to production by app-cluster run 51900722810. The checks are live and remediated nothing; no node carries the condition yet, since every tenant node predates the template.
- **Gate:** `date gate: 2026-12-27`. Then w41/m15/t008 reads `BexImagePullReady` on the first tenant node created after 2026-12-26T05:07Z (the autoscaler adds one every day or two: tenant Machines were created on 12-18, 12-20, 12-22, 12-24 and 12-25) and checks no Machine was remediated for it, and w41/m15/t009 closes. No tenant node yet: park again a day later.

## Gate cleared, parked again (2026-12-27)

- **Affected:** w41/m15/t008, w41/m15/t009. **Source:** verified evidence (`/pm unblock` after `date gate: 2026-12-27` passed), read-only on production at 2026-12-27T00:05Z.
- **Finding:** no tenant node has been created since 2026-12-26T05:07Z. The newest tenant Machine is still `bex-tenant-0-gk6gs-pcpn2` (2026-12-25T20:18:18Z); every pool's MachineDeployment is at its replica count (`bex-tenant-0` 8, `-burst` 2, `-lg` 1, `-xl` 2, `-xxl` 0) with no Machine provisioning. Nothing was remediated: every tenant joined check reports all its Machines healthy, no Machine is newer than the push, and `bex-capi` has no `MachineMarkedUnhealthy` event. No node carries `BexImagePullReady`, and the four tenant templates still carry the probe.
- **Remaining gate:** `date gate: 2026-12-28`, then the same next step: w41/m15/t008 reads `BexImagePullReady` (`True`, `PulledThroughProxy`) and the activator's journal on the first tenant node created after 2026-12-26T05:07Z and checks no Machine was remediated for it, and w41/m15/t009 closes. With no new tenant node yet, park again a day later.
