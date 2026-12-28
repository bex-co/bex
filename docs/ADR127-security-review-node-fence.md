# ADR127: Security review — the node fence's power-off credential and taint rights

- **Status**: Accepted (2026-12-05, w10/m779 t005)
- **Trigger**: w10/m779 adds `bex-node-fence` ([ADR004 § A node that fails outright](ADR004-app-deployment.md#a-node-that-fails-outright-w10m779)). It holds a credential that can power off any server of the Hetzner project, and it can make Kubernetes delete a node's pods and detach its volumes at once. It also shortens the MachineHealthCheck of every Machine it labels joined, from 600 s to 120 s.
- **Lineage**: the platform-identity reviews after drain-guard's (w1/m186, [runbooks/drain-guard.md](runbooks/drain-guard.md)), whose pattern it follows: its own ServiceAccount, never the operator's, and a fail-closed admission policy over every write RBAC cannot narrow. The previous review in the chain is [ADR126](ADR126-security-review-agent-session-terminal.md).

## Scope

- `lego/operator/internal/nodefence/` (the fence, the joined stamp, the hcloud and docker providers, metrics) and `lego/operator/cmd/node-fence/`.
- `lego/operator/config/node-fence/`: the ServiceAccount, Roles, ClusterRole and Deployment in `bex-capi`, which mounts the `hcloud` key of `bex-capi/hetzner`.
- `deploy/gitops/base/node-fence-admission.yaml`.
- The split MachineHealthChecks in `infra/clusterapi/overlays/hetzner-caph/cluster.yaml`.

An independent reviewer read the change first. Its nine findings are below with their fixes, after the attack paths checked during the design.

## What changed in the trust model

Before, no bex identity could power a server off, and nothing in the cluster could make Kubernetes give up on a node's pods before CAPI deleted the node.

Now one identity can do both, under these conditions:

- The power-off reaches only a server that CAPI created for a covered pool, and only after that node's kubelet has been silent for the whole wait.
- The taint lands only on a node whose server Hetzner reports `off`.

The credential is CAPH's own Hetzner token. The same token is already held by CAPH and the CCM on the control plane, and by the CSI controller in `kube-system`. The fence reads it from a kubelet-mounted file, and its identity has no right to read any Secret.

**Amended 2026-12-28 (w37/m1150/t001).** The fence also writes one Hetzner label. It adds `bex.co/edge=true` to the server behind each `bex-platform` Machine, because the edge load balancer `bex-traefik` targets only the servers with that label ([runbooks/node-fence.md § The edge label](runbooks/node-fence.md#the-edge-label)). Before, the fence's only write to Hetzner was a power-off. The token, the egress policy and the Kubernetes rights are unchanged. Verdicts 8 to 10 cover the write.

## Verdicts

| # | Attack or failure | Verdict | Evidence |
| --- | --- | --- | --- |
| 1 | A Node object, made or edited by someone, points the fence at another server (a control-plane server, the infra cluster, another tenant's node) | Blocked | `spec.providerID` can be set once and never changed. NodeRestriction lets a kubelet write only its own Node. The fence powers off only a node that a covered Machine names in `status.nodeRef` with the same `spec.providerID`, and re-checks it on a live read (`TestFenceLeavesAloneWhatItMustNotPowerOff`: "a node whose providerID is not its Machine's", "a control-plane node no covered Machine names", "a node of an uncovered pool") |
| 2 | A compromised kubelet (a breakout on one node) gets other servers powered off | Blocked | as in 1, its own Node is the only one it can write, and its own server is the only one it can get powered off, which harms only itself |
| 3 | The fence taints a node whose server still runs, so two servers write one volume | Blocked | only Hetzner's `off` confirms, read just before the taint. A refused power-off, an unreadable status, a token for another project, or a server Hetzner does not know never does (`TestUnconfirmedPowerOffNeverTaints`, `TestHCloudOnlyOffConfirms`). The taint carries the node's resourceVersion, and admission refuses it on a node whose Ready is not `Unknown` |
| 4 | CAPH, or the health check's Reboot, powers the server back on around the taint | Not a gap | an `off` reading means the server went through a power cycle, which ended the old writers. A kubelet that comes back starts none of the deleted pods. A taint that races the kubelet's return fails on the resourceVersion or on the Ready rule |
| 5 | A control-plane or network fault makes many nodes look dead, and the fence powers them all off | Bounded | it acts only while at most two covered nodes, and at most half of them, are Ready `Unknown` (`TestTooManyUnreachableHoldsTheFence`); `BexNodeFenceRefusing` pages |
| 6 | The token leaks through logs, errors or metrics | Not a gap | errors carry the method, the path and Hetzner's error code and message, never a header; the token is read from the file for each call and never logged; Go drops `Authorization` on a cross-host redirect |
| 7 | The fence is down or crash-loops | Fails safe | nothing is tainted and no Machine is stamped. Stateful services wait for CAPI as before m779, and a new Machine stays on the 10-minute check |
| 8 | A tenant node makes its own server an edge target, to take a share of the edge's traffic | Blocked | the fence labels only the server that a `bex-platform` Machine names in `spec.providerID`, and reads the pool from the Machine's `nodepool`, which CAPI copies from its MachineDeployment. A kubelet can write neither, and the fence never reads a Node's `bex.co/pool` for this (`TestEdgeLabelOnlyOnThePlatformPoolsServers`). A wrongly labelled server would still fail every listener's health check, since `externalTrafficPolicy: Local` admits only a node that runs an edge pod |
| 9 | The label write drops CAPH's labels, so CAPH loses its server or the `caph-cluster-bex` firewall stops covering it | Blocked | Hetzner's update replaces the whole set, so the fence writes back every label it read with the one added, removes none, and writes nothing when the label is there (`TestHCloudLabelServerKeepsEveryLabel`). CAPH writes a server's labels only when it creates it, so no other writer races the read and the write |
| 10 | The label reads and writes use up the project's API budget | Bounded | one read per `bex-platform` Machine, a write only when the label is missing, and after a failure one try a minute or once a 429 has reset (`TestEdgeLabelRetriesAFailedWrite`). `BexNodeFenceEdgeLabelFailing` pages on a write that keeps failing |

## Findings of the independent review

| # | Finding | Severity | Resolution |
| --- | --- | --- | --- |
| F1 | The wait was measured from the Ready condition's `lastTransitionTime`, which anyone who can patch `nodes/status` can forge on a healthy node | Medium | **Fixed.** The wait now counts from the fence's own first sighting, and only while the node's Lease in `kube-node-lease` stays unchanged. Only the node's own kubelet renews that Lease, every 10 s. A renewal starts the wait again, so a forged status never outlasts a live kubelet (`TestARenewedLeaseRestartsTheWait`). A node with no Lease is never powered off (`TestANodeWithoutALeaseIsNotPoweredOff`). The fence reads Leases there and nothing else |
| F2 | A server that never reads `off` was polled every 2 s and asked to power off every 15 s, enough to use up the project's 3,600 requests per hour that CAPH, the CCM and the CSI driver share | Medium | **Fixed.** It is checked every 2 s for 30 s, every 10 s until two minutes, then every minute. The power-off is asked every 15 s, then every minute after two minutes (`TestAnUnconfirmedPowerOffBacksOff`). A 429 is waited out until `RateLimit-Reset`, at most 5 minutes (`TestHCloudRateLimit`, `TestARateLimitIsWaitedOut`) |
| F3 | The 2-minute health checks kept `maxUnhealthy: 100%`, so a partition longer than 120 s would reboot every joined worker | Medium | **Fixed.** Each `*-joined-ready-2m` check has `maxUnhealthy: 2`, the fence's own bound. `scripts/clusterapi-validate.sh` holds it, and its self-test proves the red case |
| F4 | A power-state read that failed on the first try left the awaiting gauge at 0, so `BexNodeFenceAwaitingPowerOff` stayed silent | Low | **Fixed.** A node counts as awaiting before the first read (`TestAwaitingIsCountedBeforeTheFirstRead`) |
| F5 | The census counted only nodes carrying the unreachable taint, which the node lifecycle controller stops adding once most of a zone is down | Low | **Fixed.** It counts every covered node whose Ready is `Unknown`, tainted or not (`TestTooManyUnreachableHoldsTheFence`, "one tainted of three Unknown"). A joining node, Ready `False`, does not count |
| F6 | The admission policy matched `nodes` and `machines` but not their subresources | Low | **Fixed for the fence.** It matches `nodes/*` and `machines/*` and allows only writes without a subresource ("a status write" cases). drain-guard's policy has the same gap, and its RBAC grants no subresource: **residual, owner drain-guard** (`deploy/gitops/base/drain-guard-admission.yaml`) |
| F7 | The identity could add its mark to an out-of-service taint someone else put on, and lift that taint later | Informational | **Fixed.** The taint and the mark can only be added together, to a node that had neither, and only removed together, from a node that had both ("adopt a taint someone else put on", "lift a taint someone else put on") |
| F8 | The token gives full control of the project: delete servers and volumes, or reach a control-plane server through rescue mode | Accepted residual | the same value is already on the platform pool in `kube-system/hcloud` for the CSI controller, so the fence exposes it to no new class of node. The pod runs non-root on a read-only root filesystem, with every capability dropped, under RuntimeDefault seccomp, with only the `hcloud` key projected at `0440`. `--hcloud-endpoint` must be `https`. **Egress fixed (w10/m779 t007):** the CiliumNetworkPolicy `bex-capi/node-fence-egress` (`deploy/gitops/base/node-fence-egress.yaml`) lets the pods reach only `api.hetzner.cloud:443`, the API server, and cluster DNS for that one name, so neither a connection nor a DNS query carries the token anywhere else. `scripts/gitops-validate.sh` holds its shape; the Calico mock cannot run it, so it is verified on production (w10/m779). One item stays open. **Owner the user:** a separate token in the same project, which could be revoked on its own (optional) |
| F9 | The Lease rule covered every Lease in `bex-capi`; anti-affinity was only preferred; the runbook linked this ADR before it existed | Informational | **Fixed.** get, update and patch are limited to the Lease `bex-node-fence`; the replicas never share a node; this ADR exists |

## Residuals

- drain-guard's admission policy does not match subresources (F6). Its RBAC grants none, so the gap only matters if its Role grows. Owner: drain-guard.
- The fence uses CAPH's project-wide token rather than a token of its own (F8). Owner: the user, optional.
