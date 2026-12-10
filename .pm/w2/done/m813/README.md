# w2 · m813 — Cross-surface `Project` & `Environment` contract parity: `environmentIds`, no-op/audit fidelity, and sandbox-group ungrouping

**Worker:** worker2 **Goal:** expose `environmentIds` consistently on MCP and GraphQL `Project` (matching REST `/v1/projects`), stop refused or no-op project/environment/env-group mutations from polluting workspace audit logs or advancing `updatedAt`, accept `environmentId: null` on MCP `set_sandbox_group_environment`, and gate project-scope reads on `KeyProjectsView`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Populate `ProjectView.EnvironmentIDs` and expose `environmentIds` consistently across MCP `create_project`/`get_project`/`list_projects`/`update_project` and GraphQL `Project` (`w31/058`) — **DONE** | 1h | — |
| [t002](done/t002.md) | Add `WithDeferredAllowedWriteAudit` and no-op short-circuits to `projects.Service`, `environments.Service`, and `envgroups.Service` mutations so refused/unchanged calls never bump `updatedAt` or emit bogus `"status": "success"` audit rows (`w31/137`, project/env/envgroup halves of `w34-routine/122`) — **DONE** | 1h | — |
| [t003](done/t003.md) | Accept `environmentId: null` on MCP `set_sandbox_group_environment` (`*string`) and enforce `RequireKeyGrant(ctx, core.KeyProjectsView)` in `projects.Service.{ProjectLogResources,ProjectScopeResources}` (`w31/023`, `w31/253`) — **DONE** | 45m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 4h10m**.

## Definition of done

- REST `/v1/projects`, MCP `create_project`/`get_project`/`list_projects`/`update_project`, and GraphQL `Project` all return the same non-null `environmentIds` list (`[]` when empty, `[evm-…]` when present, including the inline environment created by `create_project(environmentName: ...)`).
- Refused `projects`, `environments`, and `envgroups` write calls (`400`/`403`/`404`) write zero `"status": "success"` rows to workspace audit logs, and re-sending the current name or unchanged membership lists leaves `updatedAt` unchanged and writes zero audit rows across REST, GraphQL, and MCP.
- Calling MCP `set_sandbox_group_environment` with `{"id": "sbg-…", "environmentId": null}` succeeds and ungroups the sandbox group (matching its JSON Schema description, GraphQL `setSandboxGroupEnvironment`, and REST `DELETE /v1/environments/{id}/resources`).
- Scoped API keys without `projects: read` (`KeyProjectsView`) are refused `403 insufficient_token_scope` on `ProjectLogResources` and `ProjectScopeResources`.
- `cd lego/backend && go test ./...` and `cd lego/operator && make lint` pass (plus `dashboard` GraphQL schema/typegen checks if `schema.graphql` changed).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-06), verified at `HEAD` `d446abdd13`; promotes and absorbs [w31/023](../../../w31/done/023.md), [w31/058](../../../w31/done/058.md), [w31/137](../../../w31/done/137.md), and [w31/253](../../../w31/done/253.md), and covers the `projects`/`environments`/`envgroups` portions of [w34-routine/122](../../../w34-routine/done/122.md) (which remains open for `members.Service.{RevokeInvite,ResendInvite}`).
- **Goal linkage:** ADR008 § Render parity first ([docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) § Projects & environments) and ADR006 "one Core, three adapters" ([docs/ADR006-bex-api.md](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** Project reads carry `environmentIds` uniformly across REST, GraphQL, and MCP; audit logs and `updatedAt` stay accurate on refused/no-op calls; sandbox groups ungroup over MCP with `null`; and project-scoped observability lookups enforce `KeyProjectsView`.
- **Why now:** All five drifts are verified live at `d446abdd13`, forcing extra MCP round trips after `create_project(environmentName)`, breaking `set_sandbox_group_environment(null)`, and polluting workspace audit logs.
- **Render parity:** included — touches REST, GraphQL, and MCP `Project`/`Environment` wire shapes, audit fidelity, and sandbox-group placement.

## Status 2026-12-07: implementation complete and gated green 7×, parked on `origin/main` push race

- **Done (stashed in `loopx/w2/m813` in `/Volumes/nvme4tbfish/projects/bex2`, 21 files):**
  - **t001 (`w31/058`):** Added non-null `EnvironmentIDs []string \`json:"environmentIds"\`` to `projects.ProjectView`, populated via `environmentIDsByProject` in `withMembership` and inline inside `createWithEnvironments`; exposed `environmentIds: [String]` on GraphQL `Project` (updated `lego/backend/internal/api/testdata/schema.graphql`), dropped redundant `environmentIDsByProject` lookups in `rest.go` and the `mcpProject` wrapper in `mcp.go` so REST `/v1/projects`, GraphQL `Project`, and MCP `create_project`/`get_project`/`list_projects`/`update_project` return identical `environmentIds`.
  - **t002 (`w31/137` + `projects`/`environments`/`envgroups` halves of `w34-routine/122`):** Authorized write verbs under `core.WithDeferredAllowedWriteAudit` and added no-op short-circuits in `projects.Service.{Rename,SetDatabases,SetKeyValues}`, `store.PGStore.SetProjectServices` (skipping `UPDATE projects SET updated_at = now()` on empty diffs while preserving `ErrNotFound`), `environments.Service.{Rename,Update,applyACLRecorded,setResourceMembers}`, and `envgroups.Service` (`moveGroup`, `DetachEnvironment`, `SetGroupEnvironment`, `RenameEnvGroup`, `DeleteEnvGroup`, `SetEnvGroupVars`, `SetEnvGroupVar`, `SetEnvGroupVarInput`, `DeleteEnvGroupVar`, `SetEnvGroupFile`, `DeleteEnvGroupFile`, `PatchEnvironment`) so refused and unchanged calls leave `updatedAt` untouched and emit zero `"status": "success"` audit rows.
  - **t003 (`w31/023`, `w31/253`):** Typed MCP `set_sandbox_group_environment`'s `EnvironmentID` as `*string` (`nil` → `""`) so explicit `{"environmentId": null}` ungroups identically to omitted/`""` and GraphQL `setSandboxGroupEnvironment`; enforced `RequireKeyGrant(ctx, core.KeyProjectsView)` at the top of `projects.Service.ProjectScopeResources` (covering `ProjectLogResources`), filtered `projectResources` per resource family (`KeyServicesView`/`KeyPostgresView`/`KeyKeyValueView`, fail-closed), and required `{KeyMonitoringMetrics, KeyProjectsView}` on `GQL Query.projectMetrics`.
  - **t004–t006 (Render parity, Simplify, Test coverage):** Updated `docs/ADR018/deployment-sources-iac.md` (`Projects & environments (grouping)` row); added regression tests (`environment_ids_test.go`, `noop_audit_test.go` in `projects` and `environments` including real-PG `TestPGSetProjectServicesNoOpLeavesUpdatedAtUnchanged`, `deferred_audit_test.go` in `envgroups`, `projectscope_test.go`, `groups_surfaces_test.go`, `key_grant_gate_test.go`, and updated `TestProjectMutationsAdvanceUpdatedAt` in `rest_test.go`).
  - **Verification:** `cd lego/backend && go test ./...`, `cd lego/operator && make lint` (0 issues across all 4 modules + deadcode), `cd dashboard && yarn test src/graphql/__tests__/schema-validity.test.ts` (7/7), and `bash scripts/ship-gates.sh origin/main` passed **7 consecutive times**.
- **Why parked:** every push was rejected (`non-fast-forward` / `fetch first`) because concurrent workers pushed to `origin/main` during the ~10-minute real-DB backend `ship-gates.sh` run, and `/land` requires re-running `ship-gates.sh` after every rebase (same gate as `w3-routine/197` and `w6/238`).
- **To resume and land:**
  1. In `/Volumes/nvme4tbfish/projects/bex2`, run `git pull --rebase origin main`, then `git stash pop` the `loopx/w2/m813` stash (21 files under `lego/` and `docs/ADR018/deployment-sources-iac.md`).
  2. Close `w2/m813` (`t001`–`t007` `status: done` → `done/`, move `.pm/w2/blocked/m813/` → `.pm/w2/done/m813/`, check `- [x] **m813**` in `.pm/w2/README.md`, and rewrite inbound links in `.pm/w31/README.md`, `.pm/w31/done/{023,058,137,253}.md`, and `.pm/w34-routine/122.md`).
  3. Commit, run `bash scripts/ship-gates.sh origin/main`, and `git push origin main`.

## Unblock 2026-12-07: the push race is settled by `/land` itself

- **Affected:** `w2/m813` (`t007` and the push of `t001`–`t006`).
- **Source:** verified evidence, no user decision. `d7d6e81843` ("chore(land): cache heavy ship-gate suites across clean rebases and gate before pull", 2026-12-07) makes `/land` run `scripts/ship-gates.sh` before pulling and reuse a heavy suite's passing verdict after a clean rebase that leaves that suite's tracked inputs bit-for-bit identical, so a push no longer has to re-run the ~10-minute real-DB backend suite after every rebase. The parked gate ("`origin/main` to stay quiet for one pre-push gate run") no longer applies.
- **Next:** apply stash `loopx/w2/m813` onto current `main`, resolve it against the 189 commits that landed since its base `e98f54911e`, re-verify, close `t007`, and `/land`. If `/land` still loses the race, park again with the exact gate.

## Closeout 2026-12-07

- The stash applied with two conflicts, both additive: the `Projects & environments (grouping)` row of `docs/ADR018/deployment-sources-iac.md` (kept `w2/m814`'s entry and added this milestone's after it) and `lego/backend/internal/api/key_grant_gate_test.go` (kept main's `w34-routine/043` tests and added `TestProjectMetricsRequiresProjectsViewGrant` after them). Main's own changes to the same services since the base (`w22/044` cascade deletes of sandbox groups, `w34-routine/056` create grants) touch other verbs and merged cleanly.
- Re-verified on main `b475cc27a4`: `go build ./...`, `go test` for `projects`, `environments`, `envgroups`, `sandbox`, `store` and `api`, `cd lego/operator && make lint`, `cd dashboard && yarn test src/graphql/__tests__/schema-validity.test.ts` (7/7), and `/land`'s `scripts/ship-gates.sh` with the real-DB backend suite.
- Every definition-of-done bullet is pinned by a test: `TestProjectEnvironmentIDsConsistentAcrossRESTGraphQLAndMCP` (`environmentIds`), `TestProjectRenameAndMembershipDeferredAuditAndNoOp`, `TestPGSetProjectServicesNoOpLeavesUpdatedAtUnchanged`, `TestEnvironmentRenameUpdateAndMembersDeferredAuditAndNoOp` and `TestEnvGroupMutationsDeferAllowedAuditUntilSuccess` (refused and no-op writes), `TestMCPSetSandboxGroupEnvironmentAcceptsNull` (`environmentId: null`), and `TestProjectScopeResourcesRequiresProjectsViewAndFiltersFamilies` and `TestProjectMetricsRequiresProjectsViewGrant` (`KeyProjectsView`).
