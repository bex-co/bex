# w4 · m966 — A www/apex redirect answers as Render's does: plain HTTP goes to HTTPS on the same host first, HEAD gets 301, and the body and headers match

**Worker:** worker4 **Goal:** the redirecting half of every custom-domain pair answers like Render's: `http://www.x/p?q` → 301 `https://www.x/p?q` → 301 `https://x/p?q`, `HEAD` and `GET` get `301`, and the response carries Render's body and headers, not Traefik's `308` and bex's `Rndr-Id` **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Edge plugin: a redirect-to-host mode that answers as the scheme redirect does — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Operator: the redirect Ingress chains IP allow list → HTTPS on the same host → redirect to the canonical host — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Record Render's response, run the curl matrix on a deployed edge, and update the docs — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t005, t006 |

7 tasks, 275m (4h35m).

## Definition of done

- On a deployed edge, `curl -sI http://www.x/p?q=1` answers `301` to `https://www.x/p?q=1`, and `curl -sI https://www.x/p?q=1` answers `301` to `https://x/p?q=1` (and the mirror for a www-canonical pair); `HEAD` no longer gets `308`.
- Path and raw query are preserved byte for byte, an uppercase `Host` or an explicit `:443` redirects the same way, and non-GET methods answer as recorded in t003 (recommended `307`, as w8-routine/357 chose for the scheme redirect).
- The redirect's body, `Content-Type` and headers match the Render capture recorded in t003 (no `Rndr-Id`; `cf-cache-status: DYNAMIC` where the scheme redirect sets it).
- A visitor refused by the service's IP allow list still gets `403` before any redirect.
- The matrix and the Render capture are recorded in [custom-domain-pairing.md](../../../docs/render-artifacts/custom-domain-pairing.md), and ADR005 and ADR018 describe the new chain.

## Triage (2026-12-11)

**Work.** The premise held at `origin/main` `8db47a6dab`. `redirectRegexHTTPMiddlewareSpec` (`app_controller.go:5487`) still emitted Traefik `redirectRegex` with `permanent: true`, and the chain comment at `:5302` still chose one hop from `http://` to the canonical host. A read-only capture of the recorded apex-canonical pair the same day showed Render's two hops, `301` for `HEAD` and `307` for `POST`, `PUT` and `OPTIONS`. The recorded www-canonical pair, `3sigma.it`, had moved to Vercel. So t003 captured a public static site whose `render.yaml` declares only its `www` host instead, and leaves its name out of the board.

## Render parity (t004, 2026-12-11)

- **Surface:** the HTTP answer of a pair's redirecting half. Status, `Location`, body, `Content-Type`, `Rndr-Id`, `cf-cache-status`, `Vary` and hop count were compared for an apex-canonical web-service pair and a www-canonical static-site pair. Both matrices are in [custom-domain-pairing.md](../../../../docs/render-artifacts/custom-domain-pairing.md#the-redirecting-halfs-full-answer-2026-12-11-w4m966). REST, GraphQL, MCP and the dashboard are unchanged: no field, route or screen changed.
- **Matched:** plain HTTP to `https` on the same host, then to the canonical host. `301` for `GET` and `HEAD`, `307` otherwise. Go's `http.Redirect` body and `Content-Type` on `GET` and `HEAD`, none on a `307`. `DYNAMIC` on a web service. On a static site, the HTTP hop is the stored copy (`MISS`, then `HIT`) and the onward hop reads `BYPASS`, both with `vary: accept-encoding`. A `cf-ray`, `server: cloudflare` and no `rndr-id`. The `Location` host is lower case (Render's unpaired HTTP→HTTPS redirect lowers it too, so bex's now does), any port is dropped, and the path and raw query are kept byte for byte. An inbound IP rule refuses with `403` before any redirect.
- **Drift filed:** Render's static site adds `vary: accept-encoding` to a `PUT`'s `307` → [w4/845](../../845.md). The production matrix and dropping the `redirectRegex` fallback wait for a pin carrying this change → w4/846, filed with the pin gate once this commit is on `main`.
- **Ledger:** [ADR018 § custom domains](../../../../docs/ADR018/custom-domains.md) (the custom-domains row and the HTTP → HTTPS row) and [ADR005](../../../../docs/ADR005-custom-domain.md) describe the chain.

## Closeout (2026-12-11)

The definition of done holds on the deployed Traefik release. `TestHostRedirectOnTheDeployedTraefik` (`lego/operator/internal/controller/host_redirect_traefik_test.go`, `BEX_TRAEFIK_INTEGRATION=1`) runs the operator's chain for the redirect Ingress in Docker on `traefik:v3.7.17`, the digest production pins, behind the production entrypoint middlewares, with the edge plugin loaded under Yaegi as on the edge. Its results:

- `http://www.example.com/…` answers `301` to `https://www.example.com/…`, and `https://` answers `301` to `https://example.com/…`. `HEAD` gets `301`; `POST`, `PUT` and `OPTIONS` get `307`.
- An uppercase `Host` and `:443` redirect the same way, and `/m966/a%20b/c;d?x=%zz&y=1+2&&z` is kept byte for byte.
- The body, `Content-Type`, `cf-cache-status`, `cf-ray` and `server` match, with no `rndr-id`. A static site's pair reads `BYPASS`, then `MISS`/`HIT`.
- A chain whose plugin reads the spec as the older plugin does still sends HTTPS to the canonical host through the `redirectRegex`.
- A refused IP gets `403` on both schemes.

With the plugin change reverted, eight of the chain's eleven cases fail. Unit tests cover the plugin (`TestRedirectHostsSendHTTPSToTheCanonicalHost`, `TestRedirectHostsPassOtherHostsThrough`, `TestStaticSiteRedirectHostsNeverStoreTheOnwardHop`, also run under Yaegi v0.16.1) and the operator (`TestHostRedirectsLeadWithThePluginRedirect`, plus the IP-allowlist chain test). dev-4 was not walked: it runs the shared cluster's operator, which this change cannot reach without touching other workstreams. Production waits for its pin (w4/846).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 2 (custom domains, as Render's [custom-domains](https://render.com/docs/custom-domains) and [blueprint-spec](https://render.com/docs/blueprint-spec) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09) show; three read-only research agents, each claim re-checked by hand at `origin/main` `2420f36a7e` and the citations below re-checked at `717563c18a` before filing; deduplicated with `scripts/pm-search.py`, including w33's custom-domain items filed 2026-12-09), filed by `/pm them to w4`.
  - Render: the pairs recorded in [custom-domain-pairing.md](../../../docs/render-artifacts/custom-domain-pairing.md) answer `301` on the redirecting half with no `rndr-id`; a read-only `curl` on 2026-12-09 showed plain HTTP going first to HTTPS on the same host, then to the canonical host, and `HEAD` answering `301`.
  - bex: `redirectRegexHTTPMiddlewareSpec` (`lego/operator/internal/controller/app_controller.go:5476-5481`) is Traefik `redirectRegex` with `permanent: true`, so `HEAD` and every non-GET method get `308`; the comment at `:5294` chose one hop from `http://` to the canonical host. The edge plugin stamps `Rndr-Id` on every route (`deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go:268`).
  - w8-routine/357 fixed the same `308` for the HTTP→HTTPS scheme redirect only (Render's `301` for `GET`/`HEAD`, `307` otherwise, served by the plugin); the www/apex redirect was left on `redirectRegex`.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first); every paired custom domain ([ADR005](../../../docs/ADR005-custom-domain.md), ledger row [ADR018 § custom domains](../../../docs/ADR018/custom-domains.md)) hits this response on every request to its redirecting half.
- **Expected outcome:** link checkers, uptime monitors and SEO tools that probe with `HEAD` see the same status codes and hops on bex as on Render.
- **Why now:** w8-routine/357 left this last `308` behind, and the plugin that already answers the scheme redirect is the natural place for it while that change is fresh.
- **Render parity task:** included, because this milestone changes customer-facing edge (HTTP responses of tenant hosts) behavior.
