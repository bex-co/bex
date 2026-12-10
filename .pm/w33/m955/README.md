# w33 · m955 — Render's sandbox ports API works unmodified from the Render CLI and SDK

**Worker:** worker33 **Goal:** a workspace exposes, hides and lists sandbox ports through Render's own routes, CLI commands and SDK methods, and reads them on the sandbox, with Render's semantics and errors on REST, GraphQL and MCP. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Store each sandbox's exposed ports | 30m | — |
| [t002](t002.md) | Serve Render's four port routes and `exposedPorts` on create and get | 90m | t001, w33/m954/t002 |
| [t003](t003.md) | GraphQL and MCP counterparts | 45m | t002 |
| [t004](t004.md) | Replay with the unmodified Render CLI and SDKs on production | 60m | t003, w33/m954/t010 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Eight tasks, 315m (5h15m).

## Definition of done

On production, in `bex-canary`, with a disposable sandbox:

- `render sandboxes create --expose-ports 8080 --wait`, `render sandboxes ports list`, `ports expose` and `ports hide` (Render CLI at bex's pin, v2.43.0) succeed, and the listed URL serves the sandbox's port 8080.
- The SDKs' `sandboxes.ports.expose/get/list/hide` and `create({exposePorts})` (TypeScript v1.15.0, Python v1.14.0, unmodified) pass in `scripts/render-sdk-compat.sh`. An eleventh port raises `SandboxPortLimitExceededError` with `limit: 10` and `usage: 10`, and `get` of a hidden port raises `SandboxPortNotExposedError`.
- REST, GraphQL and MCP return the same ports, in port order, with the same errors.
- No route answers `SANDBOX_PORTS_UNSUPPORTED` any more; shared filesystems keep their own refusal until w6/m888.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (Render Sandbox exposed ports), item 2, 2026-12-10, verified the same day on `origin/main` `717563c18a`.
  - Render's contract, from `render-oss/sdk` TypeScript v1.15.0 (`src/sandboxes/index.ts`, generated `schema.ts`, `errors.ts`) and [sandboxes-sdk-typescript](https://render.com/docs/sandboxes-sdk-typescript) § Exposed ports (read 2026-12-10):
    - `GET /sandboxes/{sandboxId}/ports` lists `{protocol, port, url}` ordered by port, empty when none;
    - `PUT /sandboxes/{sandboxId}/ports/{port}` exposes a port (1–65535) and returns it, and an already exposed port is returned unchanged; past 10 the error body carries `code: "port_limit_exceeded"`, `limit` and `usage`;
    - `GET /sandboxes/{sandboxId}/ports/{port}` reads one, and an unexposed port raises `SandboxPortNotExposedError`;
    - `DELETE /sandboxes/{sandboxId}/ports/{port}` hides a port, succeeds when it is already hidden, and closes its connections;
    - create takes `exposedPorts: [{protocol: "tcp", port}]`; a sandbox `get` carries `exposedPorts`, and `list` does not.
  - bex answers the four routes `404 SANDBOX_PORTS_UNSUPPORTED` and refuses `exposedPorts` on create (`lego/backend/internal/sandbox/notoffered.go`; `TestPinnedCLIPortsAndSharedFilesystemsAreRefusedByName`). w22/m904's client vocabulary check lists `exposedPorts` as omitted under the same ADR018 row.
  - It absorbs the `exposedPorts` half of w34-routine/431 (the create refusal runs before authorization): the field's validation must run after authorization.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [ADR104 D9](../../../docs/ADR104-sandbox-render-parity.md#d9--the-sdk-is-part-of-the-contract) (the SDK is part of the contract).
- **Expected outcome:** agents using Render's own CLI or SDK can serve an app from a bex sandbox.
- **Why now:** every Render CLI and SDK release since 2026-12-01 ships these calls, and Render's docs now present them as part of public-beta Sandboxes.
- **Render parity:** included. Render's MCP server has no sandbox tools (`render-mcp-tools.json`), so the MCP tools are a bex extension beside bex's other MCP sandbox tools. Render's dashboard has no sandbox-port page, so this milestone adds none.
