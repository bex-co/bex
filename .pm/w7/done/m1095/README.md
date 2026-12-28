# w7 · m1095 — The dashboard refuses a new function above complexity 60

**Worker:** worker7 **Goal:** ESLint stops a dashboard function from growing past complexity 60, the five largest components are split, and every remaining exception says why. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Split `EventRow` (186) — **DONE** | 1h30 | — |
| [t002](done/t002.md) | Split `SourceEditDialog` (152) — **DONE** | 1h30 | — |
| [t003](done/t003.md) | Split `BuildSourceSettingsForm` (90) — **DONE** | 1h | — |
| [t004](done/t004.md) | Split `NewServicePage` (127) — **DONE** | 1h30 | — |
| [t005](done/t005.md) | Split `NewBlueprintPage` (101) — **DONE** | 1h15 | — |
| [t006](done/t006.md) | Turn on `complexity` at 60 (`modified`), and make a stale disable an error — **DONE** | 45m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~8h25m**.

## Definition of done

1. `dashboard/eslint.config.js` runs core `complexity` `{ max: 60, variant: "modified" }` on production code (tests, `**/locales/**`, `src/graphql/**` and `routeTree.gen.ts` left out) with `reportUnusedDisableDirectives: "error"`; `yarn lint` fails on a new function above 60 and on a stale disable (both shown with a scratch edit, then reverted).
2. `EventRow`, `SourceEditDialog`, `BuildSourceSettingsForm`, `NewServicePage` and `NewBlueprintPage` are each at 60 or below.
3. Every other function above 60 carries `// eslint-disable-next-line complexity -- <reason>`; on 2026-12-27 that is the 8 between 61 and 80 plus `toServiceView`, the only one left above 80.
4. Tests pass with no assertion changed, `yarn typecheck` passes, and the split pages render in the server build.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 5, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request: the `modified` variant, a stale disable as an error, splits before the rule, and a reasoned disable for `toServiceView` instead of a split.
- **Evidence:** with core `complexity`, dashboard production functions above 20, 40, 60 and 80 number 191, 48, 16 and 7, against 123, 26, 8 and 7 at `30d75225ff` (2026-11-27). The five split targets are 377 to 853 lines each and among the most-fixed files of the last 30 days.
- **Goal linkage:** conventions carried by checks (root `AGENTS.md`); the backend has had a ceiling since [w22/m1220](../../../w22/done/m1220/README.md).
- **Expected outcome:** the most-edited pages stop accumulating giant components.
- **Why now:** functions above 60 doubled in a month, and the dashboard has no complexity rule at all.
- **Collisions:** [w27/015](../../../w27/done/015.md) (done 2026-12-27) did not touch `new-service-page.tsx`; [w22/m1228](../../../w22/blocked/m1228/README.md) t005 (blocked) reads inside `EventRow`; [w1/m701](../../../w1/blocked/m701/README.md) (blocked) touches `EnvironmentEditor`.
- **Render parity:** omitted: behavior-preserving, with no surface change.

## Which check holds each point

1. `dashboard/src/test/__tests__/complexity-lint-config.test.ts` § the complexity lint: a function at 61 is refused and one at 60 passes, a whole `switch` counts once (`modified`), a disable that suppresses nothing is an error, and the rule reaches production files but no test, `src/test/` helper, locale or `routeTree.gen.ts` (`src/graphql/**` is ignored outright). `yarn lint` runs in the ship gate and in `dashboard-test.yml`. A scratch function at 61 and a scratch stale disable each failed `eslint` before being reverted (t006).
2. `yarn lint`'s `complexity` rule: none of the five carries a disable, so each fails the lint above 60. Measured 2026-12-27: `SourceEditDialog` 31, `BuildSourceSettingsForm` 29, `NewServicePage` 24, `NewBlueprintPage` 24, `EventRow` 21.
3. The same test § the complexity exceptions: every complexity disable says why, and the disables are exactly these nine, so a new one, or one left behind by a split, fails it. `toServiceView` (124) is the only one above 80.
4. No test file changed but the new one. `yarn vitest related` over every changed file ran 1,253 files and 20,569 tests, all passing; `yarn typecheck` passed; the ship gate runs `yarn build` and `yarn test:built-server`. Each split's `document.body.innerHTML` over 13 to 94 states was identical before and after (the task files list them).

## Closed

- **2026-12-27 (`/loopx w7`).** The five components are split into the parts of the screen they draw, each part kept in its component's file and at 33 or less. The dashboard refuses a new function above 60 and any stale disable; nine reasoned exceptions remain.
