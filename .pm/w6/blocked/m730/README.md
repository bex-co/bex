# w6 · m730 — A Postgres that fills its storage is suspended, and suspended again if resumed without more storage, as on Render

**Worker:** worker6 **Goal:** a database whose storage is full is suspended by bex and reads why on every surface; it can be resumed, is suspended again if its storage is not increased in time, and stays healthy once storage is added, as Render does. **Status:** blocked (t001–t004 done and shipped in `f825315d57`; t005's production check waits for a pin carrying it and w6/m729's `6e493fc8aa`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's rule, the recommended suspender, threshold and grace window](done/t001.md) — **DONE** | 30m | — |
| t002 | [The operator suspends a Postgres whose storage is full](done/t002.md) — **DONE** | 1h30m | t001, w6/m729/t003 |
| t003 | [Resume, re-suspend after the grace window, clear on more storage](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [REST, GraphQL, MCP and the dashboard read the suspension](done/t004.md) — **DONE** | 1h30m | t003 |
| t005 | [Production check in a disposable QA workspace](t005.md) | 45m | t004 |
| t006 | [Render parity](t006.md) | 30m | t005 |
| t007 | [Simplify](t007.md) | 20m | t006 |
| t008 | [Test coverage](t008.md) | 45m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

## Definition of done

- On production, in a disposable QA workspace, a 1 GB Postgres with disk autoscaling off, filled to its size:
  - reads `status: suspended`, `suspended: suspended`, t001's suspender and a full-storage reason on REST `GET /v1/postgres/{id}`, GraphQL `database` and MCP `get_postgres`;
  - shows Render's explanation on the dashboard's Info page, with Resume Database and a link to increase storage;
  - after Resume, reads `available`, and without a storage increase is suspended again after the grace window;
  - after Resume and an increase to 5 GB, stays `available`.
- With disk autoscaling on, a database below the 16 TB cap and outside the 6-hour wait grows instead of being suspended.
- ADR009 and ADR018 record the behavior, with the suspender, threshold and grace window marked as recommendations.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-30 (Managed Postgres storage and recovery, read at `767930bf76`, re-verified at `18692bcc19`), item 2, filed by `/pmx them all to w6`.
- **Render** ([postgresql-creating-connecting](https://render.com/docs/postgresql-creating-connecting), read 2026-11-30): "If your database exceeds its storage limit, it becomes unhealthy." "Render automatically suspends the database to prevent data loss or other unexpected behavior." "If you wait too long after resuming, Render will suspend your database again." Resume is the Info page's Resume Database.
- **bex today:** no code in `lego/` handles a full Postgres. Disk autoscaling acts only when enabled (`database_autoscale.go:171`), and `dbStatus` (`lego/backend/internal/postgres/service.go:577-597`) has no full-storage case. A full PostgreSQL PANICs on a WAL write and CloudNativePG restarts it, so the database likely cycles between `config_restart` and `available` (unreproduced).
- **Precedent:** the free-expiry sweeper and the billing enforcer suspend with an annotation marker and report the suspender and reason (`service.go:646-665`).
- **Recommendations, not user decisions** (ADR008 Render parity first): suspender `admin`, because Render's pinned `suspenderType` names no storage value and the suspension is Render's, not the owner's or billing's; a 30-minute re-suspend window, because Render says only "if you wait too long"; the threshold t001 picks. The user may replace any of them.
- **Depends on w6/m729:** the threshold is the database's own size only once its filesystem is bounded.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR009's lifecycle states.
- **Expected outcome:** a full database stops in a named, recoverable state instead of crash-looping, and the owner sees why and what to do.
- **Why now:** once w6/m729 bounds small databases at their size, a Free database fills at 1 GB, so this state becomes reachable on every Free database.
- **Render parity:** included — `status`, `suspended` and `suspenders` on REST, GraphQL and MCP, and the dashboard's Info page.

## Parked 2026-11-30 (`/loopx w6`)

- **Shipped in `f825315d57` (t001–t004).** The operator samples every running database that has served and suspends one whose fullest volume has had less than 32 MiB available, on a filesystem at 90% or more of its size, for 5 minutes, unless disk autoscaling grows it. REST, GraphQL and MCP read `suspenders: ["admin"]` and `POSTGRES_STORAGE_FULL`; the dashboard's Info page explains it with Resume Database and the Storage link. A resume, or a storage increase, starts a 30-minute window after which a database still full is suspended again. [ADR009 § A full database is suspended](../../../../docs/ADR009-postgresql-management.md#a-full-database-is-suspended-w6m730) and ADR018's row record it. `make test`, `make lint`, the backend suite against real dependencies and the dashboard's lint and tests passed.
- **Suspender (t001):** `admin` kept, with Render's dashboard bundle recorded as evidence that Render's own value is probably another one; see t001's result.
- **Deviations:** the operator records the resume (every resume path starts the window), not `lifecycle.go` (t003); the autoscale wait that leaves a full database to be suspended is the existing 12 hours, not 6 (t002); a database without autoscaling is sampled every 5 minutes until 80% full, so running databases are not all reconciled each minute (t007).
- **Gate:** `pin must carry 6e493fc8aa, f825315d57`. dev-N's `local-path` volumes never fill, and the threshold is the database's own size only on w6/m729's bounded class.
- **Next, once production carries both (no user action):** run t005 as the QA user in a disposable workspace (a 1 GB Postgres with autoscaling off filled to its size; the three API surfaces and the Info page; Resume and the 30-minute re-suspension; Resume, 5 GB, still available), then t006 (Render parity), t007 and t008 for whatever t006 changes (their progress notes list what is done), and t009.
