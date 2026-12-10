# w6 · m871 — Postgres and Key Value Metrics pages split memory as Render does, tell read replicas apart, and switch between value and percentage

**Worker:** worker6 **Goal:** a datastore's Metrics page shows Render's memory breakdown and Value/Percentage switch, and each Postgres read replica can be queried and told apart in metrics on every surface. **Status:** blocked (t001–t007 done, shipped in `18007fdc0c`; t009 done; t008 checks the Definition of done on production once a pin carries it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Datastore memory charts plot Working set, RSS and Page cache](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [Read replicas are addressable in metrics and their lag is labelled per replica](done/t002.md) — **DONE** | 2h | — |
| t003 | [The datastore Metrics toolbar switches between Value and Percentage](done/t003.md) — **DONE** | 45m | — |
| t004 | [ADR018's datastore metrics rows say what bex draws](done/t004.md) — **DONE** | 15m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t009 | [A read replica's metrics exporter reads its primary's database](done/t009.md) — **DONE** | 30m | t007 |
| t008 | [Closeout](t008.md) | 10m | t006, t007, t009 |

## Definition of done

- **Replicas, on production:** a disposable Postgres in `bex-canary` with two read replicas (deleted afterwards) shows one Replication Lag line per replica, named by replica, with no HA standby line. `GET /v1/metrics/cpu?resource=<replica id>` answers 200 with the replica's series. A database with no read replica shows no Replication Lag chart.
- **Memory:** both datastore pages plot Working set, RSS and Page cache.
- **Toolbar:** a Value/Percentage switch changes the CPU and Memory charts to percentages of their limits.
- **Tests** pin each, including the replica id on REST, GraphQL and MCP.

## Implementation notes (2026-12-09)

- **Memory (t001).** `memory_rss` and `memory_cache` are cAdvisor's resident set and page cache for the datastore's own container, beside `memory`'s working set, on REST, GraphQL and MCP; both pages draw Render's three lines. A Key Value's Working set line stays its Valkey used memory (w8-routine/061), which the Free plan's 25 MiB limit measures; its RSS and Page cache are the Valkey container's.
- **Replicas (t002).** A read replica's id, `<dpg- id>-ro-<name>`, reads that replica's own CNPG cluster wherever a Postgres id is read. A Postgres's own id now reads only its primary and HA standby (it read every replica's pods since w6/m467); the storage-used warning still reads every cluster's volumes. Lag is one series per read replica, labelled `replica`, and none for the HA standby or a Postgres without a replica. The scrape jobs now keep a replica pod's network and transaction rows, which their regexes dropped. A replica's bandwidth is refused by name: the public proxy meters it with its Postgres's ([w6/261](../../261.md)).
- **Replica page or selector.** Render gives each replica its own Metrics page; bex has no page per replica, so the Postgres's Metrics page has a Primary / read replica selector kept in the URL (`replica=<name>`), and the Network Metrics card stays on the Postgres.
- **Switch (t003).** Render's labels are "Percentage" and "Total", Percentage first, and its Disk Usage switches too; bex follows all three, keeps the unit in `u` as service Metrics does, and draws the limit at 100%.
- **Parity (t005).** Filed [w6/260](../../done/260.md) (apply lag beside replay lag) and [w6/261](../../261.md) (a replica's own bandwidth).

## Source + Goal linkage

- **Source:** `/pm-brainstorm more one aspect of render parity for w6` 2026-12-07 (metrics), item 4 (the datastore-metrics agent; the orchestrator re-checked the panel and the replica id). Re-verified against `origin/main` at `01848fa2e4` on 2026-12-09.
- **Narrowed at filing:** the proposal's Key Value memory-limit line shipped in w5/m855 on 2026-12-08 (`memory_limit` is now read for every datastore and drawn as the chart's reference line), so it is not a task here.
- **Render:**
  - [service-metrics](https://render.com/docs/service-metrics) (read 2026-12-07): Replication Lag "appears only if your database has at least one read replica".
  - The pinned spec: `/metrics/replication-lag` will "Get seconds of replica lag of a Postgres replica", `resource` "Postgres ID".
  - Render's public dashboard bundle, read without sign-in at the proposal: `ServiceMetrics-XqeFNSWJ.js` and `service-metrics-utils-C6LwJnIc.js` (2026-12-01 build; the current `ServiceMetrics-CY67cAKI.js` returned 404), `DatabaseMetrics-CY9Xv813.js` and the entry `index-oEQgs4-r.js`. `bash scripts/render-dashboard-ops.sh list` locates the current chunks. Both datastore Memory charts plot "Working set", "Resident set size (RSS)" and "Page cache" (`MEMORY`, `MEMORY_RSS`, `MEMORY_CACHE`). Each replica has its own Metrics page, filtered by `{parentId, replicaId}`, and lag lines are labelled by replica host, split into replay and apply lag. Both pages have a unit switcher; the CPU chart's limits change in percentage.
- **bex today:**
  - Datastore memory reads only `container_memory_working_set_bytes` (`lego/backend/internal/metrics/source.go:241,367`); the panel draws one working-set line per pod.
  - A replica's id is `<primary>-ro-<name>` (`lego/backend/internal/postgres/service.go:277-287`), but metrics resolve ids with `findDatabase` (`lego/backend/internal/core/base.go:2040`), so a replica id answers 404.
  - Lag lines carry opaque instance hashes and include the HA standby (`metrics/source.go`, `metrics/datastore.go`).
  - A database without replicas still draws a Replication Lag box (`dashboard/src/features/metrics/components/datastore-metrics-panel.tsx:513`, `replicationLagPendingHA`).
  - The toolbar has only the time range, while REST/GraphQL/MCP accept `percentage` for datastores (w34-routine/m589).
  - Line numbers were read at `51b7f26979` and re-checked at `01848fa2e4`; re-find them with `grep` before editing.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); ADR018's Extended metrics row.
- **Expected outcome:** with several replicas, a user sees which one lags, and CLI or MCP reads of a replica id work; Postgres page cache is told apart from process memory.
- **Why now:** replica ids already appear on every surface (w5/066) but 404 in metrics, and HA plus read replicas are sold on paid plans (w1/m22, w2/m171).
- **Left to the worker, reported under `decisions:`:** whether the dashboard gives each replica its own Metrics page, as Render does, or a replica selector on the primary's page.
- **Not in this milestone:** the Postgres Events overlay (not researched in depth); Render's flag-gated Table Scans, Transaction Exhaustion and Database Size charts.
- **Render parity included:** REST, GraphQL, MCP and the dashboard change.
