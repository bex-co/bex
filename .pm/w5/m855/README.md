# w5 · m855 — A Free Key Value's Metrics page reads its 25 MB memory and Render's upgrade link where a disk would be, as on Render

**Worker:** worker5 **Goal:** an in-memory Free Key Value (w4/m726) reports its memory against Render's 25 MB plan RAM on REST, GraphQL, MCP and the dashboard, and its Metrics page shows Render's upgrade link to the plan page in place of the disk chart it has no data for. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A Free Key Value's `memory_limit` and memory `percentage` use its 25 MB plan RAM, not the 64 MiB container | 1h | — |
| [t002](t002.md) | An in-memory Key Value's disk reads answer empty without a Prometheus query | 45m | — |
| [t003](t003.md) | The dashboard's Free Key Value Metrics page shows Render's upgrade link where the disk chart has no data | 1h15m | t001, t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h15m**.

## Definition of done

1. For an in-memory Free Key Value, `GET /v1/metrics/memory-limit`, GraphQL `datastoreMetrics(metric: MEMORY_LIMIT)` and MCP `get_metrics` answer 26214400 bytes, and memory with `percentage` divides used memory by 25 MiB. Paid and pre-w4/m726 disk-backed Free stores are unchanged.
2. `disk`, `disk_capacity` and `disk_activity` for an in-memory Free Key Value answer an empty series without querying Prometheus.
3. The dashboard's Metrics page for an in-memory Free Key Value shows Render's upgrade link to `/keyvalue/<id>/plan` where the disk chart would show data; other stores keep their disk charts.
4. ADR018's Key Value rows record it; `w34-routine/378` is closed.
5. Checked on production in `bex-canary` with a disposable Free Key Value.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-07, round 15, Managed Key Value, item 2 as reshaped by its verification). Render: Free Key Value is 25 MB RAM with no persistent disk ([render.com/docs/free](https://render.com/docs/free), [docs/render-artifacts/key-value.md](../../../docs/render-artifacts/key-value.md) create form); Render's Key Value **Metrics** page keeps its metric groups "with an upgrade link to `/plan` where a free instance's disk chart has no data" (key-value.md, Pages, read from Render's public dashboard bundle). bex: `lego/types/tiers/tiers.yaml` free tier `memory: 25Mi`, `containerMemory: 64Mi`, `storageGB: 0`; `lego/backend/internal/metrics/datastore.go` `DatastoreMetrics` reads the container limit for `memory_limit` and memory `percentage`; `dashboard/src/routes/keyvalue.$keyValueId.metrics.tsx` passes no `inMemory`, so `DatastoreMetricsPanel` queries and draws empty disk charts. Absorbs [w34-routine/378](../../w34-routine/378.md).
- **Verification note:** the round's first draft hid the disk charts; Render keeps the chart and shows an upgrade link, so this milestone follows Render.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 other-datastores-storage](../../../docs/ADR018/other-datastores-storage.md) Key Value rows and [metrics](../../../docs/ADR018/metrics.md).
- **Expected outcome:** every new Free Key Value (all in memory since w4/m726) shows true memory headroom and Render's upgrade path instead of an overstated limit and empty disk charts.
- **Why now:** w4/m726 made every new Free Key Value in-memory; every such store reads a limit 2.56× too high today.
- **Render parity:** included (t004): REST, GraphQL, MCP and the dashboard.
