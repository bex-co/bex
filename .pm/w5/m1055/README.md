# w5 · m1055 — Addressable Postgres read replicas (`includeReplicas`, replica ID endpoints, `primaryPostgresID`) and Dashboard replica connection strings

**Worker:** worker5 **Goal:** Expose Postgres read replicas as addressable `role: "replica"` resources across REST, GraphQL, and MCP (`includeReplicas`, `GET`/`connection-info`/`restart` by replica ID) and surface direct replica connection strings in the Dashboard. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Synthesize `role: "replica"` + `primaryPostgresID` views, honor `includeReplicas` (default `true`) on `GET /v1/postgres`, serve `GET /v1/postgres/{replicaId}` and MCP reads, and retire `listQueryOmissions["list-postgres"]["includeReplicas"]` | 1h30m | — |
| [t002](t002.md) | Support replica IDs on `GET /v1/postgres/{replicaId}/connection-info`, GraphQL `databaseConnectionInfo`, and `POST /v1/postgres/{replicaId}/restart` (restarting only that replica CNPG Cluster; refusing primary-only writes with 400) | 1h15m | t001 |
| [t003](t003.md) | Wire `readReplicaConnectionStrings` in `use-connection-info.ts` and render per-replica direct Internal and External connection strings in `ConnectionInfoPanel` | 1h | t001 |
| [t004](t004.md) | Update `docs/ADR018/managed-postgres.md` and `rendertest` conformance / replica lifecycle tests across REST, GraphQL, MCP, and Dashboard | 45m | t002, t003 |
| [t005](t005.md) | Render parity | 25m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- `GET /v1/postgres` (omitted or `includeReplicas=true`) returns primary rows (`role: "primary"`) and replica rows (`id: "<primary>-ro-<name>"`, `role: "replica"`, `primaryPostgresID: "<primary>"`, `readReplicas: []`, `highAvailabilityEnabled: false`) conforming to pinned `postgres` OpenAPI schema; `includeReplicas=false` returns primaries only; `listQueryOmissions["list-postgres"]` is retired from `lego/backend/internal/api/list_query_contract_test.go`.
- `GET /v1/postgres/{replicaId}`, MCP `get_postgres` / `list_postgres_instances`, `GET /v1/postgres/{replicaId}/connection-info`, GraphQL `databaseConnectionInfo`, and `POST /v1/postgres/{replicaId}/restart` succeed for an authorized replica ID (restarting only that replica's CNPG Cluster, not the primary), enforce the primary's workspace/role/scoped-key permissions, and return `404` for nonexistent/cross-workspace replica IDs; primary-only writes (`PATCH`, `DELETE`, `suspend`, `resume`, `failover`, `recovery`, `credentials`, `export`) addressed to a replica ID return a named `400` pointing to `primaryPostgresID`.
- Revealing connection info on a Postgres with read replicas in the Dashboard displays and copies each replica's direct Internal and External connection strings (`use-connection-info.ts` no longer hardcodes `readReplicaConnectionStrings: []`).
- Backend, operator, and dashboard test suites pass.

## Source + Goal linkage

- **Source:** w5 brainstorm round 20, item 1, verified 2026-12-12 at `origin/main@dcfaac9296` against pinned `lego/backend/internal/api/openapi/render-public-api-1.json` (`list-postgres` `includeReplicasParam` `default: true`, `databaseRole: ["primary", "replica"]`, `postgres.primaryPostgresID`), [Render Read Replicas](https://render.com/docs/postgresql-read-replicas), [Render List Postgres](https://api-docs.render.com/reference/list-postgres), `lego/backend/internal/api/list_query_contract_test.go:40`, `lego/backend/internal/postgres/{service,rest,mcp}.go`, and `dashboard/src/features/databases/hooks/use-connection-info.ts:33`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)) and managed Postgres ([ADR009](../../../docs/ADR009-postgresql-management.md)); closes the unsigned `includeReplicas` divergence in [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md#ha--failover--read-replicas).
- **Expected outcome:** Render API, CLI, SDK, and Terraform clients that follow `readReplicas[].id` into `GET`, `connection-info`, and `restart` work instead of receiving `404`, and Dashboard users can reveal and copy direct replica URLs.
- **Why now:** `w6/m871` already made `<primary>-ro-<name>` addressable on `/v1/metrics/*`, leaving CRUD/connection-info/restart as an unsigned OpenAPI divergence and Dashboard reveal silently dropping already-queried GraphQL replica strings.
- **Render parity included (`t005`):** Changes REST, GraphQL, MCP, and Dashboard customer-facing Postgres surfaces.
- **Recommendations recorded under ADR008 Render parity first (not user decisions):** Keep the derived `<primary>-ro-<name>` replica ID format already exposed by `readReplicas[].id` and `/v1/metrics/*`; default GraphQL `databases(includeReplicas:)` to `false` so existing Dashboard primary tables do not duplicate replica rows while REST `GET /v1/postgres` and MCP `list_postgres_instances` follow Render's `includeReplicas=true` default; render direct replica connection strings inside the primary's `ConnectionInfoPanel` (matching `AccessControlPanel`'s pooled replica layout) rather than building separate `/d/<replicaId>` pages in this milestone.
