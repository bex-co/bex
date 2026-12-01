# w6 · m735 — A 1 GB or 5 GB Postgres holds close to its size in data: WAL retention follows the storage size

**Worker:** worker6 **Goal:** the WAL a bex Postgres keeps is sized to its storage, so a Free 1 GB database takes about 77% of its size in data before a write fails, as Render's own 1 GB values allow, and a 5 GB one at least ~85% (a full filesystem still PANICs PostgreSQL, which is w6/201's). **Status:** done (2026-12-01: on production a Free 1 GB database held 797 MB under Render's 0 / 128 / 80 MB, pin `78f2b678a0b3`, and a 5 GB one 4,410 MiB, 86%, under 0 / 320 / 80 MB, pin `fe6c44514c5c`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's WAL settings, or choose per-size values, and check CloudNativePG's use of them](done/t001.md) — **DONE** | 45m | — |
| t002 | [The operator sizes `wal_keep_size`, `max_wal_size` and `min_wal_size` to the database's storage](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [The parameter editor and a recovery refuse the WAL settings the operator owns](done/t003.md) — **DONE** | 30m | t001 |
| t004 | [On production, a Free 1 GB database fills to ~77% of its size and a 5 GB one to ~85%](done/t004.md) — **DONE** | 1h | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- On production, in `bex-canary` with databases the run creates and deletes (disposable), a Free 1 GB database takes at least ~77% of its size in data and a paid 5 GB one at least ~85% (incompressible rows, as w6/m729 t005 wrote them) before a write fails with `No space left on device`. Whether PostgreSQL then PANICs, and whether it comes back, is recorded (amended 2026-12-01, below; the 1 GB figure follows Render's values, w6/200).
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

- **The values.** The operator runs 0 / 64 / 48 MB (`wal_keep_size` / `max_wal_size` / `min_wal_size`) on a 1 GB database, 0 / 320 / 80 MB on a 5 GB one, and the old 512 MB / 1 GB / 80 MB from 10 GB ([ADR009 § WAL follows the storage size](../../../../docs/ADR009-postgresql-management.md#wal-follows-the-storage-size-w6m735)). From `a50c119bf4` a 1 GB database runs Render's own 0 / 128 / 80 MB instead, read from a live 1 GB Render database; 5 GB and 10 GB are unchanged, and Render's values there are unread ([w6/200](../../blocked/200.md)).
- **Local reproduction.** On an ext4 image whose `df` matches production's, a 1 GB database held 840–860 MB of incompressible rows before a write failed, against 450 MB with the old values, and a 5 GB one 4,600 MB.
- **Every run PANICked anyway.** All 13 local runs PANICked once the data had taken the filesystem's last block, under every set of values. The PANIC came from an autovacuum worker or the checkpointer creating a WAL segment, or from a checkpoint writing `pg_logical/replorigin_checkpoint.tmp`. Crash recovery came back in 3.
- **So the old clause cannot be met by WAL sizes alone.** The definition of done said "neither PANICs on that bulk write … and the server keeps serving reads". That holds only while WAL has a filesystem of its own, so the clause is amended above to record the outcome. Render's own page says a database past its limit "becomes unhealthy" and is suspended, which w6/m730 and w6/199 implement. The stricter variant is [w6/201](../../done/201.md), deferred to [FUTURE-MAYBE](../../../FUTURE-MAYBE.md) on 2026-12-01.

## Pin check and the 5 GB run (2026-12-01, `/loopx w6`)

- **Gate.** Production pin `fe6c44514c5c` (`b09178fd07`) carries `1ad83c1241` (`git merge-base --is-ancestor`), so the parked gate cleared.
- **Why only the 5 GB part ran.** The pin does not carry w6/200's `a50c119bf4`, which moved a 1 GB database to Render's 0 / 128 / 80 MB. Production therefore still runs t001's 64 / 48 MB at 1 GB, and a 1 GB fill on it would verify values main no longer ships. `a50c119bf4` leaves 5 GB at 0 / 320 / 80 MB (`max(128, 5 × 64)`; `min_wal_size` 80 MB before and after) and 10 GB at 512 MB / 1 GB / 80 MB, so the 5 GB part verifies what main ships.
- **Amendment (basis: Render parity, ADR008).** The 1 GB figure in the goal and the definition of done becomes ~77%. The ~85% came from t001's own 64 / 48 MB recommendation. Main now runs Render's values, read from a live Render database (w6/200), and they held 770 MB in the local harness ([ADR009 § WAL follows the storage size](../../../../docs/ADR009-postgresql-management.md#wal-follows-the-storage-size-w6m735)).
- **Result.** Details are in [t004 § Result](done/t004.md#result-the-5-gb-part-2026-12-01-pin-fe6c44514c5c).
  - A 5 GB database (disposable) read 0 / 320MB / 80MB and held 4,410 MiB (86%) before a write failed with `No space left on device`, with `pg_wal` at 320 MiB.
  - It served reads with no restart for 5 minutes. w6/m730 then suspended it, and the hibernation's shutdown checkpoint PANICked.
  - A second 5 GB database (disposable) archived a 1,000 MiB bulk write with `failed_count` 0. It read 512MB / 1GB / 80MB within 3 s of an online 5 → 10 GB increase, and its next base backup completed.
- **Found.** A storage increase on a resumed database whose volume was not mounted yet left it unable to mount: the CSI's offline `resize2fs` needs an `e2fsck -f` first. Filed as [w6/204](../../done/204.md).
- **Remaining gate:** ``pin must carry `a50c119bf4` ``. Then a worker runs t004's Free 1 GB part, followed by t005, t006 and t008. No user action is needed.

## Unblock (2026-12-01, `/loopx w6`)

- **Affected:** w6/m735 t004 (Free 1 GB part), then t005, t006, t008.
- **Source: verified evidence.** The newest `chore(deploy): pin platform images to <sha>` on `origin/main` (`af993e3081`) pins `78f2b678a0b3`, and `git merge-base --is-ancestor a50c119bf4 78f2b678a0b3` succeeds, so production runs Render's 0 / 128 / 80 MB at 1 GB. The gate ``pin must carry `a50c119bf4` `` holds; no other gate remains.
- **Next:** a worker runs t004's Free 1 GB part as the QA user in `bex-canary` (a database the run creates and deletes, disposable): `SHOW` reads 0 / 128MB / 80MB, and it holds at least ~77% of its size in incompressible rows before a write fails, with what PostgreSQL does next recorded. Then t005, t006 and t008. w6/m730 already confirmed on this pin that a full 1 GB database that crashes reads `unavailable` + `POSTGRES_STORAGE_FULL_UNAVAILABLE` and comes back with a 5 GB increase, so that is not repeated.

## Closeout (2026-12-01, `/loopx w6`)

The definition of done holds on production:

- **Capacity.** A Free 1 GB database (disposable, pin `78f2b678a0b3`) held 760 MiB, 797 MB, before a write failed with `No space left on device`. That is 74% of the 1 GiB bound by committed bytes, 78% by table size, and 80% on the local harness's basis (1,000,000-byte rows over 1,000 MB), whose 770 MB set the ~77% target. Before this milestone a Free database failed at ~400 MB. A 5 GB database held 4,410 MiB (86%, pin `fe6c44514c5c`).
- **What followed.** Each stayed up for 5 minutes, failing writes and serving reads, and then PANICked at a checkpoint writing `pg_logical/replorigin_checkpoint.tmp`. The 5 GB one PANICked at the hibernation that suspended it. The 1 GB one PANICked at its timed checkpoint and stayed down, reading `unavailable` with `POSTGRES_STORAGE_FULL_UNAVAILABLE` (w6/m730 showed a paid 1 GB database in that state come back with a 5 GB increase). It was never suspended, filed as [w6/205](../../blocked/205.md).
- **Settings.** `SHOW` read 0 / 128MB / 80MB at 1 GB, 0 / 320MB / 80MB at 5 GB, and 512MB / 1GB / 80MB after an online 5 → 10 GB increase.
- **Archive.** `failed_count` stayed 0 through a 1,000 MiB write, and the next base backup completed.
- **Tests and docs.** `TestWALFollowsTheStorageSize` and `TestDeclaredWALSizesGiveWayToTheStorages` (operator), and the REST and MCP refusal tests (backend), pass. ADR009 § WAL follows the storage size and § A full database is suspended, and ADR018's Storage capacity row, state the settings and these figures.

