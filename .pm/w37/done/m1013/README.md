# w37 · m1013 — A Postgres's suspend and resume are database events, as Render's SuspenderAdded and SuspenderRemoved

**Worker:** worker37 **Goal:** a Postgres's suspend and resume, by its owner or by the platform, list in its `databaseEvents`, mark its Metrics charts and fill its event timeline with Render's titles, so a gap in its charts reads against the suspension behind it, as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's database suspend and resume events in metrics-page.md](done/t001.md) — **DONE** | 30m | — |
| t002 | [A user's suspend and resume of a Postgres list in `databaseEvents`](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [The platform's suspensions of a Postgres are `suspender_added` and `suspender_removed` facts](done/t003.md) — **DONE** | 1h30m | t002 |
| t004 | [A Postgres's Metrics marks, lists and picks its suspend and resume with Render's titles](done/t004.md) — **DONE** | 1h30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, ~6h**.

## Definition of done

1. `docs/render-artifacts/metrics-page.md` § Postgres event markers records Render's `SuspenderAdded` and `SuspenderRemoved` for a database: the fields its dashboard reads, its titles by `actor` and user against the viewer, the actors a database's events carry, and the selected event's Trigger, with the chunk and identifiers that show each.
2. A user's suspend and resume of a Postgres, over REST, GraphQL and MCP, list in GraphQL `databaseEvents` as `suspender_added` / `suspender_removed` with `actor` `user` and `suspendedByUser` / `resumedByUser`, each equal to `serviceEvent(id)` and REST `GET /v1/events/{eventId}`, and `include` narrows to them.
3. The platform's suspensions of a Postgres (billing enforcement, free-plan expiry, storage full) and their lifting list there too, with Render's actor for each and no user, and one suspension or resumption reads as one event, never two.
4. None of them sends a webhook: `webhooks`' catalog and dispatch are unchanged, and a test proves a suspend and a resume dispatch nothing.
5. A Postgres's Metrics charts mark them and its event timeline lists them with Render's titles (Suspended or Resumed by you, by team member, by Render), its events picker's Database Suspended and Database Resumed read them, and a selected one shows Render's Trigger, in the dashboard's eight locales.
6. `database_events_test.go`, the store PG tests (`database_events_pg_test.go` and the datastore facts test), a webhooks test, `chart-events.test.ts` and `datastore-metrics-panel.test.tsx` pin it; `go test ./...` in `lego/backend`, `make lint`, `yarn lint` and `yarn test` pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/015](../015.md), a Render parity follow-up of [w37/m969](../m969/README.md) t004, 2026-12-10.
- **Findings at promotion** (`main` at `c62b2f5677`, 2026-12-11):
  - **A user's suspend and resume are already audit rows.** `postgres.Service.setSuspended` (`lego/backend/internal/postgres/lifecycle.go`) records `postgres.Suspend` / `postgres.Resume` through `recordDatabaseAllowedWrite`, target `database:<dpg-id>`, once the write lands and only when `spec.suspended` changed (the workspace audit log's `SuspendPostgresEvent` / `ResumePostgresEvent`, `internal/audit/service.go`). The audit index trigger (`bex_index_audit_service_event`, migration 0174) indexes every allowed `database:` row in `service_event_index`, so each already has an `evt-` id. But `ListDatabase` reads only the verbs of `eventvocab.DatastoreAuditTypes()` (`databaseVerbs`, `lego/backend/internal/events/service.go`), and `view` types an audit row only through `eventTypes` or `indexedAuditEventTypes`, so neither verb is an event.
  - **The webhook trap.** `webhooks.verbEvents` starts from `eventvocab.DatastoreAuditTypes()` and the dispatcher pushes exactly its verbs into the feed query (`lego/backend/internal/webhooks/service.go`). Adding the two verbs there would send webhooks Render's catalog has no datastore type for. They belong in a database-only map in `internal/events`. On the fact side, `webhooks.factEvents` maps by `fact_type` across both fact tables; `suspender_added` is in neither its keys nor Render's webhook types, so a datastore fact of that type dispatches nothing as long as nobody adds it there.
  - **The service precedent.** A service's `suspender_added` / `suspender_removed` come from the owner's `apps.Suspend` / `apps.Resume` audit rows (details `actor` `user`, `suspendedByUser` / `resumedByUser` from the caller, `view`'s `TypeSuspenderAdded` arm) and from platform-hold facts in `service_event_facts` (`store.PlatformSuspenderFacts`, w5/m776), with one event per suspender lifted (w37/m977: a resume that went live logged `suspender_removed` for actor `user` and for actor `stuck_crashlooping`).
  - **A Postgres's platform suspenders.** `PostgresView.Suspenders` (`postgres/service.go`) reads `admin` for a storage-full suspension (`appv1alpha1.AnnotationStorageFullSuspended`, set by the operator, `lego/operator/internal/controller/database_storage_full.go`, w6/m730), `billing` for billing enforcement (`core.AnnotBillingEnforcement`, `internal/billing/enforcement.go` `enforceOne` / `recoverOne`) and for the free-plan expiry sweeper (`annotationFreeExpirySuspended`, `postgres/expiry.go`, w8/m126), else `user`. None records a `datastore_event_facts` row; `billing.recordSuspenders` records facts for Apps only. The operator has no store, so the control-plane reconciler's datastore pass (`reconcileDatastores`, `observedDatastoreLifecycleFacts`, `internal/store/datastore_lifecycle_facts.go`) is where every platform suspension can be observed, against a latch on `datastore_observed_checkpoints` (which already holds `suspended`).
  - **One event, not two.** Only the owner's Resume lifts a storage-full suspension (the operator then drops its annotation), and billing and free-expiry suspensions refuse the owner's Resume (`RequireBillingMutation`, `expiredResumeError`). So a storage-full suspension's lifting is a `postgres.Resume` audit row and the platform's latch must not record it a second time; which actor and user Render's event carries then is t001's to read and t003's to follow.
  - **The dashboard.** `toDatabaseEventMarkers` (`dashboard/src/features/metrics/lib/chart-events.ts`) has no viewer, so the "by you" title needs one passed in (the timeline's details already read `isViewerEmail`, `database-event-details.tsx`). `DATABASE_EVENT_TYPES` (`lib/database-event-types.ts`) gives `SuspenderAdded` and `SuspenderRemoved` no bex types, so the picker reads nothing for them. The `DatabaseEvents` query (`features/databases/api/databases.graphql`) reads no `actor`, `suspendedByUser` or `resumedByUser`.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** a suspended Postgres's empty stretch on its charts starts at a "Suspended by …" marker and ends at a "Resumed by …" one, and its timeline and picker list them, as on Render.
- **Why now:** w37/m969 and w37/m1007 gave a Postgres's Metrics its markers, timeline and picker; suspend and resume are the two Database Status types in Render's picker that still read nothing in bex.
- **Render parity task:** included (t005). The change adds two types to GraphQL `databaseEvents` and the by-id reads, and changes the dashboard's Postgres Metrics. Render has no REST or MCP list of a database's events, and its webhook catalog has no datastore suspend type, so neither gains one.
- **Out of scope:** Render's database maintenance events ([w37/016](../../016.md)); the details other Postgres events do not record ([w37/017](../../017.md), [w37/030](../../030.md)); a Key Value's suspend and resume, which Render's Key Value Metrics marks no events for.

## Closeout (2026-12-11)

Every item of the definition of done holds on the shipped tree:

1. `docs/render-artifacts/metrics-page.md` § Postgres event markers records Render's `SuspenderAdded` and `SuspenderRemoved` fields, titles, icons, actors and Trigger rows, with the chunk and identifier for each (t001).
2. `TestDatabaseEventsListTheOwnersSuspendAndResume` pins the owner's suspend and resume as `suspender_added` / `suspender_removed` with `actor` `user` and the person, each equal to `serviceEvent(id)` and REST `GET /v1/events/{eventId}`, and `include` narrowing to them; `TestPGListDatabaseSuspendAndResume` lists them against real Postgres.
3. `TestPlatformSuspensionsRecordOnceEach`, `TestPlatformSuspenderIgnoresAnOlderRead`, `TestPlatformSuspenderBaselines` and `TestPGPlatformSuspensionRecordsOnce` pin billing enforcement, the free-plan expiry and a full disk each recording once with actor `billing` or `admin` and no person, billing's lifting once, the owner's resume of a storage-full suspension recording no second event, four replicas sharing one row and a late older read recording nothing; `TestDatabaseEventsListThePlatformsSuspensions` reads them with that actor.
4. `TestPostgresSuspendAndResumeSendNoWebhook` pins that neither verb nor fact is pushed down, projected or advertised; `webhooks`' catalog and dispatch are unchanged.
5. `chart-events.test.ts`, `database-event-types.test.ts` and `datastore-metrics-panel.test.tsx` pin the titles by you, by team member and by bex, the icons, the picker's Database Suspended and Database Resumed, and the Trigger rows, in the eight locales.
6. `go test ./...` in `lego/backend`, `make lint`, `yarn lint` and `yarn test` pass. A live check needs a production deploy carrying the change and a Postgres the platform suspends, which no fixture workspace can be made to have; the suspend and resume by the owner ride the same audit rows production records today.
