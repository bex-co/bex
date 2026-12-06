# w10 · m779 — Services on a node that fails outright run again within minutes, disks, datastores and the image registry included, as on Render

**Worker:** worker10 **Goal:** When a node fails outright (powered off, kernel hang, host loss), the platform confirms its server is off, marks it out of service, and every affected kind is serving again within minutes with no human: disk-backed services, Key Value, single-instance Postgres and the Zot registry included, as Render "automatically moves affected services to new instances". **Status:** blocked (t001–t006, t008, t009 done; t007 steps 1–2 done, the fence runs in production; t007 step 3, the production drill, waits for the user's go-ahead or their choice to skip it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Measure: power off a worker on dev-10 with production's 45 s eviction and time every kind back to serving — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Design the fence: confirm the dead server is off, then mark the node out of service — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Implement the fence with its RBAC, admission rule and provider credential — **DONE** | 2h30m | t002 |
| [t004](done/t004.md) | MachineHealthChecks: a node that lost Ready is remediated in about 2 minutes; only a joining node keeps 600 s — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Security review of the fence's power-off credential and taint rights — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Re-run t001's drill with the fence armed — **DONE** | 1h15m | t003, t004, t005 |
| [t007](t007.md) | Production: ship the fence, confirm it is armed, and drill a disposable burst node only with the user's go-ahead | 1h | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007, t008 |
| [t010](t010.md) | Closeout | 10m | t009 |

Total: **10 tasks, about 10h**.

## Definition of done

1. On the mock cluster, after a worker is powered off, disk-backed services, Key Value, single-instance Postgres and the Zot registry serve again within 3 minutes and stateless services within 2 minutes; t001's baseline and the new timings are in ADR004.
2. No RWO volume is attached to two nodes at any moment of the drills.
3. A test proves a node whose power-off is unconfirmed is never tainted `out-of-service`.
4. Production runs the fence and the split health checks; the milestone records the production burst-node drill's result or the user's explicit choice to skip it.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w10 for only one aspect of render parity (focus on the deep core values)` (2026-12-04, item 2), filed by `/pmx 1,2,5 to w10` after a re-verification on `origin/main` `e9f9c5a1fa`: no `out-of-service` handling anywhere; health checks of 600 s then one Reboot (`retryLimit: 1`); Key Value a single-replica StatefulSet; disks on `Recreate` Deployments with RWO volumes. Widened at filing: the proposal's item 3 (Zot HA on S3 with a Redis cache) was abandoned because Zot's dominant outage is this same node-loss path (a single-replica StatefulSet on an RWO volume), which the fence fixes; Zot is now in this milestone's drills and DoD.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): Render "automatically moves affected services to new instances, but this can take a few minutes" ([uptime-best-practices](https://render.com/docs/uptime-best-practices)).
- **Expected outcome:** A hard node failure costs stateful services minutes, not the 13–16 minutes (or a human) the current health-check and reboot path implies; image pulls recover with them.
- **Why now:** Disks reopened on 2026-08-22 (ADR082) and every Key Value is single-replica, so the exposed set grows; the hard-failure path has never been drilled; with `PullAlways` (w4/426) a stuck Zot also stops every other service's restart.
- **Recommendations recorded (not user decisions):** Power off, confirm, then taint is the proposal's hard rule; the production drill waits for the user's go-ahead (t007).
- **Render parity:** omitted: no REST, GraphQL, MCP or dashboard change; `server_hardware_failure` already exists.

## Drill record (t001, t006, mock, 2026-12-05)

`scripts/node-loss-drill.sh` on the local CAPD cluster, with production's 45 s tolerations and an attachable NFS class that behaves as Hetzner's volumes do. Without the fence, a power cut held disk-backed services, Key Value, Zot and single-instance Postgres for 39–41 minutes (the Machine's drain waited for CloudNativePG's 1800 s grace, then the attach/detach controller's 6 minutes). With the fence, over three power cuts and a hung node: stateful kinds 96–155 s, stateless 86–107 s, `server_hardware_failure` recorded for a dev-10 web service each time, and no volume attached to two nodes in any sample. Details and per-run tables: [ADR004 § A node that fails outright](../../../../docs/ADR004-app-deployment.md#a-node-that-fails-outright-w10m779).

## Parked 2026-12-05

`02c28c0e7d` shipped the fence's binary, policy, alerts, health-check split and drill, but not its Deployment: `config/prod` can include `../node-fence` only once a pin carries the binary (Argo applies a manifest before its image is pinned, w8-routine/331). Until then the joined health checks have no labelled Machines and stay inert, and production keeps its 600 s checks. When the pin carries it, t007 steps 1–2 wire and verify the fence; step 3, the production node-loss drill on a disposable `bex-tenant-burst` node, needs the user's explicit go-ahead or their choice to skip it. t010 closes out after that.

## Unblocked, shipped and parked again 2026-12-05

- **Gate cleared (verified evidence).** Production's pin `5d12d65a8c7e` (`85273133c8`) carries `02c28c0e7d`: `git merge-base --is-ancestor 02c28c0e7d 5d12d65a8c7e` exits 0. Recorded with `/pm unblock w10/m779` by the `/loopx` worker.
- **Red main fixed first.** `02c28c0e7d`'s drill manifests and the fence's `controller:latest` placeholder failed `scripts/image-pin-validate.sh` (every `scripts (test)` run since had been cancelled by the next push). `76e6c60916` digest-pins the drill's ten images and enumerates the placeholder beside drain-guard's.
- **t007 step 1 shipped.** `ae35dc6e1e` adds `../node-fence` to `config/prod`, a `kubectl -n bex-capi rollout status deploy/bex-node-fence` wait to `deploy.yml`, and the CiliumNetworkPolicy `bex-capi/node-fence-egress` (`deploy/gitops/base/node-fence-egress.yaml`): egress default-denied except `api.hetzner.cloud:443`, the API server (443 and its 6443 backend) and kube-dns, where Cilium's DNS proxy answers only `api.hetzner.cloud` and its three `cluster.local` search expansions. That closes [ADR127](../../../../docs/ADR127-security-review-node-fence.md) F8's egress item. `scripts/gitops-validate.sh` holds the wiring and the policy's shape (nine mutants red).
- **A defect of the ship, fixed 5 minutes later.** Argo refused the whole `bex-operator` sync, because the fence's get-only Role for node Leases lives in `kube-node-lease`, which the `bex-platform` AppProject did not list. `1f30384eb2` lists it, and `gitops-validate.sh` now fails whenever `config/prod` renders into a namespace the project does not permit (red on the old project). `bex-operator` synced and the fence's pods started at 12:00:52Z; no operator or bex-api roll was lost, and the deploys of both commits succeeded.
- **t007 step 2 verified on production (12:00–12:05Z).**
  - `bex-capi/bex-node-fence` is 2/2 on `bex-platform-k9wb4-jfc55` and `-dpjxh`, image `bex-operator@sha256:fa40ea00…` (pin `5d12d65a8c7e`), and the replica on `-jfc55` holds the `bex-node-fence` Lease.
  - `bex_node_fence_watched_nodes`: `bex-platform` 3, `bex-tenant-0` 6, `bex-tenant-burst` 2, `bex-tenant-lg` 1. That is every covered pool with a node: `bex-tenant-xxl` is at 0, and `bex-tenant-xl`'s two Machines have no server, because Hetzner refuses `cx53` at the project's shared-core limit ([w4/761](../../../w4/blocked/761.md)'s gate, not this fence).
  - Every Ready Machine of those pools (12) carries `bex.co/node-joined=true` (`bex_node_fence_machines_joined_total 12`), so the `*-joined-ready-2m` health checks now select them.
  - The mounted token works from the pod: `bex_node_fence_provider_reachable 1` is the fence's `GET /servers` with the `hcloud` key of `bex-capi/hetzner`, taken at 12:00:53Z through the egress policy (created 11:56:17Z), and the log has no `the provider refused the fence's credential`.
  - The policy is enforced: both endpoints report egress enforcement in `cilium-dbg endpoint list`, and Hubble shows the DNS queries proxied, `api.hetzner.cloud:443` and the API server's 6443 forwarded, and nothing dropped.
- **Remaining gate (owner: the user, `/unblock w10`).** t007 step 3, the production node-loss drill on a disposable `bex-tenant-burst` node with services in `bex-canary`, runs only with the user's explicit go-ahead; the alternative is the user's explicit choice to skip it. No production node was powered off.
- **Next once the user answers.** With a go-ahead: steer a disposable web service, Key Value and disk-backed service in `bex-canary` onto one `bex-tenant-burst` node, power that server off (`hcloud server poweroff`), time each kind back to serving as t006 did, check that no volume attaches to two nodes, and record the table in ADR004 and here. With a skip: record the user's choice here. Either way t010 then closes the milestone (DoD 4).

