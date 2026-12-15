# w22 · m1130 — A model-credential mint stops scanning every recorded model request: the ceiling check reads per session, and bex-db records per-statement time

**Worker:** worker22 **Goal:** the spend-ceiling check that runs before every agent-session model request reads only the sessions it sums, through their index, so its cost no longer grows with every model request bex has ever recorded. bex-db records what each statement costs, so the next slow query is picked from data. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The ceiling headroom sums each session through its index, under both plan kinds and without JIT | 45m | — |
| [t002](t002.md) | The product inventory check reads the current bucket by primary-key equality | 30m | — |
| [t003](t003.md) | A store test runs the hot statements under custom and generic plans on a skewed table and fails on a Seq Scan or JIT | 1h | t001, t002 |
| [t004](t004.md) | bex-db records `pg_stat_statements` | 45m | — |
| [t005](t005.md) | Production: sequential reads, the mint route's latency, and the top statements, each one over the bar filed | 45m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~4h40m**.

## Definition of done

1. t003's test passes on the new SQL and fails on the old, under both `force_custom_plan` and `force_generic_plan`. Neither plan has a JIT node.
2. On production, over the 24 hours after the pin that carries t001 and t002, the sequential reads of `agent_model_usage_events` and `product_inventory_batches` (`pg_stat_user_tables.seq_tup_read`) grow at under 1% of the before rate. Before: 404.8 million and 172.3 million rows in 16.5 hours from 2026-12-14T07:03Z.
3. On production, over the same 24 hours, `/v1/agent-session-model-credentials` has a mean of at most 0.05 s and a p95 of at most 0.12 s. Before: 0.097 s and 0.211 s over the 16.5 hours to 2026-12-14T23:37Z.
4. `pg_stat_statements` runs on bex-db. This README holds the top 10 statements by total execution time, and each statement with a mean above 50 ms or more than 10% of the total has its own board item.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-14 (second run), item 2. Reshaped by an independent read-only verification on production the same day, and filed by `/pm`.
- **Evidence (bex-db, statistics since the postmaster started at 2026-12-14T07:03Z, read at 23:37Z):**
  - `agent_model_usage_events` had 2,994 sequential scans reading 404.8 million rows. The table holds 136,557 rows, so every scan reads all of it.
  - The scans match mints almost one to one: about 3,004 mint requests in the same window. 946 of 1,059 sessions have a spend ceiling, so nearly every mint runs `AgentSessionCeilingHeadroom` (`lego/backend/internal/store/agentsession_lineage.go`, called from `checkSessionCeiling` in `lego/backend/internal/agentsession/model.go`). Its comment calls it "one indexed sum".
  - **Cause (corrected by verification):** the join shape plus a `workspace_id` filter that one workspace's rows almost entirely match. That workspace holds 99.73% of the events. For it, a custom plan seq-scans too (141 ms, spilling to temp), and the generic plan seq-scans in 57 ms. Postgres switches to the generic plan after five executions because it looks cheaper (cost 7,284 against 12,894). So pgx's cached statements are not the root cause, and switching this query to `QueryExecModeExec` would make it slower.
  - A `LATERAL` per-session sum uses `agent_model_usage_events_session_idx` under both plans: 0.17 ms generic. The custom plan's estimate (about 124,000) is above `jit_above_cost` (100,000), and JIT is on, so JIT adds 109 ms. pgx (v5.12.0, `QueryExecModeCacheStatement`) runs custom plans for each pooled connection's first five executions and recycles connections hourly, so JIT must be kept out.
  - `product_inventory_batches` had 1,660 sequential scans reading 172.3 million rows (about 96 an hour: 2 replicas × 4 sources every 5 minutes). Its generic plan seq-scans (10 to 17 ms), its custom plan reads the primary key (0.02 ms), and Postgres picks the generic one. `bucket >= $2` still seq-scans under a generic plan; it must be an equality on the key.
  - The mint route over those 16.5 hours: mean 0.097 s, p50 0.053 s, p95 0.211 s. The `/usage` route beside it averages 0.025 s.
  - The table grows about 2,900 rows a day and is kept 13 months (`AgentModelEventRetentionMonths`). At about 1.1 million rows the unfixed check would cost roughly 0.4 to 0.5 s a mint.
  - bex-db has no `pg_stat_statements`, so other candidates cannot be ranked yet: the webhook, push and alert-email workers' event cursor (`lego/backend/internal/store/webhooks.go`) and `ListOpenDeploys` (`lego/backend/internal/store/store.go`).
- **Goal linkage:** pillar 5 and [ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md): every model request of an agent session waits on this mint.
- **Expected outcome:** the mint's cost stops growing with recorded usage, and its mean roughly halves. Slow statements on bex-db become visible.
- **Why now:** the cost grows every day, and it is on the hottest agent path. [m1089](../blocked/m1089/README.md) also expects the mint mean to fall (to 0.07 s) from its CPU-limit change; t005 measures after m1089's window and says which change moved what.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. The headroom and the inventory check return what they return today. For agent sessions the reference is Devin, and nothing a user sees changes.
