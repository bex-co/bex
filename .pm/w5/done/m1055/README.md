# w5 · m1055 — Addressable Postgres read replicas (`includeReplicas`, replica ID endpoints, `primaryPostgresID`) and Dashboard replica connection strings

**Worker:** worker5 **Goal:** Expose Postgres read replicas as addressable `role: "replica"` resources across REST, GraphQL, and MCP (`includeReplicas`, `GET`/`connection-info`/`restart` by replica ID) and surface direct replica connection strings in the Dashboard. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Synthesize `role: "replica"` + `primaryPostgresID` views, honor `includeReplicas` (default `true`) on `GET /v1/postgres`, serve `GET /v1/postgres/{replicaId}` and MCP reads, and retire `listQueryOmissions["list-postgres"]["includeReplicas"]` — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Support replica IDs on `GET /v1/postgres/{replicaId}/connection-info`, GraphQL `databaseConnectionInfo`, and `POST /v1/postgres/{replicaId}/restart` (restarting only that replica CNPG Cluster; refusing primary-only writes with 400) — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Wire `readReplicaConnectionStrings` in `use-connection-info.ts` and render per-replica direct Internal and External connection strings in `ConnectionInfoPanel` — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Update `docs/ADR018/managed-postgres.md` and `rendertest` conformance / replica lifecycle tests across REST, GraphQL, MCP, and Dashboard — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- `GET /v1/postgres` (omitted or `includeReplicas=true`) returns primary rows (`role: "primary"`) and replica rows (`id: "<primary>-ro-<name>"`, `role: "replica"`, `primaryPostgresID: "<primary>"`, `readReplicas: []`, `highAvailabilityEnabled: false`) conforming to pinned `postgres` OpenAPI schema; `includeReplicas=false` returns primaries only; `listQueryOmissions["list-postgres"]` is retired from `lego/backend/internal/api/list_query_contract_test.go`.
- `GET /v1/postgres/{replicaId}`, MCP `get_postgres` / `list_postgres_instances`, `GET /v1/postgres/{replicaId}/connection-info`, GraphQL `databaseConnectionInfo`, and `POST /v1/postgres/{replicaId}/restart` succeed for an authorized replica ID (restarting only that replica's CNPG Cluster, not the primary), enforce the primary's workspace/role/scoped-key permissions, and return `404` for nonexistent/cross-workspace replica IDs; primary-only writes (`PATCH`, `DELETE`, `suspend`, `resume`, `failover`, `recovery`, `credentials`, `export`) addressed to a replica ID return a named `400` pointing to `primaryPostgresID`.
- Revealing connection info on a Postgres with read replicas in the Dashboard displays and copies each replica's direct Internal and External connection strings (`use-connection-info.ts` no longer hardcodes `readReplicaConnectionStrings: []`).
- Backend, operator, and dashboard test suites pass.

## Source + Goal linkage

- **Source:** w5 brainstorm round 20, item 1, verified 2026-12-12 at `origin/main@dcfaac9296` against pinned `lego/backend/internal/api/openapi/render-public-api-1.json` (`list-postgres` `includeReplicasParam` `default: true`, `databaseRole: ["primary", "replica"]`, `postgres.primaryPostgresID`), [Render Read Replicas](https://render.com/docs/postgresql-read-replicas), [Render List Postgres](https://api-docs.render.com/reference/list-postgres), `lego/backend/internal/api/list_query_contract_test.go:40`, `lego/backend/internal/postgres/{service,rest,mcp}.go`, and `dashboard/src/features/databases/hooks/use-connection-info.ts:33`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and managed Postgres ([ADR009](../../../../docs/ADR009-postgresql-management.md)); closes the unsigned `includeReplicas` divergence in [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md#ha--failover--read-replicas).
- **Expected outcome:** Render API, CLI, SDK, and Terraform clients that follow `readReplicas[].id` into `GET`, `connection-info`, and `restart` work instead of receiving `404`, and Dashboard users can reveal and copy direct replica URLs.
- **Why now:** `w6/m871` already made `<primary>-ro-<name>` addressable on `/v1/metrics/*`, leaving CRUD/connection-info/restart as an unsigned OpenAPI divergence and Dashboard reveal silently dropping already-queried GraphQL replica strings.
- **Render parity included (`t005`):** Changes REST, GraphQL, MCP, and Dashboard customer-facing Postgres surfaces.
- **Recommendations recorded under ADR008 Render parity first (not user decisions):** Keep the derived `<primary>-ro-<name>` replica ID format already exposed by `readReplicas[].id` and `/v1/metrics/*`; default GraphQL `databases(includeReplicas:)` to `false` so existing Dashboard primary tables do not duplicate replica rows while REST `GET /v1/postgres` and MCP `list_postgres_instances` follow Render's `includeReplicas=true` default; render direct replica connection strings inside the primary's `ConnectionInfoPanel` (matching `AccessControlPanel`'s pooled replica layout) rather than building separate `/d/<replicaId>` pages in this milestone.

## Progress

- **Triage 2026-12-12 (`/loopx w5`): work.** All four engineering tasks (`t001`–`t004`), Render parity (`t005`), `/simplify` (`t006`), and test coverage (`t007`) are implemented and verified.
- **t001 (bex-api read/list parity).** Added `lego/backend/internal/postgres/replicas.go` (`RolePrimary`, `RoleReplica`, `PostgresReplicaPrimaryOnlyCode`, target resolution, replica view synthesis with `primaryPostgresID` and primary `dashboardUrl`, `listPostgres` authorizing via `s.AuthorizeAs(ctx, "postgres.ListPostgres", core.RelCanView)`), `core.DatabaseWorkspace` `<primary>-ro-<replica>` lookup (`lego/backend/internal/core/byid.go`), MCP metrics ID preservation (`lego/backend/internal/api/mcp_workspace.go`), REST `GET /v1/postgres` `includeReplicas` (default `true`, rejecting invalid/empty/repeated values with `400 INVALID_INCLUDE_REPLICAS`) and `GET /v1/postgres/{replicaId}` (`lego/backend/internal/postgres/rest.go`), GraphQL `Database.primaryPostgresID` + `databases(includeReplicas: Boolean)` defaulting to `false` (`lego/backend/internal/postgres/graphql.go` and regenerated `testdata/schema.graphql`), MCP `list_postgres_instances` / `get_postgres` (`lego/backend/internal/postgres/mcp.go`), and retired `listQueryOmissions["list-postgres"]` from `lego/backend/internal/api/list_query_contract_test.go`.
- **t002 (CRD, operator, replica connection-info, per-replica restart, primary-only mutation refusals).** Added optional `DatabaseReadReplica.RestartedAt` (`lego/types/v1alpha1/database_types.go`, regenerated `lego/operator/config/crd/bases/app.bex.co_databases.yaml`) and `effectiveReplicaRestartedAt(db.Spec.RestartedAt, replica.RestartedAt)` in `lego/operator/internal/controller/database_replicas.go` so restarting a replica rolls only that replica's CNPG Cluster. Implemented replica `PostgresConnectionInfo` (direct internal/external/pooled/private CA + audit) and optimistic per-replica `Restart` (`lifecycle.go`, `markRestartFree` ignoring replica restart stamps, `DatabaseRestarted` audit), while refusing authorized primary-only writes (`UpdatePostgres`, `UpdatePostgresDryRun`, `SetPlan`, `SetIPAllowList`, `SetVersion`, `DeletePostgres`, `Suspend`, `Resume`, `Failover`, `Recover`, `CreateExport`, `CreateCredential`, `DeleteCredential`, `CreateUser`, `DeleteUser`, `AcknowledgeUpgrade`, `SetLogicalReplication`) with `400 POSTGRES_REPLICA_PRIMARY_ONLY` naming `primaryPostgresID` after authorization.
- **t003 (Dashboard).** Wired `ci?.readReplicaConnectionStrings` in `dashboard/src/features/databases/hooks/use-connection-info.ts`, rendered per-replica direct Internal and (when public) External connection strings under the shared password toggle and copy controls in `dashboard/src/features/databases/components/connection-info-panel.tsx`, and added `databases.connReplicaInternal` / `databases.connReplicaExternal` across all eight locales (`de`, `en`, `es`, `ja`, `ko`, `pt`, `ru`, `zh`).
- **t004–t007 (ADR018, parity, simplify, tests).** Updated `docs/ADR018/managed-postgres.md` § HA · failover · read replicas; simplified `loadAppSecret`, `ListPostgresWithReplicas`, `replicaViewFrom`, and `applyExternalConnectionInfo`; added `lego/backend/internal/api/postgres_replicas_conformance_test.go` (`rendertest` OpenAPI conformance with zero allowlist additions, REST+GraphQL cursor pagination, MCP conformance, scoped API key matrix), `lego/backend/internal/postgres/replicas_test.go`, `lego/operator/internal/controller/database_replicas_test.go`, `dashboard/src/features/databases/hooks/__tests__/use-connection-info.test.ts`, and `dashboard/src/features/databases/components/__tests__/connection-info-panel.test.tsx`.
- **Landing 2026-12-12/13: blocked.** The 34-file change passed `cd lego/types && GOWORK=off go test ./...`, `cd lego/operator && make lint` (0 issues) and `make test`, `cd lego/backend && go test ./...`, `cd dashboard && yarn lint && yarn test`, and **18 consecutive full passing `bash scripts/ship-gates.sh origin/main` runs** on fresh rebases (`2b1be00a44` through `fafd976e5c`), but every push raced concurrent commits on `origin/main` during the 11–22 minute real-DB backend + dashboard gate window (`HEAD_CHANGED_RE_GATE` / `fetch first`). Same gate as `w5/m928` and `w34-routine/105`: needs a quiet ~20-minute window on `origin/main` for one pre-push gate run, or a user ruling on pushing after a clean rebase once the gate was green on the same change (`/unblock w5`).
- **Resume instructions:** The verified 34-file code + ADR018 change (no `.pm/` files) is saved in git stash `loopx/w5/m1055` (`1df6e1a558`) in `/home/tp/projects/bex-w5`. To land it:
  1. `git pull --rebase origin main && git stash apply 1df6e1a558`
  2. Mark `t001`–`t008` done, move `.pm/w5/blocked/m1055/` to `.pm/w5/done/m1055/`, check `- [x] **m1055**` in `.pm/w5/README.md`, and run `python3 scripts/pm-board-validate.py` + `bash scripts/docs-links-validate.sh`.
  3. Commit, run `bash scripts/ship-gates.sh origin/main`, and push to `origin/main`.

## Unblock 2026-12-20

- **Affected:** `w5/m1055` (t001–t008).
- **Source:** verified evidence at `origin/main@4aa0685ef9`, recorded through `/pm` before `/loopx w5`.
- **Finding:** The gate was one pre-push gate run during which `origin/main` stayed quiet. It no longer has to be met. Since 2026-12-14 `scripts/ship-gates.sh` reuses a passing run's verdicts after a rebase: gate 2 compares the last passing backend tree with HEAD package by package (w35/m1118, `46f3c17265`), and gates 3, 5, 14 and 15 hash their complete input sets. Since `1bc50a282f` (2026-12-20) every suite runs at once, and the dashboard runs only the tests a push can reach. A rebase onto unrelated commits re-runs only the packages they touched, so a concurrent commit now has to land within minutes to force another rebase, not within 11–34 minutes. No ruling on pushing a rebased change was needed.
- **Still to do:** the stash was made on `a1c31c6e1a` (2026-12-13). A three-way merge of it onto `4aa0685ef9` (`git merge-tree`) conflicts in 10 files: `dashboard/src/features/databases/components/__tests__/connection-info-panel.test.tsx`, `dashboard/src/features/databases/components/connection-info-panel.tsx`, `dashboard/src/features/databases/hooks/use-connection-info.ts`, `docs/ADR018/managed-postgres.md`, `lego/backend/internal/api/mcp_workspace.go`, `lego/backend/internal/api/testdata/schema.graphql`, `lego/backend/internal/postgres/lifecycle.go`, `lego/backend/internal/postgres/service.go`, `lego/operator/internal/controller/database_replicas.go`, `lego/operator/internal/controller/database_replicas_test.go`. Land this before `w5/m1058`, which changes `database_replicas.go` too. `w6/301` waits for it.
- **Next steps:**
  1. `git stash apply 1df6e1a558` on an up-to-date `main`. It is a three-way merge and also restores the stash's new files. Name it by hash: the `stash@{n}` indices move.
  2. Resolve each conflict against the commits that landed since (`git log a1c31c6e1a..origin/main -- <file>`), keeping their behaviour and this milestone's.
  3. Re-run the milestone's own tests and the module suites the resume steps above name. Then close the tasks and move the milestone to `done/` as those steps say, run `bash scripts/ship-gates.sh origin/main`, and land.
  4. Once the landing is on `main`, drop the stash: `git stash drop stash@{n}`, with `n` taken from `git stash list` for `loopx/w5/m1055`.
- **Acceptance:** the milestone's definition of done holds on `main`, and `git stash list` no longer lists `loopx/w5/m1055`.

## Landing 2026-12-21

- **The 2026-12-13 stash landed on current `main`.** `git stash apply 1df6e1a558` conflicted in the 10 files the unblock named. Each resolution keeps what landed since:
  - the Connections card's pooled URLs (w6/m1096): a replica's direct URLs follow the primary's, then the pooled URLs;
  - the GraphQL list filters (w2/117) beside `includeReplicas`, and the id-ordered list (w2/121), now sorted in `listPostgres`;
  - RFC3339Nano restart stamps (w5/m1057): a replica restart is monotonic too, and the operator orders sub-second stamps;
  - max_connections at a restart a replica takes anyway (w6/m1152), judged on the replica's own effective restart stamp;
  - MCP workspace inference (w37/023): `DatabaseWorkspace` resolves a replica id only while its Postgres declares the replica.
- **w5/m1056 and w5/m384** (`access.go`, `recovery.go`) merged without conflict. No exported Postgres verb was added since the stash's base, so the primary-only refusals still cover every write.
- **Found while reconciling:**
  - A Blueprint sync that re-declares a Postgres's replicas dropped a replica's restart stamp. It read as a change and restarted the replica again. `keepReplicaRestartStamps` (`lego/backend/internal/apps/blueprint_plan.go`) fixes it, with `TestBlueprintReadReplicasKeepTheirRestartStamps` (fails on the old code).
  - `findDatabase` answers a replica id without its cluster-wide list (`TestDatabaseWorkspaceResolvesADeclaredReadReplica`, fails on the old code).
  - The census record excusing GraphQL `databases(includeReplicas:)` is retired.
- **Parity (t005):** the re-pinned 2026-12-14 OpenAPI still declares `includeReplicasParam` (`default: true`), `databaseRole` and `primaryPostgresID`, and the conformance suite passes against it with no allowlist entry. Render opens a replica at its own dashboard page (`docs/render-artifacts/postgres-dashboard.md`). ADR018 records that as an unsigned divergence owned by [w6/301](../../../w6/done/301.md).
- **Checks:**
  - `cd lego/backend && go test ./...` and `cd dashboard && yarn lint && yarn test` (1141 files) pass.
  - `cd lego/operator && make lint` reports 0 issues. `make test` passes except three build-cache envtest specs (`build_cache_envtest_test.go:192`, `:212`, `build_failure_policy_envtest_test.go:125`). They fail the same way on a clean export of `main` on this host and pass in CI's `test (operator)`, so this change did not cause them.
  - `/simplify` shares one replica host and connection-string helper between the primary and replica paths.
- No step of the definition of done needs production.
