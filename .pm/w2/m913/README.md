# w2 · m913 — Postgres load by wait event answers on Render's `/metrics/postgres-load`

**Worker:** worker2 **Goal:** Render's `GET /metrics/postgres-load` answers on bex as the average number of active sessions per step, one series per wait event, so a tenant can see whether a slow database is queuing on CPU, locks or I/O. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A custom exporter query counts active client sessions by wait event, `CPU` when not waiting | 45m | w7/m906/t002 |
| [t002](t002.md) | Keep the series and add the `postgres_load` metric id, averaged per step | 60m | t001 |
| [t003](t003.md) | Mount Render's REST path, one Postgres ID at a time; GraphQL and MCP; drop the omission | 40m | t002, w2/m910/t001 |
| [t004](t004.md) | Prove it on `dev-2` with pgbench and a held lock | 40m | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~4h35m**.

## Definition of done

1. On `dev-2`, `GET /v1/metrics/postgres-load?resource=<dpg-id>` during a pgbench run answers a `CPU` series and, while one session holds a row lock others wait on, a series labeled `waitEventType=Lock`, `waitEvent=transactionid` (or `relation`). The unit is `unitless`, and the values are averages per step, not samples.
2. An idle database answers no series. The exporter's own session is never counted.
3. An HA database's ID counts only its primary; a read replica's ID answers that replica's load; two IDs answer 400.
4. GraphQL and MCP return REST's series; the operation ID is out of `renderOperationOmissions`; `go test ./...` in `lego/backend`, `make test` in `lego/operator` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-09, item 4), filed by `/pmx them all to w2`. Evidence: Render's live OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, re-fetched 2026-12-09: sha256 `909eb0a01beb…`, 275 operations) against bex's round-10 pin (`lego/backend/internal/api/openapi/render-public-api-1.json`, sha256 `8965bb50…`, 267 operations), and `bash scripts/render-schema-drift.sh` run on `origin/main@b1ad143f65` the same evening. Render's description:
  - "the average number of active sessions on a Postgres database over each step, by what each session was waiting on. A session that is running and not waiting counts as `CPU`".
  - "one time series per wait event, labeled `waitEventType` and `waitEvent` … in `unitless`. Sessions in all of the instance's databases are added together. An idle database returns no series. For a high availability database, only the primary is counted; pass a read replica's ID to get that replica's load. Query one Postgres ID at a time".
  - render-oss/cli v2.43.0, bex's CLI pin, already sends it.
- **Board state:** [w2/m910](../done/m910/README.md) t001 pins the operation as an omission owned here. w7/m906 t002 added the per-Cluster custom-queries ConfigMap this milestone extends (w2/m912, filed for it, was dropped 2026-12-10 as a duplicate of w7/m906). CNPG's default queries have no wait-event breakdown.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); ADR006; ADR018 [Metrics](../../../docs/ADR018/metrics.md).
- **Expected outcome:** a tenant diagnosing a slow database sees where sessions wait, through Render's own API and CLI.
- **Why now:** it follows w7/m906's mechanism directly. Without it, the one Render Postgres metric that explains slowness stays an omission.
- **Decision state:** bex samples `pg_stat_activity` at the existing 60-second scrape and averages the samples in each step. Render does not state its sample rate, so for steps of 60 seconds or more this is the parity-sufficient choice under ADR008 and this proposal's recommendation, not a user decision. A finer sample rate is a follow-up if the parity task finds Render's values differ.
- **Render parity task:** included (t005). REST, GraphQL and MCP change.
