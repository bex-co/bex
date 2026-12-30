# Runbook: node fence (a node that fails outright)

**What it is:** `bex-capi/bex-node-fence` watches every node of the serving, build and platform pools. When one is unreachable (Ready `Unknown` under the node lifecycle controller's `node.kubernetes.io/unreachable` taint) and its kubelet has not renewed its Lease in `kube-node-lease` for 30 s, it powers the server off through the Hetzner Cloud API, waits for Hetzner to report the server `off`, and only then taints the node `node.kubernetes.io/out-of-service=nodeshutdown:NoExecute`. Kubernetes then deletes the node's pods and detaches its volumes at once, so Key Value, Postgres, Zot and disk-backed services start on another node within a few minutes instead of waiting for CAPI to delete the Machine. It lifts the taint when the node is Ready again. It also labels each Machine `bex.co/node-joined=true` once its node has been Ready, which moves the Machine from its pool's `*-joining-ready-10m` MachineHealthCheck to the `*-joined-ready-2m` one. And it labels the server behind each `bex-platform` Machine `bex.co/edge=true`, the label the edge load balancer selects its targets by ([The edge label](#the-edge-label)). Design: [ADR004 § A node that fails outright](../ADR004-app-deployment.md#a-node-that-fails-outright-w10m779). Security review: [ADR127](../ADR127-security-review-node-fence.md). Board: `w10/m779`.

## The one rule

**Never taint a node out of service whose server may still be running.** The taint detaches its volumes and lets another node mount them. A server that is still running keeps writing to them, and two writers corrupt the disk. The fence checks that the server is off before it taints, every time. Do the same by hand:

```bash
hcloud server describe <server-id> -o format='{{.Status}}'   # must print: off
```

## What you will see when a node fails

- The node goes `NotReady` about 50 s after the server stopped answering.
- 30 s later the fence logs `powering off the unreachable node's server`, then `the server is off; marked the node out of service so its pods and volumes move`.
- The node carries the taint and `node-fence.bex.co/fenced-at: <time>`.
- Its pods are deleted (their `DisruptionTarget` reason is `DeletionByTaintManager` or `DeletionByPodGC`), and the services' `server_hardware_failure` events are recorded as before.
- About 2 minutes after the node went unreachable, the `*-joined-ready-2m` MachineHealthCheck asks CAPH to reboot it. If the server comes back, the node turns Ready and the fence lifts its taint (`the node is Ready again; lifted the fence`). If not, CAPI replaces the Machine.

```bash
kubectl -n bex-capi logs deploy/bex-node-fence --since=1h
kubectl get nodes -o custom-columns=NAME:.metadata.name,FENCED:.metadata.annotations.node-fence\\.bex\\.co/fenced-at,TAINTS:.spec.taints[*].key
kubectl -n bex-capi get machines -L nodepool,bex.co/node-joined
```

## When it does not act

- **`BexNodeFenceAwaitingPowerOff`.** Hetzner has not confirmed the power-off for 2 minutes. The log names the node and the API error. Check the token (`bex-capi/hetzner`, key `hcloud`) and Hetzner's status page. Once `hcloud server describe` says `off`, the fence taints on its next pass. Never taint by hand while it says anything else.
- **`BexNodeFenceProviderUnreachable`.** The fence checks its token every 10 minutes (`GET /servers`), and Hetzner has refused it, or been unreachable, for 20. Until it works, a failed node is never fenced. Check `bex-capi/hetzner` (key `hcloud`): CAPH uses the same token, so a revoked one breaks CAPH as well. If the log shows a dial or DNS error instead of an HTTP status, check the egress policy below.
- **`BexNodeFenceRefusing`, `too_many_unreachable`.** More than two covered nodes, or more than half of them, are Ready `Unknown` at once. That is likelier the control plane or the network losing the nodes than the nodes failing, and powering them all off would turn a network fault into an outage. Fix the control plane or network first. If the nodes really are gone, power each server off with `hcloud server poweroff`, confirm `off`, and the fence taints them (or taint by hand, after the same check).
- **`provider_id_mismatch`.** The node's `spec.providerID` is not its Machine's. The fence powers off only servers CAPI created for a covered pool, so a node object alone can never point it at a server. Investigate the node before anything else.
- **`unknown_provider`.** The node is not a Hetzner Cloud server.
- **`no_lease`.** The node has no Lease in `kube-node-lease`, so nothing proves its kubelet silent.

A kubelet that renews its Lease is alive, whatever the node's status says, so the fence starts its 30 s wait again at each renewal. Hetzner's API allows 3,600 requests an hour for the whole project, shared with CAPH, the CCM and the CSI driver, so the fence checks an unconfirmed power-off less and less often (every minute after two minutes) and waits out a 429.

The fence never covers the control plane (etcd quorum recovers on its own path) or `bex-sandbox`, whose sandboxes ride out a 300 s node stall on purpose.

## The edge label

The edge load balancer `bex-traefik` targets only the servers labelled `bex.co/edge=true` (`infra/terraform/main.tf`, from w37/m1150/t002 on). A tenant, build or sandbox server that joins or leaves then leaves its targets alone; before, each one reloaded the load balancer, which closed every older connection 300 s later. The fence writes the label on the server behind each Machine of `bex-platform` (`BEX_NODE_FENCE_EDGE_POOL`), the pool that runs the edge pods, as soon as CAPI names the Machine's server:

- The pool and the server are the Machine's (`nodepool` and `spec.providerID`), never the Node's. A kubelet may label its own Node `bex.co/pool=platform`, but nothing it writes makes its server a target.
- Hetzner's update replaces a server's whole label set, so the fence reads the labels and writes them all back with the one label added. It writes to no other server and removes no label.
- It reads a server once per Machine. It reads again only after a failure: a minute later, or once a 429's `RateLimit-Reset` has passed.

Each write logs `labelled the server an edge target`, and each failure `labelling the edge server` with Hetzner's error. `bex_node_fence_edge_unlabelled_servers` counts the servers whose last write failed, and **`BexNodeFenceEdgeLabelFailing`** pages after 10 minutes of it. Such a server gets no edge traffic, and a platform roll the fence cannot label leaves the edge with no target at all. Check the token as for `BexNodeFenceProviderUnreachable`. To label a server by hand, keeping its other labels:

```bash
hcloud server add-label <server-id> bex.co/edge=true
hcloud server list -l 'caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true'   # the bex-platform servers, and only those
```

## A Ready node that cannot pull images

A node can stay `Ready` while its containerd pulls nothing. On 2026-12-25 `bex-tenant-0-gk6gs-2rmhl` ran 12 hours this way (w41/030). Its containerd egress chain refused the VXLAN packet around each pull, which 91d0af6df2 fixed in the tenant templates. Every DaemonSet pod on it waited in `ErrImagePull`: the egress meter, `hcloud-csi-node`, the log shipper. A tenant instance placed there could not have started. Argo's syncs wait for those DaemonSets, so no deploy rolled either.

**On the tenant pools this now heals itself (w41/m15).** Once containerd runs with the image-pull proxy, `bex-image-proxy-activate.sh` has containerd's daemon pull `registry.k8s.io/pause:3.10.2` through it and writes the Node condition `BexImagePullReady`. Each tenant pool's joined MachineHealthCheck reboots a node `False` for five minutes and replaces it if it is still `False` 180 s later ([ADR125](../ADR125-stable-tenant-egress.md) D12). Read it:

```bash
kubectl get node <node> -o jsonpath='{.status.conditions[?(@.type=="BexImagePullReady")]}'   # status, reason, lastTransitionTime, containerd's error
ssh root@<node-ip> journalctl -u bex-image-proxy-activate.service                           # each try
kubectl -n bex-capi get mhc <pool>-joined-ready-2m -o jsonpath='{.status}'                   # expectedMachines, currentHealthy, remediationsAllowed
```

Nothing replaces the node, and the steps below apply, when:

- three or more nodes of one pool are `False` at once: `maxUnhealthy: 2` holds them, because a template bug or a proxy that answers `/readyz` but relays nothing would otherwise replace node after node. Fix the cause first.
- the node is on `bex-platform` or the control plane, which boot without the proxy, or the fence never stamped its Machine `bex.co/node-joined`.
- the node lost its pulls after the probe passed: the activator runs once per boot.
- the node was created before w41/m15 and carries no condition.

**`NodeCannotPullImages`** (critical) fires when two or more platform containers on one node have waited on a pull for 10 minutes, and another pod has pulled each of those images. Confirm it:

```bash
kubectl get pods -A -o wide --field-selector spec.nodeName=<node>   # ErrImagePull / ImagePullBackOff
kubectl -n <namespace> describe pod <pod>                            # containerd's error, e.g. proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout
ssh root@<node-ip> nft list table inet bex_containerd_egress         # tenant pools: a reject counter that keeps growing is the chain refusing containerd
```

Once confirmed, cordon it before anything else, tenant instances or not:

```bash
kubectl cordon <node>
```

The node is `Ready`, so the scheduler keeps choosing it, and a new instance it gets cannot start: its deploy fails. On 2026-12-25 one was left uncordoned because tenants ran on it, and about 3.5 hours later another service was placed there and failed. A cordon leaves running instances alone, and `kubectl uncordon <node>` takes it back.

Then list its pods. With only DaemonSet pods and `tenant-headroom` there, delete its Machine:

```bash
kubectl -n bex-capi delete machine <machine> --wait=false   # the Machine is named like its node
```

drain-guard releases its hook at once when no App runs on the node. If one does, it moves the App first ([drain-guard](drain-guard.md)). The MachineSet then creates a replacement from the pool's current `KubeadmConfigTemplate` (on 2026-12-25 it was `Ready` with every DaemonSet pod running about two minutes after the delete). When the template itself is the cause, a replacement comes up the same way: fix the template, and let `app-cluster.yml` apply it, before you replace the node.

## Changing containerd's egress table in place

**The user approved this for the tenant pools on 2026-12-30, and every tenant node's file equals its pool's template.** Ask again before another change to a running node. Replacing a tenant node restarts its customers' instances and changes their outbound address, which is the node's own until [ADR125](../ADR125-stable-tenant-egress.md) ships. Loading the table does neither. What the table does: [ADR022 § Image pulls from the node network](../ADR022-tenant-isolation.md#image-pulls-from-the-node-network-w5171).

One node at a time, as root on the node, and the next only once every check passed:

1. Check that `/etc/bex-containerd-egress.nft` is the text an earlier template wrote, and take the new text from the pool's live `KubeadmConfigTemplate`. Leave a build node alone while a build runs on it.
2. Keep the old file, and check both with `nft -c -f`. Then arm the way back: a `systemd-run --on-active=15min` unit that puts the old file back and loads it. A wrong table stops every new pull on a node that stays `Ready`.
3. Put the new file in place and load it with `nft -f`, which swaps the table in one transaction. Restart nothing: containerd's drop-in loads the same file at its next start.
4. Have containerd's daemon pull three images the node does not hold (`ctr --namespace <a throwaway one> images pull`; with `--local`, ctr pulls by itself, outside the chain): one from ghcr.io and one from another public registry, both through `127.0.0.1:30501`, and one from Zot through `127.0.0.1:30500`. A pull from a private address (`--plain-http 10.96.0.1:443/none/none:1`) must be refused and move a reject counter. Every Pod keeps its start time.
5. Only then stop the unit's timer, and remove what you put on the node.

## If the fence is down

Nothing is tainted and no Machine is stamped. A failed node's stateless services still move after 45 s. Its stateful ones wait for CAPI to replace the Machine, as before m779. A Machine created while the fence is down stays on the 10-minute joining check, which is the safe default. Restore it first:

```bash
kubectl -n bex-capi rollout status deploy/bex-node-fence
```

It is configured by environment variables, `BEX_NODE_FENCE_<FLAG>` for each flag of `/node-fence` (`BEX_NODE_FENCE_MACHINE_SELECTOR`, for example), never by arguments: Argo applies the manifest before the image it names is pinned.

To disarm it, scale it to zero. Labels already stamped stay, so those Machines keep the 2-minute check:

```bash
kubectl -n bex-capi scale deploy/bex-node-fence --replicas=0
```

## What the identity can do

`system:serviceaccount:bex-capi:bex-node-fence` holds, in `lego/operator/config/node-fence/`:

- a Role in `bex-capi`: Machines get/list/watch/patch, its own leader Lease, events;
- a Role in `kube-node-lease`: Leases get;
- a ClusterRole: nodes get/list/watch/patch;
- no Secrets. The kubelet mounts the `hcloud` key of `bex-capi/hetzner`, CAPH's own credential, at `/var/run/secrets/hcloud/token`.

With that token it asks Hetzner for four things only: power off a covered node's server, read a server's status and labels, write a `bex-platform` server's labels with `bex.co/edge=true` added, and list one server for the token check.

Its pods reach only `api.hetzner.cloud:443`, the API server, and cluster DNS for `api.hetzner.cloud` (CiliumNetworkPolicy `bex-capi/node-fence-egress`, `deploy/gitops/base/node-fence-egress.yaml`, [ADR127](../ADR127-security-review-node-fence.md) F8). Every other destination, and every other name, is dropped. To see what it drops, ask the Cilium agent on a fence pod's node:

```bash
node=$(kubectl -n bex-capi get pod -l app.bex.co/component=node-fence -o jsonpath='{.items[0].spec.nodeName}')
agent=$(kubectl -n kube-system get pod -l k8s-app=cilium --field-selector spec.nodeName="$node" -o name)
kubectl -n kube-system exec "$agent" -c cilium-agent -- hubble observe --from-label app.bex.co/component=node-fence --verdict DROPPED --last 50
```

If Hetzner's API ever moves host, change `BEX_NODE_FENCE_HCLOUD_ENDPOINT` and the policy's names together (`scripts/gitops-validate.sh` refuses them apart).

The fail-closed policy `bex-node-fence-writes` (`deploy/gitops/base/node-fence-admission.yaml`) narrows every write to:

- adding the out-of-service taint with its `fenced-at` mark to a node whose Ready is `Unknown` and that had neither, or removing both from a node whose Ready is `True` and that had both;
- adding `bex.co/node-joined=true` to a Machine;
- never a subresource such as status.

Check it with:

```bash
kubectl auth can-i get secret/hetzner -n bex-capi --as=system:serviceaccount:bex-capi:bex-node-fence      # no
kubectl cordon <n> --as=system:serviceaccount:bex-capi:bex-node-fence --dry-run=server                    # denied
kubectl taint node <ready-node> node.kubernetes.io/out-of-service=nodeshutdown:NoExecute \
  --as=system:serviceaccount:bex-capi:bex-node-fence --dry-run=server                                     # denied
```

## Drilling it locally

`scripts/node-loss-drill.sh` kills a worker of the local CAPD cluster and times each kind back. Run the fence from the host against it, covering only the drill's nodes:

```bash
cd lego/operator && go run ./cmd/node-fence --provider=docker --kubeconfig ../../infra/local/bex.kubeconfig \
  --capi-kubeconfig ../../infra/local/bex-mgmt.kubeconfig --machine-namespace default \
  --machine-selector '!cluster.x-k8s.io/control-plane' --node-selector bex.co/drill=node-loss \
  --metrics-bind-address 0 --health-probe-bind-address 0
```
