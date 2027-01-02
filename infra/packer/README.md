# bex node image (baked Hetzner snapshot)

`bex-worker.pkr.hcl` bakes a Hetzner Cloud snapshot that carries **runc, containerd, and kubelet/kubeadm/kubectl** preinstalled at pinned versions. Autoscaled workers join without downloading privileged runtimes on the scale-up hot path, and replacement control-plane nodes consume the same reviewed bytes instead of executing artifacts selected from live aliases or co-fetched checksums.

- **~150 MB** of runc + containerd + kubelet downloads → baked in.
- **~200 MB** of `kubeadm config images pull` (control-plane images a worker never runs) → dropped entirely (w1/m36 t002).
- apt list trimmed to the packages provisioning actually uses (w1/m36 t003).

What stays in cloud-init (the `KubeadmConfigTemplate`/`KubeadmControlPlane` `files:` + `preKubeadmCommands` in [`../clusterapi/overlays/hetzner-caph/cluster.yaml`](../clusterapi/overlays/hetzner-caph/cluster.yaml)): containerd's service unit + `config.toml`, the tenant-only zot `certs.d`, sysctls/modules, and `systemctl enable kubelet`. The image is **just binaries + packages**, so one versioned snapshot serves control-plane, tenant, and platform nodes while pool-specific runtime configuration remains in CAPI.

## Patched kubelet (w4/m200)

The bake replaces the pkgs.k8s.io `kubelet` binary with the same release built with two patches:

- [`kubelet-cri-records.patch`](log-record-framing/kubelet-cri-records.patch). The stock reader joined a long stdout record to any stderr line written between its CRI partial chunks, which corrupted `kubectl logs` and bex's Live tail. The patched reader writes each stream's record whole, stamped with its first chunk.
- [`kubelet-probe-first-answer.patch`](log-record-framing/kubelet-probe-first-answer.patch) (w8-routine/m1010). The stock HTTP probe follows a redirect and judges the page behind it, and nothing in a pod's spec stops it. A probe that sends Render's `User-Agent`, `Render/1.0`, is now decided by its first answer's status, whatever the body does. Every other probe is upstream's.

**The second patch and `BEX_KUBELET_HEALTH_CHECK` go in this order.** With that operator setting on, the kubelet checks a service's Health Check Path itself ([ADR004](../../docs/ADR004-app-deployment.md#a-running-service-is-asked-by-the-kubelet-w8-routinem1010-2027-01-01)). Turn it on in `lego/operator/config/prod` only once every node that runs services has this kubelet. Before nodes go back to one without the patch, turn the setting off and have each service that took it deployed or restarted.

- **Build:** [`log-record-framing/Dockerfile`](log-record-framing/Dockerfile) pins the upstream commit and runs the patches' tests. It is reproducible: two clean builds give identical bytes.
- **Publish:** `.github/workflows/kubelet-artifact.yml` publishes the binary as the `bex-kubelet/v<version>-cri-records.N` release asset. It refuses any bytes other than the `kubelet_amd64_sha256` pin in `bex-worker.pkr.hcl`.
- **Version:** `kubelet --version` still reports the release (for example `v1.35.12`), so bootstrap's version pin holds. `--version=raw` shows `GitTreeState:"dirty"`, and the snapshot's `bex.co/kubelet` label carries the binary's sha256 prefix.
- **Kubernetes bump:** rebuild and re-pin the patches with it. `scripts/clusterapi-validate.sh` fails if a patch, the version or the pinned install step drifts.
- **Rollback:** re-label the previous snapshot (see below), or bake again at the earlier pin when none is left, as after the 2026-12-18 rebuild.

## Kernel

The base Hetzner image is pinned by immutable id, so node kernels move only when the bake runs `apt-get full-upgrade`. Without it, nodes kept the base's `6.8.0-117` while noble-security shipped `147`. `kernel_version` is the expected newest kernel after that upgrade. The bake fails when apt installs any other newest kernel, so every kernel change is a reviewed bump plus a bake and roll. The pin also goes into the snapshot name and the `bex.co/kernel` label.

CVE-2026-98432 (IPv4 TCP use-after-free) is fixed in noble `6.8.0-149`, which reached noble-security by 2026-11-11 (Ubuntu: "Fixed in 6.8.0-149.149"); every node has run a fixed kernel since 2026-11-16 (w1/144). The Kubernetes 1.35 bake (w5/m988) moves the pin to `6.8.0-155`, the newest in noble-security on 2026-12-10, because the bake's full upgrade installs it; all 20 nodes ran it on 2026-12-28. The platform's Go services still build with `godebug multipathtcp=0` (in `lego/go.work` plus the operator and backend `go.mod`), so they open no MPTCP listener, the kind the claimed exploit chain needs. It went in until every node ran a fixed kernel; it stays because nothing in the platform needs MPTCP, and dropping it is optional.

## How CAPH picks the image

CAPH resolves `HCloudMachineTemplate.spec.template.spec.imageName` against a snapshot **label** `caph-image-name`, not the description, and requires that selector to match exactly one image. The reviewed `infra/packer/release.conf` selects a versioned label such as `bex-worker-k8s-1-34`; `snapshot.yml` immediately retires that label from every older match. `cluster.yaml` uses that exact selector for control-plane and worker templates. Snapshot descriptions include the Kubernetes/containerd/runc tuple, and corresponding labels make the artifact auditable while retired snapshots remain available for an explicit rollback.

## Baking (CI, not a laptop)

Run the **`snapshot (bake worker image)`** workflow ([`.github/workflows/snapshot.yml`](../../.github/workflows/snapshot.yml)) via _Run workflow_ (workflow_dispatch). It installs Packer and runs `packer build` with the `HCLOUD_TOKEN` secret. Baking spins up a throwaway `cpx22` (the older Intel `cx` line is create-blocked in fsn1; the x86 snapshot still runs on prod's `cx33`) and creates a billed snapshot, so it is manual-only.

Local dry check (no build, no token needed for `validate` beyond the plugin):

```sh
cd infra/packer
packer init .
packer validate .
```

## ⚠️ Ordering — bake before you roll

The overlay's `HCloudMachineTemplate`s point at the versioned `IMAGE_NAME` in `release.conf`, and their bootstrap commands **assume** those baked binaries. Applying the overlay before that snapshot exists leaves CAPH unable to resolve the image and new machines never provision. Sequence every roll (initial and each version bump):

1. **Bake** — run `snapshot.yml`. Confirm exactly one snapshot exists for the reviewed selector, for example: `hcloud image list --type snapshot --selector caph-image-name=bex-worker-k8s-1-34`.
2. **Verify one node** — scale a worker pool by one and watch a single machine provision from the snapshot, then join `Ready`:
   ```sh
   kubectl scale machinedeployment bex-tenant-0 --replicas=2   # or bump the autoscaler min briefly
   kubectl get machines -w
   ```
   On the new node's provision log (`hcloud server ... ` cloud-init output, or `journalctl -u cloud-final`) confirm **no** `wget github.com/...runc|containerd`, **no** `pkgs.k8s.io` kubelet install, and **no** `kubeadm config images pull`. Then confirm a tenant App schedules and pulls from Zot first-try (the w1/m26 property this roll depends on).
3. **Roll workers, then control plane** — merge/apply the overlay. MachineDeployments roll workers using their versioned templates. After those prove the snapshot, KCP rolls one stacked-etcd member at a time onto its new immutable template; watch quorum and `kubectl get machines,nodes -w` throughout.
   - A snapshot with a newer runc takes `RUNC` in the control plane's bootstrap with it, in the commit that points the templates at it ([below](#bumping-the-kubernetes--containerd--runc-version)).
   - A kernel-only rebake keeps the same `imageName`. New machines use the new snapshot straight away. Bump `rolloutAfter` on every `MachineDeployment` and the `KubeadmControlPlane` to replace existing ones; the sandbox pool is applied out of band, so patch it live as well.
   - **The platform roll stalls on OpenBao.** Each rescheduled member starts sealed, and its PDB blocks the next drain until that member is unsealed. Follow [ADR015 § Node drain and rolling-maintenance unseal](../../docs/ADR015-openbao-backup-restore.md#node-drain-and-rolling-maintenance-unseal) after every platform node (`scripts/ops/bao-init.sh`).
4. **Measure** — record machine-created → node-`Ready` before/after in [`.pm/w1/m36/README.md`](../../.pm/w1/done/m36/README.md) (Measurements).
5. **Clean up the rotated-away templates** once the roll has settled and the old machines are gone:
   ```sh
   kubectl delete hcloudmachinetemplate bex-tenant-0 bex-platform -n default
   ```

## Why the template names are rotated

`HCloudMachineTemplate.Spec` is **immutable** (CAPH v1.1.7's webhook rejects any `Spec` update). Changing `imageName` therefore needs a **new** template name that the `MachineDeployment` `infrastructureRef` repoints to — and that repoint is exactly what rolls the pool. Hence `bex-tenant-0` → `bex-tenant-0-baked` and `bex-platform` → `bex-platform-baked`. The next image bump rotates again (`-baked` → `-baked2`, …).

## Bumping the Kubernetes / containerd / runc version

1. Bump `kubernetes_version` / `containerd_version` / `runc_version` and their `*_amd64_sha256` defaults in `bex-worker.pkr.hcl` (and pass `kubernetes_version` to the workflow). runc signs its sums: check `runc.sha256sum` with `gpg` against the `runc.keyring` of the release the nodes already run, and take the sum from there.
2. Bump the matching pins in `cluster.yaml`: `version:` on `KubeadmControlPlane` + `MachineDeployment`s, the local baked-version assertions in control-plane bootstrap, its immutable template name, and the kubeadm-matched etcd image (`cluster.yaml` flags this).
   - **runc waits for the roll.** `RUNC` there is the version a new control-plane node checks its snapshot for. An edit to it reaches production with the push and replaces every control-plane node, before the bake with the old snapshot again. So a newer runc goes into `bex-worker.pkr.hcl` alone. `RUNC`, and its copy in `scripts/gitops-checks/m59-execution-placement-production-user.sh`, follow in the commit that points the templates at the new snapshot. `scripts/clusterapi-validate.sh` allows that order and no other.
3. Bake → verify → rotate the worker and control-plane `HCloudMachineTemplate` names → roll (above).
4. Once the nodes that run services are on Kubernetes 1.38 or later, unblock [w8-routine/644](../../.pm/w8-routine/blocked/644.md): from that version on, the kubelet lets a later delete shorten a pod's grace.

`scripts/clusterapi-validate.sh` guards the shape **and the pins**: it fails CI if an active template leaves the reviewed versioned snapshot, bootstrap reintroduces privileged runtime downloads, or the Packer pins diverge from `cluster.yaml` in any other way than a newer runc that waits for its snapshot.
