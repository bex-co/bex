# w22 · m1207 — An operator test a push breaks stops the push, as a backend test does

**Worker:** worker22 **Goal:** `scripts/ship-gates.sh` runs the operator tests a push can reach, before it lands on main. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Choose the operator packages a push reaches — **DONE** | 30m | — |
| [t002](done/t002.md) | Run the selected operator tests in `scripts/ship-gates.sh` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Replay the break the gate exists for, and record its cost — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 25m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

Total: **6 tasks, ~2h25m**.

## Definition of done

1. `scripts/ship-gates.sh` refuses `888f91beb6` and names its three broken specs, and passes `1179b196dc`.
2. A push that reaches no operator input starts no operator test, and a clean rebase of a change that already passed reruns none.
3. A run that selects the controller suite takes about 5 minutes or less on the 12-core machine, with the measured times recorded here.
4. `bash scripts/ship-gates.test.sh` and the selector's tests pass, and fail when the gate or a selection rule is removed.

## What verification found (2026-12-21)

- The gate launches analytics, CLI, native, backend and dashboard suites. None runs `lego/operator`'s tests. A `lego/types` change runs the backend suite and the types module's own tests, not the operator's. Only `AGENTS.md` and `.claude/skills/loopx/worker.md` ask for `make test`.
- `888f91beb6` turned `test (operator)` red for 10 consecutive runs, 50754257838 to 50765321805, created 07:47Z to 09:00Z on 2026-12-21, all on the same three specs. The first verdict came only at 09:17Z, because the jobs waited 68 to 82 minutes for a runner, so nine more pushes landed first. No blocked deploy was found.
- The last 400 main push runs hold 14 failures: these 10 and four others, of which one (`a1c31c6e1a`) was a real controller break, one (`e3134e6e98`) a manifest change that failed a non-Ginkgo test, and two were probably flakes. Expect two or three real catches in three weeks.
- `.pm/DO_NOT_DO.md`, the board and the script's history hold no decision against this gate.

## Measured (2026-12-21, 12-core machine)

Whole gate runs (`bash scripts/ship-gates.sh BASE`) in a separate clone, warm Go caches, with envtest 1.37 already in `~/.cache/bex-envtest`:

| Push | Selected | Gate | Operator part | Verdict |
| --- | --- | --- | ---: | --- |
| `888f91beb6` on its parent, with this gate | suite and 64 packages | 232 s | — | refused, the three specs named |
| `1179b196dc` on its parent, with this gate | suite and `internal/controller` | 233 s | 217 s | ok |
| current main (`1b1c4e796f`) with this gate, three runs | suite and 66 packages | 239, 229, 234 s | 223, 212, 216 s | ok each time, all 547 specs |
| a comment in `deploy/gitops/base/loki.yaml` | 66 packages, no suite | 67 s | 55 s | ok |
| a docs line | nothing | 6 s | — | ok |

- The four shards take 192 to 200 s each, run at once; the other tests finish inside that time. A first run that downloads envtest took 251 s in all.
- The refusal of `888f91beb6` lists `build cache dispatch [It] gives a Build Source carrier the same S3 phases and purges them on a clear-cache release`, `build cache dispatch [It] dispatches S3 cache phases under BEX_BUILD_CACHE=s3, and the API server keeps their optional credential` and `build Job failure policy [It] accepts the cache-save rule on a cached build, with either store` under `ship-gates: the operator controller specs that failed:`.
- No spec failed on main in three runs. Once, while the four shards ran, `internal/edgecache`'s `TestConditionalOriginRevalidation200ReplacesEntryAsExpired/disk` found the replaced entry's old file still on disk; it passed 30 times in a row alone and in every later run here.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement for w22` 2026-12-21, item 1; verified by an independent agent that ran both commits, and filed at the user's request.
- **Goal linkage:** platform reliability ([ADR008](../../../../docs/ADR008-vision.md)): the operator converges every tenant's service, so its regressions are caught before main carries them. Closest precedent: [w6/m159](../../../w6/done/m159/README.md), the dashboard's gate.
- **Expected outcome:** a broken operator test is seen by the worker that wrote it, minutes after the change.
- **Why now:** several workers push to main in parallel, and with CI's verdict over an hour behind, one break turns every later push red.
- **Render parity:** omitted; no REST, GraphQL, MCP or dashboard surface changes.
