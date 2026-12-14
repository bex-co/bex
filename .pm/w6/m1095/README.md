# w6 · m1095 — A Postgres's pooled internal URL is its direct internal URL on port 6432, as on Render

**Worker:** worker6 **Goal:** with pooling on, `<id>-a:6432` reaches PgBouncer and `<id>-a:5432` reaches the primary. REST, GraphQL, MCP, the dashboard and Blueprints' `connectionPoolString` hand out that URL, for the primary and for each read replica. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Design: one host, PgBouncer on 6432 and the primary on 5432](t001.md) | 1h | — |
| t002 | [The operator serves PgBouncer on the direct host's port 6432](t002.md) | 2h | t001, w22/072 |
| t003 | [REST, GraphQL, MCP and Blueprints hand out the direct host on 6432](t003.md) | 1h | t002 |
| t004 | [Verify on dev-6, across a failover](t004.md) | 1h | t003 |
| t005 | [Check a pooled service on production](t005.md) | 30m | t004 |
| t006 | [Render parity](t006.md) | 20m | t005 |
| t007 | [Simplify](t007.md) | 15m | t006 |
| t008 | [Test coverage](t008.md) | 30m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

## Definition of done

- With pooling on, the pooled internal URL on REST, GraphQL, MCP and the dashboard is the direct internal URL with port 6432. So is `fromDatabase … connectionPoolString`. A read replica's pooled URL follows its own direct host the same way.
- From a workspace service on dev-6:
  - `<id>-a:6432` goes through PgBouncer, and `<id>-a:5432` connects directly (`LISTEN`/`NOTIFY` works).
  - Both reconnect after a failover.
- URLs handed out before the change, `<id>-pooler.<ns>.svc:6432`, keep working.
- On production, a disposable pooled Postgres in `bex-canary` serves a web service through `connectionPoolString`, on the `<id>-a` host and port 6432 (t005).
- If t001 finds no safe design, the milestone is parked with its findings and a question for the user. Nothing lossy ships.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 3, filed by the user's `/pm them to w6`. Researched at `3ff0f9d63f` and filed at `464493d68b`.
  - **Render** ([postgresql-connection-pooling](https://render.com/docs/postgresql-connection-pooling), read 2026-12-13):
    - "These URLs are _almost_ identical to your database's _direct_ connection URLs, with one difference: they use the PgBouncer port `6432` instead of defaulting to the standard PostgreSQL port `5432`."
    - The Blueprint example value: `postgresql://USER:PASSWORD@DATABASE_HOST:6432/DATABASE`.
  - **bex at `464493d68b`:**
    - The direct internal URL uses the bare `<id>-a` (`lego/backend/internal/postgres/service.go:1426`, from [w22/072](../../w22/blocked/072.md)'s shipped operator half).
    - The pooled one uses `poolerInternalHost(d)`, which is `<id>-pooler.<ns>.svc` (`service.go:1471-1476`, `:1580-1583`).
    - The operator stamps that host in `status.poolerHost` (`database_controller.go:1749`, replicas `:2677`) and in the `connectionPoolString` Secret's `uri` (`:1866`).
  - The external pooled URL on its own `-pool` host is a signed-off difference (w2/m316, ADR018 § Managed Postgres). It does not cover the internal one.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first), and [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md), row "Access control (IP allowlist) · users · pooler".
- **Expected outcome:** Render's own advice works inside bex: switch `DATABASE_URL` to port 6432 to go through the pool. A migrating team's hand-written pooled URL keeps working.
- **Why now:** w22/072 has just made the direct host Render's `<id>-a`. The pooled URL is now the only internal URL whose shape differs from Render's.
- **Dependency:** t002 waits for w22/072's stash (`loopx/w22/072`) to land. That stash changes the same host plumbing: `DatabasePrivateHost`, `dialURI` and the Secret's `uri`. t001 can start now.
- **Render parity task included (t006):** the URL appears on REST, GraphQL, MCP, the dashboard and Blueprints.
