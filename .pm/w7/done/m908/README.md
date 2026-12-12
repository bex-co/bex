# w7 · m908 — The Postgres Metrics page draws Database Size, Transaction Exhaustion and the Replication Slot charts, as Render's does

**Worker:** worker7 **Goal:** a Postgres's Metrics page draws Render's Database Size (with index size), Transaction Exhaustion (with its Forced vacuum line), Replication Slot Lag and Replication Slot Retained WAL charts, in Render's order, words and empty states. **Status:** done

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| [t001](done/t001.md) | Render's four charts as a contract in `metrics-page.md` — **DONE** | 30m | w7/m905/t004, w7/m906/t003 |
| [t002](done/t002.md) | GraphQL `DATABASE_INDEXES_SIZE` for Database Size's second line — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Dashboard: the four charts, the chart picker and every locale — **DONE** | 90m | t002 |
| [t004](done/t004.md) | Walk on dev-7 at 1440 and 390 wide, with and without logical slots — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t007 |

## Implementation and live checks

The dashboard charts and GraphQL index-size query reached main in `ca84cd6a13`. The rebased candidate passed the real-dependency backend suite, the dashboard lint and tests, GitOps validation and the focused operator tests of monitoring and read replicas. The disposable Postgres data and compilation files used RAM-backed storage during verification.

Isolated PostgreSQL 16 measured 294,912 index bytes across an ordinary table, partition and materialized view. A fresh database returned zero. Maintenance and template databases returned no series. Both named replica and primary measurements use the same GraphQL label contract.

Chromium with synthetic API data verified the four charts through loading, empty and populated states. Each plot stayed at 950 by 200 px at 1440 px and 316 by 140 px at 390 px. The fixture drew the default 10% forced-vacuum line and both Database Size series. Mutations caught removal of the slot empty text, dashed limit, picker keywords, gauge step floor and pending frame.

The w7/m908 charts are available to every workspace and keep both slot charts visible when empty. Render gates the new charts and requires a lag series for the two slot choices. The dev-7 walk initially needed Ready workers and local authentication. At 2026-12-10T12:21:27Z production had 133,090 head series and zero index-size series. Pin `f1bb378f3af3` is live. The production dashboard deployment's image matched the pinned digest, with its replica Ready and Argo reporting Synced and Healthy. The [size canary](../m905/README.md) returned 0 to 1,359,872 index bytes via GraphQL after inserting its rows. The [slot canary](../m906/README.md) returned ten matching lag and retained-WAL points on GraphQL, REST and MCP. Both disposable databases were deleted.

At 18:11 UTC before the pin, production had 135,942 head series and zero index-size series. At 18:34:47 UTC with the size canary active, it had 147,889 head series across all jobs and seven tenant index-size series. [w7/100](../../done/100.md) bounded the index query's lock wait and verified the index series returned after release on production pin `6cd8f5d7e37c`. The managed browser results follow below.

## Definition of done

1. A Postgres's Metrics page, for every workspace, shows in Render's Database Metrics order (Active Connections, Replication Lag, Replication Slot Lag, Replication Slot Retained WAL, Transaction Exhaustion, Transaction Volume, Lock-Delayed Queries, Database Size) the four new charts with Render's titles and descriptions.
2. Transaction Exhaustion draws values as percents with the limit as a line and the subtitle "Forced vacuum" with the limit's percent. The two slot charts read "No logical replication slots." with no slots. Database Size draws each database's size and its indexes' size.
3. The chart picker finds them by Render's keywords (`wraparound`, `XID`, `logical replication`, `CDC`, `WAL`), and every dashboard locale has the strings.
4. The page's loading frame reserves the new charts, so nothing moves when they land at 1440 or 390 wide.
5. `docs/render-artifacts/metrics-page.md` holds the contract, and `docs/render-artifacts/dashboard-operations.md`'s `more_postgres_metrics` row says what bex shows and why.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-09, item 4), filed by `/pmx them all to w7` after a validity check against `origin/main@b1ad143f65`.
  - Render's dashboard bundle, read 2026-12-09 (entry `index-DPzq91A4.js`, chunk `DatabaseMetrics-*.js`): chart ids `replication-slot-lag`, `replication-slot-retained-wal`, `table-scans`, `transaction-exhaustion` and `database-size` render only when `o=ct()` is true, `ct` being the `more_postgres_metrics` flag hook; Active Connections and the other existing charts are ungated. Queries: `DATABASE_SIZE` with `DATABASE_INDEXES_SIZE`, `DATABASE_TRANSACTION_EXHAUSTION` with `_LIMIT`, `DATABASE_REPLICATION_SLOT_LAG`, `DATABASE_REPLICATION_SLOT_RETAINED_WAL`. Transaction Exhaustion's description: "Percent of the way to transaction ID wraparound. Postgres reclaims transaction IDs by freezing old rows; forced anti-wraparound vacuum starts at 10%, and the database stops accepting writes at 100%."
  - Render's public API documents the series behind four of the five gated charts since 2026-12-10 (`w7/m905`, `w7/m906`). Table Scans has no public operation.
  - bex's page: `dashboard/src/features/metrics/components/datastore-metrics-panel.tsx`, `types.ts`, locales in `dashboard/src/features/metrics/locales/` (de, en, es, ja, ko, pt, ru, zh).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); the `more_postgres_metrics` row of [dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md) ("If it goes GA, chart them as `w7/m430` charted Render's other database graphs").
- **Expected outcome:** the metrics added by `w7/m905` and `w7/m906` are visible where a tenant looks, as on Render.
- **Why now:** the data lands with `w7/m905` and `w7/m906`; the page was last reshaped by `w6/m871` (parked on a production pin), so coordinate with it or start after it closes.
- **Rollout context at filing:** Render still shows these charts only to workspaces with its `more_postgres_metrics` flag. This milestone shows them to every workspace. That is the proposal's recommendation, resting on ADR008 and on the ledger's rule that a flagged feature Render documents is a staged rollout (`sandbox_builds`, `sandboxes`). Selecting it schedules the work; it is not the user's sign-off. The alternative, waiting until the flag leaves Render's bundle, stays open. Table Scans is left out because nothing public documents it; it follows the flag leaving the bundle, which the weekly `render-dashboard-ops` job reports.
- **Render parity task:** included (`t005`): dashboard and GraphQL change.

## Managed browser verification (2026-12-12 UTC)

Worker recovery in w7/m1026 restored local authentication and both workers. Chromium signed into dev-7 and opened the Metrics route for a disposable managed Pro PostgreSQL 17 database. Its actual CNPG exporter supplied the standard gauges. The older shared controller reverted the additional query configuration, so a temporary loopback exporter executed the repository's index and slot SQL on that same primary. Isolated Prometheus scraped both sources. The browser used the real GraphQL API. Production exporter verification is recorded above.

Before creating a slot, both slot cards said “No logical replication slots.” At 08:15:23 after stopping pg_recvlogical and inserting 75000 rows, lag was 12428672 bytes and retained WAL 12428728. Index size grew from 581632 to 2260992 bytes. With a one-hour window both slot lines appeared, Database Size plotted total and index bytes and the dashed Forced vacuum line read 10%.

The live Transaction Volume legend moved Database Size down 20 px on first load. The pending route and the panel now reserve the first legend row of each database bar chart. A test failed on the old layout and all 106 panel tests passed with the fix. With delayed GraphQL reads, all four plots retained their positions from loading to populated and from loading to empty at 1440 and 390 px. Plot dimensions were 638 × 191 and 316 × 140. Screenshots stayed outside git under /tmp/w7908. The temporary database, workspace, identity and local test services were removed.

Chart names, order, units, labels, keywords and the GraphQL-only index subset match the captured evidence in docs/render-artifacts/metrics-page.md. The milestone calls for the documented metrics in every workspace, including empty slot cards. Table Scans remains tracked by the dashboard operations ledger.
