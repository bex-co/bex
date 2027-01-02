# bex-db restore drill — 2027-01-02 (production)

Why: `scripts/ops/restore-postgres.sh` changed on 2026-12-31 (`481cfd8f10`), and [ADR031](../ADR031-platform-data-backup.md#re-drill-cadence) asks for a drill after a restore-script change.

**Outcome: PASS.** `bex-system/bex-db` was recovered to 2027-01-02T09:59:50Z in the new namespace `restore-pg-bex-db-20270102`, compared with the source, and removed. The source was only read, in read-only transactions. No row value, credential or customer name was printed or is recorded here.

| Step | Result |
| --- | --- |
| Source | ObjectStore `bex-db`, server `bex-db-r20261218`; PostgreSQL 18.6, 2,186 MB; the last base backup completed at 04:04Z that day |
| `DRY_RUN=1` | exit 0, the plan rendered, no namespace created |
| The new `archive key:` line | `a copy of the source's own (BEX_BACKUP_READER_BEX_DB_ACCESS_KEY_ID or BEX_BACKUP_READER_BEX_DB_SECRET_ACCESS_KEY is not exported)`, in the dry run and in the real run, which was right: no reader was exported |
| Recovery | submitted 10:02:26Z, Ready 10:06:03Z (217 s), exit 0 |
| Row counts | equal in all 178 tables, 2,431,645 rows together |
| The copy cannot write to the archive | the recovery Cluster has no plugin and no backup section, and its Pod runs the `postgres` container alone |
| Teardown | `--teardown`, 10:06:35Z to 10:06:54Z: the namespace and its volume are gone, and `bex-db` was healthy and archiving before and after |

## How the counts were compared

`bex-db` is written to all the time, so a count taken now never equals a restored one. The drill picked a second to recover to instead. It took a digest of every table's row count, waited 2 seconds, noted the time, waited 2 more, and took the digest again, until the two were equal. That time was `--target-time`, the query was `--query` and the digest `--expect`, so the script itself made the comparison. A table-by-table diff afterwards agreed. The recovery started once `pg_stat_archiver` showed a WAL file archived after that time, since PostgreSQL stops with an error when the archive ends before its target.

## What it found

ADR031's examples still named the archives `bex-db` and `kratos-db-pg18`. Since the 2026-12-18 rebuild production archives under `bex-db-r20261218` and `<cluster>-pg18-r20261218`, and the older archives are kept as evidence, so following the examples would have asked for the data of before the rebuild. They now read the name from the running Cluster.

## Not covered

- **The store's own reader.** No `BEX_BACKUP_READER_BEX_DB_*` was exported, so the archive was read with a copy of the source's key.
- **The auth databases.** Kratos was last restored on [2026-08-25](2026-08-25-backup-verification.md). Hydra and OpenFGA use the same script and ObjectStore shape.
- **etcd**, whose restore script changed on the same day: its drill needs the store's reader and `AGE_BACKUP_PRIVATE_KEY`, and is still due.
