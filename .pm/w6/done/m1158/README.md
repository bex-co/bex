# w6 · m1158 — A Postgres read replica opens at its own dashboard pages, Info, Logs and Metrics, as on Render

**Worker:** worker6 **Goal:** a read replica's id opens at `/databases/<replica id>` with Render's replica sidebar (Info, then Monitor: Logs and Metrics) and Render's replica Info (General with a **Primary** link, the replica's compute plan, Connections, then the Log Stream section), so its override, its URLs, its logs and its metrics sit on its own page, as on Render, instead of on its Postgres's Info. **Status:** done (2026-12-21: walked on dev-6 at 1440 and 390 px; every line of the definition of done held, the override with a dev-mode OpenBao the walk added and removed)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read Render's replica pages from its public dashboard bundle — **DONE** | 45m | — |
| [t002](done/t002.md) | A replica's id reads its own logs, and its `dashboardUrl` is its own page — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | The database layout draws a replica: Render's replica sidebar, header and routes — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | A replica's Info: General with Primary, the compute plan, Connections, the Log Stream section — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | A replica's Logs and Metrics read the replica — **DONE** | 45m | t002, t003 |
| [t006](done/t006.md) | Every link to a replica lands on its page, and the old anchor redirects — **DONE** | 45m | t004 |
| [t007](done/t007.md) | Walk it on dev-6, and the docs stop saying bex has no replica page — **DONE** | 1h | t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

## Definition of done

- On dev-6, a Postgres with one read replica:
  - `/databases/<replica id>` (and `/info`) opens the replica's Info. Its sidebar has Info, then Monitor with Logs and Metrics, and nothing else. Its cards are in Render's order: General (with a **Primary** link to the Postgres's Info and the read-only Connection Pool switch with Render's tooltip), the compute plan, Connections (the replica's own hostname and URLs), then the Log Stream section.
  - The replica's Log Stream override is set and reset from its own Info, and `logStreamSettings` lists it under the replica's id after each step.
  - The Observability page's Overrides row for the replica lands on the replica's Info at `#service-log-stream`.
  - The old `/databases/<primary id>/info#service-log-stream-<replica id>` lands on the replica's Info at `#service-log-stream`, and the Postgres's Info no longer draws the replica's section.
  - Each name in the Postgres's Read Replicas field links to that replica's page.
  - The replica's Logs page shows that replica's lines only, and its Metrics page that replica's series.
- `GET /v1/logs?resource=<replica id>`, its label values, the live tail, GraphQL `logs` and MCP `list_logs` answer the replica's own lines, authorized as its Postgres (404 for an id another workspace holds). A replica's `dashboardUrl` on REST, GraphQL and MCP is its own page.
- Page tests in `dashboard/src/routes/__tests__/` cover the replica's sidebar, Info order, Primary link, Logs and Metrics, the Overrides link and the old anchor's redirect. `cd dashboard && yarn lint && yarn test`, `cd lego/backend && go test ./...` and `make lint` (from `lego/operator/`) pass.
- `docs/render-artifacts/postgres-dashboard.md` § Still apart (both places) and § Info cards' Still apart, `docs/ADR018/managed-postgres.md`'s unsigned divergence and `docs/ADR018/logs.md` no longer say bex has no replica page.

## Source + Goal linkage

- **Source:** promoted from [w6/301](../301.md) by `/loopx w6` on 2026-12-21. That note came from w6/m1099 t005 (2026-12-15): the production walk set a replica's Log Stream override from its Postgres's Info, where Render draws it on the replica's own page. It waited for [w5/m1055](../../../w5/done/m1055/README.md), done on 2026-12-21.
- **Render** ([postgres-dashboard.md](../../../../docs/render-artifacts/postgres-dashboard.md), bundle reads of 2026-11-25 and 2026-12-14):
  - § Sidebar: "A read replica gets Info and Monitor only, and its Info is also active on `/plan`."
  - § Routes: `plan` is "Plan (a replica gets its own plan page)"; the plan badge links `info#postgres-instance` for a replica whose viewer cannot update it.
  - § Info cards: General (a replica shows **Primary** where a primary lists Read Replicas; Datadog API Key is primary only), a replica's compute plan (replicas only), Connections, then the log stream override. Credentials and Networking are primary only. The Connection Pool switch is disabled on a replica: "Replicas mirror the primary database's setting. Change the primary to change this replica."
  - [Render's read replica docs](https://render.com/docs/postgresql-read-replicas), read 2026-12-21: "Read replicas always have the same compute plan and storage as their primary database and are billed accordingly." So the compute plan card shows the primary's plan, read only.
- **bex at triage** (`origin/main` `bf99132b47`):
  - w5/m1055 made a replica's id answer GraphQL `database(id:)` (`postgres.Service.GetPostgres`, `lego/backend/internal/postgres/service.go:1088`) and `databaseConnectionInfo`, with `role` and `primaryPostgresID`. The dashboard's `Database` query (`dashboard/src/features/databases/api/databases.graphql:48`) asks for neither, and `dashboard/src/features/databases/components/database-nav.tsx` says "bex has no replica pages".
  - A replica is a field of its Postgres's General card (`database-read-replicas.tsx`). Its Log Stream section is drawn on the Postgres's Info under `#service-log-stream-<replica id>` (`dashboard/src/features/observability/components/datastore-log-stream-sections.tsx`), and the Overrides row links there (`log-streams-panel.tsx`, the `POSTGRES` case, `readReplicaPrimaryId`).
  - The logs API cannot read a replica: `core.Base.findDatabase` answers 404 for a replica's id (`lego/backend/internal/core/base.go:2177-2182`), and a Postgres's own read selects its primary's and every replica's cluster (`appv1alpha1.DatabaseClustersPattern`, `lego/backend/internal/logs/loki.go`).
  - Metrics already read a replica's id (w6/m871); the Postgres's Metrics page selects a replica with `?replica=<name>` (`dashboard/src/routes/databases.$databaseId.metrics.tsx`).
  - A replica's `dashboardUrl` is its primary's (`replicaViewFrom`, `lego/backend/internal/postgres/replicas.go`), which ADR018 records as an unsigned divergence owned by this item.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and managed Postgres ([ADR009](../../../../docs/ADR009-postgresql-management.md)). It closes the "Render opens a replica at its own dashboard page" divergence in [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md) and the replica placement noted in [ADR018 § Logs](../../../../docs/ADR018/logs.md).
- **Expected outcome:** a user who follows a replica from its Postgres, from the Overrides list or from the API's `dashboardUrl` lands on the replica's own page, sets its log stream override there, copies its URLs there and reads its own logs and metrics, as on Render.
- **Why now:** w5/m1055 shipped the replica reads this needs on 2026-12-21. The replica's override, URLs and metrics already exist; only the page that holds them is missing.
- **Render parity:** included (t008). The milestone changes the dashboard and the logs API's REST, GraphQL and MCP reads, and a replica's `dashboardUrl` on all three.
- **Choices left to the tasks, by Render's behavior first:** what Render's replica `/plan`, `/recovery` and delete card draw (t001), and whether a replica's Info offers Restart (bex-api restarts a replica alone since w5/m1055). Where Render offers something on a replica that bex-api refuses on a replica id, ship the parity-sufficient page and file the rest as an inbox note.
