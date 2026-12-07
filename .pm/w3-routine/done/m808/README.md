# w3-routine · m808 — After `CREATE EXTENSION pg_duckdb`, the rest of the transaction keeps its own `search_path`

**Worker:** worker3 **Goal:** on PostgreSQL 16, 17 and 18, `CREATE EXTENSION pg_duckdb; CREATE TABLE t (x int);` in one transaction succeeds for the database's own user with `t` landing in `public` (and any custom session `search_path` preserved across the transaction), gated on both architectures and accepted on production. **Status:** done (2026-12-07; all 6 tasks complete, accepted on production pin `3709f51a9c45`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Patch `pg_duckdb--1.0.0.sql` to `SET LOCAL` in the operand Dockerfile and gate it in `check.sh` (Ship 1) — **DONE** | 45m | — |
| [t002](done/t002.md) | Adopt published 16–18 operand digests in `bexOperandImages`, update CNPG test and ADR092/ADR018 (Ship 2) — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Production rollout health and live acceptance on PostgreSQL 16, 17 and 18 — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 25m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 15m | t004, t005 |

Total: **6 tasks, ~3h00m**.

## Definition of done

1. **`deploy/pg-operand/` recipe and gate:** `deploy/pg-operand/Dockerfile` rewrites the three non-`LOCAL` `search_path` statements in `pg_duckdb--1.0.0.sql` to `SET LOCAL` (with build-time assertions that no bare `SET`/`RESET search_path;` remains in `pg_duckdb*.sql` and upstream `pg_duckdb.so`/`libduckdb.so` remain untouched). `deploy/pg-operand/check.sh` verifies on every major carrying `pg_duckdb` (16, 17, 18) that as the database's own user: (a) `CREATE EXTENSION pg_duckdb; CREATE TABLE t (x int);` in one transaction (`psql -c` and `BEGIN … COMMIT`) succeeds and `t` lands in `public`, (b) a custom `SET search_path = custom, public;` survives both inside the transaction and after `COMMIT`, and (c) `CREATE EXTENSION IF NOT EXISTS pg_duckdb; CREATE TABLE …` in one transaction succeeds. `pg-operand-image.yml` passes natively on arm64 and amd64 and publishes signed digests for 16, 17 and 18.
2. **Operator adopted and qualified:** `bexOperandImages` (`lego/operator/internal/controller/database_operand.go`) pins the published 16, 17 and 18 digests with a recorded rollback (ADR060 D7, ADR092 D4), `TestApplicationDatabaseExtensionsOnCNPG` (`verifyDuckdb`) exercises `CREATE EXTENSION pg_duckdb; CREATE TABLE …` in one transaction, and `make test` / `make lint` pass.
3. **Production rollout and acceptance:** after production's pin carries Ship 2, every operator-managed 16–18 cluster has restarted once cleanly onto the new digests (recorded in ADR092 D4); in `bex-canary` on disposable Free databases for 16, 17 and 18 (deleted afterwards, 404), the database's own user runs `CREATE EXTENSION pg_duckdb; CREATE TABLE t (x int);` in one transaction through `bex psql` and `render psql` and the table lands in `public` (with custom `search_path` preserved).
4. **Docs in sync:** `deploy/pg-operand/README.md`, `docs/ADR092-postgres-extension-supply.md` (D1 and D4 rollout record) and `docs/ADR018/managed-postgres.md` reflect the fix and adopted digests.

## What triage found (2026-12-06, `/loopx w3-routine`, at `798c5813be`)

- **Reproduced and isolated:** on the adopted PG 18 operand (`18.7-postgres-be5cdbda37…@sha256:44751711…`, `pg_duckdb` 1.1.1) and confirmed identical SQL on PG 16 (`@sha256:7aee678c…`) and upstream `duckdb/pg_duckdb` `main`, `BEGIN; CREATE EXTENSION pg_duckdb; SHOW search_path; CREATE TABLE t (x int);` answers `pg_catalog, pg_temp` and fails with `permission denied for schema pg_catalog` as owner — and also fails with `permission denied to create "pg_catalog.t"` as superuser on vanilla PostgreSQL with `local_preload_libraries` empty. So `pgextwlist` is **not** the cause.
- **Root cause in `pg_duckdb--1.0.0.sql`:** PostgreSQL's `execute_extension_script()` saves `search_path` via `GUC_ACTION_SAVE` at `save_nestlevel`, which restores the caller's `search_path` on exit unless the script issues a non-`LOCAL` `SET` or `RESET`. `pg_duckdb--1.0.0.sql` runs `SET search_path = pg_catalog, pg_temp;` (line 16), `SET search_path TO duckdb, pg_catalog, pg_temp;` (line 79), `RESET search_path;` (line 187), and later `SET LOCAL search_path = pg_catalog, pg_temp;` inside a UTF-8 check `DO` block (line 1129). The non-`LOCAL` statements promote the stack entry from `GUC_SAVE` to `GUC_SET`, and line 1129 transitions it to `GUC_SET_LOCAL`. On exit, `pg_catalog, pg_temp` leaks to the rest of the caller's transaction, and line 187's `RESET search_path;` also clobbers any custom session `search_path` back to `"$user", public` after `COMMIT`. No issue has been opened on `duckdb/pg_duckdb` for this yet.
- **Fix verified on PG 18:** rewriting lines 16, 79 and 187 of `pg_duckdb--1.0.0.sql` in `deploy/pg-operand/Dockerfile`'s `duckdb` stage to `SET LOCAL search_path = pg_catalog, pg_temp;`, `SET LOCAL search_path TO duckdb, pg_catalog, pg_temp;` and `SET LOCAL search_path = @extschema@, pg_temp;` keeps the GUC entry in `GUC_SAVE`. Verified on the PG 18 operand: multi-statement `psql -c` creates `public.t`, custom `SET search_path = custom, public` survives inside `BEGIN … COMMIT` and after `COMMIT`, `duckdb_unresolved_type_hash_ops` still lands in `public`, forced DuckDB execution returns `60`, and `CREATE EXTENSION IF NOT EXISTS pg_duckdb; CREATE TABLE t2 (x int);` succeeds.
- **Why promoted:** `w3-routine/188` itself estimates `~2h` and the delivery spans two coordinated ships (operand recipe/gate publishing signed multi-arch digests via `pg-operand-image.yml`, then digest adoption in `bexOperandImages` with a rolling restart of managed 16–18 clusters and CNPG qualification) plus production rollout verification and live acceptance on 16, 17 and 18.

## Ship order

1. **Ship 1 (t001):** patch `pg_duckdb--1.0.0.sql` in `deploy/pg-operand/Dockerfile`, add single-transaction `search_path` checks to `deploy/pg-operand/check.sh`, add a unit test in `deploy/pg-operand/operand_test.py` and document in `deploy/pg-operand/README.md`. Verify locally on arm64 (failing on the unpatched image, passing on the patched image) and push to trigger `pg-operand-image.yml`.
2. **Wait for `pg-operand-image.yml`:** confirm arm64 and native amd64 gates pass and signed digests are published for PG 16, 17 and 18.
3. **Ship 2 (t002):** adopt the published 16–18 digests in `bexOperandImages`, add the single-transaction check to `database_extensions_cnpg_test.go`, qualify, and update ADR092 and ADR018.
4. **Park on production pin if needed, then accept (t003–t006):** once production's pin carries Ship 2, confirm every operator-managed 16–18 cluster restarted once cleanly (record in ADR092 D4), run live acceptance on 16, 17 and 18 in `bex-canary`, finish Simplify, Test coverage and Closeout.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/188](../188.md), filed by w3-routine/m748 on 2026-12-03 and promoted 2026-12-06 by `/loopx w3-routine`.
- **Goal linkage:** managed Postgres is item 4 of the V0 roadmap (`.pm/GOAL.md`) and a core Render parity surface ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR092](../../../../docs/ADR092-postgres-extension-supply.md)).
- **Expected outcome:** migrations that run `CREATE EXTENSION pg_duckdb` and create tables in the same transaction succeed on PostgreSQL 16, 17 and 18 with tables landing in the caller's active `search_path` instead of failing with `permission denied for schema pg_catalog`.
- **Why now:** the bug hits any single-transaction migration enabling `pg_duckdb` on every major that offers it, the root cause is a 3-line SQL patch in `deploy/pg-operand/Dockerfile` requiring no from-source build, and gating it now protects future `pg_duckdb` bumps (including `w3-routine/187` on PG 19).
- **Render parity task omitted:** this milestone changes no REST, GraphQL, MCP or dashboard UI surface (Render has no API or UI operation for `CREATE EXTENSION`); SQL and native-client (`bex psql` / `render psql`) parity are verified directly in t001–t003.

## Unblock record (2026-12-07)

- **Affected IDs:** `w3-routine/m808`, `w3-routine/m808/t003`.
- **Source:** verified evidence — newest production pin `f8756baf95` (`chore(deploy): pin platform images to 3709f51a9c45`, 2026-12-07 02:26:10Z) carries Ship 2 (`34b1483449`), confirmed via `git merge-base --is-ancestor 34b1483449 3709f51a9c45`.
- **Next steps:** execute t003 (verify operator-managed 16–18 clusters restarted once cleanly onto the `87830964c5` digests, record in ADR092 D4, run live `bex psql` / `render psql` acceptance on disposable Free 16, 17 and 18 databases in `bex-canary`), then finish t004 (Simplify), t005 (Test coverage) and t006 (Closeout).
