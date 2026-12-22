# w37 · m1120 — Preserve Go's per-package test cache across `backend-test-deps.sh` restarts and prune stale `ship-gates.sh` suite caches

**Worker:** worker37 **Goal:** keep Go's per-package test cache warm across `scripts/ship-gates.sh` rebases when incoming `origin/main` commits touch unrelated backend packages, breaking the 11–19 minute backend push-race livelock without relaxing test isolation or missing authz/image-pin changes. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                    | est | depends_on     |
| ---- | ---------------------------------------------------------------------------------------------------------------------------------------- | --- | -------------- |
| t001 | [Deterministic per-worktree localhost ports and `BEX_TEST_DEPS_FP` in `scripts/backend-test-deps.sh` and `internal/testenv`](done/t001.md) — **DONE**    | 45m | —              |
| t002 | [Prune expired `suite_cache_dir` entries in `scripts/ship-gates.sh` and verify cached DB-package reuse across a rebase](done/t002.md) — **DONE**         | 30m | w37/m1120/t001 |
| t003 | [Simplify](done/t003.md) — **DONE**                                                                                                                      | 15m | w37/m1120/t002 |
| t004 | [Test coverage](done/t004.md) — **DONE**                                                                                                                 | 30m | w37/m1120/t002 |
| t005 | [Closeout](done/t005.md) — **DONE**                                                                                                                      | 10m | w37/m1120/t003, w37/m1120/t004 |

## Definition of done

- `scripts/backend-test-deps.sh up` still starts fresh ephemeral Postgres, OpenFGA, OpenBao, and Loki containers on every invocation, binds deterministic per-worktree localhost ports (derived from `$key` with fallback if occupied), and exports a deterministic `BEX_TEST_DEPS_FP` covering `deploy/gitops/authz/model.json` and the four container image digests.
- `lego/backend/internal/testenv` (or the real-dep helper every integration test calls) reads `BEX_TEST_DEPS_FP` so changing `deploy/gitops/authz/model.json` or any pinned dependency digest invalidates Go's test cache automatically.
- Two back-to-back `backend-test-deps.sh up` + `go test -p 1` runs where only one unrelated backend package changes between runs hit `(cached)` for unchanged real-DB packages (proven in a test or reproducible check) and miss cache when `BEX_TEST_DEPS_FP` changes.
- `scripts/ship-gates.sh`'s `suite_cache_write` prunes expired cache files older than `suite_cache_ttl` from `suite_cache_dir`, covered by `scripts/ship-gates.test.sh`.
- `scripts/ship-gates.test.sh`, `go test ./...` in `lego/backend`, and `bash scripts/ship-gates.sh origin/main` pass.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` of `/loopx w37` (2026-12-14, item 3), verified at `c45aa1ddc1c6`: `scripts/backend-test-deps.sh:125-130,182-186` and `scripts/ship-gates.sh:493-500,564-570,653-666`.
- **Goal linkage:** Delivery velocity and reliability of the repository's pre-push verification gates (`w5/m112`); directly unblocks parallel `/loopx` throughput across all workstreams.
- **Expected outcome:** Rebased backend pushes whose remote `origin/main` commits touched unrelated packages finish `ship-gates.sh` in seconds to ~1–2 minutes instead of 11–19 minutes, eliminating the `fetch first` livelock that parked `w37/021` (22 green runs), `w3-routine/232` (23 runs), `w9-routine/151` (42 runs), `w34-routine/105`, `w4/820`, and `w22/073`–`076`.
- **Why now:** Parallel loops push to `origin/main` faster than a cold 15-minute backend gate completes; shipping this first speeds up every remaining backend item in `w37` and across the repo.
- **Render parity:** Omitted — changes only local developer/CI test-dependency and pre-push gate scripts (`scripts/backend-test-deps.sh`, `scripts/ship-gates.sh`, `lego/backend/internal/testenv`), with no customer-facing REST, GraphQL, MCP, or dashboard surface.

## Outcome (2026-12-21)

Closed with the prune shipped and the Go-test-cache half superseded. w35/m1118 (`46f3c17265`, done 2026-12-14) broke the same push-race livelock another way. Every backend `go test` in `scripts/ship-gates.sh` runs with `-count=1`. A rebased push reruns only the backend packages its own change reaches (`scripts/backend_gate.py`), or no suite at all when that change already passed (the `own` verdict). Deterministic ports and `BEX_TEST_DEPS_FP` (DoD items 1 to 3, w37/m1120/t001) would only matter without `-count=1`, so they were not built. A design for them, made by an interrupted earlier run on an older `main`, was never landed. What nothing else covered was the growth of `suite_cache_dir`: 65 to 324 files per clone, back to 2026-12-07, against a 3600-second TTL. w36/m1123 left that to this milestone, and `local-cache-gc.sh` skips `*.suites`. That pruning ships here (w37/m1120/t002, w37/m1120/t004).
