# w1 · m685 — Moving resources into an environment is Render's Move Services modal

**Worker:** worker1 **Goal:** an environment's Move existing services opens Render's Move Services modal, and bex's Manage resources checklist is retired where Render's controls cover it. **Status:** blocked (pin must carry `e2cd0ab5b2`: t004's production walk of DoD 1–3, then t008; t001–t003 and t005–t007 done, and DoD 1–3 walked on the local stub)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's Move Services modal — **DONE** | 1h45m | w1/m682 t001 |
| [t002](done/t002.md) | Open it from the empty state and the New menu; move with the admin checks and refresh both sections — **DONE** | 1h | t001, w1/m682 t004, w1/m684 t001 |
| [t003](done/t003.md) | Retire Manage resources where each of its jobs has a Render home — **DONE** | 45m | t002 |
| [t004](t004.md) | Walk moving resources into an environment on dev-1 and production | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 5h30m**.

## Definition of done

1. Move existing services, from an environment's empty state or its New menu, opens Render's Move Services modal with Render's words, grouping, search, tooltips and counted submit label.
2. Moving resources from several projects lands them in the target section and removes them from their source sections without a reload; a protected-environment refusal is shown per resource.
3. Manage resources is retired, or the README records which job keeps it and why; walked on production at 1440 and 390 px.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): the `Project` chunk's modal ("Move Services", "Move the following services into my", "Search services to move…", "Ungrouped services", "Move service", "Move N services").
- **bex today (checked 2026-11-26):** an environment's Manage resources is a full-replace checklist (`manage-resources-dialog.tsx`), which Render has no counterpart for.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** gathering existing resources into an environment works as on Render, from the places Render offers it.
- **Why now:** w1/m682's empty state and w1/m684's New menu both offer Move existing services; this gives them Render's destination.
- **Render parity task:** included (t005): dashboard UI over the existing membership operations.

## What was built (2026-11-29)

Render's entry chunk is still the one the Source names (`index-D5V4ZgbE.js`, checked 2026-11-29). Two facts from it correct t001's context: the `From <project> / <env>` tooltip is on each **chosen chip**, not on the options, and the server can refuse the move because of linked env groups ([w1/191](../../191.md)).

- **The modal** (`move-services-dialog.tsx`, `move-services-select.tsx`) opens from the empty state and the New menu. [project-environments.md](../../../../docs/render-artifacts/project-environments.md) records Render's modal and bex's differences.
- **The move** (`use-move-services.ts`) uses bex's existing `setEnvironment*` writes.
  - It reads where everything is before it writes anything, and writes nothing if that read fails.
  - It writes each kind once per source environment, so a refusal holds back only the resources from that environment. They stay chosen, each with its reason.
  - After a failed write it reads the members again before that kind's next write. Otherwise, the next write could take out what a half-finished one had placed.
  - Reads already in flight settle first, so a late answer cannot bring back the old placement. A last read updates both sections and settles any write whose answer was lost.

## t003: where each job of Manage resources went

| Job | Where it is now |
| --- | --- |
| Bring in a service, Postgres, Key Value or sandbox group | The modal |
| Bring in a project-only resource (w1/176) | The modal, which lists it under its project as `Unassigned` |
| Take out a service, Postgres or Key Value | Its row's Move to project (another project, or Remove from project), or the toolbar's Move |
| Take out a sandbox group | **This had no home.** A sandbox group has no row menu, and the toolbar's Move offered only the project's other environments. So the toolbar's Move now offers the workspace too, as Render's does on a project's page. It takes every selected kind out of the environment, and services, Postgres and Key Value out of the project. An env group becomes the workspace's. |
| Take a service, Postgres or Key Value out of its environment but keep it in the project | **Nothing in the dashboard does this now.** Unchecking it in Manage resources did. Render has no such state, and w1/176 asks what bex should do with it. REST's `PUT …-links`, GraphQL's `setEnvironment*` and MCP's `update_environment` still can. |
| Move an env group in or out | Its own page (Manage, then Move group), as on Render. Its checkbox on the project page still works with the toolbar's Move (w1/177). |

So the dialog, its checklist and its strings are gone. The toolbar's workspace item is the second half of w22/031. That note's first half is still open: the Overview's list of ungrouped sandbox groups.

## Walks (t004)

- **Local, 2026-11-29, on the final code before its last rebases** (the upstream commits they brought in share no file with it)**:** `yarn local-bex` on Scale and the dashboard's dev server, in Chromium at 1440 and 390 px, instead of `dev-1` (a dashboard-only change). The stub has a second project (Tools, with Ops and an empty environment). It now moves resources between projects as bex-api does, has a sandbox group, and puts its seeded env group in Production. Before, that group read as the workspace's, so the linked-group confirmation never came up.
  - **DoD 1.** The modal opened from the empty state and from the New menu, with the search focused. The list had `Ungrouped services` first, then each project with each resource's environment. Choosing kept the list open and took the resource out of it. `eden v2` found `eden-cms-v2`, and `zzz` read `No services matching "zzz"`. The button went from `Move service` (disabled) to `Move service` and `Move 4 services`, and Backspace took the last chip back. The chips said `From Tools / Ops`, `From storefront / Production` and `Ungrouped`. Escape closed only the list, a click outside did not close the modal, and the list scrolled under the wheel while the window could not scroll. After Cancel, Close or Escape the page took clicks again (checked at 1440).
  - **DoD 2.** Four resources moved at once: one from this project, one from the storefront project, and two from no project (one a sandbox group). The linked env group was asked about first, and Cancel wrote nothing. The target went from `All (0)` to `All (4)` and Ops to `Ops is empty`, with one page load in all. At 1440, storefront's Production no longer had its service, opened through links alone. The toast was `Moved 4 services into the Empty environment of Tools.`, with Tools linked.
  - **DoD 3.** Move to the workspace took a service, a Postgres and a sandbox group out of Tools (`Moved 3 services out of Tools.`). None appeared under Unassigned.
  - **Simulated answers, so not real refusals.** bex-api's protected-environment refusal was simulated in the browser; the stub has one role. The refused resource kept its chip and its reason, the other two moved, and the focus went back to the search. A failed first read wrote nothing. A write whose answer was dropped still counted once the read afterwards found it. Roles are covered by component tests: a Developer in a protected environment, a Viewer, and a non-Admin leaving an isolated one.
  - **Languages:** in all eight at both widths, the field, the list, the chips and the buttons fit, and nothing scrolled sideways (16 of 16).
  - **Frames:** the project page's loading frames are unchanged. Opened with no hover and `Project` held, or after a hover, with `Environments` held both ways, all eight languages at both widths matched (32 of 32). Only the accepted 24 px protected line differed. Every read was confirmed held, nothing moved after the page mounted, and the window could not scroll. w1/m682's re-check can expect what it already says. The settings page's frame, which w1/m683's re-check measures, was not measured here. This change edits none of that page's own files. In the table it shares (`resource-table.tsx`), only the name link moved to its own component, with the same classes and markup. So that re-check can expect the same too.
- **Found by `/simplify`'s reviews, each reproduced by a failing test and then fixed:**
  - Enter could choose a resource while the list still showed its placeholders.
  - Try again brought the list back, but not the linked-group check, so a service still could not move until the modal was reopened.
  - Moving a sandbox group to the workspace with a lost answer read as a failure.
  - The search stayed marked invalid after its refused chips were removed.
- **Tests:** the modal, the move and Move to the workspace are tested with the real panel and cache over a fake server that keeps bex-api's placement rules. 35 deliberate breaks of the final code, made one at a time in a copy, were all caught. They include the four bugs above.

## Production (t004 step 2)

Once a pin carries the commit, as the QA user in `bex-canary`, on disposable fixtures only. Record the pin before and after each sweep, and load pages one at a time. Stop at the first `429`, and do not count that run.

1. Create two projects (disposable). Give the first two environments and the second one, with a free web service in the first project, a free Key Value in the second, and one free service in neither. Add a sandbox group only if the workspace has room for one. Keep every id.
2. **DoD 1** at 1440 and 390 px, from the empty state and from the New menu: the words, the grouping and order, the search, the chips' tooltips, the counted button, Escape and a click outside.
3. **DoD 2** at 1440 and 390 px: move this run's three resources into one environment in a single move, and check the selection before confirming. Both sections change without a reload, the server agrees, and the other project no longer has its resource. Then the refusal. The QA user is an Admin there, so its answer has to be simulated in the browser, and that is not a production result.
4. **DoD 3:** Manage resources is gone. Move to the workspace takes this run's own resources out of the project.
5. Delete every fixture by its recorded id, after checking its name. Leave the account's language in English, log out and confirm it. Then run t008.

## Parked (2026-11-29)

**Gate:** pin must carry `e2cd0ab5b2`. When this was parked, production's newest pin was `9444905dee6d` (`d708149620`), which does not carry it. Nothing is needed from the user. Then a worker runs [Production](#production-t004-step-2) and t008. Local and simulated results are labelled as such in [Walks](#walks-t004). None of them counts as a production result.
