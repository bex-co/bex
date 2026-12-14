# w33 · m1110 — Harden static-server external rewrites with streaming/SSE flushing, platform HSTS enforcement, cross-tenant `Set-Cookie` filtering, and edge-header isolation

**Worker:** worker33 **Goal:** align `staticserver`'s external-rewrite proxy with Render's streaming/SSE and edge-header semantics while enforcing `onbex.co` platform-host `Set-Cookie` isolation and HSTS consistently with direct static file serving. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Enforce `PlatformHost` `CrossTenantSetCookie` filtering and default HSTS on external-rewrite responses — **DONE** | 35m | — |
| [t002](done/t002.md) | Strip upstream `X-Render-Routing` and platform-owned edge headers on external-rewrite responses — **DONE** | 25m | — |
| [t003](done/t003.md) | Flush external-rewrite `text/event-stream` and chunked streaming responses incrementally while preserving ADR103 bounds — **DONE** | 40m | — |
| [t004](done/t004.md) | Add external-rewrite hardening and streaming regressions and amend `ADR103` row #9 — **DONE** | 30m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — verify external-rewrite header, cookie, HSTS, and streaming semantics against Render and ADR018 — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — verify custom-domain preservation, ADR103 cap/timeout enforcement, and failure modes — **DONE** | 25m | t005, t006 |
| [t008](done/t008.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t007 |

## Definition of done

- External-rewrite responses on a shared `site.PlatformHost` (`*.onbex.co`) drop any upstream `Set-Cookie` matching `appv1alpha1.CrossTenantSetCookie` (e.g., `Domain=onbex.co`, `Domain=.onbex.co`, `Domain = .onbex.co`) while keeping host-only cookies intact and leaving custom-domain (`!site.PlatformHost`) `Set-Cookie` headers untouched.
- External-rewrite responses on `site.PlatformHost` enforce `defaultStrictTransportSecurity` after `applyHeaders` (matching `setFileHeaders` at `staticserver.go:624-626`) so an upstream cannot weaken or suppress platform HSTS with `Strict-Transport-Security: max-age=0`; custom domains keep upstream/configured HSTS unchanged.
- External-rewrite responses strip upstream `X-Render-Routing` (and never let an upstream forge Render/bex platform-owned edge routing headers), while preserving `CF-Cache-Status: DYNAMIC` and matching static-site custom header rules.
- External-rewrite `text/event-stream` and chunked/unknown-length streaming responses flush chunks incrementally via `http.ResponseController.Flush` (matching Traefik's `clientipheaders` streaming behavior) without weakening ADR103 F2/F3 protections (`maxProxyResponseBytes` 64 MiB abort, `ResponseHeaderTimeout` 30 s, `proxyTimeout` 60 s, `maxSiteProxies` 32 / global 256).
- `docs/ADR103-security-review-static-rewrite-proxy.md` row #9 is amended to record the new `PlatformHost` `Set-Cookie` and HSTS hardening alongside the custom-domain / `Alt-Svc` boundary.
- `cd lego/operator && make test && make lint` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w5` (2026-12-13, Static Sites Render parity, item 2), independently verified and deduped against `origin/main` (`3dcb933b94`) before filing onto `w33`. Verified directly in `lego/operator/internal/staticserver/proxy.go:104-182`, `lego/operator/internal/staticserver/staticserver.go:624-626`, `deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go:660-796`, and `docs/ADR103-security-review-static-rewrite-proxy.md:26`. Zero open or blocked `.pm/` duplicates on `origin/main`.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR029](../../../../docs/ADR029-static-sites.md), [ADR103](../../../../docs/ADR103-security-review-static-rewrite-proxy.md), and [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md) (*Header rules · redirects / rewrites*).
- **Expected outcome:** Static sites proxying external APIs (including AI/SSE backends) deliver real-time streaming chunks just as on Render, cannot forge platform `X-Render-Routing` headers, and can no longer bypass `w34-routine/done/090`'s cross-tenant `Set-Cookie` guard or weaken `*.onbex.co` HSTS via an external rewrite.
- **Why now:** External rewrites (`w8-routine/184`) are live on production and used by static frontends calling APIs; buffered `io.Copy` breaks SSE streams behind rewrites while `proxy.go` currently bypasses both `w34-routine/done/090` and `setFileHeaders`'s HSTS invariant.
- **Render parity task:** included (`t005`) because customer-facing HTTP response headers and streaming delivery on static-site external rewrites change.
