# w22 · m937 — A sandbox port reaches the internet at `https://<sandboxId>--<port>.<domain>` over HTTP and WebSocket, and nothing else in the sandbox Pod does

**Worker:** worker22 **Goal:** the data plane of Render's sandbox public URLs: a proxy, a route and a policy that serve an exposed port at its own HTTPS URL and keep every other port, Pod and identity out. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR104 § Ports and public URLs: host format, domain setting, the proxy, the policy shape and Render's documented behaviors — **DONE** | 1h | — |
| [t002](done/t002.md) | The `sandbox-ports` proxy: host to sandbox, HTTP and WebSocket to the Pod's port, 404 and 503 as ADR104 says — **DONE** | 2h | t001 |
| [t003](done/t003.md) | Route, certificate and name reservation: the sandbox host pattern outranks the platform-host fallback and no App can take it — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Policy: only the proxy reaches a sandbox port, never `44772` or an agent port, proved by an isolation-matrix leg — **DONE** | 1h | t002 |
| [t005](done/t005.md) | Hide and suspend at the edge: open connections close within 5 s, a suspended sandbox's URLs answer 503 and serve again on resume — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | dev-N end to end: an HTTP server and a WebSocket echo answer at their public URLs over TLS; 503, 404 and the reserved ports hold — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~7h15m**.

## Definition of done

On dev-N, with ports exposed through a test-only store write:

1. A sandbox's `python3 -m http.server 8080` and a WebSocket echo on 6080 answer at `https://<sandboxId>--8080.<domain>` and `…--6080.<domain>` with a valid certificate.
2. After a suspend both answer 503; after resume both serve again.
3. After 6080 is hidden its open connection closes within 5 s and its URL answers 404.
4. The sandbox's last activity does not move because of these requests.
5. The new isolation-matrix leg passes: no App, peer sandbox or internet client reaches a sandbox port directly, and the edge never reaches `44772` or an agent port.
6. ADR104 § Ports and public URLs records the design and the run.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-10), verified the same day, item 2. ADR018's row "Render sandbox ports at a public URL" ([render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md)) says it "becomes a gap with an owner when Render's docs drop the limitation or its OpenAPI carries the operations". On 2026-12-10 render.com/docs/sandboxes § Beta limitations dropped "Sandboxes do not yet provide public URLs" and its early-access callout now covers only private networking and credential brokering. The other half has not fired: Render's public OpenAPI (sha256 `909eb0a01beb…`, 275 operations) has no ports operation and the changelog has no entry, and the generated SDK client (render-oss/sdk `ede1be76`) still describes `exposedPorts` as "present when the workspace can use sandbox ingress" and its 404 as "the workspace can't use sandbox ingress", while the SDK CHANGELOG's v1.12.0 entries read "Private alpha".
- **Render:** Render (render.com/docs/sandboxes-creating § Ports and public URLs, read 2026-12-10, hash `e15e0e3cc9ac`): a sandbox exposes up to 10 ports, each at `https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run`, HTTP and WebSocket, unauthenticated; requests to a URL do not reset the idle timeout or resume a suspended sandbox; every URL of a suspended sandbox answers 503; a snapshot restore does not keep the source's ports; a suspended sandbox keeps them on resume; `ports.hide` closes the port's open connections; an expose on a suspended sandbox takes effect when it resumes (sandboxes-sdk-typescript, hash `fa1b7b738d9d`).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR104](../../../../docs/ADR104-sandbox-render-parity.md)'s gap for sandbox ports (filed by [w22/058](../058.md)); ADR042's isolation invariants.
- **Expected outcome:** the edge that w22/m939 turns on exists and is proved on a real cluster.
- **Why now:** the parity trigger fired on 2026-12-10, and the Render CLI (v2.40.0+) and SDKs (v1.12.0+) bex pins already send these calls; the data plane is the longest and most security-sensitive part, so it goes first.
- **Render parity task:** omitted. This milestone changes no REST, GraphQL, MCP or dashboard surface; w22/m939's parity task checks the URL behaviors this ships.

## Unblock record 2026-12-10 (/loopx w22, `/pm unblock w22/m937`): the pin gate cleared

- **Source: verified evidence.** The gate was a pin, not a person. Production's pin `f1bb378f3af3` (`452a68bef8`) carries `3450fa6372`: `git merge-base --is-ancestor 3450fa6372 f1bb378f3af3` succeeds. Production runs `bex-system/bex-sandbox-ports` (2/2 ready) and holds `sandbox-ports-ingress`, `sandbox-ports-edge-egress` and `sandbox-ports-resolver-ingress`, so the leg in `scripts/ops/verify-sandbox-isolation.sh` runs there instead of printing its SKIP line.
- **One gap in the leg, closed first.** Definition of done 5 and t004's step 2 name a tenant App and the internet, which the leg never tried. `ff29e389da` adds both: the run's hosting pod in workspace A's App namespace, and a pod with Traefik's namespace and ServiceAccount (the internet's only way in, a NodePort), each against the sandbox user port the edge reaches in the same leg. A peer sandbox was already covered by the matrix's "same-workspace peer Pod user port". `gitops-validate.sh` pins the leg's edge, spoof, App and Traefik probes.
- **Remaining gates:** none that need anyone. **Next:** dispatch `isolation-matrix.yml` on `main` with the agent leg (`verify_agent_driver=true`, so the edge-to-driver probe runs too), read the sandbox step's sandbox-ports lines, record them on t004 and in ADR104 § Ports and public URLs, and close t004 and t009.
- **Run, 2026-12-10.** [isolation-matrix run 48620365567](https://github.com/bex-co/bex/actions/runs/48620365567) on `ff29e389da`, with the agent leg, passed with 110 PASS lines and no failure. Every sandbox-ports line passed, the two new ones included ([t004](done/t004.md)).
- **Verdict: done.** Each line of the definition of done holds. 1–4: the dev-10 run of t006 (HTTPS and WSS on 8080 and 6080 with a verified certificate, from a Node server because the default image has no `python3`; 503 while suspended and served again on resume; a hide closed an open socket in 1.8 s and the URL then answered 404; `last_activity_at` unchanged). 5: the run above, on production. 6: ADR104 § Ports and public URLs records the design, the dev-10 run and the production run.
