# w1 · m760 — Rename a sandbox group from its Settings page, as on Render

**Worker:** worker1 **Goal:** a member who can change a sandbox group renames it from the group's Settings page, as Render's group Settings does with `updateSandboxGroupName`, through Render's GraphQL shape `updateSandboxGroup(id, patch: { name })`. A name another live group of the workspace has is refused the way create refuses it, and the dashboard shows Render's "Name already in use" under the field. **Status:** done (2026-12-04: every task done; t005's production walk on pin `5eeb1d06dec8` renamed a disposable group from its Settings page in `bex-canary`, saw a taken name refused with "Name already in use", and deleted both groups by their recorded ids)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api: rename a group, refused on a taken name as create is — **DONE** | 1h | — |
| [t002](done/t002.md) | GraphQL: Render's `updateSandboxGroup(id, patch: { name })` — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Dashboard: the Settings page edits the name in place, in Render's words — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Docs: the ledger row reads matched, and the docs say a group can be renamed — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Verify: locally, and on production in `bex-canary` — **DONE** | 1h30m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h10m**.

## Definition of done

1. GraphQL `updateSandboxGroup(id, ownerId, patch: { name })` renames the group and answers it with its new name; `concurrencyLimit` becomes optional, so the existing `updateSandboxGroup(id, concurrencyLimit)` calls work unchanged, and a call with neither is refused. The name follows create's rule (`validateGroupName`: 1 to 100 characters, no padding, no control characters).
2. A name another live group of the same workspace has is refused exactly as create refuses it: a conflict with code `SANDBOX_GROUP_NAME_TAKEN` and create's message, from the `sandbox_groups_live_name` unique index (migration 0243), so two renames racing to one name cannot both win. A group's own current name, and a name used in another workspace or by a group being deleted, are not taken. A rename to the current name writes nothing.
3. Access is the group update's: `writableGroup` (`can_create` in the group's workspace), the key catalog's `"GQL Mutation.updateSandboxGroup": {core.KeySandboxesGroups}` unchanged since the field is the same, and the group-write rate class. A Viewer, a key without Sandboxes Groups and another workspace's member are refused as the limit update refuses them, and tests cover each.
4. REST `PATCH /v1/sandbox-groups/{id}` and MCP `update_sandbox_group` answer exactly as before: Render's pinned public API takes `concurrencyLimit` alone on the group update, and Render's MCP server has no sandbox group tool.
5. The group's Settings page shows the name as Render's edit-in-place row (label Name, Render's help "A unique name for your sandbox group."), saves a trimmed name, refuses an empty one with "Required" before sending, shows "Name already in use" under the field on `SANDBOX_GROUP_NAME_TAKEN`, and is disabled with its reason for a member who cannot change the group. After a save, every place the dashboard names the group (its sidebar, breadcrumb and page head, the Sandbox Groups list, and a project environment's resource list when the group is in one) shows the new name without a reload. All of it in en, de, es, ja, ko, pt, ru and zh.
6. The Settings page's loading frame matches the ready page with the editable row at 1440 and 390 px in all eight locales, after a hover, with the group's read held and on a direct load; nothing moves after mounting, and the window cannot scroll sideways.
7. The `updateSandboxGroupName` row of [dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md) reads `matched`; [sandbox-groups.md § What bex does](../../../../docs/render-artifacts/sandbox-groups.md#what-bex-does-w1m658) and [ADR018/render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md) no longer say bex serves no rename.
8. `cd lego/backend && go test ./...`, `make lint`, `yarn lint` and `yarn test` pass. Production serves the commits, and the QA user has renamed a disposable group in `bex-canary` from its Settings page, seen a taken name refused there, and deleted the group by its recorded id.

## What Render does

- **The mutation.** Render's public dashboard bundle (read 2026-11-26, and again 2026-12-03 from a crawl kept outside the repository) sends `mutation updateSandboxGroupName($id: String!, $name: String!) { updateSandboxGroup(id: $id, patch: { name: $name }) { id name } }`. The patch type is `SandboxGroupPatchInput`, listed in the bundle's possible-types map. `updateSandboxGroupName` is the operation's name; the field is `updateSandboxGroup`.
- **The Settings page.** Its General section holds a `RowInput` named `name`: label "Name", help "A unique name for your sandbox group.", placeholder "example-agent-sandboxes", the group's name as its value, gated by the group's `permissions.updateSandboxGroup`. The row shows the value with an edit control; editing gives Cancel and "Save changes" ("Saving" while it saves). The form's schema is `name: string().trim().required("Required")`. On save it records "Sandbox Group Settings Updated". A refusal whose GraphQL message matches `/^\s*\*?\s*(?:name:).*\b(?:in use)\b.*$/m` becomes the field error "Name already in use"; any other refusal is rethrown to the form. Below it, the concurrency limit is shown read-only.
- **The public API.** The pinned `lego/backend/internal/api/openapi/render-public-api-1.json` has `PATCH /sandbox-groups/{sandboxGroupId}` (`update-sandbox-group`) with a body of `concurrencyLimit` alone, required; create's `name` is documented "Must be unique within the workspace." Render's SDKs' `update_group` / `updateGroup` and CLI send only the limit (`scripts/render-sdk-compat/scenario.py:322`, `scenario.mjs:161`). Render's MCP server registers no sandbox group tool (`lego/backend/internal/api/openapi/render-mcp-tools.json`, 51 tools).

## bex today

Verified 2026-12-03 on main `1a8a81a141`.

- **Store.** `sandbox_groups` keeps a group's name unique among the workspace's live groups (`sandbox_groups_live_name`, `UNIQUE (workspace_id, name) WHERE deleting_at IS NULL`, migration 0243). `insertSandboxGroup` maps its `23505` to `ErrSandboxGroupNameTaken` (`lego/backend/internal/store/sandbox_groups.go:128-143`). `SetSandboxGroupLimit` (`:243`) is the only group field write besides the default flag and the environment, and it writes even when nothing changes (w34-routine/164).
- **Service.** `CreateGroup` validates with `validateGroupName` and answers `ErrSandboxGroupNameTaken` as a conflict `SANDBOX_GROUP_NAME_TAKEN`, "a sandbox group named %q already exists in this workspace", field `name` (`lego/backend/internal/sandbox/groups.go:302-304`). `UpdateGroup(ctx, id, concurrencyLimit)` (`:385`) goes through `writableGroup` and sets the limit only. Nothing looks a group up by name.
- **Surfaces.** GraphQL `updateSandboxGroup(concurrencyLimit: Int!, id: String!, ownerId: String)`, REST `PATCH /v1/sandbox-groups/{id}` and MCP `update_sandbox_group` all call `UpdateGroup` (`groups_surfaces.go:134`). The key catalog has `"GQL Mutation.updateSandboxGroup": {core.KeySandboxesGroups}` (`lego/backend/internal/api/key_permission_ops.go:350`), the scope matrix `OpClassWrite` (`scope_matrix_ops.go:281`) and the rate limiter `RateClassGroupWrite` (`lego/backend/internal/sandbox/ratelimit.go:171`). `TestGroupBehaviorsAgreeAcrossRESTGraphQLAndMCP` (`groups_surfaces_test.go:512`) holds the three surfaces to the same answers.
- **Dashboard.** `SandboxGroupSettingsPage` (`dashboard/src/features/sandbox-group-pages/components/settings-page.tsx`) shows the name as a read-only `DetailRow` and edits the limit with `UpdateSandboxGroupLimit` (`dashboard/src/features/sandbox-groups/api/sandbox-group-pages.graphql:278`). Its frame is `SandboxGroupSettingsSkeleton` (`group-page-skeletons.tsx:273`). The shared edit-in-place row Render's `RowInput` maps to is `EditableFieldRow` (`dashboard/src/features/services/components/editable-field-row.tsx`), which a database's and a Key Value's name rows use (`database-name-row.tsx`). The create dialog maps `SANDBOX_GROUP_NAME_TAKEN` to an inline refusal (`dashboard/src/features/sandbox-groups/hooks/use-create-sandbox-group.ts:22`).

## Decisions (open to the user; each is reported in the result that ships it)

- **GraphQL only.** The rename goes on GraphQL, Render's dashboard's surface. REST and MCP stay without a name, because Render's public group update takes the limit alone and Render's MCP has no group tool. Alternative: an optional `name` on REST's `PATCH` and MCP's `update_sandbox_group` as bex extensions.
- **Render's field, not a new one.** `updateSandboxGroup` takes Render's `patch: SandboxGroupPatchInput { name }`, and its `concurrencyLimit` argument becomes optional. Alternative: a separate `renameSandboxGroup` mutation, which would need its own key catalog entry with `core.KeySandboxesGroups`.
- **Any group can be renamed, the default included.** Render's Settings gates the field on the update permission alone. Alternative: keep the default group's name fixed.
- **The concurrency limit stays editable on bex's Settings page**, as w1/m658 shipped it, though Render shows it read-only. This milestone does not change it; t006 checks that the difference is recorded.

## Source + Goal linkage

- **Source:** [w1/164](../164.md), found by w1/m658 t010 (2026-11-26). Promoted 2026-12-03 by `/loopx w1`: a store write with the unique-name refusal, Render's GraphQL patch argument with access tests across roles and keys, the Settings page's edit-in-place row and its frame in eight locales, docs and a production walk, more than one sitting.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)), on Render's sandbox group pages ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md), w1/m658).
- **Expected outcome:** someone who named a group badly fixes it from its Settings page, as on Render, instead of recreating the group and its images.
- **Why now:** w1/m658 shipped the Settings page with the name read-only and corrected the ledger's `matched` to `gap` for this; every other operation on the page is served.
- **Render parity task included:** the milestone changes GraphQL and the dashboard; t006 checks that REST and MCP stay Render's shape and the page against Render's bundle.
- **Not duplicated (checked 2026-12-03 across every workstream, open, blocked and done):** no other item renames a sandbox group. [w34-routine/164](../../../w34-routine/done/164.md) asks that a no-op limit update write nothing; this milestone's rename keeps to that for a no-op name and leaves the limit to it.

## Unblock (2026-12-04)

- **Affected:** t005 (its production step), then t009.
- **Source:** verified evidence. Production's newest pin, `chore(deploy): pin platform images to 5eeb1d06dec8` (`02f7425490`), carries `b1dacaa9eb` (`git merge-base --is-ancestor b1dacaa9eb 5eeb1d06dec8` succeeds). Its `deploy.yml` run 47295840636 ran `build` (08:15–08:39Z) and `deploy` (08:43:15–08:50:22Z), both successful; the seven later runs built and deployed nothing. The pinned dashboard image (`bex-dashboard@sha256:25b1c234…`) carries the Settings page's "A unique name for your sandbox group." and "Name already in use".
- **Next:** t005's production check as its step 3 says, in `bex-canary`, then t009. No user decision is open.

## Closeout (2026-12-04)

t005's production walk ran on pin `5eeb1d06dec8` (`b1dacaa9eb`), recorded in [t005](done/t005.md#production-walk-2026-12-04-pin-5eeb1d06dec8). As the QA user in `bex-canary`, a disposable group renamed from its Settings page read its new name in the page head, the sidebar and the Sandbox Groups list without a reload. The other disposable group's name showed "Name already in use" under the field and wrote nothing. Render's `updateSandboxGroupName` text, sent verbatim, renamed a group, answered a no-op without a write and refused a taken name with `SANDBOX_GROUP_NAME_TAKEN`. The Settings frame matched the ready page's General card, the name row included, at 1440 and 390 px, read and editing, and nothing scrolled sideways. The only movement after mounting is the credentials panel's on a group with no credentials, which predates the milestone and is open as [w1/230](../230.md). Both groups were deleted by their recorded ids, and the logout answered 401. The milestone closed (t009).
