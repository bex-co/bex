# w36 · m921 — Scoped API keys see environment names and values only with Render's values permissions

**Worker:** worker36 **Goal:** a scoped API key without Render's values permission learns no environment group variable names, secret-file names or content revision, and no service variable or secret-file names, on any surface, as Render's permission table and its `envGroup` schema say. **Status:** done

## Tasks (in order)

| id                   | title                                                                                                      | est | depends_on |
| -------------------- | ---------------------------------------------------------------------------------------------------------- | --- | ---------- |
| [t001](done/t001.md) | Env-group answers omit `envVars`, `secretFiles` and `revision` without `env_group_values: read` — **DONE** | 50m | —          |
| [t002](done/t002.md) | Service variable and secret-file names need `services_env: read`, Blueprint validation included — **DONE** | 40m | —          |
| [t003](done/t003.md) | Render parity — **DONE**                                                                                   | 20m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE**                                                                                        | 15m | t003       |
| [t005](done/t005.md) | Test coverage — **DONE**                                                                                   | 30m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE**                                                                                        | 10m | t005       |

Six tasks, 165m (2h45m).

## Definition of done

- A scoped key holding `env_groups: read` or `env_groups: read_write` but not `env_group_values: read` gets the shape REST `GET /v1/env-groups/{id}` already answers it (`envGroupMeta`: no `envVars`, `secretFiles` or `revision`) from REST write answers (`PATCH`/`POST /v1/env-groups…`, clone, environment, secret-file and link routes), MCP `list_env_groups`, `get_env_group`, `create_env_group`, `rename_env_group`, `move_env_group` and `clone_env_group`, and GraphQL `envGroups`, `envGroup`, `createEnvGroup`, `renameEnvGroup`, `moveEnvGroup` and `cloneEnvGroup`. Adding `env_group_values: read`, an all-permission key, an OAuth caller or a dashboard session gets them as today. A key-grant resolver error omits them.
- A scoped key holding `services: read` but not `services_env: read` gets `api_key_permission_denied` (`required: ["services.env.view"]`) for GraphQL `service`/`server`/`services` `envVarKeys` and `secretFileNames`, with no OpenBao read.
- `POST /v1/blueprints/validate`, MCP `validate_bex_yml` and GraphQL `validateBlueprint` answer the same for such a key whether or not an existing service sets a copied variable in its own store, and a Viewer validates without `403`. The apply (`strict`) still refuses an unauthorized copy before any write.
- `cd lego/backend && go test ./internal/envgroups/... ./internal/secrets/... ./internal/apps/... ./internal/api/...` passes, `scope_matrix_guard_test.go` included.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` 2026-12-09 (environment variables, secret files and environment groups), item 1, re-verified against Render's live docs the same day and filed by `/pmx 1,2,3 to w36`. Absorbs three QA findings, each re-checked against `origin/main` `d0603a9f41`:
  - [w34-routine/254](source-254.md): `revealedOne` (`lego/backend/internal/envgroups/render.go:224-231`) returns the full group to a key the grant denies, where `retrieved` (`:138`) returns `envGroupMeta`; MCP (`envgroups/mcp.go`) and GraphQL (`envgroups/graphql.go`) env-group reads never check `core.KeyEnvGroupsValues`.
  - [w34-routine/249](source-249.md): `secrets.Service.EnvVarKeys` (`lego/backend/internal/secrets/service.go:1010`) and `SecretFileNames` (`secrets/files.go:743`) omit `RequireKeyGrant(ctx, envValueKeyGrant(service))`, which their value siblings call, while GraphQL `service`/`server`/`services` need only `KeyServicesView` (`api/key_permission_ops.go`).
  - [w34-routine/403](source-403.md): `secrets.Service.ListEnvVarNames` (`secrets/service.go:1583`) omits the same grant. w4/774 (`1fded88c90`) narrowed the Blueprint caller to copied keys an env group gives, but a refused lookup still fails validate and plan (`apps/deploy.go`, `blueprint_state_plan.go`).
- **Render evidence (2026-12-09):** [render.com/docs/api-keys](https://render.com/docs/api-keys) lists "View environment group variable and secret file values" apart from "View environment groups", and "View environment variables and secret files" apart from the service rows. Render's pinned `envGroup` schema (`lego/backend/internal/api/openapi/render-public-api-1.json`) says of `envVars` and `secretFiles`: "Omitted if the caller doesn't have the permission to read the environment group's secret values." Render serves no MCP env-group tool and no public GraphQL; bex's own surfaces take Render's permission for the same capability (w9-routine/m496, [ADR018 § Identity: API-key management](../../../../docs/ADR018/identity-workspaces-account.md)).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and one Core behind three adapters ([ADR006](../../../../docs/ADR006-bex-api.md)); the ledger rows [Environment groups and Env vars](../../../../docs/ADR018/environment-config.md) read ✅ on every surface.
- **Expected outcome:** a fine-grained key scoped away from values learns no variable or secret-file name through MCP, GraphQL or a REST write answer, as it already cannot through REST reads.
- **Why now:** Render's fine-grained keys went GA on 2026-11-18 and bex matched them (w9-routine/m496); every scoped key minted since inherits these three leaks on `main`.
- **Render parity task:** included (t003), because REST, GraphQL and MCP answers change.
- **Not in this milestone (checked 2026-12-09, not Render parity):** fresh authorization on sensitive name reads (w34-routine/215), the `clone_env_group` operation class (w34-routine/210) and `ViewEnvVarValuesEvent` on secret-file reads (w34-routine/417, where Render's event covers "environment variable values … for a service" only). They stay in w34-routine.

## Closeout (2026-12-10)

- Shipped as the definition of done states, on REST, MCP and GraphQL. A scoped key's withheld GraphQL group answers empty `envVars` and `secretFiles` and an empty `revision` (the shape a group held by a save already shows), while REST and MCP leave the three fields out. A REST write answer in `envGroupMeta` keeps a create's `pendingServiceIds`.
- Beyond the task list: the rollback comparison's `secrets.EnvironmentKeysAccess`, which names a service's changed variable keys, now needs `services_env: read` too, like the Environment page's key read it mirrors.
- The Blueprint apply now refuses a key without `services_env: read` whenever a `fromService.envVarKey` copies a group value from an existing service, whether or not the service's own store sets it. Before, it refused only when the store set it, which told the key that the store had it.
- Drift filed: [w36/006](../006.md), the sparse environment patches' answers still list every name to a values-write-only key.
