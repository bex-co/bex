# w22 · m1221 — A push lints and dead-code checks only the Go modules it changes, and heavy analyzers on one machine run one at a time

**Worker:** worker22 **Goal:** an agent's push checks Go lint and dead code for what it changed, and parallel agents on one machine can no longer stack whole-program analyses until it runs out of memory. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `hack/deadcode.sh` analyses only the modules it is given — **DONE** | 30m | — |
| [t002](done/t002.md) | `scripts/go_lint_gate.py` selects the Go modules and packages a push reaches — **DONE** | 60m | — |
| [t003](done/t003.md) | The ship gate runs golangci-lint on the changed packages and deadcode on the touched modules — **DONE** | 60m | t001, t002 |
| [t004](done/t004.md) | Heavy analyzers on one machine run one at a time — **DONE** | 45m | — |
| [t005](done/t005.md) | Workers run the ship gate, not whole-module suites — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~4h30m**.

## Definition of done

1. A push that changes only `lego/cli` Go code runs deadcode for `cli` alone and golangci-lint on the changed `cli` packages alone. A push that changes `lego/types` runs deadcode for `backend` and `operator`. A push with no Go, `go.mod`, `go.sum`, `go.work` or golangci config change runs neither. A test covers each case.
2. A dead function that a push leaves in a touched module stops the gate, including one in a file the push did not change: the push removed its last caller. A new golangci-lint finding in a changed package stops the gate too.
3. Two deadcode or golangci-lint runs started at once on one machine run one after the other, and the waiting one says what it waits for. A test shows this.
4. `.claude/skills/loopx/worker.md` no longer asks a worker to run `make lint`, `make test` or `go test ./...` by hand for every change, and review subagents (such as `/simplify`'s) run no build, lint or test. `.github/workflows/go-lint.yml` still runs the full `make lint` on every push, unchanged.
5. The ship gate's wall time and peak memory for a cli-only push and a backend-only push are measured before and after, and recorded here.

## Measured (2026-12-23)

The gate before (`27eb8cd6c9`) and after (this milestone), on one-line probe commits pushed against the commit beneath them, each with a fresh suite cache and the same warm Go caches. Peak memory sums the RSS of the gate's process tree, sampled every 0.5 s; the Colima VM the backend suite's services ran in is not counted.

| Push | Before: wall, peak | After: wall, peak | What gate 26 added |
| --- | --- | --- | --- |
| cli only: a comment in `lego/cli/internal/pgtrust` (its tests and the cli root's rerun) | 101 s, 0.91 GiB | 103 s, 3.37 GiB | golangci-lint on `./internal/pgtrust`, deadcode for cli (2.5 GiB), beside the CLI suite |
| cli only, every test cached | 14 s, 0.60 GiB | 15 s, 2.56 GiB | the same |
| backend only: a comment in `lego/backend/internal/pricing`'s tests (core, pricing, and audit against Postgres) | 34 s, 1.67 GiB | 72 s, 6.45 GiB | golangci-lint on `./internal/pricing`, deadcode for backend (5.66 GiB, most of the 38 s) |
| `make lint`, which every worker ran by hand beside the gate (this run rebuilt its custom golangci-lint first) | 170 s, 6.54 GiB | not asked for | |

So a cli push costs a worker about 100 s and 3.4 GiB where the gate plus `make lint` cost about 270 s and 6.5 GiB, and a backend push about 70 s and 6.5 GiB where they cost about 200 s and 6.5 GiB. The first cli gate of the day, with the backend `api` tests uncached, took 186 s and 5.64 GiB before. Peak memory per analysis does not shrink: what changed is that a push analyses one module, not all four, and that a machine runs one such analysis at a time, so four agents no longer add four peaks together.

## Source + Goal linkage

- **Source:** the user's request in the `/loopx w22` session on 2026-12-23 (do this change first, land it, then resume w22/m1219). It followed a night when this machine ran out of memory: four concurrent `deadcode -test` runs (about 17 GB) plus the Colima VM (17 GB) filled 32 GB, which killed w22/m1219's worker mid-run.
- **Goal linkage:** agents ship reliably and cheaply from one shared machine ([AGENTS.md](../../../../AGENTS.md): conventions are carried by checks).
- **Expected outcome:** a push spends lint and dead-code time only on what it changed, and no number of agents can stack whole-program analyses on one machine.
- **Why now:** it crashed the machine. w22/m1219 adds another whole-program analysis (a production function only tests call), which must use the same module selection and lock.
- **What was measured:**
  - `lego/operator/hack/deadcode.sh` runs backend, operator and cli in sequence, peaking near 4 GB with `GOMEMLIMIT=3GiB`.
  - The ship gate runs no golangci-lint or deadcode today: only gofmt on changed files (`scripts/ship-gates.sh`, after line 840) and the tests a push reaches.
  - Every worker runs the full `make lint` because `worker.md` says to for any Go change.
  - golangci-lint v2.15.0 (the Makefile's pin) has `--new-from-merge-base`.
- **Limits:** deadcode is whole-program by nature, so it cannot analyse only the diff. Selecting by module is the narrowest correct scope: a push can make a function in an unchanged file of its module dead. CI stays the full backstop.
- **Render parity:** omitted. This is internal tooling with no REST, GraphQL, MCP or dashboard surface.
