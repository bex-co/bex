# w3 · m806 — `pg_similarity` on PostgreSQL 16–19, as Render's extension table now lists it

**Worker:** worker3 **Goal:** managed PostgreSQL 16, 17, 18 and 19 carry `pg_similarity` in their bex operand images and admit it for the database owner, `pg_similarity` no longer blocks in-place upgrades to 16–18, and every document and Render parity ledger reflects the actual supported majors. **Status:** blocked (t001–t003 done; t004 waits for production pin carrying `90fdfd3006`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Operand recipe, PG 19 source-build verification, allowlist and upgrade-blocker alignment (Ship 1) — **DONE** | 60m | — |
| [t002](done/t002.md) | Adopt published 16–19 operand digests and qualify on CloudNativePG (Ship 2) — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Update ADR092, ADR009, ADR018 and docs-pages ledgers — **DONE** | 30m | t002 |
| [t004](t004.md) | Production rollout health and live acceptance on PostgreSQL 16–19 | 45m | t002 |
| [t005](t005.md) | Render parity — extensions catalog, upgrade surfaces and native clients | 25m | t003, t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

Total: **8 tasks, ~4h45m**.

## Definition of done

1. **`deploy/pg-operand/matrix.json` and published operand images:** PostgreSQL 16, 17 and 18 carry PGDG `postgresql-<major>-similarity` (`1.0-9.pgdg12+2`) and admit `pg_similarity`; PostgreSQL 19 carries `pg_similarity` (built from pinned `eulerto/pg_similarity` if PGDG still lacks `postgresql-19-similarity` and its regression suite + `check.sh` pass on both architectures, or ADR018 § Managed Postgres + ADR092 record the exact failure and leave 19 out without blocking 16–18). `pg-operand-image.yml` gates every updated major on arm64 and natively on amd64 (`owner_restore_pg_similarity=PASS`) and publishes signed digests.
2. **Operator and backend adopted:** `bexOperandImages` pins the published digests, `admittedExtensions` admits `pg_similarity` on 13–18 (and 19 if carried), `upgradeBlockingExtensions` no longer blocks in-place upgrades to 16–18 on `pg_similarity`, and `TestPGExtensionAllowlistMatchesTheImageGate`, `TestAllowlistIsRendersUntrustedListPerMajor`, `TestUpgradeBlockingExtensionsMatchTheOperands` and `TestAnExistingDatabaseMovesOntoTheOperandOnCNPG` (with `verifySimilarity` exercising 16+) pass.
3. **Production rollout and acceptance:** after production's pin carries the adoption, every operator-managed 16–19 cluster has restarted once cleanly onto the new digests (recorded in ADR092 D4); in `bex-canary` on disposable Free databases (deleted afterwards, 404), the ordinary owner runs `CREATE EXTENSION pg_similarity;` and similarity queries (`lev()`, `~==`, `gin_similarity_ops`) on 16, 17, 18 (and 19 if carried) through both native clients (`bex psql` and `render psql`), GraphQL `databaseExtensions` reports `blocksUpgradeDatabase: false` for `pg_similarity` on 15, and a 15 → 18 in-place upgrade with `pg_similarity` installed succeeds cleanly without dropping it.
4. **Docs and ledgers in sync:** ADR092, ADR009, ADR018 § Managed Postgres (and gap-backlog if applicable), `docs/render-artifacts/docs-pages.md` (`postgresql-extensions` row) and `docs/render-artifacts/postgres-version-upgrade.md` match the shipped majors and drop the outdated claim that PGDG/upstream lack 16+.

## What triage found (2026-12-06, `/loopx w3`, at `8913b1209c`)

- **Render's contract still lists `pg_similarity` with no version cap:** `https://render.com/docs/postgresql-extensions` (read live 2026-12-06) lists `pg_similarity` (`https://github.com/eulerto/pg_similarity`) in the PostgreSQL 13+ table with an empty note, identical to extensions offered on every supported major (13 through 19).
- **PGDG already ships 16, 17 and 18 for both architectures:** `https://apt.postgresql.org/pub/repos/apt/dists/bookworm-pgdg/main/binary-{amd64,arm64}/Packages.gz` (read 2026-12-06) publishes `postgresql-16-similarity`, `postgresql-17-similarity` and `postgresql-18-similarity`, all at `1.0-9.pgdg12+2`, matching 13–15. ADR009:622's statement that "PGDG has no package for them" is outdated.
- **PostgreSQL 19 needs a build check:** neither `bookworm-pgdg`, `bookworm-pgdg-testing` nor `trixie-pgdg` has `postgresql-19-similarity` yet. However, upstream `eulerto/pg_similarity` `master` (`3a3ac5f5aaadce22d0dc303475f73ba90dfcd7a6`, 2026-11-23) has merged PostgreSQL 19 fixes (PR #45 "PostgreSQL 19 fixes", PR #46 "PG19 compatibility: hamming: use uint8 instead of bits8 for VARBITS pointers"). It is a pure-C PGXS extension (`default_version = '1.0'`, `relocatable = true`, not `trusted`, `REGRESS = test1..test5`, zero extra libraries, no `shared_preload_libraries`). t001 tests building it from that pinned commit against PG 19 (or uses PGDG if it appeared) and gates it with `check.sh`.
- **Why promoted:** `w3/183` itself estimated ~2h and the actual work spans two coordinated ships (recipe/publish then digest adoption with rolling restart of managed 16–19 clusters), operator allowlist + backend upgrade-blocker changes (removing `pg_similarity` from `upgradeBlockingExtensions`), CNPG qualification tests, production rollout + live acceptance (including a 15 → 18 upgrade with `pg_similarity` installed), and ADR/ledger updates.

## Ship order

1. **Ship 1 (t001):** update `deploy/pg-operand/` (`matrix.json`, `Dockerfile` if PG 19 builds from source, `README.md`, `operand_test.py`), `admittedExtensions` (`database_operand.go`), `upgradeBlockingExtensions` (`upgrade_run.go`), and their unit tests so `TestPGExtensionAllowlistMatchesTheImageGate` and `TestUpgradeBlockingExtensionsMatchTheOperands` stay green. Keep `verifySimilarity`'s `major >= 16` check unchanged until Ship 2 pins the new digests so `cnpg-operator-qualify.yml` stays green while `pg-operand-image.yml` builds and publishes.
2. **Wait for `pg-operand-image.yml`:** confirm arm64 and native amd64 gates pass (`owner_restore_pg_similarity=PASS` on 16, 17, 18 and 19) and signed digests are published to GHCR.
3. **Ship 2 (t002, t003, t006, t007):** pin the published digests in `bexOperandImages` (`database_operand.go`), update `verifySimilarity` (`database_extensions_cnpg_test.go`) and `.github/workflows/cnpg-operator-qualify.yml`, qualify on CloudNativePG, and update ADR092/ADR009/ADR018/ledgers.
4. **Park on production pin if needed, then accept (t004, t005, t008):** once production's pin carries Ship 2, verify every operator-managed 16–19 cluster restarted once cleanly (record in ADR092 D4), walk 16–19 and a 15 → 18 upgrade with `pg_similarity` installed in `bex-canary`, finish Render parity, and close out.

## Source + Goal linkage

- **Source:** inbox note [w3/183](../../done/183.md), filed by w3/m746 t006 on 2026-12-03 from `render.com/docs/postgresql-extensions` (hash `28ce94ebbf39`) and promoted 2026-12-06 by `/loopx w3`.
- **Goal linkage:** managed Postgres is item 4 of the V0 roadmap (`.pm/GOAL.md`) and a core Render parity surface ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md), [ADR092](../../../../docs/ADR092-postgres-extension-supply.md)).
- **Expected outcome:** owners on PostgreSQL 16–19 can `CREATE EXTENSION pg_similarity` and run similarity queries as on Render, and databases on 13–15 with `pg_similarity` installed can upgrade in place to 18 without dropping the extension first.
- **Why now:** Render removed the "not available for PostgreSQL 16 or later" note on 2026-12-03, PGDG already provides `postgresql-{16,17,18}-similarity` for both architectures, and upstream has merged PG 19 compatibility — closing this gap removes both the extension divergence and an unnecessary upgrade blocker.
- **Render parity task included:** tenant-visible across SQL/native clients, GraphQL `databaseExtensions.blocksUpgradeDatabase`, REST/GraphQL/MCP version upgrades, and Blueprints.
