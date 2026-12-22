# w1 · m764 — Every project resource is in one of its environments, as on Render

**Worker:** worker1 **Goal:** no REST, GraphQL, MCP or dashboard write leaves a service, Postgres or Key Value in a project without one of its environments. Production's existing ones are placed, and the project page's `Unassigned` section and the Move Services modal's `Unassigned` group are gone. **Status:** done (2026-12-21; production has no project-only resource)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | An environment's full-list writes and its teardown take what they drop out of the project too — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A project's membership writes refuse a resource that is in none of its environments — **DONE** | 1h30m | — |
| [t003](done/t003.md) | Each row's Move is Render's project and environment menu — **DONE** | 1h30m | — |
| [t004](done/t004.md) | Place production's project-only resources, and keep new ones from appearing — **DONE** | 2h | t001, t002, t003 |
| [t005](done/t005.md) | Retire the `Unassigned` section and group — **DONE** | 1h | t004 |
| [t006](done/t006.md) | Walk every surface on a dev-N stack, then on production — **DONE** | 1h15m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 10h15m**.

## Definition of done

1. **API.** On REST, GraphQL and MCP, with tests on each surface:
   - an environment's full-list writes take a member they drop out of the project too, as `DELETE /v1/environments/{id}/resources` has since w4/714. These are `PUT /v1/environments/{id}/service-links`, `…/database-links` and `…/keyvalue-links`, GraphQL `setEnvironmentServices`, `setEnvironmentDatabases` and `setEnvironmentKeyValues`, and the id lists of MCP `update_environment`;
   - a project's membership writes refuse a resource that is in none of the project's environments, with one coded error and before any write, and still ungroup a member they drop. These are `PUT /v1/projects/{id}/service-links`, `…/database-links` and `…/keyvalue-links`, GraphQL `setProjectServices`, `setProjectDatabases` and `setProjectKeyValues`, and the id lists of MCP `update_project`;
   - no other write leaves one either: an environment's or a project's teardown, or a Postgres recovery.
2. **Dashboard.** Each service, Postgres and Key Value row's Move lists the workspace and each project's environments. Choosing an environment moves the resource into it, and Remove from project ungroups it. Nothing in the dashboard writes a project-only placement.
3. **Production.** A read-only count of project-only resources is taken before the repair (counts only). After the deploy, each one has moved into the first environment of its project, oldest first, that is not protected, isolated or IP-restricted. One whose project has no such environment has left the project. A recount finds zero.
4. **No Unassigned.** The project page has no `Unassigned` section, and `?env=unassigned` lands on the project page. Move Services has no `Unassigned` group, and its strings are gone from all eight locales. The project page's pending frame still matches the ready page at 1440 and 390 px in all eight locales.
5. **Records.** ADR032, ADR018's Projects & environments row and [project-environments.md](../../../../docs/render-artifacts/project-environments.md) say every project resource is in one of its environments, with no `Unassigned` difference left. DoD 1–4 are walked on production.

## Progress (2026-12-04, /loopx w1)

- **Shipped:** the API (t001, t002), the row Move (t003), the repair and the recovery change (t004's code), the `Unassigned` section's removal (t005), the parity record (t007, follow-up [w1/241](../../done/241.md)), the simplify (t008) and the tests (t009).
- **Choices added in this run**, each reported to the user:
  - The projector's datastore placement repair ungroups a datastore whose environment is gone or in another project, instead of keeping its project.
  - Each move the repair makes is a system row in the workspace's audit log (caller `placement-repair`).
  - The row Move is nested submenus that move on the first click, lists the current environment disabled and checked, and has no New project or New environment entries (Render's panel: [w1/241](../../done/241.md)).
- **Production counts (t004):** not taken before the deploy. This checkout has no `.env`, so `scripts/ops/fetch-app-kubeconfig.sh` has no `HCLOUD_TOKEN`, and the run may take one from nowhere else. The before-count is read after the deploy from the repair's own audit rows (t004 § Progress), with the recount.
- **Local walk (t006):** no dev-N stack could start (the mock cluster's API server is down, and this run may not reprovision it). The surfaces were driven in tests; the frames move to the production walk.

## Unblock record and production walk (2026-12-04, pin `ff009a4e12d5`)

- **Source:** verified evidence, `/loopx w1`. The pin gate cleared by itself: `chore(deploy): pin platform images to ff009a4e12d5` (`4278f65466`) carries `a5bae0d13c` (`git merge-base --is-ancestor a5bae0d13c ff009a4e12d5`). It is the first pin that does: `3c628aa47aea` and `5eeb1d06dec8` do not.
- **The deploy.** `deploy.yml` run 47428430591 ran `build` (21:27:52–21:45:30Z) and `deploy` (21:53:16–22:01:03Z), both successful. It was the newest pin at the sign-in (23:35Z) and after the logout (00:23Z). The sign-in page's 11 files, all 299 scripts of the pinned dashboard image (`bex-dashboard@sha256:e4b14cd9…`, amd64 layers) and the 33 files the dashboard walk loaded were byte for byte the image's, and every frame run loaded only the image's files, some of them in no earlier pin. No served script carries `environments.unassignedOption` or `environments.unassignedDescription` in any locale.
- **The repair, as far as the API shows.** bex-api serves the commit: every project membership write below answers `PROJECT_MEMBER_NEEDS_ENVIRONMENT`, which only `a5bae0d13c` has. The repair runs at each bex-api start (`cmd/api/main.go`), so it ran with the 21:53–22:01Z rollout. Its rows cannot be read workspace-wide without the database ([t004](done/t004.md)). In `bex-canary`, which held no project before the walk, the audit log has none: 761 events from 21:00Z to 23:44Z, no row from `placement-repair`. A read-only recount there at 00:19Z found 0 project-only resources among its 3 project members.
- **The walk** ([t006](done/t006.md#production-walk-2026-12-04-pin-ff009a4e12d5)): REST, GraphQL and MCP held in all 63 steps; the dashboard held at 1440 px; at 390 px the moves held but the row Move's projects list opened 50–51 px past the screen's left edge, and the section's loading table was 4–8.5 px shorter than ready in all eight locales. Both are fixed: `3b0321c6d9` (each Move submenu is bounded by the room on its side) and `b2ec9ce8ab` (the loading table's header row stands at the touch height).
- **What remains.**
  - Once a pin carries `b2ec9ce8ab`, nothing is needed from the user: t006's re-check at 390 px (the row Move's submenus on screen, and the section's loading table at its ready height in eight locales) as the QA user in `bex-canary`. Done on pin `34931b9411e2`, below.
  - From the user: `HCLOUD_TOKEN` in this checkout's `.env` for t004's workspace-wide counts (the repair's `placement-repair` rows by verb and first-party workspace, and the recount of `apps` rows and Database and KeyValue CRs, which must be zero). `/unblock w1`.
  - Then t010.

## Unblock record and 390 px re-check (2026-12-05, pin `34931b9411e2`)

- **Source:** verified evidence, `/loopx w1`. The pin gate cleared by itself: `chore(deploy): pin platform images to 34931b9411e2` (`d5946b6034`) carries `b2ec9ce8ab` and `3b0321c6d9` (`git merge-base --is-ancestor`). It is the first pin that does: `ff009a4e12d5` carries neither.
- **The deploy.** `deploy.yml` run 47475877868, on the push of `34931b9411e2`, passed its four test suites, then ran `build` (03:58:15–04:21:09Z) and `deploy` (04:21:16–04:28:52Z), both successful. It was the newest pin at the sign-in (05:01Z) and after the logout (05:28Z). The sign-in page's 11 files and all 297 files of the pinned dashboard image (`bex-dashboard@sha256:fb25de85…`, amd64 layers), 277 of them in no earlier pin, were served byte for byte the image's, and every page of the walk loaded only the image's files. The served bundle carries the Move submenus' bound (`max-w-[min(18rem,var(--radix-dropdown-menu-content-available-width))]`), and no served file carries `environments.unassignedOption` or `environments.unassignedDescription`.
- **The re-check** ([t006](done/t006.md#390-px-re-check-2026-12-05-pin-34931b9411e2)): both defects of the first walk are gone. In all eight locales at 390 px, each kind's row Move kept every submenu on screen, with long project and environment names cut short and the full name in each item's title, and a real move went there and back; the section's loading table was 227 px, its header row 44.5 px, as ready, in all 24 frame runs (eight locales, held, hovered and direct), with no movement after mounting.
- **Found and fixed:** with an 82-character project name the header's name link was 861.5 px wide at 390 px, and the page scroller could be scrolled 487 px sideways in every locale. `96aa1cc6b8` bounds the link by the header's column, so the name is cut short with an ellipsis.
- **What remains.**
  - Once a pin carries `96aa1cc6b8`, nothing is needed from the user: the project page's header at 390 px with a long project name in eight locales, as the QA user in `bex-canary` ([t006 § Next](done/t006.md#next-once-the-pin-carries-96aa1cc6b8)). Then t006 is done. Done on pin `5d12d65a8c7e`, below.
  - From the user, unchanged: `HCLOUD_TOKEN` in this checkout's `.env` for t004's workspace-wide counts. `/unblock w1`.
  - Then t010.

## Unblock record and header check (2026-12-05, pin `5d12d65a8c7e`)

- **Source:** verified evidence, `/loopx w1`. The pin gate cleared by itself: `chore(deploy): pin platform images to 5d12d65a8c7e` (`85273133c8`) carries `96aa1cc6b8` (`git merge-base --is-ancestor 96aa1cc6b8 5d12d65a8c7e`). It is the first pin that does: `34931b9411e2` does not.
- **The deploy.** `deploy.yml` run 47509633786, on the push of `5d12d65a8c7e`, passed its four test suites. It then ran `build` (10:30:16–10:59:18Z) and `deploy` (10:59:24–11:07:15Z), both successful. It was the newest pin at the sign-in (11:45Z) and after the logout (12:06Z).
- **The served files.** The sign-in page's 11 files and all 296 files of the pinned dashboard image (`bex-dashboard@sha256:365770d5…`, amd64 layers), 276 of them in no earlier pin, were served byte for byte the image's. Every page of the walk loaded only the image's files. The served project page bundle carries the bounded name link (`group inline-flex min-w-0 max-w-full items-center gap-2 rounded-md`), and no served file carries the unbounded one.
- **The check** ([t006](done/t006.md#header-check-2026-12-05-pin-5d12d65a8c7e)): the last finding of t006 is gone.
  - In all eight locales at 390 px, held, hovered and direct, an 82-character project name was cut short with an ellipsis. Its link was 16..374 px and its gear 358..374 px, beside it.
  - Neither the page scroller nor the window had sideways room in any frame. The last walk found 487 px.
  - At 1440 px the header is as before.
  - The project page's loading frames still match the ready page in all 48 runs (1440 and 390 px), with the section's loading table at its ready height and no movement after mounting. One direct load's first frame drew the table only in part while the document was still arriving; three repeats did not ([t006](done/t006.md#header-check-2026-12-05-pin-5d12d65a8c7e)).
  - t006 is done.
- **What remains.**
  - From the user, unchanged: `HCLOUD_TOKEN` in this checkout's `.env` for t004's workspace-wide counts. These are the repair's `placement-repair` rows by verb and first-party workspace, and the recount of `apps` rows and Database and KeyValue CRs, which must be zero. Run `/unblock w1`.
  - Then t010.

## Unblock record and production counts (2026-12-21)

- **Source:** verified evidence, `/loopx w1`. `HCLOUD_TOKEN` is now in this checkout's `.env`. `scripts/ops/fetch-app-kubeconfig.sh` fetched the app cluster's kubeconfig with the control-plane host key pinned, and that reaches both things t004 needs: the control-plane database and the CRs. The kubeconfig was deleted after the reads.
- **How it was read.** SQL ran in a read-only session on `bex-db`'s replica, the CRs through `kubectl get`, at 2026-12-22 01:07Z on pin `96819d121ef8`, which carries `a5bae0d13c`, `b2ec9ce8ab` and `96aa1cc6b8`. The audit log goes back to 2026-09-23, so the repair's rows are all inside it.
- **Before, from the repair's own rows** (`audit_events`, `caller = 'placement-repair'`): 8 resources, all in bex's own `bex` workspace and none in another tenant's. They are 4 services (`environments.MoveService`), 3 Postgres (`postgres.Ungroup`) and 1 Key Value (`keyvalue.Ungroup`), settled 2026-12-04 21:59:11–21:59:13Z, inside the deploy's rollout. No later start of bex-api wrote another row. This is what the repair recorded, not a count taken before it.
- **All 8 left their project; none was placed in an environment.** For the 4 services this is checked: their 3 projects had no environment at the time. Each one's only environment was created on 2026-12-05 at 19:46Z, and the workspace's last environment delete was on 2026-11-13. The datastores' rows do not name the project they left, so their case rests on the repair's tests.
- **After:** zero.

  | Kind | Total | In a project | In a project with no environment |
  | --- | --- | --- | --- |
  | Services (`apps` rows) | 38 | 5 | 0 |
  | App CRs | 38 | 5 | 0 |
  | Postgres (Database CRs) | 6 | 4 | 0 |
  | Key Value (KeyValue CRs) | 4 | 2 | 0 |

  No service row's environment belongs to a project other than its own.
- **Definition of done:** 1 and 2 by the walk on `ff009a4e12d5` and the 390 px re-check on `34931b9411e2`, 3 by the counts above, 4 by those walks and the header check on `5d12d65a8c7e`, 5 by the records t007 wrote. t010 closes the milestone.

## Choices made for this milestone (w1/176's triage, 2026-12-04)

w1/176 offered a user decision: give every project-only resource an environment, or sign the `Unassigned` section off in ADR018. Render parity is the top product principle, and AGENTS.md says never to park parity work on an optional decision. So this milestone ships the parity-sufficient choice. Each choice below was reported to the user as a decision, with where to change it.

- **A resource dropped from an environment's full list leaves the project too.**
  - Render: a resource belongs to a project only through one of its environments. Its project page has one section per environment and no other list. The pinned `render-public-api-1.json` gives `service`, `postgres` and `keyValue` an `environmentId` and no `projectId`.
  - w4/714 made Render's own removal route ungroup for that reason.
  - Not taken: keeping the member in the project, which is today's difference, or refusing a list that drops a member.
- **Adding a resource through a project's membership writes is refused unless it is already in one of the project's environments.**
  - Render has no project membership write. A resource joins a project by joining one of its environments: its dashboard's Move picks a project's environment, and its API has `POST /v1/environments/{id}/resources`.
  - The refusal names that route. So the caller picks the environment, and with it the resource's protection, isolation and inbound IP rules.
  - Not taken: placing the resource in the project's first environment. That is filed as the looser variant, [w1/236](../../done/236.md).
- **Production's existing project-only resources go to the first environment of their project, oldest first, that is not protected, isolated or IP-restricted. With none, they leave the project.**
  - Joining such an environment changes neither who may change the resource nor how it is reached. Its pods take the environment's label in place, without a restart (t004 confirms this for each kind).
  - A protected, isolated or IP-restricted environment would change one of those without its owner's say. So a resource whose project has only such environments, or none, is ungrouped instead, which changes nothing about how it runs.
  - Not taken: ungrouping every one, which would take each off its project's page, or moving each into the first environment whatever its settings.

## Where project-only resources come from (checked at `a9678b1595`)

- **An environment's full-list writes.** `lego/backend/internal/environments/service.go` `SetServices`, `SetDatabases` and `SetKeyValues`. The store's `SetEnvironmentServices` (`internal/store/environments.go`) clears only `environment_id` on an app it drops. A dropped Postgres or Key Value goes through `leave`, which keeps `app.bex.co/project-id`. ADR032 § A removal ungroups (w4/714) records this as bex's own.
- **A project's membership writes.** `lego/backend/internal/projects/service.go` `SetServices` and `setResourceMembers`. A named resource outside the project's environments joins the project with none: "A service moved from A/Stage lands as (B, no environment)" (ADR032).
- **The dashboard's row Move.** `dashboard/src/features/projects/components/move-to-project-menu.tsx` and `hooks/use-move-to-project.ts`, on every service, Postgres and Key Value row, call `setProject*`. Moving a resource to another project lands it there in no environment.
- **Teardowns.** `clearEnvironmentMembers` (an environment's or a project's delete) detaches a datastore with `leave` when its deleter is not wired. A service the environment's delete does not delete keeps `project_id` after `environment_id ON DELETE SET NULL`. Production wires both deleters (`internal/api/server.go`), so only tests and dev stacks reach these.
- **Postgres recovery.** `internal/postgres/recovery.go` `inheritBoundary`: recovering a project-only Postgres joins its project with no environment.
- **Not sources.** Service, Postgres and Key Value creates take only `environmentId`; the dashboard's selector creates outside the project when no environment is chosen. Blueprints place resources only under `projects[].environments[]`. Env groups and sandbox groups join no project. Build sources are scoped to a project on Render too (ADR097).
- **Where they show.** `environments-panel.tsx` `UnassignedSection`, `features/environments/lib/sections.ts` `UNASSIGNED_SECTION`, `routes/project.$projectId._overview.tsx` (`?env=unassigned`) and `move-services-select.tsx` (`environments.unassignedOption`).

## Source + Goal linkage

- **Source:** [w1/176](../../done/176.md) (w1/m682 t010, 2026-11-26), triaged 2026-12-04 by `/loopx w1`. w1/m685 t003 left the full-list writes' project-only drop with no control in the dashboard ([w1/m685 § t003](../../done/m685/README.md#t003-where-each-job-of-manage-resources-went)).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's project page has one section per environment and no other list ([project-environments.md](../../../../docs/render-artifacts/project-environments.md)).
- **Expected outcome:** every resource of a project shows in one of its environment sections, on bex as on Render, and no API or MCP caller can put one anywhere else.
- **Why now:** w1/m682, w1/m684 and w1/m685 gave the project page Render's sections, New menu and Move Services. `Unassigned` is the one section Render's page does not have, and the row Move still fills it. Once this ships, w31/309's direct project members (project deletes that ignore them) no longer exist; its build-source half stays.
- **Not duplicated (checked 2026-12-04):** w1/181 (deleting a project's last environment), w8-routine/blocked/086 (bare projects in the CLI's filter), w31/303 (`update_project` and `update_environment` keep earlier writes when a later one fails) and w31/309 touch neighbouring behavior, not project-only placement.
- **Render parity task:** included (t007): REST, GraphQL, MCP and the dashboard all change.
