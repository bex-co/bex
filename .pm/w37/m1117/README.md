# w37 · m1117 — Preserve Go's per-package test cache across `backend-test-deps.sh` restarts and prune stale `ship-gates.sh` suite caches

**Worker:** worker37 **Goal:** keep Go's per-package test cache warm across `scripts/ship-gates.sh` rebases when incoming `origin/main` commits touch unrelated backend packages, breaking the 11–19 minute backend push-race livelock without relaxing test isolation or missing authz/image-pin changes. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                                                    | est | depends_on     |
| ---- | ---------------------------------------------------------------------------------------------------------------------------------------- | --- | -------------- |
| t001 | [Deterministic per-worktree localhost ports and `BEX_TEST_DEPS_FP` in `scripts/backend-test-deps.sh` and `internal/testenv`](t001.md)    | 45m | —              |
| t002 | [Prune expired `suite_cache_dir` entries in `scripts/ship-gates.sh` and verify cached DB-package reuse across a rebase](t002.md)         | 30m | w37/m1117/t001 |
| t003 | [Simplify](t003.md)                                                                                                                      | 15m | w37/m1117/t002 |
| t004 | [Test coverage](t004.md)                                                                                                                 | 30m | w37/m1117/t002 |
| t005 | [Closeout](t005.md)                                                                                                                      | 10m | w37/m1117/t003, w37/m1117/t004 |

## Definition of done

- `scripts/backend-test-deps.sh up` still starts fresh ephemeral Postgres, OpenFGA, OpenBao, and Loki containers on every invocation, binds deterministic per-worktree localhost ports (derived from `$key` with fallback if occupied), and exports a deterministic `BEX_TEST_DEPS_FP` covering `deploy/gitops/authz/model.json` and the four container image digests.
- `lego/backend/internal/testenv` (or the real-dep helper every integration test calls) reads `BEX_TEST_DEPS_FP` so changing `deploy/gitops/authz/model.json` or any pinned dependency digest invalidates Go's test cache automatically.
- Two back-to-back `backend-test-deps.sh up` + `go test -p 1` runs where only one unrelated backend package changes between runs hit `(cached)` for unchanged real-DB packages (proven in a test or reproducible check) and miss cache when `BEX_TEST_DEPS_FP` changes.
- `scripts/ship-gates.sh`'s `suite_cache_write` prunes expired cache files older than `suite_cache_ttl` from `suite_cache_dir`, covered by `scripts/ship-gates.test.sh`.
- `scripts/ship-gates.test.sh`, `go test ./...` in `lego/backend`, and `bash scripts/ship-gates.sh origin/main` pass.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w37` (2026-12-14, item 3), verified at `c45aa1ddc1c6`: `scripts/backend-test-deps.sh:125-130,182-186` and `scripts/ship-gates.sh:493-500,564-570,653-666`.
- **Goal linkage:** Delivery velocity and reliability of the repository's pre-push verification gates (`w5/m112`); directly unblocks parallel `/loopx` throughput across all workstreams.
- **Expected outcome:** Rebased backend pushes whose remote `origin/main` commits touched unrelated packages finish `ship-gates.sh` in seconds to ~1–2 minutes instead of 11–19 minutes, eliminating the `fetch first` livelock that parked `w37/021` (22 green runs), `w3-routine/232` (23 runs), `w9/151` (42 runs), `w34-routine/105`, `w4/820`, and `w22/073`–`076`.
- **Why now:** Parallel loops push to `origin/main` faster than a cold 15-minute backend gate completes; shipping this first speeds up every remaining backend item in `w37` and across the repo.
- **Render parity:** Omitted — changes only local developer/CI test-dependency and pre-push gate scripts (`scripts/backend-test-deps.sh`, `scripts/ship-gates.sh`, `lego/backend/internal/testenv`), with no customer-facing REST, GraphQL, MCP, or dashboard surface.
