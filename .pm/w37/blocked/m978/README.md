# w37 · m978 — GraphQL and MCP deploy calls refuse what REST refuses

**Worker:** worker37 **Goal:** A deploy list or trigger that REST refuses against Render's contract is refused the same way on GraphQL and MCP, instead of being clamped, emptied, or run as a live deploy. **Status:** blocked (t001–t003 and t005–t007 done; t004 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [MCP `list_deploys` and GraphQL `deploys` refuse a `limit` outside 1–100](done/t001.md) — **DONE** | 30m | — |
| t002 | [The shared verbs check `deployMode` and the deploy list's `status` against Render's enums](done/t002.md) — **DONE** | 45m | — |
| t003 | [An explicit empty `clearCache` is refused, not read as omitted](done/t003.md) — **DONE** | 40m | — |
| t004 | [Live check on dev-37](t004.md) | 30m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

## Definition of done

1. On `dev-37`, `list_deploys` (MCP) and `deploys` (GraphQL) with `limit` 0, -1 or 200 answer a named 400, as `GET /v1/services/{id}/deploys` does.
2. `trigger_deploy` (MCP) and `triggerDeploy` (GraphQL) with `deployMode: "deploy-only"`, and a deploy list with `status: ["running"]`, answer a named 400, and no deploy opens.
3. An explicit `clearCache: ""` on MCP `trigger_deploy`, GraphQL `triggerDeploy` and `triggerBuild` answers a 400; an omitted one keeps Render's default `do_not_clear`.
4. `go test ./...` passes in `lego/backend`, with `TestMCPListDeploysPagination` (`deploys/filter_test.go:531`) asserting the refusal instead of the clamp.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 2: the deploy lifecycle), 2026-12-10, item 2, verified against `origin/main@06b29c92cb` the same day. Absorbs w34-routine/526, 545 and 549, and the deploy slices of 530 (its Postgres `version` slice went to [w36/m843](../../../w36/done/m843/README.md)). Each carries a 2026-12-10 scope note.
- **Verified in code:** MCP `list_deploys` turns `limit < 1` into 10 (`lego/backend/internal/deploys/mcp.go:128-129`), and the store clamps above 100 (`store/store.go:3791`); `TestMCPListDeploysPagination` pins both (`deploys/filter_test.go:567-571`). `FilterOf` passes `statuses` through unchecked (`deploys/service.go:548-552`). `validateTrigger` (`:948-1003`) checks only `deploy_only`'s combinations and never refuses an unknown `deployMode`. `mcputil.BoolOrEnum` returns an explicit `""` as if omitted (`mcputil/mcputil.go:178-192`; `NumberOrString` at `:204`), as does GraphQL `triggerDeploy`'s `gqlutil.Str` (`deploys/graphql.go:396`) and `triggerBuild`'s (`deploys/build_sources.go:1028`). A typo such as `"deploy-only"` therefore runs a full build and deploy over MCP or GraphQL.
- **Render:** The pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) gives `limitParam` minimum 1 and maximum 100, and enums for `clearCache` (`clear`, `do_not_clear`), `DeployMode` and `deployStatus`. bex's REST already refuses outside them through the OpenAPI request gate. Render's MCP pin declares `limit` with `mcp.Min(1), mcp.Max(100)` on `list_deploys` and passes it to REST (`render-oss/render-mcp-server@b9c331b`, `pkg/deploy/tools.go`, per w34-routine/526).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters: the same input gets the same answer on every surface); the [ADR018 Deploys](../../../../docs/ADR018/deploys.md) rows.
- **Expected outcome:** An agent's typo over MCP or GraphQL gets the error REST gives instead of a live deploy or a silent empty list.
- **Why now:** `deployMode` and `clearCache` mistakes run production deploys today. w37/m926 settled the same shape for metrics, so the pattern and its tests exist to follow. The clamp's own comment calls it "a deliberate divergence, not drift", with no sign-off in ADR018.
- **Render parity:** Included: MCP and GraphQL deploy verbs, checked against REST and Render's contracts.

## Outcome

- **2026-12-11, `33987a33a9`:** MCP `list_deploys`, GraphQL `deploys` and REST's handler refuse a `limit` outside 1–100 with `limit must be an integer between 1 and 100`, where MCP used to read 0 and -1 as its page of 10 and MCP and GraphQL clamped 200 to 100; `FilterOf` refuses a status outside Render's `deployStatus` enum and `validateTrigger` a `deployMode` outside `DeployMode`, each in the REST gate's words, so `running` no longer answers an empty list and `deploy-only` no longer runs a full build and deploy. An explicit `""` for `clearCache` (MCP `trigger_deploy` and `trigger_build_source_build`, GraphQL `triggerDeploy` and `triggerBuild`, through `mcputil.BoolOrEnum`) or `deployMode` (GraphQL and MCP) is refused instead of read as omitted; omitted keeps `do_not_clear` and `build_and_deploy`. REST's gate answers `create-deploy`'s `deployMode` and `clearCache` and `trigger-build-source-build`'s `clearCache` with the same sentences, so all three surfaces refuse alike (`TestDeployCallsRefuseWhatTheRESTGateRefuses`). Definition of done item 4 holds: `TestMCPListDeploysPagination` asserts the refusal, and the milestone's tests pass.
- **Left:** t004's live check (definition of done items 1–3). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and this host has no kind, kubectl or helm. The check runs on production as the QA user once its pin carries `33987a33a9` (t004), then t008 closes out, closing w34-routine/526, 545 and 549 and recording 530's deploy slices.
