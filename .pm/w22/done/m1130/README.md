# w22 · m1130 — A model-credential mint stops scanning every recorded model request: the ceiling check reads per session, and bex-db records per-statement time

**Worker:** worker22 **Goal:** the spend-ceiling check that runs before every agent-session model request reads only the sessions it sums, through their index, so its cost no longer grows with every model request bex has ever recorded. bex-db records what each statement costs, so the next slow query is picked from data. **Status:** done (2026-12-21; code in `dc2a77ea27` and `b495df8daa`; definition of done points 2 to 4 measured on the rebuilt cluster, see the 2026-12-21 record below)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The ceiling headroom sums each session through its index, under both plan kinds and without JIT — **DONE** | 45m | — |
| [t002](done/t002.md) | The product inventory check reads the current bucket by primary-key equality — **DONE** | 30m | — |
| [t003](done/t003.md) | A store test runs the hot statements under custom and generic plans on a skewed table and fails on a Seq Scan or JIT — **DONE** | 1h | t001, t002 |
| [t004](done/t004.md) | bex-db records `pg_stat_statements` — **DONE** | 45m | — |
| [t005](done/t005.md) | Production: sequential reads, the mint route's latency, and the top statements, each one over the bar filed — **DONE** | 45m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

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
- **Goal linkage:** pillar 5 and [ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md): every model request of an agent session waits on this mint.
- **Expected outcome:** the mint's cost stops growing with recorded usage, and its mean roughly halves. Slow statements on bex-db become visible.
- **Why now:** the cost grows every day, and it is on the hottest agent path. [m1089](../../blocked/m1089/README.md) also expects the mint mean to fall (to 0.07 s) from its CPU-limit change; t005 measures after m1089's window and says which change moved what.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. The headroom and the inventory check return what they return today. For agent sessions the reference is Devin, and nothing a user sees changes.

## Implementation (2026-12-15)

- **t001:** `AgentSessionCeilingHeadroom` (`lego/backend/internal/store/agentsession_lineage.go`) sums each session of a capped subtree in a `LEFT JOIN LATERAL` lookup on `session_id` and `workspace_id`. An aggregate in a lateral subquery cannot be turned into a join, so each session is one read of `agent_model_usage_events_session_idx` under any plan. The answers are unchanged: every existing headroom, lineage and mint test passes as it was.
- **Why JIT is turned off for bex-api, and not kept out by the statement's shape:** the lateral's estimate is the subtree's row estimate times one session's sum. Postgres assumes a recursive CTE runs ten levels, so on a production-shaped table (136,557 requests, 99.73% in one workspace, 1,059 sessions; PostgreSQL 17) the custom plan was estimated at 2.85 million, 28 times `jit_above_cost`, and ran in 326 ms with JIT against 1.2 ms without. One session's sum also costs more as requests accumulate over the 13 months they are kept, so no shape stays under the threshold for long. `store.ControlPlanePoolConfig` sets `jit=off` as a startup parameter of every bex-api connection to bex-db (`lego/backend/cmd/api/main.go`), so it reaches production with the same pin as the SQL. It covers only bex-api's sessions: the Grafana analytics readers keep JIT, and the plan test reads the setting through the same function. Turning `jit` off in `cluster.yaml` would also have reached those readers, and the test could not have seen it.
- **Locally, same table:** the old statement read the whole table under both plans (custom 16.7 ms, generic 10.3 ms). The new one uses the index under both (1.2 ms custom, 0.5 ms generic).
- **t002, deviation from its title:** the check keeps its meaning, "a complete batch for this source at or after the current bucket", instead of becoming an equality on the bucket. `recordProductInventory` relies on that meaning to drop a sample older than a batch already published, which `TestPGProductInventoryCompleteSnapshots` exercises. `productInventoryCollectedSQL` (`lego/backend/internal/store/product_inventory.go`) now reads the newest matching batch with `ORDER BY bucket DESC LIMIT 1`. A sequential scan would then have to read and sort the whole table, so both plans read `product_inventory_batches_pkey` backwards with an index condition on `source` and `bucket`. On 104,000 rows the old generic plan read the whole table (3.6 ms) and the new one reads no row past the current bucket (under 0.01 ms).
- **t003:** `lego/backend/internal/store/hot_statement_plans_pg_test.go` opens a pool through `ControlPlanePoolConfig`, seeds 20,000 model requests (all but 50 in one workspace) and 42 days of inventory buckets for every source, and runs `ANALYZE`. Under `force_custom_plan` and `force_generic_plan` it reads each statement's `EXPLAIN (FORMAT JSON)` and fails on a Seq Scan of the table, on a missing index condition on `session_id` or the primary key, and on a JIT section. Against the old SQL it fails for the headroom under both plan kinds and for the inventory check under the generic plan; the old inventory check's custom plan already read the primary key, as on production. With `jit=off` removed it fails on the headroom's custom plan.
- **t004:** `pg_stat_statements.track: top` on bex-db (`dc2a77ea27`), read through [`docs/runbooks/bex-db-statements.md`](../../../../docs/runbooks/bex-db-statements.md). bex-api's request rate was flat at about one a second through every hour of the three days before, so no quieter time existed, and it landed at 2026-12-15T02:00Z. Argo applied it at 02:03:46Z. CloudNativePG restarted the standby `bex-db-2` first, began the switchover at 02:04:14Z, and `bex-db-2` was primary at 02:04:23Z. Both bex-api replicas logged refused connections from 02:04:15Z to 02:04:26Z, about 11 seconds, then reconnected without a restart. `bex_api_http_request_duration_seconds` counted no 5xx answer. `pg_stat_statements` 1.12 answers in `bex`, with counters from 02:04:04Z on `bex-db-2`.
- **t006 (`/simplify`):** the inventory check selects `true` instead of re-reading `complete`, and the plan test leaves session cleanup to its own pool. No shared helper already did what the plan test's JSON walk or literal quoting do.
- **t007:** `TestPGAgentSessionCeilingHeadroomSumsEverySessionBelowEachCeiling` covers the deepest chain a session may have (capped root, uncapped middle, capped grandchild, leaf), a cousin and an idle sibling with no requests, two requests on one session, and requests recorded under another workspace for these session ids. `TestPGProductInventoryCollectedAtBucketEdges` checks the last instant of the bucket before, the first and last instants of the bucket, the next bucket, an incomplete batch, and another source's batch. Mutations each test catches: the workspace filter dropped, `MAX` for `SUM`, the capped session's id for each session's, `>` or `=` for `>=`, the `complete` or `source` filter dropped, and the raw time instead of its bucket.
- **Before, on `bex-db-2` from the switchover (02:04:04Z) to 03:01Z, the old SQL:** the headroom statement ran 39 times with a mean of 145.2 ms (45.1 to 517.1 ms), and the inventory check 144 times with a mean of 32.0 ms. `agent_model_usage_events` had 193 sequential scans reading 25.9 million rows, and `product_inventory_batches` 111 reading 11.5 million. The mint route's mean over the 50 minutes to 03:01Z was 0.127 s. Every connection was new after the switchover, so these are mostly custom plans, which the verification measured at 141 ms for this statement; t005 compares like with like by reading the same counters again, as the runbook describes.
- **Left:** t005 measures production once the pin carries `b495df8daa`, then t008 closes the milestone. [m1129](../m1129/README.md)'s `a785066bc7` is likely to reach production in the same pin and also lowers bex-api's CPU, so t005 credits the mint route's change from the two statements' own `pg_stat_statements` means, not from the route's latency alone.
- **Parked (2026-12-15):** pin must carry `b495df8daa`. Once both bex-api pods run that pin, t005 notes the time, reads the two tables' `seq_scan` and `seq_tup_read` and the two statements from `pg_stat_statements` on the primary, and parks the milestone again until 24 hours later. Then it writes definition of done points 2 to 4, the top 10 statements and an item for each one over the bar.

## Gate cleared, t005's first reading, parked again (2026-12-15)

- **Gate (verified evidence):** production pin `6891292baf61` (`196bbabe0e`, 2026-12-15T16:38Z) carries `b495df8daa` (`git merge-base --is-ancestor b495df8daa 6891292baf61`), and so does the pin before it, `e65ee82b85b8` (`02e4a6c9e7`, 10:00Z); `8332ebf9be91` and older do not. Both `bex-system/bex-api` pods (ReplicaSet `659676b6b8`, started 16:42:57Z and 16:43:10Z) run `6891292baf61`'s `bex-operator` digest (`sha256:3cd3a891…`). The new SQL has run on production since about 10:07Z, when ReplicaSet `7766998446` rolled out `e65ee82b85b8`'s digest. The new inventory check's `pg_stat_statements` entry starts at 10:07:23Z, the new headroom statement's at 10:55:38Z (the first mint that ran it), and neither old statement ran after the roll.
- **The window's start (t005 step 2): 2026-12-15T20:58:34Z on `bex-db-2`.** `bex-db-2` has been primary since the switchover at 02:04:23Z, its postmaster started at 02:04:04.79Z, and `pg_stat_statements_info.dealloc` is 0, so every counter below runs from 02:04:04Z. Production runs PostgreSQL 18.4.

  | Table | `seq_scan` | `seq_tup_read` | `idx_scan` | `last_seq_scan` |
  | --- | --- | --- | --- | --- |
  | `agent_model_usage_events` | 1,536 | 210,974,728 | 10,059 | 12:47:03.68Z |
  | `product_inventory_batches` | 793 | 82,356,567 | 9,466 | 12:47:03.68Z |

- **Both scans have already stopped.** Neither table was read sequentially after 12:47:03.68Z. That instant, the same for both, is a one-off `pg_dump` run as `postgres` from 12:45 to 12:47Z (its `LOCK TABLE` and `COPY … TO stdout` statements); no CronJob dumps bex-db. A second reading at 21:00:42Z found the same counts. So in the 8 h 11 min to 20:58Z, bex-api read neither table sequentially.
- **The two statements, before and after the roll** (`pg_stat_statements`, read at 20:58:53Z):

  | Statement | `queryid` | Calls | Mean | Max | Shared blocks a call | Temp blocks written | JIT functions |
  | --- | --- | --- | --- | --- | --- | --- | --- |
  | Headroom, old (02:04Z to about 10:07Z) | `-1991550665260472263` | 1,380 | 90.74 ms | 592.9 ms | 4,067 | 170,282 | 0 |
  | Headroom, new (10:55Z to 20:58Z) | `4139581661725153616` | 2,056 | 0.32 ms | 6.0 ms | 47 | 0 | 0 |
  | Inventory check, old | `5018793727866776139` | 1,188 | 28.72 ms | 213.7 ms | — | 0 | 0 |
  | Inventory check, new (from 10:07Z) | `13199434483798557` | 1,592 | 0.08 ms | 9.9 ms | — | 0 | 0 |

  The headroom statement is about 280 times faster on average, and `jit=off` holds: none of the new statement's 2,056 runs compiled a function.

- **What the top 10 subtracts (t005 step 3):** at 20:59:50Z `bex` held 1,250 statements, with 1,436,481.0 ms of execution time over 5,786,773 calls. The 15 with the most execution time were these, each one's cumulative count since 02:04Z. A statement missing from this table had at most 28,072.1 ms then.

  | `queryid` | Statement (normalized, first words) | Calls | Total ms | Mean ms |
  | --- | --- | --- | --- | --- |
  | `8152776990037249119` | `SELECT u.workspace_id, SUM(u.quantity)::bigint, (t.billing_comped OR m.payment_method_bound_at …` | 936 | 207,931.4 | 222.15 |
  | `-1991550665260472263` | the old headroom statement | 1,380 | 125,217.8 | 90.74 |
  | `-402724726747661227` | `INSERT INTO service_event_facts …` | 330,002 | 90,601.9 | 0.27 |
  | `-6069947660876771265` | `INSERT INTO service_event_facts …` | 270,577 | 62,732.6 | 0.23 |
  | `-6496254724278506058` | `SELECT tokens, updated_at FROM rate_limit_buckets … FOR UPDATE` | 60,394 | 53,274.5 | 0.88 |
  | `-9064284784745997678` | `SELECT service_phase, availability, suspended, updated_at, status_read_at, …` | 407,942 | 43,936.1 | 0.11 |
  | `-952154587781817329` | `INSERT INTO product_hosting_daily … SELECT` | 255,001 | 39,177.2 | 0.15 |
  | `4995344169805827889` | `SELECT workspace_id, SUM(quantity) FROM ( SELECT … FROM usage_hourly WHERE kind IN …` | 468 | 39,042.4 | 83.42 |
  | `5136075534116854496` | the one-off dump's `COPY public.agent_session_transcripts … TO stdout` | 1 | 37,580.4 | 37,580.44 |
  | `-6180973060929288741` | `SELECT COALESCE(MAX(window_start), $4) FROM usage_hourly …` | 21,821 | 37,261.5 | 1.71 |
  | `5018793727866776139` | the old inventory check | 1,188 | 34,117.3 | 28.72 |
  | `792951453433819884` | `INSERT INTO service_event_facts …` | 128,025 | 29,013.2 | 0.23 |
  | `-2413446845474912080` | `SELECT count(*) FILTER (WHERE u.billing_export_state = …` | 56 | 28,445.5 | 507.95 |
  | `-8324556238119272749` | `SELECT id, app_id, trigger, image, resolved_image, repo, branch, …` (deploys) | 9,966 | 28,227.7 | 2.83 |
  | `-9109876686145189767` | `SELECT stream.resource_kind, stream.service_id, stream.kind, …` | 138 | 28,072.1 | 203.42 |

- **Parked again:** date gate: 2026-12-16T21:00Z. Then t005:
  1. Checks that `currentPrimary` is still `bex-db-2` and `pg_postmaster_start_time()` still 02:04:04.79Z. If either changed, the counters restarted: note the new start, and park again until 24 hours after it.
  2. Reads the two tables' counters again and writes definition of done point 2 as rows per 24 hours of the difference. The bar is 1% of the before rate: 5.89 million rows of `agent_model_usage_events` and 2.51 million of `product_inventory_batches` per 24 hours.
  3. Reads `bex_api_http_request_duration_seconds_{sum,count,bucket}{route="/v1/agent-session-model-credentials"}` over the window from 20:58Z for point 3. The pin also carries [m1129](../m1129/README.md), which lowers bex-api's CPU, and m1131, m1132 and m1172 to m1176. So the route's change is credited to this milestone only as far as the headroom statement's own mean moved.
  4. Ranks the window's top 10 by execution time, subtracting the table above by `queryid`, and files an item for each statement over point 4's bar (a mean above 50 ms or more than 10% of the window's total). The one-off dump is not bex's and is not filed. Then t008.

## Gate cleared, production access lost, parked again (2026-12-20)

- **Gate (verified evidence):** the newest production pin `b30b6c89aab8` (`9d6e17e042`, 2026-12-21T00:03Z) carries `dc2a77ea27` and `b495df8daa` (`git merge-base --is-ancestor`), and 2026-12-16T21:00Z has passed.
- **New gate: this checkout cannot read production.** `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56, re-checked at 2026-12-21T04:25Z: the Hetzner API answers `.env`'s `HCLOUD_TOKEN` with 401. bex-db and Prometheus are reachable only inside the cluster. It is the same gate as [w22/m1089](../../blocked/m1089/README.md) and [w10/m1179](../../../w10/done/m1179/README.md): the 2026-12-18 incident rebuild (`24bac13c94`) rotated the credentials.
- **The rebuild voided the 2026-12-15 reading and moved the window.**
  - The rebuild recovered bex-db from the pre-attack archive onto new instances (`24bac13c94`, `e3134e6e98`). PostgreSQL starts its table counters afresh after archive recovery, so t005's second reading can no longer be subtracted from the 20:58Z one. `pg_stat_statements.track: top` stayed in `cluster.yaml` through the rebuild and is on `main`.
  - The rebuild also put bex-api back on `bex-operator@sha256:82f2faa1…`, the image of `8332ebf9be91` (`24477b2f38`), which does not carry `b495df8daa`. So from the rebuild production ran the old headroom and inventory statements again, without `jit=off`, until Argo applied `dbce7dcd7a03` (`c0dad54d74`, 2026-12-20T00:37Z, `sha256:f46d6fdb…`), the first pin after the rebuild with `b495df8daa`. The three pins since (`36945351f56d`, `391bac72e236`, `b30b6c89aab8`) have it too.
  - Points 2 and 3 therefore measure the 24 hours from R, the moment both bex-api pods first ran `sha256:f46d6fdb…`, shortly after 2026-12-20T00:37Z. Those 24 hours are over, so t005 needs one sitting, not a second reading a day later.
- **Filed from the first reading (t005 step 3, early):** four statements were over point 4's bar in the 2026-12-15 reading (02:04Z to 20:59Z), and none of them depends on this milestone's change. Each has its own note, with its call site, cadence and likely cause:
  - [w22/104](../../blocked/104.md): the build-minutes and bandwidth sweeps' month-to-date sum (`8152776990037249119`, mean 222.15 ms, 14.5% of the total).
  - [w22/105](../../blocked/105.md): the free-hours sweep's month-to-date sum (`4995344169805827889`, mean 83.42 ms).
  - [w22/106](../../blocked/106.md): the billing outbox's metrics read (`-2413446845474912080`, mean 507.95 ms).
  - [w22/107](../../blocked/107.md): the usage coverage read (`-9109876686145189767`, mean 203.42 ms).
- **Next, in one sitting once production can be read (t005), then t008:**
  1. Find R: the creation time of the bex-api ReplicaSet whose pods run `sha256:f46d6fdb…`, or the first `kube_pod_container_info` sample of a bex-api pod with that digest.
  2. Point 2: on the bex-db primary, read both tables' `seq_scan`, `seq_tup_read` and `last_seq_scan`, `pg_postmaster_start_time()`, and the cluster's `currentPrimary` and `currentPrimaryTimestamp`.
     - If the primary started and was promoted before R, and both `last_seq_scan` values are before R or empty, neither table was read sequentially from R to now: point 2 holds with zero rows.
     - A later scan that is not bex-api's, such as a one-off `pg_dump` (`COPY … TO stdout` run as `postgres` in `pg_stat_statements`, as on 2026-12-15), is recorded and set aside.
     - If bex-api read a table sequentially after R, or the counters start after R, take this reading as the window's start, park with a date gate 24 hours later, and write point 2 from the difference, as the 2026-12-15 plan did.
  3. Point 3: the route's mean and p95 over [R, R+24h] from `increase(bex_api_http_request_duration_seconds_{sum,count,bucket}{route="/v1/agent-session-model-credentials"}[24h])` evaluated at R+24h. Production's Prometheus keeps 30 days and at most 30 GB (`server.retention` and `server.retentionSize` in `deploy/gitops/overlays/prod/kustomization.yaml`), so R ages out around 2027-01-19. Corrected 2026-12-21: this line first gave the base's 10 days and 7 GB (`deploy/gitops/base/prometheus.yaml`), which only local clusters keep. Credit the route's change to this milestone only as far as the headroom statement's own mean moved: if the postmaster predates R, `pg_stat_statements` holds both the old statement's mean on the rebuilt cluster and the new one's.
  4. Point 4: rank `bex`'s statements by `total_exec_time`, noting each one's `stats_since`, and set aside the old headroom and inventory statements (`-1991550665260472263` and `5018793727866776139` in the 2026-12-15 reading; match by text if the queryids changed) and any one-off dump. Write the top 10 into this README. Check w22/104 to w22/107 against it, note any that is no longer over the bar, and file each other statement that is.

## Unblocked, t005 measured, closed (2026-12-21)

- **Unblocked (verified evidence):** this checkout can read production again. The user restored access on 2026-12-21, and `bash scripts/ops/fetch-app-kubeconfig.sh` exited 0 at 22:44Z with the control-plane host key pinned. The 2026-12-20 record's cause is stale: `.env`'s SSH key paths made the script fail, not a `HCLOUD_TOKEN` the Hetzner API refuses. The kubeconfig was kept outside the repository and deleted after the reading.
- **R is 2026-12-20T00:46Z.** Kubernetes no longer keeps that roll's ReplicaSets, so R comes from Prometheus, which holds everything from 2026-12-18T07:57:57Z (`prometheus_tsdb_lowest_timestamp_seconds`; the rebuild gave it a new volume).
  - In `kube_pod_container_info` and `kube_pod_container_status_ready`, the two pods of ReplicaSet `7948bdfd8c` run `sha256:f46d6fdb…`. They started at 00:44:04Z and 00:44:17Z and were ready from 00:45:10Z.
  - The last pod on `sha256:82f2faa1…` (ReplicaSet `7db9467dc6`) was last ready at 00:45:05Z.
  - The new inventory check's `pg_stat_statements` entry starts at 00:44:04.58Z, the first new pod's first run. R is the next whole minute.
  - Every pin since carries `b495df8daa`. At the reading both bex-api pods run `96819d121ef8`'s `sha256:86240ad8…`.
- **Point 2 holds: from R to the reading, bex-api read neither table sequentially.** That is 0 rows per 24 hours, against bars of 5.89 million and 2.51 million.
  - `currentPrimary` is `bex-db-1`, promoted at 2026-12-18T08:11:15.09Z. Its postmaster started at 08:11:15.24Z, both before R.
  - The table below was read at 22:44:38Z. A second reading at 22:51:37Z found the same counts, apart from `idx_scan`.

  | Table | `seq_scan` | `seq_tup_read` | `idx_scan` | `last_seq_scan` | `reltuples` |
  | --- | --- | --- | --- | --- | --- |
  | `agent_model_usage_events` | 7 | 968,527 | 16,247 | 2026-12-18T08:12:54.85Z | 132,464 |
  | `product_inventory_batches` | 4,096 | 412,359,409 | 38,313 | 2026-12-20T00:34:22.91Z | 100,236 |

  - `product_inventory_batches` was last read sequentially at 00:34:22Z, before the first new pod started. Its 4,096 scans are the old inventory check's, from bex-api's first start on the rebuilt cluster (09:13Z) to the roll: 412.4 million rows in 39.4 hours. That is about 251 million a day, the same rate as the 250 million of 2026-12-14.
  - All seven scans of `agent_model_usage_events` come from one statement, set aside: a one-off `DO` block run by hand as `postgres` during the rebuild (2026-12-18T08:12:54Z, 19.7 s), which counted rows in every table's text columns. No mint ran on the rebuilt cluster before R (next point), so the old headroom statement never ran there: `-1991550665260472263` has no entry.
- **Point 3 holds: over [R, R+24h] the mint route answered 3,638 requests with a mean of 0.0145 s, a p50 of 0.0148 s and a p95 of 0.0274 s.** The bars are 0.05 s and 0.12 s, and before it was 0.097 s and 0.211 s.
  - These come from `increase(bex_api_http_request_duration_seconds_{sum,count,bucket}{route="/v1/agent-session-model-credentials"}[24h])` at 2026-12-21T00:46Z.
  - On the rebuilt cluster the route had no request before 2026-12-20T07:00Z, so those 24 hours hold about 17.8 hours of traffic.
  - The 46 hours from R to the reading give 7,953 requests, a mean of 0.0152 s and a p95 of 0.0313 s.
- **Which change moved what.**
  - The route's mean fell by 82.5 ms. The headroom statement's own mean fell by 90.6 ms: the old statement averaged 90.74 ms on 2026-12-15 (1,380 calls). The new one here (`4139581661725153616`) averages 0.17 ms over 8,007 calls from 2026-12-20T07:00:51Z, with a max of 10.5 ms, 50 shared blocks a call and no JIT function compiled. The table is about the same size (132,464 rows against 136,557).
  - So this milestone's change accounts for the route's whole fall. [m1129](../m1129/README.md)'s lower CPU cannot be told apart from it on this route. m1089's `limits.cpu: 1` was already live during the before window, from 2026-12-13T22:37Z.
  - The inventory check, measured on this cluster on both sides of the roll: the old `5018793727866776139` ran 5,716 times with a mean of 10.92 ms and 690 shared blocks a call. The new `13199434483798557` ran 6,770 times from 00:44:04Z with a mean of 0.03 ms and 3 blocks a call.
- **Point 4 holds.**
  - `pg_stat_statements` on `bex-db-1` counts from `stats_reset` 2026-12-18T08:09:15Z, and `dealloc` is 0. At 22:48:24Z `bex` held 948 statements, with 1,385,889.5 ms of execution time over 14,063,308 calls.
  - The top 10 by total execution time are below. The old inventory check (`5018793727866776139`, 62,429.1 ms, fifth) is set aside. "Since" is each statement's `stats_since`.

  | # | `queryid` | Statement | Since | Calls | Total ms | Mean ms | Share |
  | --- | --- | --- | --- | --- | --- | --- | --- |
  | 1 | `8152776990037249119` | the build-minutes and bandwidth sweeps' month-to-date sum (w22/104, old SQL) | 12-20T06:39Z | 1,568 | 169,621.8 | 108.18 | 12.2% |
  | 2 | `-9109876686145189767` | the usage coverage read (w22/107, old SQL) | 12-18T09:13Z | 434 | 136,870.5 | 315.37 | 9.9% |
  | 3 | `4995344169805827889` | the free-hours sweep's month-to-date sum (w22/105, old SQL) | 12-18T09:13Z | 1,884 | 75,737.4 | 40.20 | 5.5% |
  | 4 | `-6180973060929288741` | `SELECT COALESCE(MAX(window_start), $4) FROM usage_hourly WHERE resource_kind = $1 AND service_id = $2 AND kind …` | 12-18T09:13Z | 34,157 | 71,718.3 | 2.10 | 5.2% |
  | 5 | `-9064284784745997678` | `SELECT service_phase, availability, suspended, updated_at, status_read_at, …` | 12-18T09:13Z | 960,517 | 52,697.0 | 0.05 | 3.8% |
  | 6 | `8265599554238890362` | CloudNativePG's metrics exporter's database sizes (role `cnpg_metrics_exporter`) | 12-18T08:11Z | 5,195 | 48,234.7 | 9.28 | 3.5% |
  | 7 | `-952154587781817329` | `INSERT INTO product_hosting_daily … SELECT` | 12-18T09:13Z | 610,372 | 46,182.7 | 0.08 | 3.3% |
  | 8 | `-8324556238119272749` | `SELECT id, app_id, trigger, image, resolved_image, repo, branch, …` (deploys) | 12-18T09:13Z | 25,302 | 39,059.4 | 1.54 | 2.8% |
  | 9 | `-2413446845474912080` | the billing outbox's metrics read (w22/106, old SQL) | 12-20T06:39Z | 99 | 28,546.2 | 288.35 | 2.1% |
  | 10 | `6679549432058969631` | `INSERT INTO product_hosting_daily … SELECT` (the other one) | 12-18T09:18Z | 350,292 | 27,039.8 | 0.08 | 2.0% |

  - **Over the bar, with an item already:** w22/104 (on its mean and its share), w22/107 and w22/106. Their fixes reached production with pin `c7652b19a3c4` (2026-12-21T13:57Z; migrations 0429 and 0430 built their indexes at 14:02:14Z). So these rows are mostly the old SQL, and each item's own gate reads its new statement over 24 hours.
  - **No longer over the bar:** w22/105. Its old statement averaged 40.20 ms here (83.42 ms on 2026-12-15) and took 5.5% of the total. The item stays open for its own reading of the new statement.
  - **Over the bar and filed now:** two statements outside the top 10, both on their mean. [w22/109](../../blocked/109.md) is the disk meter's cursor (`-7793574199392659468`, 185 calls, mean 52.45 ms). [w22/110](../../blocked/110.md) is the billing emitter's quarantine pass (`5634133943886528129`, 134 calls, mean 63.75 ms).
  - **Set aside, not bex-api's:** 15 statements over 50 ms run once each by hand as `postgres` after the rebuild (the slowest is the `DO` block above, 19,686.5 ms), and the three `CREATE INDEX` statements of migrations 0429 and 0430 (65 to 86 ms, once each).
- **Closed:** definition of done points 1 to 4 hold. Point 1 is t003's test, unchanged since 2026-12-15.
