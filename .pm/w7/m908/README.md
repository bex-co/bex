# w7 · m908 — The Postgres Metrics page draws Database Size, Transaction Exhaustion and the Replication Slot charts, as Render's does

**Worker:** worker7 **Goal:** a Postgres's Metrics page draws Render's Database Size (with index size), Transaction Exhaustion (with its Forced vacuum line), Replication Slot Lag and Replication Slot Retained WAL charts, in Render's order, words and empty states. **Status:** todo

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| t001 | Render's four charts as a contract in `metrics-page.md` | 30m | w7/m905/t004, w7/m906/t003 |
| t002 | GraphQL `DATABASE_INDEXES_SIZE` for Database Size's second line | 60m | t001 |
| t003 | Dashboard: the four charts, the chart picker and every locale | 90m | t002 |
| t004 | Walk on dev-7 at 1440 and 390 wide, with and without logical slots | 45m | t003 |
| t005 | Render parity | 30m | t004 |
| t006 | Simplify | 20m | t005 |
| t007 | Test coverage | 45m | t005 |
| t008 | Closeout | 15m | t007 |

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
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); the `more_postgres_metrics` row of [dashboard-operations.md](../../../docs/render-artifacts/dashboard-operations.md) ("If it goes GA, chart them as `w7/m430` charted Render's other database graphs").
- **Expected outcome:** the metrics added by `w7/m905` and `w7/m906` are visible where a tenant looks, as on Render.
- **Why now:** the data lands with `w7/m905` and `w7/m906`; the page was last reshaped by `w6/m871` (parked on a production pin), so coordinate with it or start after it closes.
- **Decision state (open sign-off):** Render still shows these charts only to workspaces with its `more_postgres_metrics` flag. This milestone shows them to every workspace. That is the proposal's recommendation, resting on ADR008 and on the ledger's rule that a flagged feature Render documents is a staged rollout (`sandbox_builds`, `sandboxes`). Selecting it schedules the work; it is not the user's sign-off. The alternative, waiting until the flag leaves Render's bundle, stays open. Table Scans is left out because nothing public documents it; it follows the flag leaving the bundle, which the weekly `render-dashboard-ops` job reports.
- **Render parity task:** included (`t005`): dashboard and GraphQL change.
