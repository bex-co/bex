# Render's edge headers: what a web service receives and what its edge answers (w4/m687)

**Captured:** 2026-11-27, 01:58 and 02:40–02:45 UTC, with `curl` 8.7.1 from one client in the US, against public apps on Render: `httpbin.onrender.com` (a web service; the same echo [ADR022](../ADR022-tenant-isolation.md) cites) and the static sites `create-react-app.onrender.com`, `sveltekit-static.onrender.com` and `vue.onrender.com`. Client addresses are left out; `<client>` stands for the address that sent the request.

**Why it matters.** Every Render host sits behind Cloudflare, and Render's docs tell apps to use what Cloudflare adds. [uptime-best-practices](https://render.com/docs/uptime-best-practices) says of `CF-Ray`: "Render includes this header in the request it sends along to your service", and asks apps to log every request with it. The [PocketBase article](https://render.com/articles/host-pocketbase-on-render) sets `settings.trustedProxy.headers = ["CF-Connecting-IP"]` and notes that private-network requests bypass Cloudflare.

## What the web service receives

`GET https://httpbin.onrender.com/headers` with no extra headers. The app received:

| Header | Value seen | Shape |
| --- | --- | --- |
| `cf-connecting-ip` | `<client>` | the client address Cloudflare saw |
| `cf-ipcountry` | `US` | ISO 3166-1 alpha-2 of the client address; Cloudflare's docs use `XX` for unknown and `T1` for Tor |
| `cf-ray` | `a60dc4825e08e9e7-CMH` | 16 lowercase hex characters, `-`, a three-letter data-center code. The app's ray ends in the data center nearest Render's origin (`CMH`); the answer's ray (below) has the same hex and the client's data center (`SJC`) |
| `cf-visitor` | `{"scheme":"https"}` | JSON, the scheme the client used |
| `cdn-loop` | `cloudflare; loops=1` | RFC 8586; see "A caller's values" |
| `true-client-ip` | `<client>` | as `cf-connecting-ip` |
| `x-forwarded-for` | `<client>, <cloudflare edge>, <internal hop>` | a caller's list is kept in front ([ADR022](../ADR022-tenant-isolation.md), w8-routine/402) |
| `x-forwarded-proto` | `https` |  |
| `rndr-id` | `61017a39-c443-476f` | 8-4-4 lowercase hex, also on the answer |
| `x-request-start` | `1795747220911324` | microseconds since the epoch |
| `render-proxy-ttl` | `4` | Render-internal; not documented |
| `accept-encoding` | `gzip, br` | for a `curl` that sent none: the edge normalizes it |

## What Render's edge answers

The same request's answer carried `server: cloudflare`, `cf-ray: a60dc4825e08e9e7-SJC`, `cf-cache-status: DYNAMIC` (the service has no edge caching), `rndr-id`, `x-render-origin-server: uvicorn` and `alt-svc: h3=":443"; ma=86400`.

- A static site answers `server: cloudflare`, `cf-ray` and its CDN's own status: `cf-cache-status: EXPIRED` on a first `GET /`, `HIT` on the next, `BYPASS` on a missing file's 404.
- `http://httpbin.onrender.com/headers` answers `301` with `cf-cache-status: DYNAMIC`, `Server: cloudflare` and `CF-RAY`, and no `rndr-id`. A `POST` over `http://` answers `307` with the same three. A static site's `http://` redirect carries `cf-cache-status: EXPIRED`.

## Every answer's `cf-cache-status` (w4/m703)

**Captured:** 2026-11-27, 11:44–12:00 UTC, with `curl` from the same client, read-only requests only, each repeated at least twice. Sites: `httpbin.onrender.com` (web service), the static sites `vue`, `create-react-app`, `sveltekit-static`, `gatsby`, `hugo`, `jekyll` and `gridsome` (`.onrender.com`; the last four publish a `404.html`), two suspended static sites and one suspended web service (their names are left out), and hosts no service owns. Requests to Cloudflare's edge in one data center (`SJC`) land on different machines, so a second request sometimes reads `MISS` again.

**The HTTP-to-HTTPS redirect.** No redirect carries `rndr-id`; every one carries `server: cloudflare` and `cf-ray`.

| Answer | `cf-cache-status` | Other headers |
| --- | --- | --- |
| A web service's `301` (`GET`, `HEAD`), with or without a query | `DYNAMIC` | no `age`, no `vary` |
| Any `307` (`POST` and other methods), web service or static site | `DYNAMIC` | no `vary`, except a static site's `PUT` (below) |
| A static site's `PUT` `307`, on the HTTP hop and a pair's onward hop, with or without a body (re-captured 2026-12-11, w4/845) | `DYNAMIC` | `vary: accept-encoding` (lower case); a static site's `PATCH`, `POST` and `DELETE` `307`s and a web service's `PUT` carry none |
| A host no service owns, `301` | `DYNAMIC` |  |
| A static site's `301` to a path never requested before | `MISS` | `vary: accept-encoding` (lower case) on every static-site `301` |
| The same path again | `HIT` | `age: 0`, `1`, `2` …, counting seconds since the first. A path first stored at 11:44 read `age: 911` at 11:59, and a site's root `age: 4963`: Cloudflare keeps a `301` sent without `Cache-Control` 120 minutes ([Cloudflare](https://developers.cloudflare.com/cache/how-to/configure-cache-status-code/)) |
| A path stored longer ago than that | `EXPIRED` | no `age` (`vue` and a suspended static site's root) |
| `HEAD` to a new path, then again | `MISS`, then `HIT` |  |
| A path with a query, the path not stored | `BYPASS` | the `Location` keeps the query |
| A path with a query, the path stored on that machine | `HIT` | the stored copy: its `Location` **drops the visitor's query** (`http://vue.onrender.com/?x=1` → `https://vue.onrender.com/`) |

**A static site's answers over `https://`.** Each carries `server: cloudflare`, `cf-ray` and `rndr-id`, except where noted.

| Answer | `cf-cache-status` | Notes |
| --- | --- | --- |
| A file never requested at that data center (`/manifest.json`) | `MISS` | then `HIT` with `age: 0` |
| A file stored longer ago than its `s-maxage=300` (`/`, `/favicon.ico`, `/js/app.*.js`) | `EXPIRED` | then `HIT`, `age: 0`, with the stored answer's `rndr-id` |
| `HEAD` of a stored file | `HIT` | with `age` |
| A matching `If-None-Match`: `304` | `HIT` | with `age` |
| A `Range` on an icon: `206`; on a script: `200` (the range ignored, w8-routine/362) | `HIT` |  |
| A path with a query, the path stored | `HIT` | the path's stored answer |
| A missing file: bare `404` `Not Found` | `BYPASS` | a fresh `rndr-id` each time |
| A missing file on a site with `404.html`: the page, `cache-control: public, max-age=0, s-maxage=300` | `BYPASS` | not stored despite its `s-maxage` |
| A route redirect (`vue`'s `/* → /index.html`, `301`) | `BYPASS` | a fresh `rndr-id` each time |
| `POST`, `PUT`, `DELETE` or `OPTIONS` (bare `200`, w8-routine/319), on a file, a missing file or a route-redirect path | `DYNAMIC` |  |
| A suspended static site (`503`, `x-render-routing: suspend-by-user`) | `BYPASS` to `GET`/`HEAD` (with `vary: accept-encoding`), `DYNAMIC` to `POST` | no `rndr-id`, no `Retry-After`, no `Cache-Control`, 256-byte HTML page; `http://` redirect read `EXPIRED`/`HIT`; re-verified 2026-12-05 ([suspended-response.md](suspended-response.md)) |
| A suspended web service (`503`) | `DYNAMIC` across `GET`/`HEAD`/`POST` (`suspend-by-user`, 256 B; `suspend`, 243 B) | re-checked 2026-12-05 across 13 owner-suspended and 2 platform-suspended web services: every one read `DYNAMIC` with no `rndr-id`, no `x-render-origin-server`, no `Retry-After`, and no `Cache-Control` ([suspended-response.md](suspended-response.md)); the lone 2026-11-27 owner-suspended web service that read `BYPASS` with `rndr-id` was an outlier |
| A host no service owns over `https://`: `404` `Not Found`, `x-render-routing: no-server` | `DYNAMIC` | no `rndr-id` |

**Not captured:** a route rewrite to a file (no public site found with one), an external rewrite, a hashed asset under a long `Cache-Control` header rule, and a header rule that names `CF-Cache-Status` itself (it needs a Render account's own site).

## A caller's values

| Sent by the caller | What happened |
| --- | --- |
| `CF-Connecting-IP: 203.0.113.9` | refused before the app: `403`, `content-type: text/plain; charset=UTF-8`, `content-length: 17`, body `error code: 1000` and a newline (17 bytes), `cache-control: private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0`, `expires: Thu, 01 Jan 1970 00:00:01 GMT`, `referrer-policy: same-origin`, `x-frame-options: SAMEORIGIN`, `server: cloudflare`, `cf-ray`, `alt-svc`. No `rndr-id`: Render's proxy never saw it |
| `CF-Connecting-IP: hello` | the same `403` |
| `CF-Connecting-IP` with an empty value | `200`, reaches the app with Cloudflare's `cf-connecting-ip` |
| `CF-Connecting-IP: 203.0.113.9` over `http://` | the same `403`, before the `301` |
| `CF_Connecting_IP: 203.0.113.9` (underscore) | `200`; the header does not reach the app |
| `CF-Connecting-IPv6: 2001:db8::9` | `200`; the header does not reach the app |
| `CF-IPCountry: KP`, `CF-Ray: 0000000000000000-AAA`, `CF-Visitor: {"scheme":"http"}`, `True-Client-IP: 203.0.113.10` | each overwritten: `US`, a fresh ray, `{"scheme":"https"}`, `<client>` |
| `CDN-Loop: forged` | `forged, cloudflare; loops=1`: Cloudflare keeps the list and adds itself |
| `CDN-Loop: cloudflare; loops=1` | `cloudflare; loops=2` |
| `CDN-Loop: cloudflare` | `cloudflare; loops=1` |
| `CDN-Loop: foo, cloudflare; loops=3` | `foo, cloudflare; loops=4` |
| `CDN-Loop: Cloudflare; loops=2` | `Cloudflare; loops=3` (the caller's case is kept) |
| `CDN-Loop: cloudflare;loops=2;x=y` | `cloudflare; loops=3; x=y` (parameters re-joined with `; `) |
| `CDN-Loop: cloudflare; x=y` | `cloudflare; x=y; loops=1` |
| `CDN-Loop: cloudflare; loops=abc` | `cloudflare; loops=1` |
| `CDN-Loop: cloudflare; loops=2, cloudflare; loops=5` | `cloudflare; loops=3, cloudflare; loops=6` |
| `CDN-Loop: foo;loops=2` | `foo; loops=2, cloudflare; loops=1` |
| `CDN-Loop: cloudflare; loops=15` | `cloudflare; loops=16` |
| `CDN-Loop: cloudflare; loops=16` (or 17–20) | the `403` `error code: 1000` |
| two `CDN-Loop` lines, `a` and `b` | the app read `a, cloudflare; loops=1`; whether Cloudflare or the echo dropped `b` is not known |

## A path that decodes to a NUL (w8-routine/488)

**Captured:** 2026-12-23 and 2026-12-24 05:17 UTC, with `curl -g`, on `wc3v.onrender.com` (a static site), `httpbin.onrender.com` (a web service), `api.render.com` and `dashboard.render.com`.

Every host answers a path holding `%00` (`/a%00b`, `/x%00`, `/%00`, `/a/%00/b`, `/%2F%00`, `/a%0000`, and `/a%00b?x=1`) with Cloudflare's own page, before the service, its rules or a loop check (`CDN-Loop: cloudflare; loops=16` too). The same answer comes over HTTP/2 and HTTP/1.1, over `https://` and over `http://` (no `301` first), and to `GET`, `HEAD` and `POST`:

- `400`, `server: cloudflare`, `content-type: text/html`, `content-length: 155` and `cf-ray: -`. Over HTTP/1.1, `Connection: close`. There is no `rndr-id`, `cf-cache-status`, `cache-control` or `alt-svc`.
- The body is 155 bytes, each of its seven lines ending in CRLF:

  ```text
  <html>
  <head><title>400 Bad Request</title></head>
  <body>
  <center><h1>400 Bad Request</h1></center>
  <hr><center>cloudflare</center>
  </body>
  </html>
  ```

A NUL in the query passes (`/llms.txt?q=%00` serves the file), and so do `/a%01b`, `/a%2500b` and an overlong `/%c0%80`, which do not decode to a NUL. bex's entrypoint plugin answers the same way (`frontRefusal` in `clientipheaders.go`). Its access log keeps the request's `Rndr-Id`, as for a loop refusal.

## Methods, dot segments and header fields Cloudflare answers itself (w8-routine/498)

**Captured:** 2026-12-24 21:38–22:09 UTC, with `curl` 8.5.0 over HTTP/2 and HTTP/1.1, on `wc3v.onrender.com` and `create-react-app.onrender.com` (static sites) and `httpbin.onrender.com` (a web service). No answer below carries an `rndr-id`, so none reached Render's proxy. Every one comes ahead of the plain-HTTP `301`, and every one carries `server: cloudflare`.

| Request | Render's answer |
| --- | --- |
| `TRACE` | `405`, `content-type: text/html`, `content-length: 155`, `cf-ray: -`, the `405 Not Allowed` page below. Over HTTP/1.1 the status line reads `HTTP/1.1 405 Not Allowed` and the connection closes. |
| a method holding anything but `A`–`Z`, `_` and `-` (`get`, `Get`, `GET2`, `*`) | the `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488), `cf-ray: -`, `Connection: close` over HTTP/1.1 |
| a path whose `..` segment, followed by a `/`, climbs above the root, read decoded and with repeated slashes merged: `/../`, `/a/../../b`, `/%2e%2e/`, `/.%2e/`, `/..%2f`, `//../`, `/a//../../`, `/a/./../../` | the same `400` page, also ahead of `TRACE`'s `405` |
| `PURGE` | `400`, `content-type: text/html; charset=UTF-8`, the same 155-byte page, the `cache-control`, `expires`, `referrer-policy` and `x-frame-options` of the `1000` refusal, and a real `cf-ray` |
| `CONNECT` | over HTTP/2 the `400` page with `cf-ray: -`; over HTTP/1.1 a `400`, `text/plain; charset=UTF-8`, `error code: 1045` and a newline, with the `1000` refusal's cache headers and a real `cf-ray` |
| `CDN-Loop: cloudflare; loops=16` | the `403` `error code: 1000` of [§ A caller's values](#a-callers-values), after `PURGE` and `CONNECT` |
| a web service, 257 header fields (`Host` counted, and each line of a repeated name) | `400`, `content-length: 0`, `cache-control: private, no-store` and a real `cf-ray`; 256 reach the service |
| a static site, 256 header fields | the same, with `vary: accept-encoding` (at 257 and more too); 255 reach the site |
| any other uppercase method (`FOO`, `TRACK`, `DEBUG`, `NOTIFY`, `SUBSCRIBE`, `M-SEARCH`, `BPROPFIND`, `X_Y`, `A-`, `PRI`) | `405`, `content-length: 0`, `cf-cache-status: DYNAMIC` and a real `cf-ray`, after the header-field count |

Every method in the IANA HTTP method registry but `CONNECT`, `TRACE` and `PRI` reaches the service: `ACL`, `BASELINE-CONTROL`, `BIND`, `CHECKIN`, `CHECKOUT`, `COPY`, `DELETE`, `GET`, `HEAD`, `LABEL`, `LINK`, `LOCK`, `MERGE`, `MKACTIVITY`, `MKCALENDAR`, `MKCOL`, `MKREDIRECTREF`, `MKWORKSPACE`, `MOVE`, `OPTIONS`, `ORDERPATCH`, `PATCH`, `POST`, `PROPFIND`, `PROPPATCH`, `PUT`, `QUERY`, `REBIND`, `REPORT`, `SEARCH`, `UNBIND`, `UNCHECKOUT`, `UNLINK`, `UNLOCK`, `UPDATE`, `UPDATEREDIRECTREF` and `VERSION-CONTROL`. A trailing `..` passes and is served as the cleaned path (`/..`, `/a/..`, `/a/../..`), and so do `/a/../b`, `/.../` and `/?x=/../`. `/..;/` gets a 221 KB Cloudflare block page with a `403` instead, which bex does not reproduce.

The `TRACE` page, 155 bytes, each line ending in CRLF:

```text
<html>
<head><title>405 Not Allowed</title></head>
<body>
<center><h1>405 Not Allowed</h1></center>
<hr><center>cloudflare</center>
</body>
</html>
```

bex's entrypoint plugin answers each row in the same order (`edgeRefusal` in `clientipheaders.go`), and a static site's redirect and marker instances answer its 256th field (`staticSiteFieldsRefused`). Four differences stay, parked with [w8-routine/498](../../.pm/w8-routine/blocked/498.md) for the user:

- Traefik's entrypoint decodes `%2e` and cleans `.` and `..` segments out of the path before any middleware (`sanitizePath`, on by default in v3.7.17), so the plugin sees `/../` and `/%2e%2e/` as `/` and they are served as the root. Only a climb behind an escaped slash, `/..%2f`, is still refused. The platform's own rules on the same entrypoints rely on that cleaning (`deploy/gitops/charts/obs-sign-in-edge/edge.yaml`).
- Traefik's entrypoint answers `CONNECT` with an empty `501` and no `server` before any middleware (`denyConnect`).
- Go's server writes `TRACE`'s HTTP/1.1 status line as `405 Method Not Allowed`.
- A static site's answer to 257 or more header fields is the web service's, with no `vary`: the entrypoint refuses it before the static site's route runs.

**Walked on production** on 2026-12-25 04:15–04:20 UTC, pin `4bfa55e7c815`, on a disposable Free static site and web service in `bex-canary`, with Render's `wc3v.onrender.com` and `httpbin.onrender.com` read in the same minutes ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)). Every row above answered as Render's, over HTTP/2, HTTP/1.1 and `http://`. The four differences still hold on bex's own Traefik build (§ A request target Go cannot parse, below), whose patches do not touch these rows. Two more showed up. Render's HTTP/1.1 refusals that keep the connection carry `Connection: keep-alive`, as all its answers do ([w8-routine/508](../../.pm/w8-routine/done/508.md)). And a bex web service's request log listed each refused request with a request id its answer never carried, where Render's answers carry no `rndr-id`. Since [w8-routine/509](../../.pm/w8-routine/done/509.md) the plugin marks each refusal on the request the access log records, and the log shipper drops the marked lines, so no request log lists one ([ADR010 § Log labels](../ADR010-observability.md#log-labels-and-the-cardinality-budget)).

## A request target Go cannot parse, and `*` (w8-routine/m993)

**Captured:** 2026-12-24 23:12–23:18 UTC, with `curl` 8.5.0 and `--path-as-is` over HTTP/2 and HTTP/1.1, on `wc3v.onrender.com` and `create-react-app.onrender.com` (static sites), `httpbin.onrender.com` (a web service) and `api.render.com`. Every host answered every row alike, and no answer below carries an `rndr-id`, so none reached a service. The commands: `curl -g --path-as-is --http2 https://<host>/%zz`, the same with `--http1.1` and over `http://`, `-X HEAD`/`-X POST`/`-X TRACE` for the order, and `--request-target` for `*` and the absolute form.

**The rule.** Go's server refuses a path holding a `%` that two hex digits do not follow; Render's hosts split those targets in two:

- Cloudflare's front answers the target with its own `400` page unless the target ends inside its first bad escape. A `?` or `#` counts as a byte that is not hex, and a bad escape in the query passes.
- A target whose one fault is an escape its end cuts short (`%`, or `%` and one hex digit, as its last bytes, every earlier escape well formed) is passed on to Render's proxy, a Go server, which cannot parse it either. Over HTTPS the proxy resets it, and Cloudflare answers `520`. Over plain HTTP Cloudflare passes on the proxy's own plain-text `400`.

| Request | Render's answer |
| --- | --- |
| a bad escape the target does not end in: `/%zz`, `/a%G1b`, `/%zz/b`, `/%e/x`, `/a%/b`, `/%ez`, `/%%41`, `/50%off`, `/sale-20%-off.html`, `/%z`, `/a%g`, `/%2z`, `/%z2`, `/%e%`, `/%%`, `/%zz%e`, `/%e%41`, `/%e/`, `/%e?x=1`, `/a%?x`, `/a%2?x` | the `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488) (155 bytes, md5 `38b4930f…`), `server: cloudflare`, `content-type: text/html`, `cf-ray: -`, and over HTTP/1.1 `Connection: close`. The same to `GET`, `HEAD` and `POST`, over `https://` and over `http://`, where it comes ahead of the `301`. |
| an escape the target's end cuts short, over `https://`: `/%e`, `/a%2`, `/100%`, `/%`, `/%E`, `/%41%e`, `/a%2F%` | `520`, `content-type: text/plain; charset=UTF-8`, `content-length: 16`, the body `error code: 520` and a newline, the `cache-control`, `expires`, `referrer-policy` and `x-frame-options` of the `1000` refusal, a real `cf-ray` and `alt-svc`. Over HTTP/1.1 the status line reads `HTTP/1.1 520 <none>` and the connection stays open. |
| the same over `http://` | `400`, `content-type: text/plain; charset=utf-8`, chunked, the body `400 Bad Request` (15 bytes, Go's), a real `cf-ray`, `cf-cache-status: DYNAMIC` on the web service and `BYPASS` with `vary: accept-encoding` on a static site, ahead of the `301` |
| `OPTIONS *`, `GET *`, `HEAD *`, `TRACE *` | the `400` page, over both protocols and over `http://`; `OPTIONS /` reaches the service |
| a target that is neither a path nor an absolute URL: `foo`, `a/b`, `*?x`, `**`, `http://<host>:abc/` (HTTP/1.1), and the `:path` `foo`, `*?x` or `**` over HTTP/2 | the `400` page |
| an absolute-form target over HTTP/1.1: `GET https://<host>/%zz`, `GET https://<host>/%e` | as its path: the `400` page, then the `520` |

**The order.** The `400` page comes ahead of every other refusal Cloudflare makes: `TRACE /%zz`, `PURGE /%zz`, `FOO /%zz`, `get /%zz`, `/%zz` with `CDN-Loop: cloudflare; loops=16` or 257 header fields, and `OPTIONS *` with that `CDN-Loop`, all get it. A cut-short escape comes after them. `TRACE /%e` gets the `405` page of [§ Methods, dot segments and header fields](#methods-dot-segments-and-header-fields-cloudflare-answers-itself-w8-routine498), `PURGE /%e` PURGE's `400`, `get /%e`, `/%00%e` and `/../%e` the `400` page, `/%e` with `CDN-Loop: cloudflare; loops=16` the `403` `error code: 1000`, and `/%e` with 257 header fields the empty `400` (with `vary: accept-encoding` on a static site). `FOO /%e` gets the `520`, so it comes before the `405` of a method Cloudflare does not pass.

**The connection.** Over HTTP/2 the next stream on the same connection is served after each answer. Over HTTP/1.1 the connection stays open after the `520` and closes after the `400` page (`curl --http1.1` sending a refused URL and `/headers` in one run: one connection, then a new one after the `400` page).

**Controls.** `/?q=%zz` and `/?q=50%` reach the service, and so does a well-formed escape (`/%41nything`); `/%25zz` is an ordinary miss with an `rndr-id`.

**bex answers** every row the same way since the tenant edge runs bex's own Traefik build ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), w8-routine/m993). The patched Go server answers before any Traefik handler, so no row reaches the service, its request log or another entrypoint's backend. The `400` page comes with `server: cloudflare`, `cf-ray: -` and, over HTTP/1.1, `Connection: close`. A cut-short escape gets the `520` with Cloudflare's body and cache headers and a minted `cf-ray` (16 hex, `-FRA`) over HTTPS, with the connection kept open, and the plain-text `400` with a minted `cf-ray` and `cf-cache-status: DYNAMIC` over plain HTTP. Each comes ahead of the `301`, and the next HTTP/2 stream is served. A cut-short escape comes after Cloudflare's other refusals, in Render's order, since the build's patch `0004` ([w8-routine/501](../../.pm/w8-routine/blocked/501.md), 2026-12-25): `get /%e`, `/%00%e` and `/../%e` get the `400` page with `cf-ray: -`, `TRACE /%e` the `405` page, `PURGE /%e` PURGE's `400`, `/%e` with `CDN-Loop: cloudflare; loops=16` the `403` `error code: 1000`, and `/%e` with 257 header fields the empty `400`, each of the last three with a minted `cf-ray`, and `FOO /%e` the `520`. The server answers before Traefik routes, so it cannot tell a static site from a web service. **Walked on production** on 2026-12-25 with pin `4bfa55e7c815` ([w8-routine/m993/t005](../../.pm/w8-routine/done/m993/done/t005.md)). A disposable Free static site and web service in `bex-canary`, and a sandbox-shaped `onbex.co` host, gave every row above and its controls over HTTP/2, HTTP/1.1 and `http://`, and no refused row was in the web service's request log. These differences stay:

- A static site's answers to a cut-short escape are a web service's: over plain HTTP it reads `cf-cache-status: DYNAMIC` with no `vary`, with 256 header fields it gets the cut-short escape's answer where Render's static sites give the empty `400`, and with 257 or more its empty `400` has no `vary: accept-encoding` ([w8-routine/501](../../.pm/w8-routine/blocked/501.md)).
- The plain-HTTP `400` carries a `content-length` where Render's is chunked, and no answer carries `alt-svc` ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211).

## The HTTP/1.1 reason phrase (w8-routine/502)

**Captured:** 2026-12-25 04:34–04:36 UTC, with `curl` 8.5.0 over HTTP/1.1, on `httpbin.onrender.com` (a web service): `curl --http1.1 -s -o /dev/null -D - https://httpbin.onrender.com/status/<code>` for every code from 100 to 599 and for 600, 650, 700 and 999, the same with `--http1.0` for `413` and `425`, and a 2 MB `POST /post` with `Expect: 100-continue`. HTTP/2 carries no reason phrase. Re-read at 10:38 UTC for 102, 103, 199, 599, 600, 650, 700 and 999 on two more web services, `httpbin-1.onrender.com` (gunicorn 19.9.0) and `go-httpbin.onrender.com` (Go's server), since `httpbin.onrender.com`'s own server (uvicorn) cannot write a code past 599 ([w8-routine/510](../../.pm/w8-routine/done/510.md)).

**The rule.** Cloudflare writes its own reason phrase with the code the service answered, whatever phrase the service wrote: Go's `StatusText` where the two agree, its own words for four codes, nginx's for three, and `<none>` for every code it has no phrase for.

| Code | Render's status line |
| --- | --- |
| `200`–`202`, `204`–`208`, `226`, `300`–`305`, `307`, `308`, `400`–`412`, `415`, `417`, `418`, `421`–`424`, `426`, `428`, `429`, `431`, `451`, `500`–`508`, `510`, `511` | Go's `StatusText`, such as `HTTP/1.1 418 I'm a teapot` |
| `203`, `413`, `414`, `416` | `203 Non Authoritative Information`, `413 Payload Too Large`, `414 URI Too Long`, `416 Range Not Satisfiable` (Go: `Non-Authoritative Information`, `Request Entity Too Large`, `Request URI Too Long`, `Requested Range Not Satisfiable`) |
| `495`, `496`, `497` | `495 HTTPS Certificate Error`, `496 HTTPS No Certificate`, `497 HTTP Request Sent to HTTPS Port` (Go has none) |
| every other code from `200` to `599`: `209`–`225`, `227`–`299`, `306`, `309`–`399`, `419`, `420`, `425`, `427`, `430`, `432`–`450`, `452`–`494`, `498`, `499`, `509`, `512`–`599` | `<none>`, such as `HTTP/1.1 425 <none>` (Go: `425 Too Early`) and `HTTP/1.1 599 <none>` (Go: `599 status code 599`) |
| `100` | `HTTP/1.1 100 Continue`, ahead of the `200` |
| `600` to `999` | `<none>`, such as `HTTP/1.1 600 <none>` and `HTTP/2 600`, with the app's own headers (`httpbin-1.onrender.com`). `httpbin.onrender.com` reads Render's proxy's own empty `502 Bad Gateway`, because its server, uvicorn, closes the connection without writing a byte for any code past 599 (`KeyError: 600` in uvicorn 0.34.0), and go-httpbin refuses such a code with its own `400` |
| every other code from `101` to `199`, as the app's final code | no interim reaches the client, and no `1xx` status line: Cloudflare's `520 <none>` (`error code: 520`) from gunicorn, Render's proxy's empty `502` from uvicorn, and `200 OK` from go-httpbin, which writes the code as an interim and then `200` ([§ An app's interim answers](#an-apps-interim-answers-w8-routine513)) |

An HTTP/1.0 request gets the same phrase (`HTTP/1.1 425 <none>`, `HTTP/1.1 413 Payload Too Large`), in a status line that reads `HTTP/1.1` ([w8-routine/508](../../.pm/w8-routine/done/508.md)). The `520` Cloudflare answers a cut-short escape with reads `HTTP/1.1 520 <none>` too ([§ A request target Go cannot parse, and `*`](#a-request-target-go-cannot-parse-and--w8-routinem993)).

**bex answers** with the phrases above, `<none>` included, since the tenant edge runs the build's `bex.3` index, whose patch `0005` makes Go's `writeStatusLine` write them in every HTTP/1.x status line, an app's code, Traefik's own answers and the patched server's alike ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/502](../../.pm/w8-routine/done/502.md)). Before it, bex wrote Go's: `520 status code 520`, `425 Too Early`, `413 Request Entity Too Large`. **Walked on production** on 2026-12-25 ([w8-routine/502](../../.pm/w8-routine/done/502.md)): once Argo rolled the tenant Traefik onto `bex.3`, a disposable web service in `bex-canary` answering 24 codes over HTTPS read the status line `httpbin.onrender.com` read in the same minute, and the edge's own `/100%` read `520 <none>` on it, on an unknown host and on a sandbox-shaped host. An app's code past 599 reads the same on both: on a disposable Free web service of the `kennethreitz/httpbin` image, the server `httpbin-1.onrender.com` runs, `600`, `650`, `700` and `999` read `HTTP/1.1 <code> <none>` and `HTTP/2 <code>` on bex and on Render in the same minute ([w8-routine/510](../../.pm/w8-routine/done/510.md)), and `TestStatusLinesOnTheDeployedTraefik` pins `600 <none>` and `999 <none>`. An app's `1xx` gets the answers of [§ An app's interim answers](#an-apps-interim-answers-w8-routine513).

## The connection and the version of an HTTP/1.x answer (w8-routine/508)

**Captured:** 2026-12-25 03:55–04:00 UTC on `wc3v.onrender.com` (a static site), `httpbin.onrender.com` (a web service) and `api.render.com` ([w8-routine/m993/t006](../../.pm/w8-routine/done/m993/done/t006.md)), and 08:04–08:10 UTC on the first two, with `curl` 8.5.0: `curl --http1.1` and `curl --http1.0 -s -o /dev/null -D -`, with and without `-H 'Connection: keep-alive'` or `-H 'Connection: close'`, and two URLs in one `curl -v` run to see whether the connection is reused.

| Request | Render's answer |
| --- | --- |
| HTTP/1.1, an answer that keeps the connection: a `200`, `204`, `304` or `404`, a `HEAD`'s `405`, a chunked stream (`/stream/2`), plain HTTP's `301`, the `520` of a cut-short escape (`/100%`), Render's proxy's `502` | `Connection: keep-alive`, and the next request is served on the same connection |
| HTTP/1.1 with `Connection: close`, and Cloudflare's `400` page (`/%zz`) | `Connection: close`, and the connection closes |
| HTTP/1.0, with or without `Connection: keep-alive`: a `200`, a stream, the `400` page; and without it plain HTTP's `301` and the `520` | an `HTTP/1.1` status line (`HTTP/1.1 200 OK`, `HTTP/1.1 520 <none>`) with `Connection: close`, and the connection closes; a stream is sent with neither `content-length` nor chunks, up to the close. With `Connection: keep-alive`, Cloudflare's own answers keep it ([§ An HTTP/1.0 request that asks for keep-alive](#an-http10-request-that-asks-for-keep-alive-w8-routine524)) |

HTTP/2 carries no `Connection` header.

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.4` index, whose patch `0006` writes `HTTP/1.1` in every HTTP/1.x status line, `Connection: keep-alive` or `Connection: close` in every final answer, and closes every HTTP/1.0 connection ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/508](../../.pm/w8-routine/done/508.md)). Before it, bex wrote Go's: an HTTP/1.1 answer that kept the connection carried no `Connection` header, and an HTTP/1.0 request read `HTTP/1.0 404 Not Found` with none, its connection kept when it asked for keep-alive and the answer had a length. A protocol switch keeps the app's `Connection: Upgrade`, and an app's own `Connection` header never reaches the client, as on Render, since Traefik's forwarder drops it as hop-by-hop. **Walked on production** on 2026-12-25 08:59–09:00 UTC ([w8-routine/508](../../.pm/w8-routine/done/508.md)): once Argo rolled the tenant Traefik onto `bex.4`, a disposable Free web service and static site in `bex-canary` and a sandbox-shaped host read every row above as `httpbin.onrender.com` and `wc3v.onrender.com` did in the same minute, connection reuse included, and the web service saw no `Connection` header over HTTP/1.1 or HTTP/1.0. Plain HTTP sent to port 443 gets an answer of its own ([§ Plain HTTP sent to port 443](#plain-http-sent-to-port-443-w8-routine512)).

## An HTTP/1.0 request that asks for keep-alive (w8-routine/524)

**Captured:** 2026-12-26 06:00–06:10 UTC on `httpbin.onrender.com`, `go-httpbin.onrender.com` and `wc3v.onrender.com` (a static site), request lines written by hand over TLS (HTTP/1.1 by ALPN) and as plain HTTP to port 80, each followed on the same connection by an HTTP/1.1 `GET` to see whether it is served. Every request is HTTP/1.0 with `Connection: keep-alive` (or `Keep-Alive`) unless a row says otherwise.

| Request | Render's answer |
| --- | --- |
| Cloudflare's own answers: port 80's `301` and `307` (a web service's, a static site's, an unknown host's), the `403` to a request with no `Host` (TLS and port 80, an absolute-form target, `HEAD`, a `POST` with its body), `PURGE`'s `400`, error `1000`, `FOO`'s empty `405`, the empty `400` of a control byte in a value, the empty `400` of 257 header fields, and over TLS the `520` of a cut-short escape | `Connection: keep-alive`, and the next request on the connection is served |
| an app's answer that reaches the client with no length: `/headers`, `/get`, `/stream/2`, an empty `/status/404`; `/html` to `Accept-Encoding: identity`; a static site's page and its `301` to another host | `Connection: close`, read to the close |
| an answer passed on with a length or no body: `/bytes/10`, `/image/png`, `/gzip` to `gzip`, the proxy's Brotli `/html` to `br`, `/status/204`, `/status/304`, a `HEAD`'s `405` and `HEAD /html`, Render's proxy's empty `502`; the unknown host's `404` over TLS; a static site's `/favicon.ico` | `Connection: keep-alive`, and the next request served ([w8-routine/532](../../.pm/w8-routine/done/532.md)) |
| Cloudflare's `520` for an app's malformed interim (`httpbin-1.onrender.com/status/102`) | `Connection: keep-alive`, and the next request served |
| the front's pages: the `400` page (`/%zz`), `TRACE`'s `405`, the `501` page, a transfer coding beside a `Content-Length`; on port 80 the plain-text `400` of a cut-short escape | `Connection: close`, and the connection closes |
| `Connection: keep-alive, close`, `Connection: close`, or no `Connection` | `Connection: close`, and the connection closes |
| the `403` to a request with no `Host` whose declared or chunked body is still on its way | `Connection: keep-alive` at once. Over TLS the front waits for the rest: once it arrives within 5 s the next request is served, and otherwise the connection ends 5 s after the answer with no TLS close. On port 80, and for an absolute-form target over TLS, the connection closes at once |
| `PURGE` with a declared body still on its way, HTTP/1.1 too | `Connection: keep-alive` at once, then the connection closes; error `1000`, `FOO`'s `405` and 257 header fields wait for the body ([§ A refusal while the request's body is on its way](#a-refusal-while-the-requests-body-is-on-its-way-w8-routine533)) |
| without keep-alive, the `403` over TLS to a `POST` whose chunked body is still on its way | `Connection: close`; the connection closes once the last chunk arrives, or 5 s after the answer with no TLS close |

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.13` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/524](../../.pm/w8-routine/done/524.md)): its patch `0013` keeps an HTTP/1.0 connection that asks for keep-alive after an answer the edge marks as Cloudflare's own with `Connection: keep-alive`, when it has a length, and the edge plugin marks port 80's redirect and its own refusals. An app's answer still closes the connection, since Traefik's forwarder drops an app's `Connection` header. A marked answer to a request whose body is still on its way goes out at once and the connection closes, but over TLS the `403` waits for the rest of the body, a chunked one too, and keeps the connection once it arrives. `TestHTTP10KeepAliveOnTheDeployedTraefik` pins the rows on bex's build, and `bex.12` fails it. Before it, bex closed every HTTP/1.0 connection with `Connection: close`, and over TLS the `403` closed at once on a chunked body. **Walked on production** on 2026-12-26 07:51–07:52 UTC ([w8-routine/524](../../.pm/w8-routine/done/524.md)), once Argo rolled the tenant Traefik onto `bex.13` (pinned in `2d436afcf3`, keeping 10 of 10 fresh connections from 07:50:46 UTC): 34 rows sent to port 80 and over TLS of `sbx-00000000000000000000--8080.onbex.co` and `httpbin.onrender.com`, each followed by an HTTP/1.1 request on its connection, read the same status line, `Connection` value and reuse but for `TRACE`'s reason phrase ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)), and the linger rows ended the connection at the same moments in the same way. Before the roll 27 of them differed.

**Read again** on 2026-12-26 23:14–23:15 UTC ([w8-routine/532](../../.pm/w8-routine/done/532.md)) on `go-httpbin.onrender.com`, `httpbin-1.onrender.com` (gunicorn), `httpbin.onrender.com` (uvicorn) and `wc3v.onrender.com`, request lines written by hand over TLS, each HTTP/1.0 with `Connection: keep-alive` and followed by an HTTP/1.1 `GET` on its connection: Cloudflare keeps the connection after every answer with a length or no body, its own and one it passes on alike, and closes it after one with no length. Kept: go-httpbin's `304`, gunicorn's `HEAD /html`, which reads no length, its `/image/png` (8090 bytes) and its `/html` to `Accept-Encoding: br` (the proxy's Brotli body, 1894 bytes), go-httpbin's `/gzip` to `gzip` (402 bytes), the `520` of gunicorn's final `102` (16 bytes), Render's proxy's empty `502` for uvicorn's `/status/102`, and the static site's `/favicon.ico` (15406 bytes). Closed, read to the close: `/html` to `Accept-Encoding: identity` on go-httpbin and gunicorn, a type Render's proxy compresses for Cloudflare, whatever the client takes, and the static site's page and its `301` to another host.

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.22` index with the edge plugin of [w8-routine/532](../../.pm/w8-routine/done/532.md) ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). The plugin's redirect instance, which leads every tenant host's route and the unknown host's, marks each answer it passes on to an HTTP/1.0 request with `Connection: keep-alive`, so patch `0013` keeps the connection when the answer has a length or no body, and an answer of a type the edge compresses, which reaches a client that does not take Brotli with no length ([§ An answer's framing](#an-answers-framing-w8-routine531)), closes it. Patch `0018` marks the `520` that replaces a malformed interim, whose header Cloudflare writes in place of the handlers'. A request that asks for an upgrade keeps its `101`'s own `Connection`. To a client that takes Brotli bex's edge gzips (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)), and a gzipped body keeps the connection when Go's server gives it a length, as a short one gets, where Render's Brotli body reads its own. `TestHTTP10KeepAliveOnTheDeployedTraefik`'s web-service rows pin it: `bex.20` with the plugin before it fails every app row that keeps the connection, and `bex.20` with this plugin the `520`. **Walked on production** on 2026-12-27 00:16–00:18 UTC ([w8-routine/532](../../.pm/w8-routine/done/532.md)), once Argo rolled the tenant Traefik onto `bex.22` (pinned in `ef518feb5d`, keeping 10 of 10 fresh connections from 00:15:32 UTC): 17 rows sent to disposable Free web services of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images, a disposable static site and an unknown host in `bex-canary`, and to `httpbin-1.onrender.com`, `httpbin.onrender.com`, `wc3v.onrender.com` and an unknown `onrender.com` host, each followed by an HTTP/1.1 request on its connection, read the same status line, `Connection` value and reuse, and before the roll 12 of them differed.

## A refusal while the request's body is on its way (w8-routine/533)

**Captured:** 2026-12-27 00:31–00:49 UTC on `httpbin.onrender.com` (a web service) and `wc3v.onrender.com` (a static site), request lines written by hand over TLS (HTTP/1.1 by ALPN) and as plain HTTP to port 80, with `Content-Length: 3` and the body left unsent, sent 0.5–1 s later or sent with the request, each followed on its connection by an HTTP/1.1 `GET` to see whether it is served. Every row is HTTP/1.1 unless it says otherwise.

| Request | Render's answer |
| --- | --- |
| `PURGE` whose declared or chunked body is still on its way, or only part of it came; HTTP/1.0 with keep-alive too; TLS and port 80 | its `400` at once (0.02–0.2 s) with `Connection: keep-alive`, and the connection closes at once, with a TLS close or a FIN; the body sent 0.5 s later finds it closed |
| `PURGE` with its 3-byte body in the request | the `400` with `Connection: keep-alive`, and the next request served. With 64 KiB sent with the request, the connection closes at once as above |
| `PURGE` with `Expect: 100-continue` | `100 Continue`, then the `400` at once with `Connection: keep-alive`, and the connection closes |
| error `1000` (`CDN-Loop: cloudflare; loops=16`), `FOO`'s empty `405`, the empty `400` of 257 header fields (256 on the static site) and, over TLS, the `520` of a cut-short escape (`POST /100%`); HTTP/1.0 with keep-alive too; TLS and port 80 | no answer while the body is on its way. Once it comes, 1 s later, the answer with `Connection: keep-alive`, and the next request served. To `Expect: 100-continue`, `100 Continue` at once first |
| those, with the body never sent | no answer; the connection ends about 15.1 s after the header, with no TLS close |
| the empty `400` of a control byte in a value beside a declared body still on its way; HTTP/1.0 with keep-alive too; TLS and port 80 | the `400` at once with `Connection: keep-alive`, and the connection closes at once |

**bex answered** on production (`bex.22`, `sbx-00000000000000000000--8080.onbex.co`, 00:33–00:43 UTC): Go's server reads up to 256 KB of a body the Handler left unread before it writes an HTTP/1.1 answer, so `PURGE` got no answer until its body came, or the 15 s gap ended the request with none. Since `bex.13` the server sent every answer the edge marks to HTTP/1.0 at once and closed the connection after it, so error `1000`, `FOO`'s `405` and 257 header fields answered an HTTP/1.0 keep-alive request at once and closed. To a client that waits for `100 Continue` each refusal came at once with `Connection: close` and no `100`, and the connection then waited for the body.

**bex answers** as Render's hosts do since the build's `bex.23` index and the edge plugin of [w8-routine/533](../../.pm/w8-routine/done/533.md) ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). Patch `0019` sends an answer the edge marks with `Connection: keep-alive` at once over HTTP/1.1, as `0013` does over HTTP/1.0, never held for a body on its way, and ends the connection after it unless the whole body came with the request. The refusals Cloudflare gives once the body has arrived read it first, up to 8 MiB: in the server, error `1000`, too many header fields and the `520` (`edgeRefuse`), and in the edge plugin, error `1000`, too many header fields, a method Cloudflare does not pass and a static site's field count (`readBody`). A client that waits for `100 Continue` reads it as the body is read. `TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik` pins the rows on bex's build, and `bex.22` with the plugin before it fails 26 of them. These differences stay:

- To a client that waits for `100 Continue`, `PURGE`'s `400` comes with no `100` before it and reads `Connection: close` ([w8-routine/534](../../.pm/w8-routine/534.md)).
- The control byte's `400` beside a declared body reads `Connection: close`, where Render's reads `keep-alive` before it closes. bex closes after it even when the whole body came, a signed-off difference ([§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516), ADR018 edge-headers (20)).
- A refusal whose body never comes ends 15 s after the header with a TLS close, as bex ends every request whose body stops coming, where Render's refusals end with none ([w8-routine/543](../../.pm/w8-routine/543.md)).
- Over HTTP/2 the edge reads no body before a refusal, as before; Render's was not read.

**Walked on production** on 2026-12-27 02:26–02:30 UTC ([w8-routine/533](../../.pm/w8-routine/done/533.md)), once Argo rolled the tenant Traefik onto `bex.23` (pinned in `1479cbfc40`, answering 10 of 10 fresh connections at once from 02:25:48 UTC): 40 rows sent over TLS and to port 80 of `sbx-00000000000000000000--8080.onbex.co`, and to `httpbin.onrender.com` at 00:31–00:46 and 02:30–02:33 UTC, read the same status, `Connection` value, timing and connection end or reuse but for the three differences above: `PURGE` to `Expect: 100-continue` (3 rows), the control byte's `400` (3 rows) and the 15 s cut (2 rows). On `bex.22`, 22 of the 35 rows read before the roll differed.

## Plain HTTP sent to port 443 (w8-routine/512)

**Captured:** 2026-12-25 09:01 UTC on `wc3v.onrender.com` and `httpbin.onrender.com` ([w8-routine/508](../../.pm/w8-routine/done/508.md)), and 12:17–12:43 UTC on `httpbin.onrender.com`, with `curl --http1.1 -D - http://<host>:443/` and request lines written by hand over a TCP socket to port 443, then to ports 8443, 2053 and 2096. No answer below carries an `rndr-id`, so none reached Render's proxy.

| Request, as plain HTTP to port 443 | Render's answer |
| --- | --- |
| every request Cloudflare's front reads: `GET`, `HEAD`, `POST` (with a body, chunked, with `Expect: 100-continue` or `Expect: foo`), `PURGE`, `DELETE`, `OPTIONS /`, `PRI /`, `CONNECT /`, a method Cloudflare does not pass (`FOO`, `M-SEARCH`, `X_Y`), HTTP/1.0 with or without `Host` or keep-alive, `HTTP/1.2`, an absolute-form target, an unknown host, a WebSocket or `h2c` upgrade, `CDN-Loop: cloudflare; loops=16`, 257 header fields, a bare LF for each CRLF, a cut-short escape (`/100%`, `/%e`, `PURGE /%e`), `/..`, `/a/../b`, a NUL or a bad escape in the query, `/a%01b`, a 16,000-byte path | `400`, `Server: cloudflare`, `Content-Type: text/html`, `Content-Length: 253`, `Connection: close`, `CF-RAY: -`, and the page below; `HEAD` gets no body. A second request sent with the first is never answered. |
| what Cloudflare's front refuses first: a method holding anything but `A`–`Z`, `_` and `-` (`get /`, `get /100%`), a path that decodes to a NUL or climbs above the root (`/a%00b`, `/%00%e`, `/../`, `/%2e%2e/`, `/..%2f`, `//../`, `http://<host>/../`), a bad escape (`/%zz`), `*` (`OPTIONS *`, `GET *`, the HTTP/2 client preface), `foo`, `CONNECT <host>:443`; `TRACE /../` and `TRACE /%zz` too | the `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488), `cf-ray: -`, `Connection: close` |
| `TRACE /`, `TRACE /100%` | the `405` page of [§ Methods, dot segments and header fields](#methods-dot-segments-and-header-fields-cloudflare-answers-itself-w8-routine498), `cf-ray: -`, `Connection: close` |

The page, 253 bytes (md5 `20ad84d0…`), each line ending in CRLF:

```text
<html>
<head><title>400 The plain HTTP request was sent to HTTPS port</title></head>
<body>
<center><h1>400 Bad Request</h1></center>
<center>The plain HTTP request was sent to HTTPS port</center>
<hr><center>cloudflare</center>
</body>
</html>
```

It is nginx's answer to its `497` code, and it comes from the port: plain HTTP to 8443, 2053 and 2096 gets it too, as to every HTTPS port Cloudflare proxies (443, 2053, 2083, 2087, 2096 and 8443, [developers.cloudflare.com/fundamentals/reference/network-ports](https://developers.cloudflare.com/fundamentals/reference/network-ports/)). bex's load balancer listens on 80 and 443 alone. A request nginx cannot read at all keeps the answer it gets over HTTPS (a `400`, `501` or `505` page), and an HTTP/0.9 request gets the page alone, with no status line.

**bex answered** with Traefik's `404 page not found` (`text/plain`, `X-Content-Type-Options: nosniff`, `Connection: keep-alive`) on every host. Every router on the `websecure` entrypoint is a TLS one (`entryPoints.websecure.http.tls`), so the plain-HTTP server Traefik keeps on that entrypoint had none, and only the patched server's own refusals (`/%zz`, `*`, a cut-short escape) came before it.

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.5` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). Its patch `0007` has Go's server, on a listener whose port is one of Cloudflare's HTTPS ports, answer every request on a connection that is not TLS before any of Traefik's handlers, with the rows above in their order, and close the connection. `websecure` listens on 443, and on 8443 behind the production load balancer; `scripts/gitops-checks/traefik-websecure-listens-cloudflare-https-port.sh` keeps it on one of those ports and `web` on none. None of these requests reaches a router, a backend or the access log. **Walked on production** on 2026-12-25 13:46–13:50 UTC ([w8-routine/512](../../.pm/w8-routine/done/512.md)), two minutes after Argo rolled the tenant Traefik onto `bex.5`: a disposable Free web service in `bex-canary`, a sandbox-shaped host and an unknown `onbex.co` host each gave 54 of 68 request shapes the answer `httpbin.onrender.com` gave in the same minutes, and the web service's request log held none of them. Of the other 14, `TRACE`'s status line still reads `405 Method Not Allowed` ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)). A request Go's server could not read kept Go's own plain-text answer, as on every port, and a declared body the edge never read kept bex's connection open where Render resets it, until `bex.7` ([§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516)).

## An app's interim answers (w8-routine/513)

**Captured:** 2026-12-25 14:04–14:21 UTC with `curl` 8.5.0 over HTTP/1.1 and HTTP/2, `curl -v https://<host>/status/<code>` for `100`, `101`, `102`, `103` and `199`, on `go-httpbin.onrender.com` (go-httpbin, Go's server), `httpbin-1.onrender.com` (`kennethreitz/httpbin`, gunicorn 19.9.0) and `httpbin.onrender.com` (uvicorn). What each server writes was read on the wire with `nc`, the same servers run locally: `mccutchen/go-httpbin:2.26.0`, gunicorn 19.9.0 with gevent workers and a Flask app that returns the code, and uvicorn 0.34.0 under `httptools` and `h11`.

| What the app writes | Render's answer |
| --- | --- |
| go-httpbin: the code as an interim (`HTTP/1.1 102 Processing`, with its `Access-Control-Allow-*` and `Content-Type`), then `200 OK` | `200 OK` alone, with `rndr-id`, `x-render-origin-server: Render` and `cf-cache-status: DYNAMIC`; the client reads no interim, over HTTP/1.1 and HTTP/2, for `100`, `102`, `103` and `199` |
| gunicorn: the code as its final answer (`HTTP/1.1 102 PROCESSING`) with `Server`, `Date`, `Connection: keep-alive`, `Transfer-Encoding: chunked` and `Content-Type`, then its empty body's `0` chunk, and the connection kept open | Cloudflare's own `520` at once (about 0.25 s): `HTTP/1.1 520 <none>` or `HTTP/2 520`, `content-type: text/plain; charset=UTF-8`, `content-length: 16`, the body `error code: 520` and a newline, the `cache-control`, `expires`, `referrer-policy` and `x-frame-options` of the `1000` refusal, `server: cloudflare`, `cf-ray` and `alt-svc`, and no `rndr-id`, `x-render-origin-server` or `cf-cache-status`. No interim, for `100`, `102`, `103` and `199` |
| uvicorn under `h11`, as `httpbin.onrender.com`'s: no byte, as `h11` refuses a final `1xx` | Render's proxy's empty `502 Bad Gateway`, with `rndr-id`, `x-render-origin-server: Render` and `cf-cache-status: DYNAMIC` |
| gunicorn's final `101`, with no upgrade asked | Render's proxy's empty `502`, the same |

**Why the `520`** is inferred, not read. Render's proxy is a Go server ([§ A request target Go cannot parse, and `*`](#a-request-target-go-cannot-parse-and--w8-routinem993)), and Cloudflare reads it over HTTP/2 for an HTTPS request: a cut-short escape over HTTPS gets the `520` of a reset stream, as Go's HTTP/2 server resets a `:path` it cannot parse, and over plain HTTP the Go HTTP/1 server's `400`. Go's proxy passes an app's interim on with the app's header, and HTTP/2 forbids `Connection` in any message ([RFC 9113 § 8.2.2](https://www.rfc-editor.org/rfc/rfc9113#section-8.2.2)), so gunicorn's interim is malformed on that hop and Cloudflare answers `520`. go-httpbin's carries no such field, and Cloudflare drops it. Go's transport drops the `Transfer-Encoding` of an interim before its proxy sees it, so uvicorn under `httptools`, which writes gunicorn's answer without `Connection`, would get Render's proxy's empty `502` for the `0` chunk that follows; no Render app read here runs it.

**bex answered** an app's interim by passing it on, with the app's header, and then the final answer without the `Rndr-Id` the edge had set, since Go's proxy cleared the response header after each interim. gunicorn's final `102` read `HTTP/1.1 102 Processing` with its `Connection: keep-alive`, `Content-Type` and the moved `X-Render-Origin-Server`, then Traefik's `500 Internal Server Error`, once Go's transport read the `0` chunk as the next answer. Over HTTP/2 `curl` refused the interim's `connection` field (`(92) Invalid HTTP header field was received: frame type: 1, stream: 1, name: [connection]`), and the stream ended with `PROTOCOL_ERROR`.

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.6` index, whose patch `0008` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/513](../../.pm/w8-routine/done/513.md)) has Traefik's proxy, Go's `httputil.ReverseProxy`, pass no interim on and leave the response header alone. An interim holding a field HTTP/2 forbids (`Connection`, `Keep-Alive`, `Proxy-Connection`, `Transfer-Encoding`, `Upgrade`, a `TE` other than `trailers`) ends the round trip at once and gets the `520` above with the request's `cf-ray` and none of the edge's own headers, over HTTP/1.1, HTTP/2 and plain HTTP. `TestInterimAnswersOnTheDeployedTraefik` pins both rows on a web service's chain. **Walked on production** on 2026-12-25 15:09–15:10 UTC ([w8-routine/513](../../.pm/w8-routine/done/513.md)), once Argo rolled the tenant Traefik onto `bex.6`: disposable Free web services in `bex-canary` of the `kennethreitz/httpbin` and `mccutchen/go-httpbin:2.26.0` images read, for `/status/100`, `102`, `103` and `199` over HTTP/1.1 and HTTP/2, what `httpbin-1.onrender.com` and `go-httpbin.onrender.com` read in the same minute: the `520` with Cloudflare's header names but `alt-svc`, and the `200` alone with `rndr-id`. An interim HTTP/2 accepts followed by bytes that are no answer, a final `101`, and a connection closed with no byte got Traefik's error answer, until `bex.9` ([§ An answer the edge cannot pass on](#an-answer-the-edge-cannot-pass-on-w8-routine517)). This difference stays:

- The web service's request log lists the `520` (read on production). Whether Render's lists it was not read.

## An answer the edge cannot pass on (w8-routine/517)

**Captured:** 2026-12-25 18:22–18:35 UTC with `curl` 8.5.0 over HTTP/1.1 and HTTP/2, with and without `Accept-Encoding: gzip`, on `httpbin.onrender.com` (`/status/102` and `/status/600`, for which its uvicorn writes no byte) and `httpbin-1.onrender.com` (`/status/101`, gunicorn's final `101`, no upgrade asked). Each read Render's proxy's own answer, in this order:

```text
HTTP/1.1 502 Bad Gateway
Date: Fri, 25 Dec 2026 18:22:48 GMT
Content-Length: 0
Connection: keep-alive
rndr-id: 71410d2d-36d0-43d8
Server: cloudflare
x-render-origin-server: Render
cf-cache-status: DYNAMIC
CF-RAY: a6f9df90fb2afaf0-SJC
alt-svc: h3=":443"; ma=86400
```

There is no body, no `Content-Type` and no `vary`, and over HTTP/2 the same fields but `Connection`. Render's proxy is a Go server, and this is the default answer of Go's `httputil.ReverseProxy`, whose `ErrorHandler` writes `502` and nothing else for every error it meets: a round trip that fails (a connection closed with no byte, refused or reset, an answer it cannot read, such as the `0` chunk after a clean interim, a timeout) and a `101` it cannot pass on. Only the first and the `101` were read on Render: no Render app read here refuses a connection or stalls, so their answers are inferred from Go's. A body cut short after the header ends the connection on both, as Go's proxy aborts the handler.

**bex answered** with Traefik's `ErrorHandler` (`pkg/proxy/httputil/proxy.go`): `502 Bad Gateway` for an end of file or a network error, `504 Gateway Timeout` for a timeout and `500 Internal Server Error` for anything else, each with its phrase as a `text/plain; charset=utf-8` body. An app that closed with no byte or refused the connection read `502 Bad Gateway`, body `Bad Gateway`; gunicorn's final `101` and uvicorn under `httptools`'s final `102` read `500 Internal Server Error`, body `Internal Server Error`.

**bex answers** as Render's proxy does since the tenant edge runs the build's `bex.9` index, whose Traefik patch `traefik-patches/0001` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/517](../../.pm/w8-routine/done/517.md)) has Traefik's `ErrorHandler` write Go's default answer, the empty `502` with `Content-Length: 0`, for every error, the middlewares' header kept: `rndr-id`, `x-render-origin-server: Render`, `cf-cache-status: DYNAMIC`, `server: cloudflare` and the request's `cf-ray`. A client that went away keeps Traefik's `499`, which only the access log reads. `TestFailedRoundTripsOnTheDeployedTraefik` pins it on a web service's chain over HTTPS on HTTP/1.1 and HTTP/2 and over plain HTTP, for an app that closes with no byte, gunicorn's final `101`, uvicorn's final `102` and a refused connection, with and without `Accept-Encoding: gzip`. `bex.8`, the patch's first build, left `Content-Length` to Go's server, and on production (2026-12-25 19:37 UTC) a request that named no encoding got the empty `502` as a chunked body: the edge plugin flushes the header of an answer of no stated length as it is written. **Walked on production** on 2026-12-25 20:33 UTC ([w8-routine/517](../../.pm/w8-routine/done/517.md)), once Argo rolled the tenant Traefik onto `bex.9`: disposable Free web services in `bex-canary` of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` (uvicorn under `httptools`) images read, for `/status/101`, `/status/102` and `/status/600` over HTTP/1.1 and HTTP/2, with and without `Accept-Encoding: gzip`, what `httpbin-1.onrender.com` and `httpbin.onrender.com` read in the same minute: the status line, `Content-Length: 0`, no `Content-Type`, an empty body and the same header names but `alt-svc` and, with `gzip`, the compress middleware's `vary: Accept-Encoding`. Before the roll they read Traefik's `500` and `502` with their phrases. That `vary` is gone since the tenant edge runs `bex.12` ([§ An answer's `Vary`](#an-answers-vary-w8-routine522)).

## An answer's `Vary` (w8-routine/522)

**Captured:** 2026-12-26 04:15–05:27 UTC on `httpbin-1.onrender.com` (gunicorn) and `httpbin.onrender.com` (uvicorn under `httptools`), `curl` 8.5.0 over HTTP/2 and HTTP/1.1, with `Accept-Encoding: gzip`, `br`, `identity`, `gzip;q=0` and none.

Render's proxy lists `Accept-Encoding` in an answer's `Vary` by the answer's type, not by the request:

| Answer | `vary` |
| --- | --- |
| `text/html`, `text/plain`, `application/json`, `application/xml`, `image/svg+xml` (`/html`, `/json`, `/xml`, `/image/svg`, `/robots.txt`, `/deny`, `/encoding/utf8`, uvicorn's `/json` and `/html`), encoded or not | `vary: Accept-Encoding`, to every `Accept-Encoding` and to none |
| the same types at any status and size: `200` and `204` with no body, a `302`, `404`, `405`, `418` and `500`, a `POST`'s `500`, a `HEAD` | `vary: Accept-Encoding` |
| `image/png`, `image/jpeg`, `image/webp`, `application/octet-stream` (`/bytes/10`, `/range/100` of ASCII, `/stream-bytes/100`, a `206` of `/range/2000`), and their `HEAD` | none |
| no `Content-Type`: gunicorn's `304`s (`/etag/abc` with `If-None-Match`, `/cache` with `If-Modified-Since`), uvicorn's empty `200`, `204` and `500`, the proxy's own empty `502` ([§ An answer the edge cannot pass on](#an-answer-the-edge-cannot-pass-on-w8-routine517)) | none |
| an app's own `Vary` (`/response-headers?Vary=…` on `application/json`): `Origin`, `Origin, Accept-Encoding`, `*`, `Accept-Encoding`, `accept-encoding` | the app's field line first, then Render's own `vary: Accept-Encoding` as a second one, never folded into the app's, even beside the app's own `Accept-Encoding` |
| an answer the app encoded itself (`/gzip`, `/deflate`, `/brotli`; `go-httpbin.onrender.com`'s `/gzip` and `/response-headers` with a `Content-Encoding` of `gzip`, `deflate`, `br`, `zstd`, `identity` or `foo`, on `application/json`, `image/png` and `application/octet-stream`, w8-routine/528) | no `Vary` of Render's proxy's, and Cloudflare's `accept-encoding`, in lower case, whatever the type and the request's `Accept-Encoding`: a line after the app's own (`vary: Origin`, then `vary: accept-encoding`), or a field of its own after the app's fields when the app sent none; none when the app's `Vary` lists `accept-encoding` in any case (`Origin, Accept-Encoding` too) or is `*`, and none on a `HEAD`'s answer. Cloudflare passes the answer on as it came to a client that takes its coding, its `Content-Encoding` among the app's fields and `cf-cache-status` after them, and decodes it for one that does not, gzipping it again for one that takes gzip |

Over HTTP/1.1 every `vary` field line reads its name in lower case, the app's own and a static site's included. An empty `204` of a listed type also reads `Content-Encoding: br`, to a `GET`, a `POST` and a `HEAD`, whatever `Accept-Encoding` named: Render's proxy compresses every listed answer with Brotli for Cloudflare, which asks for it on every request, and a `204` has no body for Cloudflare to decode. A `HEAD`'s `200` and an empty `201` read `Content-Encoding: br` with `Content-Length: 1` only to a client that names `br`, which gets every listed answer brotli-encoded, an empty one included ([ADR018 § Deploys](../ADR018/deploys.md), bex's edge gzips only). A `304` reaches the client with no type through Render's proxy, a Go server, and none of the apps read sends one with a type, so whether the proxy marks one `br` is unread. `/status/418`, which gunicorn sends with no `Content-Type`, reads `content-type: text/plain; charset=utf-8` and `vary: Accept-Encoding`: Render's proxy is a Go server, which types a body its handler left untyped. `text/event-stream` was not read on its own: `/response-headers?Content-Type=…` adds the type beside its own `application/json`, so every type it names, `image/png` among them, reads `vary: Accept-Encoding` and is compressed.

**bex answered** with Traefik's compress middleware, whose encoding handler (klauspost's `gzhttp`) adds `Vary: Accept-Encoding` to every answer to a request it takes, one naming `gzip` that is not a `HEAD`, before the app answers: an image, a byte stream, a `304`, an answer with no type and the edge's own empty `502` read it when the request named `gzip`, a listed type read none to a request naming no encoding or `br` alone or to a `HEAD`, and an app's own `Vary` came after the edge's.

**bex answers** as Render's proxy does since the tenant edge runs the build's `bex.12` index, whose Traefik patch `traefik-patches/0003` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/522](../../.pm/w8-routine/done/522.md)) gives each answer its `Vary` as its header is about to be written: the encoding handler's value comes out, and `Accept-Encoding` follows the app's values on an answer of a type the edge compresses (`edgeCompressedTypes`, `lego/operator/internal/controller/edge_compression.go`), whatever the request named, and on an answer with no type the gzip handler encoded after sniffing text in its body. `TestVaryOnTheDeployedTraefik` pins it on a web service's chain over plain HTTP and HTTPS on HTTP/2, to `gzip`, `br` and no `Accept-Encoding`. Since `bex.17` ([w8-routine/528](../../.pm/w8-routine/done/528.md)) the proxy marks an answer the app encoded (`traefik-patches/0005`), which then carries Cloudflare's `accept-encoding` in place of the type's `Accept-Encoding`, as the table says, an empty `204` of a listed type carries `Content-Encoding: br`, and every `vary` line is spelled in lower case, Cloudflare's own written after the app's fields (`patches/0017`). **Walked on production** on 2026-12-26 ([w8-routine/528](../../.pm/w8-routine/done/528.md)): disposable Free web services of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary` read, for 19 shapes over HTTP/1.1 (an app's gzip to no `Accept-Encoding`, `gzip`, a browser's and a `HEAD`, its deflate, `/response-headers` with a `Content-Encoding` beside `Vary: Origin`, `Accept-Encoding` and `*` and on an image and a byte stream, a `204` to a `GET`, `gzip` and a `HEAD`, `/json`, an app's `Vary: Origin`, an image), the status, the field order and every `vary` and `Content-Encoding` line `go-httpbin.onrender.com` read in the same minute, the framing and `alt-svc` left out, in 1 of 19 rows on `bex.16` (13:03 UTC) and in 16 and 15 of 19 in two reads once Argo rolled the tenant Traefik onto `bex.17` (15:33–15:34 UTC). The two `deflate` rows are [w8-routine/540](../../.pm/w8-routine/540.md)'s; the others read Render's `cf-cache-status` or `vary` one place along, where Render's own reads of the same shape move it. **Walked on production** on 2026-12-26 ([w8-routine/522](../../.pm/w8-routine/done/522.md)): disposable Free web services in `bex-canary` of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images read, for 28 paths and methods over HTTP/2 and HTTP/1.1 with `gzip`, `br` and no `Accept-Encoding`, the status and `Vary` of their Render twins in 74 of 168 rows on `bex.11` (04:53–04:56 UTC) and in 158 once Argo rolled the tenant Traefik onto `bex.12` (05:24–05:27 UTC). These differences stay:

- An app's `deflate`, `br` or `zstd` answer passes on as the app encoded it to a client that names no encoding or only `gzip`, and a `HEAD`'s `gzip` to one that names no encoding, where Cloudflare decodes them ([w8-routine/540](../../.pm/w8-routine/540.md)).
- ~~A `302`, `405` or `418` with a body is gzipped where Render's proxy gzips only at `200` and `404`~~ closed by [w8-routine/529](../../.pm/w8-routine/done/529.md) ([§ The statuses an answer is gzipped at](#the-statuses-an-answer-is-gzipped-at-w8-routine529)).
- ~~An answer with a body and no type passes on with no `Content-Type` and, unless the edge gzipped it, no `Vary`, where Render's proxy gives it the type Go's server sniffs and that type's `Vary` (`/status/418`)~~ closed by [w8-routine/530](../../.pm/w8-routine/done/530.md) ([§ An answer with no type](#an-answer-with-no-type-w8-routine530)).
- ~~An answer of a listed type the edge does not encode keeps the app's `Content-Length`, where Render's proxy passes every one on chunked, by the same line as its `Vary`~~ closed by [w8-routine/531](../../.pm/w8-routine/done/531.md) ([§ An answer's framing](#an-answers-framing-w8-routine531)).

## The statuses an answer is gzipped at (w8-routine/529)

**Captured:** 2026-12-26 15:44–16:16 UTC on `httpbin-1.onrender.com` (gunicorn) and `go-httpbin.onrender.com`, `curl` 8.5.0 over HTTP/2, with `Accept-Encoding: gzip`, and `br` for one row.

Render's edge, Cloudflare, gzips an answer of a type it compresses only when its status is `200`, `403` or `404`, as its [compression documentation](https://developers.cloudflare.com/speed/optimization/content/compression/) says ("For responses with error status codes, Cloudflare will only compress responses if their error status code is `403` or `404`", and of the successful ones only `200`), the status line of nginx's gzip filter:

| Answer | to `Accept-Encoding: gzip` |
| --- | --- |
| `/html` (`200`), Flask's `404` page (`/nonexistent`, 232 bytes), go-httpbin's `/hidden-basic-auth` (`404`, JSON) | `content-encoding: gzip` |
| `/redirect/1` and `/links/3` (`302`, 215 and 227 bytes of `text/html`), `POST /get` (`405`, 178 bytes), `/status/418` (135 bytes), `/status/406` (142 bytes of JSON; 171 on go-httpbin), Werkzeug's `500` page (`/drip?duration=x`, 291 bytes) | as the app wrote it, with its `vary: Accept-Encoding` |
| `/redirect/1` to `Accept-Encoding: br` | `content-encoding: br`: Render's proxy's own Brotli, which Cloudflare passes on to a client that takes it, goes by no status |

No public app answered a `403`, `201` or `410` with a body; the documentation settles them.

**bex answered** with Traefik's compress middleware, whose gzip handler (klauspost's `gzhttp`) encoded every answer of a listed type over the 48-byte floor whatever its status. **bex answers** as Render's edge does since the tenant edge runs the build's `bex.18` index, whose Traefik patch `traefik-patches/0006` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) marks an answer whose first final status is not `200`, `403` or `404` with `gzhttp`'s `No-Gzip-Compression`, which the gzip handler reads as an answer to pass on as it came and takes out of the header. `TestEdgeCompressionOnTheDeployedTraefik` pins it on a web service's chain for a `201`, `302`, `401`, `403`, `404`, `405`, `406`, `410`, `418`, `500` and `503`. A client that takes Brotli reads Render's `302` as `br` and bex's as the app wrote it, as bex's edge offers no Brotli (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)).

## An answer with no type (w8-routine/530)

**Captured:** 2026-12-26 19:34–20:41 UTC on `httpbin-1.onrender.com` (gunicorn) and `httpbin.onrender.com` (uvicorn), `curl` 8.5.0 over HTTP/2 and HTTP/1.1, with `Accept-Encoding: gzip`, `br`, `gzip, br` and none.

Render's proxy is a Go server. It gives an answer with a body and no `Content-Type` the type Go's server sniffs (`http.DetectContentType` of the body it holds when the header goes out), and then that type's `Vary`:

| Answer the app sends with no `Content-Type` | Render |
| --- | --- |
| gunicorn's teapot, `/status/418`: 135 bytes with a `Content-Length` | `content-type: text/plain; charset=utf-8` and `vary: Accept-Encoding`, to `gzip`, to none and over HTTP/1.1. To `br` it is brotli-encoded by the proxy (88 bytes) and still typed. |
| its `HEAD`, uvicorn's empty `/status/200` | no type, no `vary`: Go's server sniffs no body it never gets |
| uvicorn's chunked `/stream/chars/20/10` and `/stream/chars/600/300`, which arrive in pieces | `text/plain; charset=utf-8` in 6 of 8 reads, brotli-encoded to `gzip, br`, with `vary: Accept-Encoding` in 2 of them; no type in the other 2, both with no `Accept-Encoding` |

**bex answered** with no type and, unless the gzip handler encoded the answer on its own sniff, no `Vary`. Traefik's entrypoint turns Go's sniffing off (`contenttype.DisableAutoDetection`), and Go's sniff would come after the gzip handler and `varyWriter` read the type anyway. **bex answers** as Render's proxy does since the tenant edge runs the build's `bex.19` index, whose Traefik patch `traefik-patches/0007` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) hands the app a `typeWriter` below the compress middleware's encoding handlers. It holds the final status of an answer Go's server would type until 512 bytes of body, a flush, a hijack or the handler's return, then passes it on typed by the body it held. A header flushed before any body, a `HEAD`'s and an empty answer go out with none, as Go's server writes them. `TestSniffedTypeOnTheDeployedTraefik` pins it on a web service's chain. **Walked on production** on 2026-12-26 ([w8-routine/530](../../.pm/w8-routine/done/530.md)): disposable Free web services of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images in `bex-canary`, read beside their Render twins in the same minute over HTTP/2 and HTTP/1.1, read Render's type and `Vary` in 2 of 5 rows on `bex.18` (20:01 UTC) and in 5 of 5 once Argo rolled the tenant Traefik onto `bex.19` (20:39 UTC). The teapot to `br` reads identity, as bex's edge offers no Brotli (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)). Two differences stay:

- A stream's header, which the edge flushes before any body, goes out with no type in every read, where Render's types it in most ([w8-routine/541](../../.pm/w8-routine/541.md)).
- To a client that takes gzip, the gzip handler encodes such a stream with `Vary: Accept-Encoding` ([w8-routine/541](../../.pm/w8-routine/541.md)).

## An answer's framing (w8-routine/531)

**Captured:** 2026-12-26 20:50–21:22 UTC on `httpbin-1.onrender.com` (gunicorn), `httpbin.onrender.com` (uvicorn), `go-httpbin.onrender.com` and `maintenance-mode-example.onrender.com`, `curl` 8.5.0 over HTTP/1.1, HTTP/2 and HTTP/1.0, with `Accept-Encoding: gzip`, a browser's `gzip, deflate, br, zstd` and none.

Render's proxy compresses every answer of a type it compresses with Brotli for Cloudflare, which decodes it for a client that does not take Brotli, so that client reads no length. The framing follows the same line as the answer's `Vary`:

| Answer | Render |
| --- | --- |
| a type the proxy compresses (`/html`, `/json`, the empty `text/html` `/status/200` and `/status/404`, a `POST`'s empty `/status/500`, the teapot, which the proxy types `text/plain`), to `gzip` or no `Accept-Encoding`, encoded or not | `Transfer-Encoding: chunked` and no `Content-Length` over HTTP/1.1, no `content-length` over HTTP/2, and over HTTP/1.0 neither, with `Connection: close` |
| the same to a `HEAD` (`/html`) | neither a length nor a transfer coding, over HTTP/1.1, HTTP/2 and HTTP/1.0 |
| the same to a client that takes Brotli (`/html` and `go-httpbin.onrender.com/json` to a browser's `gzip, deflate, br, zstd`) | the proxy's Brotli body as it came, with its `Content-Length`, over HTTP/1.1, HTTP/2 and HTTP/1.0 |
| an image, a byte stream (`/image/png`, 8090 bytes, its `HEAD` too, `/bytes/10`), to any `Accept-Encoding` | the app's `Content-Length` |
| an answer the app gzipped (`/gzip`) | its `Content-Length` to a client that takes gzip, and chunked to one that names no encoding, which Cloudflare decodes it for |
| an answer the app sent with no length (uvicorn's empty `/status/200` and `/status/500`, no type) | chunked over HTTP/1.1 to `gzip` and to none |
| a `204` and a `304` | neither a length nor a transfer coding |
| Render's maintenance page (`503`, `text/html`, no `rndr-id`) | chunked over HTTP/1.1, its `HEAD` neither |

A suspended web service's `503` read `content-length: 256` over HTTP/2 on 2026-12-05 ([suspended-response.md](suspended-response.md)). Render's framing of a partial (`206`) answer of a listed type and of its `no-deploy` `502` is unread.

**bex answered** with the app's framing on every answer the compress middleware did not encode, and Go's server gave a short answer it gzipped a `Content-Length` of its own; the gzip handler (`gzhttp`), which passes no flush on before it has a body, held an app's empty chunked answer until Go's server gave it `Content-Length: 0`. **bex answers** as Render's edge does since the tenant edge runs the build's `bex.20` index, whose Traefik patch `traefik-patches/0008` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) has `varyWriter` set the `Content-Length` key of an answer that carries the edge plugin's `Rndr-Id` to no value, so that Go's server writes no length of its own: on an answer whose `Vary` it gives the type's `Accept-Encoding` when the request does not name `br` with a weight above zero, as bex's Go reads it (`patches/0017`), and on an app's answer of no length and no coding. A partial answer keeps its length, and a suspended service's `503`, which carries no `Rndr-Id`, the activator's. To a client that takes Brotli bex's edge gzips (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)), and a short gzipped body then reads Go's `Content-Length`, as Render's Brotli body reads its own. `TestFramingOnTheDeployedTraefik` pins it on a web service's chain. **Walked on production** on 2026-12-26 ([w8-routine/531](../../.pm/w8-routine/done/531.md)): disposable Free web services of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images in `bex-canary`, read beside `httpbin-1.onrender.com` and `httpbin.onrender.com` in the same minute, read Render's framing in 17 of 42 rows (18 paths and encodings over HTTP/1.1 and HTTP/2, 6 over HTTP/1.0) on `bex.19` (21:20–21:22 UTC) and in 42 of 42 once Argo rolled the tenant Traefik onto `bex.20` (22:59–23:01 UTC). A browser's rows read gzip on bex and `br` on Render, each with its length. An owner-suspended fixture's `503` kept `content-length: 256`, and carries a `vary: Accept-Encoding` Render's does not ([w8-routine/542](../../.pm/w8-routine/542.md)). A new service's `no-deploy` `502`, once its own route serves it, reads chunked with `Rndr-Id` and `vary: Accept-Encoding`, the line of an answer through Render's proxy; Render's own was not read.

## A request the edge cannot read (w8-routine/516)

**Captured:** 2026-12-25 16:45–17:05 UTC on `httpbin.onrender.com`, with request lines written by hand over TLS (HTTP/1.1 by ALPN), as plain HTTP to port 80 and as plain HTTP to port 443, and `/headers` and `/post` to read what the service received. Every answer with `CF-RAY: -` comes from Cloudflare's front, nginx, before anything else reads the request.

| Request | Render's answer |
| --- | --- |
| a request line nginx cannot read: `hello`, `G@T /`, a tab or a leading space, `HTTP/1`, `HTTP/01.1`, `HTTP/1.1x`, `HTTP/0.9`, `HTTP/0.8`; `CONNECT %zz:443`; an HTTP/1.1 request with no `Host`, and any request with an empty `Host` or one that is not a host (`a b`), after a good one too; a repeated `Content-Length`, one that agrees included, and one that is not a length (`abc`, `-1`, `+3`, `3, 3`, empty); a NUL or a bare CR anywhere in a field line | the 155-byte `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488), with `Server: cloudflare`, `Date`, `Content-Type: text/html`, `Content-Length: 155`, `Connection: close` and `CF-RAY: -`, in that order; a `HEAD` gets the header alone. The connection closes at once, a declared body unread. The same on every port. |
| a transfer coding nginx does not support: `gzip`, `gzip, chunked`, `chunked, chunked`, an empty one | the same, with nginx's 163-byte `501 Not Implemented` page |
| a version whose major number is past 1: `HTTP/2.0`, `HTTP/3.0`, `HTTP/9`, `HTTP/9.9`, `HTTP/10.0` | the same, with the 185-byte `505 HTTP Version Not Supported` page |
| HTTP/0.9, a request line with no version: `GET /`, and `GET / http/1.1`, whose last word nginx reads as part of the target | a page alone, with no status line, and the connection closed: over HTTPS the 151-byte `403 Forbidden` page, on port 443 the plain-HTTP page of [§ Plain HTTP sent to port 443](#plain-http-sent-to-port-443-w8-routine512), on port 80 the 57 bytes `Cloudflare encountered an error processing this request: `. `POST /`, `HEAD /`, `FOO /` and `GET /%zz` get the `400` page alone. |
| empty lines ahead of the request line (`\r\n`, `\n`, six `\r\n`) | served |
| two `Host` fields | served for the first, which the service receives |
| a field whose name holds a byte a name may not (`X Y`, a space before the colon, `X@Y`, `X(Y`, a control byte), one with an empty name (`: v`), a line that begins with a space, the first or a folded one, whose text the field before it does not get | served, without that line |
| a line with no colon (`Xnocolon`) | served, with that field and an empty value |
| a control byte other than a tab in a field's value (`\x01`, `\x1b`, `\x7f`) | `400`, `Content-Length: 0`, `Connection: keep-alive` and a real `CF-RAY`, with no `Server` and no `Content-Type`, and the next request on the connection is served. It comes after the front's refusals and `TRACE`'s `405`, and ahead of `PURGE`, a `CDN-Loop` past 16 and a cut-short escape. |

Plain HTTP to port 443 gets the `400`, `501` and `505` rows' pages, and the plain-HTTP page for every request nginx reads, the ones Render passes on over HTTPS included. Plain HTTP to port 80 gets the same pages, and `301` for what the front reads.

**A body the front leaves unread.** After the `400` page the connection closes at once, whatever body was declared and sent. After `TRACE`'s `405` and the plain-HTTP page, nginx waits for the rest of a body a `Content-Length` declared: the connection closes once it arrives, or 5 seconds after the answer with none of it, with a reset over plain TCP and a TLS close over HTTPS. A chunked body is not waited for.

**bex answered** with Go's own plain-text answers before any handler: `400 Bad Request: missing required Host header`, `400 Bad Request: malformed Host header`, `400 Bad Request: invalid header name`, a bare `400 Bad Request` for the other `400` rows, for two `Host` fields, a leading empty line and a line with no colon among them, `501 Not Implemented` with `Unsupported transfer encoding`, and `505 HTTP Version Not Supported: unsupported protocol version`, each `text/plain; charset=utf-8` with no `server: cloudflare`. Two `Content-Length` fields that agree, a control byte in a field name, a folded line and HTTP/9 got other answers than Render's: served, `400`, the folded text joined to the field before it, and the bare `400`. An HTTP/0.9 request shorter than 14 bytes on port 80 waited for more until the read timeout, as the server first read 14 bytes to look for HTTP/2's client preface. After the front's own answers, the edge plugin's `400` page and `TRACE`'s `405` included, the server read the declared body, up to 256 KB, before it closed the connection, waiting as long as the read timeout (6000 s) when none came.

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.7` index, whose patch `0009` reads a request as the front reads it ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/516](../../.pm/w8-routine/done/516.md)): every row above, in its order, the front's pages in Cloudflare's header order, and after the front's own answers the connection ends as nginx ends it. `TestUnreadRequestsOnTheDeployedTraefik` pins the rows on bex's build. **Walked on production** on 2026-12-25 18:14–18:15 UTC ([w8-routine/516](../../.pm/w8-routine/done/516.md)), once Argo rolled the tenant Traefik onto `bex.7`: 43 request shapes sent over TLS, to port 80 and to port 443 of a disposable Free web service in `bex-canary`, of a sandbox-shaped host and of `httpbin.onrender.com` in the same minute got the same edge answers, status line, header, body and the moment the connection ended, but for `TRACE`'s reason phrase ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)) and the rows below, and the web service's app received what Render's did. What it still answered otherwise, request lines, framing, HTTP/1.0 with no `Host`, the end of a lingered connection and `100 Continue` on port 80, was read again on Render for [w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md), below.

**Read again** on 2026-12-25 23:38–23:55 UTC ([w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md)), request lines written by hand over TLS (HTTP/1.1 by ALPN), as plain HTTP to port 80 and as plain HTTP to port 443, on `httpbin.onrender.com` for the edge's answers and `go-httpbin.onrender.com`, whose `/anything` echoes the URL, the body and the `Content-Length` its app received. A ray is `-` or a real one; the connection ends at once unless a row says otherwise.

| Request line | Render's answer |
| --- | --- |
| a space in the target's path: `GET /anything/a b HTTP/1.1`, `/a  b`, `/a b c`, `/a b?x=1`, `/a b%20c`, a `HEAD`, the absolute form `https://<host>/anything/a b` | served: the app receives each space as `%20` (`/anything/a%20b`, `/anything/a%20%20b`), and port 80's `301` names the same `Location` |
| runs of spaces before the target or the version, and spaces after the version: `GET  /anything HTTP/1.1`, `GET /anything  HTTP/1.1`, `GET /anything HTTP/1.1 `, `GET  /anything/a b  HTTP/1.1  ` | served as `GET /anything HTTP/1.1` (`/anything/a%20b`) |
| a minor version nginx reads digit by digit: `HTTP/1.2`, `HTTP/1.9`, `HTTP/1.10`, `HTTP/1.99`, `HTTP/1.100`, `HTTP/1.01` | served as HTTP/1.1, with `Connection: keep-alive`, and the next request on the connection served |
| `HTTP/1.1000`, a tab after the version or between the method and the target, `GET /a Hb HTTP/1.1`, `GET /a HTTP/1.1 HTTP/1.1` (the first run of spaces an `H` follows starts the version) | the 400 page |
| a space in the query (`/anything/a?x=1 y`, `/a b c?x=1 y`), a control byte in the target (`\t`, `\x01`, `\x7f`) | Cloudflare's empty `400` of a control byte in a field's value: `Date`, `Content-Length: 0`, `Connection: keep-alive`, a real `CF-RAY`, and the next request served |
| a tab between the target and the version (`GET /anything\tHTTP/1.1`), and HTTP/0.9's `GET /a\tb` | read as HTTP/0.9: the 403 page over TLS, the plain-HTTP page on 443, and on port 80 nothing at all, where `GET /a b` gets the 57 bytes |

| Framing | Render's answer |
| --- | --- |
| `Transfer-Encoding: identity`, in any case, once or twice, HTTP/1.0's too | served with no body (`Content-Length: 0` at the app), on a kept connection; bytes sent after its header are the next request, so a chunked body's size line gets the 400 page |
| several `Transfer-Encoding` lines | the first decides: `identity` then `chunked` or `gzip` has no body, `chunked` then `identity` or `gzip` a chunked one, and `gzip` then either the 501 page; two `chunked` lines are one |
| `Chunked`, `CHUNKED` | a chunked body |
| a list in one line: `identity, chunked`, `chunked, identity`, `identity, gzip` | the 501 page |
| a transfer coding beside a `Content-Length`, either order: `chunked`, `identity`, two `chunked` lines, `Content-Length: 0`, HTTP/1.0's too | the 400 page in the front's header, `Server`, `Date`, `Content-Type: text/html`, `Content-Length: 155`, `Connection: close` and `CF-RAY`, with a real ray; the header alone for a `HEAD`. Nothing reaches the app. The connection closes once the declared length arrives, or 5 s after with none of it (a reset over plain TCP, no TLS close over TLS). |
| the same, with `gzip`, an empty coding, a repeated `Content-Length` or one that is no length | the 501 page, and for the last two the 400 page with `CF-RAY: -` |
| HTTP/1.0 `chunked` (two lines, or with `Connection: keep-alive`, too) | decoded: the app reads the 3 bytes, and the connection closes after the answer; `gzip` gets the 501 page |

The transfer coding beside a `Content-Length` comes after the front's refusals (`get`, a NUL, a climb above the root, `/%zz`), `TRACE`'s `405`, the 501 page and, on port 443, the plain-HTTP page, and ahead of `PURGE`, `FOO`'s `405`, a `CDN-Loop` past 16, 257 header fields, a control byte in a value, a cut-short escape (`/%e`) and port 80's redirect. Its ray is a real one, minted after the front has read the request; `identity` alone changes no other answer's place.

| HTTP/1.0 with no `Host` | Render's answer |
| --- | --- |
| over TLS: `GET`, `HEAD`, `POST` with or without its body, `PURGE`, `FOO`, `/%e`, a `CDN-Loop` past 16, a control byte in a value | `HTTP/1.1 403 Forbidden`, `Server: cloudflare`, `Date`, `Content-Type: text/html`, `Content-Length: 151`, `Connection: close`, a real `CF-RAY`, and the 151-byte 403 page; the header alone for a `HEAD`. A declared body is waited for as after `TRACE`'s `405`: the connection closes once it arrives, or 5 s after with no TLS close. |
| on port 80 | `HTTP/1.1 403 Forbidden`, `Date`, `Content-Length: 57`, `Connection: close`, `Cache-Control: private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0`, `Referrer-Policy: same-origin`, `Expires: Thu, 01 Jan 1970 00:00:01 GMT`, a real `CF-RAY`, and the 57 bytes `Cloudflare encountered an error processing this request: `, with no `Server` and no `Content-Type`; the connection closes at once, a declared body unread. A control byte in a value gets its empty `400` first there. |
| as plain HTTP to port 443 | the plain-HTTP page |
| an absolute-form target (`GET https://<host>/headers HTTP/1.0`) | port 80's `403` and its 57 bytes, over TLS too |
| with `Connection: keep-alive` | the same `403` with `Connection: keep-alive`, and the next request on the connection served |

The `403` comes after the front's refusals (a NUL, `get`, `/%zz`, a climb, `OPTIONS *`), `TRACE`'s `405`, the 501 page and a transfer coding beside a `Content-Length`, and an empty `Host` gets the 400 page.

**The end of a lingered connection.** After `TRACE`'s `405`, the plain-HTTP page, the 400 page of a transfer coding beside a `Content-Length` and the `403` over TLS, the front waits for the rest of a body a `Content-Length` declared. When none comes, the connection ends 5 s after the answer: over plain TCP with a reset (`ECONNRESET` on the client), on ports 80 and 443 alike, and over TLS with the TCP connection closed and no TLS close (`close_notify`). When the rest arrives within the 5 s, it ends at once: with a FIN on port 443 and a TLS close over TLS, but on port 80 with a reset as soon as any byte of it arrives. Bytes sent with the request are read with it. After the 400 page, and after `TRACE` with no body declared or a chunked one, the connection closes at once with a FIN.

**`100 Continue` on port 80.** A `POST` with `Content-Length: 3` and `Expect: 100-continue` (in any case) reads `HTTP/1.1 100 Continue` and an empty line at once, then the `307` once the body is sent (`Date`, `Content-Length: 0`, `Connection: keep-alive`, `Location`, `cf-cache-status: DYNAMIC`, `Server`, `CF-RAY`, `alt-svc`), and the next request is served. The redirect waits for the whole body: for a 1 MB body sent over 4 s it came after the last byte, for a chunked one after the last chunk, and a `GET` or `HEAD` with a body got its `301` after it. A request with no body (`Content-Length: 0`, a `GET` with none) reads the `100` and the redirect at once. Without `Expect`, or with `Expect: foo`, the redirect comes once the body arrives, with no `100`, and never when it is not sent. An HTTP/1.0 request with `Expect` reads no `100`, and the `307` once the body arrives.

**`100 Continue` over TLS.** Cloudflare writes `100 Continue` itself as soon as the header arrives, before the app reads anything (`POST /status/200` on go-httpbin, and a `GET` with a body), and the app's answer comes only once the body has arrived ([§ A request's body over HTTPS](#a-requests-body-over-https-w8-routine525)). A www/apex pair's HTTPS hop to its canonical host was not read: no Render fixture holds a pair.

**bex answers** these rows as Render's hosts do since the tenant edge runs the build's `bex.10` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md)). Its patch `0010` reads a request line, a body's framing and a host-less HTTP/1.0 request as the front reads them: the app receives `/anything/a%20b`, `identity` frames no body and two `chunked` lines one, a transfer coding beside a `Content-Length` gets the front's `400` page with a minted ray and reaches no app, and HTTP/1.0 with no `Host` gets Cloudflare's `403` in its order on each port. Its patch `0011`, through `traefik-patches/0002`, ends a lingered connection as nginx does. `TestUnreadRequestsOnTheDeployedTraefik` pins the rows on bex's build, the reset read on the container's own address; `bex.9` fails them. Before it, bex answered the request lines with the 400 page, `identity` and two `chunked` lines with the 501 page, served a transfer coding beside a `Content-Length` as chunked, read no HTTP/1.0 transfer coding, routed HTTP/1.0 with no `Host` to the unknown host's `404 page not found`, and ended every lingered connection with a FIN. Port 80's redirect reads up to 1 MiB of a body before it answers (8 MiB since [w8-routine/525](../../.pm/w8-routine/done/525.md)), as Render's edge reads one, so a client that sends `Expect: 100-continue` reads `100 Continue` first and the redirect once the body is sent, on a connection the edge keeps (`httpsRedirect.redirect` in the edge plugin, `TestHTTPSRedirectOnTheDeployedTraefik`); before, it read the `307` at once. **Walked on production** on 2026-12-26 02:36–02:38 UTC ([w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md)), once Argo rolled the tenant Traefik onto `bex.10` (pinned in `8fcf24ede2`, answering 10 of 10 fresh connections from 02:34 UTC): a disposable Free web service in `bex-canary` of the `mccutchen/go-httpbin:2.26.0` image, a sandbox-shaped host, `httpbin.onrender.com` and `go-httpbin.onrender.com` in the same minutes gave the same edge answers, status line, header order, body (md5) and ray, for the request lines, the framing rows and HTTP/1.0 with no `Host` on each port, and the web service's app received `/anything/a%20b`, no body for `identity` and `abc` for two `chunked` lines and HTTP/1.0's `chunked`, as Render's app did. Port 80's `100 Continue` was walked at 03:15 UTC, once the tenant Traefik loaded the plugin (`6cd349a4ea`): a `POST` with `Content-Length: 3` and `Expect: 100-continue` read `HTTP/1.1 100 Continue` at once, then the `307` with `Connection: keep-alive` once the body was sent, and the next request was served, on the sandbox-shaped host and a web service's host as on `httpbin.onrender.com` and `go-httpbin.onrender.com` (10 of 10 tries). Before the roll the same rows read `bex.9`'s 400 and 501 pages, a transfer coding beside a `Content-Length` served, and the unknown host's `404`. These differences stay:

- Over plain TCP a lingered connection still ends with a FIN on production, where Render's ends with a reset. bex's edge resets it, through the PROXY-protocol wrapper too (read on the published image's container, 2026-12-26), but the Hetzner load balancer in front of it ends the client's side of a connection its backend resets with a FIN: the server's close with unread bytes reads `ECONNRESET` on the container's own address and an orderly EOF through the load balancer. Parked on the user with [w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md) (ADR018 edge-headers (17)).
- `Content-Length`, `Transfer-Encoding`, `Host` and `Connection` are read whole or the request is refused, and the connection closed, since the build's `bex.11` index (patch `0012`, [ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). A signed-off difference (user decision 2026-12-25, ADR018 edge-headers (20)): read on Render on 2026-12-26 03:30 UTC (`httpbin.onrender.com`, over TLS), two `Host` fields are served for the first, a `Content-Length`, `Transfer-Encoding` or `Connection` line with a space before the colon and a folded line are left out and the request served, and the empty `400` of a control byte keeps the connection beside a declared body too. bex answers the first two with the `400` page and closes after the third. A control byte in the value of one of the four is no difference: both answer the `400` page for a `Content-Length`, the `501` page for a `Transfer-Encoding` and the empty `400` for `Connection: close`, each with the connection closed.
- `Transfer-Encoding: identity`, and more than one `Transfer-Encoding` field, get the answers of the rows above and then the connection closes, with `Connection: close`, since the build's `bex.14` index (patch `0014`), where Render keeps it: a signed-off difference (user decision 2026-12-26, ADR018 edge-headers (21)). One `chunked` field keeps the connection on both.
- An HTTP/1.0 request that asks for keep-alive keeps its connection after port 80's redirect and the host-less `403` since the build's `bex.13` index, as on Render ([§ An HTTP/1.0 request that asks for keep-alive](#an-http10-request-that-asks-for-keep-alive-w8-routine524), [w8-routine/524](../../.pm/w8-routine/done/524.md)); and after an answer passed on with a length or no body since `bex.22` and the edge plugin of [w8-routine/532](../../.pm/w8-routine/done/532.md).
- Over HTTPS Render's edge writes `100 Continue` itself and holds a request until its body arrives, sending it on with a `Content-Length`, and so does bex's edge since [w8-routine/525](../../.pm/w8-routine/done/525.md), up to 8 MiB a request ([§ A request's body over HTTPS](#a-requests-body-over-https-w8-routine525)).
- The answers bex writes through Go's response writer, an app's, port 80's redirect, the empty `400` of a control byte and the edge plugin's front pages, read in Render's order since the build's `bex.16` index ([§ The order of an answer's header](#the-order-of-an-answers-header-w8-routine526), [w8-routine/526](../../.pm/w8-routine/done/526.md)).

## A request's body over HTTPS (w8-routine/525)

**Captured:** 2026-12-26 07:59–08:12 UTC on `go-httpbin.onrender.com` (go-httpbin, Go's server, whose `/status/<code>` never reads a body and whose `/anything` and `/headers` echo the header its app received) and `httpbin.onrender.com`, request lines written by hand over TLS (HTTP/1.1 by ALPN) with the body sent on a schedule, and `curl --http2 --limit-rate 1M`.

| Request | Render's answer |
| --- | --- |
| `Expect: 100-continue`, in any case, with a declared or chunked body, or with none (`GET /get`, `Content-Length: 0`) | `HTTP/1.1 100 Continue` and an empty line at once (60–90 ms), whatever the app does |
| `Expect: foo`, `Expect: 100-continue, foo`; HTTP/1.0 with `Expect: 100-continue` | no `100`, and the request served once its body has arrived |
| any body, with `Expect` or without, declared or chunked, over HTTP/1.1 and HTTP/2 | held until its last byte has arrived: `POST /status/200` with `Content-Length: 3` and the body sent 2 s after the header read the app's `200` at 2.2 s; 4 MiB sent over 4 s, 32 MiB over 8 s and 128 MiB over 11 s read it 0.5–0.6 s after the last byte, and 4 MiB over HTTP/2 only after the upload |
| what the app receives | the body with a `Content-Length`, a chunked one too (`3`, and `8388608` for 8 MiB sent chunked), no `Expect` field whatever its value, and an `X-Request-Start` of the moment the body had come (3.2 s after the header for a body sent at 3 s) |
| the app's own `417` (`POST /status/417` with `Expect: 100-continue`) | `100 Continue` at once, then the `417` once the body has arrived |
| a declared `Content-Length` up to 1 GiB, no body sent | `100 Continue`, and no refusal within 3 s |

Among the edge's own answers (`httpbin.onrender.com`, `Content-Length: 3` and `Expect: 100-continue`, the body sent at 1 s), `TRACE` reads its `405` at once with no `100`; `PURGE` and a control byte in a field value read `100 Continue` and their `400` at once, and the connection closes; `FOO`'s `405`, the `520` of a cut-short escape (`/%e`) and error `1000` read `100 Continue` at once and their answer once the body has arrived, on a kept connection.

**bex answered** with Traefik's proxy, which passed `Expect` and a chunked body on to the app as they came. Go's server wrote `100 Continue` only once the proxy's transport read the body, after the app's own `100` or the transport's 1 s `ExpectContinueTimeout`, so an app that answers without reading answered before the body was sent, with no `100`: the unknown host's `404` came 0.4 s after the header on production (2026-12-26 08:05 UTC). `X-Request-Start` named the moment the header arrived.

**bex answers** as Render's hosts do since the edge plugin holds the body ([w8-routine/525](../../.pm/w8-routine/done/525.md), `holdBody` in `deploy/gitops/charts/traefik-plugins/clientipheaders`). The plugin's instance that leads every tenant host's route, a web service's, a static site's, a sandbox port's and the unknown host's, reads an HTTPS request's body before it passes the request on: Go's server writes `100 Continue` at once to a client that waits for it, the app reads the request once its body has arrived, with its `Content-Length` and no `Expect`, and `X-Request-Start` names that moment. `TestHTTPSRedirectOnTheDeployedTraefik` pins it on bex's build over HTTP/1.1 and HTTP/2 and fails on the plugin before it. **Walked on production** on 2026-12-26 08:48–08:52 UTC, once the tenant Traefik loaded the plugin (08:46 UTC): a disposable Free web service in `bex-canary` of the `mccutchen/go-httpbin:2.26.0` image read every row above as `go-httpbin.onrender.com` did in the same minutes, the app's headers and `X-Request-Start` (0.08 s after the body's end on both) included, and 10 of 10 fresh connections to it and to a sandbox-shaped host read `100 Continue` at once and the answer after the body. These differences stay:

- A body past 8 MiB (`maxHeldBody`) passes on after its first 8 MiB as the rest arrives, chunked as the client sent it, and so does any body once 256 MiB of bodies are held at once (`maxHeldBodies`): a 16 MiB chunked body reached bex's app after 8 MiB, where Render's read it whole with `Content-Length: 16777216` ([w8-routine/535](../../.pm/w8-routine/535.md)).
- Go's server answers an `Expect` other than `100-continue` with its own `417 Expectation Failed` and `Connection: close`, reads `100-continue, foo` as asking for a `100`, and writes none for a request with no body; the edge's own answers above come before any `100` and at once ([w8-routine/534](../../.pm/w8-routine/534.md)).

## The order of an answer's header (w8-routine/526)

**Captured:** 2026-12-26 08:58–09:26 UTC, request lines written by hand over TLS (HTTP/1.1 by ALPN) and to port 80, each shape read at least twice and five times where Render's order moved, on `go-httpbin.onrender.com` (Go's server, whose `/response-headers` sets the fields it is asked for), `httpbin.onrender.com`, the static sites `vue`, `hugo`, `gatsby`, `jekyll`, `create-react-app` and `sveltekit-static` (`.onrender.com`) and a host no service owns. Header field names are case-insensitive; the order and spelling below are what Render's hosts write.

Every answer Cloudflare passes on starts with `Date`, `Content-Type`, `Content-Length` or `Transfer-Encoding`, and `Connection`, the ones it has, in that order. The origin's fields follow in the order Render's proxy, a Go server, sends them: by name in lower case (`a-alpha`, `access-control-allow-origin`, `cf-cache-status`, `content-language`, `rndr-id`, `Server`, `Set-Cookie`, `vary`, `x-render-origin-server`, `x-zeta`), each value of a repeated name on its own line in its order. Cloudflare's own come last, `CF-RAY` and then `alt-svc` ending every answer.

| Answer | Render's order after `Date`, `Content-Type`, the framing and `Connection` |
| --- | --- |
| an app's answer of a type Render's proxy compresses, with a body, to a client that does not take Brotli (`/get`, `/json`, `/html`, a `404`, a `401`, a stream, `POST`, `PUT`, `DELETE`, HTTP/1.0 too) | the app's fields, `cf-cache-status` and `Server` among them, then `CF-RAY`; Cloudflare decodes the proxy's Brotli, and for a client that takes gzip its own `Content-Encoding` comes after the app's fields |
| the same to a client that takes Brotli (`Accept-Encoding: br`, a browser's `gzip, deflate, br, zstd`) | the app's fields, its `Content-Encoding: br` among them, then `cf-cache-status`, `CF-RAY` |
| an app's answer with nothing to decode: `HEAD`, a `204`, a `304`, a `302`, an image, a byte stream, `OPTIONS` | the app's fields, `Server` among them, then `cf-cache-status`, `CF-RAY` |
| Render's own answer, with no `rndr-id` or no `server` of its proxy's: the unknown host's `404`, a static site's route redirect, bare `404` and `POST` | its fields, then `cf-cache-status`, `Server`, `CF-RAY` |
| port 80's `301` and `307`, a web service's, a static site's and the unknown host's | `Vary` (a static site's), `Location`, `cf-cache-status`, `Server`, `CF-RAY` |
| `FOO`'s empty `405` | `cf-cache-status`, `Server`, `CF-RAY` |
| error `1000` and the `520` of a cut-short escape | `Cache-Control`, `Expires`, `Referrer-Policy`, `X-Frame-Options`, `Server`, `CF-RAY` |
| `PURGE`'s `400` | `X-Frame-Options`, `Cache-Control`, `Expires`, `Referrer-Policy`, `Server`, `CF-RAY` |
| the empty `400` to too many header fields | `Server`, `Cache-Control`, a static site's `Vary`, `CF-RAY` |
| the empty `400` to a control byte in a value | `CF-RAY` |
| the front's pages (`TRACE`'s `405`, a NUL's `400`, plain HTTP to port 443) | `Server` first, then `Date`, `Content-Type`, `Content-Length`, `Connection`, `CF-RAY` |

Render's `cf-cache-status` read among the app's fields by its name in lower case in all but one shape seen: beside a `content-language` it came after it, where the lower-case order puts it before. 3 requests of about 40 read it after the app's fields for a shape that reads it among them otherwise.

**bex answered** in Go's order: the Handler's fields sorted by name, `Cf-Cache-Status` and `Cf-Ray` first, then `Date`, `Content-Length` and `Connection` after them, so every answer began with `Cf-Cache-Status` or `Cf-Ray` and ended with `Connection`. Only the front's pages and the host-less `403` that bex's Traefik build writes itself read in Cloudflare's order.

**bex answers** in Render's order since the tenant edge runs the build's `bex.16` index, whose patch `0016` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/526](../../.pm/w8-routine/done/526.md)) writes every HTTP/1.x answer as the table says: an answer that carries a `rndr-id` reads as an app's, its `cf-cache-status` among its fields when it has a body and a `Vary` of `Accept-Encoding` and the request does not name Brotli, and its gzip `Content-Encoding` then after them; every other answer ends with `cf-cache-status` and `Server`. The `bex-client-ip-headers` plugin lists the order of port 80's redirect, `PURGE`'s `400`, too many header fields and its front's pages. `CF-RAY` and `cf-cache-status` are spelled as Cloudflare spells them. `TestHeaderOrderOnTheDeployedTraefik` pins it on bex's build. What still differs:

- An app's field names: Render's proxy sends them in lower case (`rndr-id`, `etag`, `location`), and Cloudflare writes a few it knows in its own spelling (`Server`, `Set-Cookie`, `Content-Encoding`, `Cache-Control`, `Age`, `Accept-Ranges`); bex writes Go's (`Rndr-Id`, `Etag`). `vary` reads in lower case since `bex.17` ([w8-routine/528](../../.pm/w8-routine/done/528.md)); the rest is [w8-routine/538](../../.pm/w8-routine/538.md)'s.
- A static site's answers, which Cloudflare's cache writes: `Cache-Control` leads a file's fields, and a stored copy (`HIT`) reads `Age` after it, `Accept-Ranges` and `cf-cache-status` after its fields; a static site's own answers with no `server` (a route redirect, a bare `404`, `POST`'s `200`) end with `cf-cache-status` and `Server`, where bex's carry a `rndr-id` and read as an app's ([w8-routine/537](../../.pm/w8-routine/537.md)).
- HTTP/2, whose fields are in lower case: Render writes `date`, `content-type`, `content-length` first and `cf-cache-status`, `cf-ray`, `alt-svc` last, and bex Go's sorted order with `content-length` last ([w8-routine/536](../../.pm/w8-routine/536.md)).
- ~~The framing an app's answer reads, `Transfer-Encoding: chunked` on Render where bex keeps the app's `Content-Length` or gzips a small body whole~~ closed by [w8-routine/531](../../.pm/w8-routine/done/531.md) ([§ An answer's framing](#an-answers-framing-w8-routine531)): an answer Cloudflare decodes leads with `Transfer-Encoding`, and a `HEAD`'s with no framing field.
- `alt-svc` ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211).

## Left for later decisions

- `server: cloudflare` names a vendor bex's edge is not. w4/m687 sends it, as the parity rule asks (ADR018, Services & lifecycle, "Edge headers a web service receives").
- `accept-encoding` normalization: Render's app saw `gzip, br` for a client that sent none. On bex, Traefik's forwarder asks a web service for `gzip` itself when the client sent none, and the static-site route marks such a request for the static server (w8-routine/363).
- `alt-svc: h3` is a signed-off difference ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211).
- `render-proxy-ttl` is undocumented and not reproduced.
- The answer's `cf-ray` ends in the client's data center and the app's in the origin's. bex has one data center, so both end in the same code.
