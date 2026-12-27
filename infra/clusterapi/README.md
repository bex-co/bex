# infra/clusterapi — node lifecycle via Cluster API

Declarative machines. A `Cluster` + `MachineDeployment` describe the desired node pool; the Cluster API controllers (installed via `clusterctl init`, kept in GitOps under `deploy/gitops/base/cluster-api.yaml`) reconcile them into real nodes.

- **`base/`** — shared, provider-agnostic bits (namespace, cluster-autoscaler annotations, MachineDeployment replica defaults used as patch targets).
- **`overlays/local-capd/`** — the full CAPD app-cluster manifest (Docker containers as machines). Generated with `clusterctl generate cluster ... --infrastructure docker`. Used by `infra/local`.
- **`overlays/hetzner-caph/`** — the CAPH equivalent (Hetzner). Same `Cluster` / `MachineDeployment` shape; provider-specific `*MachineTemplate`. [seam]

**Add / remove a machine:**

```
kubectl scale machinedeployment <name> --replicas=N     # or edit replicas
# or: let cluster-autoscaler scale it from pending pods (annotations in base/)
```

This is `bex-infra`; the bex control plane only observes the resulting `Node`s.

## Production version, bootstrap, and recovery

Production runs Kubernetes **v1.35.12** (w5/m988). The control plane and every worker pool run it on the `bex-worker-k8s-1-35-r20261218` snapshot, and Cluster Autoscaler runs `v1.35.3`. The 1.34.9 → 1.35.12 hop had moved the control plane and six of the seven cloud worker pools by 2026-12-14. `bex-tenant-lg` reached v1.35.12 when the 2026-12-18 incident rebuild created every pool afresh from this declaration. `scripts/clusterapi-validate.sh` still allows a staged one-minor hop for the next upgrade. A fresh bootstrap or disaster-recovery cluster applies the current declaration directly; it does not replay historical Kubernetes minors.

An existing cluster is different: Kubernetes and kubeadm upgrades must advance exactly one minor at a time. The completed production path was `1.31 → 1.32.13 → 1.33.13 → 1.34.9 → 1.35.12`. For a future upgrade:

1. Take and verify fresh application-cluster etcd and OpenBao snapshots. Keep the preceding manifest commit and active worker snapshot selector as the rollback point.
2. Bake the target-minor worker image, then stage control plane, burst canary, tenant baseline, and platform pools in separate reviewed commits. Never combine minors or roll every pool in one mutation.
3. After each stage, run `scripts/ops/wait-capi-rollout.sh`; after each minor, run `scripts/verify-substrate.sh`, the App lifecycle smoke, and the managed Postgres lifecycle/SQL smoke. Take new recovery snapshots before proceeding.
4. If a stage fails, stop the next stage. Revert to the immediately preceding declaration and retained worker image. Restore etcd only when the CAPI state itself is damaged; ordinary replacement failure is repaired declaratively.

A control-plane roll no longer strands the worker kubelets (w9-routine/m1192). Before KCP removes a leaving Machine's etcd member, drain-guard's pre-terminate hook has that node's API server stopped, so the kubelets connected to it reconnect to the others; on 2026-12-11, without it, all 14 workers stopped renewing their leases for about 90 s and most went `Unknown`. During a control-plane stage, watch for `releasing the pre-terminate hook` in drain-guard's log once per replaced Machine ([runbooks/drain-guard.md](../../docs/runbooks/drain-guard.md#control-plane-rolls-the-api-server-hand-off)). `scripts/control-plane-roll-drill.sh` rehearses the roll on the CAPD mock: on 2026-12-21 it saw worker leases 113–147 s old and both workers `Unknown` without the hand-off, and at most 13 s old with it. On 2026-12-22 one production control-plane Machine was replaced with the hand-off on: no worker went more than 10 s between lease renewals, and no failure fact or alert email was recorded ([w9-routine/m1192](../../.pm/w9-routine/done/m1192/README.md)).

Cluster DNS survives a roll because Argo adds a required two-node spread and a PodDisruptionBudget to kubeadm's CoreDNS Deployment ([`coredns-spread.yaml`](../../deploy/gitops/overlays/prod/coredns-spread.yaml), w9-routine/164). KCP patches only that Deployment's image and Corefile volume, so neither owner reverts the other. Before a control-plane stage, check that `kubectl -n kube-system get pods -l k8s-app=kube-dns -o wide` shows two nodes.

A roll can also stall on Hetzner capacity rather than on anything declared here. When Hetzner refuses a server (`resource_unavailable`, for example the `cx` line sold out in every location on 2026-11-16), CAPH marks that surge Machine's HCloudMachine `ServerCreateFailedIrrecoverableError` and never retries it, and MachineHealthCheck's `HCloudRemediation` skips it without handing it back to its owner because there is no server to reboot (observed for both worker pools on 2026-11-12 and the control plane on 2026-11-26, `w6/191`). `scripts/ops/wait-capi-rollout.sh` deletes a `MachineSet`- or `KubeadmControlPlane`-owned Machine whose server was refused a minute ago (`SERVER_CREATE_RETRY_SECONDS`, default 60), so its controller retries the creation and the roll completes as soon as capacity returns. Transient placement refusals come a dozen to a seven-node roll, so a five-minute interval spent the wait's hour on them alone (`w5/225`). A Machine that already has a server (`providerID`) or Node (`nodeRef`) is never deleted, and a Machine with any other owner is reported, not deleted. If capacity stays out, the wait times out with the HCloudMachine reasons in its diagnostics; the old nodes keep serving, because CAPI releases an old Machine only once its replacement is Ready. A pool that is only short of servers, with no surge and every Machine that has a server on the desired version, is a scale-up rather than a roll: the wait reports its Machines waiting for a Hetzner server and does not hold the run for them (w22/m1230). For `bex-tenant-0`, fixed at eight, its joining MachineHealthCheck retries them in the cluster about every ten minutes ([ADR053 § Fixed at eight](../../docs/ADR053-node-instance-types.md#fixed-at-eight-2026-12-27-w22m1230)). Do not answer a stock-out by moving a pool to another server type unless [ADR053](../../docs/ADR053-node-instance-types.md) calls for it: that surrenders the working `cx` servers, which cannot be recreated while the line is out of stock.

The exact rollback objects, workflow runs, compatibility findings, and per-minor verification evidence are recorded in [`docs/drills/2026-07-27-platform-deprecation-preflight.md`](../../docs/drills/2026-07-27-platform-deprecation-preflight.md). The data restore procedures remain [`ADR011-etcd-backup-restore.md`](../../docs/ADR011-etcd-backup-restore.md) and [`ADR015-openbao-backup-restore.md`](../../docs/ADR015-openbao-backup-restore.md).
