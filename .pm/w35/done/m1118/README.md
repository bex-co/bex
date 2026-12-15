# w35 · m1118 — Speed up backend `ship-gates.sh` via parallel non-dep packages and rebase-resilient caching

**Worker:** worker35 **Goal:** Cut the 15–25 minute serial backend `ship-gates.sh` push-race bottleneck by running the ~64 non-dependency backend packages in parallel and preserving per-package / disjoint-package test verdicts across clean rebases without weakening real-DB test isolation. **Status:** done

## Tasks (in order)

| id   | title                                                                                          | est | depends_on                     |
| ---- | ---------------------------------------------------------------------------------------------- | --- | ------------------------------ |
| [t001](done/t001.md) | Split backend `ship-gates.sh` into parallel non-dep packages and serial `-p 1` dep packages — **DONE** | 45m | —                              |
| [t002](done/t002.md) | Preserve per-package `GOCACHE` / disjoint-package reuse across clean rebases on `origin/main` — **DONE** | 60m | w35/m1118/t001                 |
| [t003](done/t003.md) | Simplify — **DONE** | 20m | w35/m1118/t002                 |
| [t004](done/t004.md) | Test coverage — **DONE** | 30m | w35/m1118/t002                 |
| [t005](done/t005.md) | Closeout — **DONE** | 15m | w35/m1118/t003, w35/m1118/t004 |

## Definition of done

- `scripts/ship-gates.sh` dynamically classifies `lego/backend/...` packages that touch `BEX_TEST_*` (real Postgres/OpenFGA/OpenBao/Loki) vs pure unit packages, runs non-dep packages in parallel (without `-p 1`) and only dep-touching packages with `-p 1` against fresh real dependencies (`BEX_TEST_REQUIRE_DEPS=1`), with zero skipped tests compared to `go test -p 1 ./...`.
- After a clean rebase onto `origin/main` that only changed unrelated backend packages (disjoint from the commit's touched packages and their transitive dependents, or with stable per-checkout dep addresses so Go's per-package `GOCACHE` hits on untouched packages), `scripts/ship-gates.sh` avoids re-executing the full 15–25m backend suite while guaranteeing every changed package and transitive dependent runs fresh against a clean DB.
- `bash scripts/ship-gates.test.sh` passes with coverage for the split and rebase cache behavior, and a real local run of `bash scripts/ship-gates.sh origin/main` on a backend change proves measured wall-time reduction.

## Source + Goal linkage

- **Source:** `/recap-fix-by-the-way` (item #5) from the 2026-12-14 `/loopx w35` drain, where backend-touching items hit 100+ push rejects (`m936`: 22, `m932`: 18 — forcing `m932` to bypass the final full gate after 11 consecutive 15–20m runs — `m825`: 13, `m934`: 12, `m1080`: 10, `m826`: 9, `m1081`: 8, `m1087`: 8).
- **Goal linkage:** Reliable, fast pre-push verification and autonomous `/loopx` delivery throughput (`AGENTS.md`, `scripts/ship-gates.sh`).
- **Expected outcome:** Backend `/land` cycles complete in minutes instead of 15–25m loops, drastically reducing push races across concurrent workstreams while keeping full real-DB safety.
- **Why now:** Parallel `/loopx` loops push to `origin/main` every few minutes; a 15–25m serial backend gate that invalidates on any unrelated `lego/backend/**` commit loses almost every race.
- **Render parity task:** Omitted — pure local pre-push gate / CI tooling with no customer-facing REST, GraphQL, MCP, or dashboard UI surface.

## Verification on 2026-12-14

The serial baseline took 14m41s. The full `bash scripts/ship-gates.sh --detach origin/main` run took 11m23s, a 22.5% reduction in this comparison. Both used separate Go caches primed with `GOWORK=off go build ./...` in the backend, disabled test-result caching with `-count=1`, and started fresh pinned services. Docker used temporary memory-backed storage for Postgres and Loki because the shared disk was nearly full. The Postgres volume passed the space check. These are single local timings.

The result lists matched for all 122 backend packages and 17 types packages, including the same packages with no test files. The split ran 83 backend packages in parallel and 39 serially. The first detached trial exposed an inherited SIGHUP trap in the sandbox tests. The corrected launcher passed both the hangup regression and the full suite.

Rebasing onto `28c5cfd4b1` changed ten Go files in `internal/apps`. The gate reused 89 backend packages and ran 14 in parallel and 19 serially on fresh services in 8m04s. The new verdict kept the original full pass timestamp. The selector follows production and test imports and accounts for tests that inspect sibling source files.

`bash scripts/ship-gates.test.sh` exercises failed phases, same-HEAD and no-cache runs, shared inputs, expiry, and rebases of independent unit and database packages. `python3 -B scripts/ci_test_inputs.py` and `bash scripts/skill-layout-validate.sh` passed.
