# w37 · m1014 — A Postgres's events record what Render's titles and placement read: WAL coverage end, OOM cause, HA message, autoscaling value

**Worker:** worker37 **Goal:** a Postgres's WAL archive failure is marked and listed at the time its archive coverage ended, an outage the instance ran out of memory in reads "Database unavailable (OOM)", an HA change is titled by its message and a disk autoscaling toggle reads enabled or disabled, as on Render, because bex's events record each detail Render's dashboard reads. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's four database event details in metrics-page.md](t001.md) | 30m | — |
| t002 | [A disk autoscaling toggle's event records the value it set](t002.md) | 1h | t001 |
| t003 | [An HA change's event carries a message](t003.md) | 30m | t001 |
| t004 | [An outage an OOM kill caused records `oom_killed`](t004.md) | 1h30m | t001 |
| t005 | [A WAL archive failure records its coverage end](t005.md) | 2h | t001 |
| t006 | [A Postgres's Metrics places a WAL archive failure at its coverage end](t006.md) | 1h | t002, t003, t004, t005 |
| t007 | [Render parity](t007.md) | 30m | t006 |
| t008 | [Simplify](t008.md) | 20m | t007 |
| t009 | [Test coverage](t009.md) | 30m | t007 |
| t010 | [Closeout](t010.md) | 10m | t009 |

Total: **10 tasks, ~8h10m**.

## Definition of done

1. `docs/render-artifacts/metrics-page.md` § Postgres event markers records the four details Render's dashboard reads (`coverageEnd`, `oom`, `message`, `enabled`), where its chart and timeline place and order a WAL archive failure, the details rows they show, and that Render's REST event schema carries none of them, with the chunk and identifier for each.
2. A disk autoscaling toggle's `postgres_disk_autoscaling_enabled_changed` carries `enabled` on REST `GET /v1/events/{eventId}`, GraphQL `serviceEvent(id)` and `databaseEvents`, and MCP; a row recorded before reads no `enabled`.
3. `postgres_ha_status_changed` carries a `message` on the same surfaces, its wording Render's where t001 could verify it, or recorded as a decision.
4. A Postgres outage an instance's OOM kill caused records `postgres_unavailable` with `reasonCode` `oom_killed` and Render's `oom: true` on the same surfaces; any other outage keeps `readiness_failed`.
5. A `postgres_wal_archive_failed` records the end of its WAL archive coverage and carries it as `coverageEnd` (RFC3339) on the same surfaces, or the capture records why bex cannot observe it.
6. A Postgres's Metrics charts mark, and its event timeline orders, groups by day and times, a WAL archive failure at its `coverageEnd` when it has one; the OOM, HA and autoscaling titles read their recorded detail.
7. The store, events and `chart-events.test.ts` tests (and the operator's, for what t004 and t005 project) pin each; `go test ./...` in `lego/backend`, `make test` and `make lint` in `lego/operator`, `yarn lint` and `yarn test` pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/017](../done/017.md), a Render parity follow-up of [w37/m969](../done/m969/README.md) t004, 2026-12-10.
- **Findings at promotion** (`main` at `6dfa881243`, 2026-12-11; Render's public dashboard bundle crawled the same day, entry `index-CyDLP_q0.js`, `deploy-DuqaG330.js`, `event-timeline-utils-CChFtxlr.js` and `events-loaded-tracking-DaWwvMeO.js` unchanged since m969):
  - **Render's fields.** `allDatabaseEvents` spreads `databaseWalArchiveFailedFields { coverageEnd }`, `databaseUnavailableFields { oom }`, `databaseHAStatusChangedFields { message trigger { system user { … } } }` and `databaseDiskAutoscalingEnabledChangedFields { enabled }` (`deploy-*`). Render's public REST schema has none of them: its Postgres Unavailable details are empty, Postgres HA Status Changed has only `fromStatus` and `toStatus`, and `postgres_disk_autoscaling_enabled_changed` and `postgres_wal_archive_failed` have no details schema (`lego/backend/internal/api/openapi/render-public-api-1.json`).
  - **Render's placement.** `D` returns a `DatabaseWalArchiveFailed`'s `coverageEnd`, every other event's `timestamp`, and the formatter `M`, which feeds both the charts and the timeline, takes its time from `D`, sorts by it and groups by its day (`event-timeline-utils-*`). So the timeline also lists and times a WAL failure at its coverage end, not only the chart.
  - **Render's details rows** (`Se`, `events-loaded-tracking-*`): a `DatabaseUnavailable` with `oom` shows Reason "The database ran out of memory."; a `DatabaseWalArchiveFailed` always shows About "Render couldn't archive write-ahead log (WAL) files after this time. Point-in-time recovery might not reach a later time."; the HA change's Trigger is [w37/030](../030.md)'s. bex's `databaseEventDetails` (`dashboard/src/features/metrics/components/database-event-details.tsx`) already shows both rows, the OOM one off `reasonCode` `oom_killed`.
  - **The HA message.** Render's server writes it, and no public source shows its words. Render's dashboard toasts its own toggle as "High availability enabled for …" and "High availability disabled for …" (`index-*`).
  - **bex, autoscaling.** `postgres.Service` records the toggle as the generic `core.DatabaseDiskAutoscalingChanged` effect (`lego/backend/internal/postgres/service.go`, `RecordDatabaseEffect`), whose row stores no value; each typed audit detail is a column of `audit_events` (`connection_pool_enabled`, `high_availability_enabled`, migration 0108; `lego/backend/internal/store/audit.go`).
  - **bex, HA.** `postgres_ha_status_changed` rows already record `HighAvailabilityEnabled`, read as `fromStatus` / `toStatus` (`haStatuses`, `lego/backend/internal/events/rest.go`), but set no `message`. GraphQL's details read `message` and `enabled` from the REST projection (`lego/backend/internal/events/graphql.go`), so a value set there reaches REST, GraphQL and MCP alike.
  - **bex, OOM.** The control plane maps a Postgres's Ready=False to `reason_code` `readiness_failed` (`applyDatastoreReadyCondition`, `lego/backend/internal/store/datastore_observations.go`), and `datastore_event_facts_reason_code_check` allows only `''`, `readiness_failed`, `admin` and `billing` (migration 0403). Nothing reads a CNPG instance's OOM kill: the operator lists the instance pods (`database_controller.go`) but projects no termination reason onto the Database. A service's OOM rides the App CR's instance exits instead (`lego/backend/internal/store/reconciler.go`, `EventReasonOOMKilled`).
  - **bex, WAL coverage end.** `walArchiveFacts` (`lego/backend/internal/store/datastore_lifecycle_facts.go`) records the failure at the pass that saw the `WALArchiving` condition go False, with its message, and nothing else; the condition is CNPG's `ContinuousArchiving` mirrored by `stampWALArchivingCondition` (`lego/operator/internal/controller/database_controller.go`), or bex's own stall from Prometheus (`database_wal_stall.go`), which already reads CNPG's `cnpg_pg_stat_archiver_seconds_since_last_archival`. A stall is detected at least 15 minutes after the last archival, so the detection time and the coverage end differ by that much or more.
  - **The dashboard.** `toDatabaseEventMarkers` (`dashboard/src/features/metrics/lib/chart-events.ts`) already reads `reasonCode` `oom_killed`, `message` and `enabled`, and marks a WAL failure at its timestamp; the `DatabaseEvents` query reads no `coverageEnd`.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** a Postgres whose WAL archive failed shows the failure where its point-in-time recovery stops, and its OOM outage, HA change and autoscaling toggle read Render's specific titles, in the charts and the timeline.
- **Why now:** w37/m969, m1007 and m1013 built a Postgres's markers, timeline, picker and suspend events; these four are the titles and the placement that still read Render's general form.
- **Render parity task:** included (t007). The change adds fields to the details of four event types on REST, GraphQL and MCP, and changes the Postgres Metrics page.
- **Out of scope:** the HA change's, backup's and restore's Trigger, duration, reason and source details ([w37/030](../030.md)); a Key Value's outages, which Render's Key Value Metrics marks no events for; backfilling events recorded before each change.
