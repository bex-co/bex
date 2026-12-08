# w5 · m855 — A Free Key Value's Metrics page reads its 25 MB memory and Render's upgrade link where a disk would be, as on Render

**Worker:** worker5 **Goal:** an in-memory Free Key Value (w4/m726) reports its memory against Render's 25 MB plan RAM on REST, GraphQL, MCP and the dashboard, and its Metrics page shows Render's upgrade link to the plan page in place of the disk chart it has no data for. **Status:** blocked (t001–t006 done and shipped in `30151a5346`; t007 closeout waits for a production pin carrying `30151a5346` — on 2026-12-08 the newest pin, `9ec74c2746af`, does not — to run DoD #5's production check in `bex-canary` with a disposable Free Key Value, check the 390 px and 1440 px layout, and close `w34-routine/378`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A Free Key Value's `memory_limit` and memory `percentage` use its 25 MB plan RAM, not the 64 MiB container — **DONE** | 1h | — |
| [t002](done/t002.md) | An in-memory Key Value's disk reads answer empty without a Prometheus query — **DONE** | 45m | — |
| [t003](done/t003.md) | The dashboard's Free Key Value Metrics page shows Render's upgrade link where the disk chart has no data — **DONE** | 1h15m | t001, t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h15m**.

## Definition of done

1. For an in-memory Free Key Value, `GET /v1/metrics/memory-limit`, GraphQL `datastoreMetrics(metric: MEMORY_LIMIT)` and MCP `get_metrics` answer 26214400 bytes, and memory with `percentage` divides used memory by 25 MiB. Paid and pre-w4/m726 disk-backed Free stores are unchanged.
2. `disk`, `disk_capacity` and `disk_activity` for an in-memory Free Key Value answer an empty series without querying Prometheus.
3. The dashboard's Metrics page for an in-memory Free Key Value shows Render's upgrade link to `/keyvalue/<id>/plan` where the disk chart would show data; other stores keep their disk charts.
4. ADR018's Key Value rows record it; `w34-routine/378` is closed.
5. Checked on production in `bex-canary` with a disposable Free Key Value.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-07, round 15, Managed Key Value, item 2 as reshaped by its verification). Render: Free Key Value is 25 MB RAM with no persistent disk ([render.com/docs/free](https://render.com/docs/free), [docs/render-artifacts/key-value.md](../../../../docs/render-artifacts/key-value.md) create form); Render's Key Value **Metrics** page keeps its metric groups "with an upgrade link to `/plan` where a free instance's disk chart has no data" (key-value.md, Pages, read from Render's public dashboard bundle). bex: `lego/types/tiers/tiers.yaml` free tier `memory: 25Mi`, `containerMemory: 64Mi`, `storageGB: 0`; `lego/backend/internal/metrics/datastore.go` `DatastoreMetrics` reads the container limit for `memory_limit` and memory `percentage`; `dashboard/src/routes/keyvalue.$keyValueId.metrics.tsx` passes no `inMemory`, so `DatastoreMetricsPanel` queries and draws empty disk charts. Absorbs [w34-routine/378](../../../w34-routine/378.md).
- **Verification note:** the round's first draft hid the disk charts; Render keeps the chart and shows an upgrade link, so this milestone follows Render.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 other-datastores-storage](../../../../docs/ADR018/other-datastores-storage.md) Key Value rows and [metrics](../../../../docs/ADR018/metrics.md).
- **Expected outcome:** every new Free Key Value (all in memory since w4/m726) shows true memory headroom and Render's upgrade path instead of an overstated limit and empty disk charts.
- **Why now:** w4/m726 made every new Free Key Value in-memory; every such store reads a limit 2.56× too high today.
- **Render parity:** included (t004): REST, GraphQL, MCP and the dashboard.

## Progress

- **Triage 2026-12-08 (/loopx w5): work.** `lego/backend/internal/metrics/datastore.go` read kube-state-metrics' 64 MiB container limit for an in-memory Free Key Value's `memory_limit` and memory `percentage` and queried `DiskUsage`/`DatastoreActivity` even when `logicalDiskGB == 0`; `dashboard/src/routes/keyvalue.$keyValueId.metrics.tsx` passed no `inMemory`, and `DatastoreMetricsPanel` skipped `memory_limit` for Key Value and drew empty disk charts.
- **t001 & t002 (bex-api).** In `lego/backend/internal/metrics/datastore.go`, an in-memory Key Value (`logicalDiskGB == 0`) serves `memory_limit` as a config-shaped `26214400`-byte (25 MiB) series carrying `<resource>-0`, uses `26214400` as the `memory` `percentage` denominator, and returns `(nil, nil)` for `disk`, `disk_capacity` and `disk_activity` without calling `DiskUsage` or `DatastoreActivity`. Container-sourced Key Value `memory_limit` series also normalize `ContainerMemory` (`64Mi`) to plan `Memory` (`25Mi`) via `tiers.Valkey`, so a paid store upgraded from Free mid-window stays accurate while legacy pre-w4/m726 disk-backed Free (`128Mi`) and paid (`256Mi`+) stores are unchanged.
- **t003 (dashboard).** Read Render's public dashboard bundle `assets/index-oEQgs4-r.js` (sha256 `292d10ba1e58…`, with `metrics-C0iUpoGv.js`, `BillingPaywallFooter-BNf7rhf6.js`, `Badge-DIK3WYmW.js`) and recorded it in [key-value.md § Metrics](../../../../docs/render-artifacts/key-value.md#metrics-w5m855-2026-12-08). Threaded `inMemory={keyValue.inMemory}` from `keyvalue.$keyValueId.metrics.tsx` into `DatastoreMetricsPanel`, enabled `memory_limit` for Key Value (`Limit 25 MiB` on Free), and for `inMemory === true` skipped `disk`/`disk_capacity`/`disk_activity` queries, omitted the empty Disk Usage chart, and rendered Render's dimmed Disk Activity header, `"Free Key Value instances do not persist data to disk"` empty state, and `Paid` / `"Upgrade to a paid compute plan to unlock this feature."` / `Upgrade` footer linking `/keyvalue/<id>/plan` in all eight locales. 390 px and 1440 px browser verification rides t007's production check (jsdom has no layout).
- **t004–t006.** Updated [ADR018 other-datastores-storage](../../../../docs/ADR018/other-datastores-storage.md) and [ADR018 metrics](../../../../docs/ADR018/metrics.md). `/simplify` precomputed `keyValuePlanMemoryBytes` at init, unified `readDatastoreResource`, and extracted `InMemoryKeyValueDiskSection`. Tests in `keyvalue_in_memory_test.go`, `datastore-metrics-panel.test.tsx` and `datastore-metrics-range.test.tsx` cover every DoD item across REST, GraphQL, MCP and the dashboard. Shipped in `30151a5346`.
