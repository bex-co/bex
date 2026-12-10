# w6 · m960 — A port exposed at sandbox create answers at its own public HTTPS URL, HTTP and WebSocket, as on Render

**Worker:** worker6 **Goal:** in every workspace, an unmodified Render CLI (`sandboxes create --expose-ports`) or SDK (`exposePorts` / `expose_ports`) creates a sandbox whose ports each answer at `https://{sandboxId}--{port}.onbex.co` over HTTP and WebSocket. That traffic does not keep the sandbox awake, and nothing else reaches the sandbox through those URLs. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Sandbox port hosts: `{sandboxId}--{port}.<BEX_SANDBOX_DOMAIN>` on `onbex.co`, the label reserved from app hosts and custom domains, and its route | 1h | — |
| [t002](t002.md) | Store `exposedPorts` and accept it on create on REST, GraphQL and MCP, with each port's `url` on reads | 1h30m | w6/m888/t004 |
| [t003](t003.md) | The public port proxy: HTTP and WebSocket to the sandbox's port, 404 for what is not exposed, 503 while suspended, never waking or keeping it awake | 2h30m | t001, t002 |
| [t004](t004.md) | Cilium: only the proxy reaches a sandbox's exposed ports, never the platform's own ports, under every network policy | 1h30m | t003 |
| [t005](t005.md) | GitOps: the proxy's Deployment, Service, IngressRoute and PDB, `BEX_SANDBOX_DOMAIN`, and the local overlay | 1h | t003, t004 |
| [t006](t006.md) | Prove it on dev-6 under gVisor with CLI v2.43.0 and the SDK: HTTP, a WebSocket echo, suspension | 1h30m | t005 |
| [t007](t007.md) | Production walk with a disposable sandbox in `bex-canary` | 1h | t006 |
| [t008](t008.md) | Amend ADR104 § Out of scope, ADR014's "No per-sandbox public URL yet", ADR018 row 18, the docs-pages rows and the CLI checklist | 45m | t007 |
| [t009](t009.md) | Render parity | 30m | t008 |
| [t010](t010.md) | Simplify | 20m | t009 |
| [t011](t011.md) | Test coverage | 45m | t009 |
| [t012](t012.md) | Closeout | 10m | t010, t011 |

Total: **12 tasks, ~12h30m**.

## Definition of done

1. On production, three clients pointed at bex each create a sandbox exposing ports 8080 and 6080:
   - the unmodified Render CLI v2.43.0, with `render sandboxes create --expose-ports 8080,6080 --wait`
   - the Python SDK, with `expose_ports`
   - the TypeScript SDK, with `exposePorts`

   The sandbox's read lists both ports with `url` `https://{sandboxId}--{port}.onbex.co`. A server in the sandbox, bound to `0.0.0.0`, answers an HTTP request and a WebSocket echo at each URL, over a valid certificate.
2. A port that is not exposed, an unknown sandbox id and a terminated sandbox answer 404. A suspended sandbox's URL answers 503, and the sandbox stays suspended. Requests to a port URL alone do not hold off idle suspension.
3. A port URL never reaches the sandbox's execd (44772) or agent driver (8787), even when those port numbers are exposed. Another sandbox, another tenant's pod and the internet reach the sandbox's pod only through the proxy. This holds under `deny-all`, `allow-list` and `allow-all`.
4. These are refused before any pod starts: an 11th port, a port outside 1–65535 and a repeated port. Each refusal uses the answer Render's schema and SDK give. A snapshot restore exposes only the ports its own request names.
5. REST, GraphQL and MCP create and read the same ports. These pass: `go test ./...` in `lego/backend`, `make lint && make test` in `lego/operator`, `scripts/gitops-validate.sh` and the isolation-matrix leg.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-09, item 2. It was re-verified against `origin/main` at `b1ad143f65` and against Render's live docs, and filed by the user's "pm them to w6".
- **What Render documents:**
  - render.com/docs/sandboxes-creating § Ports and public URLs (read 2026-12-09): "A sandbox can expose up to 10 ports. Each exposed port receives a unique, Render-assigned HTTPS URL that supports HTTP and WebSocket traffic." The URL is `https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run`.
  - Ports are set at create (`render sandboxes create --expose-ports 8080,6080 --wait`; SDK `exposePorts: [8080, 6080]` and `expose_ports=[8080, 6080]`) and changed later (w6/m961).
  - The same page: "Background processes and requests to an exposed port do not keep a sandbox active."
  - The SDK reference: "To receive incoming traffic, bind a sandbox process to `0.0.0.0` on the exposed port."
  - sandboxes-limits: "Exposed ports per sandbox: 10".
  - sandboxes-snapshots: "Exposed ports: Not preserved. Provide a list of ports to expose when restoring."
  - render.com/docs/sandboxes no longer lists "Sandboxes do not yet provide public URLs" among its Beta limitations, and none of these sections carries an alpha label.
- **bex today:**
  - `lego/backend/internal/sandbox/notoffered.go` refuses `exposedPorts` on create with 400 `SANDBOX_PORTS_UNSUPPORTED` and answers the four ports routes with 404.
  - [ADR018 § Render operation omissions](../../../docs/ADR018/render-operation-omissions.md) row 18 is `—` until "Render's docs drop the limitation or its OpenAPI carries the operations". That trigger has now been met.
  - [ADR104 § Out of scope](../../../docs/ADR104-sandbox-render-parity.md#out-of-scope) and `docs/ADR014-sandboxes.md:199` need amending.
- **Design (a recommendation, not a user decision):**
  - Hosts sit under `BEX_SANDBOX_DOMAIN`, default `onbex.co`, on the existing `*.onbex.co` certificate.
  - Never under `bex.co`: the Kratos session cookie (`deploy/gitops/base/values/kratos.values.yaml:240`, `domain: bex.co`) would reach code in the sandbox.
  - A registrable domain of its own, like Render's `onrender.run`, is the variant: [w6/262](../blocked/262.md), parked on a purchase. AGENTS.md says not to park parity work on such a decision.
  - The proxy should run in its own Deployment. Cilium already lets `bex-ssh-gateway` reach the agent driver's port, so a proxy inside the gateway's pods could not be kept off it at the network layer.
- **Unverified against Render:** what Render answers for a port that is not exposed, a terminated sandbox and a suspended one. There is no Render account in `.env` to check with. ADR018 records bex's 404 and 503 as bex's own reading.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); [ADR104](../../../docs/ADR104-sandbox-render-parity.md) (sandbox parity); ADR018 § Render operation omissions row 18.
- **Expected outcome:** an agent can run a dev server, a VNC session (port 6080 in Render's example) or a preview in a bex sandbox and hand its user a working HTTPS link, as on Render.
- **Why now:** Render took the feature out of early access on 2026-12-09, and the CLI and SDKs bex pins already send `--expose-ports`. Today every such create fails on bex with 400.
- **Sequence:** it runs after w6/m888 t004, which changes the same create path: `creating.go`, `notoffered.go`, ADR104 and the CLI checklist.
- **Render parity task:** included (t009). REST, GraphQL and MCP create and read gain `exposedPorts`. Render's dashboard bundle of 2026-12-09 has no ports operation, so bex's dashboard gets no ports UI.
