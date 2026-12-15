# Runbook: what bex-db's statements cost

**What it is:** the control-plane database, the CNPG `bex-db` Cluster in `bex-system`, records each statement's calls, rows and execution time in `pg_stat_statements` (`pg_stat_statements.track: top` in [`deploy/gitops/charts/bex-postgres/cluster.yaml`](../../deploy/gitops/charts/bex-postgres/cluster.yaml), since `w22/m1130` t004). Read it to pick the next slow query from data instead of guessing. Tenant databases have their own setup (ADR009's query insights) and are not covered here.

## Read the top statements

Find the primary, then read the extension in the `bex` database as `postgres`, which sees every role's statement text:

```bash
primary=$(kubectl -n bex-system get cluster.postgresql.cnpg.io bex-db -o jsonpath='{.status.currentPrimary}')
kubectl -n bex-system exec "$primary" -c postgres -- psql -U postgres -d bex
```

```sql
-- The window these counters cover.
SELECT stats_reset, pg_postmaster_start_time() AS started, now() FROM pg_stat_statements_info;

-- The top 10 by total execution time, with each one's share of the total.
SELECT queryid,
       calls,
       round(total_exec_time::numeric, 1) AS total_ms,
       round(mean_exec_time::numeric, 2) AS mean_ms,
       round((100 * total_exec_time / sum(total_exec_time) OVER ())::numeric, 1) AS pct,
       rows,
       shared_blks_read,
       temp_blks_written,
       left(regexp_replace(query, '\s+', ' ', 'g'), 160) AS query
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname = 'bex')
ORDER BY total_exec_time DESC
LIMIT 10;
```

`query` is normalized: constants and bind parameters read `$1`, `$2`, and so on. Find the Go code that sends a statement by grepping `lego/backend` for a distinctive fragment of its text. Read the full text of one statement with `SELECT query FROM pg_stat_statements WHERE queryid = <id>`.

To see how it plans, `EXPLAIN (ANALYZE, BUFFERS)` it with real values in a transaction you roll back. bex-api sends each statement as a prepared statement (pgx's statement cache), so Postgres plans it with the values for its first five runs on a connection and may then switch to a generic plan. Check both kinds with `SET plan_cache_mode = force_custom_plan` and `force_generic_plan` around `PREPARE … ; EXPLAIN EXECUTE …`, as `lego/backend/internal/store/hot_statement_plans_pg_test.go` does.

## The window the counters cover

- The counters accumulate from `stats_reset` on the instance that is primary now. A standby runs none of bex-api's statements, so after a switchover or failover the new primary's counters hold only what it ran since. Compare readings only when `currentPrimary` and `pg_postmaster_start_time()` are the same in both.
- To measure a window, read the rows you need twice and subtract, keyed by `queryid`. `SELECT pg_stat_statements_reset()` empties every row for everyone; use it only when nobody else is measuring.
- The extension keeps at most `pg_stat_statements.max` (5,000) statements and evicts the least used. `pg_stat_statements_info.dealloc` counts evictions: when it is above zero, a statement that ran rarely may be missing from a reading.

## Changing the setting

Any change to `shared_preload_libraries`, which CNPG derives from the `pg_stat_statements.*` parameters, restarts both instances: the standby first, then a switchover to it (`primaryUpdateMethod: switchover`). Writes stop for a few seconds and every bex-api connection is reset; pgx reconnects on the next query. `pg_stat_statements.max` also needs a restart; `pg_stat_statements.track`, `track_utility` and `track_planning` reload without one.
