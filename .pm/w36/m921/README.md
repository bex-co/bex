# w36 · m921 — Scoped API keys see environment names and values only with Render's values permissions

**Worker:** worker36 **Goal:** a scoped API key without Render's values permission learns no environment group variable names, secret-file names or content revision, and no service variable or secret-file names, on any surface, as Render's permission table and its `envGroup` schema say. **Status:** todo

## Tasks (in order)

| id              | title                                                                                         | est | depends_on |
| --------------- | --------------------------------------------------------------------------------------------- | --- | ---------- |
| [t001](t001.md) | Env-group answers omit `envVars`, `secretFiles` and `revision` without `env_group_values: read` | 50m | —          |
| [t002](t002.md) | Service variable and secret-file names need `services_env: read`, Blueprint validation included | 40m | —          |
| [t003](t003.md) | Render parity                                                                                 | 20m | t001, t002 |
| [t004](t004.md) | Simplify                                                                                      | 15m | t003       |
| [t005](t005.md) | Test coverage                                                                                 | 30m | t003, t004 |
| [t006](t006.md) | Closeout                                                                                      | 10m | t005       |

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
- **Render evidence (2026-12-09):** [render.com/docs/api-keys](https://render.com/docs/api-keys) lists "View environment group variable and secret file values" apart from "View environment groups", and "View environment variables and secret files" apart from the service rows. Render's pinned `envGroup` schema (`lego/backend/internal/api/openapi/render-public-api-1.json`) says of `envVars` and `secretFiles`: "Omitted if the caller doesn't have the permission to read the environment group's secret values." Render serves no MCP env-group tool and no public GraphQL; bex's own surfaces take Render's permission for the same capability (w9/m496, [ADR018 § Identity: API-key management](../../../docs/ADR018/identity-workspaces-account.md)).
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and one Core behind three adapters ([ADR006](../../../docs/ADR006-bex-api.md)); the ledger rows [Environment groups and Env vars](../../../docs/ADR018/environment-config.md) read ✅ on every surface.
- **Expected outcome:** a fine-grained key scoped away from values learns no variable or secret-file name through MCP, GraphQL or a REST write answer, as it already cannot through REST reads.
- **Why now:** Render's fine-grained keys went GA on 2026-11-18 and bex matched them (w9/m496); every scoped key minted since inherits these three leaks on `main`.
- **Render parity task:** included (t003), because REST, GraphQL and MCP answers change.
- **Not in this milestone (checked 2026-12-09, not Render parity):** fresh authorization on sensitive name reads (w34-routine/215), the `clone_env_group` operation class (w34-routine/210) and `ViewEnvVarValuesEvent` on secret-file reads (w34-routine/417, where Render's event covers "environment variable values … for a service" only). They stay in w34-routine.
