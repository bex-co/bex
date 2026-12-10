# w36 · m922 — A `render.yaml` that ungroups or renames an env group plans and syncs as Render says

**Worker:** worker36 **Goal:** an env group declared under `ungrouped.envVarGroups` leaves its environment on plan and apply, as Render's Blueprint spec says, and a sync of a Blueprint whose env group was renamed outside the file plans the same `update` that validation shows, with the declared-name conflict check run before the manifest is staged. **Status:** done

## Tasks (in order)

| id              | title                                                                                     | est | depends_on |
| --------------- | ----------------------------------------------------------------------------------------- | --- | ---------- |
| [t001](done/t001.md) | `ungrouped.envVarGroups` moves an environment-scoped group to workspace scope — **DONE** | 45m | —          |
| [t002](done/t002.md) | Sync plans a group renamed outside the file as an `update`, with its conflict check — **DONE** | 35m | —          |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003       |
| [t005](done/t005.md) | Test coverage — **DONE** | 35m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005       |

Six tasks, 160m (2h40m).

## Definition of done

- An existing environment-scoped env group declared under `ungrouped.envVarGroups` validates (MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint`) as an `update` with `changedFields: [{path: "environment", from: "<project> / <environment>", to: "ungrouped"}]`, and `deploy` or a Blueprint sync leaves it at workspace scope. A workspace-scoped group there plans `noop`; a top-level `envVarGroups` entry keeps its current environment; a service and its linked group ungrouped together end with a valid workspace-scoped link; protected-environment Admin exit guards still apply.
- A sync (MCP `sync_blueprint`, REST `POST /v1/blueprints/{id}/sync`, GraphQL, the auto-sync worker) of a Blueprint whose env group was renamed outside the file records `operation: "update"`, the group's `resourceId` and `changedFields: [{path: "name", from: <current>, to: <declared>}]`, matching validation; each detach action appears once; when another group has taken the declared name, the sync refuses before `StageBlueprintManifest` writes the manifest.
- `cd lego/backend && go test ./internal/apps/...` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` 2026-12-09 (environment variables, secret files and environment groups), item 3, re-verified against Render's live docs the same day and filed by `/pmx 1,2,3 to w36`. Absorbs two QA findings, re-checked against `origin/main` `d0603a9f41`:
  - [w34-routine/317](source-317.md): `lego/backend/internal/apps/deploy.go:3154` merges `ungrouped.EnvVarGroups` with `markUngrouped = false`, `parsedEnvGroup` (`:690`) has no `ungrouped` field, `planEnvGroupMove` (`blueprint_state_plan.go:883`) returns early when `grouping == ""`, and the apply queues a move only for a grouping.
  - [w34-routine/305](source-305.md): `prepareSyncManifest` (`apps/blueprint.go:1978`) and `runSync`'s stored-manifest fallback (`:2245`) pass `""` as the Blueprint id to `blueprintActionPlan`, so `renamedBlueprintEnvGroups` (`blueprint_env_group_claims.go:57`) follows no rename.
- **Render evidence (2026-12-09):** [blueprint-spec](https://render.com/docs/blueprint-spec): `ungrouped` "Can contain optional fields `services`, `databases`, and `envVarGroups`" and "Moving a resource definition into this object removes it from its current environment, guaranteeing that it is 'ungrouped'. In contrast, root-level definitions keep their currently assigned environment (if any)." For renames, Render documents no case; t002 restores the behavior [ADR049](../../../../docs/ADR049-render-yaml-parity.md) § Env groups renamed outside the file already chose on Render's rule that "the next Blueprint sync _overwrites_" changes that conflict with the file ([infrastructure-as-code](https://render.com/docs/infrastructure-as-code)) and on Render's Blueprint listing its resources by id. That choice is ADR049's recommendation under parity first, not a Render observation.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Blueprint row of [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** a `render.yaml` written for Render ungroups env groups on bex as it does on Render, and a sync's recorded plan agrees with validation instead of reading `create` for a group it renames back.
- **Why now:** both paths ship wrong plans on every surface today, and 317 can leave a linked service ungrouped while its group stays environment-scoped, a link bex otherwise refuses (`ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`).
- **Collision:** `w33/blocked/m804` also changes `apps/blueprint*.go` (one roll per changed service); this milestone touches the planner's env-group branches only.
- **Render parity task:** included (t003), because Blueprint validate, plan and sync answers change on REST, GraphQL, MCP and the dashboard's sync page.
- **Not in this milestone (checked 2026-12-09, not Render parity):** the `managedBy: "blueprint"` marker after a file drops a variable or on a service no Blueprint manages (w34-routine/548, w34-routine/404). Render's editor marks no variable as Blueprint-managed ([w33/done/016](../../../w33/done/016.md)), so they are bex-extension fixes and stay in w34-routine.

## Closeout (2026-12-10)

- **t001:** `ungrouped.envVarGroups` is parsed as ungrouped (`mergeDecls(..., true)`, `parsedEnvGroup.ungrouped`). `planEnvGroupMove` names `environment: <project> / <environment> → ungrouped`, the protected-placement gate and both link guards judge the move, and the apply queues `SetGroupEnvironment(name, "")` after the services move.
- **t002:** `prepareSyncManifest` and `runSync`'s stored-manifest branch plan with `b.ID`. `runSync` no longer appends detach actions, because the plan already lists them.
- **t003:** REST, GraphQL and MCP validate through `ValidateBlueprint`; sync goes through `SyncBlueprint`/`runSync`, and the auto-sync worker also goes through `runSync`. The dashboard sync page renders `changedFields` generically (`dashboard/src/features/blueprints/lib/views.ts`). No drift was found to file. Recorded on ADR018's Blueprint row and in ADR049 (§ A move is a changed field, § Env groups renamed outside the file).
- **t004:** `/simplify` routed the stays-put check through `envMoveToken` and shared `blueprintPlacementDisplayName` with `planMoves`. A sync now reads its detach claims twice (once in the plan, once for the note). That is kept so validation and sync share one plan function.
- **t005:** `blueprint_env_group_ungrouped_test.go` covers five cases: environment-scoped, already workspace-scoped, top-level as a control, a service together with its linked group, and a protected environment. It also covers a linked service left behind. In `blueprint_env_group_rename_test.go`, `TestASyncRecordsTheRenameBackAsValidationPlansIt` covers the manual, stored-manifest and push paths; the file also adds the detach-once and taken-name-keeps-manifest tests. `envgroups/exit_guard_test.go` checks `SetGroupEnvironment(name, "")` out of a protected environment. Each new test except the top-level control fails with t001 or t002 reverted; the detach-once test also fails when only `runSync`'s append is restored. `go test ./...` in `lego/backend` passes.
