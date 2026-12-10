# w22 · m939 — Render's sandbox ports API on bex: `exposedPorts` on create, `ports.expose/get/list/hide` and `exposedPorts` on every read, over REST, GraphQL and MCP, driven by the unmodified Render CLI and SDKs

**Worker:** worker22 **Goal:** a bex user following Render's sandbox docs exposes, lists and hides sandbox ports with Render's CLI or SDKs unchanged, and the URLs they get back serve. **Status:** blocked (pin must carry `5cce7315d4`, then t006's SDK walk on production and t010; t001–t005 and t007–t009 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Freeze Render's ports contract from the pinned CLI and SDK generated clients into the sandbox contract fixture — **DONE** | 45m | — |
| [t002](done/t002.md) | Core: the exposed set with Render's validation, idempotency, limit, suspend, restore and terminate rules, authorized and audited — **DONE** | 2h | t001 |
| [t003](done/t003.md) | REST: the four routes and `exposedPorts` on create and every read; retire `SANDBOX_PORTS_UNSUPPORTED` and keep `port_limit_exceeded` through the error-code filter — **DONE** | 1h | t002, w22/m938/t004 |
| [t004](done/t004.md) | GraphQL and MCP: `Sandbox.exposedPorts`, expose and hide mutations, and MCP tools named after the REST verbs — **DONE** | 1h | t002 |
| [t005](done/t005.md) | The unmodified Render CLI v2.43.0: `sandboxes create --expose-ports` and `sandboxes ports list\|expose\|hide` walked on dev-N; checklist rows to `[x]` — **DONE** | 45m | t003 |
| [t006](t006.md) | SDK harness: ports steps in both SDKs, walked on production once the pin carries this milestone | 1h | t003 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t009 |

Total: **10 tasks, ~8h**.

## Definition of done

1. Replays of the frozen contract (four routes, `exposedPorts` on create and reads, the 409 `port_limit_exceeded` body with `limit` and `usage`, 404, 204) pass through the composed server, and `go test ./...` in `lego/backend` passes.
2. GraphQL and MCP give the same validation, limit and idempotency as REST.
3. The unmodified Render CLI v2.43.0 runs `sandboxes create --expose-ports 8080,6080` and `sandboxes ports list|expose|hide` on dev-N, and each URL it prints serves; the checklist rows are `[x]`.
4. Both SDKs pass the new ports steps of `scripts/render-sdk-compat.sh` on production (pin carrying this milestone), including the limit and not-exposed error classes and a restore without ports.
5. ADR018's ports row is ✅, or each remaining drift has a board item.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-10), verified the same day, item 4. ADR018's row "Render sandbox ports at a public URL" ([render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md)) says it "becomes a gap with an owner when Render's docs drop the limitation or its OpenAPI carries the operations". On 2026-12-10 render.com/docs/sandboxes § Beta limitations dropped "Sandboxes do not yet provide public URLs" and its early-access callout now covers only private networking and credential brokering. The other half has not fired: Render's public OpenAPI (sha256 `909eb0a01beb…`, 275 operations) has no ports operation and the changelog has no entry, and the generated SDK client (render-oss/sdk `ede1be76`) still describes `exposedPorts` as "present when the workspace can use sandbox ingress" and its 404 as "the workspace can't use sandbox ingress", while the SDK CHANGELOG's v1.12.0 entries read "Private alpha".
- **Contract:** Render's generated client (render-oss/sdk `typescript/src/generated/schema.ts` at `ede1be76`; CLI v2.43.0 `pkg/client`): `GET /sandboxes/{sandboxId}/ports` → 200 `sandboxExposedPorts` or 404; `GET /sandboxes/{sandboxId}/ports/{port}` → 200 `sandboxExposedPort`, 400 out of range, 404 sandbox unavailable or port not exposed; `PUT …/ports/{port}` → 200, 400, 404, 409 (`sandboxPortLimitError` `{message, code: "port_limit_exceeded", limit, usage}`, or the sandbox errored), 503 (not applied or confirmed); `DELETE …/ports/{port}` → 204; every route takes an optional `ownerId` query. `sandboxExposedPort` is `{protocol: "tcp", port, url}`. A create's `exposedPorts` is a list of `{protocol: "tcp", port}` objects, not integers, and "defaults to none, including when creating a sandbox from a snapshot".
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) D9 (the SDK is part of the contract); [ADR006](../../../../docs/ADR006-bex-api.md)'s one Core, three adapters.
- **Expected outcome:** code written against Render's sandbox ports docs runs on bex unchanged.
- **Why now:** every bex user who follows Render's docs gets `SANDBOX_PORTS_UNSUPPORTED` today, and the CLI and SDKs bex pins already send these calls. It needs w22/m937 (the edge) and w22/m938 (the bounds) first.
- **Render parity task:** included (t007): REST, GraphQL and MCP change, and it re-checks the URL behaviors w22/m937 ships. The dashboard is `—` on both sides: Render's bundle has no sandbox port operation.
