# w3-routine · m748 — PostgreSQL 19 for new databases, as on Render: created on every surface, 18 stays the default, and no in-place upgrade to 19 yet

**Worker:** worker3 **Goal:** a new managed Postgres can be created on PostgreSQL 19 through REST, GraphQL, MCP, the dashboard and a Blueprint, on a bex operand image built for it; a create with no version still gets 18; and an upgrade of an existing database to 19 is refused by name on every surface, as Render refuses it today. **Status:** done (2026-12-22: the paid walk on production closed DoD 2, § Paid walk (2026-12-22))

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
| [t010](done/t010.md) | Closeout — **DONE** | 15m | t008, t009 |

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
- **`pg_duckdb` is held out of 19, found here.** The first image (run 47169268162) carried pg_duckdb 1.2.2, upstream's only release for 19, passed the gate on both architectures and was never adopted: on real CloudNativePG, one query through DuckDB left `pg_stat_statements` unreadable for the whole database under `pg_stat_statements.track = all`, which bex sets on every cluster. `818bc30a95` took it out of the recipe and the operator's 19 projection; `w3-routine/187` owns bringing it back.
- **The operator (t002):** `bexOperandImages` pins that digest. A 19 preloads `pg_stat_statements`, `pg_ivm` and `pgaudit`, with `pgextwlist` as its connection preload. An unversioned Database still runs 18.
- **bex-api (t003):** create on 19 over REST, GraphQL, MCP and a Blueprint; 18 when no version is named; an in-place upgrade to 19 refused in one sentence everywhere. The REST request gate, which held a create to Render's pinned `postgresVersion` enum, accepts 19, and three allowlist entries excuse `version: "19"` in responses until Render's OpenAPI lists it.
- **The dashboard (t004):** the picker lists 19 above 18 with 18 preselected; its "Default (latest)" entry is gone, as Render's form has none.
- **Follow-ups filed:** `w3-routine/186` (Render's per-version warning in the create form), `w3-routine/187` (`pg_duckdb` on 19) and `w3-routine/188` (`search_path` after `CREATE EXTENSION pg_duckdb`, on 18 as well).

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

- **`TestApplicationDatabaseExtensionsOnCNPG/PG19`** (`BEX_CNPG_MAJORS=19 bash scripts/cnpg-operator-qualify.sh`, bex's CloudNativePG build `cnpg-1.30.1-bex.2` and bex's own Cluster projection at Free's 256 MiB): `TestApplicationDatabaseExtensionsOnCNPG/PG19` passed on the adopted digest (two runs on a quiet machine): w8-routine/m92's PostGIS migration, every admitted extension, the owner's drop and create of `pg_stat_statements` with a read of every statement, the owner's export restored with `pg_restore --exit-on-error` and with `bex-postgres-restore`, and the owner's `pgaudit` across an instance pod restart. One other run, made while the same machine was building the operator image, failed when the server shut down in mid-test; it did not recur on a quiet machine.
- **Backup and recover-to-new** (bex's CloudNativePG build, production's Barman Cloud plugin v0.13.0 from `deploy/gitops/charts/barman-cloud-plugin`, a throwaway S3 store): on the adopted digest, WAL archiving reported `ContinuousArchivingSuccess`, a plugin backup completed with `majorVersion: 19`, and a second cluster recovered from the archive on 19.0 (timeline 2) with the row written before the backup and the row archived after it.

## What dev-3 cannot show

The local cluster has no Barman object store, no secret store and no public database front door, for any major. So these steps of t005 did not run there: `SELECT version()` over the external URL, which the free part of the production walk below has since read; and a backup, then recover-to-new, through bex-api, an export and its import into a fresh 19, and pgAdmin, which wait for the decision under § Production walk (what is left).

## Definition of done, item by item

1. **Holds.** The image is published for both architectures and adopted; ADR092 lists what 19 admits and holds out.
2. **Holds.** On dev-3: the Free and the paid 19 over the internal URL (TLS 1.2 and 1.3), the pooler, the read replica, PgHero, metrics and the extensions. On production: the external URL of a Free 19 (§ Production walk, the free part), and on a paid 19 its external URL, a backup and recover-to-new, an export and its import, and pgAdmin (§ Paid walk (2026-12-22)).
3. **Holds** on REST, GraphQL, MCP and the dashboard (§ Local walk).
4. **Holds** on REST, GraphQL, MCP, a Blueprint and the dashboard, with nothing written (§ Local walk).
5. **Holds** on production at `04a6aac342e2`: a disposable Free 19 in `bex-canary` reached `available`, answered `SELECT version()` with 19.0 over its external URL and was deleted (§ Production walk, the free part).
6. **Holds,** with one note: the `bex-postgres` skill is generated from `render-oss/skills` and names no supported-version range, so it states none.

## Production walk, the free part (2026-12-04)

Pin `04a6aac342e2` (`3771e9ce75`, carries `d5284ca7c0`: `git merge-base --is-ancestor d5284ca7c0 04a6aac342e2` exits 0). Production's `bex-api` and `bex-controller-manager` ran `bex-operator@sha256:4d6ef55bb511…`, the pin's digest, read through the admin kubeconfig just before the walk. Walked 03:22–03:29Z as the QA user (`scripts/qa-login.sh`) in `bex-canary` (`tea-daif693dqjvc73e7as3g`), which held no Postgres database, with a run-minted API key through `scripts/qa-mcp.py`. SQL ran from a laptop with `psql` 18.6 over each database's external URL, as its own user. The dashboard was read in headless Google Chrome at 1440×900.

| Step | Result |
| --- | --- |
| Create a Free 19 | REST `POST /v1/postgres` with `plan: free` and `version: "19"` answered 201 with `version: "19"` for `qa-20261203-m748-pg19` (disposable, `dpg-dc933th74rsc739qemd0`), which read `available` within 95 s. REST, GraphQL `database` and MCP `get_postgres` read `version: "19"`. Its CloudNativePG cluster ran `19.0-postgres-818bc30a95…@sha256:0997ea11f60a…`, the adopted operand, healthy with 0 restarts, on amd64 (dev-3 is arm64). |
| `SELECT version()` over the external URL | `PostgreSQL 19.0 (Debian 19.0-2.pgdg12+1) on x86_64-pc-linux-gnu` on `TLSv1.3 TLS_AES_256_GCM_SHA384`, with `sslmode=verify-full` checked against the `serverCaCertificate` that connection info serves; the owner is not a superuser. |
| The certificate that URL presents | Connection info read `externalCertificate: failed` ("The certificate authority's issuance rate limit was reached. Issuance is retried automatically."), so the URL carried `sslmode=verify-full` and, copied as it is, fails on a stock client until that CA is passed (`root certificate file … does not exist`; `certificate verify failed` against the system roots). The Free 18 below was served the same way (`sslmode=verify-full` and a CA to pass), so it is not the major: it is the state `w4/m357` owns for every new public database. |
| Preloads and extensions | `shared_preload_libraries` is `pg_stat_statements,pg_ivm,pgaudit`, `local_preload_libraries` is `pgextwlist`, and `extwlist.extensions` holds 31 names. `CREATE EXTENSION postgis` gave PostGIS 3.7.0 (GEOS 3.15.1, PROJ 9.9.0), and a geography distance query answered. `CREATE EXTENSION pg_duckdb` and `CREATE EXTENSION timescaledb` answer `could not open extension control file`; `postgres_fdw` answers `permission denied to create extension`. |
| Top Queries | REST `GET /v1/postgres/{id}/top-queries` answered 200 with the statements the walk had just run (`select version()`, the PostGIS queries and the rest), each with its calls, times and block counts. dev-3 could not show this for any major. |
| `versionUpgradeAvailable` | GraphQL `database` reads `18` for the 19 and for the 18, so nothing is offered to a 19. |
| A create with no version | With the 19 deleted (a workspace holds one Free database), `POST /v1/postgres` with `plan: free` and no version answered `version: "18"` for `qa-20261203-m748-pg18` (disposable, `dpg-dc935ss9s7ic739jqr5g`), `available` within 68 s and on PostgreSQL 18.7 over its external URL. |
| In-place upgrade of the Free 18 to 19 | Refused in the one sentence on every surface: "PostgreSQL 18 cannot be upgraded in place to 19 yet: in-place upgrades go up to PostgreSQL 18. Move this database to PostgreSQL 19 by migrating to a new instance." REST `PATCH /v1/postgres/{id}`, real and with `?dryRun=true`: 400 `bad_request` with `params` `currentVersion: 18`, `targetVersion: 19`, `maximumTargetVersion: 18`. GraphQL `updateDatabaseVersion` and `upgradeDatabase`, and MCP `update_postgres`: `POSTGRES_UPGRADE_TARGET_UNSUPPORTED`. Blueprint validate with that database on `postgresMajorVersion: "19"`: `valid: false` at `databases[0].postgresMajorVersion`. Nothing was written: the Database stayed at generation 1 with `spec.version: 18`, its cluster kept the 18.7 image, and `lastUpgradeRun` stayed null. |
| Blueprint, a new database | A file with a new database on `postgresMajorVersion: "19"` validates with one `create` action (validated only, nothing created). |
| Dashboard | New Postgres lists PostgreSQL 19, 18, 17, 16, 15, 14, 13 with 18 selected and no "Default (latest)" entry. The 19's Info page reads Version "PostgreSQL 19". The Free 18's `/version-upgrade` link opens its Info page, which reads "PostgreSQL 18" and names no 19: a Free database has no upgrade page, as on Render. No page error. |

Both databases were deleted through REST (204, then `GET` 404, and the workspace's `GET /v1/postgres` empty). Within 20 seconds of the second delete the namespace held no Database, cluster, pod or volume claim of either. The run key was revoked and the QA session logged out (`qa-login.sh --logout`). Nothing paid was created.

## Production walk (what is left)

**Paid, the user's decision (item 2's remainder):** a backup and recover-to-new, an export and its import, and pgAdmin, each through bex-api on a 19. None can run without a paid resource on production: bex has no free plan with backups or exports, and pgAdmin is a `starter` service with a 1 GB disk. A QA run never buys anything without being told to, so one of these is needed from the user (`/unblock w3-routine`):

- **A:** a worker creates one disposable `basic-256mb` 19 in `bex-canary` for about an hour (a few cents, no plan or payment change), takes a backup and recovers it to a new instance, exports it and imports the export into a fresh 19, opens pgAdmin on it, reads the paid 19's external URL on the way, and deletes the database, its recovered copy, the import target and the pgAdmin service.
- **B:** the checks made on disposable kind clusters stand for them (§ Checks on disposable kind clusters), and item 2 of the definition of done says so.

Either way t010 then closes the milestone.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine`, 2026-12-02, item 3, filed by `/pmx 1,2,3,4 to w3-routine`. Render's side, read 2026-12-02: the changelog entry "PostgreSQL 19 is available for new Render Postgres databases" (tagged New); postgresql-creating-connecting ("Major versions 13 through 19 are available for all new instances"); postgresql-upgrading; postgresql-extensions; and the `render.yaml` schema's `postgresMajorVersion` enum, which gained `"19"`. bex's side: `supportedPostgresVersions` ends at 18 (`lego/backend/internal/postgres/service.go:49`), as do the CRD enum and the dashboard's list.
- **Goal linkage:** managed Postgres is item 4 of the V0 roadmap (`.pm/GOAL.md`) and one of the parity cores [ADR018](../../../../docs/ADR018-render-parity.md)'s headline names; [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** someone moving from Render with `postgresMajorVersion: "19"` in `render.yaml`, or choosing 19 in the create form, gets a 19 database instead of a refusal listing 13–18.
- **Why now:** Render announced it on 2026-12-02 and its Blueprint schema accepts `"19"` since the same day, so a file Render accepts is refused by bex from that day on. `w3-routine/m746` re-pins that schema and needs this owner for its interim refusal.
- **Render parity task included:** the change is on REST, GraphQL, MCP, the dashboard and Blueprints.

## Notes / risks

- **Render's own limits are copied, not improved on:** 18 stays the default, there is no in-place upgrade to 19, logical replication is enabled on request as for every major, and TimescaleDB is not offered on 19 (bex offers it on no major).
- Render's public OpenAPI still lists `postgresVersion` as `11`–`18` (2026-12-02), behind its own changelog, docs and Blueprint schema. t003 adds a dated, 19-only allowlist entry to the conformance test.
- PGDG packages for a new major can lag. t001 admits only extensions that Render lists for 19 and that have a 19 package, and ADR092 names the rest.
- `logicalExportClientVersion` is `"18"` today; an 18 `pg_dump` cannot dump a 19 server. t002 owns it.
- Item 5 of the definition of done needs a production pin that carries the milestone. A worker that reaches it before the deploy parks the milestone with ``pin must carry `<sha>` `` as `.claude/skills/pm/SKILL.md` describes.

## Unblock record

- **2026-12-04, `/loopx w3-routine` (verified evidence, no user decision):** the gate's first half, pin must carry `d5284ca7c0`, holds. The newest pin on `origin/main` is `3771e9ce75` `chore(deploy): pin platform images to 04a6aac342e2`, `git merge-base --is-ancestor d5284ca7c0 04a6aac342e2` exits 0, and production's `bex-api` and `bex-controller-manager` run that pin's digest. Affects item 5 of the definition of done and the external-URL part of item 2. The free walk ran and held at every step (§ Production walk, the free part).
- **2026-12-04, `/loopx w3-routine`, parked again:** the gate's second half is a decision the user has not made, and nothing on the board or in the code settles it: the three checks left need a paid database on production, which a worker does not create unasked. Remaining gate, owner the user, released by `/unblock w3-routine`: A or B under § Production walk (what is left). Next for the worker: on A, the paid walk, its result recorded here, every resource deleted (404), then t010; on B, item 2 reworded to name the kind checks, then t010.

## Unblock (2026-12-14, `/pm`): the user's paid-walk decision

- **Affected:** t010 (DoD 2's three checks).
- **Source:** explicit user decision, 2026-12-14, answering `/pm-brainstorm one aspect of render parity` item 1 ("同意，上限 $1"): a worker may create disposable paid resources for a production walk only in `bex-canary`, at most $1 in all at list price per walk (a cron job's minimum month charge included), deleted within 2 hours and each checked gone (`404`), with no workspace plan or payment-method change. [w4/850](../../../w4/done/850.md) writes the rule into `.claude/skills/loopx/worker.md`.
- **Chosen:** option A: one disposable `basic-256mb` 19 in `bex-canary` for about an hour (a few cents), with the copy its recovery makes and pgAdmin's `starter` service; the worker walks the backup and recover-to-new, the export and its import, and pgAdmin, then deletes them all.
- **Remaining gates:** none that needs a person; production already carries `d5284ca7c0`.
- **Next:** the worker runs the walk as written, records each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total under the public-board rules, and closes the milestone when its definition of done holds.

## Paid walk attempt (2026-12-21, `/loopx w3-routine`): parked on w6/305

- **What ran.** As the QA user (`scripts/qa-login.sh`) in `bex-canary`, which held no Postgres, with a run-minted API key through `scripts/qa-mcp.py`: REST `POST /v1/postgres` with `plan: basic_256mb`, `version: "19"`, `diskSizeGB: 1` answered 201 for `qa-20261221-m748-pg19-paid` (disposable, `dpg-dckbjbaagd3s738ulof0`, `basic-256mb`, 1 GB, region `frankfurt`).
- **What it read.** From its first second (05:31:31Z) to the last poll before the delete (05:33:39Z), GraphQL `database` read `status: unavailable`, `statusReasonCode: BackupStoreUnavailable` ("The database's backup storage could not be set up.") and `backupsEnabled: false`.
  - REST `GET /v1/postgres/{id}/recovery` read `recoveryStatus: NOT_AVAILABLE`, and GraphQL `databaseRecoveryInfo` read `enabled: false` with no window and no backups.
  - REST `POST /v1/postgres/{id}/export` answered 400 `bad_request`: `"dpg-dckbjbaagd3s738ulof0" has no backup store; exports are unavailable`.
- **Why it is not the major.** This is [w6/305](../../../w6/done/305.md), seen the day before on a new 18 `basic-256mb` in `bex-canary` and on the four Postgres in bex's own `bex` workspace. As w6/305 found, the operator stops at `reconcileTenantBackupStore` before it creates a Database's cluster, so no new paid Postgres starts on production, for any major. The walk stopped there, and no pgAdmin service was created, because none of the three checks can run:
  - a backup and recover-to-new needs a base backup;
  - an export needs the backup store;
  - pgAdmin needs a database it can reach.
- **Cleanup and cost.** `DELETE` answered 204 at 05:33:52Z, `GET` answered 404, and the workspace's `GET /v1/postgres` read `[]`. The run key was revoked and the session logged out (`qa-login.sh --logout`).
  - The one fixture lived 147 s (about 2.5 minutes).
  - List price: `basic-256mb` compute $0.00023 plus 1 GB of storage capacity $0.00001, under $0.001 in all.
- **Production access.** `bash scripts/ops/fetch-app-kubeconfig.sh` still exits 56 here, as in w6/305. So the cluster was not read, and nothing could be fixed from this checkout.
- **Remaining gate:** w6/305. The user provides production access with the credentials issued after the 2026-12-18 rebuild (w6/305's BLOCKED line). A worker then restores the tenant backup store (`default/bex-db-backup-s3` and `default/bex-tenant-postgres`). That gate needs a person, so it is not a pin gate.
- **Next for the worker, once a new paid Postgres in `bex-canary` reads no `BackupStoreUnavailable`:** run option A as written above.
  1. Create one disposable `basic-256mb` 19 and read its external URL.
  2. Write a row, then wait for the first base backup, plus the ten minutes Render requires before a restore time.
  3. Recover to a new instance and read the row.
  4. Export, and import the export into a fresh 19 with a 19 `pg_restore`, such as the one in the adopted operand image.
  5. Open pgAdmin.
  6. Delete everything, check each is gone (404), record the costs, then t010.

## Unblock (2026-12-22, `/loopx w3-routine`): w6/305's gate holds

- **Affected:** t010 (DoD 2's three checks). **Source:** verified evidence, no user decision. [w6/305](../../../w6/done/305.md) closed on 2026-12-22 (fix `ca8cb1b04a`), and the first step of the walk below confirmed it on a 19: `available` with no `statusReasonCode`, backups enabled.
- **Remaining gates:** none. The walk is option A, as the user chose on 2026-12-14.

## Paid walk (2026-12-22)

Production pin `96819d121ef8`. Walked 04:15–04:35Z as the QA user in `bex-canary`, with a run-minted API key through `scripts/qa-mcp.py`. SQL ran from a laptop over each database's external URL, as its own user.

| Step | Result |
| --- | --- |
| Create a paid 19 | REST `POST /v1/postgres` with `plan: basic_256mb`, `version: "19"`, `diskSizeGB: 1` answered 201 for `qa-20261222-m748-pg19`. By 04:18:07Z, 133 s in, it read `available` with `statusReasonCode: null` and `backupsEnabled: true`. |
| External URL | `PostgreSQL 19.0 (Debian 19.0-2.pgdg12+1) on x86_64-pc-linux-gnu`, `TLSv1.3 TLS_AES_256_GCM_SHA384`, owner not a superuser. The copied URL works as it is, and `sslmode=verify-full` against the system roots passes too (the Free 19 of 2026-12-04 could not do this). |
| Backup | The first base backup, taken at creation, read `completed` when next polled at 04:21:18Z, with a recovery window from 04:18:42Z. |
| Recover to new, to a point in time | Row 1 was written at 04:18:19Z, row 2 at 04:21:20Z and row 3 at 04:22:40Z. REST `POST …/recovery` with `restoreTime: 04:22:00Z` first answered 400 (`targetTime is within ten minutes of now`, with `latestTargetTime`), and at 04:32:32Z answered 200 with a new `basic_256mb` 19. The copy went `recovery_in_progress`, `creating`, then `available` by 04:34:47Z. It runs 19.0 on timeline 2 and holds rows 1 and 2, not row 3. |
| Export | REST `POST …/export` answered 202, and the export read `available` within 30 s: a directory archive dumped by `pg_dump` 19.0. |
| Import into a fresh 19 | `pg_restore` 19.0 with `--exit-on-error --no-owner --no-acl` exited 0 into a new `basic_256mb` 19: rows 1 and 2, the primary key, `vector` 0.8.7 and `pg_stat_statements`. The client was the stock `postgres:19-bookworm` image, because the pull of the operand image from `ghcr.io` did not finish here. |
| pgAdmin | GraphQL `deployPostgresAdminApp(app: "pgadmin")` built and deployed the `starter` service with its 1 GB disk, `Running` within five and a half minutes. In headless Chrome, its login opened the tree with the database's server already listed. The server connected with its saved password, and the Query Tool read all three rows and `PostgreSQL 19.0`. |

**Fixtures and cost.** Each read `404` after its `DELETE`, and a later cluster read found no Database, App, cluster, pod or volume claim of any of them. List price from `lego/backend/internal/pricing/pricing.yaml`, compute plus 1 GB of storage:

| Fixture | Plan | Lived | List price |
| --- | --- | --- | --- |
| `dpg-dckviujru4pc73824g50` (disposable), the 19 walked | `basic-256mb`, 1 GB | 19 min | $0.0019 |
| `dpg-dckvlpf970bs73b8r06g` (disposable), the import target | `basic-256mb`, 1 GB | 3 min | $0.0003 |
| `dpg-dckvqof970bs73b8r1s0` (disposable), the recovered copy | `basic-256mb`, 1 GB | 2.5 min | $0.0002 |
| `srv-dckvlnbru4pc73824gqg` (disposable), pgAdmin | `starter`, 1 GB disk | 11 min | $0.0013 |

That is about $0.004, and under $0.01 with pgAdmin's build minutes, against the $1 limit. No plan or payment change. The run key was revoked and the QA session logged out.

**Closed 2026-12-22:** every item of the definition of done holds (§ Definition of done, item by item). Since item 1 was recorded, `bexOperandImages` moved 19 to a newer build that brings `pg_duckdb` back ([w3-routine/m834](../m834/README.md)).
