# w22 · m1221 — A push lints and dead-code checks only the Go modules it changes, and heavy analyzers on one machine run one at a time

**Worker:** worker22 **Goal:** an agent's push checks Go lint and dead code for what it changed, and parallel agents on one machine can no longer stack whole-program analyses until it runs out of memory. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `hack/deadcode.sh` analyses only the modules it is given | 30m | — |
| [t002](t002.md) | `scripts/go_lint_gate.py` selects the Go modules and packages a push reaches | 60m | — |
| [t003](t003.md) | The ship gate runs golangci-lint on the changed packages and deadcode on the touched modules | 60m | t001, t002 |
| [t004](t004.md) | Heavy analyzers on one machine run one at a time | 45m | — |
| [t005](t005.md) | Workers run the ship gate, not whole-module suites | 20m | t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~4h30m**.

## Definition of done

1. A push that changes only `lego/cli` Go code runs deadcode for `cli` alone and golangci-lint on the changed `cli` packages alone. A push that changes `lego/types` runs deadcode for `backend` and `operator`. A push with no Go, `go.mod`, `go.sum`, `go.work` or golangci config change runs neither. A test covers each case.
2. A dead function that a push leaves in a touched module stops the gate, including one in a file the push did not change: the push removed its last caller. A new golangci-lint finding in a changed package stops the gate too.
3. Two deadcode or golangci-lint runs started at once on one machine run one after the other, and the waiting one says what it waits for. A test shows this.
4. `.claude/skills/loopx/worker.md` no longer asks a worker to run `make lint`, `make test` or `go test ./...` by hand for every change, and review subagents (such as `/simplify`'s) run no build, lint or test. `.github/workflows/go-lint.yml` still runs the full `make lint` on every push, unchanged.
5. The ship gate's wall time and peak memory for a cli-only push and a backend-only push are measured before and after, and recorded here.

## Source + Goal linkage

- **Source:** the user's request in the `/loopx w22` session on 2026-12-23 (do this change first, land it, then resume w22/m1219). It followed a night when this machine ran out of memory: four concurrent `deadcode -test` runs (about 17 GB) plus the Colima VM (17 GB) filled 32 GB, which killed w22/m1219's worker mid-run.
- **Goal linkage:** agents ship reliably and cheaply from one shared machine ([AGENTS.md](../../../AGENTS.md): conventions are carried by checks).
- **Expected outcome:** a push spends lint and dead-code time only on what it changed, and no number of agents can stack whole-program analyses on one machine.
- **Why now:** it crashed the machine. w22/m1219 adds another whole-program analysis (a production function only tests call), which must use the same module selection and lock.
- **What was measured:**
  - `lego/operator/hack/deadcode.sh` runs backend, operator and cli in sequence, peaking near 4 GB with `GOMEMLIMIT=3GiB`.
  - The ship gate runs no golangci-lint or deadcode today: only gofmt on changed files (`scripts/ship-gates.sh`, after line 840) and the tests a push reaches.
  - Every worker runs the full `make lint` because `worker.md` says to for any Go change.
  - golangci-lint v2.15.0 (the Makefile's pin) has `--new-from-merge-base`.
- **Limits:** deadcode is whole-program by nature, so it cannot analyse only the diff. Selecting by module is the narrowest correct scope: a push can make a function in an unchanged file of its module dead. CI stays the full backstop.
- **Render parity:** omitted. This is internal tooling with no REST, GraphQL, MCP or dashboard surface.
