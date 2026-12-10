# w9 · m941 — Sandbox ports on every surface: `exposedPorts` at create, and expose, list, get and hide over REST, GraphQL and MCP, as on Render

**Worker:** worker9 **Goal:** Render's sandbox ports contract works on bex in every workspace, backed by [m940](../done/m940/README.md)'s data path:

- REST serves `GET /v1/sandboxes/{id}/ports` and `GET|PUT|DELETE /v1/sandboxes/{id}/ports/{port}`.
- A create accepts `exposedPorts`, and sandbox reads carry it.
- Errors are Render's: `port_limit_exceeded` with `limit` and `usage`, and `port_not_exposed`.
- GraphQL and MCP offer the same.

**Status:** todo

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
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). This milestone closes the sandbox ports row of [ADR018 Render operation omissions](../../../docs/ADR018/render-operation-omissions.md), whose reopening trigger fired when Render's docs dropped the public-URL limitation.
- **Expected outcome:** customers and agents expose ports on bex as Render's docs show, instead of getting `404 SANDBOX_PORTS_UNSUPPORTED` or a 400 on create.
- **Why now:** Render's docs, its CLI, both SDKs and render-oss/skills teach the feature today, and bex refuses it. m940 lays the data path these routes need.
- **Render parity task included:** REST, GraphQL and MCP change.
  - Render's dashboard bundle of 2026-12-09 has no ports UI, so bex's dashboard does not change. t006 re-checks the latest bundle.
  - Render's MCP server has no sandbox tools; bex's sandbox MCP tools are bex's own, and t003 extends them.
- **Collisions:**
  - [w6/m888](../../w6/blocked/m888/README.md) (shared filesystems, in progress) edits the same create path and `lego/backend/internal/sandbox/notoffered.go`; rebase on whatever it has landed.
  - The ports half of [w34-routine/431](../../w34-routine/431.md) (refusal before authorization) becomes moot once the refusal goes. t001 authorizes before it validates `exposedPorts`.
