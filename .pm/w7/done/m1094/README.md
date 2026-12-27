# w7 · m1094 — A new backend function above cyclomatic complexity 50 fails `make lint`

**Worker:** worker7 **Goal:** the backend's complexity ceiling moves from 60 to 50, with the functions above it split into coherent steps or carrying an exception that names the item that will split them. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Split `ReconcileOnce` (59) and `deleteProject` (54) — **DONE** | 1h15 | — |
| [t002](done/t002.md) | Split `triggerFetched` (57), `PatchEnvironment` (56) and `UpdateBuildSource` (55) — **DONE** | 1h30 | — |
| [t003](done/t003.md) | Split `preflightEnvironmentPatch` (60), `parseSheet` (60) and `Recover` (53) — **DONE** | 1h30 | — |
| [t004](done/t004.md) | Split `Steer` (58) and `NewServer` (51) — **DONE** | 1h | — |
| [t005](done/t005.md) | Split `deployParsedStack` (59), `runSync` (58) and `generateServiceEntry` (54) — **DONE** | 1h30 | w7/m1093/t004 |
| [t006](done/t006.md) | Set the ceiling at 50, and give the three waiting functions an owner-named exception — **DONE** | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Split `ActionCapabilities` and drop its exception — **DONE** | 30m | t006, w27/m1143 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~8h40m**.

## Definition of done

1. `lego/backend/.golangci.yml` sets gocyclo `min-complexity: 50`, and `make lint` refuses a new backend function above 50 (shown with a scratch function, then reverted).
2. `gocyclo -over 50 -ignore '_test\.go' lego/backend` lists only w22/m1220's two reasoned exceptions (`planBlueprintResource`, `patchChangedStackService`) plus `main` (owner w22/m1227) and `applyStackServices` (owner w33/m804), each with a `//nolint:gocyclo` naming its owner.
3. The splits change no `_test.go` file; each new helper is one coherent step; for each split, dropping one helper's call fails its package's tests.
4. w22/m1227/t007 and w33/m804/t005 carry the step that drops their function's exception once it is at 50 or less.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 3, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request: splits first, the ceiling last, as [w22/m1220](../../../w22/done/m1220/README.md) did.
- **Evidence:** gocyclo on `lego/backend` production code: functions above 40 went from 24 to 50 and above 50 from 10 to 18 between `30d75225ff` (2026-11-27) and `a71a8edc5f`; at `4389ee76b8` (w22/m1220's close, 2026-12-23) 42 and 14, so four crossed 50 in four days. Production Go grew from 332,360 to 445,446 lines. In 30 days `ActionCapabilities` went 20 to 52, `deleteProject` 25 to 54, `PatchEnvironment` 23 to 56, and the two permanent exceptions 114 to 119 and 63 to 65. The operator's ceiling is 30, with nothing above it.
- **Goal linkage:** code that is safe to change, with conventions carried by checks (root `AGENTS.md`).
- **Expected outcome:** no backend function grows past 50, and the band below w22/m1220's 60 stops doubling every month.
- **Why now:** w22/m1220's ceiling holds only the extremes; `main` grew back from 55 to 60 before that milestone closed.
- **Collisions:** `main` with [w22/m1227](../../../w22/blocked/m1227/README.md) (blocked), `applyStackServices` with [w33/m804](../../../w33/blocked/m804/README.md) (blocked), `ActionCapabilities` with [w27/m1143](../../../w27/done/m1143/README.md) (done); the Blueprint splits wait for w7/m1093/t004.
- **Render parity:** omitted: behavior-preserving, with no surface change.

## Which check holds each point

1. golangci-lint's gocyclo, in `make lint` (`go-lint.yml`) and the ship gate's Go lint: a scratch function at 52 failed it (t006). `TestGocycloCeilingHolds` (`lego/backend/internal/core/gocyclo_exceptions_guard_test.go`) fails if the config stops enabling gocyclo or sets a ceiling above 50.
2. The same lint fails any other function above 50; `TestGocycloExceptionsNameTheirItem` fails on a `//nolint:gocyclo` whose reason names no board item. Measured 2026-12-27: `planBlueprintResource` 118, `patchChangedStackService` 63, `main` 60, `applyStackServices` 51, and nothing else above 50 (t007).
3. No assertion changed in t001–t005. The one `_test.go` edit is `savedPlanReads` (`lego/backend/internal/core/saved_plan_reads_test.go`), which reviews each function that reads `.Spec.Tier` by name: `generateServiceEntry`'s five reviewed reads moved into `generateServiceEntryPlan` and `generateServiceEntryMaintenanceMode` with the same reason, and `TestSpecTierReadsMeanTheSavedPlan` refused the push until the list followed them. Each split's package tests failed when one helper's call was dropped; each task file names the helper and the tests.
4. `.pm/w22/blocked/m1227/done/t007.md` step 3 and `.pm/w33/blocked/m804/t005.md` step 4.

## Closed

- **2026-12-27 (`/loopx w7`).** Thirteen functions are split by step, each body moved unchanged and called where its lines ran. The ceiling is 50. w27/m1143 closed during the run and left `ActionCapabilities` at 47, so it needed no split and keeps no exception.
