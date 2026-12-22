# w6 · m1160 — A read replica's name is editable from its Info with its id kept, and its Apps and version-upgrade pages draw, as on Render

**Worker:** worker6 **Goal:** a member who can update a Postgres renames one of its read replicas from the replica's own Info, as on Render, and the replica keeps its id, URLs, hostnames, log stream override, metrics and logs; a replica's `/apps` draws the Apps page with admin apps that connect to the replica, and its `/version-upgrade` draws the version-upgrade page, as Render's routes do. ADR018's unsigned divergence for both is gone. **Status:** done (2026-12-22)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A replica's id and every object derived from it come from a stored key, not its name — **DONE** | 1h | — |
| [t002](done/t002.md) | bex-api resolves, reports and admits replicas by their key — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Renaming a replica by its id on GraphQL, REST and MCP — **DONE** | 45m | t002 |
| [t004](done/t004.md) | The replica's Info edits its name — **DONE** | 45m | t003 |
| [t005](done/t005.md) | A replica's `/apps` draws the Apps page, and its admin apps connect to the replica — **DONE** | 1h | t002 |
| [t006](done/t006.md) | A replica's `/version-upgrade` draws the version-upgrade page — **DONE** | 45m | — |
| [t007](done/t007.md) | Walk a renamed replica, its Apps and its version-upgrade page on production — **DONE** | 1h | t004, t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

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

## Progress

- **2026-12-22, `/loopx w6`:** t001–t006 shipped in `6fba91ee48` and the milestone is parked until production runs it (``pin must carry `6fba91ee48` ``). What shipped:
  - A replica's key is `spec.readReplicas[].key` (`DatabaseReadReplica.IDKey`, its name when empty). The operator, pg-sni-proxy and bex-api derive every object, id and status entry from it (`TestARenamedReadReplicaKeepsEveryObject`, `TestARenamedReplicaKeepsItsHostsAndMeter`, `TestARenamedReplicaAnswersUnderItsKey`).
  - `renameDatabase`, REST `PATCH /v1/postgres/{replica id}` and MCP `update_postgres` rename by id (`renameReadReplica`): a free-form name unique among the replicas (`409 CONFLICT`), restart-free, any other field still `400 POSTGRES_REPLICA_PRIMARY_ONLY` (`TestRenamingAReplicaKeepsItsID`, `TestRenderConformancePostgresReadReplicas`).
  - A set replaced by name keeps keys and gives a new replica named after another's key `<name>-2` (`postgres.ReplaceReadReplicas`, `TestReplaceReadReplicas`, `TestBlueprintReadReplicasKeepTheirKeys`).
  - Admin apps take a replica id and connect to the replica's own host (`TestAReplicasAdminAppsConnectToTheReplica`).
  - Dashboard: the replica's Name edits through `renameDatabase` and re-reads its Postgres; `/apps` draws for the replica; `/version-upgrade` draws nothing under the header, since Render's `VersionUpgrade` returns `null` unless `plan !== FREE && role === PRIMARY` (recorded in [postgres-dashboard.md § Read replica pages](../../../../docs/render-artifacts/postgres-dashboard.md#read-replica-pages-w6m1158)). The routes table there said "the same page as a primary"; it now says what the module does, so t007 step 4 checks the empty page.
  - ADR018 no longer lists either divergence, and ADR009 § Named read replicas records the key.
- **Next (t007):** once the pin carries `6fba91ee48`, walk the definition of done on production, then t008 (parity), t009 (`/simplify` already ran over t001–t006), t010 and t011.

## Unblocked 2026-12-22

- **Affected:** w6/m1160/t007–t011.
- **Source:** verified evidence. The newest deploy pin on `origin/main` (`c4a373050d`, `chore(deploy): pin platform images to ef22e67e8d9f`) carries `6fba91ee48`: `git merge-base --is-ancestor 6fba91ee48 ef22e67e8d9f` holds, and `scripts/loopx-guard.py board w6` listed the milestone under `blocked.ready`.
- **Remaining gates:** none. The `bex-api`, `bex-controller-manager` and `pg-sni-proxy` run that pin's `bex-operator@sha256:52555a41b1a8…`, and the `dashboard` its `bex-dashboard@sha256:bab4357d5134…` (read through `fetch-app-kubeconfig.sh`'s kubeconfig).
- **Next:** t007 walks the definition of done on production in `bex-canary` with a disposable `basic-1gb` Postgres (10 GB, the replica minimum) and one read replica, deleted afterwards, then t008–t011.

## Closed 2026-12-22

- **t007:** walked on production pin `ef22e67e8d9f` in `bex-canary` with a disposable `basic-1gb` Postgres, two read replicas and a Free PgHero, all deleted and checked 404, at $0.0121 list price ([t007](done/t007.md)).
  - Four renames of a replica (Info at 1440 and 390 px, REST, MCP) changed no object's UID, host, connection string or override.
  - An open `psql` session stayed on one backend through them, and Logs and Metrics ran on without a gap.
  - A second replica named after the first's former name got `-ro-reports-2`.
  - PgHero deployed from the replica's Apps connected to the replica.
  - The version-upgrade page drew nothing and sent no request of its own.
  - No replica declared before the deploy exists on production, so that line of the definition of done rests on `TestARenamedReadReplicaKeepsEveryObject` and on the fixture's unkeyed replica, which carried the pre-milestone names.
- **t008:** REST, GraphQL and MCP agree on a renamed replica's id, name and refusals. The Blueprint name matching is recorded in `blueprint-pages.md`. `postgres-admin-apps.md` now says a replica's `apps` route draws the page. The override row's composed name is filed as [w6/340](../../340.md).
- **t009:** `/simplify` reused `core.ReadReplicaStatus` in two lookups, merged `renameReadReplica`'s exits and corrected the comments still naming a replica's id by its name.
- **t010:** four tests for a renamed replica in the log forwarder, the metrics stream, Logs and Restart, each failing with its code reverted.

## Source + Goal linkage

- **Source:** [w6/321](../321.md), filed by w6/m1158/t008 on 2026-12-21 and promoted by `/loopx w6` on 2026-12-22 at `origin/main` `61f2eb6cc3`.
  - **Render** ([postgres-dashboard.md § Read replica pages](../../../../docs/render-artifacts/postgres-dashboard.md#read-replica-pages-w6m1158), bundle `index-BUhC__N2.js` read 2026-12-21): a replica's General has Name, "A unique name for your database.", editable with update permission. Its routes draw `apps` as "the same Apps page as a primary (pgAdmin, PgHero)" with no sidebar entry, and `version-upgrade` as "the same page as a primary", which nothing on a replica's pages links. Render's replica id does not depend on its name.
  - **bex at `61f2eb6cc3`:**
    - A replica's id is `<database id>-ro-<name>` (`appv1alpha1.ReadReplicaID`, `lego/types/v1alpha1/replicanames.go:83`), and so are its Service and its Pooler's (`ReadReplicaServiceName`, `ReadReplicaPoolerName`), its CNPG cluster (`ReadReplicaClusterName`, a digest of the name), pg-sni-proxy's hostnames and egress metering id (`lego/operator/cmd/pg-sni-proxy/main.go:240-244`), the Datadog database id (`lego/operator/internal/controller/database_replicas.go:209`), and `status.readReplicaStatuses[].name`. Changing a name today removes one replica and creates another.
    - bex-api parses a replica id back into a name (`core.SplitReadReplicaID`, `lego/backend/internal/core/datastore_status.go:163`) in 19 files across logs, metrics, log streams, log forwarding, the metrics stream, egress, `byid` and the Postgres views.
    - `renameDatabase` and `PATCH /v1/postgres/{id}` reach `fetchToChange` → `fetchPrimaryOnlyDatabase`, which answers a replica id with `400 POSTGRES_REPLICA_PRIMARY_ONLY` (`lego/backend/internal/postgres/replicas.go:82`).
    - The admin apps are GraphQL only (`postgresAdminApps`, `deployPostgresAdminApp`, `lego/backend/internal/apps/postgres_admin_apps.go`) and authorize a `dpg-` id through `AuthorizeDatabase`. A replica id names no Database there.
    - The dashboard's `/apps` and `/version-upgrade` routes send a replica id to its Info (`replicaLandsOnInfo`, `dashboard/src/features/databases/lib/database-pages.ts:148`). The replica's General draws its name as a fact (`dashboard/src/features/databases/pages/read-replica-info-page.tsx`), where a primary's uses `database-name-row.tsx`.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The two differences are unsigned in [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md). Under the parity rule, an unsigned divergence is built, not parked on a sign-off.
- **Expected outcome:** renaming a replica in the dashboard behaves as on Render. Its connection strings, its overrides and its history stay with it. A replica's Apps and version-upgrade URLs open pages instead of redirecting.
- **Why now:** w6/m1158 shipped the replica's own pages on 2026-12-21, and these are the last two differences on them that need building. Until they are built they stand in ADR018 as unsigned divergences, which the parity rule does not allow to stay.
- **Design (the item's open choice, decided for parity):** keep the id format w5/066 shipped. A replica gets an optional stored key (`spec.readReplicas[].key` or equivalent): empty means its name, so no replica declared before this milestone changes. A rename stores the old name as the key and changes only `name`. Every derived object takes the key. Render's `readReplicasInput` is `{name}`, so REST `PATCH`, GraphQL `setDatabaseReadReplicas`, MCP and Blueprints still match replicas by name, and a kept replica keeps its key.
- **Render parity task included (t008):** the change touches GraphQL, REST and MCP (a rename by replica id, the admin apps for a replica id, and the replica views' `id` and `name`) and the dashboard.
- **Related, not duplicated:** [w6/m1158](../m1158/README.md) built the replica's pages. The other lines in its Still apart (the Configuration Overrides card, the plan badge's link for a viewer who cannot update, the typed delete confirmation, a primary's Logs) are outside this milestone.
