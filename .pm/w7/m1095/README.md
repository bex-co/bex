# w7 · m1095 — The dashboard refuses a new function above complexity 60

**Worker:** worker7 **Goal:** ESLint stops a dashboard function from growing past complexity 60, the five largest components are split, and every remaining exception says why. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Split `EventRow` (186) | 1h30 | — |
| [t002](t002.md) | Split `SourceEditDialog` (152) | 1h30 | — |
| [t003](t003.md) | Split `BuildSourceSettingsForm` (90) | 1h | — |
| [t004](t004.md) | Split `NewServicePage` (127) | 1h30 | — |
| [t005](t005.md) | Split `NewBlueprintPage` (101) | 1h15 | — |
| [t006](t006.md) | Turn on `complexity` at 60 (`modified`), and make a stale disable an error | 45m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~8h25m**.

## Definition of done

1. `dashboard/eslint.config.js` runs core `complexity` `{ max: 60, variant: "modified" }` on production code (tests, `**/locales/**`, `src/graphql/**` and `routeTree.gen.ts` left out) with `reportUnusedDisableDirectives: "error"`; `yarn lint` fails on a new function above 60 and on a stale disable (both shown with a scratch edit, then reverted).
2. `EventRow`, `SourceEditDialog`, `BuildSourceSettingsForm`, `NewServicePage` and `NewBlueprintPage` are each at 60 or below.
3. Every other function above 60 carries `// eslint-disable-next-line complexity -- <reason>`; on 2026-12-27 that is the 8 between 61 and 80 plus `toServiceView`, the only one left above 80.
4. Tests pass with no assertion changed, `yarn typecheck` passes, and the split pages render in the server build.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 5, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request: the `modified` variant, a stale disable as an error, splits before the rule, and a reasoned disable for `toServiceView` instead of a split.
- **Evidence:** with core `complexity`, dashboard production functions above 20, 40, 60 and 80 number 191, 48, 16 and 7, against 123, 26, 8 and 7 at `30d75225ff` (2026-11-27). The five split targets are 377 to 853 lines each and among the most-fixed files of the last 30 days.
- **Goal linkage:** conventions carried by checks (root `AGENTS.md`); the backend has had a ceiling since [w22/m1220](../../w22/done/m1220/README.md).
- **Expected outcome:** the most-edited pages stop accumulating giant components.
- **Why now:** functions above 60 doubled in a month, and the dashboard has no complexity rule at all.
- **Collisions:** [w27/015](../../w27/done/015.md) (done 2026-12-27) did not touch `new-service-page.tsx`; [w22/m1228](../../w22/blocked/m1228/README.md) t005 (blocked) reads inside `EventRow`; [w1/m701](../../w1/blocked/m701/README.md) (blocked) touches `EnvironmentEditor`.
- **Render parity:** omitted: behavior-preserving, with no surface change.
