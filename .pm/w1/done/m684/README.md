# w1 · m684 — Each environment's New menu, and Render's environment-scoped create URLs

**Worker:** worker1 **Goal:** each environment section has Render's New menu, Render's environment create URLs open bex's forms preselected, and New Environment Group is Render's page. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Each environment section's New menu: "Add services to environment" and the table's trailing New row, with Render's items and gates — **DONE** | 1h30m | w1/m682 t005 |
| [t002](done/t002.md) | Render's environment-scoped create URLs open the create forms with the project and environment chosen — **DONE** | 1h15m | — |
| [t003](done/t003.md) | New Environment Group is Render's page at `/new/env-group` and `/project/<id>/environment/<envId>/new/env-group` — **DONE** | 2h | t002 |
| [t004](done/t004.md) | One Generate Blueprint item in the New menu, shared with w3-routine/m681 t003 — **DONE** | 15m | t001 |
| [t005](done/t005.md) | Walk the New menu and the create URLs on dev-1 and production — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h**.

## Definition of done

1. Each environment section has "Add services to environment" and a trailing New row opening Render's menu: Create new (every resource type bex hosts), Env Group, Move existing services and Generate Blueprint, with Render's protected and plan gates.
2. `/project/<id>/environment/<envId>/new`, `…/new/<type>` and `…/<type>/new` open the create forms with the project and environment chosen; `?projectId&environmentId` still works.
3. `/new/env-group` and `…/environment/<envId>/new/env-group` are Render's New Environment Group page; the list's New button opens it.
4. Walked on production at 1440 and 390 px.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): the `Project` chunk's New menu ("Add services to environment", "Create new", "Env Group", "Move existing services", "Generate Blueprint", `source: "project environment menu"`), `index`'s five `/project/:projId/environment/:envId/…` create routes and `/new/env-group`, and the `NewEnvGroup` chunk ("New Environment Group", "Create Environment Group").
- **bex today (checked 2026-11-26):** one New Service link per environment; Render's environment create URLs and `/new/env-group` answer NotFound; env groups are created in a dialog.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** every resource type, and env groups, start from the environment they will live in, at Render's URLs.
- **Why now:** w1/m682's section has the slot; w3-routine/m681 t003 is about to add Generate Blueprint to this same menu, so building the menu now keeps one menu instead of two.
- **Render parity task:** included (t006): dashboard UI.

## Walks (t005)

- **DoD 1's first button.** Render's bundle never shows `Add services to environment` (t001's result), so the walks check the New row and its menu. Nothing else in DoD 1 changes.
- **Local, 2026-11-28** — `yarn local-bex` (its seeded `storefront` project) with the dashboard's dev server, in Chromium at 1440 and 390 px, instead of `dev-1` (a dashboard-only change). The stub now puts a group created in an environment in that environment, as bex-api does:
  - DoD 1: the New row was 1136×48 px at 1440 and 358×48 px at 390, under the table, and its menu fit at both. It listed Static Site, Web Service, Private Service, Sandbox Group (Beta), Background Worker, Cron Job, Postgres, Key Value, Env Group, Move existing services and Generate Blueprint, which opened `Create a new Blueprint from storefront / Production`; the ••• menu no longer has it. With 25 services on Hobby the row read `New 25/25` and opened Render's paywall, not the menu. The walk first found the row at 77×36 px, its classes replaced by the trigger's, now pinned by a test.
  - DoD 2: `…/new` (the chooser, 8 cards, its heading following the pointer), the five `…/<type>/new`, `…/new/database` and `…/new/redis` (both read storefront and Staging), `…/new/env-group` and `…/sandbox-group/new` (the dialog) all opened, the pages with the trail storefront › Staging. `…/WEB/new?x=1`, `…/kv/new` and `…/new/web` reached their pages in the environment, unknown types the chooser, an environment the project does not have the project, and a dead project `/`. `/web/new?projectId=…&environmentId=…` still opens. The service forms' preselected project and environment, and the sandbox group dialog's environment, were checked by tests, not read in the walk.
  - DoD 3: from Staging's empty Env Groups view, with no reload, a group with one variable and one file took the section from `Env Groups (0)` to `(1)`. The list's New button opened `/new/env-group`, which created a workspace group and landed on the list. The settings page's New Env Group opened the page, and `/env-groups?new=env-group`, `/env-group/new` and `/env-groups/new` lead there.
  - Frames, with the Environments read held 1.5 s: the chooser and the New Environment Group page matched in all eight languages at both widths, going straight there and after a preload (64 comparisons), and so did the project section's New row (English). Postgres and Key Value grew 60–174 px when they loaded. Their rows now reserve their own words and match in all eight languages at 1440; at 390 three plan-dependent rows still differ (w1/182). The service form matched in English. These were measured before the rebase onto w4/743, which removed Key Value's version field from the form and its frame. The window never scrolled on the pages measured.
  - A Developer in a protected environment and a Viewer, by component tests (the stub has one role).
- **Production, 2026-11-29, pin `9444905dee6d`: DoD 1–4 hold at 1440 and 390 px.** Walked as the QA user, an Admin, in `bex-canary` (Scale), on the project `qa-20261129-m684-proj` (disposable): Production with a free web service, and Staging with no services. The pin's `deploy.yml` run and its dashboard rollout had finished before the walk. The newest pin was the same at the start and the end. Every browser check that records results read the same entry chunk, before and after each sweep or on every run. The next deploy could not start before 13:31Z.
  - **DoD 1.** The New row was 1136×48 px at 1440 and 358×48 px at 390, 12 px under the table. Its menu fit at both widths and did not scroll.
    - It listed the local walk's 11 items in the same order. Move existing services opened Manage resources, and Generate Blueprint opened `Create a new Blueprint from <project> / Production`. The ••• menu had neither. The empty Staging had its empty state and no row.
    - **Protected, for real:** Production was protected for the check, and unprotected afterwards. The Admin still had every item.
    - **Roles, simulated, so not production results.** The browser's `ViewerCapabilities` answer was rewritten to the grants in `model.fga`. In the protected Production, a Developer had only Generate Blueprint. The other ten items had the lock, no link, and the admin-only reason under the header. Unprotected, a Developer had every item, and both buttons in the empty Staging. A Viewer had no row, and both of those buttons were disabled.
    - **Plan and service counts, simulated the same way.** Hobby with 25 services read `New 25/25` and opened the paywall on screen, not the menu. Hobby with 24 and Scale with 25 opened the menu.
  - **DoD 2.** All nine creates opened from the menu. The chooser's eight cards linked inside the environment.
    - **Chosen project and environment:** the five service forms, Postgres and Key Value had both chosen, from the menu and from their URLs. Sandbox Group's dialog had its environment chosen from the menu, the chooser and its URL, and read `No environment` without one. Nothing was submitted except one free web service, made from Production's form: the request and the server both had it in Production.
    - **Other URLs:** aliases, `WEB/new?x=1`, unknown types (the chooser) and an environment the project does not have (the project) behaved as in the local walk. `/project/prj-nope/…` now shows Page not found: w3-routine/m706 changed that, so the local walk's "a dead project `/`" no longer holds.
    - **`?projectId&environmentId`** still works on the five service forms. `/new/database` and `/new/redis` never read it, before m684 or after it (`new.database.tsx` is the same on both sides of `fb80cde92b`), so t002's context was wrong about those two.
    - At 1440 px the trail was project › environment, then the type on a form. At 390 px it left out the environment.
  - **DoD 3.** At each width, one group was created from Staging and one from Environment Groups' New button. The first came from Staging's empty Env Groups view at 1440 px, and from a client navigation to its URL at 390. Create stayed disabled until the group had a name, and the page started with one empty variable row.
    - Staging's groups, each with one variable and one file, carried its id. They landed on its section, where the count had gone from 0 to 1, then from 1 to 2. The other two carried no environment and were on the list when it opened, with no reload. `/env-groups?new=env-group`, `/env-group/new` and `/env-groups/new` led to `/new/env-group`.
  - **Frames: 192 runs.** Six pages (the chooser, New Environment Group, Postgres, Key Value, and the web and static forms), in all eight languages, at both widths, opened two ways: with no hover and `Environments` held, or clicked after a finished hover. Each held frame was measured on the visible page, with its read still waiting before and after.
    - **Frame against page (96 held runs).** The chooser and New Environment Group matched everywhere. Postgres and Key Value matched everywhere at 1440 px. At 390 px only w1/182's rows and, below, the action bar differed. Key Value's plan list, measured after w4/743, is still short.

      | At 390 px, taller on the page | px |
      | --- | --- |
      | Postgres, Storage | 16 (en, zh, ko, es, pt), 36 (ja, ru, de) |
      | Postgres, High Availability | 16 (all but zh, where it is 4 shorter) |
      | Key Value, plan list | 80 (all but ko, 40, and ja, 0) |
      | Postgres, action bar (w1/190) | 22 (all but zh, 0) |
      | Key Value, action bar (w1/190) | 22 (all but ja, 50, and zh, 0) |

    - **The service form (w1/189).** `bex-canary` has no GitHub connection, so the page shows Connect GitHub where the frame draws a repository list. The source picker is 126 px shorter at 1440 px (106 in Russian) and 42 px shorter at 390 (22 in Russian). Nothing is drawn below it. Private service, worker and cron gave the same numbers in English and German (12 more held runs). Except for a static site, the frame draws three source tabs and the page has four. **With a simulated connection, so not a production result,** every measured box on the web and static forms matched in all eight languages at both widths (32 held runs). Only the web form's tab count differed.
    - **After a finished hover (96 runs):** none of these pages' frames was drawn.
    - **After the page mounted:** nothing moved in any frame run on these pages. In four hovered runs of the chooser at 390 px (ja, es, ru, de), only the heading's width changed: the pointer was on a card, and the heading names that card's type. A check in German with the pointer on and off a card showed this.
    - **The New row (16 more runs, `Project` held):** its position, size, border and 12 px gap under the table matched in all eight languages at both widths. The bar inside the frame starts 4 px left of the ready label (w1/190).
    - **Direct loads (English, both widths):** none of these pages' frames was drawn, and nothing moved at 1440 px. At 390 px New Environment Group moved 2 px, and the last row of Postgres and of Key Value shrank 4 px (w1/190).
    - **The window never scrolled** in any of these runs, and nothing scrolled sideways on the create pages.
  - **Refused requests.** Three runs got a `429`, and none of them counts. Each was discarded whole, and its checks were repeated without a `429`.
    - Two were DoD 2 runs, at about 08:26Z. The second had been chained after the first, so it started without backing off. That was a mistake in how the walk was run. Neither recorded which request was refused, so their cause is unknown.
    - After that, the first `429` stopped the script and blocked the others for ten minutes.
    - The third was the first New row run, at 08:58:54Z. `DeployActions` and `ServerActions` were refused with `AUTH_OVERLOADED`, while the request budget read 499 of 500. That code has five causes, and the answer does not say which applied. That run had also measured its frames before their read was held. The check now stops unless the read is held.
  - **Clean-up.** The service, the four groups and the project, with its two environments, were deleted by their recorded ids, after checking the name of each one deleted. All of them answer `NOT_FOUND`, and the lists show none of them. One service that this walk never touched left the workspace during it, and another appeared. The language was only a cookie and `localStorage` in the walk's own browsers, never the account's. The session is logged out.

## Unblock (2026-11-29)

- **Affects:** t005 (step 2, the production walk), then t009.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to 9444905dee6d` (`d708149620`), carries `fb80cde92b` (`git merge-base --is-ancestor fb80cde92b 9444905dee6d` exits 0), so the gate `pin must carry fb80cde92b` holds. Its `deploy.yml` run succeeded, and the dashboard's rollout finished at 07:35:55Z. The pin also carries w4/743 (`b0474cf448`), so Key Value's frame is measured again. It does not carry w1/m682's latest frame fix (`d0c247c8c8`) or w1/m683's (`65f594d2ac`), so production is judged without them. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** t005 step 2 as the QA user in `bex-canary` on a disposable project with two environments, one holding a service and one empty: DoD 1–4 at 1440 and 390 px, and each loading frame against its ready page in all eight languages. Then the fixtures are deleted by id, the session is logged out, and t009 runs.

## Closed (2026-11-29)

DoD 1–4 hold on production pin `9444905dee6d` at 1440 and 390 px (Walks, above). Frames are not in this milestone's definition of done. What the walk found about them is in w1/182, whose three rows are still off at 390 px, and in the new notes [w1/189](../189.md) and [w1/190](../190.md). This walk did not measure the two m684-era defects that `d0c247c8c8` fixes, which this pin does not carry: on the project page's frame it measured only the New row. w1/m682's own walk checks the rest of that frame.
