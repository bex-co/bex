# w6 · m731 — A recovering Postgres reads `recovery_in_progress`, and a failed recovery reads `recovery_failed`

**Worker:** worker6 **Goal:** a point-in-time recovery's new database reads Render's statuses — `recovery_in_progress` while it restores, then `creating`, then `available` — and a restore that fails reads `recovery_failed` with a reason instead of `creating` forever, on REST, GraphQL, MCP and the dashboard. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The operator tells a restore from a first create, and a failed restore from a slow one](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [`dbStatus` reads `recovery_in_progress`, `creating`, `available` or `recovery_failed`](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [The dashboard shows both statuses](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [Live check: a PITR walks the three statuses, and a failing restore reads `recovery_failed`](done/t004.md) — **DONE** | 45m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- A point-in-time recovery (REST `POST /v1/postgres/{id}/recovery`, GraphQL `recoverDatabase`, MCP `recover_postgres`) reads `recovery_in_progress` while it restores, then `creating`, then `available`, on REST, GraphQL, MCP and the dashboard (dev-6 if its stack has a backup store, else production in a disposable QA workspace).
- A recovery whose restore fails reads `recovery_failed` with a reason within t001's bound, and can be deleted; it never stays `creating`.
- Status filters accept both values; ADR009 and ADR018 record the behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-30 (Managed Postgres storage and recovery, read at `767930bf76`, re-verified at `18692bcc19`), item 3, filed by `/pmx them all to w6`.
- **Render** ([postgresql-backups](https://render.com/docs/postgresql-backups), read 2026-11-30): "the recovery instance's status will advance from Recovery In Progress to Creating and then to Available when it's ready to accept connections." The page says nothing of a failed recovery; Render's pinned `databaseStatus` enum carries `recovery_failed`.
- **bex today:** a recovery reads `creating` from start to finish (`core.DatastoreNotReadyStatus`); the only recovery failure the operator names is "no backup store", which reads `unavailable` (`database_controller.go:1209`); a restore that fails inside CloudNativePG is not detected, so the database reads `creating` forever. Neither value appears in `lego/` or `dashboard/src` outside the pinned OpenAPI copy.
- **Related:** [w34-routine/313](../../../w34-routine/313.md) refuses a mismatched major version at request time; this milestone covers every failure a request cannot foresee.
- **Recommendation, not a user decision:** the bounded wait before `recovery_failed` (t001), since Render does not say when it gives up.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR009's backup and recovery section.
- **Expected outcome:** an owner watching a restore sees it progress, and a broken restore says so instead of spinning.
- **Why now:** w34-routine/313's live repro already produced a recovery stuck in `creating`; any other restore failure does the same today.
- **Render parity:** included — `status` on REST, GraphQL and MCP, and the dashboard's status badges.

## Parked 2026-12-01 (`/loopx w6`)

- **Shipped in `e41a214ab5` (t001–t003).** The operator holds a recovery that has never served at Ready reason `Recovering` until CloudNativePG's `full-recovery` Job succeeds, and fails it (`RecoveryFailed`, kept until deletion) when that Job fails, CloudNativePG calls the cluster unrecoverable, or no restore pod has run for 30 minutes. REST, GraphQL and MCP read `recovery_in_progress`, then `creating` and `available`, and `recovery_failed` with its reason and code; Recover's own response already reads `recovery_in_progress`. The dashboard shows Recovery In Progress and Recovery Failed, and a failed recovery's Info page names the reason and points at Delete Database. [ADR009 § Recovery statuses](../../../../docs/ADR009-postgresql-management.md#recovery-statuses-w6m731) and ADR018's row record it. `make test`, `make lint`, the backend suite against real dependencies and the dashboard's lint and tests passed.
- **Bound (t001):** 30 minutes with no restore pod running, a recommendation; a running restore is never timed out.
- **Deviations:** t001's tests run the full `Reconcile` on the fake client, the package's pattern for readiness, not envtest. There is no Postgres status filter on any surface to extend (t002). t006 and t007 ran with t001–t003; their progress notes list what is done.
- **Gate:** `pin must carry e41a214ab5`. No `dev-N` stack has a Postgres backup store, so a point-in-time recovery runs only on production.
- **Next, once production carries it (no user action):** run t004 as the QA user in a disposable workspace (a PITR of a backed-up Postgres walking `recovery_in_progress`, `creating` and `available` on REST, GraphQL, MCP and the dashboard; a recovery made to fail, w34-routine/313's version mismatch while it is still accepted, reading `recovery_failed` with its reason, then deleted), then t005 (Render parity, including the mobile tone it names), t006 and t007 for whatever t005 changes, and t008.

## Unblocked 2026-12-01 (`/loopx w6`)

- **Affected:** t004–t008. **Source:** verified evidence. Production's pin `fe6c44514c5c` (`b09178fd07 chore(deploy): pin platform images to fe6c44514c5c`) carries `e41a214ab5`: `git merge-base --is-ancestor e41a214ab5 fe6c44514c5c` succeeds, so the gate `pin must carry e41a214ab5` holds.
- **Scope change (verified, not a user decision):** the pin also carries w6/m732's `10341bee7d`, so a recovery onto a lower plan than its source is refused `RECOVERY_PLAN_BELOW_SOURCE`; t004 picks the recovery's plan at or above the source's. It runs as the QA user in the first-party `bex-canary` workspace, since the QA user cannot create a workspace without a payment method, and deletes every database it creates there.
- **Next:** t004's live check (a PITR reading `recovery_in_progress`, `creating`, `available` on REST, GraphQL, MCP and the dashboard; a recovery made to fail reading `recovery_failed`, then deleted), then t005–t008. No gate remains.

## Closed 2026-12-01 (`/loopx w6`)

- **Live on production pin `fe6c44514c5c`, `bex-canary` (t004):** a point-in-time recovery read `recovery_in_progress` for 1 min 26 s, `creating` for 53 s, then `available`, on REST, GraphQL, MCP and the dashboard alike; a recovery made to fail (w34-routine/313's version mismatch) read `recovery_in_progress` for 15 min 47 s, then `recovery_failed` with its reason, and was deleted from the dashboard. Every database the run created was deleted.
- **t005:** the mobile app now shows the two values in the tones of `creating` and `unavailable`; filed [w6/203](../203.md) (a failed recovery's Info page still offers Suspend, Restart, the SQL console and an upgrade).
