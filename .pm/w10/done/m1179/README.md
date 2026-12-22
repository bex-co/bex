# w10 · m1179 — A nightly disk backup fits on its service's node, however full that node is

**Worker:** worker10 **Goal:** every `dskbak-*` Job schedules on the node that holds its service's disk even when that node's memory is fully requested, so no night's backup is lost to a full node; a backup that still cannot start is reported within the night, not two hours after the window. **Status:** done (t001, t002, t004, t005 done 2026-12-15 in `eb4f4d4f7c`; t003 and t006 done 2026-12-21: every backup of 2026-12-20's window, the first the fixed operator ran, completed with zero requests)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A disk-backup Job requests no memory, as it already requests no CPU — **DONE** | 45m | — |
| [t002](done/t002.md) | A backup Job still Pending after 30 minutes raises a warning naming the service and node — **DONE** | 30m | — |
| [t003](done/t003.md) | Production: the next 02:00 UTC window backs up every disk, including on the full node — **DONE** | 30m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 40m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

Total: **6 tasks, ~2h55m**.

## Definition of done

1. A disk-backup pod requests zero CPU and memory (test), and on production every `dskbak-*` Job of the first 02:00 UTC window after the rollout completes, including those on a node whose memory is fully requested.
2. A backup Pod Pending over 30 minutes raises a warning naming its service and node (rule tests pass).

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14, the owner's alert emails), item 5's backup half: the verifier found backups are being missed now and split it from the capacity work (w10/m1183).
- **Verified on production (2026-12-15 ~05Z):** three backups Pending 2–3h on `bex-tenant-0-577cs-xt2nz` (99.4% memory requested, the backup requests 64Mi, `disk_backup.go:409`); `BackupCronJobStale` firing for two of them; the Nov 24–26 backups of two services failed the same way.
- **Goal linkage:** [ADR082 persistent disks](../../../../docs/ADR082-persistent-disks.md): Render snapshots a disk daily; a missed night is lost restore coverage.
- **Expected outcome:** no disk-backed service misses a nightly backup because its node is full.
- **Why now:** backups fail tonight; it is a one-line request change with a production check.
- **Render parity task:** omitted. No REST, GraphQL, MCP or dashboard surface changes; the backup schedule and its listing are unchanged.

## Unblock record and parked again (2026-12-20)

- **Affected:** w10/m1179 t003, then t006.
- **Source:** verified evidence, `/loopx w10` dispatch. The parked gate cleared: `git merge-base --is-ancestor eb4f4d4f7c 391bac72e236` holds (production's newest pin, `03a110d488`), and 2026-12-16T04:00Z has passed. The first pin to carry `eb4f4d4f7c` was `e65ee82b85b8` (2026-12-15T10:00Z).
- **New finding: the rebuilt cluster ran the old operator for two nights.** The 2026-12-18 incident rebuild (`24bac13c94`) pinned the operator back to `bex-operator@sha256:82f2faa1…`, the image pinned for `8332ebf9be91` (`24477b2f38`), which does not carry `eb4f4d4f7c`. Pin `dbce7dcd7a03` (`c0dad54d74`, 2026-12-20T00:37Z) replaced it with `sha256:f46d6fdb…`, which carries it. The nodes the README names predate the rebuild and may no longer exist.
- **New gate: no production read from this checkout.** `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56, because the Hetzner API rejects `.env`'s `HCLOUD_TOKEN` (unchanged since 2026-10-23) with 401 `the token you have provided is invalid`. The rebuild rotated credentials. The saved `hetzner-prod` and `~/.kube/bex-prod.kubeconfig` contexts time out against the old API load balancer. Prometheus and Grafana are reachable only inside the cluster, and `cluster-diagnose.yml` reads one service's pods, not the backup Jobs.
- **Decision:** none. The milestone's scope and definition of done are unchanged.
- **Remaining gate (the user's, `/unblock w10`):** the production read credentials issued after the rebuild, so that `scripts/ops/fetch-app-kubeconfig.sh` works. That means `HCLOUD_TOKEN` in this checkout's `.env` (mode 0600). If the rebuild replaced the `bex` SSH key or the control-plane host key, it also means that key and its pin (`~/.ssh/bex_cp_host_ed25519.pub` or a verified `BEX_SSH_KNOWN_HOSTS_FILE`).
- **Next:** t003 reads the controller-manager pod's image digest and start time. It checks the first 02:00–02:59Z window that operator ran: 2026-12-20 if `f46d6fdb…` (or a later pin's image) was up before 02:00Z that day, otherwise the next night's. Then t006 closes.

## Unblock record (2026-12-21)

- **Affected:** w10/m1179 t003, then t006.
- **Source:** the user's action and verified evidence. On 2026-12-21 the user put a new `HCLOUD_TOKEN` in `.env` and asked the loop to continue. The `/loopx w10` orchestrator, and then this worker at 23:52Z, ran `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>`. It succeeded with the control-plane host key pinned (fail closed), and 20 nodes are Ready.
- **Decision:** none. The milestone's scope and definition of done are unchanged.
- **Remaining gates:** none. The credentials gate is clear, and production already carries `eb4f4d4f7c`.
- **Next:** t003 reads the controller-manager's ReplicaSet history to find the first window an operator with `eb4f4d4f7c` ran, then lists that window's `dskbak-*` Jobs and the memory requested on their nodes. Then t006 closes.
