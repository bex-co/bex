# w1 · m682 — A project's page stacks every environment as its own section, as Render's does

**Worker:** worker1 **Goal:** `/project/<id>` draws each environment as Render's section (name, protection, counted switcher, search, tables, empty state), serves Render's `/project/<id>/environment/<envId>` URL, and carries Render's header. **Status:** done (DoD 1–4 walked on production pin `a55c5c8850e2`, DoD 5 on `2b53f15d5bfa`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's project page, environment settings page, New menu and Move Services modal in `docs/render-artifacts/project-environments.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | The environment section: h2 name, protected icon and description, counted All / Services / Env Groups switcher remembered per environment — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Each section's search, resource table, env-groups table and no-match state — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Render's empty states, with role-disabled buttons — **DONE** | 45m | t002 |
| [t005](done/t005.md) | The page stacks every environment, with the Add environment card and Render's header — **DONE** | 1h30m | t003, t004 |
| [t006](done/t006.md) | `/project/<id>/environment/<envId>` scrolls to and outlines its section; old `?env=` links land there — **DONE** | 1h | t005 |
| [t007](done/t007.md) | Project Settings opens the Name card in edit mode for `?edit=name` — **DONE** | 20m | — |
| [t008](done/t008.md) | The project page's pending frame matches the stacked page at 1440 and 390 px — **DONE** | 45m | t005 |
| [t009](done/t009.md) | Walk the project page on dev-1 and on production — **DONE** | 45m | t006, t007, t008 |
| [t010](done/t010.md) | Render parity — **DONE** | 20m | t009 |
| [t011](done/t011.md) | Simplify — **DONE** | 15m | t010 |
| [t012](done/t012.md) | Test coverage — **DONE** | 45m | t010 |
| [t013](done/t013.md) | Closeout — **DONE** | 10m | t011, t012 |

Total: **13 tasks, about 9h50m**.

## Definition of done

1. `/project/<id>` draws every environment as its own section in project order, each with its name, protection, counted All / Services / Env Groups switcher (remembered per environment), search, resource table, env-groups table and Render's empty state; project-only resources keep a section after them.
2. `/project/<id>/environment/<envId>` scrolls to and outlines that section; an old `?env=<id>` link lands on the same section.
3. The header has Render's eyebrow, the name links to `/project/<id>/settings?edit=name`, which opens the Name editor, and + Add environment shows Render's paywall at the plan limit; the rename dialog is gone.
4. A Developer in a protected environment sees Create new service and Move existing services disabled with the reason.
5. The pending frame matches the ready page at 1440 and 390 px, in all eight locales; walked on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): the `Project` chunk maps `environments` to one section each (h2, protected icon, the counted switcher stored per environment, "Search resources in <env>", "<env> is empty", the Add environment card); `page-templates` holds the header ("Edit project name", `?edit=name`, "Get more environments with <plan>"). [render.com/docs/projects](https://render.com/docs/projects) says "click the ••• menu at the top right of that environment's section on the project's page".
- **bex today (checked 2026-11-26):** one URL-selected environment (`environments-panel.tsx`, `selectEnvironmentId`, `?env=`), as Render showed in July ([`dashboard-walk/workspace.md`](../../../../docs/render-artifacts/dashboard-walk/workspace.md), w5/m41) and as ADR018's Projects & environments row (◐) records.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); AGENTS.md: when an existing design conflicts with parity, amend the design.
- **Expected outcome:** a user following Render's docs finds each environment's section, its menu and its New button on bex's project page, and every resource of the project is visible without switching environments.
- **Why now:** Render replaced the layout bex copied in July. w1/m683 (environment settings), w1/m684 (New menu) and w1/m685 (Move Services) attach to this section, and w3-routine/m681 t003 adds Generate Blueprint to its menu.
- **Not duplicated (checked 2026-11-26 across every workstream):** no open item touches the project page's layout; w3-routine/m681 adds one menu item.
- **Render parity task:** included (t010): dashboard UI changes, no API change.

## Walks (t009)

- **Local, 2026-11-26** — `yarn local-bex` (its seeded `storefront` project: a protected Production, Staging, and two project-only resources) with the dashboard's dev server, in Chromium at 1440 and 390 px, instead of `dev-1` (no cluster was needed for a dashboard-only change):
  - DoD 1: both environments stacked in order, Production's h2 with the protected icon and `Protected environment`, the counted switcher (`All (4)`, `Services (3)`, `Env Groups (1)`), per-section search, the resource table and the env groups table (Name, Env Vars, Secret Files, Updated), and the `Unassigned` section after them. With Staging's members removed in the read, `Staging is empty`, the longer Kickstart sentence, `Create new service` and `Move existing services`, at both widths.
  - DoD 2: `?env=env-localstaging&q=api&kind=databases` redirected to `/project/prj-local0001/environment/env-localstaging`, which scrolled to Staging and outlined it; two seconds later the outline cleared, and the next wheel scroll put `/project/prj-local0001` in the address bar with the scroll position kept (no remount). `/environment/evm-nope` landed on the project page.
  - DoD 3: the name link opened Project Settings with the Name field focused and `?edit=name` cleared; the stub's Hobby workspace at two environments showed `Add environment 2/2`, which opened `Get more environments with Pro`.
  - DoD 5: the pending frame (Project read held) against the ready page: the header rule, the first section's h2 and its switcher row at the same y at 1440 and 390 px; the search box sits 24 px lower on a protected environment, whose `Protected environment` line the frame cannot know.
  - DoD 4 (a Developer in a protected environment) by component tests, since the stub has no second role.
- **Production, 2026-11-29, pin `a55c5c8850e2`:** DoD 1–4 held at 1440 and 390 px (the paywall and the Developer simulated in the browser). DoD 5 did not: at 390 px in four languages, the table landed 52 px below its frame ([t009](done/t009.md#production-walk-2026-11-29-pin-a55c5c8850e2)).
- **Production, 2026-11-29, pin `2b53f15d5bfa`:** DoD 5 held in all eight locales at 1440 and 390 px ([t009](done/t009.md#production-check-of-dod-5-2026-11-29-pin-2b53f15d5bfa)). Across 64 runs the only difference was the protected line's 24 px, and nothing moved after the finished section was drawn. In 8 more with Production unprotected (English and Spanish, 390 px), nothing differed.

## Unblock (2026-11-29)

- **Affects:** t009 (step 2, the production walk), then t013.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to a55c5c8850e2` (`1fa5985cc2`), carries `7d4d5df684` (`git merge-base --is-ancestor 7d4d5df684 a55c5c8850e2` exits 0), so the gate `pin must carry 7d4d5df684` holds. The pin also carries w1/m683 (`cf73fe4fab`, the section's ••• menu and the environment settings page) and not w1/m684 (`fb80cde92b`, the New row and create pages), so each section is judged with New Service and Manage resources in its switcher row. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** t009 step 2 as the QA user in `bex-canary` on a disposable project: DoD 1–5 at 1440 and 390 px, with the pending frame against the ready page in all eight locales. Then the project and everything in it is deleted, the session is logged out, and t013 runs.

## Production walk and the loading frame (2026-11-29)

t009 ran on pin `a55c5c8850e2` as the QA user in `bex-canary`, on a project (disposable) that it then deleted with everything in it ([t009](done/t009.md#production-walk-2026-11-29-pin-a55c5c8850e2)). DoD 1–4 held at 1440 and 390 px.

DoD 5 did not hold. At 390 px in Spanish, Portuguese, Russian and German, the selection toolbar wraps its Move button and its frame, drawn at English widths, did not. The table landed 52 px below its frame. When the first environment is protected, its `Protected environment` line adds 24 px in every locale at both widths. The frame cannot know about that line.

The fix draws the toolbar's frame with its own translated words. With w1/m684 in this tree, the frame also wrapped the ••• menu where the finished English page at 390 px did not. The switcher's equal-width digits and an 8 px gap fix that ([t009](done/t009.md#the-fix-2026-11-29)). Locally, the frame now matches in all eight locales at both widths, apart from the 24 px line. Production checks it again once a pin carries the fix.

## Parked (2026-11-29)

**Gate:** pin must carry `d0c247c8c8`. Nothing is needed from the user. Then a worker runs [t009 § Next](done/t009.md#next-once-the-pin-carries-the-fix) and t013.

## Unblock (2026-11-29, pin `2b53f15d5bfa`)

- **Affects:** t009 (the DoD 5 check), then t013.
- **Source:** verified evidence.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to 2b53f15d5bfa` (`48571bdd9c`), carries `d0c247c8c8` (`git merge-base --is-ancestor d0c247c8c8 2b53f15d5bfa` exits 0). So the gate `pin must carry d0c247c8c8` holds.
  - **Its `deploy.yml` run (46268628409) finished at 14:18:38Z, and it failed.** The failing step was the wait for the Postgres proxy (`bex-pg-sni-proxy`): after 300 s, one of its three nodes still had no ready pod of the new version. The steps that rolled bex-api and the dashboard succeeded, and this page does not use the proxy.
  - **Production serves this pin's dashboard.** A finished rollout does not show which image Argo CD chose, so the served files were compared with the pinned image (`bex-dashboard@sha256:55fc90e9…`). All 11 asset files on the live sign-in page are in it. Eight of those are not in the previous pin's image (`sha256:1c287022…`), and none are only there.
- **Also on this pin:** w1/m683's fix (`65f594d2ac`), w1/m684 (`fb80cde92b`) and w1/m685 (`e2cd0ab5b2`). So each section's switcher row has only the ••• menu. m685's local walk found the project page's frames unchanged ([w1/m685](../m685/README.md#walks-t004)). w1/m686 (`928c9bd2fc`) is not on it. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** [t009 § Next](done/t009.md#next-once-the-pin-carries-the-fix) as the QA user in `bex-canary`. Then the project and everything in it is deleted, the session is logged out, and t013 runs.

## Closed (2026-11-29)

DoD 1–4 held on pin `a55c5c8850e2` (the paywall and the Developer were simulated), and DoD 5 on `2b53f15d5bfa`. Later commits changed some of the code behind DoD 1–4. Their diffs were read, and those checks were not walked again ([t009](done/t009.md#production-check-of-dod-5-2026-11-29-pin-2b53f15d5bfa)). Open follow-ups are w1/176, w1/177 and [w1/194](../194.md) (counts of 10 or more at 390 px, seen only in a simulation).
