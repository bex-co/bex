# w2 · m812 — Protected-environment Admin enforcement & ACL-mutation parity across env groups, Blueprints, and project creation

**Worker:** worker2 **Goal:** enforce Render's protected-environment Admin boundary (`PROTECTED_ENVIRONMENT_ADMIN_REQUIRED`) uniformly across workspace-scoped env-group create/delete, Blueprint generate/export, and member-authenticated ad-hoc Blueprint deploys; eliminate the cross-tenant `resolveForCreate` existence oracle; and harden environment ACL/protection mutations (including inline `POST /v1/projects`) with uncached `AuthorizeFreshOn` and `AuthorizeExportClass`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Enforce protected-environment Admin checks in `envgroups.Service.CreateEnvGroup` (`prepareCreateServices`) and `DeleteEnvGroup` (across `g.ServiceLinks`) (`w31/161`) — **DONE** | 1h | — |
| [t002](done/t002.md) | Enforce protected-environment Admin checks in `apps.Service.GenerateBlueprint` and `envgroups.Service.ExportEnvGroup`, and fail closed on `ListEnvVarNames` errors (`w31/209`) — **DONE** | 1h | — |
| [t003](done/t003.md) | Close protected-environment Admin bypasses and pre-refusal partial writes in ad-hoc Blueprint `DeployStack` (`updateStackService`, `patchChangedStackService`, `applyDatabase`, `applyKeyValue`, `ApplyEnvGroup`, `LinkEnvGroup`) (`w31/220`) — **DONE** | 1h 30m | t001 |
| [t004](done/t004.md) | Normalize foreign-workspace lookups to `404` in `environments.Service.resolveForCreate` and harden environment ACL mutations (`environments.Service.{Create,CreateWithACL,Update,SetACL,Delete}`, `projects.Service.CreateWithEnvironments`) with `AuthorizeFreshOn`, `AuthorizeExportClass` / `OpClassMint`, and authz-before-validation (`w31/195`, `w31/276`, `w31/449`, environment halves of `w34-routine/233` and `w34-routine/234`) — **DONE** | 1h | — |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 5h55m**.

## Definition of done

- A non-Admin Developer receives `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` across REST, GraphQL, and MCP when attempting to:
  1. create or delete a workspace-scoped env group linked to a service in a protected environment (`CreateEnvGroup` / `DeleteEnvGroup`);
  2. generate or export a Blueprint or env group referencing a protected service or protected env group (`GenerateBlueprint` / `ExportEnvGroup`), and a `ListEnvVarNames` error returns `503` instead of a stripped `200` manifest;
  3. run a member-authenticated ad-hoc Blueprint deploy (`DeployStack` / `POST /v1/blueprints/deploy` / MCP `deploy`) that mutates protected env vars, maintenance mode, datastore access control, or linked env groups — with zero partial CR/store writes on refusal (while automated push auto-sync with `core.WithBlueprintSync` keeps working).
- Passing another tenant's `evm-…` ID to `environments.Service.resolveForCreate` returns `404` (indistinguishable from a nonexistent ID) across service, Postgres, Key Value, env-group, and Blueprint create/recover paths.
- All environment security-policy mutations — `environments.Service.{Create,CreateWithACL,Update,SetACL,Delete}` and inline ACL-bearing environments on `projects.Service.CreateWithEnvironments` (`POST /v1/projects`) — authorize before input validation and enforce uncached `AuthorizeFreshOn` and `AuthorizeExportClass` (`OpClassMint`), blocking delegated third-party `bex.write` OAuth tokens.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-06), verified at `HEAD` `d446abdd13`; promotes and absorbs [w31/161](../../../w31/done/161.md), [w31/195](../../../w31/done/195.md), [w31/209](../../../w31/done/209.md), [w31/220](../../../w31/done/220.md), [w31/276](../../../w31/done/276.md), and [w31/449](../../../w31/done/449.md), and covers the `environments`-package halves of [w34-routine/233](../../../w34-routine/done/233.md) and [w34-routine/234](../../../w34-routine/done/234.md) (those two notes remain open for their non-environment halves).
- **Goal linkage:** ADR008 § Render parity first ([docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) § Projects & environments), [docs/ADR032-environments.md](../../../../docs/ADR032-environments.md#protected-environments-follow-renders-role-rule-w8-routine187-2026-10-22), and [docs/ADR012-auth.md](../../../../docs/ADR012-auth.md).
- **Expected outcome:** Render's protected-environment Admin rule and security-policy authorization hold uniformly across every direct and indirect API path, with zero cross-tenant environment enumeration oracle.
- **Why now:** Direct protected-environment verbs were tightened in `w4/m594` and `w8-routine/187`, leaving these indirect env-group, Blueprint, and inline project-create paths as live authorization bypasses.
- **Render parity:** included — touches REST, GraphQL, and MCP protected-environment enforcement contracts.
