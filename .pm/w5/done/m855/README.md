# w5 · m855 — A Free Key Value's Metrics page reads its 25 MB memory and Render's upgrade link where a disk would be, as on Render

**Worker:** worker5 **Goal:** an in-memory Free Key Value (w4/m726) reports its memory against Render's 25 MB plan RAM on REST, GraphQL, MCP and the dashboard, and its Metrics page shows Render's upgrade link to the plan page in place of the disk chart it has no data for. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A Free Key Value's `memory_limit` and memory `percentage` use its 25 MB plan RAM, not the 64 MiB container — **DONE** | 1h | — |
| [t002](done/t002.md) | An in-memory Key Value's disk reads answer empty without a Prometheus query — **DONE** | 45m | — |
| [t003](done/t003.md) | The dashboard's Free Key Value Metrics page shows Render's upgrade link where the disk chart has no data — **DONE** | 1h15m | t001, t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, about 4h15m**.

## Definition of done

1. For an in-memory Free Key Value, `GET /v1/metrics/memory-limit`, GraphQL `datastoreMetrics(metric: MEMORY_LIMIT)` and MCP `get_metrics` answer 26214400 bytes, and memory with `percentage` divides used memory by 25 MiB. Paid and pre-w4/m726 disk-backed Free stores are unchanged.
2. `disk`, `disk_capacity` and `disk_activity` for an in-memory Free Key Value answer an empty series without querying Prometheus.
3. The dashboard's Metrics page for an in-memory Free Key Value shows Render's upgrade link to `/keyvalue/<id>/plan` where the disk chart would show data; other stores keep their disk charts.
4. ADR018's Key Value rows record it; `w34-routine/378` is closed.
5. Checked on production in `bex-canary` with a disposable Free Key Value.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-07, round 15, Managed Key Value, item 2 as reshaped by its verification). Render: Free Key Value is 25 MB RAM with no persistent disk ([render.com/docs/free](https://render.com/docs/free), [docs/render-artifacts/key-value.md](../../../../docs/render-artifacts/key-value.md) create form); Render's Key Value **Metrics** page keeps its metric groups "with an upgrade link to `/plan` where a free instance's disk chart has no data" (key-value.md, Pages, read from Render's public dashboard bundle). bex: `lego/types/tiers/tiers.yaml` free tier `memory: 25Mi`, `containerMemory: 64Mi`, `storageGB: 0`; `lego/backend/internal/metrics/datastore.go` `DatastoreMetrics` reads the container limit for `memory_limit` and memory `percentage`; `dashboard/src/routes/keyvalue.$keyValueId.metrics.tsx` passes no `inMemory`, so `DatastoreMetricsPanel` queries and draws empty disk charts. Absorbs [w34-routine/378](../../../w34-routine/done/378.md).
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
- **Unblocked 2026-12-08 (`/pm unblock` via `/loopx w5`, verified evidence):** newest production pin `dbdb20d22a` (`chore(deploy): pin platform images to 3b6c4cdd5525`) carries `30151a5346` (`git merge-base --is-ancestor 30151a5346 3b6c4cdd5525` exited 0). Remaining work: DoD #5 production check in `bex-canary`, close `w34-routine/378`, and close out `t007`.
- **DoD #5 production check & t007 closeout (2026-12-08, pin `3b6c4cdd5525`):**
  - **Fixture:** created disposable in-memory Free Key Value `qa-20261208-m855-kv` (`red-dcc47lhnisrc73a6gft0`, `plan: "free"`, `inMemory: true`, `persistenceMode: "off"`) in `bex-canary` (`tea-daif693dqjvc73e7as3g`), waited for `status: "available"` and Prometheus scrape (~58 s), and used existing `starter` Key Value `red-dbpf5q5me2kc73f2l0og` read-only as control.
  - **REST, GraphQL & MCP:**
    - `memory_limit` returned `26214400` bytes (25 MiB) across REST (`GET /v1/metrics/memory-limit`), GraphQL (`datastoreMetrics(kind: "KEYVALUE", name: "MEMORY_LIMIT")`), and MCP (`get_metrics`, `get_datastore_metrics`).
    - `memory` with `percentage: true` divided used memory by `26214400` bytes to float64 precision across REST, GraphQL, and MCP (`520736` bytes → `1.9864501953124998%`; `644176` bytes → `2.45733642578125%`, vs `0.775957%` under the old 64 MiB denominator).
    - `disk`, `disk-usage`, `disk_capacity`, and `disk_activity` returned empty `[]` on REST, GraphQL (`datastoreMetrics`), and MCP (`get_datastore_metrics`).
    - Control `starter` store `red-dbpf5q5me2kc73f2l0og` remained unchanged: `memory_limit` `268435456` bytes (256 MiB), `disk_capacity` `1073741824` bytes (1 GiB), and populated `disk_activity` series.
  - **Dashboard (headless Chromium at 1440×900 and 390×844, English and Chinese):**
    - `/keyvalue/red-dcc47lhnisrc73a6gft0/metrics` rendered `Limit 25 MiB` (`限额 25 MiB`) on Memory, omitted the Disk Usage chart, sent zero `DISK` GraphQL queries, rendered the dimmed `Disk Activity` (`磁盘活动`) header, `"Free Key Value instances do not persist data to disk"` empty state, and `PAID` / `"Upgrade to a paid compute plan to unlock this feature."` / `Upgrade` footer whose click navigated to `/keyvalue/red-dcc47lhnisrc73a6gft0/plan`. Zero horizontal overflow (`scrollWidth == clientWidth`), zero console/page errors, and zero HTTP ≥400 responses at both 1440×900 and 390×844.
    - Control `starter` store `/keyvalue/red-dbpf5q5me2kc73f2l0og/metrics` kept both Disk (`Capacity 1 GB`) and Disk Activity charts alongside `Limit 256 MiB` on Memory, with zero overflow or errors at both viewports.
  - **Cleanup & closeout:** deleted `red-dcc47lhnisrc73a6gft0` (`DELETE` 204, `GET` 404), revoked the disposable API key, logged out the QA session (`bash scripts/qa-login.sh --logout`), removed all local session/storage/key files, updated [ADR018 other-datastores-storage](../../../../docs/ADR018/other-datastores-storage.md) and [ADR018 metrics](../../../../docs/ADR018/metrics.md), and closed [w34-routine/378](../../../w34-routine/done/378.md).
