# w1 · m684 — Each environment's New menu, and Render's environment-scoped create URLs

**Worker:** worker1 **Goal:** each environment section has Render's New menu, Render's environment create URLs open bex's forms preselected, and New Environment Group is Render's page. **Status:** blocked (pin must carry `fb80cde92b`: t005's production walk as the QA user, then t009; t001–t004 and t006–t008 done, and t005's local walk passed)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Each environment section's New menu: "Add services to environment" and the table's trailing New row, with Render's items and gates — **DONE** | 1h30m | w1/m682 t005 |
| [t002](done/t002.md) | Render's environment-scoped create URLs open the create forms with the project and environment chosen — **DONE** | 1h15m | — |
| [t003](done/t003.md) | New Environment Group is Render's page at `/new/env-group` and `/project/<id>/environment/<envId>/new/env-group` — **DONE** | 2h | t002 |
| [t004](done/t004.md) | One Generate Blueprint item in the New menu, shared with w3/m681 t003 — **DONE** | 15m | t001 |
| [t005](t005.md) | Walk the New menu and the create URLs on dev-1 and production | 45m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, about 7h**.

## Definition of done

1. Each environment section has "Add services to environment" and a trailing New row opening Render's menu: Create new (every resource type bex hosts), Env Group, Move existing services and Generate Blueprint, with Render's protected and plan gates.
2. `/project/<id>/environment/<envId>/new`, `…/new/<type>` and `…/<type>/new` open the create forms with the project and environment chosen; `?projectId&environmentId` still works.
3. `/new/env-group` and `…/environment/<envId>/new/env-group` are Render's New Environment Group page; the list's New button opens it.
4. Walked on production at 1440 and 390 px.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): the `Project` chunk's New menu ("Add services to environment", "Create new", "Env Group", "Move existing services", "Generate Blueprint", `source: "project environment menu"`), `index`'s five `/project/:projId/environment/:envId/…` create routes and `/new/env-group`, and the `NewEnvGroup` chunk ("New Environment Group", "Create Environment Group").
- **bex today (checked 2026-11-26):** one New Service link per environment; Render's environment create URLs and `/new/env-group` answer NotFound; env groups are created in a dialog.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** every resource type, and env groups, start from the environment they will live in, at Render's URLs.
- **Why now:** w1/m682's section has the slot; w3/m681 t003 is about to add Generate Blueprint to this same menu, so building the menu now keeps one menu instead of two.
- **Render parity task:** included (t006): dashboard UI.

## Walks (t005)

- **DoD 1's first button.** Render's bundle never shows `Add services to environment` (t001's result), so the walks check the New row and its menu. Nothing else in DoD 1 changes.
- **Local, 2026-11-28** — `yarn local-bex` (its seeded `storefront` project) with the dashboard's dev server, in Chromium at 1440 and 390 px, instead of `dev-1` (a dashboard-only change). The stub now puts a group created in an environment in that environment, as bex-api does:
  - DoD 1: the New row was 1136×48 px at 1440 and 358×48 px at 390, under the table, and its menu fit at both. It listed Static Site, Web Service, Private Service, Sandbox Group (Beta), Background Worker, Cron Job, Postgres, Key Value, Env Group, Move existing services and Generate Blueprint, which opened `Create a new Blueprint from storefront / Production`; the ••• menu no longer has it. With 25 services on Hobby the row read `New 25/25` and opened Render's paywall, not the menu. The walk first found the row at 77×36 px, its classes replaced by the trigger's, now pinned by a test.
  - DoD 2: `…/new` (the chooser, 8 cards, its heading following the pointer), the five `…/<type>/new`, `…/new/database` and `…/new/redis` (both read storefront and Staging), `…/new/env-group` and `…/sandbox-group/new` (the dialog) all opened, the pages with the trail storefront › Staging. `…/WEB/new?x=1`, `…/kv/new` and `…/new/web` reached their pages in the environment, unknown types the chooser, an environment the project does not have the project, and a dead project `/`. `/web/new?projectId=…&environmentId=…` still opens. The service forms' preselected project and environment, and the sandbox group dialog's environment, were checked by tests, not read in the walk.
  - DoD 3: from Staging's empty Env Groups view, with no reload, a group with one variable and one file took the section from `Env Groups (0)` to `(1)`. The list's New button opened `/new/env-group`, which created a workspace group and landed on the list. The settings page's New Env Group opened the page, and `/env-groups?new=env-group`, `/env-group/new` and `/env-groups/new` lead there.
  - Frames, with the Environments read held 1.5 s: the chooser and the New Environment Group page matched in all eight languages at both widths, going straight there and after a preload (64 comparisons), and so did the project section's New row (English). Postgres and Key Value grew 60–174 px when they loaded. Their rows now reserve their own words and match in all eight languages at 1440; at 390 three plan-dependent rows still differ (w1/182). The service form matched in English. These were measured before the rebase onto w4/743, which removed Key Value's version field from the form and its frame. The window never scrolled on the pages measured.
  - A Developer in a protected environment and a Viewer, by component tests (the stub has one role).
- **Production:** not yet — needs a pin that carries this milestone.
