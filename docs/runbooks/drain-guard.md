# Runbook: drain-guard (node rolls hand single-instance services over)

**What it is:** `bex-system/bex-drain-guard` holds a CAPI pre-drain hook on every guarded serving-pool Machine (`bex-tenant-0`, `bex-tenant-xl`, `bex-tenant-xxl`). When a Machine is deleted, it cordons the node, rolls each App whose only Ready pods are there onto another node, waits for any active cron run pods on the node to finish, and then releases the hook so CAPI drains. It does the same Deployment hand-over, without a hook, when Cluster Autoscaler marks a guarded node for removal (see below; CA already skips active cron runs via `safe-to-evict: "false"`). Design: [ADR004 § Node rolls](../ADR004-app-deployment.md#node-rolls-hand-single-instance-services-over-before-the-drain-w1m186). Board: `w1/m186`, `w1/m187`, `w35/004`.

## What you will see during a roll

- The deleting Machine reports that it is waiting for a pre-drain hook (`kubectl -n bex-capi get machine <m> -o yaml`, `Deleting` condition). The hook is `pre-drain.delete.hook.machine.cluster.x-k8s.io/bex-drain-guard: bex-drain-guard`.
- The node is cordoned before CAPI drains it.
- Each handed-over App's Deployment gains `drain-guard.bex.co/evacuated-from: <node>` on its pod template. The annotation stays there, like `kubectl rollout restart`'s, and is harmless.
- The App reconciler records the handover on `App.status.platformRedeploy` (`Started` → `Ended`), and bex-api records one `zero_downtime_redeploy_started` (`trigger: node_replacement` for a Machine roll, `node_consolidation` for a CA scale-down) and one `zero_downtime_redeploy_ended` on the service's Events feed, REST/GraphQL/MCP and subscribed webhooks (`w4/m504`). Disk-attached (`Recreate`) services record neither.
- drain-guard logs in this order: `cordoned the node`, `starting a replacement off the node`, then `releasing the pre-drain hook: <reason>`.

```bash
kubectl -n bex-system logs deploy/bex-drain-guard --since=1h
```

## Cluster Autoscaler scale-downs

CA taints a node it is removing `ToBeDeletedByClusterAutoscaler`, waits `node-delete-delay-after-taint` (5m, `infra/clusterapi/autoscaler-values.yaml`), then evicts what is left itself. On the taint, drain-guard logs `starting a replacement off the node` for each at-risk App on a guarded node. It does not cordon and does not touch the Machine. CA's own log shows `Scale-down: waiting 5m0s before trying to delete nodes`.

```bash
kubectl get nodes -o custom-columns=NAME:.metadata.name,TAINTS:.spec.taints[*].key | grep ToBeDeleted
```

If the delay is ever lowered toward upstream's 5s, the window disappears and consolidations evict single-instance services again; `scripts/clusterapi-validate.sh` fails below 2m.

## The hold is bounded

drain-guard releases the hook at the latest **10 minutes** after the Machine's deletion (`--max-hold`), whatever the state of the replacements or active cron runs. It also releases at once in these cases:

- the Machine has no node;
- the node is gone or not Ready;
- every App Deployment on the node already has a Ready instance elsewhere and no cron run pod on the node is active (`Pending`/`Running`, non-deleting);
- the only Apps there are disk-attached (`Recreate`) and no cron run is active.

A roll is therefore never pinned by drain-guard. The worst case is the eviction behavior from before m186 (and for a cron run still active after `--max-hold`, `w35/m933` classifies its eviction as `unsuccessful` with `reason.evicted`).

## If drain-guard is down

CAPI waits for the hook while drain-guard is not running, because nothing else removes it. Restore the Deployment first (`kubectl -n bex-system rollout status deploy/bex-drain-guard`). If a roll must proceed without it, release the hook by hand:

```bash
kubectl -n bex-capi annotate machine <machine> pre-drain.delete.hook.machine.cluster.x-k8s.io/bex-drain-guard-
```

Removing the Deployment does not remove the hooks already on the Machines. To retire drain-guard, strip the hook from every Machine:

```bash
kubectl -n bex-capi annotate machines --all pre-drain.delete.hook.machine.cluster.x-k8s.io/bex-drain-guard-
```

## Control-plane rolls: the API-server hand-off

Once production runs it (`--control-plane-selector=cluster.x-k8s.io/control-plane` on the Deployment and `../apiserver-handoff` in `config/prod`, added after a pin carries both binaries; w9/m1192/t005), drain-guard also holds a CAPI **pre-terminate** hook on every control-plane Machine: `pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff: bex-drain-guard`. KCP removes a leaving Machine's etcd member only after every other pre-terminate hook is gone, so drain-guard first has that node's API server stopped and its clients moved to the others (w9/m1192, [ADR004](../ADR004-app-deployment.md#control-plane-rolls-stop-the-leaving-api-server-first-w9m1192)). Without it, the worker kubelets connected to the leaving API server stop renewing their leases once its etcd member goes, and their nodes go `Unknown`.

During a roll, for each replaced control-plane Machine:

- once its drain is done, the node gains `drain-guard.bex.co/stop-apiserver: <time asked>`;
- `kube-system/bex-apiserver-handoff` on that node moves `/etc/kubernetes/manifests/kube-apiserver.yaml` to `.kube-apiserver.yaml.stopped-by-bex` and logs `stopped the kube-apiserver`;
- the node's address leaves `kubectl get endpointslice -n default -l kubernetes.io/service-name=kubernetes`;
- 10 s later drain-guard logs `releasing the pre-terminate hook: the API server has stopped and its clients have moved`, and KCP removes the etcd member.

```bash
kubectl -n bex-system logs deploy/bex-drain-guard --since=1h | grep -E 'API server|pre-terminate'
kubectl -n kube-system logs ds/bex-apiserver-handoff --all-containers --prefix --since=1h
```

The hold releases at once when the Machine has no node or its node is gone or not Ready, and at the latest 2 minutes after the request (`--handoff-max-hold`). The agent acts only on a cordoned node carrying the request. If drain-guard is down, release the hook by hand so KCP can go on:

```bash
kubectl -n bex-capi annotate machine <machine> pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff-
```

To check the hand-off before a production roll, run `scripts/control-plane-roll-drill.sh up`, then `run --handoff` (and `run` for the behavior without it) on the CAPD mock, and `down`.

## What the identity can do

`system:serviceaccount:bex-system:bex-drain-guard` holds the following grants, defined in `lego/operator/config/drain-guard/`:

- a Role in `bex-capi`: Machines get/list/watch/patch, and no Secrets;
- a ClusterRole: nodes get/list/watch/patch, pods list, deployments get/patch;
- a Role in `default`: endpointslices list, to see a leaving API server leave the `kubernetes` Service.

The fail-closed policy `bex-drain-guard-writes` (`deploy/gitops/base/drain-guard-admission.yaml`) narrows every write to four changes:

- its own hook annotations on a Machine (the pre-drain hook and the control-plane hand-off hook);
- `spec.unschedulable: true` on a Node;
- `drain-guard.bex.co/stop-apiserver`, set once to a UTC time, on a cordoned control-plane Node;
- the evacuation annotation on a Deployment's pod template.

Check it with:

```bash
kubectl auth can-i get secret/bex-kubeconfig -n bex-capi --as=system:serviceaccount:bex-system:bex-drain-guard   # no
kubectl label node <n> x=y --as=system:serviceaccount:bex-system:bex-drain-guard --dry-run=server                # denied
kubectl cordon <n> --as=system:serviceaccount:bex-system:bex-drain-guard --dry-run=server                       # allowed
```
