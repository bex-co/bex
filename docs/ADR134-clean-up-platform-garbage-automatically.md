# ADR134 — bex cleans up its platform's garbage automatically

**Status:** Accepted, 2026-12-28 (w33/041, w33/045), on production.

**Related decisions:** [ADR130](ADR130-registry-storage-ownership-and-capacity.md) owns the registry: who deletes each image there, and what counts as nobody's. [ADR010](ADR010-observability.md#tenant-node-filesystem-headroom) owns the disk alerts. This record covers the servers' own disks.

## Context

Each deploy leaves the images of the release before it on every server that ran them. The kubelet deletes unused images, but by default only from 85% disk use, which is also where it starts to evict pods. All three platform nodes reached DiskPressure within 41 hours (2026-12-26 to 12-28). In one episode eight new Postgres and Key Value proxy pods failed on the full node, while the old ones kept serving. The control-plane nodes were due to follow around 2027-01-05.

The tenant nodes had been given an earlier threshold for the same cause on 2026-12-12 (w9/159). The other pools were left out, and nothing said so.

## Decisions

### D1 — Each kind of garbage has a cleaner

| What is left | What removes it | What warns first |
| --- | --- | --- |
| Images on tenant, platform and sandbox nodes | The kubelet, from 70% disk use down to 55% (D2) | `TenantNodeFilesystemSpaceLow` below 20% free, on tenant and platform nodes |
| Images on control-plane nodes | A deploy brings none (D3); else the kubelet from 85% | `NodeDiskPressure` only |
| Images in the registry | Their owner's path, or retention by plan (ADR130 D1) | The registry forecast and `SandboxRegistryUnownedBytes` (ADR130) |
| Finished Jobs the operator creates | `ttlSecondsAfterFinished` | — |
| Logs and metrics | 30 days' retention | `PersistentVolumeFillingUp` |
| Database backups | 7 days for the platform's, 30 for tenants' | — |
| Superseded node snapshots, old versions in GHCR | Nothing. They take no room on bex's servers. | — |

A change that leaves something new behind on each deploy, build or run adds its row. Only D2 is checked by a script; the rest of the table is for a reviewer to hold.

### D2 — Nodes clean up early, and a pool cannot be left out

- **The setting** is `image-gc-high-threshold: 70` and `image-gc-low-threshold: 55` on every worker pool. On a 75 GiB platform disk one pass frees about 11 GiB, four deploys' worth.
- **The check.** `scripts/clusterapi-validate.sh` reads every worker pool's template from the files, not from a list, and refuses one without it.
- **Running nodes** take a template's setting only when they are replaced, so the four were [changed in place](../infra/clusterapi/overlays/hetzner-caph/README.md#changing-a-kubelet-flag-in-place).
- **What the warning costs.** The disk exporter now runs on the platform nodes, beside the databases and OpenBao, and mounts their root filesystem read-only. A test had forbidden that pool. It is accepted because the exporter runs as user 65534 with no capabilities and no host network. On a platform node that user can read neither the pods' volumes, nor containerd's store, nor the kubelet's kubeconfig (tried 2026-12-29). The same test still refuses the sandbox and control-plane nodes. The control plane holds etcd and the cluster's keys, so an early warning is not worth it there.

### D3 — An image that did not change is not shipped again

Every deploy put a new 478 MiB `bex-operator` image on each control-plane node for one small program, `/apiserver-handoff`, which was byte-identical in all 13 production images from 2026-12-22 to 2026-12-28. It now takes its own pin, `apiserver-handoff=` in `deploy/gitops/base/bex.yaml`, which `scripts/ops/operator-pins.sh` moves only when the program changes, as for the SNI proxies (w6/m470) and the static server (w37/m1136).

The early threshold waits for a change that replaces the control-plane machines anyway, because editing their template replaces all three (w33/045). Until then their safety rests on this pin: if the program starts to change with every release, they fill again in about 30 deploys.
