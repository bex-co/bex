# Render's Postgres server settings — live read-only captures (w6/200, w6/296)

Two captures of the one running database on the reference Render account that bex's earlier Render captures use ([postgres-recovery-window.md](postgres-recovery-window.md)). It is a paid `basic_256mb` database with a `diskSizeGB` of 1, on PostgreSQL 17 in Oregon, in a Professional (Legacy) workspace. The database id is shortened to `dpg-…`.

- **2026-12-01, about 12:55 UTC (w6/200):** the WAL settings, `max_connections` and `shared_buffers`, on PostgreSQL 17.9.
- **2026-12-21, about 08:20 UTC (w6/296):** every setting that does not read PostgreSQL's default, the reserved connections, the data checksums, the worker counts and the locale, on PostgreSQL 17.12 (`Debian 17.12-1.pgdg12+1`). The locale answers are in [postgres-locale.md](postgres-locale.md#the-reference-database-2026-12-21).
- **2026-12-28, 21:38 UTC (w6/200):** the WAL settings of a Free 1 GB database on 17.12, created for the read and deleted after it ([§ A Free database](#a-free-database-2026-12-28)).

Nothing was written to the reference database. Each capture of it used `GET /v1/postgres` and `GET /v1/postgres/{postgresId}/connection-info` (Render's audit log records a `ViewConnectionInfoEvent` for the second), then ran `psql` over the external connection with `PGOPTIONS='-c default_transaction_read_only=on'`, and read `pg_settings`, `SHOW` and `pg_database` only. On 2026-12-21 the session read `default_transaction_read_only` `on`. The account's other two databases are suspended: a 20 GB `basic_256mb` on PostgreSQL 16, and a legacy `starter` on 14. It has no 5 GB one.

## The settings

`source` is `pg_settings.source`: `configuration file` is a value Render sets, `default` PostgreSQL's own. The table holds every row of `select name, setting, unit, source from pg_settings where source <> 'default'` on 2026-12-21, less the five the capture's own session set (`application_name`, `default_transaction_read_only`, `transaction_isolation`, `transaction_read_only`, `transaction_deferrable`), plus the `default` rows the 2026-12-01 capture read and the six `SHOW`s the w6/296 capture asked for.

**bex** is a new PostgreSQL 17 `basic-256mb` on bex's operand at `origin/main` `fb56376ddb`. It is CloudNativePG 1.30.1's `CnpgConfigurationSettings` plus `cnpgClusterSpec` (`lego/operator/internal/controller/database_controller.go`). It also counts what `initdb` writes with CloudNativePG's flags in the pinned 17.12 base image, and PostgreSQL's own defaults read from that image on 2026-12-21. **Owner** names the board item that owns each difference. `mechanism` marks a setting where CloudNativePG does the same job its own way and a tenant cannot see the difference.

| setting | Render, 2026-12-21 | `source` | 2026-12-01 | bex | owner |
| --- | --- | --- | --- | --- | --- |
| `archive_command` | pgBackRest `archive-push` to a stanza named after the database | configuration file | — | CloudNativePG's `wal-archive`, to the Barman Cloud plugin | mechanism |
| `archive_mode` | on | configuration file | on | on | — |
| `archive_timeout` | 300 s | configuration file | 300 s | 300 s | — |
| `DateStyle` | ISO, MDY | configuration file | — | ISO, MDY | — |
| `default_text_search_config` | `pg_catalog.english` | configuration file | — | `pg_catalog.english` (a `C` database too) | — |
| `dynamic_shared_memory_type` | posix | configuration file | — | posix | — |
| `effective_cache_size` | 192 MB | configuration file | — | 4 GB; 192 MB, three quarters of the plan's RAM, since [w6/310](../../.pm/w6/done/310.md) | — |
| `effective_io_concurrency` | 200 | configuration file | — | 1 on 17, 16 on 18; 200 since [w6/310](../../.pm/w6/done/310.md) | — |
| `hot_standby` | on | configuration file | on | on | — |
| `lc_messages`, `lc_monetary`, `lc_numeric`, `lc_time` | C | configuration file | — | C | — |
| `listen_addresses` | `*` | configuration file | — | `*` | — |
| `log_autovacuum_min_duration` | 0 | configuration file | — | 10 min from 15, -1 on 13 and 14; 0 since [w6/312](../../.pm/w6/done/312.md) | — |
| `log_checkpoints` | on | configuration file | — | on from 15, off on 13 and 14; on since [w6/312](../../.pm/w6/done/312.md) | — |
| `log_connections` | on | configuration file | — | off; on since [w6/312](../../.pm/w6/done/312.md) | — |
| `log_disconnections` | on | configuration file | — | off; on since [w6/312](../../.pm/w6/done/312.md) | — |
| `log_destination` | stderr | configuration file | — | csvlog | mechanism |
| `logging_collector` | off | configuration file | — | on | mechanism |
| `log_line_prefix` | `[%c-%l] user=%u,db=%d,app=%a,client=%h,` | configuration file | — | `%m [%p] `, unused by csvlog; since [w6/312](../../.pm/w6/done/312.md) the Logs write Render's prefix from each csvlog record | mechanism |
| `log_lock_waits` | on | configuration file | — | on | — |
| `log_min_duration_statement` | 2000 ms | configuration file | — | 2000 ms | — |
| `log_rotation_age` | 1440 min | configuration file | — | 0 | mechanism |
| `log_rotation_size` | 10240 kB | configuration file | — | 0 | mechanism |
| `log_timezone` | UTC | configuration file | — | `Etc/UTC`; `UTC` since [w6/313](../../.pm/w6/done/313.md) | — |
| `log_truncate_on_rotation` | on | configuration file | — | off | mechanism |
| `maintenance_work_mem` | 16 MB | configuration file | — | 64 MB; 16 MB, a sixteenth of the plan's RAM, since [w6/310](../../.pm/w6/done/310.md) | — |
| `max_connections` | 103 | configuration file | 103 | 103 | — ([w6/m1152](../../.pm/w6/done/m1152/README.md)) |
| `max_parallel_maintenance_workers` | 1 | configuration file | — | 2; 1 since [w6/311](../../.pm/w6/done/311.md) | — |
| `max_parallel_workers` | 1 | configuration file | — | 32; 1 since [w6/311](../../.pm/w6/done/311.md) | — |
| `max_parallel_workers_per_gather` | 1 | configuration file | — | 2; 1 since [w6/311](../../.pm/w6/done/311.md) | — |
| `max_standby_archive_delay` | -1 | configuration file | — | 30 s; -1 since [w6/313](../../.pm/w6/done/313.md) | — |
| `max_standby_streaming_delay` | -1 | configuration file | — | 30 s; -1 since [w6/313](../../.pm/w6/done/313.md) | — |
| `max_wal_senders` | 6 | configuration file | 6 | 10 | [w6/295](../../.pm/w6/done/295.md) |
| `max_wal_size` | 128 MB | configuration file | 128 MB | 128 MB at 1 GB | — |
| `max_worker_processes` | 8 | configuration file | — | 32; 8 since [w6/311](../../.pm/w6/done/311.md), from a running database's next restart | — |
| `password_encryption` | md5 | configuration file | — | scram-sha-256 | [w6/295](../../.pm/w6/done/295.md) |
| `port` | 5432 | configuration file | — | 5432 | — |
| `random_page_cost` | 1.1 | configuration file | — | 4; 1.1 since [w6/310](../../.pm/w6/done/310.md) | — |
| `shared_buffers` | 64 MB | configuration file | 64 MB | 64 MB | — |
| `ssl` | on | configuration file | — | on | — |
| `tcp_keepalives_count` | 5 | configuration file | — | 0, the kernel's (9); 5 since [w6/313](../../.pm/w6/done/313.md) | — |
| `tcp_keepalives_idle` | 300 s | configuration file | — | 0, the kernel's (7200 s); 300 s since [w6/313](../../.pm/w6/done/313.md) | — |
| `tcp_keepalives_interval` | 60 s | configuration file | — | 0, the kernel's (75 s); 60 s since [w6/313](../../.pm/w6/done/313.md) | — |
| `temp_buffers` | 8 MB | configuration file | — | 8 MB | — |
| `TimeZone` | UTC | database | — | `Etc/UTC`; `UTC` from the configuration file since [w6/313](../../.pm/w6/done/313.md) | — |
| `unix_socket_permissions` | 0777 | configuration file | — | 0777 | — |
| `wal_compression` | lz4 | configuration file | off (`default`) | off; lz4 on 15 and later since [w6/293](../../.pm/w6/done/293.md) | — |
| `wal_level` | replica | configuration file | replica | logical | [w6/295](../../.pm/w6/done/295.md) |
| `wal_receiver_status_interval` | 10 s | configuration file | — | 10 s | — |
| `work_mem` | 1654 kB | configuration file | — | 4 MB; 1654 kB, the same per 256 MB of the plan's RAM, since [w6/310](../../.pm/w6/done/310.md) | — |
| `wal_keep_size` | 0 | default | 0 | 0 at 1 GB | — |
| `min_wal_size` | 80 MB | default | 80 MB | 80 MB at 1 GB | — |
| `max_slot_wal_keep_size` | -1 | default | -1 | -1 without a publisher | — |
| `checkpoint_timeout` | 300 s | default | 300 s | 300 s | — |
| `checkpoint_completion_target` | 0.9 | default | 0.9 | 0.9 | — |
| `wal_segment_size` | 16 MB | default | 16 MB | 16 MB | — |
| `wal_log_hints` | off | default | off | on | [w6/295](../../.pm/w6/done/295.md) |
| `full_page_writes` | on | default | on | on | — |
| `max_replication_slots` | 10 | default | 10 | 32; 10 since [w6/315](../../.pm/w6/done/315.md), from a running database's next restart, and 32 on a publisher and on a subscriber below 18 | — |
| `superuser_reserved_connections` | 3 | default | — | 3 | — |
| `reserved_connections` | 0 | default | — | 0 | — |
| `data_checksums` | on | (initdb) | on | off on 13–17; on for every new database since [w6/294](../../.pm/w6/done/294.md) | [w6/295](../../.pm/w6/done/295.md), for databases made before |
| `pg_stat_statements.track` | top | default | — | all; top since [w6/314](../../.pm/w6/done/314.md) | — |

## What the settings show

- **Render changed one setting between the captures.** `wal_compression` read `off` from PostgreSQL's default on 2026-12-01 and `lz4` from the configuration file on 2026-12-21, after a minor update from 17.9 to 17.12. This is the change Render's `postgresql-upgrading` page announced on 2026-12-14 and no longer stated on 2026-12-21. Every other setting the first capture read is unchanged. bex sets `lz4` on 15 and later since w6/293 ([ADR009 § WAL compression is lz4 from PostgreSQL 15](../ADR009-postgresql-management.md#wal-compression-is-lz4-from-postgresql-15-w6293)).
- **A tenant can hold the plan's 100 connections.** `superuser_reserved_connections` is PostgreSQL's 3 and `reserved_connections` 0, so `max_connections` 103 is the 100 Render sells plus the 3 a superuser keeps (w6/m1152).
- **The memory settings are fractions of the plan's 256 MB.** `shared_buffers` is a quarter, `effective_cache_size` three quarters and `maintenance_work_mem` a sixteenth. `work_mem`'s 1654 kB follows no ratio read here. Whether they follow the plan or are fixed cannot be read from one plan. bex takes the same shares of every plan's RAM, and 1654 kB of `work_mem` per 256 MB, since w6/310 ([ADR009 § Planner and memory settings follow the plan](../ADR009-postgresql-management.md#planner-and-memory-settings-follow-the-plan-w6310)).
- **Parallel query runs one worker.** `max_parallel_workers_per_gather`, `max_parallel_workers` and `max_parallel_maintenance_workers` are 1, so a query or an index build starts at most one worker beside its leader, and `max_worker_processes` is PostgreSQL's 8. bex runs the same four on every plan since w6/311 ([ADR009 § Worker counts are Render's](../ADR009-postgresql-management.md#worker-counts-are-renders-8-worker-processes-1-parallel-worker-w6311)).
- **Render logs every connection, disconnection and autovacuum run.** `log_connections`, `log_disconnections` and `log_checkpoints` are on, and `log_autovacuum_min_duration` is 0. Each line carries `[session-line] user=…,db=…,app=…,client=…,`, written to stderr and rotated daily or at 10 MB. bex logs the same since w6/312, and its Logs write the same prefix ([ADR009 § Connections, checkpoints and autovacuum runs are logged](../ADR009-postgresql-management.md#connections-checkpoints-and-autovacuum-runs-are-logged-w6312)).
- **A read replica never cancels a query for a replay conflict.** Both `max_standby_*_delay` are -1, so replay waits for the query.
- **Idle connections are probed after 5 minutes,** every 60 s, 5 times (`tcp_keepalives_*`).
- **The time zone is UTC, spelled `UTC`.** The configuration file sets `log_timezone`, and an `ALTER DATABASE … SET TimeZone = 'utc'` on the application database sets `TimeZone` (`pg_db_role_setting`, all roles).
- **bex runs the same three since w6/313,** with `TimeZone` from the configuration file rather than on the application database, which `SHOW` cannot tell apart ([ADR009 § Keepalives, standby delays and the time zone are Render's](../ADR009-postgresql-management.md#keepalives-standby-delays-and-the-time-zone-are-renders-w6313)).
- **New passwords are stored as MD5.** `password_encryption` is `md5`, and `GET /v1/postgres/{postgresId}` answers `"passwordEncryption": "md5"` for the same database. Whether a database Render creates today starts on `md5` cannot be read without a create.
- **Render loads `pg_stat_statements`, `pgaudit` and `timescaledb`.** Their settings appear in `pg_settings`, all at their defaults: `pg_stat_statements.track` `top`, `pgaudit.log` `none`. bex runs `top` too since w6/314 ([ADR009 § Top-level statements are tracked, as on Render](../ADR009-postgresql-management.md#top-level-statements-are-tracked-as-on-render-w6314)). `shared_preload_libraries` itself answers `permission denied` without `pg_read_all_settings`. The application database has `citext`, `pg_stat_statements`, `plpgsql` and `uuid-ossp`.
- **Render's own sessions leave no trace.** Five of Render's roles, a superuser among them, carry role settings that turn statement tracking, auditing, activity tracking and statement logging off for their own sessions: `pg_stat_statements.track=none`, `pgaudit.log=none`, `track_activities=off`, `log_min_duration_statement=-1`, `log_statement=none`. bex gets the same result in Query Insights by leaving its reserved roles out of `pg_stat_statements` (`lego/backend/internal/postgres/insights.go`).
- **WAL:** at 1 GB Render keeps no WAL for streaming (`wal_keep_size` 0, `max_slot_wal_keep_size` unbounded) and sets `max_wal_size` to 128 MB, an eighth of the storage. `min_wal_size` is PostgreSQL's 80 MB. Archiving runs at least every 5 minutes (`archive_timeout` 300 s), with `wal_level` replica, so logical decoding stays off until Render support enables it.
- **Unread:** whether the 128 MB follows the storage, follows the plan (256 MB of RAM, with `shared_buffers` a quarter of it) or is fixed for every database. One database cannot tell.

The tenant role is not a superuser and has no `REPLICATION` attribute, but has `CREATEROLE` and `CREATEDB`. It is a member of no role, so `pg_ls_waldir()` answers `permission denied for function pg_ls_waldir`, and the size of `pg_wal` cannot be read. The database held about 150 MB of data on 2026-12-01 and had no replication slot.

## The log lines (2026-12-22, w6/312)

Render's Logs carry each of these lines whole as the message. Read on 2026-12-22 at about 12:08 UTC with the Render CLI's login, read-only: `GET /v1/logs?ownerId=…&resource=dpg-…&limit=60` on the same database. Each line had the labels `resource`, `level` `info` and `type` `app`, which bex's lines carry too since w6/326 ([postgres-logs.md](postgres-logs.md#bex-contract)). Addresses and the database's name are shortened here:

```text
[6b2a6615.164caf-1] user=[unknown],db=[unknown],app=[unknown],client=10.…,LOG:  connection received: host=10.… port=52088
[6b2a6616.164cb1-2] user=postgres,db=…,app=[unknown],client=10.…,LOG:  connection authenticated: identity="postgres" method=md5 (/pgdata/dpg-…/pg_hba.conf:88)
[6b2a6616.164cb1-3] user=postgres,db=…,app=[unknown],client=10.…,LOG:  connection authorized: user=postgres database=… SSL enabled (protocol=TLSv1.3, cipher=TLS_AES_256_GCM_SHA384, bits=256)
[6b2a6616.164cb1-4] user=postgres,db=…,app=[unknown],client=10.…,LOG:  disconnection: session time: 0:00:03.006 user=postgres database=… host=10.… port=52112
[6b1999b4.3b-7341] user=,db=,app=,client=,LOG:  checkpoint starting: time
[6b1999b4.3b-7342] user=,db=,app=,client=,LOG:  checkpoint complete: wrote 1 buffers (0.0%); …
```

- A session not yet authenticated reads `[unknown]` for the role, database and application, and so does a session with no application name. The checkpointer, which has no client, leaves all four empty.
- Every minute one address inside Render's network opened two connections that closed before naming a role, then a `postgres` session of about 3 s that logged no statement: 6 lines a minute, about 360 an hour. Its timing is a monitor's. Render's role settings keep its own sessions out of statement logging, not out of connection logging.
- pgBackRest's `archive-push` lines appear in the same Logs, as `2026-12-22 12:02:57.206 P00   INFO: archive-push command begin …`.

## A Free database (2026-12-28)

`SHOW` over the external connection of a throwaway Free Postgres 17.12 in Oregon, created and deleted the same hour (w6/200):

| setting                  | Render, Free 1 GB | Render, paid 1 GB |
| ------------------------ | ----------------- | ----------------- |
| `wal_keep_size`          | 0                 | 0                 |
| `max_wal_size`           | 128 MB            | 128 MB            |
| `min_wal_size`           | 80 MB             | 80 MB             |
| `max_slot_wal_keep_size` | -1                | -1                |
| `checkpoint_timeout`     | 300 s             | 300 s             |
| `wal_segment_size`       | 16 MB             | 16 MB             |
| `archive_mode`           | **off**           | on                |
| `archive_timeout`        | 0                 | 300 s             |

Only the archiving differs: Render keeps no recovery window for a Free database. bex keeps none either, since the plan has no backup ([ADR009](../ADR009-postgresql-management.md)), and runs the same three sizes. What `archive_mode` reads on a bex Free database was not compared; the table above is of a paid one.

## What bex does with the WAL settings

- `walSizeParameters` (`lego/operator/internal/controller/database_wal.go`) runs Render's values on a 1 GB database: `wal_keep_size` 0, `max_wal_size` 128 MB and `min_wal_size` 80 MB, where bex ran 0 / 64 MB / 48 MB from 2026-12-01 (w6/m735).
- A 5 GB database keeps bex's 0 / 320 MB / 80 MB by its own choice (signed off under the user's delegation of 2026-12-28): reading Render's takes a paid database. From 10 GB, bex keeps 512 MB / 1 GB / 80 MB.
- See [ADR009 § WAL follows the storage size](../ADR009-postgresql-management.md#wal-follows-the-storage-size-w6m735).

**On bex's 1 GB filesystem, Render's values hold about 50 MB less data.** The local reproduction ran `postgres:18.6` on a 1 GiB ext4 image formatted `mkfs.ext4 -m 0`, whose `df -kP` reads production's 996,780 KiB. It used `archive_mode` on, `wal_level` logical and `wal_log_hints` on, and wrote ten 1 MB rows of random bytes (`SET STORAGE EXTERNAL`) per transaction, every 0.5 s, until a write failed:

| values (`wal_keep_size` / `max_wal_size` / `min_wal_size`) | committed before the first failing write | `pg_wal` | how it failed |
| --- | --- | --- | --- |
| Render's: 0 / 128 MB / 80 MB | 770 MB (3 of 3 runs) | 129 MiB | the statement, `could not extend file … No space left on device`; no PANIC in the next 2 s |
| bex's before: 0 / 64 MB / 48 MB | 820 MB (2 of 2 runs) | 65 MiB | `PANIC: could not write to file "pg_wal/xlogtemp.N"` |

## Not captured: needs a write on Render

- **A Free 1 GB database's other settings.** Only the eight above were read.
- **A 5 GB database's settings, and any other plan's.** This needs a paid create, which is billed until the database is deleted. It is also what would show whether the memory, parallel and connection settings follow the plan.
- **How much incompressible data a Render 1 GB and a 5 GB database take before a write fails**, what Render reports then, and whether the server stays up. This takes filling a database, which the reference database, holding real data, must not take.

## How to read it again

With a Render API key or the Render CLI's login (`~/.render/cli.yaml`), read the database's `externalConnectionString` from `GET https://api.render.com/v1/postgres/{postgresId}/connection-info`, then run:

```sh
PGOPTIONS='-c default_transaction_read_only=on' psql "$externalConnectionString" \
  -c "select name, setting, unit, source from pg_settings where source <> 'default' order by name" \
  -c "show superuser_reserved_connections" -c "show reserved_connections" -c "show data_checksums" \
  -c "show wal_compression" -c "show max_worker_processes" -c "show max_parallel_workers" \
  -c "select setdatabase = 0 as every_database, setrole = 0 as every_role, setconfig from pg_db_role_setting"
```

The `archive_command` and the database's name carry the database id and the account's own names: shorten or drop them before writing the output anywhere public.
