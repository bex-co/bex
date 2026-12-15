# w36 · m1123 — Prevent `bex-test-*` container/volume leaks and add safe local cache GC to protect PGDATA disk space

**Worker:** worker36 **Goal:** stop failed, interrupted, and lock-contention `ship-gates.sh` runs from leaking `bex-test-*` Docker containers and anonymous volumes, self-heal dead stacks before `check_postgres_disk` fails, and provide a safe dry-run-default `scripts/local-cache-gc.sh` helper so unbounded Go/Docker/ship-gates caches never starve `/` below `backend-test-deps.sh`'s 6 GiB PGDATA guard. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                           | est | depends_on                     |
| ---- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ------------------------------ |
| t001 | [Label `bex-test-*` containers, tear down on failure/signal/throwaway, add safe dead-stack `gc`, and self-heal `check_postgres_disk`](done/t001.md) — **DONE**  | 45m | —                              |
| t002 | [Add safe dry-run-default `scripts/local-cache-gc.sh` for dead `bex-test-*` stacks, stale custom `bex-ship-gates` dirs, `GOCACHE`, and Docker](done/t002.md) — **DONE** | 45m | w36/m1123/t001                 |
| t003 | [Simplify](done/t003.md) — **DONE**                                                                                                                             | 15m | w36/m1123/t002                 |
| t004 | [Test coverage](done/t004.md) — **DONE**                                                                                                                        | 30m | w36/m1123/t002                 |
| t005 | [Closeout](done/t005.md) — **DONE**                                                                                                                             | 10m | w36/m1123/t003, w36/m1123/t004 |

## Definition of done

- `scripts/backend-test-deps.sh` labels every container it starts with `bex.test-deps=1`, `bex.test-root=$root`, and `bex.test-owner-pid=$$`, and provides a `gc` subcommand that removes (`docker rm -f -v`) ONLY `bex.test-deps=1` containers that are `exited`, whose `bex.test-root` directory no longer exists, or whose `<root>.lock/pid` is dead and container age exceeds 24 h — never touching any live sibling checkout's active `bex-test-*` containers or CAPD cluster containers.
- `scripts/ship-gates.sh` tears down `backend-test-deps.sh` on failure, signal, and lock-contention `throwaway` worktrees (unconditionally for throwaway worktrees before `$throwaway` is removed; for reusable worktrees unless `BEX_TEST_KEEP_DEPS_ON_FAIL=1` is explicitly set).
- `scripts/backend-test-deps.sh`'s `check_postgres_disk` keeps the 6,144 MiB guard intact, automatically runs `gc` and re-probes once when space is below 6,144 MiB, and if still below threshold exits non-zero with actionable remediation pointing to `scripts/local-cache-gc.sh` and `GOCACHE`/Docker sizes.
- `scripts/local-cache-gc.sh` defaults to dry-run (`--apply` to execute), cleans dead `bex-test-*` stacks (`backend-test-deps.sh gc`), removes stale custom `BEX_SHIP_GATES_TREE` worktrees (dead lock PID and mtime > 48 h, preserving default per-clone `<8hex>` warm worktrees), safely prunes aged `GOCACHE` files (never running blind `go clean -cache` while any live `ship-gates` lock PID or `go` process is active), and supports opt-in `--docker-prune` (`until=48h`/`72h`, never touching running or CAPD containers/volumes).
- Automated tests in `scripts/ship-gates.test.sh` (and a dedicated test for `scripts/local-cache-gc.sh`) verify failure/throwaway cleanup, safe `gc` isolation, dry-run defaults, and live-lock refusal.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w36` (2026-12-14, item 5), independently verified at `origin/main` `c6e56ff350` (`scripts/ship-gates.sh:405-408,429-430,663-664`, `scripts/backend-test-deps.sh:74,96-111`; note `suite_cache_dir` pruning is excluded because `w37/m1120/t002` already owns it).
- **Goal linkage:** Pre-push gate reliability on multi-clone developer hosts (`w5/m112`, `AGENTS.md`).
- **Expected outcome:** Failed or interrupted `ship-gates.sh` runs no longer orphan `bex-test-*` containers and anonymous Postgres volumes, low-disk preflights self-heal dead stacks and show exact reclaim targets, and developers/loops have a safe, lock-aware cache GC command to keep `/` well above 6 GiB without breaking sibling builds.
- **Why now:** During `w36/008`, unbounded `~/.cache/go-build` (~1 TB), Docker cache (~353 GB reclaimable), abandoned `bex-ship-gates` worktrees (~17 GB), and leaked `bex-test-*` stacks drove `/` to 1.9–5.6 GiB free, breaking `check_postgres_disk` and forcing skipped post-rebase gates.
- **Render parity:** Omitted — pure local pre-push test-dependency and cache-hygiene tooling (`scripts/backend-test-deps.sh`, `scripts/ship-gates.sh`, `scripts/local-cache-gc.sh`), with no customer-facing REST, GraphQL, MCP, or dashboard surface.
