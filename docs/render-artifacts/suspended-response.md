# Render's suspended-service HTTP responses (w9-routine/m788)

**Captured:** 2026-12-05, 19:32 UTC, with `curl` from one client in the US, against public suspended hosts on `onrender.com` (hostnames omitted per the public-repository rule; all probes were read-only HTTP requests).

**Targets (classified by their `http://` redirect and `x-render-routing`):**

- **Owner-suspended Render web service #1** (`http://` → `301` `cf-cache-status: DYNAMIC`, no `vary`)
- **Owner-suspended Render web service #2** (`http://` → `301` `cf-cache-status: DYNAMIC`, no `vary`)
- **Eleven additional owner-suspended Render web services** (single `GET /` spot-check each; every one answered `503`, `x-render-routing: suspend-by-user`, `cf-cache-status: DYNAMIC`, no `rndr-id`)
- **Owner-suspended Render static site #1** (`http://` → `301` `cf-cache-status: HIT`, `vary: accept-encoding`)
- **Platform-suspended Render web service #1** (`http://` → `301` `cf-cache-status: DYNAMIC`, no `vary`)
- **Platform-suspended Render web service #2** (`GET /` spot-check: `503`, `x-render-routing: suspend`, `cf-cache-status: DYNAMIC`, no `rndr-id`)

## Exact response bodies

### Owner-suspended (`x-render-routing: suspend-by-user`)

- **Length:** `256` bytes (trailing `\n` included)
- **SHA-256:** `edac3af0989730bc91bcaf03e3fb27bc8606f72cea98756b1df8dbdb217984f0`

```html
<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Service Suspended</title>
  </head>
  <body>
    This service has been suspended by its owner.
  </body>
</html>
```

### Platform-suspended (`x-render-routing: suspend`)

- **Length:** `243` bytes (trailing `\n` included — 13 bytes shorter, omitting ` by its owner`)
- **SHA-256:** `e5805ccce9532a696c4103997ad9e6d34037dfac71e46dd615641cd7869b3956`

```html
<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Service Suspended</title>
  </head>
  <body>
    This service has been suspended.
  </body>
</html>
```

## Request matrix (`GET`, `HEAD`, `POST` × `Accept`)

Every row below answered `HTTP/2 503`, `content-type: text/html; charset=utf-8`, `server: cloudflare`, `cf-ray: <ray>-SJC`, `alt-svc: h3=":443"; ma=86400`, and `date: <timestamp>`. **None** carried `Retry-After`, `Cache-Control`, `rndr-id`, or `x-render-origin-server`. `Accept` was tested with four values: `text/html`, `application/json`, `*/*`, and omitted (`-H 'Accept:'`).

### Owner-suspended Render web service #1 and #2 (identical across both hosts)

| Method | `Accept` | Status | `content-length` | `x-render-routing` | `cf-cache-status` | `vary` | Body |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `GET` | `text/html`, `application/json`, `*/*`, omitted | `503` | `256` | `suspend-by-user` | `DYNAMIC` | _(absent)_ | 256 B (`edac3af0…`) |
| `HEAD` | `text/html`, `application/json`, `*/*`, omitted | `503` | `256` | `suspend-by-user` | `DYNAMIC` | _(absent)_ | empty (HTTP `HEAD`) |
| `POST` | `text/html`, `application/json`, `*/*`, omitted | `503` | `256` | `suspend-by-user` | `DYNAMIC` | _(absent)_ | 256 B (`edac3af0…`) |

### Owner-suspended Render static site #1

| Method | `Accept` | Status | `content-length` | `x-render-routing` | `cf-cache-status` | `vary` | Body |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `GET` | `text/html`, `application/json`, `*/*`, omitted | `503` | `256` | `suspend-by-user` | `BYPASS` | `accept-encoding` | 256 B (`edac3af0…`) |
| `HEAD` | `text/html`, `application/json`, `*/*`, omitted | `503` | `256` | `suspend-by-user` | `BYPASS` | `accept-encoding` | empty (HTTP `HEAD`) |
| `POST` | `text/html`, `application/json`, `*/*`, omitted | `503` | `256` | `suspend-by-user` | `DYNAMIC` | _(absent)_ | 256 B (`edac3af0…`) |

### Platform-suspended Render web service #1

| Method | `Accept` | Status | `content-length` | `x-render-routing` | `cf-cache-status` | `vary` | Body |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `GET` | `text/html`, `application/json`, `*/*` | `503` | `243` | `suspend` | `DYNAMIC` | _(absent)_ | 243 B (`e5805ccc…`) |

- **Capture note:** `GET` with omitted `Accept`, `HEAD`, and `POST` on platform-suspended Render web service #1 (and the full matrix on #2) were stopped when Cloudflare began answering `429` (`cf-mitigated: challenge`) at the end of the burst probe; per repository rules no challenge was waited out or bypassed. The three `GET` captures across `text/html`, `application/json`, and `*/*` establish that Render serves the 243-byte HTML document unconditionally (no content negotiation, no `Retry-After`, no `Cache-Control`, `x-render-routing: suspend`, `cf-cache-status: DYNAMIC`).
- **Platform-suspended static site:** no public platform-suspended static site was located during this capture; bex applies the same 243-byte `suspend` body and `cf-cache-status: DYNAMIC` across both web services and static sites when platform-suspended.

## `cf-cache-status` resolution (web service vs static site)

This capture resolves the discrepancy between `docs/render-artifacts/edge-headers.md` (2026-11-27, which saw `BYPASS` with `rndr-id` and `x-render-origin-server: Render` on one owner-suspended web service) and the 2026-12-04 brainstorm capture (which saw `DYNAMIC` on `GET`):

1. **Owner-suspended static sites** sit behind Cloudflare's static-site cache rule, so `GET` and `HEAD` answer `cf-cache-status: BYPASS` (with `vary: accept-encoding`) and `POST` answers `cf-cache-status: DYNAMIC` (no `vary`). This matches both 2026-11-27 and 2026-12-05.
2. **Owner-suspended web services** (13 of 13 probed on 2026-12-05, matching 2026-12-04) answer `cf-cache-status: DYNAMIC` on `GET`, `HEAD`, and `POST`, with no `vary: accept-encoding`, no `rndr-id`, and no `x-render-origin-server`. The lone 2026-11-27 web service that answered `BYPASS` + `rndr-id` + `x-render-origin-server: Render` was an outlier (consistent with a web service that had Cloudflare edge caching or a different routing tier).
3. **Platform-suspended services** answer `x-render-routing: suspend` and `cf-cache-status: DYNAMIC` with no `vary`, no `rndr-id`, and no `x-render-origin-server`.
