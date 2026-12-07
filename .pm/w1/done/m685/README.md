# w1 · m685 — Moving resources into an environment is Render's Move Services modal

**Worker:** worker1 **Goal:** an environment's Move existing services opens Render's Move Services modal, and bex's Manage resources checklist is retired where Render's controls cover it. **Status:** done (2026-12-01: DoD 1 and 2 walked on production on pin `9765d92f31df`, and DoD 2 and 3 on pin `0b7a51ed161d`, which carries the fix for the one defect the first walk found)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's Move Services modal — **DONE** | 1h45m | w1/m682 t001 |
| [t002](done/t002.md) | Open it from the empty state and the New menu; move with the admin checks and refresh both sections — **DONE** | 1h | t001, w1/m682 t004, w1/m684 t001 |
| [t003](done/t003.md) | Retire Manage resources where each of its jobs has a Render home — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Walk moving resources into an environment on dev-1 and production — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 5h30m**.

## Definition of done

1. Move existing services, from an environment's empty state or its New menu, opens Render's Move Services modal with Render's words, grouping, search, tooltips and counted submit label.
2. Moving resources from several projects lands them in the target section and removes them from their source sections without a reload; a protected-environment refusal is shown per resource.
3. Manage resources is retired, or the README records which job keeps it and why; walked on production at 1440 and 390 px.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine` (2026-11-26), filed to w1 by `/pm` the same day after re-reading Render's dashboard bundle. Render's public dashboard bundle, read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`; chunk hashes change with every Render deploy, so find the code by the strings quoted here): the `Project` chunk's modal ("Move Services", "Move the following services into my", "Search services to move…", "Ungrouped services", "Move service", "Move N services").
- **bex today (checked 2026-11-26):** an environment's Manage resources is a full-replace checklist (`manage-resources-dialog.tsx`), which Render has no counterpart for.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** gathering existing resources into an environment works as on Render, from the places Render offers it.
- **Why now:** w1/m682's empty state and w1/m684's New menu both offer Move existing services; this gives them Render's destination.
- **Render parity task:** included (t005): dashboard UI over the existing membership operations.

## What was built (2026-11-29)

Render's entry chunk is still the one the Source names (`index-D5V4ZgbE.js`, checked 2026-11-29). Two facts from it correct t001's context: the `From <project> / <env>` tooltip is on each **chosen chip**, not on the options, and the server can refuse the move because of linked env groups ([w1/191](../191.md)).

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
- **Production, 2026-11-30 (2026-12-01 03:24–03:39Z), pin `9765d92f31df`: DoD 1 and 2 hold at 1440 and 390 px. DoD 3 holds except for [one defect](#found-by-the-production-walk-and-fixed), now fixed.** Walked as the QA user, an Admin, in `bex-canary` (Scale).
  - **Fixtures (all disposable, all free):** the project `qa-20261130-m685-one`, with a web service in Production and an empty Staging; the project `qa-20261130-m685-two`, with a Key Value and a sandbox group in Ops; and a web service in no project. The workspace's one sandbox group was its default, so this one was not and could be deleted.
  - **One pin.** Every run that counts read the newest pin and checked the page's files against the pinned image, at its start and its end. The pin never changed. (The frame-by-frame run checked the files only at its start, and the focus check only at its end.) On the project page, all 26 files were in the pinned image, and 23 of them were not in the previous pin's.
  - **Only this run's resources.** The walk's browser let a write out only if it was one of the page's own membership writes and every id in it was this run's. It never had to stop one. Each selection was also checked by name before it was submitted.
  - **DoD 1, with nothing written.** Both entries opened the modal, with Render's words, the environment's badge linking to its page in a new tab, and the search focused with its list closed.
    - A click or an arrow key opened the list. Its groups, their order and each resource's environment matched what the server's own data gives: 12 resources in four groups from Staging, and 11 in three from Production, which does not offer its own service.
    - Choosing one took it out of the list, which stayed open. Words of a name and a whole id found their resource, and `zzz-nothing` read `No services matching "zzz-nothing"`. The button went from a disabled `Move service` to `Move service` and, from the empty state, `Move 4 services`. Backspace took the last chip back.
    - With a real hover, the chips said `Ungrouped` and `From <project> / <environment>`.
    - Escape closed only the list, and a click outside changed nothing. Escape, Close and Cancel each closed the modal, the page took clicks again, and the modal opened empty the next time (checked from the empty state). At 1440 px the focus went back to the button that opened it, each of the eight times this was checked.
    - The modal was 576 px wide at 1440 px and 358 px at 390. It and its list fit, and neither the page nor the modal scrolled sideways.
  - **DoD 2, four real moves.** At each width, all four resources went into Staging from its empty state: one from Production, two from the other project, and one from no project. The other three went into Production from its New menu.
    - The toast had Render's words, with the project linked. Both sections changed. The other project, opened through the page's project switcher, read `Ops is empty`. Each run was one page load, and the server agreed. Each kind was written once per source environment, and the sandbox group on its own. Nothing appeared under Unassigned at any moment. (The first run at 1440 px did not watch for that, so it was repeated.)
  - **The refusal, simulated, so not a production result.** At each width, one write was answered in the browser with bex-api's protected-environment code and never sent: the one with the web service. The other two resources really moved. The web service kept its marked chip, its reason was in the error box, and the focus went back to the search. Then, with nothing simulated, the same modal's `Move service` really moved it.
  - **DoD 3.** Manage resources is not on the page, in the New menu or in an environment's ••• menu, and the code at this pin does not name it.
    - The web service's and the Key Value's row menus still have Move, with Remove from project and the other project under it (seen, not clicked). A sandbox group still has no row menu. w3-routine/m721 had changed these menus since the local walk.
    - The toolbar's Move offered `bex-canary`, then `Production`. At each width, moving to `bex-canary` really took out all four (`Moved 4 services out of qa-20261130-m685-one.`). In the end, both sections were empty, nothing was under Unassigned, and the server agreed. In between, the defect below showed.
  - **Not checked:**
    - **Frames.** Neither the definition of done nor the Production steps ask for any. w1/m682 measured the project page's frames, and [w1/m683](../../blocked/m683/README.md) its settings page's frames, on `2b53f15d5bfa`, which carries m685. They were not measured again on this pin. Later commits changed the shared table and its frame (w3-routine/m721).
    - **Languages.** This walk was in English only.
    - **A lost answer, a failed first read and other roles.** For these there is still only the local walk and the tests.
  - **Runs that do not count.** There was no `429` or `AUTH_OVERLOADED`, and the request budget never fell below 485 of 500. Each of these was discarded and redone from the start:
    - **Three script faults, none of them the page's.** In one, the pointer jumped off a chip in a single step, which leaves a Radix tooltip open. In two, Escape was pressed while a tooltip was still fading out, and the tooltip takes that Escape. Once it had gone, one Escape closed the modal.
    - **The first DoD 3 run at 1440 px,** which stopped when it found the defect.
    - **The first refusal run at 390 px.** It should not have started: the reset before it had failed (next point), but the commands did not stop there. That was a mistake in how the walk was run. The run's own check of the starting placement stopped it before it wrote anything. One more reset then ran, on this run's resources only. After that, the steps were chained so that a failure stops them.
  - **One real server error, in a reset between runs.** `setEnvironmentKeyValues` answered `INTERNAL` once and left the Key Value in the target's project but in none of its environments. Putting a datastore in an environment is several separate writes, and a conflicting one is not retried, which fits. That conflict was not confirmed, because production's logs were not read. [w34-routine/329](../../../w34-routine/329.md) covers it.
  - **Clean-up.** The two services, the Key Value, the sandbox group and both projects were deleted by their recorded ids, after checking each name. Those ids and the three environments' now answer not found (`SANDBOX_GROUP_NOT_FOUND` for the sandbox group, `NOT_FOUND` for the rest), and no list shows them. One service that this walk never touched left the workspace during it. The session is logged out: `whoami` answered 200 before and 401 after. The account's language was never changed.

- **Production, 2026-12-01 (2026-12-02 05:31–05:44Z), pin `0b7a51ed161d`: t004 § Next holds at 1440 and 390 px. No Unassigned section appeared at any moment, and DoD 2 and 3 hold.** Walked as the QA user, an Admin, in `bex-canary` (Scale), in English.
  - **Fixtures (all disposable, all free):** the project `qa-20261201-m685-one`, with a web service in Production and an empty Staging; the project `qa-20261201-m685-two`, with a Key Value and a sandbox group in Ops; and a web service in no project. The workspace's one sandbox group was its default, so this one was not and could be deleted.
  - **One pin.** Every run read the newest pin and checked the page's files against the pinned image, at its start and its end. All 28 files were in it, and 25 of them were not in the previous pin's image. The pin stayed `0b7a51ed161d` from the first run to after the clean-up. Writes were fenced as in the first walk: only the page's own membership writes, and only this run's ids, could leave the browser. None had to be stopped. Each selection was checked by name before it was submitted.
  - **How the page was watched.** Each run installed its watch at document start, before the page's own code. A MutationObserver on the whole document recorded every time a section headed `Unassigned` appeared or went, with its time and rows. It applies the same test as the observer that caught the 476 and 579 ms flash on `9765d92f31df`. A per-frame sampler counted the frames painted with such a section. It also recorded each section's position in its scroll container, the run's rows each section listed, and whether a dialog was open. Layout shifts were logged too. A run wrote nothing unless the watch was running. Offline, the watch caught a 500 ms flash and a one-frame (17 ms) flash. The old sequence could not be replayed, because production no longer serves that code. So at each width, a control run showed the watch catching a real `Unassigned` section on this pin: a project-only resource was listed there at mount and left 1.3 s after a real move from Staging's empty state, over 218 to 228 frames.
  - **DoD 3, three sweeps, two runs each.** The page was opened directly in a new browser, so no session answer could be reused. Move to `bex-canary` (the toolbar offered `bex-canary`, then `Production`) took all four resources out of Staging: `Moved 4 services out of qa-20261201-m685-one.` Both sections ended empty, the server agreed, and each run was one page load.
    - The page was watched from document start until the loader's rerun had answered (`/sessions/whoami`) and the network was idle. No `Unassigned` section appeared in any of the 422 to 684 frames of a run, and no row was in two sections.
    - In one run of each pair the session check was not touched. In the other, the browser held it until the page had shown the move, then let the real answer through. The check answered 372 to 1,886 ms after Staging emptied. In that window the old code listed the moved resources under `Unassigned`. In five of the six runs it was longer than the old flash.
  - **DoD 2, one real move from each entry in each sweep.** From Staging's empty state, all four moved in: one from Production, two from the other project and one from no project. From Production's New menu, the other three moved in.
    - The toast had Render's words, with the project linked. Both sections changed. The other project, opened through the page's switcher, read `Ops is empty`. Each run was one page load, and the server agreed.
    - Watched from document start through the visit to the other project: no `Unassigned` section in either project, in 358 to 597 frames a run. The New menu has no Manage resources.
  - **The loading frame, apart from movement after mounting.**
    - **Frame against the finished page.** On a direct load, the first frame painted is the pending frame: 46 skeleton blocks, and `Build Sources` as the only headed section, at 616 px at 1440 and 720 px at 390. The finished page draws both environments in one step. `Build Sources` then sits lower, by however tall the environments' rows are: 900 to 1,040 px at 1440, and 1,092 to 1,256 px at 390. That step's layout shift scored 0.023 to 0.085. That frame is w1/m682's. Its own test, the first section's heading and switcher row at the same height, was not repeated here.
    - **After mounting.** Moving to the workspace took the rows out in two steps (the sandbox group first), and the sections only moved up. At 390 px, Staging grew 52 px as soon as Move was clicked, and shrank when the rows left. That shift followed the click, so it is not scored.
    - **Behind the open modal.** Moving into Staging from its empty state filled Staging as each write answered. Production lost its web service only at the read afterwards. So for 0.9 to 1.7 s at 1440 and 1.2 s at 390, the web service was listed in both sections. That was always behind the open modal, which by design stays open until that read. After it closed, no row was in two sections.
    - The window never scrolled sideways, in any of the twelve DoD runs.
  - **DoD 1 and the simulated refusal were not rerun.** The modal's files (`move-services-dialog.tsx`, `move-services-select.tsx`, `use-move-services.ts`, `move-candidates.ts`) did not change between `9765d92f31df` and `0b7a51ed161d`, so their results stay on `9765d92f31df`. The refusal there was simulated. Both entries still opened the modal and used its search, chips and counted button in the DoD 2 runs above.
  - **Runs that do not count.** There was no `429` or `AUTH_OVERLOADED`, and the request budget never fell below 485 of 500. Each of these was discarded and its sweep redone from the reset:
    - **The first DoD 2 run at 1440 px.** Its watch never started: the observer threw at document start, before the document had a root element. Its own summary then failed. Its move was real and right. The watch now observes the document itself, as the offline test above shows.
    - **The first DoD 2 run at 390 px.** The modal's real `setEnvironmentKeyValues` failed for the Key Value moving in from the other project, between 05:36:30 and 05:36:50Z. The modal stayed open with its refusal. The server had the Key Value in `qa-20261201-m685-one` but in none of its environments. That is the state the first walk's reset left, and it fits [w34-routine/329](../../../w34-routine/329.md): that move is `SetProjectID`, then `SetEnvironmentID`, and neither retries a conflict. The error code was not captured, because the script did not yet record answers. Every later run recorded each failed write with its code and request id, and none failed. The next reset put the Key Value back, and it would have stopped the sweep had it failed.
  - **Not checked:** other languages (English only); w1/m682's own frame test; the Developer and Viewer roles, a lost answer and a failed first read, which still have only the local walk and the tests; and an environment's ••• menu on this pin.
  - **Clean-up.** Both services, the Key Value, the sandbox group and both projects were deleted by their recorded ids, after each name was checked. Those ids and the three environments' now answer not found (`SANDBOX_GROUP_NOT_FOUND` for the sandbox group, `NOT_FOUND` for the rest), and no list shows them. Everything the workspace held before the walk is still there. The session is logged out: `whoami` answered 200 before and 401 after. The account's language was never changed.

## Found by the production walk, and fixed

**Moving resources out of a project briefly listed them under Unassigned.**

- **Seen on pin `9765d92f31df`:** after a real Move to the workspace, the Unassigned section showed the two services and the Key Value that had just left, while the toast said they had moved out. It stayed for 476 ms at 1440 px (347 px tall) and 579 ms at 390 px (411 px tall). An earlier frame-by-frame run at 1440 px had it for 498 ms. It pushed Build Sources down by about 256 px and back. The end state was right, and so was the server.
- **Cause:** the page took its environments' members from the Apollo cache, but the project's own members from its route's loader. The move's last read updated the first at once. The second waited for `router.invalidate()`, which asks for the session again unless the browser did so in the last minute. In the frame-by-frame run, the section went away when that check (`/sessions/whoami`) answered. The local stub had missed it because it answers at once.
- **Fix:** the page takes the project's members from the cache too, with `useProject`, which the sidebar already uses, so there is no new request (the test counts them). One answer now updates both. The name still comes from the loader, because renaming relies on that (w4/m186), and `router.invalidate()` stays, because Project Settings counts the project's resources from the loader.
- **Test:** `project-page-ungroup.test.tsx` runs the real page, its route's real loader, the sections, the toolbar and the cache over the placement server, with the loader's rerun held. It checks what Unassigned lists after every change to the page. It passes with the fix. With only that line reverted, it fails with the list production showed.
- **In a real browser, on the local stub and not production,** at 1440 and 390 px, with the session check held until the page had shown the move: with the fix, Unassigned only ever listed the stub's own two project-only resources. With only that line reverted, it also listed the two that had just moved out, as on production. The layout shift on load was 0.0749 with the fix and 0.0737 without it at 1440 px, and 0.1419 both times at 390 px, on the dev server. There were no page errors.
- **Checks:** `/simplify` found nothing to change. `yarn lint` passed, and so did `yarn test` (13,673 tests), before two comments were reworded. The tests for the changed files passed again after that.
- **On production, pin `0b7a51ed161d` (2026-12-01):** in six real moves to the workspace at 1440 and 390 px, three with the session check held until the page had shown the move, no `Unassigned` section appeared at any moment ([Walks](#walks-t004)).

## Production (t004 step 2)

Once a pin carries the commit, as the QA user in `bex-canary`, on disposable fixtures only. Record the pin before and after each sweep, and load pages one at a time. Stop at the first `429`, and do not count that run.

1. Create two projects (disposable). Give the first two environments and the second one, with a free web service in the first project, a free Key Value in the second, and one free service in neither. Add a sandbox group only if the workspace has room for one. Keep every id.
2. **DoD 1** at 1440 and 390 px, from the empty state and from the New menu: the words, the grouping and order, the search, the chips' tooltips, the counted button, Escape and a click outside.
3. **DoD 2** at 1440 and 390 px: move this run's three resources into one environment in a single move, and check the selection before confirming. Both sections change without a reload, the server agrees, and the other project no longer has its resource. Then the refusal. The QA user is an Admin there, so its answer has to be simulated in the browser, and that is not a production result.
4. **DoD 3:** Manage resources is gone. Move to the workspace takes this run's own resources out of the project.
5. Delete every fixture by its recorded id, after checking its name. Leave the account's language in English, log out and confirm it. Then run t008.

## Parked (2026-11-29)

**Gate:** pin must carry `e2cd0ab5b2`. When this was parked, production's newest pin was `9444905dee6d` (`d708149620`), which does not carry it. Nothing is needed from the user. Then a worker runs [Production](#production-t004-step-2) and t008. Local and simulated results are labelled as such in [Walks](#walks-t004). None of them counts as a production result.

## Unblock (2026-11-30, pin `9765d92f31df`)

- **Affects:** t004 (step 2, the production walk), then t008.
- **Source:** verified evidence.
  - **The pin carries m685.** Production's newest pin, `chore(deploy): pin platform images to 9765d92f31df` (`91246ed09d`, 2026-12-01 00:26:18Z), carries `e2cd0ab5b2` (`git merge-base --is-ancestor e2cd0ab5b2 9765d92f31df` exits 0). So the gate `pin must carry e2cd0ab5b2` holds.
  - **Its `deploy.yml` run (46541380963) deployed it.** The `deploy` job ran, succeeded and finished at 2026-12-01 00:32:31Z, with its dashboard step done at 00:32:27Z. Each run that started after it finished skipped its `deploy` job, although they are all green.
  - **Production serves this pin's dashboard.** The live sign-in page's files were compared with the pinned image (`bex-dashboard@sha256:c8ea1035…`, read from its index digest through its amd64 manifest to its layer). All 11 are in it. Eight of those are not in the previous pin's image (`sha256:f7abea51…`), and none are only there.
- **Changed since m685, on the same pin:** w3-routine/m721 (`df5d5bb5d8`) reworked the shared resource table and its row menus, so the walk covers the toolbar's Move on the new table. w1/m686 (`928c9bd2fc`) changes the create forms and is its own item. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** [Production](#production-t004-step-2) as the QA user in `bex-canary`, every result tied to one pin. Then the fixtures are deleted by id, the session is logged out, and t008 runs.

## Parked again (2026-11-30)

**Gate:** pin must carry `dd1a6cc289`, the fix for [the defect the walk found](#found-by-the-production-walk-and-fixed). Production serves pin `9765d92f31df`, which does not carry it. Nothing is needed from the user. Then a worker runs [t004 § Next](done/t004.md#next-once-a-pin-carries-the-fix) and t008. That walk needs new fixtures, because this walk's are deleted. Until then, the fix has only been checked by its test and on the local stub, and neither is a production result.

## Unblock (2026-12-01, pin `0b7a51ed161d`)

- **Affects:** t004 ([§ Next](done/t004.md#next-once-a-pin-carries-the-fix)), then t008.
- **Source:** verified evidence.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to 0b7a51ed161d` (`40c90a6318`, 2026-12-02 03:32:17Z), carries `dd1a6cc289` (`git merge-base --is-ancestor dd1a6cc289 0b7a51ed161d` exits 0). So the gate `pin must carry dd1a6cc289` holds.
  - **Its `deploy.yml` run (46799865654) deployed it.** The `deploy` job ran and succeeded, rolled the dashboard at 03:38:17Z and finished at 03:38:20Z. The six runs that started after it finished skipped their `build` and `deploy` jobs, although they are all green.
  - **Production serves this pin's dashboard.** The live sign-in page's 11 files are byte for byte the ones in the pinned image (`bex-dashboard@sha256:4104af6e…`, read from its index digest through its amd64 manifest to its last layer). Eight of them are not in the previous pin's image (`sha256:6cbcbc00…`).
- **Changed on the page since `9765d92f31df`:** only `dd1a6cc289`, plus two Key Value recovery states in the table's status sort (w6/m731, `e41a214ab5`). The modal's files (`move-services-dialog.tsx`, `move-services-select.tsx`, `use-move-services.ts`, `move-candidates.ts`) are unchanged, so DoD 1 and the simulated refusal keep their results on `9765d92f31df`, as t004 § Next step 5 says. No decision was needed and none was made.
- **Remaining gates:** none. No user action is needed.
- **Next:** t004 § Next as the QA user in `bex-canary` on new disposable fixtures, every result tied to one pin. Then the fixtures are deleted by id, the session is logged out, and t008 runs.

## Closed (2026-12-01)

The definition of done holds on production. DoD 1 and 2 hold on pin `9765d92f31df`, with the protected refusal simulated. DoD 2 and 3 hold on pin `0b7a51ed161d`, which carries `dd1a6cc289`, with no `Unassigned` section at any moment ([Walks](#walks-t004)). Follow-ups stay open as w1/176, w1/177 and w1/191.
