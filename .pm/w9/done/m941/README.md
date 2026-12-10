# w9 · m941 — Sandbox ports on every surface: `exposedPorts` at create, and expose, list, get and hide over REST, GraphQL and MCP, as on Render

**Worker:** worker9 **Goal:** Render's sandbox ports contract works on bex in every workspace, backed by [m940](../m940/README.md)'s data path:

- REST serves `GET /v1/sandboxes/{id}/ports` and `GET|PUT|DELETE /v1/sandboxes/{id}/ports/{port}`.
- A create accepts `exposedPorts`, and sandbox reads carry it.
- Errors are Render's: `port_limit_exceeded` with `limit` and `usage`, and `port_not_exposed`.
- GraphQL and MCP offer the same.

**Status:** done (closed 2026-12-10 as a duplicate of [w22/m939](../../../w22/blocked/m939/README.md), with [w22/058](../../../w22/done/058.md) for the ledgers; nothing shipped here, and what w22 does not cover is [152](../../blocked/152.md), [153](../../blocked/153.md) and [154](../../blocked/154.md))

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [REST: the four port routes, `exposedPorts` on create and on reads, and Render's limit and not-exposed errors; the ports refusals go](t001.md) | 1h30m | w9/m940/t003 |
| t002 | [Lifecycle: a snapshot restore carries no ports, resume keeps them, terminate frees them](t002.md) | 40m | t001 |
| t003 | [GraphQL and MCP: `exposedPorts` on sandbox reads and create, expose, list and hide, the same errors and key levels](t003.md) | 1h | t001 |
| t004 | [Ledgers: ADR018's sandbox ports row, ADR104 § Out of scope, the docs-pages rows, the CLI checklist and w9/150's pack rule](t004.md) | 30m | t003 |
| t005 | [Production walk on a disposable `bex-canary` sandbox](t005.md) | 45m | t004, w9/m940/t005 |
| t006 | [Render parity](t006.md) | 30m | t005 |
| t007 | [Simplify](t007.md) | 20m | t006 |
| t008 | [Test coverage](t008.md) | 45m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

## Definition of done

On production, as the QA user in `bex-canary`, with a disposable sandbox:

- A REST create with `exposedPorts: [{port: 8080, protocol: "tcp"}]` returns the sandbox with `exposedPorts[0].url`. With an HTTP and WebSocket echo on `0.0.0.0:8080`, that URL answers both from outside, with no credential.
- The 11th port answers 409 `port_limit_exceeded` with `limit: 10` and `usage: 10`.
- A `GET` of a port that is not exposed answers `port_not_exposed`.
- Hide closes an open WebSocket, the URL then answers 404, and a second Hide succeeds.
- While the sandbox is suspended the URL answers 503 and the sandbox stays suspended; after resume the port is served again.
- A sandbox created from that sandbox's snapshot has no `exposedPorts`.
- REST, GraphQL and MCP return the same `exposedPorts` for the sandbox.
- No surface answers `SANDBOX_PORTS_UNSUPPORTED`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-10; aspect: sandbox public ports), item 2, verified against `origin/main@ab40f51738` before filing.
  - Render's docs as m940 cites them.
  - The pinned Render CLI v2.43.0 client (`ListSandboxPorts`, `RetrieveSandboxPort`, `ExposeSandboxPort`, `HideSandboxPort`; `SandboxExposedPort{port, protocol, url}`; the 409 `SandboxPortLimitError{code: "port_limit_exceeded", limit, usage}`).
  - Render SDK TypeScript v1.15.0 and Python v1.14.0 (`sandboxes.ports.expose/get/list/hide`, `create({exposePorts})` → `Sandbox.exposedPorts`, `SandboxPortLimitExceededError`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). This milestone closes the sandbox ports row of [ADR018 Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md), whose reopening trigger fired when Render's docs dropped the public-URL limitation.
- **Expected outcome:** customers and agents expose ports on bex as Render's docs show, instead of getting `404 SANDBOX_PORTS_UNSUPPORTED` or a 400 on create.
- **Why now:** Render's docs, its CLI, both SDKs and render-oss/skills teach the feature today, and bex refuses it. m940 lays the data path these routes need.
- **Render parity task included:** REST, GraphQL and MCP change.
  - Render's dashboard bundle of 2026-12-09 has no ports UI, so bex's dashboard does not change. t006 re-checks the latest bundle.
  - Render's MCP server has no sandbox tools; bex's sandbox MCP tools are bex's own, and t003 extends them.
- **Collisions:**
  - [w6/m888](../../../w6/blocked/m888/README.md) (shared filesystems, in progress) edits the same create path and `lego/backend/internal/sandbox/notoffered.go`; rebase on whatever it has landed.
  - The ports half of [w34-routine/431](../../../w34-routine/431.md) (refusal before authorization) becomes moot once the refusal goes. t001 authorizes before it validates `exposedPorts`.

## Closure (2026-12-10, `/loopx w9`): duplicate of w22/m939

- **Verdict: duplicate, closed without shipping.** On 2026-12-10 the same `/pm-brainstorm` aspect, sandbox public ports, was filed into w22 (m937–m939, 058 and 059, committed `500b19b924`) and into w9 (m940–m942 and 150). [w22/m939](../../../w22/blocked/m939/README.md) is the open owner of these verbs. Its edge, [w22/m937](../../../w22/blocked/m937/README.md), shipped first in `3450fa6372`, and [m940](../m940/README.md) closed as its duplicate. Two workers building one REST, GraphQL and MCP surface would collide file for file (`notoffered.go`, `rest.go`, `graphql.go`, `mcp.go`, `ports.go`). On `origin/main@4912804363`, `lego/backend/internal/sandbox/notoffered.go:86-99` still answers `SANDBOX_PORTS_UNSUPPORTED`, so w22 has not shipped the verbs yet. It does own each one:

  | m941 task | w22 owner |
  | --- | --- |
  | t001 REST routes, `exposedPorts` on create and reads, `port_limit_exceeded` with `limit` and `usage`, `port_not_exposed`, the refusals go | w22/m939 t002 (validation, limit, idempotency) and t003 (the routes, `SANDBOX_PORTS_UNSUPPORTED` retired, `port_limit_exceeded` through `renderErrorCodes`). Authorize-before-validate is already fixed by w34-routine/431's `1fd7bfffd4`. |
  | t002 lifecycle: restore without ports, resume keeps them, terminate frees them | w22/m939 t002 step 4; the 503 and the resume on the edge shipped in `3450fa6372` |
  | t003 GraphQL and MCP, key levels | w22/m939 t004, and t002 step 5 (Sandboxes write) |
  | t004 ledgers: ADR018, ADR104, docs-pages, CLI checklist | [w22/058](../../../w22/done/058.md), and w22/m939 t005 and t007. **w9/150's pack rule is not covered:** [154](../../blocked/154.md) |
  | t005 production walk | w22/m939 t006 (both SDKs on production: create with ports, list, get, expose, hide, the limit and not-exposed classes, a restore without ports, the URL over HTTP and WebSocket). **The lines it leaves out:** [153](../../blocked/153.md) |
  | t006–t009 parity, simplify, coverage, closeout | w22/m939 t007–t010 |

- **What w22 does not cover, kept as w9 notes:**
  - **execd's port.** w22/m939 t002 validates only 1–65535. The edge never serves `44772` (`lego/backend/internal/sandbox/ports.go:66`), so an expose of it would answer 200 with a URL that always answers 404. t001 asked for a 400, as m940's stash `loopx/w9/m940` did (`SANDBOX_PORT_RESERVED`). Filed as [152](../../blocked/152.md).
  - **The production walk.** w22 checks the suspend 503, Hide closing an open socket, and GraphQL and MCP agreement on dev-N or in tests only. Filed as [153](../../blocked/153.md).
  - **The pack rule.** [w9/150](../150.md) adds a packgen rule saying bex does not offer exposed ports "until w9/m941 (whose t004 removes the rule)". Filed as [154](../../blocked/154.md).
- **Checked and left alone:**
  - t001 said to record no audit event, because Render's `auditLog.event` enum has no port event. w22/m939 t002 writes audit rows, which is safe: `renderEvents` in `lego/backend/internal/audit/service.go` is an allowlist, so a port verb is listed only for `includeBexEvents=true`.
  - [m942](../m942/README.md) depends on t001 and t005 here. Its own worker triages it.
