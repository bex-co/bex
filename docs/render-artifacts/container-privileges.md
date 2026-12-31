# Render vs bex container privilege profile

Every row comes from the same probe, [`fixtures/container-privilege-probe.py`](fixtures/container-privilege-probe.py), run as root in `docker.io/library/python:3.12-slim`. The probe reads `/proc/self/status`, the user-namespace maps and the network/fs sysctls, then tries each privileged operation directly. Redacted raw results are in `fixtures/container-privileges-*.json`.

- **Render, 2026-10-17:** free web service in Oregon, `srv-dba3nmjrjlhs738ponp0`, deleted afterwards.
- **bex production, 2026-10-19:** two free web services created through `api.bex.co` with the QA account, both deleted afterwards (REST GET 404) and the QA session revoked.
  - `strict-v1`: `srv-dbaqn8dvjvcc73a4gp7g` in workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`, not on the image-compatibility allowlist).
  - `image-v1`: `srv-dbaqn82d108c73fur01g` in workspace `bex` (`tea-d98210cbbpdc73dcrkvg`, allowlisted).

This is the t001 evidence for [w6/m149](../../.pm/w6/done/m149/README.md) (ADR089 D2).

## Profile

| Probe | Render | bex `strict-v1` | bex `image-v1` | Docker default (local reference) |
| --- | --- | --- | --- | --- |
| Capability bounding = effective set | `CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETUID, SYS_CHROOT` | none | `CHOWN, DAC_OVERRIDE, SETGID, SETUID` | 14: adds `FSETID, KILL, SETPCAP, NET_BIND_SERVICE, NET_RAW, MKNOD, AUDIT_WRITE, SETFCAP` |
| `NoNewPrivs` | `1` | `1` | `1` | `0` |
| Seccomp | `0` (**no filter**) | `2` (RuntimeDefault, 1 filter) | `2` (RuntimeDefault, 1 filter) | `2` |
| AppArmor | `cri-containerd.apparmor.d (enforce)` | same | same | `docker-default` |
| User namespace (`uid_map`) | none (its Docker builds differ, [below](#file-owners-a-build-or-a-service-can-set-w8-routinem1001-2026-12-31)) | none | none | none |
| `ip_unprivileged_port_start` | `0` | **`0`** | **`0`** | `0` |
| `ping_group_range` | `0 2147483647` | same | same | — |
| `fs.protected_regular` / `protected_fifos` | `2` / `1` | `2` / `1` | `2` / `1` | `0` / `0` |
| Kernel / runtime | `6.8.0-1041-gke` (GKE), containerd, runc (not gVisor) | `6.8.0-117-generic` (Ubuntu 24.04, Hetzner tenant pool), containerd | same | — |

## Operations

| Operation (as root unless stated) | Render | bex `strict-v1` | bex `image-v1` |
| --- | --- | --- | --- |
| `chown` a file to `101:101` (`CHOWN`) | ok | **EPERM** | ok |
| `chmod` that file after the `chown` (`FOWNER`) | ok | n/a (chown failed) | **EPERM** |
| read/write another user's 0600 file, non-sticky dir (`DAC_OVERRIDE`) | ok | n/a (setup chown failed) | ok |
| `setgroups`/`setgid`/`setuid` to 101 (`SETGID`/`SETUID`) | ok | **EPERM** | ok |
| `chroot` (`SYS_CHROOT`) | ok | **EPERM** | **EPERM** |
| signal a process that dropped to uid 101 (`KILL`) | EPERM | n/a (could not drop) | EPERM |
| `prctl(PR_CAPBSET_DROP)` (`SETPCAP`) | EPERM | EPERM | EPERM |
| `mknod` a char device (`MKNOD`) | EPERM | EPERM | EPERM |
| raw ICMP socket (`NET_RAW`) | EPERM | EPERM | EPERM |
| ICMP "ping" socket | ok | ok | ok |
| bind `:80` as root | ok | **ok** | ok |
| bind `:81` as uid 101 | ok | n/a (could not drop) | ok |
| `io_uring_setup` | **ok** | EPERM (seccomp) | EPERM (seccomp) |
| `unshare(CLONE_NEWUSER)` | **ok** | EPERM (seccomp) | EPERM (seccomp) |
| `unshare(CLONE_NEWNS)` (`SYS_ADMIN`) | EPERM | EPERM | EPERM |

In `/tmp`, root cannot `O_CREAT`-open another user's file on any of the three, because `fs.protected_regular=2` blocks it. That is not a capability difference.

## Findings

1. **Render's set is six capabilities, not Docker's default.** `image-v1` reaches parity once `FOWNER` and `SYS_CHROOT` are added.
   - The missing `FOWNER` matters in practice: an entrypoint that runs `chown` and then `chmod` works on Render and fails on bex `image-v1`. The first version of this probe crash-looped on bex for exactly that reason.
   - Render lacks `NET_BIND_SERVICE`, `KILL`, `SETPCAP` and the rest, so bex should not add them for parity.
2. **Low ports already work on bex production.** `ip_unprivileged_port_start=0` on the tenant nodes (the containerd v2.3.3 default), and even `strict-v1` root binds `:80`. These statements and checks are therefore **false** on current production:

   - ADR022's "a tenant container cannot bind ports below 1024 even as root";
   - the backend refusal `minTenantPort = 1024`;
   - the crash diagnosis "tenant containers cannot bind ports below 1024 (all Linux capabilities are dropped)", which this run's deploy events carried.

   This was a live parity bug; w6/m149/t006 removed the floor, the claim and the diagnosis text.

3. **Seccomp is the remaining runtime divergence.** Render applies no filter. bex RuntimeDefault blocks `io_uring` and unprivileged user namespaces (the Chromium sandbox, bubblewrap). `render-v1` keeps RuntimeDefault (ADR089, 2026-10-20). Relaxing it is w6/085. **2026-10-21 (w6/m150):** `render-v1` now runs bex's Localhost profile `profiles/bex-render-v1.json` (RuntimeDefault plus user-namespace and `io_uring` syscalls; [ADR089](../ADR089-render-container-compatibility.md)).
4. **These already match:** `NoNewPrivs`, the AppArmor profile, no pod user namespace, `ping_group_range` and the `protected_*` sysctls.
5. **Separate parity finding: Docker Command launch.**
   - bex runs `dockerCommand` as `sh -c <command>` (`shellCommand`, `lego/operator/internal/controller/deployment_projection.go:217`). Render does not use a shell. The quote-free `python3 -c exec(...)` command ran on Render but crash-looped on bex with `/bin/sh: 1: Syntax error: "(" unexpected`.
   - Render keeps quote characters literally: `sh -c "…"` failed there with `File name too long`.
   - Commands containing shell syntax therefore behave differently on the two platforms.
6. **Not measured:** Render private services (no free plan) and paid instance types. bex with pod user namespaces is measured below (w6/m149/t002).

## bex user namespaces (w6/m149 t002 spike, 2026-10-20)

The local CAPD cluster runs Kubernetes v1.36.1, containerd 2.3.1 and the 7.0.12-linuxkit arm64 kernel. Hetzner production uses the same containerd major version, with `UserNamespacesSupport=true`.

- **Pod spec:** each pod was hand-projected with `render-v1`: drop `ALL` plus `CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETUID, SYS_CHROOT`, `allowPrivilegeEscalation: false`, RuntimeDefault seccomp and `hostUsers: false`.
- **Image:** unchanged `postgres:17`, whose entrypoint runs `chown` and then `gosu`. `yandex/clickhouse-server:21` is amd64-only and cannot run on this arm64 host.
- **Scope:** both the spike namespace and the node fixtures were removed afterwards.

**Two volume types gave opposite results.**

- **No-go on the local `local-path` class.** The volume is a directory on the CAPD node's overlayfs root. runc refused the pod: `failed to set MOUNT_ATTR_IDMAP on /opt/local-path-provisioner/pvc-…: invalid argument (maybe the filesystem used doesn't support idmap mounts on this kernel?)`. The container never started.
  - **Cause:** this overlayfs does not accept an idmapped mount. Kubernetes needs that mount to place a pod user namespace on a volume. It is a filesystem limitation, not a bex one.
  - **Consequence:** on any storage class whose filesystem cannot be idmapped, `hostUsers: false` fails closed at container start.
- **Go on ext4.** Production disks are ext4 on LUKS `hcloud-volumes` (ADR082). Each volume was a local PV on a loopback ext4 mounted on the tenant node.

| Path | Result | Observation |
| --- | --- | --- |
| Fresh disk | go | First start ran `initdb`. Inside the pod: `uid_map 0 2522939392 65536`, `CapBnd 00000000000400cb` (exactly the six), `CapEff 0` after `gosu`, `NoNewPrivs 1`, `Seccomp 2`. |
| Host ownership | go | On the node, `pgdata` is `uid=999` and `PG_VERSION` `999:999`: the in-container UID, not shifted. |
| Re-owned disk (restart) | go | After delete and recreate, the pod starts on the volume it already owns and reads the sentinel row. |
| Pre-existing non-userns disk | go | A `hostUsers: true` Postgres initialized and wrote the volume. The same Deployment was then switched to `hostUsers: false`: it starts, reads the old row and writes a new one. Files on disk stay `999:999`. **A t008 migration needs no chown step.** |
| Secrets | go | Secret files under `/etc/secrets` are readable (owned by 0 inside the pod); `envFrom` secret values are present. |
| `emptyDir` | go | Writable. |
| SIGTERM | go | Pod deletion took 4s: `received fast shutdown request` → `database system is shut down`. |
| Exec (SSH gateway path) | go | `kubectl exec … psql` works. The gateway uses the same `exec` subresource. |
| Snapshot/restore | go | The snapshot Job was emulated with the same security context (root, no user namespace, `DAC_OVERRIDE, CHOWN, FOWNER`, a read-only source bind). It ran `tar` from the userns-written volume into a new one with `--numeric-owner`. A `hostUsers: false` Postgres then started on the restored volume and read the sentinel. |

**Verdict.** Pod user namespaces work for disk-backed runtime services on ext4, with every runtime path above. They must not be projected until Hetzner `hcloud-volumes` passes the same idmap check (w6/m149/t009): a filesystem that cannot be idmapped would turn every such deploy into a start failure.

## File owners a build or a service can set (w8-routine/m1001, 2026-12-31)

Root in a user namespace can give a file only an owner the namespace holds; the kernel answers any other `chown` with `EINVAL`. GNU `tar` restores owners when it runs as root, and exits 2 when it cannot. An image whose `USER` is outside the namespace does not start.

| Where | Owners root can set | Evidence |
| --- | --- | --- |
| Render, a running Docker service | any | no user namespace (the probe above) |
| Render, a Docker build | not 147,382, 197,609 or 397,546, so a user namespace | public build failures, below |
| Render, a native build | `tar` unpacks an archive of `397546:5000` | four public Flutter static sites with a native build command were live on 2026-12-31 |
| bex, node made before w8-routine/m1001 | 0 to 65,535 | production probe, below |
| bex, node made since | 0 to 1,048,575 | local cluster, below |

**Render's Docker builds refuse a high owner, as bex's do.** Seven public repositories changed a Dockerfile because of it between 2026-07-11 and 2026-12-24. Four quote the message, `Cannot change ownership …: Invalid argument`, which is `EINVAL` (an id with no mapping), not the `EPERM` of a missing capability:

- [voidomin/AlignX](https://github.com/voidomin/AlignX/commit/f5a9b2f8e4a8dbfa0259308f583c57cfdfcbde8c), 2026-07-11: owner `147382:418`, "a real deploy attempt against Render". It is the lowest id seen refused.
- [ShivDyutiVerma/vRAG](https://github.com/ShivDyutiVerma/vRAG/commit/4987b6c7f3d73d2378d305a3ed70620907d5952e), 2026-08-18: owner `197609:197609`, read from Render's `/v1/logs`.
- [jfgafgfagfbja/FAMS-SYSTEM](https://github.com/jfgafgfagfbja/FAMS-SYSTEM/commit/c7ed6d27ce1895b69a48d494c4b7d0382fbb9d59), 2026-11-25: Flutter's `gradle-wrapper.tgz`, owner `397546`, in `flutter precache`.
- [NazarLiashenko/web-messenger](https://github.com/NazarLiashenko/web-messenger/commit/983153028f763c229b9916cd0e2943f300af96c6), 2026-11-24: `flutter precache` again.
- The other three name Render's builder without the message: [cuonglatao1](https://github.com/cuonglatao1/m44-labeler/commit/347f64b57c65e48eb1fa7abc5fe63157c27262ac) (owner `197609`), [UniSphere](https://github.com/Suraj-1010/UniSphere/commit/d9ab207e80eefdb568391a3c7229985625408698) and [agale](https://github.com/anandakhil781-hash/agale/commit/424c27ed751d65265d384872ace5c87be2e1276e) (2026-12-24, the newest).

So a Dockerfile that unpacks Flutter as root fails on Render too, and people there set `TAR_OPTIONS=--no-same-owner` themselves. The size of Render's range is not measured; 65,536 fits every report.

**Not settled: why Render's native builds unpack it.** Either root there has no user namespace, or the build runs as a user that is not root, whose `tar` restores no owner. The public evidence points to a `render` user (w32/039, which waits for a Render account).

**bex production, 2026-12-31, pin `8f3f6ddb2044`.** A native build packed one file under each owner and unpacked it: `1000`, `65534` and `65535` exited 0; `65536`, `397546` and `1000660000` exited 2. `uid_map` read `0 3506438144 65536`. A running Free service gave the same answers.

| Flutter as root, on that pin | bex |
| --- | --- |
| native static site, `flutter build web`, 3.44.0 | `build_failed`; live with `TAR_OPTIONS=--no-same-owner` |
| a public native site Render serves, 3.44.0 | `build_failed`; with the variable its `main.dart.js` is Render's byte for byte |
| a public native site Render serves, 3.47.2 | `build_failed` |
| a public Dockerfile, `flutter precache --web`, 3.44.4 | `build_failed`, as Render's Docker builds do |

**bex production, 2026-12-31, pin `1c55e0776e65`,** the first with `TAR_OPTIONS=--no-same-owner` in the native build step. The first three rows go live with no variable of their own, and the two public sites' `main.dart.js` is Render's byte for byte. The archives of `65536`, `397546:5000` and `1000660000` unpack with exit 0, their files root's; with the variable unset they still exit 2, because the build node was an older one (`uid_map` `0 1792933888 65536`).

**Local cluster, 2026-12-31.** Two nodes with production's exact versions (kubelet and kubeadm v1.35.12, containerd 2.3.3, runc 1.5.1), on arm64 and a 7.0 kernel. One joined with the lines of `cluster.yaml`'s tenant templates (`idsPerPod: 1048576`), the other kept the default:

| Check | 1,048,576 ids | default, 65,536 |
| --- | --- | --- |
| `uid_map` of three pods on the node | `0 123731968 1048576`, `0 1409286144 1048576`, `0 2363490304 1048576`: no overlap | `0 2577596416 65536` |
| unpack an archive owned by `397546`, `1048575` | exit 0, owner kept | exit 2 |
| unpack one owned by `1048576`, `1000660000` | exit 2 | exit 2 |
| BuildKit under the build pod's security context: `flutter precache --web` as root | builds | fails with production's lines |
| bex's own native recipe with `flutter build web` | not run | builds; fails with the `TAR_OPTIONS` line taken out |
| image with `USER 100000` | runs | `StartError`: `container ID 100000 cannot be mapped to a host ID` |
| image with `USER 1000660000` | `StartError` | `StartError` |
| run an image that holds a `0600` file owned by `397546` | root reads it | shown as `65534`; root gets `Permission denied` |
| `FROM` that image in a build | builds | fails: `failed to Lchown … invalid argument` |

The released amd64 kubelet the node image carries (`bex-kubelet/v1.35.12-cri-records.1`) accepts the value too, and refuses `100000`; it ran under qemu, up to its first call to the API server. No Hetzner node has run it yet (w8-routine/m1001/t004).
