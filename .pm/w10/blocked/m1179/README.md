# w10 · m1179 — A nightly disk backup fits on its service's node, however full that node is

**Worker:** worker10 **Goal:** every `dskbak-*` Job schedules on the node that holds its service's disk even when that node's memory is fully requested, so no night's backup is lost to a full node; a backup that still cannot start is reported within the night, not two hours after the window. **Status:** blocked (t001, t002, t004, t005 done 2026-12-15 in `eb4f4d4f7c`; t003, the production check, waits for production's pin to carry `eb4f4d4f7c` and for the first 02:00–02:59Z backup window after that, then t006 closes)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A disk-backup Job requests no memory, as it already requests no CPU — **DONE** | 45m | — |
| [t002](done/t002.md) | A backup Job still Pending after 30 minutes raises a warning naming the service and node — **DONE** | 30m | — |
| [t003](t003.md) | Production: the next 02:00 UTC window backs up every disk, including on the full node | 30m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 40m | t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

Total: **6 tasks, ~2h55m**.

## Definition of done

1. A disk-backup pod requests zero CPU and memory (test), and on production every `dskbak-*` Job of the first 02:00 UTC window after the rollout completes, including those on a node whose memory is fully requested.
2. A backup Pod Pending over 30 minutes raises a warning naming its service and node (rule tests pass).

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14, the owner's alert emails), item 5's backup half: the verifier found backups are being missed now and split it from the capacity work (w10/m1183).
- **Verified on production (2026-12-15 ~05Z):** three backups Pending 2–3h on `bex-tenant-0-577cs-xt2nz` (99.4% memory requested, the backup requests 64Mi, `disk_backup.go:409`); `BackupCronJobStale` firing for two of them; the Nov 24–26 backups of two services failed the same way.
- **Goal linkage:** [ADR082 persistent disks](../../../docs/ADR082-persistent-disks.md): Render snapshots a disk daily; a missed night is lost restore coverage.
- **Expected outcome:** no disk-backed service misses a nightly backup because its node is full.
- **Why now:** backups fail tonight; it is a one-line request change with a production check.
- **Render parity task:** omitted. No REST, GraphQL, MCP or dashboard surface changes; the backup schedule and its listing are unchanged.
