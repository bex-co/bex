# w9 · m940 — Sandbox exposed ports reach the sandbox: one HTTPS URL per port for HTTP and WebSocket, 503 while suspended, as on Render

**Worker:** worker9 **Goal:** a sandbox port marked exposed is reachable at `https://{sandboxId}--{port}.<sandbox ports domain>` over HTTP and WebSocket with no credential, the way Render serves `https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run`. A suspended sandbox answers 503 and is not resumed; a port that is not exposed, the sandbox's other ports and every other tenant stay unreachable. This milestone builds the data path and the port state; [m941](../m941/README.md) puts them on REST, GraphQL and MCP. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Design sandbox port ingress in ADR104: host form, domain, port state, forwarder, Cilium policy, reserved ports, metering](t001.md) | 45m | — |
| t002 | [Port state: the `sandbox_exposed_ports` table and the service's internal Expose, Hide and List; terminate frees a sandbox's ports](t002.md) | 45m | t001 |
| t003 | [The forwarder: a wildcard host route proxies HTTP and WebSocket to the exposed port; 404 for an unknown sandbox or a port not exposed, 503 while suspended, idle untouched, Hide closes open connections](t003.md) | 1h30m | t002 |
| t004 | [Platform: DNS and a wildcard certificate for the sandbox ports domain, a Cilium allow for exposed ports only, no service bandwidth meter](t004.md) | 1h | t003 |
| t005 | [dev-9 end-to-end check, then the production host answers on a valid certificate](t005.md) | 45m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- On dev-9, a sandbox port marked exposed through the service's internal Expose (there is no public API until m941) answers an HTTP request and a WebSocket echo at `https://{sandboxId}--{port}.<dev sandbox ports domain>`, with no credential.
- On the same host, these cases answer as follows:
  - a port that is not exposed, or an unknown sandbox id, answers 404;
  - a suspending or suspended sandbox answers 503, and the request neither resumes it nor moves its idle deadline;
  - after Hide, an open WebSocket is closed and the host answers 404;
  - terminate frees the sandbox's ports.
- The forwarder reaches only a port its own state marks exposed:
  - execd (`44772`) and the agent driver's port are never forwarded;
  - a policy check shows another workspace's sandbox, and a sandbox's other ports, unreachable through it.
- On production, `https://<unknown sbx id>--8080.<sandbox ports domain>` answers 404 over a valid certificate for that domain.
- ADR104 records the design, including the domain and why.

## Decision at filing (2026-12-10)

- **Domain: a dedicated registrable domain for sandbox URLs.** This is recommended and filed as the default.
  - Render serves sandbox ports on `onrender.run`, apart from `onrender.com`, which is on the Public Suffix List. `onbex.co` is not on the PSL.
  - Sandbox code is unauthenticated and cheap to start over the API. Served under `onbex.co`, it would share one registrable domain's reputation and cookie scope with every tenant's service, so a phishing page in one sandbox could get every `*.onbex.co` host blocklisted.
  - A person has to register the domain and delegate its DNS to the DNS-01 provider cert-manager already uses. t002–t004 and the dev-9 check do not wait for that, because the code reads the domain from configuration.
  - If production still lacks the domain when t005 reaches it, park only t005, with that resource as its gate.
- **Alternative (needs the user's sign-off in ADR018):** one label under `onbex.co` (`sbx-…--8080.onbex.co`). It reuses ADR093's `*.onbex.co` certificate and DNS with no new infrastructure, but gives up Render's split.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-10; aspect: sandbox public ports), item 1, verified against `origin/main@ab40f51738` before filing. Render's docs were re-read on 2026-12-10:
  - render.com/docs/sandboxes § Beta limitations lists only private networking and credential brokering. The "Sandboxes do not yet provide public URLs…" bullet is gone, and "Expose ports at unique public HTTPS URLs" is a core feature.
  - render.com/docs/sandboxes-creating § Ports and public URLs (read 2026-12-10): up to 10 ports, each at `https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run`, HTTPS carrying HTTP and WebSocket, unauthenticated; the process binds `0.0.0.0`; incoming requests do not reset the idle timeout or resume a suspended sandbox; any URL of a suspended sandbox answers 503; a resumed sandbox keeps its ports; a sandbox restored from a snapshot does not. The section carries no alpha, early-access or workspace label.
  - render.com/docs/sandboxes-limits says "Exposed ports per sandbox: 10"; render.com/docs/sandboxes-snapshots says "Exposed ports: Not preserved".
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
  - The sandbox ports row of [ADR018 Render operation omissions](../../../docs/ADR018/render-operation-omissions.md) says the feature "becomes a gap with an owner when Render's docs drop the limitation or its OpenAPI carries the operations". The docs dropped it, so this milestone and m941 are that owner.
  - [ADR104 § Out of scope](../../../docs/ADR104-sandbox-render-parity.md#out-of-scope) says the same.
  - Shared filesystems took the same path: they became [w6/m888](../../w6/blocked/m888/README.md) when Render's docs called them public alpha (w6/245).
- **Expected outcome:** m941's port API returns URLs that work, so the first port a customer or an agent exposes serves their app.
- **Why now:**
  - The trigger bex recorded fired on 2026-12-09.
  - Every Render client bex pins (CLI v2.43.0, SDK TypeScript v1.15.0 and Python v1.14.0), and Render's own skills, now teach the feature. bex answers it with `404 SANDBOX_PORTS_UNSUPPORTED`.
  - The data path is the long pole: m941 and m942 cannot ship without it.
- **Render parity task omitted:** this milestone changes no REST, GraphQL, MCP or dashboard surface; the port state stays internal until m941. m941's production walk (t005) and its Render parity task (t006) check the customer-visible edge behavior against Render.
- **Collisions:** [w6/m888](../../w6/blocked/m888/README.md) also edits the sandbox create path and `lego/backend/internal/sandbox/notoffered.go`. This milestone adds internal state only and does not touch `notoffered.go`; m941 does.
