# w3 · m748 — PostgreSQL 19 for new databases, as on Render: created on every surface, 18 stays the default, and no in-place upgrade to 19 yet

**Worker:** worker3 **Goal:** a new managed Postgres can be created on PostgreSQL 19 through REST, GraphQL, MCP, the dashboard and a Blueprint, on a bex operand image built for it; a create with no version still gets 18; and an upgrade of an existing database to 19 is refused by name on every surface, as Render refuses it today. **Status:** blocked (pin must carry `d5284ca7c0`: once production runs it, a worker creates a disposable Free database on version 19 in `bex-canary`, waits for `available`, reads `SELECT version()` (19.x) over the external URL, checks the preloads, `CREATE EXTENSION postgis`, the refused `pg_duckdb`, Top Queries and the refused upgrade of a disposable Free 18 to 19, deletes both (404) and records it (DoD 5, README § Production walk). Then your decision, `/unblock w3`, for what DoD 2 asks of a paid 19 and the local cluster cannot run (a backup and recover-to-new, an export and its import, pgAdmin). A: let a worker create one disposable `basic-256mb` 19 in `bex-canary` for about an hour (a few cents, no plan or payment change), walk the three and delete it and its copy. B: accept the checks made on disposable kind clusters for them, and DoD 2 says so. Then t010; t001–t009 are done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A bex operand image for PostgreSQL 19: the matrix entry, the extensions Render lists for 19, both architectures gated — **DONE** | 90m | — |
| [t002](done/t002.md) | Operator: 19 in the operand, export and archive tables, the CRD enum and the extension admission — **DONE** | 60m | t001 |
| [t003](done/t003.md) | bex-api: create on 19 over REST, GraphQL, MCP and a Blueprint; 18 stays the default; an in-place upgrade to 19 is refused by name — **DONE** | 60m | t002 |
| [t004](done/t004.md) | Dashboard: the version picker offers 19 with 18 preselected, and the upgrade page stops at 18 — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Live proof on dev-3: a Free and a paid 19 through connect, pooler, replica, backup and restore, export and import, admin apps and metrics — **DONE** | 90m | t003 |
| [t006](done/t006.md) | Ledgers and docs: ADR018's Postgres rows, ADR009, the changelog row, the `bex-postgres` skill, and the Blueprint check accepts 19 — **DONE** | 40m | t004, t005 |
| [t007](done/t007.md) | Render parity — version 19 on REST, GraphQL, MCP, the dashboard and a Blueprint against Render's three statements — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](t010.md) | Closeout | 15m | t008, t009 |

## Definition of done

1. A `19.x-postgres-<commit>` operand image is published for arm64 and amd64 and adopted in `bexOperandImages`, with ADR092 listing what 19 admits and what it holds out.
2. On dev-3, a Free and a paid database created with version 19 answer `SELECT version()` with 19.x over the internal and external URLs, and the paid one passes the pooler, read replica, backup and recover-to-new, export and import, admin apps, metrics and extension checks of t005, each result recorded here.
3. A create with no version reads 18 on REST, GraphQL, MCP and the dashboard.
4. An in-place upgrade to 19 answers one named refusal on REST `PATCH /v1/postgres/{id}`, GraphQL `updateDatabaseVersion`, MCP `update_postgres`, a Blueprint and the dashboard, and writes nothing.
5. On production, once the pin carries this milestone, a disposable 19 database created in one of bex's own fixture workspaces reaches `available`, answers `SELECT version()` with 19.x and is deleted; its evidence is recorded here.
6. ADR018 § Managed Postgres, ADR009, ADR092, the changelog and docs-pages ledgers and the `bex-postgres` skill state 13–19 with 18 the default.

## Results (2026-12-03)

Each task file has its own result. In short:

- **The image (t001):** `ghcr.io/bex-co/bex-operator:19.0-postgres-818bc30a95…@sha256:0997ea11f60a85f082a4ca2e2cd8c763a5b5728f238fe5673fd08e5cefcd8605`, from `pg-operand-image.yml` run 47182854656, gated on arm64 and natively on amd64. PostgreSQL 19.0 on CloudNativePG's bookworm base, with 18's extension list less `pg_duckdb`, and no TimescaleDB ([ADR092 § D1, PostgreSQL 19](../../../../docs/ADR092-postgres-extension-supply.md#d1--one-bex-built-operand-image-per-major)).
- **`pg_duckdb` is held out of 19, found here.** The first image (run 47169268162) carried pg_duckdb 1.2.2, upstream's only release for 19, passed the gate on both architectures and was never adopted: on real CloudNativePG, one query through DuckDB left `pg_stat_statements` unreadable for the whole database under `pg_stat_statements.track = all`, which bex sets on every cluster. `818bc30a95` took it out of the recipe and the operator's 19 projection; `w3/187` owns bringing it back.
- **The operator (t002):** `bexOperandImages` pins that digest. A 19 preloads `pg_stat_statements`, `pg_ivm` and `pgaudit`, with `pgextwlist` as its connection preload. An unversioned Database still runs 18.
- **bex-api (t003):** create on 19 over REST, GraphQL, MCP and a Blueprint; 18 when no version is named; an in-place upgrade to 19 refused in one sentence everywhere. The REST request gate, which held a create to Render's pinned `postgresVersion` enum, accepts 19, and three allowlist entries excuse `version: "19"` in responses until Render's OpenAPI lists it.
- **The dashboard (t004):** the picker lists 19 above 18 with 18 preselected; its "Default (latest)" entry is gone, as Render's form has none.
- **Follow-ups filed:** `w3/186` (Render's per-version warning in the create form), `w3/187` (`pg_duckdb` on 19) and `w3/188` (`search_path` after `CREATE EXTENSION pg_duckdb`, on 18 as well).

## Local walk (2026-12-03, t005)

On dev-3 (the local mock cluster, arm64, CloudNativePG 1.30.1), with `bex-operator:dev` built from the tree by `bash scripts/mock-cluster.sh operator` and bex-api built from the tree by `bash scripts/dev-env.sh 3 up`, in a workspace created for the walk (disposable), with every database created for it (disposable). SQL ran inside the instance Pod, as the database's own user over TCP to the internal host (`<id>-rw`) unless noted. The walk began while 19 still ran the upstream base and continued on the first operand build; the last row is on the adopted digest.

| Step | Result |
| --- | --- |
| Create a Free 19 (REST), a paid 19 (GraphQL `createDatabase`, `basic-1gb`, 10 GB), a paid 19 from the dashboard's form (`basic-256mb`), and a paid database with no version (MCP `create_postgres`) | Each reached `available`. The three 19s answer `version: "19"` and run PostgreSQL 19.0; the unversioned one answers `18` and runs 18.7. A dry-run create with no version answers `18` on REST and GraphQL, and an MCP create with `version: 19` (a number) answers `"19"`. |
| `SELECT version()` over the internal URL, TLS 1.2 and 1.3 | `PostgreSQL 19.0 (Debian 19.0-2.pgdg12+1)` on the Free and the paid 19, with `TLSv1.2 ECDHE-ECDSA-AES128-GCM-SHA256` and `TLSv1.3 TLS_AES_256_GCM_SHA384` when the client pins each protocol; the owner is not a superuser. |
| Pooler | `pooler: true` gave an `active` Pooler (PgBouncer 1.25.2); the owner's query through `<id>-pooler` answered 19.0 and read its row. |
| Read replica | `readReplicas: [{name: r1}]` gave a replica cluster on 19.0, `pg_is_in_recovery() = true`, reading the row written on the primary, directly and through the replica's own pooler; REST lists it. |
| Metrics | REST `/v1/metrics/cpu`, `memory` and `disk-usage` answer 200 with points for the 19. `active-connections` answers an empty list for the 19 and for the 18 alike (the local Prometheus does not scrape the instance Pods). CloudNativePG's exporter inside the 19 Pod reports `cnpg_collector_last_collection_error 0`, `cnpg_collector_postgres_version{full="19.0"}` and 83 metric families (74 on the 18; the nine more are the replica's `pg_stat_replication`). |
| Admin apps | `deployPostgresAdminApp(app: "pghero")` started PgHero 4.1.0 against the paid 19; its Overview, Queries, Space, Connections and Maintenance pages answer 200 with no PostgreSQL error. pgAdmin answers `SECRETS_UNAVAILABLE` on dev-3 for any database (no secret store), so it is walked on production. |
| In-place upgrade of the 18 database to 19 | Refused, with nothing written (generation and `spec.version` unchanged, no run recorded), in one sentence on every surface: "PostgreSQL 18 cannot be upgraded in place to 19 yet: in-place upgrades go up to PostgreSQL 18. Move this database to PostgreSQL 19 by migrating to a new instance." REST `PATCH /v1/postgres/{id}` real and dry-run: 400 `bad_request` with `params` `currentVersion`, `targetVersion`, `maximumTargetVersion`. GraphQL `updateDatabaseVersion` and `upgradeDatabase`, and MCP `update_postgres`: `POSTGRES_UPGRADE_TARGET_UNSUPPORTED`. Blueprint validate: `valid: false` at `databases[0].postgresMajorVersion`. `versionUpgradeAvailable` reads `18` for the 18 and for a 19. |
| Blueprint | A file with a new database on `postgresMajorVersion: "19"` validates with one `create` action; one with no version validates; `"20"` is refused by Render's schema. |
| Dashboard, in a real browser | New Postgres lists PostgreSQL 19, 18, 17, 16, 15, 14, 13 with 18 selected and no "Default (latest)" entry; choosing 19 and Create database created a 19 and landed on its Info page ("PostgreSQL 19", Review version details). The 18 database's version-upgrade page reads "Current version: PostgreSQL 18" and the latest-version sentence, with no steps, no upgrade button and no mention of 19. |
| Every admitted extension, on the adopted operand | On a Free 19 (256 MiB) created after the adoption, on `19.0-postgres-818bc30a95…@sha256:0997ea11f60a…` with 0 restarts: `shared_preload_libraries` is `pg_stat_statements,pg_ivm,pgaudit`, `local_preload_libraries` is `pgextwlist`, and `extwlist.extensions` holds 31 names. The default user created 31 of 31 (PostGIS 3.7.0, `vector` 0.8.7, `pg_partman` 5.5.1, `pg_ivm` 1.17, `pg_repack` 1.5.3, `pgaudit` 19.0), ran a PostGIS and a pgvector query, read every statement text in `pg_stat_statements` afterwards (2,884 entries), and stayed a non-superuser. `CREATE EXTENSION pg_duckdb` and `CREATE EXTENSION timescaledb` answer `could not open extension control file`; `postgres_fdw` answers `permission denied to create extension`. Top Queries through bex-api answers 503 on dev-3 for any major: bex-api runs on the host and cannot reach an in-cluster database. |

Three of the 19 databases were created while the operator still served 19 from the upstream base. When an operand digest was adopted they moved onto it with one restart each, none stuck and no pod deleted by hand, the read replica included. Every database and the PgHero service are deleted (404), and the workspace holds nothing.

## Checks on disposable kind clusters

- **`TestApplicationDatabaseExtensionsOnCNPG/PG19`** (`BEX_CNPG_MAJORS=19 bash scripts/cnpg-operator-qualify.sh`, bex's CloudNativePG build `cnpg-1.30.1-bex.2` and bex's own Cluster projection at Free's 256 MiB): `TestApplicationDatabaseExtensionsOnCNPG/PG19` passed on the adopted digest (two runs on a quiet machine): w8/m92's PostGIS migration, every admitted extension, the owner's drop and create of `pg_stat_statements` with a read of every statement, the owner's export restored with `pg_restore --exit-on-error` and with `bex-postgres-restore`, and the owner's `pgaudit` across an instance pod restart. One other run, made while the same machine was building the operator image, failed when the server shut down in mid-test; it did not recur on a quiet machine.
- **Backup and recover-to-new** (bex's CloudNativePG build, production's Barman Cloud plugin v0.13.0 from `deploy/gitops/charts/barman-cloud-plugin`, a throwaway S3 store): on the adopted digest, WAL archiving reported `ContinuousArchivingSuccess`, a plugin backup completed with `majorVersion: 19`, and a second cluster recovered from the archive on 19.0 (timeline 2) with the row written before the backup and the row archived after it.

## What dev-3 cannot show

The local cluster has no Barman object store, no secret store and no public database front door, for any major. So these steps of t005 did not run there, and the production walk below covers them: `SELECT version()` over the external URL; a backup, then recover-to-new, through bex-api; an export and its import into a fresh 19; pgAdmin.

## Definition of done, item by item

1. **Holds.** The image is published for both architectures and adopted; ADR092 lists what 19 admits and holds out.
2. **Holds on dev-3 for** the Free and the paid 19 over the internal URL (TLS 1.2 and 1.3), the pooler, the read replica, PgHero, metrics and the extensions. **Not shown on dev-3:** the external URL, backup and recover-to-new, export and import, pgAdmin (§ What dev-3 cannot show). The mechanism under the first two was checked on kind; the product's own paths wait for production.
3. **Holds** on REST, GraphQL, MCP and the dashboard (§ Local walk).
4. **Holds** on REST, GraphQL, MCP, a Blueprint and the dashboard, with nothing written (§ Local walk).
5. **Open:** production does not run this milestone yet.
6. **Holds,** with one note: the `bex-postgres` skill is generated from `render-oss/skills` and names no supported-version range, so it states none.

## Production walk (what is left)

Once production's pin carries the adoption:

1. **Free, no decision needed (item 5):** in `bex-canary`, create a disposable Free database with version 19, wait for `available`, read `SELECT version()` (19.x) over the external URL with TLS, check `SHOW shared_preload_libraries` (`pg_stat_statements,pg_ivm,pgaudit`), `CREATE EXTENSION postgis` and `CREATE EXTENSION pg_duckdb` (refused), read Top Queries, read `versionUpgradeAvailable` (18, so nothing is offered to a 19), ask for an in-place upgrade of a disposable Free 18 to 19 (refused, nothing written), then delete both and read 404.
2. **Paid, the user's decision (item 2's remainder):** a backup and recover-to-new, an export and its import, and pgAdmin need a paid 19 on production, and bex has no free plan with backups. Either a worker creates one disposable `basic-256mb` 19 in `bex-canary` for about an hour (a few cents, no plan or payment change), walks the three and deletes it and its copy; or the kind checks above stand for them and item 2 says so.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3`, 2026-12-02, item 3, filed by `/pmx 1,2,3,4 to w3`. Render's side, read 2026-12-02: the changelog entry "PostgreSQL 19 is available for new Render Postgres databases" (tagged New); postgresql-creating-connecting ("Major versions 13 through 19 are available for all new instances"); postgresql-upgrading; postgresql-extensions; and the `render.yaml` schema's `postgresMajorVersion` enum, which gained `"19"`. bex's side: `supportedPostgresVersions` ends at 18 (`lego/backend/internal/postgres/service.go:49`), as do the CRD enum and the dashboard's list.
- **Goal linkage:** managed Postgres is item 4 of the V0 roadmap (`.pm/GOAL.md`) and one of the parity cores [ADR018](../../../../docs/ADR018-render-parity.md)'s headline names; [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** someone moving from Render with `postgresMajorVersion: "19"` in `render.yaml`, or choosing 19 in the create form, gets a 19 database instead of a refusal listing 13–18.
- **Why now:** Render announced it on 2026-12-02 and its Blueprint schema accepts `"19"` since the same day, so a file Render accepts is refused by bex from that day on. `w3/m746` re-pins that schema and needs this owner for its interim refusal.
- **Render parity task included:** the change is on REST, GraphQL, MCP, the dashboard and Blueprints.

## Notes / risks

- **Render's own limits are copied, not improved on:** 18 stays the default, there is no in-place upgrade to 19, logical replication is enabled on request as for every major, and TimescaleDB is not offered on 19 (bex offers it on no major).
- Render's public OpenAPI still lists `postgresVersion` as `11`–`18` (2026-12-02), behind its own changelog, docs and Blueprint schema. t003 adds a dated, 19-only allowlist entry to the conformance test.
- PGDG packages for a new major can lag. t001 admits only extensions that Render lists for 19 and that have a 19 package, and ADR092 names the rest.
- `logicalExportClientVersion` is `"18"` today; an 18 `pg_dump` cannot dump a 19 server. t002 owns it.
- Item 5 of the definition of done needs a production pin that carries the milestone. A worker that reaches it before the deploy parks the milestone with ``pin must carry `<sha>` `` as `.claude/skills/pm/SKILL.md` describes.
