# w35 · m1118 — Speed up backend `ship-gates.sh` via parallel non-dep packages and rebase-resilient caching

**Worker:** worker35 **Goal:** Cut the 15–25 minute serial backend `ship-gates.sh` push-race bottleneck by running the ~64 non-dependency backend packages in parallel and preserving per-package / disjoint-package test verdicts across clean rebases without weakening real-DB test isolation. **Status:** todo

## Tasks (in order)

| id   | title                                                                                          | est | depends_on                     |
| ---- | ---------------------------------------------------------------------------------------------- | --- | ------------------------------ |
| t001 | Split backend `ship-gates.sh` into parallel non-dep packages and serial `-p 1` dep packages    | 45m | —                              |
| t002 | Preserve per-package `GOCACHE` / disjoint-package reuse across clean rebases on `origin/main`  | 60m | w35/m1118/t001                 |
| t003 | Simplify                                                                                       | 20m | w35/m1118/t002                 |
| t004 | Test coverage                                                                                  | 30m | w35/m1118/t002                 |
| t005 | Closeout                                                                                       | 15m | w35/m1118/t003, w35/m1118/t004 |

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
