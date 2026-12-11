# w4 · m966 — A www/apex redirect answers as Render's does: plain HTTP goes to HTTPS on the same host first, HEAD gets 301, and the body and headers match

**Worker:** worker4 **Goal:** the redirecting half of every custom-domain pair answers like Render's: `http://www.x/p?q` → 301 `https://www.x/p?q` → 301 `https://x/p?q`, `HEAD` and `GET` get `301`, and the response carries Render's body and headers, not Traefik's `308` and bex's `Rndr-Id` **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Edge plugin: a redirect-to-host mode that answers as the scheme redirect does | 1h30m | — |
| [t002](t002.md) | Operator: the redirect Ingress chains IP allow list → HTTPS on the same host → redirect to the canonical host | 1h | t001 |
| [t003](t003.md) | Record Render's response, run the curl matrix on a deployed edge, and update the docs | 45m | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 15m | t005, t006 |

7 tasks, 275m (4h35m).

## Definition of done

- On a deployed edge, `curl -sI http://www.x/p?q=1` answers `301` to `https://www.x/p?q=1`, and `curl -sI https://www.x/p?q=1` answers `301` to `https://x/p?q=1` (and the mirror for a www-canonical pair); `HEAD` no longer gets `308`.
- Path and raw query are preserved byte for byte, an uppercase `Host` or an explicit `:443` redirects the same way, and non-GET methods answer as recorded in t003 (recommended `307`, as w8-routine/357 chose for the scheme redirect).
- The redirect's body, `Content-Type` and headers match the Render capture recorded in t003 (no `Rndr-Id`; `cf-cache-status: DYNAMIC` where the scheme redirect sets it).
- A visitor refused by the service's IP allow list still gets `403` before any redirect.
- The matrix and the Render capture are recorded in [custom-domain-pairing.md](../../../docs/render-artifacts/custom-domain-pairing.md), and ADR005 and ADR018 describe the new chain.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 2 (custom domains, as Render's [custom-domains](https://render.com/docs/custom-domains) and [blueprint-spec](https://render.com/docs/blueprint-spec) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09) show; three read-only research agents, each claim re-checked by hand at `origin/main` `2420f36a7e` and the citations below re-checked at `717563c18a` before filing; deduplicated with `scripts/pm-search.py`, including w33's custom-domain items filed 2026-12-09), filed by `/pm them to w4`.
  - Render: the pairs recorded in [custom-domain-pairing.md](../../../docs/render-artifacts/custom-domain-pairing.md) answer `301` on the redirecting half with no `rndr-id`; a read-only `curl` on 2026-12-09 showed plain HTTP going first to HTTPS on the same host, then to the canonical host, and `HEAD` answering `301`.
  - bex: `redirectRegexHTTPMiddlewareSpec` (`lego/operator/internal/controller/app_controller.go:5476-5481`) is Traefik `redirectRegex` with `permanent: true`, so `HEAD` and every non-GET method get `308`; the comment at `:5294` chose one hop from `http://` to the canonical host. The edge plugin stamps `Rndr-Id` on every route (`deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go:268`).
  - w8-routine/357 fixed the same `308` for the HTTP→HTTPS scheme redirect only (Render's `301` for `GET`/`HEAD`, `307` otherwise, served by the plugin); the www/apex redirect was left on `redirectRegex`.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first); every paired custom domain ([ADR005](../../../docs/ADR005-custom-domain.md), ledger row [ADR018 § custom domains](../../../docs/ADR018/custom-domains.md)) hits this response on every request to its redirecting half.
- **Expected outcome:** link checkers, uptime monitors and SEO tools that probe with `HEAD` see the same status codes and hops on bex as on Render.
- **Why now:** w8-routine/357 left this last `308` behind, and the plugin that already answers the scheme redirect is the natural place for it while that change is fresh.
- **Render parity task:** included, because this milestone changes customer-facing edge (HTTP responses of tenant hosts) behavior.
