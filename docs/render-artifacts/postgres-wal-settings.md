# Render's Postgres WAL settings — live read-only capture (w6/200)

Captured 2026-12-01 at about 12:55 UTC over the external connection of the one running database on the reference Render account that bex's earlier Render captures use ([postgres-recovery-window.md](postgres-recovery-window.md)). It is a paid `basic_256mb` database with a `diskSizeGB` of 1, on PostgreSQL 17.9 in Oregon, in the `stargately` workspace (Professional (Legacy)). The database id is shortened to `dpg-…`.

Nothing was written. The capture used `GET /v1/postgres` and `GET /v1/postgres/{postgresId}/connection-info` (Render's audit log records a `ViewConnectionInfoEvent` for the second). It then ran `psql` with `PGOPTIONS='-c default_transaction_read_only=on'` and read `pg_settings` only. The account's other two databases are suspended: a 20 GB `basic_256mb` on PostgreSQL 16, and a legacy `starter` on 14. It has no Free database and no 5 GB one, and creating either is a write.

## The settings

`source` is `pg_settings.source`: `configuration file` is a value Render sets, `default` PostgreSQL's own.

| setting | Render, 1 GB `basic_256mb` | `source` | PostgreSQL's default |
| --- | --- | --- | --- |
| `wal_keep_size` | 0 | default | 0 |
| `max_wal_size` | 128 MB | configuration file | 1 GB |
| `min_wal_size` | 80 MB | default | 80 MB |
| `max_slot_wal_keep_size` | -1 | default | -1 |
| `checkpoint_timeout` | 300 s | default | 300 s |
| `checkpoint_completion_target` | 0.9 | default | 0.9 |
| `wal_segment_size` | 16 MB | default | 16 MB |
| `archive_mode` | on | configuration file | off |
| `archive_timeout` | 300 s | configuration file | 0 |
| `wal_level` | replica | configuration file | replica |
| `wal_log_hints` | off | default | off |
| `wal_compression` | off | default | off |
| `full_page_writes` | on | default | on |
| `data_checksums` | on | (initdb) | off |
| `max_wal_senders` | 6 | configuration file | 10 |
| `max_replication_slots` | 10 | default | 10 |
| `hot_standby` | on | configuration file | on |
| `max_connections` | 103 | configuration file | 100 |
| `shared_buffers` | 64 MB | configuration file | 128 MB |

The database held about 150 MB of data and had no replication slot. Its role is not a superuser and has no `REPLICATION` attribute, but has `CREATEROLE` and `CREATEDB`. It is a member of no role, so `pg_ls_waldir()` answers `permission denied for function pg_ls_waldir`, and the size of `pg_wal` cannot be read.

## What the settings show

- **At 1 GB Render keeps no WAL for streaming.** `wal_keep_size` is 0, and `max_slot_wal_keep_size` stays unbounded.
- **Render sets `max_wal_size` to 128 MB**, an eighth of the storage, in its configuration file. `min_wal_size` is PostgreSQL's 80 MB.
- **Archiving runs every 5 minutes at most** (`archive_timeout` 300 s), with `wal_level` replica. Logical decoding is off until Render support enables logical replication.
- **Unread:** whether the 128 MB follows the storage, follows the plan (256 MB of RAM, with `shared_buffers` a quarter of it) or is fixed for every database. One database cannot tell.

## What bex does with it

- `walSizeParameters` (`lego/operator/internal/controller/database_wal.go`) runs Render's values on a 1 GB database: `wal_keep_size` 0, `max_wal_size` 128 MB and `min_wal_size` 80 MB, where bex ran 0 / 64 MB / 48 MB from 2026-12-01 (w6/m735).
- A 5 GB database keeps bex's 0 / 320 MB / 80 MB until Render's 5 GB values are read. From 10 GB, bex keeps 512 MB / 1 GB / 80 MB.
- See [ADR009 § WAL follows the storage size](../ADR009-postgresql-management.md#wal-follows-the-storage-size-w6m735).

**On bex's 1 GB filesystem, Render's values hold about 50 MB less data.** The local reproduction ran `postgres:18.6` on a 1 GiB ext4 image formatted `mkfs.ext4 -m 0`, whose `df -kP` reads production's 996,780 KiB. It used `archive_mode` on, `wal_level` logical and `wal_log_hints` on, and wrote ten 1 MB rows of random bytes (`SET STORAGE EXTERNAL`) per transaction, every 0.5 s, until a write failed:

| values (`wal_keep_size` / `max_wal_size` / `min_wal_size`) | committed before the first failing write | `pg_wal` | how it failed |
| --- | --- | --- | --- |
| Render's: 0 / 128 MB / 80 MB | 770 MB (3 of 3 runs) | 129 MiB | the statement, `could not extend file … No space left on device`; no PANIC in the next 2 s |
| bex's before: 0 / 64 MB / 48 MB | 820 MB (2 of 2 runs) | 65 MiB | `PANIC: could not write to file "pg_wal/xlogtemp.N"` |

## Not captured: needs a write on Render

- **A Free 1 GB database's settings.** Render allows one Free database per workspace, and creating one is a write.
- **A 5 GB database's settings.** This needs a paid create, which is billed until the database is deleted.
- **How much incompressible data a Render 1 GB and a 5 GB database take before a write fails**, what Render reports then, and whether the server stays up. This takes filling a database, which the reference database, holding real data, must not take.

## How to read it again

With a Render API key or the Render CLI's login, read the database's `externalConnectionString` from `GET https://api.render.com/v1/postgres/{postgresId}/connection-info`, then run:

```sh
PGOPTIONS='-c default_transaction_read_only=on' psql "$externalConnectionString" -c "
  select name, setting, unit, source from pg_settings
  where name in ('wal_keep_size','max_wal_size','min_wal_size','max_slot_wal_keep_size',
                 'checkpoint_timeout','wal_segment_size','archive_mode','archive_timeout','wal_level')
  order by name"
```
