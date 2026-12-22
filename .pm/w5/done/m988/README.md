# w5 · m988 — kube-apiserver on a CVE-2026-124275-fixed release

**Worker:** worker5 **Goal:** production's kube-apiserver runs a release that fixes CVE-2026-124275 (v1.35.12 or later), and the advisory's admission policy guards the cluster until it does. **Status:** done (2026-12-21: every pool runs v1.35.12, the post-hop checks passed, and the stale 1.32–1.34 templates are pruned from the overlays and the cluster)

## Tasks (in order)

| id   | title                                                                                                    | est   | depends_on |
| ---- | -------------------------------------------------------------------------------------------------------- | ----- | ---------- |
| t001 | [Deny `range` in CRD printer-column jsonPaths until the apiserver is fixed; client-go v0.37.4](done/t001.md) — **DONE** | 1h    | —          |
| t002 | [Cilium 1.19.5 → 1.20 on Kubernetes 1.34.9](done/t002.md) — **DONE**                                                     | 1h30m | —          |
| t003 | [The patched kubelet at v1.35.12](done/t003.md) — **DONE**                                                               | 1h30m | —          |
| t004 | [Let the Cluster API validator stage a one-minor hop](done/t004.md) — **DONE**                                           | 45m   | —          |
| t005 | [Bake `bex-worker-k8s-1-35`](done/t005.md) — **DONE**                                                                    | 45m   | t003, t004 |
| t006 | [Control plane to v1.35.12](done/t006.md) — **DONE**                                                                     | 1h30m | t002, t005 |
| t007 | [Worker pools and Cluster Autoscaler to 1.35](done/t007.md) — **DONE**                                                 | 2h    | t006       |
| t008 | [Verify the hop and retire the stop-gap policy](done/t008.md) — **DONE**                                               | 1h    | t007       |
| t009 | [Simplify](done/t009.md) — **DONE**                                                                      | 20m   | t008       |
| t010 | [Test coverage](done/t010.md) — **DONE**                                                                                 | 30m   | t008       |
| t011 | [Closeout](done/t011.md) — **DONE**                                                                      | 10m   | t009, t010 |

## Definition of done

1. The `bex-crd-printer-column-range` ValidatingAdmissionPolicy is live on production: a server-side dry-run CRD whose printer column's `jsonPath` contains `range` is denied by it, and one without is admitted.
2. `kubectl -n kube-system get pods -l component=kube-apiserver` lists three pods on `registry.k8s.io/kube-apiserver:v1.35.12` (or a later fixed release), every Node reports the same release, and the KubeadmControlPlane and every MachineDeployment have converged on it.
3. `scripts/verify-substrate.sh`, the App lifecycle smoke and the managed Postgres lifecycle/SQL smoke pass after the hop, and the post-hop etcd and OpenBao backup Jobs complete.
4. `scripts/gitops-validate.sh` no longer requires the stop-gap, because the declared control plane runs a fixed release. The policy is removed, or kept with a recorded reason.

## Source + Goal linkage

- **Source:** user request 2026-12-10, to research how to fix CVE-2026-124275 for kube-apiserver and then to fix it and land. The advisory is the Kubernetes SRC's [oss-security post of 2026-12-08](https://openwall.com/lists/oss-security/2026/12/08/19), tracked upstream in [kubernetes/kubernetes#144789](https://github.com/kubernetes/kubernetes/issues/144789).
- **The CVE:** a data race in `k8s.io/client-go/util/jsonpath`, reached through `range` in a CRD's `additionalPrinterColumns[].jsonPath` under concurrent table reads, gives code execution as kube-apiserver. It needs an identity that can create or update a CRD and read its custom resources. Affected: up to v1.35.11, v1.36.0–v1.36.7 and v1.37.0–v1.37.3 (client-go likewise). Fixed: v1.35.12, v1.36.8 and v1.37.4. The code dates from v1.11, so 1.34 is affected and has no fix.
- **Production on 2026-12-10 (read-only checks):**
  - Three kube-apiservers and 17 Nodes run v1.34.9.
  - 0 of 103 CRDs have `range` in a printer column.
  - Tenant pods mount no service-account token. CRD create/update is held by six platform identities: the Argo CD controller and server, cert-manager's cainjector, cilium-operator, the garbage collector, and the cluster-admin groups.
  - The apiserver keeps no audit log, and all three apiservers had 0 restarts.
  - None of bex's Go binaries (operator, backend, cli) links `client-go/util/jsonpath`.
- **Goal linkage:** a secure, supported substrate under every workspace. An apiserver compromise exposes every tenant's Secrets.
- **Expected outcome:** the exploit path is closed at once by t001. The durable fix, a fixed apiserver, follows by the staged hop the 1.31 → 1.34 upgrade used ([`infra/clusterapi/README.md`](../../../../infra/clusterapi/README.md), [`docs/drills/2026-07-27-platform-deprecation-preflight.md`](../../../../docs/drills/2026-07-27-platform-deprecation-preflight.md)).
- **Why now, and in this order:**
  - Likelihood is low but the consequence is high, and 1.34 is past upstream support with no patch.
  - Cilium 1.19 is e2e-tested on Kubernetes 1.31–1.34 only (`Documentation/network/kubernetes/requirements.rst` on `v1.19`), and 1.20 on 1.33–1.36. So Cilium moves first (t002), as the 2026-07-27 preflight chose the smallest destination every component supports.
  - The node image carries a kubelet patched for an exact release (t003).
  - `scripts/clusterapi-validate.sh` requires every pool to equal the Packer pin, which forbids the README's staged hop (t004).
  - The bake needs the user's approval of the `production-snapshot` environment (t005). _Corrected 2026-12-11: `production-snapshot` has no required reviewers (`gh api …/environments`), as `.pm/DO_NOT_DO.md` #ENV-REVIEWERS requires, so a dispatch from `main` runs without approval._
  - 1.35 itself leaves upstream support around February 2027, so the 1.36 hop is next.
- **Render parity:** omitted. This is pure infrastructure, with no REST, GraphQL, MCP or dashboard change.

## Progress log

- **2026-12-11, `bex-tenant-xl` cleared:** every `app-cluster (CAPH)` run since 2026-11-29 timed out at `wait for app cluster fleet rollout` on `bex-tenant-xl` ([w4/761](../../../w4/blocked/761.md)). That blocks the Cilium install step behind it and every staged roll here. At 08:09Z production had 0 Pending pods, none targeting the xl serving pool, and no xl Node, yet the pool sat at 2 replicas whose servers Hetzner refused (`shared core limit exceeded`). Its joining MachineHealthCheck replaced them about every 10 minutes, before Cluster Autoscaler's 15-minute provision timeout. `kubectl -n bex-capi scale machinedeployment bex-tenant-xl --replicas=0` ran at 2026-12-11T08:10:11Z: replicas 2 → 0, bounds unchanged (min 0 / max 4). w4/761's gate stays open.
- **Hetzner headroom:** the fleet uses 76 of the project's 80 shared vCPUs. A `cx33` surge (control plane, platform, tenant-0, burst) fits. A `cx43` (tenant-lg) or `cpx42` (sandbox) surge needs 8, so it needs another node gone first.
- **2026-12-11, Cilium 1.19.5 → 1.19.11 → 1.20.5 (t002):** the pre-flight check passed on production for both versions (17/17 DaemonSet pods and the policy validator Ready), and each roll came through `app-cluster (CAPH)`. The 1.19.11 roll stalled two workers in `Init:CrashLoopBackOff`: the agent's `config` init container dialing `10.96.0.1:443` sent its SYN out `enp7s0` with the node's public address, and nothing answered (the 1.19.5 `cilium-dbg` hung the same way on that node). `k8sServiceHost`/`k8sServicePort` now name the kubeconfig's server, the control-plane load balancer (f0c1965d4a, applied first by hand as Helm revision 97 to finish the roll). On 1.20.5, all 17 agents report `OK`, WireGuard has 16 peers, the egress meter is 8/8, and `scripts/verify-substrate.sh` passes every check.
- **2026-12-11, pre-hop recovery point (t006):** `m988-preupgrade-etcd-20261211-0843` and `m988-preupgrade-openbao-20261211-0843` each completed with one success (08:43:33Z and 08:43:19Z).

## Blocked (2026-12-11)

- **Done:** t001–t006. Production's kube-apiserver runs v1.35.12, so CVE-2026-124275 is fixed (DoD 1 met on 2026-12-11, and the stop-gap is retired by 2fd82d27a6, which meets DoD 4). Cilium runs 1.20.5, and the 1.35 snapshot is baked.
- **Gate (2026-12-11, cleared 2026-12-14 for `cx33`):** the worker pools' roll (t007) needed Hetzner to create `cx33`/`cx43` again. On 2026-12-11 the whole `cx` line was unavailable in every EU location ([t007](done/t007.md)).
- **Or the user decides:** to finish sooner, approve ADR053's `cpx` fallback for the worker pools (`cpx32`, and `cpx42` for `bex-tenant-lg`), at about 4.7× the `cx33` price per node. The control plane already runs that fallback (dca41e934b).

## Unblocked (2026-12-14)

- **Affected:** `w5/m988`, `w5/m988/t007`, `w5/m988/t008`.
- **Source:** verified live evidence after the `2026-12-14` date gate passed (`2026-12-14T04:00Z`).
- **Finding:** `GET /v1/server_types` still lists `cx23`/`cx33`/`cx43`/`cx53` with `available: false` in `fsn1`, `nbg1`, and `hel1`, which is a known unreliable flag for the `cx` line ([ADR053](../../../../docs/ADR053-node-instance-types.md), `w1/144`, `w6/m624`). An empirical `POST /v1/servers` probe for a `cx33` in `fsn1` (`start_after_create: false`) succeeded with HTTP 201 and was immediately deleted, confirming `fsn1` can create `cx33` again. `cx43` (`8` shared vCPUs) will be empirically probed before `bex-tenant-lg` rolls, once `bex-tenant-burst` is temporarily scaled down to leave 8 shared vCPUs of headroom under the 80-core limit.
- **Next steps:** execute `t007` in staged commits (burst canary + Cluster Autoscaler `v1.35.3`, then `bex-tenant-0`, then `bex-tenant-lg`/`xl`/`xxl`, then `bex-platform` unsealing each moved OpenBao member, then `sandbox-pool.yaml` out of band, then prove burst scale-from-zero), then `t008` (verify-substrate, App + Postgres smokes, post-hop etcd/OpenBao backups, docs), `t009` (Simplify), and `t011` (Closeout).

## Blocked (2026-12-14)

- **Progress today (t007):** six of the seven Hetzner Cloud worker pools plus Cluster Autoscaler `v1.35.3` rolled cleanly onto Kubernetes `v1.35.12` (`bex-worker-k8s-1-35`, kernel `6.8.0-155`):
  - `bex-tenant-burst` + Cluster Autoscaler `v1.35.3` (`b71988f189`, `app-cluster` run `49210357532`): 2/2 Ready on `v1.35.12`, CA `1/1` Running on `v1.35.3`.
  - `bex-tenant-0` (`dcca609414`): 7/7 Ready on `v1.35.12` (converged with `SERVER_CREATE_RETRY_SECONDS=35 bash scripts/ops/wait-capi-rollout.sh` after run `49212806187` timed out at 5/7 on transient `cx33` placement refusals).
  - `bex-tenant-xl` and `bex-tenant-xxl` (`4ea5483fc4`, `app-cluster` run `49225490660`): 0/0 on `v1.35.12`.
  - `bex-platform` (`ac3a0982e5` / `f182c7bbae`, `app-cluster` run `49231293516`): 3/3 Ready on `v1.35.12`; each moved OpenBao Raft member was unsealed (`3/3` Ready on distinct nodes), and all four platform CNPG clusters stayed `2/2` Ready.
  - `bex-sandbox` (`7f4fbabdd5`, applied out of band while `bex-tenant-burst` was scaled `2 → 1` for 8-vCPU headroom and restored `1 → 2` afterwards): 1/1 Ready on `v1.35.12`, gVisor verified (`4.19.0-gvisor`).
  - Live health: 17 of 18 Nodes (`16/17` cloud nodes + `bm-bex-3121194`) run `v1.35.12`, Cilium `1.20.5` is `18/18` Ready, and `scripts/verify-substrate.sh` passed all 10 checks (`1f8757282e` updated check 8 to compare Hetzner Cloud servers against `HCloudMachine` count).
- **Gate (date gate: 2026-12-17):** only `bex-tenant-lg` (`1` `cx43` node) remains on `v1.34.9` (a supported kubelet skew; CVE-2026-124275 is already fixed on all three `kube-apiserver` pods). On 2026-12-14 between `06:12Z` and `07:27Z`, 29/29 empirical `POST /v1/servers` probes for `cx43` in `fsn1` (both with `bex-tenant-0`/`bex-tenant-large` placement groups and with no placement group, at `72/80` shared vCPUs and `36/40` Primary IPs) failed with HTTP 412 `resource_unavailable - error during placement`. On the gate date, temporarily scale `bex-tenant-burst` `2 → 1` (for 8 shared vCPUs of headroom under the 80-core cap) and empirically probe `POST /v1/servers` for `cx43` in `fsn1` (`start_after_create: false`, delete immediately). If `cx43` succeeds, roll `bex-tenant-lg` (`bex-tenant-lg-k135-cx43` → `v1.35.12`), restore `bex-tenant-burst` to `2` (proving Cluster Autoscaler `v1.35.3` scale-up), and complete `t008` (full post-hop `verify-substrate.sh`, App + Postgres lifecycle smokes, etcd/OpenBao backup Jobs, final doc closeout), `t009` (Simplify), and `t011` (Closeout). If `cx43` is still uncreatable, follow § Decision 2026-12-20 below (the `cpx42` fallback) instead of parking again.
- **Superseded 2026-12-20:** the `cpx42` fallback this bullet offered for `bex-tenant-lg` (€81.00/mo vs €18.49/mo for `cx43`, ~4.4×) is now the plan if the probe fails. See § Decision 2026-12-20.

## Decision 2026-12-20 — fall back to `cpx42` instead of parking again

- **Affected:** `w5/m988/t007` (`bex-tenant-lg`), then `t008`, `t009` and `t011`.
- **Source:** the user's standing instruction that agents take the open decisions on bex and continue. The fallback was put to the user on 2026-12-20 before `/loopx w5` and drew no objection. It is not recorded as the user's own approval.
- **Decision:** probe `cx43` in `fsn1` first, as the gate above says. If it is still uncreatable (HTTP 412 `resource_unavailable`), do not park again. Roll `bex-tenant-lg` onto ADR053's documented `cpx42` fallback (8 vCPU / 16 GB, €81.00/mo against €18.49/mo for `cx43`, about €62.50/mo more for its one node). Use a new immutable `…-k135-cpx42` template and an `infrastructureRef` repoint, as ADR053 describes. `cpx42` needs the same 8 shared vCPUs of headroom, so the `bex-tenant-burst` `2 → 1` step applies unchanged. Restore it to `2` afterwards.
- **Why:** `kube-apiserver` already runs a CVE-2026-124275-fixed release, so the risk left is small. But one pool on `v1.34.9` blocks t008's stop-gap retirement and the next Kubernetes hop. `cx43` has been out of stock since 2026-12-14, and waiting has no end date.
- **Follow-up to file when the roll lands:** an inbox note to move `bex-tenant-lg` back to `cx43` once a probe creates one, at about €62.50/mo saved.
- **Acceptance:** `bex-tenant-lg`'s node runs `v1.35.12`, Cluster Autoscaler `v1.35.3` scales `bex-tenant-burst` back to `2`, and t008's checks pass.

## Gate check (2026-12-20) — the 2026-12-18 rebuild already put `bex-tenant-lg` on v1.35.12

- **Affected:** `w5/m988`, `w5/m988/t007`, `w5/m988/t008`.
- **Source:** verified evidence, after the `2026-12-17` date gate passed.
- **Finding:** `bex-tenant-lg` no longer runs v1.34.9. The 2026-12-18 incident rebuild created every pool afresh from the 1.35 declaration on the `bex-worker-k8s-1-35-r20261218` snapshot, with `bex-tenant-lg` on `bex-tenant-lg-k135-cx43`, so `fsn1` created a `cx43` that day. 24bac13c94 brought that declaration to main. [app-cluster run 50711399305](https://github.com/bex-co/bex/actions/runs/50711399305) re-applied the overlay at 2026-12-21T02:03Z with every `HCloudMachineTemplate` unchanged. `scripts/ops/wait-capi-rollout.sh` then found the fleet converged at once: control plane 3/3, `bex-platform` 3/3, `bex-sandbox` 1/1, `bex-tenant-0` 7/7, `bex-tenant-burst` 2/2, `bex-tenant-lg` 1/1, `bex-tenant-xl` 2/2 and `bex-tenant-xxl` 0/0, all Running+Ready at v1.35.12. The run's node listing shows all 19 Nodes on kubelet v1.35.12. Cluster Autoscaler is pinned to `v1.35.3` (`deploy/gitops/base/autoscaler.yaml`). `bex-tenant-xl` (autoscaler min 0 / max 4, with replicas left to the autoscaler) holds 2 Nodes on the rebuilt cluster, which only a scale-up from zero produces.
- **So § Decision 2026-12-20 does not apply.** Its trigger, a `bex-tenant-lg` still on v1.34.9 behind a `cx43` stock-out, is gone. No `cx43` probe ran, no `…-k135-cpx42` template was added, `bex-tenant-burst` was not scaled down, and there is no "move `bex-tenant-lg` back to `cx43`" inbox note to file. The probe could not have run anyway: the Hetzner API answers `.env`'s `HCLOUD_TOKEN` with HTTP 401 since the rebuild.
- **t007 is done.** t008's live checks remain, and they need the cluster, which this checkout cannot reach.

## Blocked (2026-12-20)

- **Done:** t001–t007 and t010. Every Machine and Node runs v1.35.12, and Cluster Autoscaler runs the 1.35 line. `infra/clusterapi/README.md` and the 1.35 section of `docs/drills/2026-07-27-platform-deprecation-preflight.md` now say so.
- **Gate (your action, `/unblock w5`, the same as w10/m1179's):** production access with the credentials issued after the 2026-12-18 rebuild. `bash scripts/ops/fetch-app-kubeconfig.sh` exits 22 because the Hetzner API answers `.env`'s `HCLOUD_TOKEN` (last written 2026-11-16) with 401 `the token you have provided is invalid`. Put the new token in this checkout's `.env` (mode 0600). If the rebuild also replaced the `bex` SSH key or the control-plane host key, install that key and pin it (`~/.ssh/bex_cp_host_ed25519.pub` or a verified `BEX_SSH_KNOWN_HOSTS_FILE`). No CI workflow runs these checks for a worker: `cluster-diagnose.yml` only reads one service's pods.
- **Next, once the kubeconfig fetch works:** t008 as written: `scripts/verify-substrate.sh`, the App lifecycle smoke (`scripts/samples-lifecycle.sh hello-go`, QA user in `bex-canary`), the managed Postgres lifecycle/SQL smoke, and one etcd and one OpenBao backup Job, each with one successful completion. Also read Cluster Autoscaler's image tag and a scale-up in `kube-system/cluster-autoscaler-status`. If the Postgres smoke's database reads `BackupStoreUnavailable`, that is [w6/305](../../../w6/blocked/305.md), and the smoke waits for it. Then mark both docs complete, and run t009 (`/simplify`, plus pruning the unreferenced `…-k132`/`-k133`/`-k134` templates per ADR053) and t011.

## Unblock 2026-12-21

- **Affected:** `w5/m988` (t008).
- **Source:** verified evidence, recorded through `/pm` when the user asked for a board triage before `/loopx w5`.
- **Finding:** Production access works again on 2026-12-21. The user installed the post-rebuild SSH client key and a host-key pin. `.env` names them (`BEX_SSH_PRIVATE_KEY_FILE`, `BEX_SSH_KNOWN_HOSTS_FILE`) beside a working `HCLOUD_TOKEN`. `bash scripts/ops/fetch-app-kubeconfig.sh` succeeds, with the control-plane host key pinned and failing closed, and the cluster reports 20 Nodes, all `Ready` on `v1.35.12`.
- **Next:** t008: `scripts/verify-substrate.sh`, the App and managed Postgres lifecycle smokes (the Postgres one waits for w6/305 if its database reads `BackupStoreUnavailable`), one etcd and one OpenBao backup Job, and a live read of Cluster Autoscaler `v1.35.3` and a scale-up. Then t009 and t011.

## Closed 2026-12-21

- **The definition of done holds on production.**
  1. The `bex-crd-printer-column-range` policy guarded the cluster until the hop, and 2fd82d27a6 retired it.
  2. All three `kube-apiserver` pods, all 20 Nodes, the KubeadmControlPlane and every MachineDeployment run v1.35.12.
  3. `scripts/verify-substrate.sh` checks 1–10, the App and managed Postgres smokes, and one etcd and one OpenBao backup Job passed ([t008](done/t008.md)). Check 11, the Primary IP headroom w5/m1151 added after the hop, waits on that milestone's reading of the project's real limit.
  4. `scripts/gitops-validate.sh` passes without the policy.
- **Cleanup:** [t009](done/t009.md) pruned 21 unreferenced 1.32–1.34 templates from the overlays. [t011](done/t011.md) deleted the 18 of them that were live. ADR053's worker fallback now adds its cpx32 template at the flip.
- **Next hop:** 1.35 leaves upstream support around February 2027, so 1.36 is next. `scripts/clusterapi-validate.sh` still allows the staged one-minor hop.
