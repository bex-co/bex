# ADR134 — bex cleans up its platform's garbage automatically

**Status:** Accepted, 2026-12-28 (w33/041, w33/045). The user asked for every node to be changed and every source to be fixed. D1, D2 and D4 are on production or ship with this record. D3 ships in two steps (below).

**Related decisions:** [ADR130](ADR130-registry-storage-ownership-and-capacity.md) owns the registry: which path deletes each repository, and the volume's forecast. [ADR060](ADR060-build-worker-reliability-and-performance.md) D4 owns build retention. [ADR010](ADR010-observability.md#tenant-node-filesystem-headroom) owns the disk alerts. This record covers what the platform leaves behind by running and deploying itself, and the rule every new source follows.

## Context

Each deploy leaves the images of the release before it on every server that ran them. Nothing in bex deletes them: the kubelet does, once the disk is 85% full. It also starts evicting pods at 15% free, the same point. A node therefore filled until it stopped taking new pods for about five minutes, cleaned itself, and filled again.

What production showed, 2026-12-26 to 2026-12-28:

- All three platform nodes reached DiskPressure within 41 hours, each a few minutes after a deploy. In one episode eight new Postgres and Key Value proxy pods failed on the full node. The old ones kept serving.
- A deploy adds about 2.7 GiB to a platform node (w33/041). One node held 28 `bex-operator` images.
- The tenant nodes had been given an earlier threshold on 2026-12-12 for the same cause (w9/159). The platform, sandbox and control-plane pools were left out, and no check said so.
- No alert covered the platform nodes' disks before DiskPressure itself.
- The control-plane nodes were due to fill between 2027-01-05 and 2027-01-08 (w33/045).
- The registry sweep reported about 70 GiB of images as nobody's. They were not: each was waiting out the day between its retirement and its deletion.

## Decisions

### D1 — Everything the platform leaves behind has an automatic cleaner, and a warning before it does harm

| What is left | Where | What removes it | What warns first |
| --- | --- | --- | --- |
| Images of earlier releases and builds | Tenant, platform and sandbox nodes | The kubelet, from 70% disk use down to 55% (D2) | `TenantNodeFilesystemSpaceLow` below 20% free, on tenant and platform nodes |
| Images of earlier releases | Control-plane nodes | Nothing new arrives (D3); the kubelet at its default 85% | `NodeDiskPressure` only |
| App builds and build caches | The registry | Retention by plan, and the App's teardown (ADR060 D4, ADR130 D1) | The registry forecast (ADR130 D4) |
| Sandbox, snapshot and environment images | The registry | Each owner's path (ADR130 D1) | `SandboxRegistryUnownedBytes` (D4) |
| Finished Jobs | The cluster | `ttlSecondsAfterFinished` on the Jobs the operator creates | — |
| Logs and metrics | Loki, Prometheus | 30 days each; Prometheus also at 30 GB | `PersistentVolumeFillingUp` |
| Database backups | Object storage | 7 days for the platform's, 30 for tenants' | — |
| Superseded node snapshots | Hetzner | Nothing: `snapshot.yml` relabels them and keeps them for a rollback | — |

A change that makes the platform leave something new behind on each deploy, build or run adds its row, with what removes it, before it ships. "Someone will clean it up" is not a row.

### D2 — Nodes clean up early, and a pool cannot be left out

- **The setting.** `image-gc-high-threshold: 70` and `image-gc-low-threshold: 55` on the tenant, platform and sandbox pools. On a 75 GiB platform disk one pass frees about 11 GiB, four deploys' worth, and starts about 11 GiB before eviction does. It removes only images no container uses. A removed image is pulled again if it is needed.
- **The check.** `scripts/clusterapi-validate.sh` reads every worker pool's template from the files and refuses one without the setting. A new pool is therefore covered from its first commit, not from the day someone adds it to a list.
- **Running nodes.** A template reaches only new machines, so on 2026-12-28 the three platform nodes and the sandbox node were changed in place, one at a time. Each kubelet was healthy again within 5 seconds. No container restarted, no pod on the platform nodes left Ready, no database changed its primary, and OpenBao stayed 3/3. The procedure is in the [overlay README](../infra/clusterapi/overlays/hetzner-caph/README.md#changing-a-kubelet-flag-in-place).

### D3 — An image that did not change is not shipped again

The best cleanup is of what never arrives. The control-plane nodes pulled a new 478 MiB `bex-operator` image on every deploy for one small program, `/apiserver-handoff`. That program was byte-identical in all 13 production images from 2026-12-22 to 2026-12-28.

- **It takes its own pin**, `apiserver-handoff=` in `deploy/gitops/base/bex.yaml`, as the SNI proxies (w6/m470) and the static server (w37/m1136) do. `scripts/ops/operator-pins.sh` moves the pin only when the program changes. A deploy then adds no image to a control-plane node.
- **Two steps, so no pod is asked to pull a name nothing rewrites.** The pin ships first. Once Argo CD has synced it, the DaemonSet's image changes from `controller:latest` to `apiserver-handoff:latest`.
- **Why not the early threshold there as well.** An edit to the `KubeadmControlPlane` replaces all three control-plane machines. It waits for a change that replaces them anyway (w33/045).

The other workloads keep the shared pin. They change with most releases, and D2 clears what they leave.

### D4 — A cleaner's report counts only what nobody will clean

An alert about garbage is useful only if each thing it names needs someone. The sweep counted a repository environment's build image as unowned from the moment it was retired, though its purge deletes it a day later. A re-based image also carries its base image's creation time, so the sweep's own 24-hour grace did not cover it.

`SandboxRegistryOwners` now counts a retired image as its purge's until the registry has let it go. After five tries that did not delete it, the image is nobody's and the sweep reports it. A purge that stops working is therefore still seen.

## Not decided here

- **The sweep's delete mode** stays off. ADR130 D2 asks for a clean week of reports first, and a false positive restarts the week. D4 is that false positive, so the week starts when its fix is on production ([w9-routine/m1171/t001](../.pm/w9-routine/blocked/m1171/t001.md)).
- **Superseded node snapshots.** A bake is rare and by hand, so they stay a person's to delete.
- **Old versions in GHCR.** Nothing deletes them. They take no room on bex's servers, and a held pin (D3) can name an old one, so a cleanup there must first read the pins.
- **An age limit on images** (`imageMaximumGCAge`). The thresholds are enough while deploys are what fills a disk.

## Consequences

- No one has to clear a disk by hand, and a node that fills for another reason warns at 20% free.
- A platform node re-pulls an image it dropped, for example on a rollback to an older release. That costs seconds, not availability: a pod that is running keeps its image.
- The control plane's safety rests on D3 until its machines are next replaced. If `/apiserver-handoff` starts to change with every release, the nodes fill again at the old rate, in about 30 deploys.
