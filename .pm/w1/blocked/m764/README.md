# w1 · m764 — Every project resource is in one of its environments, as on Render

**Worker:** worker1 **Goal:** no REST, GraphQL, MCP or dashboard write leaves a service, Postgres or Key Value in a project without one of its environments. Production's existing ones are placed, and the project page's `Unassigned` section and the Move Services modal's `Unassigned` group are gone. **Status:** blocked (pin must carry `a5bae0d13c`, then t004's production counts and t006's production walk; the counts also need `HCLOUD_TOKEN` in this checkout's `.env`. t001–t003, t005 and t007–t009 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | An environment's full-list writes and its teardown take what they drop out of the project too — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A project's membership writes refuse a resource that is in none of its environments — **DONE** | 1h30m | — |
| [t003](done/t003.md) | Each row's Move is Render's project and environment menu — **DONE** | 1h30m | — |
| [t004](t004.md) | Place production's project-only resources, and keep new ones from appearing | 2h | t001, t002, t003 |
| [t005](done/t005.md) | Retire the `Unassigned` section and group — **DONE** | 1h | t004 |
| [t006](t006.md) | Walk every surface on a dev-N stack, then on production | 1h15m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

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

- **Shipped:** the API (t001, t002), the row Move (t003), the repair and the recovery change (t004's code), the `Unassigned` section's removal (t005), the parity record (t007, follow-up [w1/241](../../241.md)), the simplify (t008) and the tests (t009).
- **Choices added in this run**, each reported to the user:
  - The projector's datastore placement repair ungroups a datastore whose environment is gone or in another project, instead of keeping its project.
  - Each move the repair makes is a system row in the workspace's audit log (caller `placement-repair`).
  - The row Move is nested submenus that move on the first click, lists the current environment disabled and checked, and has no New project or New environment entries (Render's panel: [w1/241](../../241.md)).
- **Production counts (t004):** not taken before the deploy. This checkout has no `.env`, so `scripts/fetch-app-kubeconfig.sh` has no `HCLOUD_TOKEN`, and the run may take one from nowhere else. The before-count is read after the deploy from the repair's own audit rows (t004 § Progress), with the recount.
- **Local walk (t006):** no dev-N stack could start (the mock cluster's API server is down, and this run may not reprovision it). The surfaces were driven in tests; the frames move to the production walk.

## Choices made for this milestone (w1/176's triage, 2026-12-04)

w1/176 offered a user decision: give every project-only resource an environment, or sign the `Unassigned` section off in ADR018. Render parity is the top product principle, and AGENTS.md says never to park parity work on an optional decision. So this milestone ships the parity-sufficient choice. Each choice below was reported to the user as a decision, with where to change it.

- **A resource dropped from an environment's full list leaves the project too.**
  - Render: a resource belongs to a project only through one of its environments. Its project page has one section per environment and no other list. The pinned `render-public-api-1.json` gives `service`, `postgres` and `keyValue` an `environmentId` and no `projectId`.
  - w4/714 made Render's own removal route ungroup for that reason.
  - Not taken: keeping the member in the project, which is today's difference, or refusing a list that drops a member.
- **Adding a resource through a project's membership writes is refused unless it is already in one of the project's environments.**
  - Render has no project membership write. A resource joins a project by joining one of its environments: its dashboard's Move picks a project's environment, and its API has `POST /v1/environments/{id}/resources`.
  - The refusal names that route. So the caller picks the environment, and with it the resource's protection, isolation and inbound IP rules.
  - Not taken: placing the resource in the project's first environment. That is filed as the looser variant, [w1/236](../../236.md).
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
- **Not duplicated (checked 2026-12-04):** w1/181 (deleting a project's last environment), w8/blocked/086 (bare projects in the CLI's filter), w31/303 (`update_project` and `update_environment` keep earlier writes when a later one fails) and w31/309 touch neighbouring behavior, not project-only placement.
- **Render parity task:** included (t007): REST, GraphQL, MCP and the dashboard all change.
