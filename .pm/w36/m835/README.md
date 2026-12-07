# w36 · m835 — Build-source environment, secret-file, and scoped API-key / role authorization parity

**Worker:** worker36 **Goal:** Align every build-source environment mutation, image-backed restriction, scoped API-key permission, and workspace-role activity gate across REST, GraphQL, and MCP with Render's contract. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                                                               | est   | depends_on |
| ---- | --------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ---------- |
| t001 | Remove `mcputil.Scoped(s.envScope, …)` from MCP `update_environment_variables` and enforce `RelCanCreate` before refusing `bds-…` / blank IDs       | 45m   | —          |
| t002 | Reject post-create env/secret/group mutations on image-backed build sources and reject `saveMode: "rebuild"` on non-buildable services              | 1h    | t001       |
| t003 | Align scoped API-key grants and `scope_matrix_overrides.go` for build-source CRUD, linking, env/secret/group ops, and `TriggerBuild` fan-out        | 1h30m | t002       |
| t004 | Enforce `core.RelCanViewActivity` on `deploys.Service.{ListBuilds,GetBuild}` and redact `BuildSource.latestBuild` for roles lacking activity access | 40m   | —          |
| t005 | Render parity                                                                                                                                       | 25m   | t003, t004 |
| t006 | Simplify                                                                                                                                            | 20m   | t005       |
| t007 | Test coverage                                                                                                                                       | 35m   | t005, t006 |
| t008 | Closeout                                                                                                                                            | 15m   | t007       |

## Definition of done

- MCP `update_environment_variables` matches `list_environment_variables` and REST `PUT /v1/services/{id}/env-vars`: service-only, authorizes workspace `RelCanCreate` (with deferred allowed-write audit) before refusing trimmed `bds-…` prefixes or blank IDs, never queries `BuildSourceScope` or leaks a `bds-…` existence oracle to `services_env: write`-only keys.
- Image-backed build sources reject post-create env-var, secret-file, and env-group writes across REST, GraphQL, and MCP identically to `CreateBuildSource` without persisting partial links (`link_env_group` included), and `secrets.Service.PatchEnvironment` rejects `saveMode: "rebuild"` on build-source-linked and image-backed services with `400`.
- Scoped API keys face uniform build-source permission checks across REST, GraphQL, and MCP: `buildsources.env.view` / `buildsources.env.set` / `buildsources.manage` on `bds-…` env/secret/group operations; `services.manage`, `buildsources.env.set`, and `envgroups.link` on composite `CreateBuildSource` inputs; `buildsources.manage` on `REST PATCH /v1/services/{id}` with `buildSourceId`; `deploys.run` on `TriggerBuild` (when `serviceScope != "none"`) and `linkBuildSource(deploy: true)`; and `REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}` classified `core.OpClassSensitive`.
- Callers lacking `core.RelCanViewActivity` (Render's `Billing` role) are refused on `ListBuilds` / `GetBuild` and see `latestBuild: null` / omitted on `ListBuildSources` / `GetBuildSource` across REST, GraphQL, and MCP.
- `go test ./internal/secrets/... ./internal/envgroups/... ./internal/apps/... ./internal/deploys/... ./internal/api/...` passes (including `scope_matrix_guard_test.go`).

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Build Sources Render parity) 2026-12-07; absorbs [`w34-routine/047`](../../w34-routine/done/047.md) (reconciled against `1af6bf7388` + `w9/m801`'s service-only policy), [`048`](../../w34-routine/done/048.md), [`051`](../../w34-routine/done/051.md), [`060`](../../w34-routine/done/060.md), [`071`](../../w34-routine/done/071.md), [`076`](../../w34-routine/done/076.md), [`297`](../../w34-routine/done/297.md), [`428`](../../w34-routine/done/428.md), [`480`](../../w34-routine/done/480.md), [`540`](../../w34-routine/done/540.md), and the build-source slice of [`w34-routine/177`](../../w34-routine/177.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and three-adapter authorization consistency (`docs/ADR006-bex-api.md`).
- **Expected outcome:** Eliminates blocker-severity privilege escalations via scoped API keys on build sources and closes REST/GraphQL/MCP behavioral drift on build-source environment writes and activity visibility.
- **Why now:** `w34-routine/060` and `071` are live blocker-severity authorization bypasses on `main`, and `048`/`428`/`480`/`540` cause real MCP/API contradictions on every build-source workspace.
- **Render parity task:** Included (`t005`) because this milestone changes REST, GraphQL, and MCP authorization and environment contracts.
