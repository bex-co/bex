# w36 · m922 — A `render.yaml` that ungroups or renames an env group plans and syncs as Render says

**Worker:** worker36 **Goal:** an env group declared under `ungrouped.envVarGroups` leaves its environment on plan and apply, as Render's Blueprint spec says, and a sync of a Blueprint whose env group was renamed outside the file plans the same `update` that validation shows, with the declared-name conflict check run before the manifest is staged. **Status:** todo

## Tasks (in order)

| id              | title                                                                                     | est | depends_on |
| --------------- | ----------------------------------------------------------------------------------------- | --- | ---------- |
| [t001](t001.md) | `ungrouped.envVarGroups` moves an environment-scoped group to workspace scope              | 45m | —          |
| [t002](t002.md) | Sync plans a group renamed outside the file as an `update`, with its conflict check        | 35m | —          |
| [t003](t003.md) | Render parity                                                                             | 20m | t001, t002 |
| [t004](t004.md) | Simplify                                                                                  | 15m | t003       |
| [t005](t005.md) | Test coverage                                                                             | 35m | t003, t004 |
| [t006](t006.md) | Closeout                                                                                  | 10m | t005       |

Six tasks, 160m (2h40m).

## Definition of done

- An existing environment-scoped env group declared under `ungrouped.envVarGroups` validates (MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint`) as an `update` with `changedFields: [{path: "environment", from: "<project> / <environment>", to: "ungrouped"}]`, and `deploy` or a Blueprint sync leaves it at workspace scope. A workspace-scoped group there plans `noop`; a top-level `envVarGroups` entry keeps its current environment; a service and its linked group ungrouped together end with a valid workspace-scoped link; protected-environment Admin exit guards still apply.
- A sync (MCP `sync_blueprint`, REST `POST /v1/blueprints/{id}/sync`, GraphQL, the auto-sync worker) of a Blueprint whose env group was renamed outside the file records `operation: "update"`, the group's `resourceId` and `changedFields: [{path: "name", from: <current>, to: <declared>}]`, matching validation; each detach action appears once; when another group has taken the declared name, the sync refuses before `StageBlueprintManifest` writes the manifest.
- `cd lego/backend && go test ./internal/apps/...` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` 2026-12-09 (environment variables, secret files and environment groups), item 3, re-verified against Render's live docs the same day and filed by `/pmx 1,2,3 to w36`. Absorbs two QA findings, re-checked against `origin/main` `d0603a9f41`:
  - [w34-routine/317](source-317.md): `lego/backend/internal/apps/deploy.go:3154` merges `ungrouped.EnvVarGroups` with `markUngrouped = false`, `parsedEnvGroup` (`:690`) has no `ungrouped` field, `planEnvGroupMove` (`blueprint_state_plan.go:883`) returns early when `grouping == ""`, and the apply queues a move only for a grouping.
  - [w34-routine/305](source-305.md): `prepareSyncManifest` (`apps/blueprint.go:1978`) and `runSync`'s stored-manifest fallback (`:2245`) pass `""` as the Blueprint id to `blueprintActionPlan`, so `renamedBlueprintEnvGroups` (`blueprint_env_group_claims.go:57`) follows no rename.
- **Render evidence (2026-12-09):** [blueprint-spec](https://render.com/docs/blueprint-spec): `ungrouped` "Can contain optional fields `services`, `databases`, and `envVarGroups`" and "Moving a resource definition into this object removes it from its current environment, guaranteeing that it is 'ungrouped'. In contrast, root-level definitions keep their currently assigned environment (if any)." For renames, Render documents no case; t002 restores the behavior [ADR049](../../../docs/ADR049-render-yaml-parity.md) § Env groups renamed outside the file already chose on Render's rule that "the next Blueprint sync _overwrites_" changes that conflict with the file ([infrastructure-as-code](https://render.com/docs/infrastructure-as-code)) and on Render's Blueprint listing its resources by id. That choice is ADR049's recommendation under parity first, not a Render observation.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the Blueprint row of [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** a `render.yaml` written for Render ungroups env groups on bex as it does on Render, and a sync's recorded plan agrees with validation instead of reading `create` for a group it renames back.
- **Why now:** both paths ship wrong plans on every surface today, and 317 can leave a linked service ungrouped while its group stays environment-scoped, a link bex otherwise refuses (`ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`).
- **Collision:** `w33/blocked/m804` also changes `apps/blueprint*.go` (one roll per changed service); this milestone touches the planner's env-group branches only.
- **Render parity task:** included (t003), because Blueprint validate, plan and sync answers change on REST, GraphQL, MCP and the dashboard's sync page.
- **Not in this milestone (checked 2026-12-09, not Render parity):** the `managedBy: "blueprint"` marker after a file drops a variable or on a service no Blueprint manages (w34-routine/548, w34-routine/404). Render's editor marks no variable as Blueprint-managed ([w33/done/016](../../w33/done/016.md)), so they are bex-extension fixes and stay in w34-routine.
