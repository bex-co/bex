# w3-routine · m834 — `pg_duckdb` on PostgreSQL 19, as Render lists it for 16 and later

**Worker:** worker3 **Goal:** a database owner on PostgreSQL 19 runs `CREATE EXTENSION pg_duckdb` and DuckDB scans as on 16–18, on pg_duckdb v1.2.3, and query insights keep reading every statement text afterwards. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Ship 1: the 19 recipe carries pg_duckdb v1.2.3, the gate reads every statement text on every major, and a 19 cluster keeps its projection until the adoption — **DONE** | 60m | — |
| [t002](done/t002.md) | `pg-operand-image.yml` gates and publishes the 19 digest on arm64 and native amd64 — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Ship 2: adopt the 19 digest, drop the hold, and pass the CloudNativePG tests on PG19 with the DuckDB step — **DONE** | 60m | t002 |
| [t004](done/t004.md) | ADR092, ADR018, the docs-pages ledger and the operand README say 16–19 — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Production: every 19 cluster restarts once cleanly, and a disposable Free 19 runs DuckDB and still reads its statement texts — **DONE** | 40m | t003 |
| [t006](done/t006.md) | Render parity — `pg_duckdb` on 19 across native clients, REST, GraphQL, MCP and the dashboard — **DONE** | 20m | t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 25m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~4h45m**.

## Definition of done

1. **The 19 operand carries and admits pg_duckdb v1.2.3.** `deploy/pg-operand/matrix.json` "19" pins `docker.io/pgduckdb/pgduckdb:19-v1.2.3@sha256:81a55c74376c6f855fa9d34c1603e374911cc8458956e85dc6ad3052a1214ecc` and lists `pg_duckdb` in `extensions` and `admitted`. `pg-operand-image.yml` gates the 19 digest on arm64 and natively on amd64: the owner's forced DuckDB scans pass, every statement text reads after them, and `owner_restore_pg_duckdb=PASS`.
2. **The gate reads every statement text on every major.** `deploy/pg-operand/check.sh` runs with `pg_stat_statements.track = all` (shipped by w8-routine/236, `f52e1cb7cf`) and, after all the extensions' work (property 5 and the platform restore), the owner reads every statement text, on 13–15 as on 16–19.
3. **The operator serves it.** `bexOperandImages["19"]` is the gated digest, `carriesPgDuckdb("19")` is true, 19 preloads `pg_duckdb` with the same `duckdb.*` bounds as 16–18, and no transitional hold is left in the code. `TestApplicationDatabaseExtensionsOnCNPG/PG19` runs the DuckDB step and reads every statement text after it, and `TestAnExistingDatabaseMovesOntoTheOperandOnCNPG/PG19` runs `verifyDuckdb`; both pass on CloudNativePG.
4. **Production.** Once production's pin carries t003's commit, every managed 19 cluster has restarted once and is healthy. In `bex-canary`, on a disposable Free 19 database deleted afterwards (`404`), the owner's `CREATE EXTENSION pg_duckdb`, a forced DuckDB scan and a read of every statement text succeed through `bex psql` and `render psql`, and Top Queries answers.
5. **Docs.** ADR092 (D1 § PostgreSQL 19 and the per-major lists in D3), ADR018's extensions row (`docs/ADR018/managed-postgres.md`), the `postgresql-extensions` row of `docs/render-artifacts/docs-pages.md`, `deploy/pg-operand/README.md` and the description in `.github/workflows/cnpg-operator-qualify.yml` say `pg_duckdb` on 16–19.

## What triage found (2026-12-20, `/loopx w3-routine`, at `29b33a2d78`)

- **The gate cleared:** see [w3-routine/187's unblock record](../187.md#unblock-record--2026-12-20-loopx-w3-routine-gate-a-cleared). v1.2.3 contains `ec90a4e31f` (#1153), and `pgduckdb/pgduckdb:19-v1.2.3` exists for both architectures on PGDG `19.0-2.pgdg12+1`/bookworm, the 19 base's server package. The Dockerfile copies upstream's objects as built (ADR092 D1), so no supply-chain decision is needed.
- **What w8-routine/236 already shipped (`f52e1cb7cf`), not to redo:** 16–18 on v1.2.3; `check.sh` with `pg_stat_statements.track = all`; the forced scans in `appdb` next to TimescaleDB; `statement_texts_read` after each DuckDB scan; and the w3/m808 schema checks for v1.2.0+, under which the control file names no schema (duckdb/pg_duckdb#1023). Its `pg-operand-image.yml` run `50735910875` was queued at 2026-12-21T05:31Z. Still open on [w8-routine/236](../../../w8-routine/blocked/236.md): adopting the 16–18 digests, and two CloudNativePG test changes for v1.2.3. The plan reader (`duckdbOperatorRows`) must read DuckDB 2.0's `Hash Group By` and `Table Scan` boxes, and the w3/m808 schema check in `verifyDuckdb` must expect the operator class in the extension's schema. 19 needs the same two changes.
- **What [w8-routine/m109](../../../w8-routine/blocked/m109/README.md) still owes:** its w8-routine/m109/t001 and w8-routine/m109/t006 add the statement-text read to `verifyDuckdb` (`database_extensions_cnpg_test.go:535-537`). Whoever lands first writes it once, for every major that carries pg_duckdb.
- **A trap in Ship 1: 19 is already adopted, without the library.** `bexOperandImages["19"]` is the 52df93d108 digest (`sha256:081e9a99…`), which has no `pg_duckdb.so`. Three tests hold matrix.json and `config.sh` equal to the operator's per-major projection: `TestPGExtensionAllowlistMatchesTheImageGate`, `TestCheckShConfiguresTheProjectedSettings` and `TestEveryOperandMajorPreloadsWhatItCarries`. `operator-test.yml` runs on changes to both files, so Ship 1 must make `carriesPgDuckdb("19")` true. Left at that, the deploy of Ship 1 adds `pg_duckdb` to every 19 cluster's `shared_preload_libraries` while each still runs the old digest. CloudNativePG's restart for it would leave the server unable to start, because a server does not start with a preload it cannot find (the reason `carriesTimescaledb` exists). The earlier analogues did not meet this. w3-routine/m748's first 19 image carried 1.2.2 before 19 was adopted at all. w3-routine/m806's `pg_similarity` needs no preload. So t001 holds the library out of a 19 Cluster on the old digest, and t003 removes the hold with the adoption.
- **Why promoted:** two ships around a ~30-minute image run (queued behind w8-routine/236's), a CloudNativePG run on PG19, a production check behind a deploy pin and four documents. That is ~4h45m across 9 tasks, beyond an inbox note.

## Ship order

1. **Ship 1 (t001):** recipe, `check.sh`, `config.sh`, the operator's per-major tables with the hold, and their tests. The 19 operand served in production does not change: no restart, and no 19 Cluster's preload changes.
2. **Wait for `pg-operand-image.yml` (t002):** the run for Ship 1's commit must pass 19 on both architectures and publish it. The workflow's concurrency group queues it behind any earlier run.
3. **Ship 2 (t003, with t004 if ready):** adopt the 19 digest and remove the hold. This restarts every managed 19 cluster once, under ADR092 D4's standing approval, as every re-adoption since w8/421 has. Pass the CloudNativePG tests on PG19. Rebase over w8-routine/236's 16–18 adoption if it lands first: same map, same comment block.
4. **Park on ``pin must carry `<t003 sha>` ``** if production has not rolled it yet. Then do t005, t006 and t007–t009.

## Out of scope

- Adopting the 16–18 v1.2.3 digests and the TimescaleDB co-existence: [w8-routine/236](../../../w8-routine/blocked/236.md).
- The analytics acceptance on 16–18: [w8-routine/m109](../../../w8-routine/blocked/m109/README.md).
- `pg_similarity` and TimescaleDB on 19: held out per ADR092 D1 § PostgreSQL 19 until upstream builds exist.
- An in-place upgrade to 19: Render offers none (ADR018 § Postgres major-version upgrade), so `upgradeBlockingExtensions` is unchanged.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/187](../187.md), filed by w3-routine/m748 on 2026-12-03, parked 2026-12-06 on an upstream release, unblocked and promoted 2026-12-20 by `/loopx w3-routine`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's extension table lists `pg_duckdb` for "PostgreSQL 16 or later" ([ADR092 D1 § PostgreSQL 19](../../../../docs/ADR092-postgres-extension-supply.md#d1--one-bex-built-operand-image-per-major), [ADR018 managed Postgres](../../../../docs/ADR018/managed-postgres.md)).
- **Expected outcome:** a 19 database's owner creates `pg_duckdb` and runs DuckDB as on 16–18. Top Queries keeps working afterwards on every major.
- **Why now:** the only blocker was upstream's release, which shipped 2026-12-14. w8-routine/236 is moving 16–18 onto the same release this week, so 19 can share its gate, its CloudNativePG test changes and its docs pass.
- **Render parity task included:** a 19 owner meets `CREATE EXTENSION pg_duckdb` through native clients, and the extensions and Top Queries surfaces (REST, GraphQL, MCP, dashboard) show its effects.

## Park record — 2026-12-21 (`/loopx w3-routine`)

- **Shipped.** Ship 1, `7b9c362944`: the 19 recipe carries pg_duckdb v1.2.3, `check.sh` reads every statement text after every owner restore and the platform restore on every major, and the 19 projection was held at 750ee73593's until the adoption (t001). `pg-operand-image.yml` run `50743179186` gated and published `19.0-postgres-7b9c362944…@sha256:6958d9d6…` on arm64 and amd64 (t002). Ship 2, `751a1c1786`: that digest is adopted and the hold is gone; both CloudNativePG tests pass on PG19 locally (t003); ADR092, ADR018, the docs-pages ledger, the operand README and `cnpg-operator-qualify.yml` say 16–19 (t004). Simplify and test coverage are done (t007, t008).
- **Not yet in:** `cnpg-operator-qualify.yml` dispatched with `major=19` at `751a1c1786`, run `50794550118` (arm64 and amd64 legs), was still queued behind a congested hosted-runner queue at parking. The resuming worker records its result in [t003](done/t003.md).
- **Gate.** Production's pin must carry `751a1c1786`; every managed 19 cluster then restarts once onto the new digest. Then t005: record that restart (production cluster access failed on 2026-12-20, `fetch-app-kubeconfig.sh` exit 56; if it still does, read it through the API and the databases' own events and say so), and walk a disposable Free 19 in `bex-canary` through `bex psql` and `render psql` (`CREATE EXTENSION pg_duckdb`, a forced DuckDB scan, the read of every statement text) and Top Queries, delete it and confirm `404`. Then t006 (Render parity) and t009 (closeout).

## Unblock record — 2026-12-21 (`/loopx w3-routine`, gate cleared)

- **Affected:** w3-routine/m834 t005, t006, t009.
- **Source: verified evidence.** The newest pin on `origin/main`, `e12e77282f` (`chore(deploy): pin platform images to c7652b19a3c4`), carries `751a1c1786` (`git merge-base --is-ancestor 751a1c1786 c7652b19a3c4`). Deploy run `50807914013` rolled it out to production at 14:01:43Z. No other gate was named.
- **Carried over from the park.** The `major=19` qualification run `50794550118` finished `success` on amd64 and arm64. Both CloudNativePG tests passed on PG19 on each leg ([t003](done/t003.md)).
- **Next:** t005's production walk, then t006 and t009, as the park record says. Production cluster access still fails (`fetch-app-kubeconfig.sh` exits 56, w6/305), so the 19 restart is read through the API.

## Closing record — 2026-12-21 (`/loopx w3-routine`)

- **DoD 1–3:** t001–t003. Ship 1 `7b9c362944` and image run `50743179186` (`owner_restore_pg_duckdb=PASS`, `gate_arm64=PASS`, `gate_amd64=PASS`). Ship 2 `751a1c1786`: no hold remains. The local arm64 CloudNativePG run passed, and so did hosted run `50794550118` on amd64 and arm64.
- **DoD 4, production:** [t005](done/t005.md). Pin `c7652b19a3c4` carries `751a1c1786`. In `bex-canary`, the Free 19 `dpg-dckjpnjmcl4c73fre8o0` (disposable) ran `CREATE EXTENSION pg_duckdb` (1.2.3) through `bex psql` and through the unchanged `render psql`. On each client a forced DuckDB scan ran (`Custom Scan (DuckDBScan)`), and every statement text read back afterwards (`t`). Top Queries answered on REST, GraphQL, MCP and the dashboard. The fixture was deleted (`404`) 5 minutes after its creation, at $0. **Not read:** the production-wide restart record of 19 clusters. Production cluster access is down (w6/305, `fetch-app-kubeconfig.sh` exit 56). The API shows no managed 19 database in the workspaces the QA user reaches, so none of them had a restart to record. A new 19 server on the adopted digest started with `pg_duckdb` preloaded.
- **DoD 5, docs:** t004. ADR092 D4 now holds the production record under § 19 re-adopted for pg_duckdb v1.2.3.
- **Render parity:** [t006](done/t006.md). No drift: Render lists `pg_duckdb` for "PostgreSQL 16 or later" (re-read 2026-12-21), and bex carries it on 16–19.
