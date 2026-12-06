# w2 · m813 — Cross-surface `Project` & `Environment` contract parity: `environmentIds`, no-op/audit fidelity, and sandbox-group ungrouping

**Worker:** worker2 **Goal:** expose `environmentIds` consistently on MCP and GraphQL `Project` (matching REST `/v1/projects`), stop refused or no-op project/environment/env-group mutations from polluting workspace audit logs or advancing `updatedAt`, accept `environmentId: null` on MCP `set_sandbox_group_environment`, and gate project-scope reads on `KeyProjectsView`. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Populate `ProjectView.EnvironmentIDs` and expose `environmentIds` consistently across MCP `create_project`/`get_project`/`list_projects`/`update_project` and GraphQL `Project` (`w31/058`) | 1h | — |
| [t002](t002.md) | Add `WithDeferredAllowedWriteAudit` and no-op short-circuits to `projects.Service`, `environments.Service`, and `envgroups.Service` mutations so refused/unchanged calls never bump `updatedAt` or emit bogus `"status": "success"` audit rows (`w31/137`, project/env/envgroup halves of `w34-routine/122`) | 1h | — |
| [t003](t003.md) | Accept `environmentId: null` on MCP `set_sandbox_group_environment` (`*string`) and enforce `RequireKeyGrant(ctx, core.KeyProjectsView)` in `projects.Service.{ProjectLogResources,ProjectScopeResources}` (`w31/023`, `w31/253`) | 45m | — |
| [t004](t004.md) | Render parity | 25m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 20m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, about 4h10m**.

## Definition of done

- REST `/v1/projects`, MCP `create_project`/`get_project`/`list_projects`/`update_project`, and GraphQL `Project` all return the same non-null `environmentIds` list (`[]` when empty, `[evm-…]` when present, including the inline environment created by `create_project(environmentName: ...)`).
- Refused `projects`, `environments`, and `envgroups` write calls (`400`/`403`/`404`) write zero `"status": "success"` rows to workspace audit logs, and re-sending the current name or unchanged membership lists leaves `updatedAt` unchanged and writes zero audit rows across REST, GraphQL, and MCP.
- Calling MCP `set_sandbox_group_environment` with `{"id": "sbg-…", "environmentId": null}` succeeds and ungroups the sandbox group (matching its JSON Schema description, GraphQL `setSandboxGroupEnvironment`, and REST `DELETE /v1/environments/{id}/resources`).
- Scoped API keys without `projects: read` (`KeyProjectsView`) are refused `403 insufficient_token_scope` on `ProjectLogResources` and `ProjectScopeResources`.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass (plus `dashboard` GraphQL schema/typegen checks if `schema.graphql` changed).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-06), verified at `HEAD` `d446abdd13`; promotes and absorbs [w31/023](../../w31/done/023.md), [w31/058](../../w31/done/058.md), [w31/137](../../w31/done/137.md), and [w31/253](../../w31/done/253.md), and covers the `projects`/`environments`/`envgroups` portions of [w34-routine/122](../../w34-routine/122.md) (which remains open for `members.Service.{RevokeInvite,ResendInvite}`).
- **Goal linkage:** ADR008 § Render parity first ([docs/ADR018/deployment-sources-iac.md](../../../docs/ADR018/deployment-sources-iac.md) § Projects & environments) and ADR006 "one Core, three adapters" ([docs/ADR006-bex-api.md](../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** Project reads carry `environmentIds` uniformly across REST, GraphQL, and MCP; audit logs and `updatedAt` stay accurate on refused/no-op calls; sandbox groups ungroup over MCP with `null`; and project-scoped observability lookups enforce `KeyProjectsView`.
- **Why now:** All five drifts are verified live at `d446abdd13`, forcing extra MCP round trips after `create_project(environmentName)`, breaking `set_sandbox_group_environment(null)`, and polluting workspace audit logs.
- **Render parity:** included — touches REST, GraphQL, and MCP `Project`/`Environment` wire shapes, audit fidelity, and sandbox-group placement.
