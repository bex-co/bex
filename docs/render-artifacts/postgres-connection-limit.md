# Where Render shows a Postgres plan's connection limit (w6/m459 t001, w6/138)

Read on 2026-11-17 from Render's docs and their screenshots; no live Render session was available. The Metrics row was read on 2026-11-18 from Render's production dashboard code (w6/138). The Key Value counterpart is in [key-value.md](key-value.md#where-render-shows-the-connection-limit-w6m459-t001-2026-11-17).

Render does have a connection limit per Postgres plan: render.com/docs/compute-plans § Render Postgres plans groups the plans under 100, 200, 400 and 500 connections ("The compute plan only determines your database instance's RAM, CPU, and connection limit"), and render.com/docs/postgresql-creating-connecting § Connection limits gives the same table by RAM. bex carries the figure as `tiers.PostgresTier.MaxConnections` (w6/134).

| Render surface | Shows the limit? | Source |
| --- | --- | --- |
| `/new/database` plan cards | No. Each card shows the plan name, RAM, price and CPU only ("Basic-256mb 256 MB (RAM) $6 / month 0.1 CPU") | render.com/docs/postgresql-creating-connecting step 6, "select a compute plan for your database. This determines its available CPU and RAM", screenshot `pg-instance-types.png` ("Selecting a Postgres compute plan") |
| Info page | Not shown in any of Render's screenshots or text. The docs point to the Info page for connection details only (`postgresql-connection-details.png`) | render.com/docs/postgresql-creating-connecting |
| Metrics page, Active Connections chart | Yes: "Limit 100" beside the title on every plan under 8 GB, as the Key Value chart reads "Limit 250" | Render's dashboard code, read 2026-11-18 (below); render.com/docs/service-metrics § Database activity names the chart; `postgresql-metrics.png` shows only the Memory chart ("Plan limit 4 GB") |
| REST, MCP, Blueprint | No plan catalog | render.com/docs/compute-plans |

So bex's Postgres create and plan pickers show no connection limit (w6/m459 t002, t004).

## The Active Connections chart (w6/138, 2026-11-18)

No screenshot of Render's Postgres chart shows its header, and the repository holds no Render dashboard login. Render's dashboard code is public, though: `https://dashboard.render.com/login` loads `assets/index-KWK7ZvXU.js` without a session, and its route table loads the database Metrics page from `assets/DatabaseMetrics-BbWQy-0B.js` (through `AsyncComponents-DBIK2D2p.js`). That chunk, read on 2026-11-18, renders the Postgres chart as the Key Value one in `index-KWK7ZvXU.js`, which drew "Limit 250" in `kv-active-connections.png`:

- **Title:** "Active Connections", with the tooltip "Shows the number of active client connections. Useful for tracking connection spikes or avoiding connection limits."
- **Subtitle:** a "Limit" link to the database's Plan page, then the limit as a whole number in the locale's grouping (`toLocaleString()`).
- **The figure:** the latest point of the database's `CONNECTIONS_LIMIT` metric, or the plan's `maxConnections` when that series is empty. Render's OpenTelemetry stream carries the same figure as `render.postgres.connection.limit`, "the maximum number of concurrent connections supported by a particular Render Postgres instance (as determined by its compute plan)" (render.com/docs/metrics-streams-reference, added 2025-04-17 beside `render.keyvalue.connection.limit`).
- **The plot:** the limit series is passed to the chart as its limit, as the Key Value chart's is. Render's Key Value screenshot draws its 0 to 25 axis under "Limit 250", so the limit does not stretch the axis.

So a `basic-1gb` database reads "Limit 100". bex's chart reads the same since w6/138, from GraphQL `databaseInstanceTypes.maxConnections` (`tiers.PostgresTier.MaxConnections`). Like bex's Key Value chart, it reads the current plan's figure and draws no limit line. Its "Limit" is plain text, as on bex's CPU, Memory and Key Value charts, where Render's links to the Plan page.

## The server runs the limit plus 3 (w6/m1152, 2026-12-14)

The limit every Render surface states is not the server's `max_connections`. On the `basic_256mb` read for [postgres-wal-settings.md](postgres-wal-settings.md#the-settings) on 2026-12-01, a plan Render sells with 100 connections, `pg_settings` reads `max_connections` 103 from Render's configuration file. That is the plan's 100 plus PostgreSQL's default `superuser_reserved_connections` of 3, so a Render tenant can hold the plan's 100 connections.

bex's server runs the same figure from w6/m1152 (`tiers.PostgresTier.ServerMaxConnections`), while the chart's "Limit", GraphQL `databaseInstanceTypes.maxConnections` and the metrics stream's `render.postgres.connection.limit` keep stating 100, as Render's do ([ADR009 § Server connection limit](../ADR009-postgresql-management.md#server-connection-limit-w6134-2026-11-17)).

**Unread:** Render's server figure for its 200- and 400-connection plans, and its `superuser_reserved_connections` itself. bex applies the same plus 3 to every plan, inferred from this one database; w6/296 reads the setting to confirm it.

## The memory limit is the plan's RAM (w6/m1156, 2026-12-21)

Render's REST `GET /v1/metrics/memory-limit` reads 268,435,460 bytes, 256 MiB, for the reference `basic_256mb` (PostgreSQL 17, 1 GB, the database of [postgres-wal-settings.md](postgres-wal-settings.md)), and `/v1/metrics/memory` read 155–163 MB with at most 1 active connection. Both were read only, on 2026-12-21, with the Render CLI's login. Render's dashboard draws the database's Memory chart against "Plan limit" (`postgresql-metrics.png`, "Plan limit 4 GB"). What Render's container allows beyond the plan's 256 MiB is not observable; Render runs no CloudNativePG instance manager inside it, and the plan sells "Max 100 connections" (render.com/docs/compute-plans).

bex runs a `free` or `basic-256mb` instance in a 512 Mi container, so it holds the plan's 100 connections beside bex's own overhead, and keeps PostgreSQL's settings on the plan's 256 MB. Every surface still states the plan's memory: REST `/v1/metrics/memory-limit`, GraphQL `MEMORY_LIMIT` and MCP `get_metrics` `memory_limit` read 268,435,456 bytes, and the Memory chart reads "Limit 256 MiB" ([ADR009 § Instance container memory](../ADR009-postgresql-management.md#instance-container-memory-w6m1156-2026-12-21)).
