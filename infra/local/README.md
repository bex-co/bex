# infra/local — local bootstrap (kind infra cluster + CAPD + KWOK)

Stands up the local mock of the Hetzner substrate, entirely in Docker:

- a **kind** cluster as the **infra cluster** (Cluster API's management cluster);
- **CAPD** (Cluster API Docker provider) so "machines" are Docker-container nodes;
- a CAPD **app cluster** (`infra/clusterapi/overlays/local-capd`) where bex runs;
- (optional) **KWOK** for testing the allocator against many fake nodes cheaply.

Run `scripts/mock-cluster.sh` to bring it up. Add/remove a machine = `kubectl scale machinedeployment ... --replicas=N` against the infra cluster. Swap CAPD → CAPH (`infra/clusterapi/overlays/hetzner-caph`) for Hetzner; bex unchanged.

## Host requirement: inotify limits

Every node container runs as root on the Docker host, and the kernel's inotify limits are per user, so the mgmt node, every CAPD node and the host's own root daemons share one budget. A node past it cannot start containerd's CRI plugin (`failed to create fsnotify watcher: too many open files`): its Machine never joins, and CAPI replaces it every few minutes. The kernel default `fs.inotify.max_user_instances=128` cannot hold the cluster.

The script sizes 64 instances and 4096 watches per node container, for the mgmt node, the control plane, the platform worker and the tenant pool at its autoscaler max. The default topology therefore needs `fs.inotify.max_user_instances` ≥ 512 and `fs.inotify.max_user_watches` ≥ 32768, and `scale N` above 5 needs 64 more instances per extra node. Raise both on the Docker host (it needs root; on macOS, inside the Docker VM):

```sh
sudo sysctl -w fs.inotify.max_user_instances=1024 fs.inotify.max_user_watches=1048576
```

To keep the values across reboots, put the same two settings in `/etc/sysctl.d/`. This is kind's known issue "Pod errors due to too many open files".

`mock-cluster.sh` (bring-up, `reprovision`, `scale N`) reads both sysctls before it creates or scales a node container. Below the requirement it exits 1 within seconds, naming the limit and that command, and `reprovision` deletes nothing. When a Machine has still not joined after the startup wait, the script reads each node container's containerd journal for that fsnotify line. If it finds the line, it names the nodes and the same command. That covers hosts where the sysctls cannot be read, such as macOS.

## User-namespaced pods need an uncovered sysfs

Every build Job and every `render-v1` runtime pod runs in a pod user namespace (`hostUsers: false`), and runc mounts a fresh sysfs at the pod's `/sys`. From a user namespace the kernel allows that only when the mount namespace doing it already shows a sysfs with nothing mounted over its files (`mount_too_revealing` in `fs/namespace.c`). kind's entrypoint breaks that on any Docker host with DMI: at every node start it bind-mounts fake `product_name` and `product_uuid` files over `/sys/class/dmi/id` ([kind #426](https://github.com/kubernetes-sigs/kind/issues/426), [#1027](https://github.com/kubernetes-sigs/kind/issues/1027)). colima's `vz` VM has DMI (Apple's firmware), so every user-namespaced pod on every node failed `FailedCreatePodSandBox … error mounting "sysfs" to rootfs at "/sys": … operation not permitted`, and no `dev-N` build ran (w22/046, 2026-12-05).

The bring-up runs the `userns-sysfs` DaemonSet in `kube-system`. It mounts a second read-only sysfs, with nothing over it, at `/run/bex-userns-sysfs` in each node's own mount namespace, which is what the kernel asks for; `/sys` keeps kind's fake ids. A DaemonSet covers autoscaled nodes and restarted ones, whose `/run` starts empty. The bring-up's last check starts a `hostUsers: false` pod on every node but the control plane, and it refuses to report the cluster up while one does not start, printing kubelet's sandbox error. On a cluster brought up before this fix, re-run `bash scripts/mock-cluster.sh`.

Production nodes run containerd directly on Ubuntu with no kind entrypoint, so they never had this.
