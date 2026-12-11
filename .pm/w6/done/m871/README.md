# w6 · m871 — Postgres and Key Value Metrics pages split memory as Render does, tell read replicas apart, and switch between value and percentage

**Worker:** worker6 **Goal:** a datastore's Metrics page shows Render's memory breakdown and Value/Percentage switch, and each Postgres read replica can be queried and told apart in metrics on every surface. **Status:** done (shipped in `18007fdc0c` and `5ffd9bf5c8`; the Definition of done held on production pin `58b9a011d998` on 2026-12-10)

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
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007, t009 |

## Definition of done

- **Replicas, on production:** a disposable Postgres in `bex-canary` with two read replicas (deleted afterwards) shows one Replication Lag line per replica, named by replica, with no HA standby line. `GET /v1/metrics/cpu?resource=<replica id>` answers 200 with the replica's series. A database with no read replica shows no Replication Lag chart.
- **Memory:** both datastore pages plot Working set, RSS and Page cache.
- **Toolbar:** a Value/Percentage switch changes the CPU and Memory charts to percentages of their limits.
- **Tests** pin each, including the replica id on REST, GraphQL and MCP.

## Implementation notes (2026-12-09)

- **Memory (t001).** `memory_rss` and `memory_cache` are cAdvisor's resident set and page cache for the datastore's own container, beside `memory`'s working set, on REST, GraphQL and MCP; both pages draw Render's three lines. A Key Value's Working set line stays its Valkey used memory (w8-routine/061), which the Free plan's 25 MiB limit measures; its RSS and Page cache are the Valkey container's.
- **Replicas (t002).** A read replica's id, `<dpg- id>-ro-<name>`, reads that replica's own CNPG cluster wherever a Postgres id is read. A Postgres's own id now reads only its primary and HA standby (it read every replica's pods since w6/m467); the storage-used warning still reads every cluster's volumes. Lag is one series per read replica, labelled `replica`, and none for the HA standby or a Postgres without a replica. The scrape jobs now keep a replica pod's network and transaction rows, which their regexes dropped. A replica's bandwidth is refused by name: the public proxy meters it with its Postgres's ([w6/261](../../done/261.md)).
- **Replica page or selector.** Render gives each replica its own Metrics page; bex has no page per replica, so the Postgres's Metrics page has a Primary / read replica selector kept in the URL (`replica=<name>`), and the Network Metrics card stays on the Postgres.
- **Switch (t003).** Render's labels are "Percentage" and "Total", Percentage first, and its Disk Usage switches too; bex follows all three, keeps the unit in `u` as service Metrics does, and draws the limit at 100%.
- **Parity (t005).** Filed [w6/260](../../done/260.md) (apply lag beside replay lag) and [w6/261](../../done/261.md) (a replica's own bandwidth).

## Unblocked 2026-12-10

- **Affected:** w6/m871 t008.
- **Source:** verified evidence. The newest deploy pin on `origin/main` (`8e2218f0c1`, `chore(deploy): pin platform images to 9ef8575b234c`) carries `18007fdc0c`: `git merge-base --is-ancestor 18007fdc0c 9ef8575b234c` holds. It does not carry w33/m896's apply lag (`e6d6f368aa`), so production still draws one lag line per read replica.
- **Remaining gates:** none.
- **Next:** t008 checks the Definition of done on production as the QA user, on a disposable Postgres with two read replicas in bex's `bex-canary` fixture workspace deleted afterwards, then closes the milestone.

## Production check 2026-12-10 (not closed)

Checked on production pin `9ef8575b234c` as the QA user in bex's `bex-canary` fixture workspace, 05:07–05:29Z, at 1440 px. The `bex-api` and `dashboard` pods ran the pin's `bex-operator@sha256:86b69bd0ee1a…` and `bex-dashboard@sha256:358460dc71f6…`, read through the admin kubeconfig.

Fixtures:

- `qa-20261210-m871-ha` (`dpg-dcd37dhivvnc73bhgpgg`, disposable): `1c-2g`, 10 GB, high availability, read replicas `reader-a` and `reader-b`.
- `qa-20261210-m871-solo` (`dpg-dcd37dm58ujs73c7uf7g`, disposable): Free, no replica.
- The Key Value `qa-20261110-81b5-kv` (`red-dbpf5q5me2kc73f2l0og`), left by an earlier QA run. It was only read.

Both Postgres were created through `POST /v1/postgres` at 05:08:06Z. They were deleted at 05:28Z (`DELETE` 204, then `GET` 404), and their CNPG clusters, pods and volumes were gone by 05:29Z. The QA session was revoked (`qa-login.sh --logout`, then REST 401).

- **Holds: replica ids.** `GET /v1/metrics/cpu?resource=dpg-dcd37dhivvnc73bhgpgg-ro-reader-a` answered 200 with one series whose `resource` is the replica id and whose `instance` is `…-ro-reader-a-7em82`. `reader-b` answered the same way. GraphQL `metrics` (`RESOURCE` filter) and `datastoreMetrics` (`resource`), and MCP `get_metrics` (`resourceId`, `cpu_usage`), answered the same series.
- **Holds: no chart without a replica.** The solo Postgres's Metrics page drew no Replication Lag chart and no replica selector.
- **Holds: Memory.** Each page's Memory chart drew three lines, and the tooltip named them Working set, Resident set size (RSS) and Page cache. On the HA Postgres they read 98.0 MiB, 35.3 MiB and 95.7 MiB of 2 GiB; on the Key Value, 1.3 MiB, 6.6 MiB and 1012.0 KiB of 256 MiB. REST `memory`, `memory-rss` and `memory-cache` answered a series each for all three stores.
- **Holds: Percentage.** Both pages opened on Percentage, the first tab, and Total wrote `u=total`. On the HA Postgres, CPU read 86% and then 0.86 of its 1.000 cores; Memory read 5%, 2% and 5%, and then the MiB values above. On the Key Value, CPU read 24% and then 0.02 of 0.100 cores.
- **Holds: replica selector.** The HA Postgres's selector offered Primary, Read replica reader-a and Read replica reader-b. Picking `reader-a` wrote `replica=reader-a`, and the charts read `…-ro-reader-a-7em82` and its lag alone.
- **Fails: lag lines.** Both replicas were healthy, yet for 12 minutes the Replication Lag chart drew no line and `GET /v1/metrics/replication-lag` answered `[]`. Each replica's exporter failed every default query against a database named `app` ([t009](done/t009.md)).
  - At 05:19–05:20Z both disposable replica Clusters were patched by hand: `bootstrap.pg_basebackup` got the primary's database and owner. The pods kept running and CNPG logged no error.
  - Within a minute both replicas reported lag. REST answered two series labelled `replica` `reader-a` and `reader-b`, and none for the HA standby. The chart drew two lines, and its tooltip listed `reader-a` and `reader-b`.
  - t009 ships that fix in `5ffd9bf5c8`. The milestone waits for a pin that carries it.
- **Not exercised: a running HA standby.** The standby stayed Pending. `bex-tenant-0` was at its maximum of 8 machines, and the eighth was still provisioning after 16 minutes. The lag query reads only the replicas' own clusters, so a standby cannot add a line, but the recheck should see the standby running.
- **Tests:** [t007](done/t007.md) lists them. `TestReadReplicaNamesThePrimarysDatabase` (`lego/operator/internal/controller/database_replicas_test.go`) covers t009 and fails without its change.

## Unblocked 2026-12-10 (second pin)

- **Affected:** w6/m871 t008.
- **Source:** verified evidence. The newest deploy pin on `origin/main` (`933fe620c7`, `chore(deploy): pin platform images to 58b9a011d998`) carries t009's `5ffd9bf5c8`: `git merge-base --is-ancestor 5ffd9bf5c8 58b9a011d998` holds. It also carries w33/m896's apply lag (`e6d6f368aa`). The `bex-api` and `bex-controller-manager` pods run that pin's `bex-operator@sha256:d71ac0fca63a…`, and the `dashboard` pod its `bex-dashboard@sha256:4a3863cf083b…`.
- **Remaining gates:** none.
- **Next:** t008 rechecks the lag lines on a new disposable HA Postgres with two read replicas in `bex-canary`, with no hand patch, deletes it and closes the milestone.

## Production check 2026-12-10 (closed)

Rechecked on production pin `58b9a011d998` as the QA user in bex's `bex-canary` fixture workspace, 17:37–17:53Z, at 1440 px, with no hand patch.

Fixtures, both created through `POST /v1/postgres` at 17:37:30Z:

- `qa-20261210-m871-ha2` (`dpg-dcde6mm6oq7s739v57mg`, disposable): `1c-2g`, 10 GB, high availability, read replicas `reader-a` and `reader-b`.
- `qa-20261210-m871-solo2` (`dpg-dcde6mnq0n1c738frffg`, disposable): Free, no replica.

Both were deleted at 17:52:25Z (`DELETE` 204, then `GET` 404). Their CNPG clusters, pods, claims and volumes were gone by 17:53Z. The QA session was revoked (`qa-login.sh --logout`, then REST 401).

- **Holds: t009 on a new replica.** Both replica Clusters came up with `bootstrap.pg_basebackup` naming the primary's `database` and `owner`. Each replica's `:9187/metrics` answered `cnpg_pg_replication_lag` with `cnpg_collector_last_collection_error 0`.
- **Holds: no standby line, with the standby running.** At 17:47Z the HA Postgres ran its primary and standby (2 of 2 instances) beside `reader-a`. `GET /v1/metrics/replication-lag` answered one series, labelled `replica` `reader-a`, and none for the standby.
- **Capacity workaround.** `reader-b` stayed Pending: no `bex-tenant-0` node had 1 CPU and 2 GiB free. The pool's eighth and last machine failed placement at Hetzner (`cx33` in `fsn1`, `resource_unavailable`). At 17:47:48Z the HA Postgres was patched to `enableHighAvailability: false`, which freed the standby's slot. `reader-b` ran within a minute.
- **Holds: one line per replica.** At 17:50Z `GET /v1/metrics/replication-lag` answered two series labelled `replica` `reader-a` and `reader-b`, and `replication-apply-lag` answered the same two (w33/m896). GraphQL `datastoreMetrics` (`REPLICATION_LAG`, `DATABASE_REPLICATION_APPLY_LAG`) answered the same labels.
- **Holds: the chart.** The Primary view's Replication Lag tooltip listed `reader-a replay lag`, `reader-b replay lag`, `reader-a apply lag` and `reader-b apply lag`. Picking `reader-b` wrote `replica=reader-b`, and the chart listed only `reader-b replay lag` and `reader-b apply lag`.
- **Holds: replica ids.** `GET /v1/metrics/cpu?resource=<id>-ro-reader-a` and `…-ro-reader-b` each answered 200 with one series whose `resource` is the replica id.
- **Holds: no chart without a replica.** The solo Postgres's Metrics page drew no Replication Lag chart and no replica selector. Its `replication-lag` read answered `[]`.
- **Memory, Percentage and the MCP replica read** held on pin `9ef8575b234c` (above). This check saw both pages draw the Memory chart and the Percentage and Total tabs again, and did not re-read their values.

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
