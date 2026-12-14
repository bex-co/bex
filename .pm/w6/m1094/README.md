# w6 · m1094 — An HA Postgres fails over after about 30 seconds of primary unavailability, and its standby takes no connections, as on Render

**Worker:** worker6 **Goal:** an HA database's standby is promoted only once the primary has been unavailable for about 30 seconds, as Render promises. A manual Trigger failover stays fast. No Service name reaches the standby. **Status:** todo (t001, t003, t004 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [CNPG waits before promoting an HA standby](done/t001.md) — **DONE** | 45m | — |
| t002 | [Measure automatic failover on dev-6 and tune it to Render's 30 seconds](t002.md) | 1h15m | t001 |
| t003 | [CNPG's default `-ro` and `-r` Services are off, so no Service reaches the standby](done/t003.md) — **DONE** | 45m | — |
| t004 | [A manual Trigger failover stays fast](done/t004.md) — **DONE** | 30m | t001 |
| t005 | [Check failover timing and the Services on production](t005.md) | 45m | t002, t003, t004 |
| t006 | [Render parity](t006.md) | 20m | t005 |
| t007 | [Simplify](t007.md) | 15m | t006 |
| t008 | [Test coverage](t008.md) | 30m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

## Definition of done

- On dev-6, for each Render cause that keeps the primary down, no promotion happens before 25 s and promotion happens by 35 s. The causes are a node that stops responding, a network outage and a PostgreSQL crash. A crash the instance manager recovers in under 25 s causes no failover. The table is in ADR009 § Failover.
- `POST /v1/postgres/{id}/failover` still promotes the standby within 15 s.
- An HA Postgres has no `<id>-ro` or `<id>-r` Service, on dev-6 and on production. Every replica, pooler, proxy and backup path still works.
- The operator projection test shows `failoverDelay` on HA clusters only. A second projection is byte-identical.
- On production, a disposable HA Postgres in `bex-canary` shows the same timings (t005).
- ADR018 § Managed Postgres's HA row cites the measured timings.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 2, filed by the user's `/pm them to w6`. Researched at `3ff0f9d63f` and filed at `464493d68b`.
  - **Render** ([postgresql-high-availability](https://render.com/docs/postgresql-high-availability), read 2026-12-13):
    - "Render automatically triggers a failover to your database's standby instance whenever your primary instance becomes unavailable for 30 seconds."
    - "You can't connect to a HA database's standby instance or use it for query scaling purposes."
  - **bex at `464493d68b`:**
    - `cnpgClusterSpec` (`lego/operator/internal/controller/database_controller.go:615`) sets no `failoverDelay`, and no file in `lego` names it. CNPG's default is 0. ADR009 § Failover recorded a promotion about 14 s after the primary's Pod was deleted.
    - `readWriteServices` (`database_internal_host.go:52-67`) adds `<id>-a` but leaves CNPG's default `-ro` and `-r` Services on.
    - Since w6/m467, readers use `<id>-ro-<name>` on clusters of their own (ADR009 § spec.readReplicas). So on an HA primary, `<id>-ro` selects only the standby, and `<id>-r` selects any instance.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first), and [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md), row "HA · failover · read replicas".
- **Expected outcome:**
  - A brief primary hiccup no longer triggers a failover. Every failover can lose the last asynchronous writes, as Render's page also says.
  - A same-workspace client can no longer read a standby whose data may be stale.
- **Why now:** HA is a paid feature, and w5/m1057 has just hardened its failover API. Waiting 30 seconds is the parity-first choice. It costs up to about 30 seconds more downtime in a real outage, which is what Render's customers get.
- **Render parity task included (t006):** REST, GraphQL and MCP keep their shape. The behavior and any dashboard text about automatic failover must match Render.
- **Not here:** zone separation of the standby, which needs the user's decision ([285](../285.md)).
