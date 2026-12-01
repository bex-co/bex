# w6 · m735 — A 1 GB or 5 GB Postgres holds close to its size in data: WAL retention follows the storage size

**Worker:** worker6 **Goal:** the WAL a bex Postgres keeps is sized to its storage, so a Free 1 GB and a 5 GB database each take at least ~85% of their size in data before a write fails (a full filesystem still PANICs PostgreSQL, which is w6/201's). **Status:** blocked (t001, t002, t003, t007 done; t004 waits for production to carry `1ad83c1241`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's WAL settings, or choose per-size values, and check CloudNativePG's use of them](done/t001.md) — **DONE** | 45m | — |
| t002 | [The operator sizes `wal_keep_size`, `max_wal_size` and `min_wal_size` to the database's storage](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [The parameter editor and a recovery refuse the WAL settings the operator owns](done/t003.md) — **DONE** | 30m | t001 |
| t004 | [On production, a Free 1 GB and a 5 GB database fill to ~85% of their size](t004.md) | 1h | t002, t003 |
| t005 | [Render parity](t005.md) | 20m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- On production, in `bex-canary` with databases the run creates and deletes (disposable), a Free 1 GB and a paid 5 GB database each take at least ~85% of their size in data (incompressible rows, as w6/m729 t005 wrote them) before a write fails with `No space left on device`. Whether PostgreSQL then PANICs, and whether it comes back, is recorded (amended 2026-12-01, below).
- `SHOW wal_keep_size`, `max_wal_size` and `min_wal_size` read the per-size values t001 chose on both, and on the 5 GB one after a 5 → 10 GB increase the values for 10 GB.
- A paid database's WAL archive keeps up through the bulk write (`pg_stat_archiver.failed_count` 0) and its next base backup completes.
- An operator test pins the values for 1, 5, 10 GB and a large size, and that a tenant value cannot lift them; a backend test pins the parameter editor's refusal.
- ADR009 § The filesystem is the storage size and § A full database is suspended (WAL headroom), and ADR018's "Storage capacity" row, state the settings and the production figures.

## Source + Goal linkage

- **Source:** promoted from [w6/198](../../done/198.md) 2026-12-01 by `/loopx w6`, filed by w6/m729 t005's production check (pin `284ce7dce4ca`): on bounded filesystems a Free 1 GB database's writes failed at ~400 MB of data with `pg_wal` at 480 MB, a paid 1 GB one PANICked in an autovacuum worker writing WAL and then would not start (w6/199), and a 5 GB one's `pg_wal` reached 1,616 MB.
- **bex today (read at `3b3c376249`):** `cnpgClusterSpec` (`lego/operator/internal/controller/database_controller.go:599`) sets no WAL size, so every database runs CloudNativePG's default `wal_keep_size=512MB` and PostgreSQL's `max_wal_size=1GB`, `min_wal_size=80MB`; only a publisher gets `max_slot_wal_keep_size` (`slotWALKeepSize`, `database_publication.go:60`). The backend's `operatorManagedParameters` (`lego/backend/internal/postgres/service.go:1831`) lists neither setting, so a tenant may still declare either.
- **Render:** a Free database has "a fixed storage capacity of 1 GB" ([free](https://render.com/docs/free)), "If your database exceeds its storage limit, it becomes unhealthy" ([postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting), read 2026-11-30). Its WAL settings are not captured yet (t001).
- **Recommendation, not a user decision:** if Render's values cannot be read, the operator sizes the WAL from the database's storage (t001 picks the figures), never above today's values.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): a database sold at 1 GB holds about 1 GB; [ADR009](../../../../docs/ADR009-postgresql-management.md#the-filesystem-is-the-storage-size-w6m729).
- **Expected outcome:** new small databases stop filling with WAL at half their size and stop crashing on a bulk write, which also makes w6/199's stuck state rarer.
- **Why now:** a live production availability regression for every new 1 GB database since w6/m729 bounded the filesystems; w6/m730's storage-full suspension acts on the same full databases, and its production check should measure the WAL this milestone sets.
- **Render parity:** included — the parameter editor's refusal on REST, GraphQL, MCP and the dashboard, and the capacity a database delivers, are tenant-facing.

## Finding and amendment (2026-12-01, t001)

- **The values.** The operator runs 0 / 64 / 48 MB (`wal_keep_size` / `max_wal_size` / `min_wal_size`) on a 1 GB database, 0 / 320 / 80 MB on a 5 GB one, and the old 512 MB / 1 GB / 80 MB from 10 GB ([ADR009 § WAL follows the storage size](../../../../docs/ADR009-postgresql-management.md#wal-follows-the-storage-size-w6m735)). Render's are unread: [w6/200](../200.md).
- **Local reproduction.** On an ext4 image whose `df` matches production's, a 1 GB database held 840–860 MB of incompressible rows before a write failed, against 450 MB with the old values, and a 5 GB one 4,600 MB.
- **Every run PANICked anyway.** All 13 local runs PANICked once the data had taken the filesystem's last block, under every set of values. The PANIC came from an autovacuum worker or the checkpointer creating a WAL segment, or from a checkpoint writing `pg_logical/replorigin_checkpoint.tmp`. Crash recovery came back in 3.
- **So the old clause cannot be met by WAL sizes alone.** The definition of done said "neither PANICs on that bulk write … and the server keeps serving reads". That holds only while WAL has a filesystem of its own, so the clause is amended above to record the outcome. Render's own page says a database past its limit "becomes unhealthy" and is suspended, which w6/m730 and w6/199 implement. The stricter variant is [w6/201](../../done/201.md), deferred to [FUTURE-MAYBE](../../../FUTURE-MAYBE.md) on 2026-12-01.
