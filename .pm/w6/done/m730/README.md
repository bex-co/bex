# w6 · m730 — A Postgres that fills its storage is suspended, and suspended again if resumed without more storage, as on Render

**Worker:** worker6 **Goal:** a database whose storage is full is suspended by bex and reads why on every surface; it can be resumed, is suspended again if its storage is not increased in time, and stays healthy once storage is added, as Render does. **Status:** done (t001–t004 in `f825315d57`, t006–t008 in `fa32054583`; t005 verified on production pins `fe6c44514c5c` and `78f2b678a0b3`, 2026-12-01)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's rule, the recommended suspender, threshold and grace window](done/t001.md) — **DONE** | 30m | — |
| t002 | [The operator suspends a Postgres whose storage is full](done/t002.md) — **DONE** | 1h30m | t001, w6/m729/t003 |
| t003 | [Resume, re-suspend after the grace window, clear on more storage](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [REST, GraphQL, MCP and the dashboard read the suspension](done/t004.md) — **DONE** | 1h30m | t003 |
| t005 | [Production check in a disposable QA workspace](done/t005.md) — **DONE** | 45m | t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

## Definition of done

- On production, in a disposable QA workspace, a 1 GB Postgres with disk autoscaling off, filled to its size:
  - reads `status: suspended`, `suspended: suspended`, t001's suspender and a full-storage reason on REST `GET /v1/postgres/{id}`, GraphQL `database` and MCP `get_postgres`;
  - shows Render's explanation on the dashboard's Info page, with Resume Database and a link to increase storage;
  - after Resume, reads `suspended: not_suspended`. One whose PostgreSQL could not start full stays down until its storage grows, as Render's steps have the owner add storage before it "should become healthy". Meanwhile it reads `status: unavailable` with `statusReasonCode: POSTGRES_STORAGE_FULL_UNAVAILABLE`, and the Info page tells its owner to increase its storage. Without a storage increase it is suspended again after the grace window;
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

## Unblocked 2026-12-01 (`/loopx w6`, verified evidence)

- **Affected:** w6/m730 t005–t009. **Source:** verified evidence, no user decision.
- Production's pin `fe6c44514c5c` (`b09178fd07`, `chore(deploy): pin platform images to fe6c44514c5c`) carries both gate commits: `git merge-base --is-ancestor 6e493fc8aa fe6c44514c5c` and `git merge-base --is-ancestor f825315d57 fe6c44514c5c` succeed. It also carries w6/m735 (`1ad83c1241`, 64/48 MB WAL at 1 GB) and w6/199 (`41926a6524`, `growVolumes`), but not w6/200 (`a50c119bf4`) or w6/202 (`1079bbb31c`), so production's autoscaler still waits 12 hours.
- **Next:** t005 as the QA user in the first-party `bex-canary` workspace (the QA user cannot create a workspace without a payment method), on a 1 GB database (disposable) with autoscaling off: fill it, wait for the 5-minute suspension, read REST, GraphQL, MCP and the Info page, Resume, wait out the 30-minute window, Resume again, increase to 5 GB, and record whether a full 1 GB database stays up or crashes (w6/m735 and w6/199 found both). Then t006–t009.

## Production check 2026-12-01 (t005, `/loopx w6`)

- **Held on production pin `fe6c44514c5c`:** the 5-minute suspension, the three API surfaces, the Info page, the second suspension 30 minutes after a Resume, and Resume plus 5 GB coming back `available` with its data. A database with autoscaling on grew instead of being suspended. Evidence and timestamps are in [t005](t005.md#result-2026-12-01-pin-fe6c44514c5c).
- **DoD amended (verified evidence, not a user decision).** The third bullet read "after Resume, reads `available`". The fixture's PostgreSQL crashed full, and CloudNativePG would not start it again without a free 16 MiB WAL segment, so it stayed down through the whole window. Render's page (re-read 2026-12-01) does not promise more. The owner clicks Resume Database, waits "a minute or two for the database to finish resuming", adds storage, and only then the database "should become healthy within a few minutes". The bullet now reads that sequence. A database that resumes healthy while still full stays the optional variant in [FUTURE-MAYBE](../../../FUTURE-MAYBE.md) (w6/201). Its trigger was worded "leaves down where Render's resumes", and Render's page does not say its own database runs before storage is added.
- **Drift fixed (t006):** in that window, bex read `config_restart` with no reason, and the Info page read "Restarting". It now reads `unavailable` with `POSTGRES_STORAGE_FULL_UNAVAILABLE` and shows a notice to increase storage.

## Parked again 2026-12-01 (`/loopx w6`)

- **Shipped `fa32054583`:** t006's fix (a running database that is down while full reads `unavailable` with `POSTGRES_STORAGE_FULL_UNAVAILABLE`, and the Info page says to increase storage) and t007 and t008 for it.
- **Gate:** `pin must carry fa32054583`. Production's pin `fe6c44514c5c` read `config_restart` with no reason in that state.
- **Next, once production carries it (no user action):** as the QA user in `bex-canary`, fill a 1 GB Postgres (disposable) with autoscaling off until PostgreSQL will not start (Cluster phase `Not enough disk space`). If it stays up full, write more rows, as w6/199 did. Wait for the 5-minute suspension, then Resume. REST `GET /v1/postgres/{id}`, GraphQL `database` and MCP `get_postgres` should read `status: unavailable`, `suspended: not_suspended`, `statusReasonCode: POSTGRES_STORAGE_FULL_UNAVAILABLE` and its `statusReason`. The Info page should read "Database unavailable: storage full" with its Storage link, and the Details card should name the reason beside Unavailable. Then increase it to 5 GB, see it read `available`, delete it, record it in t005, and run t009.

## Unblocked again 2026-12-01 (`/loopx w6`, verified evidence)

- **Affected:** w6/m730 t005 (the down state's new reading) and t009. **Source:** verified evidence, no user decision.
- Production's pin `78f2b678a0b3` (`af993e3081`, `chore(deploy): pin platform images to 78f2b678a0b3`) carries the gate commit: `git merge-base --is-ancestor fa32054583 78f2b678a0b3` succeeds. Production's `bex-controller-manager`, `bex-api` and the dashboard run that pin's digests (`bex-operator@sha256:44488008e57d…`, `bex-dashboard@sha256:6cbcbc00e283…`). The pin also carries w6/200 (`a50c119bf4`, 128/80 MB WAL at 1 GB), w6/202 (`1079bbb31c`, the 6-hour autoscale wait) and w6/204 (`ea43974280`, an online grow after an unmounted resize; production CSI `05028929e208`).
- **Next:** t005's down-state read as the QA user in `bex-canary`, a 1 GB database (disposable) with autoscaling off: fill it until PostgreSQL will not start, wait for the suspension, Resume, read `unavailable` with `POSTGRES_STORAGE_FULL_UNAVAILABLE` on REST, GraphQL and MCP and the Info page's notice, increase to 5 GB and see `available`; then t009.

## Closed 2026-12-01 (`/loopx w6`)

- **t005's down state held on production pin `78f2b678a0b3`.** A full 1 GB database (disposable) that PostgreSQL would not start was suspended after 5 minutes. After Resume Database, REST, GraphQL and MCP read `status: unavailable`, `suspended: not_suspended` and `POSTGRES_STORAGE_FULL_UNAVAILABLE` with its `statusReason`. The Info page read "Database unavailable: storage full" with the Storage link, and the Details card named the reason beside Unavailable. An increase to 5 GB from that link brought it back `available` with all its rows. Evidence and timestamps are in [t005](done/t005.md#result-2026-12-01-pin-78f2b678a0b3-the-down-state).
- **Every definition-of-done bullet holds:** the suspension, the three API surfaces and the Info page, the second suspension after the window (pin `fe6c44514c5c`), the down state after Resume (`78f2b678a0b3`), Resume plus 5 GB staying `available` (both pins), autoscaling growing instead of suspending (`fe6c44514c5c`), and ADR009 and ADR018's records.
