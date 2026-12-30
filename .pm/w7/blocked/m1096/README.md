# w7 · m1096 — A cluster rebuild keeps the metrics history every plan reads

**Worker:** worker7 **Goal:** the metrics store is a platform store with a backup, like etcd, OpenBao and the databases. Prometheus's closed blocks are copied to object storage on a schedule and kept for at least 30 days. A new cluster gets them back with a script that has been run once, so a Scale workspace reads back its 30 days and a Pro workspace its 14 after a rebuild, as on Render. First, the blocks the 2026-12-18 rebuild left on the old cluster's volume are copied back, while they can still fill today's window. **Status:** blocked: t004 needs the user to mint the backup's writer with the out-of-band Wasabi IAM key ([t004](t004.md#blocked-2026-12-27-the-writer-needs-a-key-that-may-create-iam-users)). t001, t002, t003, t005, t008 and t009 are done; t006, t007 and t010 follow t004.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Copy the old cluster's blocks back into production Prometheus](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [A CronJob copies Prometheus's closed blocks to object storage](done/t002.md) — **DONE** | 2h | — |
| t003 | [A metrics backup that stops running alerts](done/t003.md) — **DONE** | 40m | t002 |
| [t004](t004.md) | Production runs the backup — **BLOCKED** (the writer needs the out-of-band IAM key) | 45m | t002, t003 |
| t005 | [`scripts/ops/restore-prometheus.sh` puts the blocks back in a server's data directory](done/t005.md) — **DONE** | 1h15m | t002 |
| [t006](t006.md) | Run the restore once into a throwaway server | 45m | t004, t005 |
| [t007](t007.md) | The backup policy and the runbooks name the metrics store | 45m | t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 20m | t002, t003, t005 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 40m | t002, t003, t005 |
| [t010](t010.md) | Closeout | 10m | t001, t007, t008, t009 |

Total: **10 tasks, ~8h50m**. **t001 comes first.** Its gain shrinks by a day every day and is gone on 2027-01-17.

## What is on disk (read 2026-12-27 at `081b873aeb`)

- **The old cluster's volume exists.** Hetzner Cloud volume `106302515` (`pvc-c3292b20-2d80-471a-a851-ccd22623cd00`) is 40 GB in `fsn1`. It is labelled `pvc-namespace=monitoring`, `pvc-name=prometheus-server`, and it is detached and protected from deletion. Today's claim is volume `107930701`, created 2026-12-18T07:56:38Z, and its oldest sample is from 07:57:57Z that day. Volume `106262294` (10 GB, 2026-07-07) is an older claim of the same name, and its blocks are months past any plan's window. Read it with `hcloud volume list -l pvc-name=prometheus-server`, with `HCLOUD_TOKEN` taken from `.env`, and never print the token.
  - **2026-12-28: both old volumes are gone.** `106262294` was deleted at 03:00:24Z and `106302515` at 03:18:49Z, each a second after its delete protection was lifted, together with the old cluster's other detached volumes. The owner did this clean-up by hand (confirmed 2026-12-30); nothing in this repository does it. Until t004's backup runs, the live volume `107930701` holds the only copy of the blocks t001 copied. It has been delete-protected since 2026-12-29T02:08Z ([ADR031](../../../../docs/ADR031-platform-data-backup.md)).
- **What the old volume can give back.** Production kept 30 days from 2026-11-16 (w7/m427), and the old cluster was still serving on 2026-12-17 at 06:33Z ([control-plane-restore.md § 6](../../../../docs/runbooks/control-plane-restore.md#6-billing-choose-the-export-floor-and-settle-the-gap)). So its blocks should cover about 2026-11-18 to 2026-12-17/18. On 2026-12-27 that fills 21 of the 30 days Scale reads, and all of Pro's 14. Each day it fills one day less. From 2027-01-17 the live server holds 30 days by itself.
- **No backup today.** [ADR031](../../../../docs/ADR031-platform-data-backup.md)'s table has no metrics-store row. `BackupCronJobStale` covers `etcd-backup|openbao-backup|kvbak-.*|dskbak-.*` only (`deploy/gitops/base/rules/alerting_rules.yml:1524`). The store registry in `scripts/backup-s3-credentials.sh` has no `prometheus` store. The server does not set `--web.enable-admin-api` (`deploy/gitops/base/prometheus.yaml`, `server.extraFlags`).
- **Size.** Blocks grew 0.21 to 0.27 GB a day after w27/m1135 and w27/009 ([w7/097](../097.md)). So 30 days come to about 8 GB, or 14 GB at the 0.47 GB a day the volume was sized on. Production retention is `30d` and `30GB` on a `40Gi` volume (`deploy/gitops/overlays/prod/kustomization.yaml`, held together by `scripts/metrics-retention-guard.sh`).

## The backup this proposes (t002 confirms or corrects it)

t002 corrected two points, recorded in [t002](done/t002.md). The writer cannot read objects, so each key carries the block's times and lineage. A remote block is deleted when a block on the server descends from it (its lineage is among that block's sources) and is in the bucket, not only when a block uploaded in the same run lists it.

- **What is copied.** Each closed block directory under `/data`: a ULID with its `meta.json`, never `wal/`, `chunks_head/` or a `*.tmp-for-*` directory. Each is tarred, gzipped and age-encrypted when `AGE_PUBLIC_KEY` is set (ADR050 Tier A, the optional `bex-backup-age` ConfigMap in `monitoring`). It is uploaded once, as `prometheus-blocks/<ulid>.tar.gz[.age]` in `bex-tfstate`. A block never changes after it is written, so a ULID already in the bucket is not uploaded again. A block that compaction deletes during the copy is skipped, because its successor carries the same samples.
- **What is deleted, and what never is.** Compaction replaces small blocks with larger ones under new ULIDs. A remote block is deleted only in two cases. Either a block uploaded in the same run lists it in `meta.json` `compaction.sources`, or its `maxTime` is more than 31 days old. A remote block is never deleted just because the server no longer has it. Otherwise the first run against an empty server, for example after a rebuild, would delete the only copy.
- **Where it runs.** A CronJob in `monitoring` runs on the node that holds `prometheus-server` (required pod affinity on `kubernetes.io/hostname`) and mounts the claim `prometheus-server` read-only. A `ReadWriteOnce` claim can be mounted by a second pod on the same node. t002 checks that on hcloud-volumes and on local-path. If it fails, the fallback is a sidecar in the server's pod.
- **Not the snapshot API.** `--web.enable-admin-api` would also expose `delete_series` and `clean_tombstones` to every pod that reaches `:9090`, which includes `bex-system`. The blocks are immutable, so they can be copied without it.
- **Schedule and loss.** It runs every 2 hours, since Prometheus cuts a block every 2 hours. A rebuild then loses at most about 4 hours of charts: the head plus one interval. `BackupCronJobStale`'s 26 hours is the family's threshold, and t003 decides whether this job needs a tighter one.
- **Credentials.** There is a new store `prometheus` in `scripts/backup-s3-credentials.sh`, with prefix `prometheus-blocks`, the writer Secret `monitoring/prometheus-backup-s3` and a reader in `.backup-reader-creds.env`. The policies live in `infra/wasabi/`. Restores use only the reader.
- **Cost.** About 8 to 14 GB kept, plus re-uploads as compaction rewrites blocks: about 1 GB a day. With a 90-day minimum storage charge per object, that is under $1 a month.

## Definition of done

1. **Today's window is filled.** On production, `prometheus_tsdb_lowest_timestamp_seconds` reaches back to the oldest copied block of the old cluster's volume (t001), or t001 records why none could be copied. A Scale workspace's `GET /v1/metrics/cpu` over 30 days returns points from before 2026-12-18, if it ran a service then. No usage row changed (the 48-hour seal, w2/m1203).
2. **The backup runs.** The CronJob has run on production at least twice. `prometheus-blocks/` in `bex-tfstate` holds every closed block of the live server, and each object is encrypted when `bex-backup-age` is set. `BackupCronJobStale`, and the missing-telemetry expectation if one applies, cover it. A rule test shows it firing for a job that has not succeeded within its threshold.
3. **The restore has been run once.** `scripts/ops/restore-prometheus.sh` downloads production's blocks with the reader credential into the data directory of a throwaway server that starts empty. After it starts, `prometheus_tsdb_lowest_timestamp_seconds` reaches back to the oldest restored block, and a query over the restored range returns samples. The run, its duration and its figures are recorded in ADR031's drill records.
4. **The policy names the store.** ADR031's table has a metrics-store row with its schedule, a retention of at least 30 days, its restore mechanism and its last verification. The One-time setup, Restore runbooks, Alerting and RPO/RTO sections cover it. [control-plane-restore.md](../../../../docs/runbooks/control-plane-restore.md)'s "empty Prometheus" line says what a restore brings back and when to run it. [ADR010](../../../../docs/ADR010-observability.md#retention-30-days-in-production-read-per-plan-w7m427-2026-11-16) points at the backup.
5. **Guards fail with each behavior reverted.** A test refuses a deletion of a remote block that no uploaded block replaces. A test refuses a restore of a partial block, so a block is only renamed into the data directory once whole. The alert rule test fails without the new CronJob in its matcher.

## Source + Goal linkage

- **Source:** [w7/113](../../done/113.md), found by [w7/097](../097.md) on 2026-12-27. The 2026-12-18 rebuild started production Prometheus on an empty volume, so every workspace's charts restarted that morning. On 2026-12-27 a Scale workspace could read back 9.1 of its 30 days, and a Pro workspace 9.1 of its 14.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render keeps 7, 14 or 30 days of service metrics by plan ([Service metrics § Metrics retention period](https://render.com/docs/service-metrics#metrics-retention-period)) and documents no loss of that history. bex serves the same windows since w7/m427, but they hold only as long as the cluster's volume.
- **Expected outcome:** a cluster rebuild, or the loss of the metrics volume, costs at most a few hours of charts instead of a month. Today's charts reach back past 2026-12-18 again.
- **Why now:** the old volume's blocks fill a shrinking part of today's window, and they stop mattering on 2027-01-17. A detached volume can be deleted in any cleanup. The next rebuild would lose the month again. This also lets w7/097 measure the full 30 days before its date gate, as its note foresees.
- **Render parity task omitted:** no REST, GraphQL, MCP or dashboard surface changes. The read windows are w7/m427's. t001 checks the result on the existing read path (REST `GET /v1/metrics/cpu` for a Scale workspace).
- **Why no user decision was needed:** w7/113 allowed a signed-off divergence only "if keeping it is not worth the cost". At under $1 a month, it is worth it, and parity means keeping the history.
