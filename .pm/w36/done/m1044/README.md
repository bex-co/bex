# w36 · m1044 — The permission catalog offers a level only to roles whose keys can use it, without widening `CoversRelation`

**Worker:** worker36 **Goal:** `core.KeyPermissionCatalog` advertises `agents: read` and `git: read` at Developer (`RelCanCreate`, matching their verbs' actual enforcement) without making read-only keys report `can_create` in `CoversRelation`, `create_agent_skill`'s MCP description matches `skills.go`, `sandbox_credentials: write`'s Render-backed Developer-routing / Admin-secrets split is recorded as a documented exception, and a catalog-vs-verb guard test prevents role drift from returning. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Separate creator-grantability relations from `CoversRelation` so `agents: read` and `git: read` require Developer without widening read-only capabilities, and fix `create_agent_skill`'s MCP copy — **DONE** | 50m | — |
| [t002](done/t002.md) | Record `sandbox_credentials: write`'s Render-backed mixed-role split as a documented exception and add a catalog-vs-verb role guard test — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 25m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

6 tasks, 165m (2h45m).

## Definition of done

- `GET /v1/api-keys/permissions`, GraphQL `apiKeyPermissionCatalog`, MCP `list_api_key_permissions`, and the dashboard API key permission picker report `requiredRole: "developer"` (`grantable: false` for Viewer and Contributor; `grantable: true` for Developer and Admin) for `agents: read` and `git: read`, and `CreateAPIKey` / `UpdateAPIKeyPermissions` refuse them for Viewer and Contributor with `403 api_key_permission_above_role`.
- `KeyGrant.CoversRelation(core.RelCanCreate)` remains `false` for keys holding only `agents: read` or `git: read` (read-only keys do not report create capability).
- `create_agent_skill`'s MCP tool description no longer claims every member can read workspace skills while `AgentSkills`/`AgentSkill` enforce `core.RelCanCreate`.
- `core.KeyPermissionCatalog` explicitly documents `sandbox_credentials: write`'s Render-backed Developer-routing / Admin-secrets split beside `projects: read_write`, and `sandbox_credentials_e2e_test.go` stays green.
- A catalog-vs-verb guard test walks every catalog level against the relations its mapped verbs actually check and fails on any unexempted level whose `requiredRole` is weaker than its verbs (re-verifying the pre-fix `agents: read` and `git: read` entries fail it).
- `cd lego/backend && go test ./internal/core/... ./internal/apikeys/... ./internal/agentsessions/... ./internal/github/... ./internal/api/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` (2026-12-10, scoped API keys, item 3), re-verified against `origin/main` `5f66615a4b` and live Render docs on 2026-12-12 and filed by `/pm`. Absorbs two QA findings moved here as evidence:
  - [w34-routine/228](source-228.md): `core/keygrant.go:417,429` still declare `agents: read` (`KeyAgentsView`) and `git: read` (`KeyGitView`) with `rels(RelCanView)` (`requiredRole: "viewer"`), while 22 of 23 `agents.view` verbs check `RelCanOperate` (11 session reads) or `RelCanCreate` (11 automation/skill/secret/repo-environment reads), and all 4 repo reads under `git.view` check `repoReadRelation = RelCanCreate` (`github/service.go:872`); `agentsessions/mcp.go:455` still tells callers `"every member can read them"`.
  - [w34-routine/388](source-388.md): `sandbox_credentials: write` (`core/keygrant.go:308-310`) uses `rels(RelCanCreate)` while Create/Delete/Restore and `domain`/`value` updates require `RelCanManage` and routing-only updates require `RelCanCreate` (`sandbox/credentials.go:307,388-392,542`). Live Render docs confirm this split is Render's own contract, so Developer grantability stays and only the catalog comment (`core/keygrant.go:282-287`) and guard allowlist need to record the exception.
  - Note: the sibling `w34-routine/109` (`agent_secrets: write`) from the 2026-12-10 proposal was already fixed by `w33/m974` t009 (`2ba37b33d0`, `core/keygrant.go:420-425`) and is closed separately in [w34-routine/done/109.md](../../../w34-routine/done/109.md).
- **Render evidence (re-read 2026-12-12):**
  - [render.com/docs/api-keys](https://render.com/docs/api-keys): `"Your member role in the selected workspace determines which permissions you can grant an API key."` Cloud Agents and Git are bex-only areas (`Bex: true`; Devin is the reference for agents), but Render's grantability rule applies across the whole catalog.
  - Render's `cli-reference` and `sandboxes-sdk-python` (recorded in `w22/done/m958/done/t004.md` and live-verified 2026-12-12): `"Creating, deleting, restoring, or changing a secret value or domain requires an admin. Developers can change injection, method/path filters, and enabled state"`, while Render's API-keys table offers a single `Manage sandbox credentials: Write` level.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR018 § Identity: API-key management](../../../../docs/ADR018/identity-workspaces-account.md), [ADR024](../../../../docs/ADR024-members.md#an-api-key-carries-a-chosen-set-of-permissions-w9-routinem496).
- **Expected outcome:** Viewers and Contributors stop minting `agents: read` and `git: read` keys that immediately 403 on nearly every verb they purport to grant, without widening `CoversRelation` for read-only keys, and future catalog-vs-verb role drift is caught in CI.
- **Why now:** `w33/m974` pinned Admin-only verbs (`key_permission_admin_test.go`), leaving Developer/Contributor-gated read levels (`agents: read`, `git: read`) as the remaining role-grantability mismatch on `main`.
- **Render parity task:** included (t003): REST, GraphQL, MCP permission-catalog responses and the dashboard permission picker change for Viewer/Contributor roles.
