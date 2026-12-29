# Runbook: drain-guard (node rolls hand single-instance services over)

**What it is:** `bex-system/bex-drain-guard` holds a CAPI pre-drain hook on every guarded serving-pool Machine (`bex-tenant-0`, `bex-tenant-xl`, `bex-tenant-xxl`). When a Machine is deleted, it cordons the node, rolls each App whose only Ready pods are there onto another node, waits for any active cron run pods on the node to finish, and then releases the hook so CAPI drains. It does the same Deployment hand-over, without a hook, when Cluster Autoscaler marks a guarded node for removal (see below; CA already skips active cron runs via `safe-to-evict: "false"`). Design: [ADR004 § Node rolls](../ADR004-app-deployment.md#node-rolls-hand-single-instance-services-over-before-the-drain-w1m186). Board: `w1/m186`, `w1/m187`, `w35/004`, `w9-routine/m1194`.

## What you will see during a roll

- The deleting Machine reports that it is waiting for a pre-drain hook (`kubectl -n bex-capi get machine <m> -o yaml`, `Deleting` condition). The hook is `pre-drain.delete.hook.machine.cluster.x-k8s.io/bex-drain-guard: bex-drain-guard`.
- The node is cordoned before CAPI drains it.
- While a Machine of the pool is being deleted, every node the roll has still to replace carries `drain-guard.bex.co/leaving:NoSchedule`, so nothing moves onto a node that drains next (w9-routine/m1194). It comes off when the Machine is gone. If a pod fits on no new node for 10 s, it comes off early for that drain and the log says `no surviving node has room`.
- Each disk service on the node gains `drain-guard.bex.co/moving-from: <node>/<time>` on its Deployment. The operator answers with a `dskpul-<app>` Job that pulls the service's images onto another node, and drain-guard waits for that pull, 90 s at most. The service then goes down once, for its volume's move and its start.
- Each handed-over App's Deployment gains `drain-guard.bex.co/evacuated-from: <node>` on its pod template. The annotation stays there, like `kubectl rollout restart`'s, and is harmless.
- The App reconciler records the handover on `App.status.platformRedeploy` (`Started` → `Ended`), and bex-api records one `zero_downtime_redeploy_started` (`trigger: node_replacement` for a Machine roll, `node_consolidation` for a CA scale-down) and one `zero_downtime_redeploy_ended` on the service's Events feed, REST/GraphQL/MCP and subscribed webhooks (`w4/m504`). Disk-attached (`Recreate`) services record neither.
- drain-guard logs in this order: `marked a node of the outgoing MachineSet`, `cordoned the node`, `starting a replacement off the node`, `asked for a disk service's images on the node it will move to`, then `releasing the pre-drain hook: <reason>`.
- Each hold and release is also an Event on the Machine: `DrainHeld`, then `DrainReleased` with the reason, how long the hold was, and how many disk services and datastore pods it leaves the drain to take down.

```bash
kubectl -n bex-system logs deploy/bex-drain-guard --since=1h      # Loki keeps it: {type="platform", service="drain-guard"}
kubectl -n bex-capi get events.events.k8s.io --field-selector regarding.kind=Machine | grep Drain
```

Prometheus scrapes `bex_drain_guard_holds_total`, `_releases_total{reason}`, `_hold_duration_seconds`, `_left_to_drain_total{kind}` and `_steering_relaxed_total`, and from the operator `bex_disk_prepulls_total{result="ahead"}`, one for each disk service whose images were pulled ahead of its move (all on the platform-availability dashboard's drain-guard panel).

**`BexDrainGuardHoldTimedOut`** fires when a release's reason is `timeout`: the hold reached its bound, and the drain took down whatever had not moved. The log before the release names the Deployments or cron runs it waited for. Fix that service's rollout before the roll reaches the next node.

To check a roll before production, run `scripts/tenant-roll-drill.sh up`, `run` and `down` on the CAPD mock. It rolls three tenant nodes under a request loop and exits 1 unless each service was disrupted at most once.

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
- the only Apps there are disk-attached (`Recreate`), their images are pulled elsewhere (or 15 s passed without a pull starting, 90 s without it ending, or it failed), and no cron run is active.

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

With `--control-plane-selector=cluster.x-k8s.io/control-plane` on its Deployment and `../apiserver-handoff` in `config/prod` (first used on production on 2026-12-22, for one Machine: w9-routine/m1192/t005), drain-guard also holds a CAPI **pre-terminate** hook on every control-plane Machine: `pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff: bex-drain-guard`. KCP removes a leaving Machine's etcd member only after every other pre-terminate hook is gone, so drain-guard first has that node's API server stopped and its clients moved to the others (w9-routine/m1192, [ADR004](../ADR004-app-deployment.md#control-plane-rolls-stop-the-leaving-api-server-first-w9-routinem1192)). Without it, the worker kubelets connected to the leaving API server stop renewing their leases once its etcd member goes, and their nodes go `Unknown`.

During a roll, for each replaced control-plane Machine:

- once its drain is done, the node gains `drain-guard.bex.co/stop-apiserver: <time asked>`;
- `kube-system/bex-apiserver-handoff` on that node moves `/etc/kubernetes/manifests/kube-apiserver.yaml` to `.kube-apiserver.yaml.stopped-by-bex` and logs `stopped the kube-apiserver`;
- the node's address leaves `kubectl get endpointslice -n default -l kubernetes.io/service-name=kubernetes`;
- 10 s later drain-guard logs `releasing the pre-terminate hook: the API server has stopped and its clients have moved`, and KCP removes the etcd member.

```bash
kubectl -n bex-system logs deploy/bex-drain-guard --since=1h | grep -E 'API server|pre-terminate'
kubectl -n kube-system logs ds/bex-apiserver-handoff --all-containers --prefix --since=1h
```

The hold releases at once when the Machine has no node or its node is gone or not Ready, and at the latest 2 minutes after the request (`--handoff-max-hold`). If the request itself keeps failing, it releases 2 minutes after drain-guard first saw the Machine waiting for its pre-terminate hooks, and logs `releasing the pre-terminate hook: the API server could not be asked to stop within the bound: <error>`. The agent acts only on a cordoned node carrying the request. If drain-guard is down, release the hook by hand so KCP can go on:

```bash
kubectl -n bex-capi annotate machine <machine> pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff-
```

### Putting a stopped API server back

The agent only moves the manifest aside, and drain-guard never withdraws a request, because the node is on its way out. When such a node stays after all, put its API server back by hand. A Machine that is still being deleted is asked again, so let that one go.

**Another API server answers.** Withdraw the request first, then put the file back:

```bash
kubectl annotate node <node> drain-guard.bex.co/stop-apiserver-
kubectl uncordon <node>
# on the node, as root
cd /etc/kubernetes/manifests && mv .kube-apiserver.yaml.stopped-by-bex kube-apiserver.yaml
```

**No API server answers.** The request cannot be withdrawn yet, and the agent moves `kube-apiserver.yaml` aside again within 2 s of an API server answering. Start one under another file name, which the agent leaves alone:

1. On one control-plane node, as root: `cd /etc/kubernetes/manifests && mv .kube-apiserver.yaml.stopped-by-bex kube-apiserver-recovery.yaml`. The API server answers in about 40 s.
2. Withdraw every request, and uncordon the nodes that stay:

   ```bash
   kubectl annotate nodes -l node-role.kubernetes.io/control-plane drain-guard.bex.co/stop-apiserver-
   kubectl uncordon <node>
   ```

3. On each other control-plane node, put the file back under its own name, as above.
4. Once those answer, rename the first node's file: `mv kube-apiserver-recovery.yaml kube-apiserver.yaml`. This restarts its API server, about 40 s. Do not skip it: the agent and kubeadm know the manifest only by that name.

To check the hand-off before a production roll, run `scripts/control-plane-roll-drill.sh up`, then `run --handoff` (and `run` for the behavior without it) on the CAPD mock, and `down`.

## What the identity can do

`system:serviceaccount:bex-system:bex-drain-guard` holds the following grants, defined in `lego/operator/config/drain-guard/`:

- a Role in `bex-capi`: Machines get/list/watch/patch, Events create/patch, and no Secrets;
- a ClusterRole: nodes get/list/watch/patch, pods list, deployments get/patch;
- a Role in `default`: endpointslices list, to see a leaving API server leave the `kubernetes` Service.

The fail-closed policy `bex-drain-guard-writes` (`deploy/gitops/base/drain-guard-admission.yaml`) narrows every write to six changes:

- its own hook annotations on a Machine (the pre-drain hook and the control-plane hand-off hook);
- `spec.unschedulable: true` on a Node outside the control plane (Cluster API's own drain cordons a control-plane node it removes);
- `drain-guard.bex.co/leaving:NoSchedule` on a Node that Cluster API's `outdated-revision` taint already marks, and its removal;
- `drain-guard.bex.co/stop-apiserver`, set once to a UTC time, on a cordoned control-plane Node;
- the evacuation annotation on an App Deployment's pod template;
- `drain-guard.bex.co/moving-from` on an App's Deployment.

Check it with:

```bash
kubectl auth can-i get secret/bex-kubeconfig -n bex-capi --as=system:serviceaccount:bex-system:bex-drain-guard   # no
kubectl label node <n> x=y --as=system:serviceaccount:bex-system:bex-drain-guard --dry-run=server                # denied
kubectl cordon <worker> --as=system:serviceaccount:bex-system:bex-drain-guard --dry-run=server                  # allowed
kubectl cordon <control-plane> --as=system:serviceaccount:bex-system:bex-drain-guard --dry-run=server           # denied
```
