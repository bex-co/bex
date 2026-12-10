# w6 · m961 — A running sandbox's ports are exposed, hidden, listed and read as Render's `sandboxes ports` and SDK `ports.*` do

**Worker:** worker6 **Goal:** Render's `render sandboxes ports expose|hide|list` and SDK `ports.expose|hide|get|list` work unchanged against bex in every workspace. They keep Render's idempotency, its 10-port limit, its rule that a change to a suspended sandbox applies at resume, and its rule that hide closes live connections. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Serve `PUT`, `DELETE` and `GET /v1/sandboxes/{id}/ports/{port}` and `GET /v1/sandboxes/{id}/ports`, each as Render's clients expect | 1h30m | w6/m960/t003 |
| [t002](t002.md) | The 11th port answers `port_limit_exceeded`; a change to a suspended sandbox applies at resume; resume keeps ports, terminate drops them | 1h15m | t001 |
| [t003](t003.md) | Hide closes live connections to that URL at once, keep-alive and WebSocket alike | 1h | t001 |
| [t004](t004.md) | Authorization, audit verbs, scoped API keys and the rate-limit class for the ports routes | 45m | t001 |
| [t005](t005.md) | GraphQL and MCP: `exposedPorts` on Sandbox, and expose, hide and list verbs | 1h | t001 |
| [t006](t006.md) | Turn the refused-by-name tests into served-contract tests, add SDK compat scenarios, and walk the ports commands on production | 1h30m | t002, t003, t004, t005 |
| [t007](t007.md) | ADR018 row 18 reads ✅, with ADR104, the CLI checklist and the SDK docs-pages rows matched | 30m | t006 |
| [t008](t008.md) | Render parity | 30m | t007 |
| [t009](t009.md) | Simplify | 20m | t008 |
| [t010](t010.md) | Test coverage | 45m | t008 |
| [t011](t011.md) | Closeout | 10m | t009, t010 |

Total: **11 tasks, ~9h15m**.

## Definition of done

1. On production, the unmodified Render CLI v2.43.0 and both SDKs run the full ports flow on a running sandbox:
   - Expose a port, and expose it again: the same URL comes back.
   - List the ports.
   - Get one port, and get a port that is not exposed: `port_not_exposed`.
   - Hide the port, and hide it again: both succeed.

   The exposed URL serves HTTP and WebSocket within the propagation bound ADR104 records. After hide, a live WebSocket is closed and the URL answers 404.
2. An 11th port answers `port_limit_exceeded` with `limit: 10` and `usage`.
3. On a suspended sandbox, an expose or hide is recorded without resuming the sandbox and takes effect when it resumes. Ports survive suspend and resume and disappear when the sandbox terminates.
4. These all answer the same, errors included: REST, GraphQL (`exposeSandboxPort`, `hideSandboxPort`, `Sandbox.exposedPorts`) and MCP (`expose_sandbox_port`, `hide_sandbox_port`, `list_sandbox_ports`).
5. Authorization and audit work: a viewer reads but cannot change ports, a scoped key without the sandbox area is refused, and expose and hide are audited.
6. The ledger agrees: `NotOfferedRoutes` has no ports entry, and ADR018 row 18 reads ✅. These pass: `go test ./...` in `lego/backend` and `scripts/render-sdk-compat.sh` on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-09, item 3. It was re-verified against `origin/main` at `b1ad143f65` and against Render's live docs, and filed by the user's "pm them to w6".
- **What Render documents** in render.com/docs/sandboxes-sdk-python § Exposed ports (read 2026-12-09):
  - `ports.expose`: "If the specified port is already exposed, this method returns its existing details." It "does not wait for the port to become publicly reachable at its URL before returning", and "If the specified sandbox is currently suspended, this change takes effect when the sandbox resumes."
  - `ports.hide`: "returns successfully if the specified port is already hidden" and "closes any existing connections to the port's public URL".
  - `ports.get`: "If the specified port is not exposed, this method raises `PortNotExposedError`."
  - render.com/docs/cli-reference § Exposed ports: `sandboxes ports expose|hide|list`.
  - The SDK source (`render-oss/sdk` v1.14.0) reads `port_limit_exceeded` with `limit` and `usage`, and `port_not_exposed`.
- **bex today:** the four routes answer 404 `SANDBOX_PORTS_UNSUPPORTED` (`lego/backend/internal/sandbox/notoffered.go`, `NotOfferedRoutes`). [ADR018 § Render operation omissions](../../../docs/ADR018/render-operation-omissions.md) row 18 is `—` until Render's docs drop the limitation, which they did on 2026-12-09.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); [ADR104](../../../docs/ADR104-sandbox-render-parity.md) (sandbox parity); ADR018 row 18.
- **Expected outcome:** an agent can open and close a preview port while its sandbox runs, with Render's own commands and SDK calls, and a hidden port is shut at once.
- **Why now:** it completes what w6/m960 starts. Render's CLI and SDKs ship these calls today, and both the pinned clients and Render's docs teach `sandboxes ports expose` as the way to change ports.
- **Sequence:** it builds on m960's store, host form and proxy, and starts once m960 t003 is done.
- **Not filed:** a dashboard ports UI. Render's dashboard bundle of 2026-12-09 has no ports operation.
- **Render parity task:** included (t008). REST gains four routes, and GraphQL and MCP gain the same verbs.
