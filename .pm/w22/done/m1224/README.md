# w22 · m1224 — A backend migration is one file: the down migrations are gone

**Worker:** worker22 **Goal:** nobody writes, tests or reviews SQL that production never runs. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Take the rollback half out of the migration tests — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Delete the down files, and refuse a new one — **DONE** | 25m | t001 |
| [t003](done/t003.md) | Update ADR078, `/land` and the comments that describe pairs — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 10m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 15m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

Total: **6 tasks, ~2h35m**.

## Definition of done

1. No `.down.sql` file is tracked, and no test or script reads one or migrates downward.
2. `scripts/migration_order_guard.py` exits 1 and names the file when a push adds a `.down.sql`, and its test proves it.
3. The backend suites and `scripts/test_product_analytics.py` pass. Every assertion about what an up migration does is kept, and t001 lists each test function it deleted whole, with the reason.
4. On a production pin that carries this, both bex-api pods are Ready and `schema_migrations` reads the newest version with `dirty = false`.

## What verification found (2026-12-25, at `baaca8a241`)

- 456 migrations, two files each. The 456 down files hold 2,813 lines, 602 of them added in the last 30 days, when 110 migrations landed.
- `Migrate` (`lego/backend/internal/store/migrate.go`) only calls `m.Up()`. No command, script or workflow in the repository runs a down migration; only tests do.
- By a scan of function bodies, about 56 test functions in 38 `lego/backend` test files use one. A search for `.down.sql` misses `first_service_pg_test.go`, which goes down through the library (`m.Migrate(migration - 1)`), and `scripts/test_product_analytics.py:378` reads two.
- golang-migrate v4.20.1 looks for a version's up file first and its down file second, so a database at any version still finds its place without the down files.
- [ADR078](../../../../docs/ADR078-github-workspace-connections.md) is the one document that counts on a down migration: it refuses while a GitHub installation serves more than one workspace. t003 keeps that check as a query.
- An older bex-api image already cannot start on a database past its newest migration: `Up()` fails on the unknown version and the process exits (`openControlPlaneDB`). Down files do not change that, because nothing runs them. Read in code, not tried live.

## Assumption to confirm

Production moves forward only: a bad migration is repaired by a newer one. That is how it works today, but no document says so, and this removes the only prepared rollback SQL from the tree (git history keeps it). If the user wants the files kept, drop this milestone.

## Not in this milestone

Squashing the old migrations into one baseline file, the other half of the original proposal. It saves no time (an empty database migrates in 1.8 to 4.2 s and tests clone a template, w22/m1209) and nothing sets a deadline: [ADR058](../../../../docs/ADR058-release-engineering.md) starts upgrade obligations when the self-host train launches, "not before". Take it up when that launch is scheduled. The baseline's number must then be a version production passed longer ago than `bex-db`'s 7 days of backups, and `migration_order_guard.py` would refuse the baseline file as it stands.

## Source + Goal linkage

- **Source:** `/pm-brainstorm performance improvement and simplification` 2026-12-25, item 5, checked by an independent agent told to refute it, cut to the half that held up, and filed at the user's request.
- **Goal linkage:** delivery speed: every schema change costs one file and one set of assertions instead of two ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** 456 fewer files, and no rollback SQL or rollback test to write for the next migration.
- **Why now:** about four migrations land a day, each adding a down file and often a test of it, so the cleanup grows daily.
- **Render parity:** omitted; no REST, GraphQL, MCP or dashboard surface changes.

## Unblocked (2026-12-26)

- **Affected:** w22/m1224, every task.
- **Source:** verified evidence. Docker on this checkout's Mac answers again: the user restarted Colima at about 2026-12-26T00:58Z, `docker info` reads server 29.5.2 at 02:12Z, and w22/136 and w22/133 have both passed the full ship gate since, backend suite included.
- **Remaining gates:** none before the ship. Definition of done point 4 still waits for a production pin that carries the commit.
- **Next:** apply the stash `loopx/w22/m1224` on current `main`, delete any `.down.sql` that landed since 2026-12-26T00:45Z, run the backend suite, `scripts/test_product_analytics.py` and t001's backfill mutation check, ship, drop only that stash, then park on the commit's pin form for point 4.

## Shipped (2026-12-26)

- `60f0182180` carries t001 to t005: the down files are gone, the guard refuses a new one, the rewritten tests pass. The ship gate passed on it with the whole backend suite.
- `f9f3d039e1`, shipped beside it, fixes `TestServiceEventsReachTheirReceiverAndHydrate`, which failed on every run on this Mac whether or not this change was in (checked on a clone of `e11ce2ddb7`): it recorded a restart on the host's clock while the endpoint's eligibility begins on Postgres's, and Colima's clock runs 30 to 60 ms ahead of the host's.
- Parked on ``pin must carry `60f0182180` ``: t006 then reads, read-only on production, that both bex-api pods are Ready and `schema_migrations` reads the newest version with `dirty = false`, and closes the milestone.

## Unblocked (2026-12-26, pin carries the commit)

- **Affected:** w22/m1224/t006.
- **Source:** verified evidence. `5d93698979` (2026-12-26T09:26:56Z) pinned production to `6be27bb9d852`, and `git merge-base --is-ancestor 60f0182180 6be27bb9d852` holds. The roll finished: bex-api's ReplicaSet `bex-api-77d946db66` and the controller-manager's `bex-controller-manager-69f57dd494` were created 09:30 to 09:31Z with that pin's image.
- **Remaining gates:** none.
- **Next:** t006's read-only production check, then close.

## Closed (2026-12-26)

Definition of done point 4 holds, read at 2026-12-26T09:44Z (read-only, `BEGIN READ ONLY` on `bex-db`):

- Both bex-api pods (`bex-api-77d946db66-*`) are Ready since 09:31:51Z and 09:32:01Z, 0 restarts, on `bex-operator@sha256:f1843dc40a43…`, the digest `5d93698979` pins.
- `schema_migrations` on `bex-db` holds one row: version 459, `dirty = false`. 459 (`0459_git_webhook_redelivery_rejected`) is the newest migration at the pin and on `origin/main` (`1e0283472c`).
- Points 1 and 2 still hold on `origin/main`: no `.down.sql` is tracked, and `scripts/test_migration_order_guard.py` keeps its refusal case. Point 3 held at the ship (`60f0182180`).
