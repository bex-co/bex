# w22 · m1220 — The backend refuses a new function above cyclomatic complexity 60

**Worker:** worker22 **Goal:** `make lint` stops the backend's largest functions from growing, as it already does in the operator. **Status:** done (2026-12-23)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Split `events` `view` (82) and `toRenderEvent` (69) — **DONE** | 75m | — |
| [t002](done/t002.md) | Split `loadConfig` (99) and `cmd/api`'s `main` (87) — **DONE** | 75m | — |
| [t003](done/t003.md) | Split `probeBlueprintServiceSpec` (78) — **DONE** | 45m | — |
| [t004](done/t004.md) | Split `datastoreMetrics` (70) and `recordDeploy` (67) — **DONE** | 75m | w22/m1218 |
| [t005](done/t005.md) | Turn on `gocyclo` at 60 — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~5h45m**.

## Definition of done

1. `make lint` fails on a new backend function above 60, and the only two exceptions carry their reasons.
2. The seven functions above are at 60 or below, with no changed assertion in any test.

## What the measurement found (2026-12-22)

- Above 30, the operator has 0 functions and the backend 100; above 60, the backend has 9.
- `parseSheet` and `preflightEnvironmentPatch` sit at exactly 60, so they pass and cannot grow.
- This is the least direct gain of the five proposals. About 90 functions between 31 and 60 stay as they are.
- t004 waits for w22/m1218; the other splits can start before it.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-22, item 5, measured at `55909f43db` and re-measured at `1507067955`, filed at the user's request (`/pm them to w22`)
- **Goal linkage:** code that can be changed safely, with conventions carried by checks (root `AGENTS.md`).
- **Expected outcome:** the most complex functions stop growing.
- **Why now:** w22/114 brought the backend's lint to zero findings, the state its config asks for before a linter is added.
- **Render parity:** omitted: behavior-preserving, with no surface change.

## Parked (2026-12-23)

- **Done:** six of the seven splits (`view` 82 → 4, `toRenderEvent` 69 → 3, `loadConfig` 99 → 15, `main` 87 → 55, `probeBlueprintServiceSpec` 78 → 6, `recordDeploy` 67 → 23), with no test file changed, and gocyclo on at 60 in `lego/backend/.golangci.yml`: a new backend function above 60 already fails `make lint`.
- **Deviation:** the linter went on before w22/m1220/t004 finished, so `datastoreMetrics` (70) carries a third, temporary `//nolint:gocyclo` naming that task. The definition of done's two exceptions hold once t004 drops it.
- **Gate:** w22/m1218 closes first. It moves the metrics reads, `datastoreMetrics` among them, onto one scope, authorization and argument flow, so splitting it now would be undone there. Then t004 splits what is still above 60 and deletes the temporary line, and t008 closes the milestone.

## Decisions

- **2026-12-23, unblocked (verified finding):** w22/m1218 is closed on `origin/main` (`.pm/w22/done/m1218/`; `67c062ebfc`, `d074ddb2d1`, `c08b4ac648`, `c52f49721a`), and every metrics read now opens its scope through `openMetricRead` (`lego/backend/internal/metrics/read.go`). t004's only gate is cleared; no other gate remains. w22/m1218 left `datastoreMetrics`'s body as it was: the flow opens the scope before it, and it still authorizes the one resource it reads and judges which metrics that kind has. Re-measured at `ad72a45a64` without its `//nolint:gocyclo`, it is at 72, two above the 70 measured before, from the limit read w22/m1222 starts beside the usage read (`df10545dc0`). Next: t004 splits it to 60 or below and deletes that line, then t008 closes the milestone.
