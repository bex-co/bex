# w3 · m748 — PostgreSQL 19 for new databases, as on Render: created on every surface, 18 stays the default, and no in-place upgrade to 19 yet

**Worker:** worker3 **Goal:** a new managed Postgres can be created on PostgreSQL 19 through REST, GraphQL, MCP, the dashboard and a Blueprint, on a bex operand image built for it; a create with no version still gets 18; and an upgrade of an existing database to 19 is refused by name on every surface, as Render refuses it today. **Status:** todo (t001's recipe and t002's tables shipped; the 19 image, rebuilt without `pg_duckdb`, awaits its `pg-operand-image.yml` run, then adoption)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A bex operand image for PostgreSQL 19: the matrix entry, the extensions Render lists for 19, both architectures gated | 90m | — |
| [t002](t002.md) | Operator: 19 in the operand, export and archive tables, the CRD enum and the extension admission | 60m | t001 |
| [t003](t003.md) | bex-api: create on 19 over REST, GraphQL, MCP and a Blueprint; 18 stays the default; an in-place upgrade to 19 is refused by name | 60m | t002 |
| [t004](t004.md) | Dashboard: the version picker offers 19 with 18 preselected, and the upgrade page stops at 18 | 45m | t003 |
| [t005](t005.md) | Live proof on dev-3: a Free and a paid 19 through connect, pooler, replica, backup and restore, export and import, admin apps and metrics | 90m | t003 |
| [t006](t006.md) | Ledgers and docs: ADR018's Postgres rows, ADR009, the changelog row, the `bex-postgres` skill, and the Blueprint check accepts 19 | 40m | t004, t005 |
| [t007](t007.md) | Render parity — version 19 on REST, GraphQL, MCP, the dashboard and a Blueprint against Render's three statements | 30m | t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 15m | t008, t009 |

## Definition of done

1. A `19.x-postgres-<commit>` operand image is published for arm64 and amd64 and adopted in `bexOperandImages`, with ADR092 listing what 19 admits and what it holds out.
2. On dev-3, a Free and a paid database created with version 19 answer `SELECT version()` with 19.x over the internal and external URLs, and the paid one passes the pooler, read replica, backup and recover-to-new, export and import, admin apps, metrics and extension checks of t005, each result recorded here.
3. A create with no version reads 18 on REST, GraphQL, MCP and the dashboard.
4. An in-place upgrade to 19 answers one named refusal on REST `PATCH /v1/postgres/{id}`, GraphQL `updateDatabaseVersion`, MCP `update_postgres`, a Blueprint and the dashboard, and writes nothing.
5. On production, once the pin carries this milestone, a disposable 19 database created in one of bex's own fixture workspaces reaches `available`, answers `SELECT version()` with 19.x and is deleted; its evidence is recorded here.
6. ADR018 § Managed Postgres, ADR009, ADR092, the changelog and docs-pages ledgers and the `bex-postgres` skill state 13–19 with 18 the default.

## Progress

**2026-12-03, first and second ship: the recipe and the operator's tables.** Nothing changes for a tenant yet: bex-api still refuses 19 (t003).

- **t001, the recipe.** `deploy/pg-operand/matrix.json` has a `19` entry, and [ADR092 § D1, PostgreSQL 19](../../../docs/ADR092-postgres-extension-supply.md#d1--one-bex-built-operand-image-per-major) lists what it admits and holds out.
  - Base `ghcr.io/cloudnative-pg/postgresql:19.0-system-bookworm@sha256:1fce13cd…`, PostgreSQL 19.0. Upstream publishes 19 for bookworm as well as trixie (the filing left that unchecked); bookworm keeps 19 on the distribution of 13–18.
  - 31 names: 18's list less `pg_duckdb`, each with a `postgresql-19-*` package for both architectures in PGDG's `bookworm-pgdg` suite.
  - No TimescaleDB: PGDG builds none for 19 and Render's table says "Currently not available for PostgreSQL 19".
  - **No `pg_duckdb`, found here.** The first ship's recipe carried pg_duckdb 1.2.2, upstream's only build for 19, and `pg-operand-image.yml` run 47169268162 published it gated on both architectures (`19.0-postgres-e2feafa6ad…@sha256:21576abdb58b…`). It is not adopted: on real CloudNativePG, `TestApplicationDatabaseExtensionsOnCNPG/PG19` failed, because after one query through DuckDB every read of `pg_stat_statements` that returns texts fails with `invalid byte sequence for encoding "UTF8"` under `pg_stat_statements.track = all`, which bex sets on every cluster. 18 with pg_duckdb 1.1.1 reads back fine. The second ship takes it out of the 19 recipe and the operator's 19 projection; `w3/187` owns bringing it back.
  - The recipe without it passed `check.sh` locally on arm64 at 256 MiB (`upgrade_source=PASS`, 31 `owner_restore_<extension>=PASS`), and with `track = all` the owner created and used all 31 and read every statement text.
  - **Still open:** the second ship's push starts `pg-operand-image.yml` again. Its run id and the published 19 digest are recorded here once both gates pass, and adopted in `bexOperandImages` (t002).
- **t002, the tables, without the adoption.** The CRD enum, `cnpgExportImages` (upstream's 19.0 bookworm image, which serves a 19 until the bex digest is adopted), `dbArchiveMajors`, the allowlist and the preload are in.
  - The export client was already the source's own major; only the fallback for a database of unknown major named a literal 18, and it now names the default major.
  - CloudNativePG 1.30.1 on the local mock cluster ran a throwaway Cluster on the 19.0 base to `Cluster in healthy state` in 78 s, answering `PostgreSQL 19.0` (`server_version_num` 190000); its namespace is deleted.
- **Also found on dev-3, on 18 as well:** after `CREATE EXTENSION pg_duckdb`, the rest of the transaction runs with `search_path = pg_catalog, pg_temp` (`w3/188`).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3`, 2026-12-02, item 3, filed by `/pmx 1,2,3,4 to w3`. Render's side, read 2026-12-02: the changelog entry "PostgreSQL 19 is available for new Render Postgres databases" (tagged New); postgresql-creating-connecting ("Major versions 13 through 19 are available for all new instances"); postgresql-upgrading; postgresql-extensions; and the `render.yaml` schema's `postgresMajorVersion` enum, which gained `"19"`. bex's side: `supportedPostgresVersions` ends at 18 (`lego/backend/internal/postgres/service.go:49`), as do the CRD enum and the dashboard's list.
- **Goal linkage:** managed Postgres is item 4 of the V0 roadmap (`.pm/GOAL.md`) and one of the parity cores [ADR018](../../../docs/ADR018-render-parity.md)'s headline names; [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** someone moving from Render with `postgresMajorVersion: "19"` in `render.yaml`, or choosing 19 in the create form, gets a 19 database instead of a refusal listing 13–18.
- **Why now:** Render announced it on 2026-12-02 and its Blueprint schema accepts `"19"` since the same day, so a file Render accepts is refused by bex from that day on. `w3/m746` re-pins that schema and needs this owner for its interim refusal.
- **Render parity task included:** the change is on REST, GraphQL, MCP, the dashboard and Blueprints.

## Notes / risks

- **Render's own limits are copied, not improved on:** 18 stays the default, there is no in-place upgrade to 19, logical replication is enabled on request as for every major, and TimescaleDB is not offered on 19 (bex offers it on no major).
- Render's public OpenAPI still lists `postgresVersion` as `11`–`18` (2026-12-02), behind its own changelog, docs and Blueprint schema. t003 adds a dated, 19-only allowlist entry to the conformance test.
- PGDG packages for a new major can lag. t001 admits only extensions that Render lists for 19 and that have a 19 package, and ADR092 names the rest.
- `logicalExportClientVersion` is `"18"` today; an 18 `pg_dump` cannot dump a 19 server. t002 owns it.
- Item 5 of the definition of done needs a production pin that carries the milestone. A worker that reaches it before the deploy parks the milestone with ``pin must carry `<sha>` `` as `.claude/skills/pm/SKILL.md` describes.
