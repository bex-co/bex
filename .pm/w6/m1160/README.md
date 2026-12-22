# w6 · m1160 — A read replica's name is editable from its Info with its id kept, and its Apps and version-upgrade pages draw, as on Render

**Worker:** worker6 **Goal:** a member who can update a Postgres renames one of its read replicas from the replica's own Info, as on Render, and the replica keeps its id, URLs, hostnames, log stream override, metrics and logs; a replica's `/apps` draws the Apps page with admin apps that connect to the replica, and its `/version-upgrade` draws the version-upgrade page, as Render's routes do. ADR018's unsigned divergence for both is gone. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A replica's id and every object derived from it come from a stored key, not its name | 1h | — |
| [t002](t002.md) | bex-api resolves, reports and admits replicas by their key | 1h | t001 |
| [t003](t003.md) | Renaming a replica by its id on GraphQL, REST and MCP | 45m | t002 |
| [t004](t004.md) | The replica's Info edits its name | 45m | t003 |
| [t005](t005.md) | A replica's `/apps` draws the Apps page, and its admin apps connect to the replica | 1h | t002 |
| [t006](t006.md) | A replica's `/version-upgrade` draws the version-upgrade page | 45m | — |
| [t007](t007.md) | Walk a renamed replica, its Apps and its version-upgrade page on production | 1h | t004, t005, t006 |
| [t008](t008.md) | Render parity | 30m | t007 |
| [t009](t009.md) | Simplify | 15m | t008 |
| [t010](t010.md) | Test coverage | 30m | t008 |
| [t011](t011.md) | Closeout | 10m | t009, t010 |

Total: **11 tasks, about 7h40m**.

## Definition of done

- In `bex-canary` on production, a disposable paid Postgres's read replica is renamed from the replica's Info. Afterwards:
  - its id (`<database id>-ro-<the name it was created with>`), its `dashboardUrl` and the dashboard URL that was open are unchanged;
  - its internal and external hostnames, pooled hosts and connection strings are unchanged, and a `psql` session over the external URL still connects;
  - its log stream override and its Logs and Metrics pages still read the same series, with no gap from the rename;
  - REST, GraphQL and MCP read the new `name` for it, on the replica's own read and in the Postgres's `readReplicas`, and the Postgres's Read Replicas field shows it.
- No pod of the replica restarts for a rename: its CNPG cluster, Services, Pooler and certificate names do not change.
- A replica declared before this milestone reconciles to exactly the objects it had (no key stored, same names), and adding a replica with a name another replica was created under (a renamed one's old name) gets an id of its own.
- `/databases/<replica id>/apps` (and Render's `/d/<replica id>/apps`) draws the Apps page, still with no sidebar entry; Deploy app creates an admin app connected to the replica's own internal host, and the page then shows it as deployed for the replica, not for its Postgres.
- `/databases/<replica id>/version-upgrade` draws the version-upgrade page with what Render's page shows a replica, and its actions answer as recorded in t006.
- `docs/ADR018/managed-postgres.md` no longer lists either as an unsigned divergence, and `docs/render-artifacts/postgres-dashboard.md` § Read replica pages says what bex does.
- `make test` (from `lego/operator/`), `go test ./...` in `lego/backend`, `make lint`, and `yarn lint && yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** [w6/321](../done/321.md), filed by w6/m1158/t008 on 2026-12-21 and promoted by `/loopx w6` on 2026-12-22 at `origin/main` `61f2eb6cc3`.
  - **Render** ([postgres-dashboard.md § Read replica pages](../../../docs/render-artifacts/postgres-dashboard.md#read-replica-pages-w6m1158), bundle `index-BUhC__N2.js` read 2026-12-21): a replica's General has Name, "A unique name for your database.", editable with update permission. Its routes draw `apps` as "the same Apps page as a primary (pgAdmin, PgHero)" with no sidebar entry, and `version-upgrade` as "the same page as a primary", which nothing on a replica's pages links. Render's replica id does not depend on its name.
  - **bex at `61f2eb6cc3`:**
    - A replica's id is `<database id>-ro-<name>` (`appv1alpha1.ReadReplicaID`, `lego/types/v1alpha1/replicanames.go:83`), and so are its Service and its Pooler's (`ReadReplicaServiceName`, `ReadReplicaPoolerName`), its CNPG cluster (`ReadReplicaClusterName`, a digest of the name), pg-sni-proxy's hostnames and egress metering id (`lego/operator/cmd/pg-sni-proxy/main.go:240-244`), the Datadog database id (`lego/operator/internal/controller/database_replicas.go:209`), and `status.readReplicaStatuses[].name`. Changing a name today removes one replica and creates another.
    - bex-api parses a replica id back into a name (`core.SplitReadReplicaID`, `lego/backend/internal/core/datastore_status.go:163`) in 19 files across logs, metrics, log streams, log forwarding, the metrics stream, egress, `byid` and the Postgres views.
    - `renameDatabase` and `PATCH /v1/postgres/{id}` reach `fetchToChange` → `fetchPrimaryOnlyDatabase`, which answers a replica id with `400 POSTGRES_REPLICA_PRIMARY_ONLY` (`lego/backend/internal/postgres/replicas.go:82`).
    - The admin apps are GraphQL only (`postgresAdminApps`, `deployPostgresAdminApp`, `lego/backend/internal/apps/postgres_admin_apps.go`) and authorize a `dpg-` id through `AuthorizeDatabase`. A replica id names no Database there.
    - The dashboard's `/apps` and `/version-upgrade` routes send a replica id to its Info (`replicaLandsOnInfo`, `dashboard/src/features/databases/lib/database-pages.ts:148`). The replica's General draws its name as a fact (`dashboard/src/features/databases/pages/read-replica-info-page.tsx`), where a primary's uses `database-name-row.tsx`.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). The two differences are unsigned in [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md). Under the parity rule, an unsigned divergence is built, not parked on a sign-off.
- **Expected outcome:** renaming a replica in the dashboard behaves as on Render. Its connection strings, its overrides and its history stay with it. A replica's Apps and version-upgrade URLs open pages instead of redirecting.
- **Why now:** w6/m1158 shipped the replica's own pages on 2026-12-21, and these are the last two differences on them that need building. Until they are built they stand in ADR018 as unsigned divergences, which the parity rule does not allow to stay.
- **Design (the item's open choice, decided for parity):** keep the id format w5/066 shipped. A replica gets an optional stored key (`spec.readReplicas[].key` or equivalent): empty means its name, so no replica declared before this milestone changes. A rename stores the old name as the key and changes only `name`. Every derived object takes the key. Render's `readReplicasInput` is `{name}`, so REST `PATCH`, GraphQL `setDatabaseReadReplicas`, MCP and Blueprints still match replicas by name, and a kept replica keeps its key.
- **Render parity task included (t008):** the change touches GraphQL, REST and MCP (a rename by replica id, the admin apps for a replica id, and the replica views' `id` and `name`) and the dashboard.
- **Related, not duplicated:** [w6/m1158](../done/m1158/README.md) built the replica's pages. The other lines in its Still apart (the Configuration Overrides card, the plan badge's link for a viewer who cannot update, the typed delete confirmation, a primary's Logs) are outside this milestone.
