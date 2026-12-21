# w6 · m1157 — A Postgres's Datadog agent reports the plan's CPUs and memory, and PostgreSQL's own use of them

**Worker:** worker6 **Goal:** the agent beside a Postgres sends `system.cpu.num_cores` and `system.mem.total` "as chosen by your database compute plan" ([Render's Datadog page](https://render.com/docs/datadog)), and `system.mem.used`, `system.mem.free`, `system.cpu.user` and `system.cpu.system` describe PostgreSQL's container within that plan. Today they describe the node: a 256 MB database reads as a 32 GB, 24-CPU host. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Verify on dev-6 the four things the design rests on — **DONE** | 45m | — |
| [t002](done/t002.md) | An agent Pod shares its process namespace with a uid-26 reader, and the agent runs under its own uid and reads a `/proc` the reader writes — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The reader writes the plan's `meminfo`, `cpuinfo` and `stat` from PostgreSQL's cgroup — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | Walk it on dev-6 against a recording intake — **DONE** | 1h | t002, t003 |
| [t005](done/t005.md) | ADR009 and ADR018 drop "Still apart" and record the mechanism — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- `cd lego/operator && make test` and `make lint` pass. The tests pin:
  - a marked instance Pod gets `shareProcessNamespace`, the reader container at uid 26 and the agent under a uid other than 26 with its `HOST_PROC` (and the mount-table fix t001 picks), while an unmarked Pod, a pooler's and a Job's are admitted unchanged;
  - the plan's RAM (`tiers.PostgresTier.Memory`, not its container memory) and CPU on the instance Pods' inherited annotations, a read replica's included, and none on a database without Datadog;
  - the reader's output for fixture cgroup files: `MemTotal` at the plan's RAM, used capped at it, `ceil(plan CPU)` processors, and a `cpu` line whose busy share is PostgreSQL's CPU against the plan's.
- On dev-6, with this milestone's operator, a `basic-256mb` database's agent sends, to a recording intake:
  - `system.mem.total` of 256 MiB and `system.cpu.num_cores` of 1;
  - `system.mem.used` that follows PostgreSQL's container: it rises under a memory-heavy query and stays at or below 256 MiB;
  - `system.cpu.user` near 100 under a CPU-bound query that uses the plan's whole 0.1 CPU;
  - the Postgres, Disk and Network integrations as before, with the disk series still for the data volume.
  - The same holds for an HA standby's and a read replica's agent, and a database without a key runs no reader and no shared process namespace.
- ADR009 § Datadog monitoring and `docs/ADR018/managed-postgres.md` drop the "Still apart" sentence and the unsigned divergence, and record the mechanism and the choices below.

## Source + Goal linkage

- **Source:** promoted from [w6/289](../289.md) by `/loopx w6` on 2026-12-21, from w6/m1097 t005 (2026-12-14). That note asked for about an hour to choose an approach, and a promotion if the fix took longer. The choice is below, and it spans the webhook, a reader, the Database controller, a dev-6 walk and two ADRs.
- **Where the six series come from** (Datadog Agent `7.86.1`, gopsutil `v4.26.9`, read 2026-12-21):
  - `system.cpu.num_cores` is the number of `processor` entries in `$HOST_PROC/cpuinfo`. gopsutil's `cpu.InfoWithContext` gives each entry `Cores: 1`, and the check's `reportCPUInfo` (`pkg/collector/corechecks/system/cpu/cpu/cpu.go`) adds them up. So it can only be a whole number.
  - `system.cpu.user` and `system.cpu.system` are deltas of the aggregate `cpu` line of `$HOST_PROC/stat`, divided by the delta of that line's total (`reportCPUMetricsPercent`). The core count cancels out of the ratio.
  - `system.mem.total`, `system.mem.free` and `system.mem.used` are `MemTotal`, `MemFree` and `MemTotal − MemFree` of `$HOST_PROC/meminfo` (`pkg/collector/corechecks/system/memory/memory_nix.go`).
  - So all six come from three files the agent reads under `HOST_PROC`. The disk check's mount table is the catch: gopsutil's `PartitionsWithContext` (`disk/disk_linux.go`) reads `$HOST_PROC/1/mountinfo` first unless `HOST_PROC_MOUNTINFO` is set. In a shared process namespace, PID 1 is the Pod's pause process.
- **The data path, probed on dev-6 on 2026-12-21.** The probe Pod sat in a dev-6 workspace namespace (`pod-security.kubernetes.io/enforce=baseline`) and was deleted afterwards. Both containers ran the CNPG `postgresql:18.6-system-trixie` image at uid 26, with all capabilities dropped and read-only roots, and the Pod set `shareProcessNamespace: true`.
  - The second container (its own `memory.max` 268435456) read the first container's `memory.max` 536870912, `memory.current`, `memory.stat` and `cpu.stat` through `/proc/<pid>/root/sys/fs/cgroup/`.
  - Without a shared process namespace, a container sees only its own cgroup (w6/m1097 t005). That is why today's agent reads the node.
- **Rejected:**
  - **lxcfs** answers from the reading process's own cgroup (`src/proc_fuse.c` `proc_meminfo_read`: `get_pid_cgroup(initpid, "memory")` for the caller's `fc->pid`). The agent would read its own container, not PostgreSQL's. lxcfs also needs a hostPath volume in the Pod, which every workspace namespace's `enforce=baseline` refuses, and a privileged DaemonSet on tenant nodes.
  - **A SQL function over `pg_read_file('/sys/fs/cgroup/…')`.** CloudNativePG 1.30.1 runs custom monitoring queries as `cnpg_metrics_exporter`, a `pg_monitor` member (`pkg/management/postgres/metrics/collector.go`, `createMonitoringTx`), which cannot read an absolute path. A `SECURITY DEFINER` function would need superuser DDL on every running database, and the operator has no such path beyond `postInitSQL` at bootstrap.
  - **Series sent another way**, such as the Postgres check's `custom_queries` or DogStatsD. Datadog bills these as custom metrics, and Render says "All metrics reported by the agent are native to the Datadog platform, so you aren't billed for custom metrics".
  - **The agent itself reading `/proc/<pid>/root` at uid 26.** This is the simplest variant, but in a shared process namespace it gives Datadog's binary ptrace-read access to PostgreSQL's processes:
    - their filesystem: the Pod's service account token, and the server and replication TLS keys;
    - their environment;
    - and, at the same uid, signals to them.
    - Today the agent has none of these; it reads only the data volume, read-only. So bex's own script reads, as a separate container at uid 26, and the agent moves to another uid. It needs uid 26 for nothing: its checks come from a Secret volume, its key from the environment, and the disk check only `statfs`es the data mount. t001 confirms this.
- **The choice (bex's mechanism; t002, t003):**
  - Only for Pods carrying the Datadog mark, the webhook sets `shareProcessNamespace: true` and adds a `datadog-proc` reader at uid 26:
    - it runs the Pod's own PostgreSQL image, which is already pulled and already trusted with the data;
    - its root filesystem is read-only, and its requests equal its limits, so the Pod keeps its QoS class;
    - it writes into an emptyDir, which the agent mounts read-only as its `HOST_PROC`.
  - The Database controller adds the plan's RAM and CPU to the Datadog annotations of the Cluster's `inheritedMetadata`, and read replicas copy them (`readReplicaClusterSpec`). The RAM is `tiers.PostgresTier.Memory`, not `ContainerMemory`: a `basic-256mb` runs in a 512 Mi container since w6/m1156, while its plan sells 256 MB.
  - A running Datadog database keeps today's Pod until a restart it takes anyway (a key change, a plan change, the restart verb), because the webhook acts only at Pod creation. bex schedules no restart for it: it schedules no maintenance at all ([ADR018 § Maintenance runs](../../../../docs/ADR018/platform-events-integrations.md), a signed-off divergence).
- **Choices the user will meet** (report each in the result's `decisions:`, and record them in ADR009 in t005):
  - `system.mem.total` is the plan's RAM, and `system.mem.used` is PostgreSQL's container memory, page cache included as a host's `MemTotal − MemFree` includes it, capped at the plan's RAM. `system.mem.free` is the rest.
  - `system.cpu.num_cores` is the plan's CPU rounded up to whole CPUs: 1 for the 0.1 and 0.5 CPU plans. The agent can count only whole processors, and `nproc` and lxcfs round a quota the same way.
  - `system.cpu.user` and `system.cpu.system` are shares of the plan's CPU, so a database using all of its 0.1 CPU reads 100 %.
  - Variants a worker may file instead of waiting on them: a fractional `num_cores`, which would need a check of bex's own; and the agent reading at uid 26 itself, which drops the extra container.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). It closes the unsigned divergence in the "Postgres CRUD + connection-info" row of [ADR018](../../../../docs/ADR018/managed-postgres.md) and the "Still apart from Render" paragraph of [ADR009 § Datadog monitoring](../../../../docs/ADR009-postgresql-management.md#datadog-monitoring-w6m1097).
- **Expected outcome:** a customer's Datadog dashboard for a bex Postgres shows the plan they bought and how full PostgreSQL keeps it, as Render's does. Today a 256 MB database reads as a 32 GB, 24-CPU host whose memory is never used.
- **Why now:** Datadog monitoring is on production since w6/m1097 (2026-12-15). Every customer who adds a key today reads node figures that give no alerting signal.
- **Render parity:** included (t006). No REST, GraphQL, MCP or dashboard field changes, but the Datadog series are tenant-facing output, and t006 checks them against Render's table.

## t001 readings (dev-6, 2026-12-21)

Taken with a throwaway build of this milestone's webhook on dev-6's shared cluster (CloudNativePG 1.30.1, the agent 7.86.1), in a disposable workspace (disposable). Every database, Pod and object it created was deleted, and the API answered 404 for each database.

1. **CloudNativePG under a shared process namespace holds.** A `basic-256mb` and an HA `1c-2g` restarted through `POST /v1/postgres/{id}/restart` (new Pods, replicas first, healthy in about 20 s). A switchover through `POST /v1/postgres/{id}/failover` promoted the standby in 15 s, and the old primary rejoined as a replica after CloudNativePG's usual container restart ("Old primary shutdown complete"). After a `SIGKILL` of the postmaster, the container restarted in the same Pod, two `postgres` zombies were reaped by the pause process within 7 s, and none was left. No Pod was rolled: their uids stayed. The instance manager is not PID 1 there, so its orphan reaper stays off and the pause process reaps; pause runs as uid 26.
2. **The agent at uid 65532 keeps its integrations and loses PostgreSQL's processes.** The Postgres, Disk and Network integrations reported as before, the disk usage series tagged with the data volume's claim. The agent was refused `/proc/<postgres pid>/root/`, its `environ`, its cgroup files and `kill -0`. It still reads every process's world-readable `cmdline`, such as PostgreSQL's process titles.
3. **`HOST_PROC`, not file mounts, with `HOST_PROC_MOUNTINFO=/proc/self/mountinfo`.** The three series followed the files, and the disk check found the data mount. One premise broke: with the reader's links in the emptyDir's own root, which is sticky and world-writable, the kernel's `protected_symlinks` refused the agent's uid every link (`/bex/proc/vmstat: Permission denied`), and `system.swap.*` and the disk IO series went missing. Change to t002: the volume mounts at `/bex`, and the reader writes `/bex/proc`, a directory of its own it creates, which the agent follows.
4. **What PostgreSQL's container gains.** A uid-26 process there could newly read the reader's environment (the plan's figures and the Service variables) and filesystem (the same PostgreSQL image and `/bex`), and the pause process's (nothing). It reads nothing of the agent's, whose environment holds the key. dev-6's Pods have no `plugin-barman-cloud` sidecar. On production's, if it runs as uid 26, its environment and a running barman-cloud process's object-store credentials become readable, but plugin v0.13.0's own Role (`internal/cnpgi/operator/specs/role.go`) already grants the Cluster's service account `get` on those credentials' Secret, and PostgreSQL's container mounts that account's token. Recorded in ADR009.
