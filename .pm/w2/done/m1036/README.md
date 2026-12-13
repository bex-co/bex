# w2 · m1036 — Secret file writes refuse a missing or null content on every surface, and MCP's environment patches take `content: null` beside a delete or rename, as REST does

**Worker:** worker2 **Goal:** No REST, GraphQL or MCP write stores an empty secret file because `content` was left out or sent as `null`: the five single-file writes answer 400 with `core.InvalidSecretFileContentInput`, as the environment patch path has since w33/m803. MCP `patch_service_environment` and `patch_env_group_environment` accept `"content": null` beside `delete: true` or `fromName`, as REST and GraphQL do. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/533 and 529 against current code — **DONE** | 15m | — |
| [t002](done/t002.md) | REST single-file secret-file writes refuse a missing or null content — **DONE** | 35m | t001 |
| [t003](done/t003.md) | GraphQL setSecretFile and setEnvGroupSecretFile refuse a missing or null content — **DONE** | 30m | t001 |
| [t004](done/t004.md) | MCP environment patches take content: null beside a delete or rename — **DONE** | 30m | t001 |
| [t005](done/t005.md) | The env-value contract test covers every secret-file write shape — **DONE** | 35m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~3h55m**.

## Definition of done

1. On dev-2, with a service, a build source and an env group each holding a secret file `app.conf`: `PUT /v1/services/{id}/secret-files/app.conf`, `PUT /v1/build-sources/{id}/secret-files/app.conf` and `PUT /v1/env-groups/{id}/secret-files/app.conf` with `{}` and with `{"content": null}` answer 400, and GraphQL `setSecretFile` and `setEnvGroupSecretFile` without `content` and with `content: null` answer the same refusal. Each file reads back unchanged afterwards; `{"content": ""}` keeps the answer t001 recorded.
2. MCP `patch_service_environment` and `patch_env_group_environment` with `{"name": "app.conf", "delete": true, "content": null}` and with `{"name": "new.conf", "fromName": "app.conf", "content": null}` succeed, as the same items do on REST and GraphQL; `tools/list` types `secretFiles[].content` as `["null", "string"]` on both.
3. `TestEnvValueContractAcrossSurfaces` covers every shape above on every surface and fails if any surface reverts.
4. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-12), item 1, filed by `/pm them to w2`. Absorbs [w34-routine/533](../../../w34-routine/533.md) and [529](../../../w34-routine/529.md); each carries a 2026-12-12 scope note.
- **Verified in code (origin/main `7fe1164001`):** `secrets/rest.go:204` and `envgroups/rest.go:236` decode `struct { Content string }` with no presence check; GraphQL `setSecretFile` (`secrets/graphql.go:293`) and `setEnvGroupSecretFile` (`envgroups/graphql.go:448`) read `content` with `gqlutil.Str`, so omitted and `null` become `""`; `secretFileShapes` (`api/env_value_contract_test.go:415`) has no single-file or null-content shape.
- **Render:** the pinned OpenAPI's `add-or-update-secret-file` body does not mark `content` required, so what Render answers to `{}` is unverified. bex's rule from w33/m803 applies (`core/environmentpatch.go:86`): a write carrying no content is refused, never stored as `""`. t006 records it in the ADR018 row as bex's rule, labelled so.
- **ADR018 row:** Secret files in [Environment & config](../../../../docs/ADR018/environment-config.md).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** leaving out `content` (a client bug, or a generated SDK that drops nulls) is a 400 instead of silently emptying a production secret file.
- **Why now:** it is silent data loss on a secret, and w33/m803 fixed the sibling env-var and patch writes but missed these five endpoints and the MCP schema.
- **Render parity task:** included (t006). REST, GraphQL and MCP change; the dashboard's secret-file editor calls the GraphQL mutations.
