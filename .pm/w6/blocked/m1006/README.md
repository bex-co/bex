# w6 · m1006 — Postgres and Key Value metrics join the metrics stream, under Render's names

**Worker:** worker6 **Goal:** a workspace's metrics stream also carries its managed Postgres's and Key Value's metrics as Render's reference lists them: the 37 `render.postgres.*` series, the 2 `render.keyvalue.*` series, and the disk capacity, usage and I/O series for both. Each has Render's attributes (`database_name`, `replication_host`), and every series bex cannot source is named and filed. **Status:** blocked (t001, t002, t005, t006 done 2026-12-12; t003, t004 and t007 wait for the production pin carrying `aaa9ae9566`; Render's reference lists 42 `render.postgres.*` series, of which 32 are read from Prometheus, 8 from PgBouncer ([269](../../done/269.md)) and 2 from Loki ([270](../../done/270.md)), so all 42 are sent; t003 walks production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Map each Render datastore series to its bex source, and list the ones bex lacks](done/t001.md) — **DONE** | 1h | w6/m1003/t002 |
| t002 | [The exporter sends the mapped Postgres and Key Value series with Render's attributes](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [Walk on dev-6 and production, a read replica included, and file each missing series](t003.md) | 45m | t002 |
| t004 | [Render parity](t004.md) | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](t007.md) | 10m | t005, t006 |

## Definition of done

- On production, in a disposable Pro workspace with a Postgres (and a read replica) and a Key Value, a collector at the stream's URL receives every series t001 mapped, with Render's names, units and attributes:
  - `database_name` on the per-database series;
  - `replication_host` on the two lag series;
  - `render.postgres.recovery.conflicts` from the replica only;
  - `render.service.disk.*` for both datastores.
- Each series bex cannot source yet is listed in t001's map and filed as its own note. None is sent under a made-up value.
- ADR018 § Metrics "Metric streams (external)" names the datastore coverage.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 5, verified and filed by the user.
  - **Render:** [metrics-streams-reference](https://render.com/docs/metrics-streams-reference) lists 37 `render.postgres.*` series (checkpoints, connections and pool, blocks, tuples, sizes, locks, replication lag, temp files, transactions, archiver failures), `render.keyvalue.connections` and `connection.limit`, and the disk series for "persistent disks, Postgres, Key Value".
  - **bex:** `lego/backend/internal/metrics/datastore.go` and `source.go` already read many of the sources: `cnpg_pg_stat_database_xact_commit`/`rollback`, `cnpg_pg_database_size_bytes`, `cnpg_bex_database_indexes_size_bytes`, `cnpg_pg_replication_lag`, `cnpg_pg_database_xid_age` and the Key Value exporter's counters (`lego/operator/internal/controller/keyvalue_controller.go`).
- **User decision:** see [m1002](../m1002/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a team that alerts on its Render Postgres's connections, replication lag or wraparound in its own provider keeps those alerts on bex.
- **Why now:** it completes [m1003](../m1003/README.md)'s stream for the resources Render also streams. It is last in the queue because services come first.
- **Render parity task included (t004):** the change is customer-facing in the metrics a customer receives.
