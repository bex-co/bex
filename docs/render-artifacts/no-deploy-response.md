# Render's `no-deploy` HTTP response (w9-routine/m789)

**Collected:** 2026-12-05, 20:05 UTC.

## Primary documentation (`502` vs `503`)

Render's [Troubleshooting Your Deploy](https://render.com/docs/troubleshooting-deploys) (fetched 2026-12-05) separates `502 Bad Gateway` from `503 Service Unavailable` as follows:

- **`502 Bad Gateway`** — _"Your service isn't able to handle a request. Common causes include:"_
  - _"Your service has never had a successful deploy."_
  - _"Your service's only instance is failing repeated health checks."_
  - _"Your web service has misconfigured its host and port. Bind your server to `0.0.0.0` and the port specified by the `PORT` environment variable, which defaults to `10000`."_
  - Also lists: new custom domain DNS propagation, Node.js `keepAliveTimeout`/`headersTimeout` timeouts, and worker timeouts / `SIGKILL` / `SIGTERM` exits.
- **`503 Service Unavailable`** — _"Your service is temporarily unable to serve requests. Common causes include:"_
  - _"Your service has been suspended. You suspended the service, or Render suspended it due to billing, platform, or free plan limits."_
  - _"A free service is spinning up from idle. Render displays a loading page while your service starts, and deploy logs appear once the spin-up is complete."_
  - _"A service is in maintenance mode."_

Render does not separate an in-progress first deploy from a failed or canceled one under `503`: both fall under _"Your service has never had a successful deploy"_ (`502 Bad Gateway`).

## Public operational observations (`x-render-routing: no-deploy`)

Independent public GitHub issue/PR reports and deployment troubleshooting logs cross-checked on 2026-12-05 (third-party hostnames and repository details omitted per the public-repository rule) consistently record Render's edge answering **`HTTP 502 Bad Gateway`** with response header **`x-render-routing: no-deploy`** whenever a configured Render service has no live deployment able to receive traffic:

1. **First deploy failed or still deploying** — service exists on Render, no successful deploy is live yet; requests answer `502` with `x-render-routing: no-deploy` (distinct from unknown/unclaimed hostnames, which answer `404` with `x-render-routing: no-server`).
2. **Health checks failing on the only instance** — instance fails Render's health probe and is pulled from rotation; edge immediately answers `502` with `x-render-routing: no-deploy`.
3. **Container OOM-killed or crash-looping** — instance exits (`SIGKILL` / exit 137) and has no healthy replacement yet; edge answers `502` with `x-render-routing: no-deploy`.

Multiple reports note that this `502` is immediate (sub-second, not held like a direct free-tier cold start), carries no `Retry-After` header, and is not JSON.

## Live capture attempt and unverified gaps

On 2026-12-05, read-only `curl` probes were attempted against candidate public `onrender.com` hostnames cited in recent public troubleshooting reports (hostnames omitted per the public-repository rule). None was in the `x-render-routing: no-deploy` state at capture time: one answered `503` with `x-render-routing: suspend-by-user`, one answered `404` with `x-render-routing: no-server`, and the remaining hosts did not answer within a 3–8 s non-waking probe bound.

Accordingly, the following details remain **unverified** until a live Render host in `no-deploy` state can be captured:

- Exact response body bytes and `Content-Type` (`text/plain` vs `text/html` vs Cloudflare error page) across `GET`, `HEAD`, and `POST` and across `Accept` header variants (`text/html`, `application/json`, `*/*`, omitted).
- Secondary headers (`Cache-Control`, `X-Content-Type-Options`, `CF-Cache-Status`, `rndr-id`, `x-render-origin-server`).

## Contract adopted by bex (`w9-routine/m789`)

Until a live `no-deploy` body capture is available, bex's activator answers every no-serving-instance state (failed or canceled first release, first deploy in progress, and awake non-waking readiness hold, never a sleeping or starting Free service, `w34-routine/657`) uniformly across every HTTP method and `Accept` header with:

- **Status:** `502 Bad Gateway`
- **`X-Render-Routing`:** `no-deploy`
- **`Content-Type`:** `text/plain; charset=utf-8`
- **`Content-Length`:** `12` (`Bad Gateway\n`; empty body on `HEAD`)
- **`X-Content-Type-Options`:** `nosniff`
- **`Cache-Control`:** `no-store`
- **`Retry-After`:** absent

This aligns status code, routing tag, and absence of `Retry-After` with Render's documented and observed `502` + `x-render-routing: no-deploy` contract, matching the plain-text structure of `writeUnknownHostResponse` (`404 Not Found\n`, `w8-routine/320`).

**At the edge (2026-12-26, [w8-routine/531](../../.pm/w8-routine/done/531.md)):** once a service's own route serves the activator's answer, it passes the web service's compress middleware with the edge's `Rndr-Id`, so it reads as an answer through Render's proxy of a type it compresses: `vary: Accept-Encoding` since `bex.12`, and since `bex.20` no `Content-Length` to a client that does not take Brotli, chunked over HTTP/1.1. Render's framing and `vary` of its own `no-deploy` answer are still unread; [§ An answer's framing](edge-headers.md#an-answers-framing-w8-routine531) records Render's for an app's answers.
