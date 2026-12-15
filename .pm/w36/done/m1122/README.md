# w36 · m1122 — Use non-blocking shared advisory locks for env-group reads and service links

**Worker:** worker36 **Goal:** stop concurrent `envgroups` value reads and service links (`LinkService`, `LinkEnvGroup`, `WithInitialEnvGroups`, `GetEnvGroupVar`, `GetEnvGroupFile`, `GET /v1/env-groups/{id}`, `GroupWritesOwed`) from colliding on Postgres's exclusive advisory lock and returning spurious `409 ENV_GROUP_REVISION_CONFLICT` (or silently degrading REST write read-backs to masked responses), while preserving every content-mutation, crash-recovery, and torn-read invariant. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                               | est | depends_on                     |
| ---- | ----------------------------------------------------------------------------------------------------------------------------------- | --- | ------------------------------ |
| t001 | [Add shared non-blocking `WithEnvGroupContentReadLock` to `PGStore`, `GroupStore`, fake, and conformance stub with real-PG tests](done/t001.md) — **DONE** | 45m | —                              |
| t002 | [Add `withGroupContentRead` with safe exclusive-recovery fallback, switch the 6 read/link call sites, add tests, and update ADR013](done/t002.md) — **DONE** | 45m | w36/m1122/t001                 |
| t003 | [Simplify](done/t003.md) — **DONE**                                                                                                 | 15m | w36/m1122/t002                 |
| t004 | [Test coverage](done/t004.md) — **DONE**                                                                                            | 20m | w36/m1122/t002                 |
| t005 | [Closeout](done/t005.md) — **DONE**                                                                                                 | 10m | w36/m1122/t003, w36/m1122/t004 |

## Definition of done

- `PGStore.WithEnvGroupContentReadLock` (`pg_try_advisory_lock_shared` / `pg_advisory_unlock_shared`) and its `GroupStore` / `envgroupstest.Groups` / conformance-stub implementations allow concurrent shared readers on the same group, immediately return `store.ErrEnvGroupChanged` against an exclusive lock in either direction, support safe re-entrancy (`Shared`-in-`Exclusive` and `Shared`-in-`Shared` succeed; `Exclusive`-in-`Shared` fails closed), and preserve fail-closed connection cleanup on acquire/unlock error.
- `envgroups.Service.withGroupContentRead` holds the shared lock for healthy idle groups (`content_state = 'idle'`, `op_id IS NULL`), fast-fails active-lease `EnvGroupBusy` and unrecoverable `Op == nil` rows without upgrading, and fully releases the shared lock before delegating to exclusive `withGroupContent` when expired-lease recovery or idle op-map cleanup is needed.
- All 6 read/link call sites (`service.go` `envGroupVar`, `GetEnvGroupFile`, `linkFetched`, `GroupWritesOwed`; `initial_links.go` `validateInitialGroup`; `render.go` `revealGroups`) use `withGroupContentRead`, while all 6 mutating/deleting/cloning paths (`commitEnvironment`, `SetEnvGroupVars`, `ApplyEnvGroup`, `CloneEnvGroup`, `DeleteEnvGroup`, `WorkspacePurger`) stay on exclusive `withGroupContent` / `WithEnvGroupContentLock`.
- Deterministic barrier-synchronized real-Postgres (`internal/store`) and service (`internal/envgroups`) tests prove concurrent links and value reads succeed without `409 ENV_GROUP_REVISION_CONFLICT`, concurrent writer-vs-reader still fails with `ENV_GROUP_REVISION_CONFLICT`, recovery/cleanup still runs cleanly, and all existing `envgroups` invariant suites pass under `-race`.
- `docs/ADR013-secrets.md` documents the shared/exclusive session advisory-lock model.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w36` (2026-12-14, item 1), independently verified at `origin/main` `c6e56ff350` (`lego/backend/internal/store/envgroups_lock.go:57-101`, `lego/backend/internal/envgroups/recovery.go:183-213`, `service.go:1362,1545,1633,2347`, `initial_links.go:224`, `render.go:181`).
- **Goal linkage:** Production correctness and API reliability for environment groups (`docs/ADR013-secrets.md`, `w8-routine/m114`).
- **Expected outcome:** Concurrent service links (e.g., parallel API/Terraform/Blueprint calls linking services to a shared env group) and concurrent value reads (`GET /v1/env-groups/{id}`, `GetEnvGroupVar`, `GetEnvGroupFile`, REST write read-backs) succeed reliably instead of colliding with spurious `409 ENV_GROUP_REVISION_CONFLICT` or silently degrading to masked REST responses, and `TestConcurrentLinksPreserveBothMemberships` stops flaking under CPU load.
- **Why now:** In production `PGStore`, `revealGroups` holds the exclusive lock across two OpenBao HTTP round-trips (~10–100 ms) immediately after `LinkService` on REST, making concurrent links and reads routinely fail in real traffic; the fix is bounded and eliminates a real customer-visible concurrency bug.
- **Render parity:** Omitted — fixes internal spurious `409` lock collisions under concurrent read/link traffic with no API schema, status-code contract, or dashboard UI change (and restores Render's value-bearing REST read-back under concurrent links).
