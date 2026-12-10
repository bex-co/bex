# w33 · m954 — A sandbox port is served at its public URL, and nothing else in the sandbox is reachable

**Worker:** worker33 **Goal:** bex can serve an exposed sandbox port at `https://{sandboxId}--{port}.<sandbox ports domain>` over HTTP and WebSocket, as Render serves `https://{SANDBOX_ID}--{PORT}.onrender.run`. Only the exposed ports of that one sandbox can be reached, and a sandbox that is not running answers `503` without waking. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Decide and record the serving design in ADR104 | 45m | — |
| [t002](t002.md) | Route each exposed port's host to the sandbox pod, HTTP and WebSocket | 90m | t001 |
| [t003](t003.md) | Admit only the edge, and only on exposed ports, into the sandbox pod | 60m | t002 |
| [t004](t004.md) | Pin that no service host can take a sandbox URL's label | 15m | t001 |
| [t005](t005.md) | A sandbox that is not running answers `503` and stays asleep; hiding a port closes its connections | 45m | t002 |
| [t006](t006.md) | Replay the definition of done on a dev environment | 30m | t003, t004, t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 45m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Ten tasks, 375m (6h15m).

## Definition of done

On a dev environment (`scripts/dev-env.sh`), with an exposed port set on a sandbox through the mechanism this milestone adds (m955 adds the public API):

- A server bound to `0.0.0.0:8080` in the sandbox answers `https://sbx-<id>--8080.<domain>` over HTTPS and over a WebSocket upgrade, with a trusted certificate.
- Port `6080` of the same sandbox, which is not exposed, does not answer at its URL and cannot be reached from the edge. No port of another workspace's sandbox, or of another sandbox in the same workspace, can be reached through this sandbox's URL.
- While the sandbox is suspended its URL answers `503`, and the request leaves it suspended.
- Hiding the port closes an open WebSocket on it, and the URL stops answering.
- No service name, rename or subdomain yields a host label of the form `sbx-…--<port>`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (Render Sandbox exposed ports), item 1, 2026-12-10, verified the same day on `origin/main` `717563c18a`.
  - Render's [sandboxes-creating](https://render.com/docs/sandboxes-creating) § Ports and public URLs (read 2026-12-10): up to 10 ports, each at `https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run`, HTTP and WebSocket; "Requests to a sandbox URL are unauthenticated"; "Requests to any URL of a suspended sandbox receive a 503 response"; incoming requests "do not reset the sandbox's idle timeout or resume a suspended sandbox". [sandboxes-limits](https://render.com/docs/sandboxes-limits): "Exposed ports per sandbox: 10". The [sandboxes](https://render.com/docs/sandboxes) beta limitations no longer say "Sandboxes do not yet provide public URLs". Render's dashboard bundle (read 2026-12-10) has no sandbox-port operation.
  - bex refuses the feature by name (`lego/backend/internal/sandbox/notoffered.go`). The [ADR018 row](../../../docs/ADR018/render-operation-omissions.md) says it "becomes a gap with an owner when Render's docs drop the limitation", and [ADR104 § Out of scope](../../../docs/ADR104-sandbox-render-parity.md#out-of-scope) says "File them as parity work only when Render ships them". Both conditions now hold.
  - Verified on the latest code: the `*.onbex.co` DNS wildcard and fallback certificate exist ([ADR093](../../../docs/ADR093-onbex-wildcard-tls.md), `deploy/gitops/charts/onbex-default-tls/`); a sandbox id is `sbx-` plus a 20-character xid, so `sbx-<id>--65535` fits a DNS label; a service named `sbx-…--8080` is stored as `sbx-…-8080`, so service hosts never carry `--` today.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first); sandboxes are on the roadmap since the user re-opened pillar 5 on 2026-07-27 (`.pm/DO_NOT_DO.md` #18).
- **Expected outcome:** the serving path exists and is isolated before any API turns it on.
- **Why now:** this is the security-sensitive half of the feature and m955 depends on it; turning the API on first would hand out URLs that do not answer. Render's CLI (v2.40.0 and later) and SDK (v1.12.0 and later) already send these calls, and bex refuses every one.
- **Domain:** the default is the platform base domain (`onbex.co`), which needs no new DNS record or credential. Render serves sandbox URLs from a registrable domain apart from its service hosts; w33/026 asks the user for one.
- **Render parity:** included, because the serving behavior (HTTP and WebSocket, `503` while suspended) is what a customer sees at the URL.
