# w37 · m969 — A Postgres's Metrics charts mark its database events, and a cluster's badge zooms, as Render's do

**Worker:** worker37 **Goal:** A Postgres's Metrics charts draw its database events (restarts, failovers, backups, upgrades and the rest) where they happened, as Render's do, so a spike reads against the event behind it, and a cluster's count badge zooms the page as a service's does since w37/m925. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's database events read and markers in metrics-page.md](done/t001.md) — **DONE** | 30m | — |
| t002 | [bex-api lists a Postgres's events over GraphQL `databaseEvents`](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [A Postgres's Metrics charts mark its events, and a cluster's badge zooms](done/t003.md) — **DONE** | 1h30m | t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t006 |

Total: **7 tasks, ~5h**.

## Definition of done

1. `docs/render-artifacts/metrics-page.md` records which database events Render marks on a Postgres's charts, from which read (`databaseEvents`), with each one's title and badge status, and which of them bex emits.
2. bex-api answers a Postgres's events, newest first, for a time window with paging, over GraphQL `databaseEvents`. Each event is the same object `event(id)` answers for its `evt-` id. A caller who cannot view the database's activity is refused as `serviceEvents` refuses one. `go test ./...` in `lego/backend` passes.
3. Every chart on a Postgres's Metrics page marks that database's events in the selected range, with Render's title and status for each type. A count badge zooms the page to the cluster's window through Render's pad and 30-second floor. A Key Value's charts still carry no markers, as on Render.
4. `datastore-metrics-panel.test.tsx` pins the markers and the cluster zoom on a Postgres's charts. `yarn lint` and `yarn test` in `dashboard/` pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/004](../004.md) (a Render parity follow-up of w37/m925 t004, 2026-12-10). w6/m871 had left "the Postgres Events overlay (not researched in depth)".
- **Findings at promotion (2026-12-10):**
  - **No bex read lists a Postgres's events.** bex records them as datastore audit effects (`audit_events` with a `database:<dpg-id>` target) and as observed facts (`datastore_event_facts`, w3/m82). `lego/backend/internal/events/service.go` says they have "no service-scoped list home … reachable only through Get by evt-… id". `Service.List` authorizes an App, and GraphQL has only `serviceEvents(serviceId, …)`. The workspace-wide webhook feed (`webhookEventsQuery`, `lego/backend/internal/store/webhooks.go`) already unions both datastore sources, and `service_event_index` indexes their `evt-` ids for `event(id)`. bex emits 25 Postgres types (`lego/backend/internal/eventvocab`).
  - **Render's read** (public dashboard bundle crawled with `scripts/lib/render_dashboard_ops.py`, entry `index-srwP8GAU.js`, 2026-12-10). `DatabaseMetrics-VmHJ6Ncq.js` sends `databaseEvents(databaseId, after, before, limit, descending, include) { cursor events { ...allDatabaseEvents } hasMore }` (the query is in `deploy-DuqaG330.js`). It sends `descending: true` and `limit: 50` first, then pages up to 500 at a time to fill the window. `include` is omitted while every type is picked in its events picker, and every type is picked by default.
  - **Render's types** (`event-timeline-utils-CChFtxlr.js`, the picker list `w` and the title, status and icon switches). There are 32 types: DatabaseCreated, Available, Unavailable ("Database unavailable (OOM)" when `oom`), Restarted, SuspenderAdded/Removed, Backup Started/Completed/Failed, Restore Succeeded/Failed, WalArchiveFailed (placed at its `coverageEnd`, not its `timestamp`), PitrCheckpoint Started/Completed/Failed, Upgrade Started/Succeeded/Failed, HAStatusChanged (titled by its `message`), ClusterLeaderChanged ("HA failover completed" with a `leader`, else "HA failover started"), ReadReplicasChanged, ReadReplicaStale, MaintenanceStarted/Ended, PlanChanged, DiskSizeGiBChanged, DiskAutoscalingEnabledChanged, ConnectionPoolChanged, ConnectionPoolEnabledChanged, ParameterOverridesChanged and Credentials Created/Deleted.
  - **Render's statuses.** Success: Available, RestoreSucceeded, UpgradeSucceeded, BackupCompleted, PitrCheckpointCompleted, and a leader change with a leader. Outlined (started): UpgradeStarted, BackupStarted, PitrCheckpointStarted, and a leader change without one. Critical: Unavailable, RestoreFailed, UpgradeFailed, WalArchiveFailed, BackupFailed, PitrCheckpointFailed. Every other type is neutral.
  - **Render's chart props.** Every chart gets `eventChartProps` (`eventData`, `onEventClick`, `selectedEvent`, `hoveredEvent`, `eventsLoadedFrom`). A cluster's badge zooms through the same pad (`ce`) and floor as a service's (w37/m925). A single event's badge selects the event in the page's event timeline (`?event=`), which bex's Postgres Metrics does not have.
  - **bex's charts.** `SvgLineChart` and `SvgBarChart` draw markers from `markers` and `markersServiceId`. `ChartEventStrip` (`chart-event-markers.tsx`) links a single badge to a service's deploy or Events tab, so it needs a database form. `DatastoreMetricsPanel` already provides `ChartZoomContext`. The webhook locales already word every `postgres_*` type (`dashboard/src/features/webhooks/locales/*.ts`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics); [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters).
- **Expected outcome:** a spike on a Postgres's chart reads against the restart, failover, backup or upgrade behind it, as on Render, and a cluster of events zooms the page to that moment.
- **Why now:** w37/m925 made a cluster's badge zoom, and a Postgres's Metrics is the one Render page with event markers that bex draws none on.
- **Render parity task:** included (t004). The change adds a GraphQL read and changes the dashboard's Postgres Metrics. Render has no REST or MCP list of a database's events: its OpenAPI has only `/services/{serviceId}/events` and `/events/{eventId}`, and its MCP `list_events` takes a `serviceId`. So bex adds none either.
- **Out of scope (t004 files them unless already filed):** the event timeline and event-type picker on a Postgres's Metrics page, with a single badge selecting its event there (the service form of this is w37/006). Also out of scope: the Render types bex does not emit for a database (SuspenderAdded/Removed, MaintenanceStarted/Ended, DatabasePlanChanged, DatabaseConnectionPoolChanged; ParameterOverridesChanged is retired by w2/066 D2=A).

**Verified 2026-12-10 (t007):** (1) `docs/render-artifacts/metrics-page.md` § Postgres event markers records the read, its paging and `include`, and all 32 types with title, status and bex type. (2) GraphQL `databaseEvents` lists a Postgres's events newest first in a window with paging, each equal to `serviceEvent(id)` and REST `GET /v1/events/{eventId}`, refusing a non-member and a Key Value's or service's id (`database_events_test.go`, `database_events_pg_test.go`); `go test ./...` in `lego/backend` runs in the push's gate. (3) Every chart on a Postgres's Metrics page marks its events with Render's title and status, a count badge zooms through the pad and 30-second floor, and a Key Value's charts carry none. (4) `datastore-metrics-panel.test.tsx` pins the markers and the zoom by pointer and keyboard; `yarn lint` and `yarn test` pass. Follow-ups: [w37/014](../../014.md), [w37/015](../../015.md), [w37/016](../../016.md), [w37/017](../../017.md).
