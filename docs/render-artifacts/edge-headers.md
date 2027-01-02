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
| `x-forwarded-proto` | `https` | a WebSocket's handshake too, whatever the caller sent (w8-routine/575) |
| `rndr-id` | `61017a39-c443-476f` | 8-4-4 lowercase hex, also on the answer |
| `x-request-start` | `1795747220911324` | microseconds since the epoch |
| `render-proxy-ttl` | `4` | Render-internal; not documented |
| `accept-encoding` | `gzip, br` | for a `curl` that sent none: the edge normalizes it |

## What Render's edge answers

The same request's answer carried `server: cloudflare`, `cf-ray: a60dc4825e08e9e7-SJC`, `cf-cache-status: DYNAMIC` (the service has no edge caching), `rndr-id`, `x-render-origin-server: uvicorn` and `alt-svc: h3=":443"; ma=86400`.

- A static site answers `server: cloudflare`, `cf-ray` and its CDN's own status: `cf-cache-status: EXPIRED` on a first `GET /`, `HIT` on the next, `BYPASS` on a missing file's 404.
- `http://httpbin.onrender.com/headers` answers `301` with `cf-cache-status: DYNAMIC`, `Server: cloudflare` and `CF-RAY`, and no `rndr-id`. A `POST` over `http://` answers `307` with the same three. A static site's `http://` redirect carried `cf-cache-status: EXPIRED` on 2026-11-27, and read `BYPASS` by 2026-12-26 ([below](#every-answers-cf-cache-status-w4m703)).

## Every answer's `cf-cache-status` (w4/m703)

**Captured:** 2026-11-27, 11:44–12:00 UTC, with `curl` from the same client, read-only requests only, each repeated at least twice. Sites: `httpbin.onrender.com` (web service), the static sites `vue`, `create-react-app`, `sveltekit-static`, `gatsby`, `hugo`, `jekyll` and `gridsome` (`.onrender.com`; the last four publish a `404.html`), two suspended static sites and one suspended web service (their names are left out), and hosts no service owns. Requests to Cloudflare's edge in one data center (`SJC`) land on different machines, so a second request sometimes reads `MISS` again.

**The HTTP-to-HTTPS redirect.** No redirect carries `rndr-id`; every one carries `server: cloudflare` and `cf-ray`.

| Answer | `cf-cache-status` | Other headers |
| --- | --- | --- |
| A web service's `301` (`GET`, `HEAD`), with or without a query | `DYNAMIC` | no `age`, no `vary` |
| Any `307` (`POST` and other methods), web service or static site | `DYNAMIC` | no `vary`, except a static site's `PUT` (below) |
| A static site's `PUT` `307`, on the HTTP hop and a pair's onward hop, with or without a body (re-captured 2026-12-11, w4/845) | `DYNAMIC` | `vary: accept-encoding` (lower case); a static site's `PATCH`, `POST` and `DELETE` `307`s and a web service's `PUT` carry none |
| A host no service owns, `301` | `DYNAMIC` |  |
| A static site's `301` (`GET`, `HEAD`): a path never requested before, the same path again, the root, `/about`, with or without a query (re-captured 2026-12-27, [w8-routine/539](../../.pm/w8-routine/done/539.md), below) | `BYPASS` | no `age`; `vary: accept-encoding` (lower case) on every static-site `301`; the `Location` keeps the query |

**Render's CDN no longer stores a static site's `301` (re-captured 2026-12-27, w8-routine/539).** On 2026-12-27 at 09:44–09:45 UTC, plain-HTTP `curl` to `vue`, `hugo`, `gatsby`, `jekyll`, `create-react-app`, `sveltekit-static` and `gridsome` (`.onrender.com`), all through `SJC`, read 70 of 70 `301`s as `cf-cache-status: BYPASS` with no `age`: a `GET` to a path never requested before and again, a `HEAD` to another and again, a new path with a query and again, the root twice, the root with a query and `/about`. Each kept the visitor's query in its `Location`. A static site's `PUT` and `POST` `307`s still read `DYNAMIC`, the `PUT`'s with `vary: accept-encoding`. [w8-routine/526](../../.pm/w8-routine/done/526.md) read the same on 2026-12-26 at 09:01–09:12 UTC on six of these sites. A pair's onward hop was not read again: no public static-site pair on Render was found, and it read `BYPASS` on 2026-12-11 ([custom-domain-pairing.md](custom-domain-pairing.md#the-redirecting-halfs-full-answer-2026-12-11-w4m966)). **bex answers** the same since `384b4df226`, which drops the edge plugin's memo of a stored copy: on production at 10:24 UTC a disposable Free static site's port-80 `301` read `BYPASS` with no `age` and `vary: accept-encoding` on 9 of 9 rows beside `vue.onrender.com`'s, where it read `MISS` at 10:05 UTC before the roll.

Until then the 2026-11-27 capture read the redirect as a stored copy, which no longer holds: `MISS` for a path never requested before, then `HIT` with an `age` counting seconds since the first (a path first stored at 11:44 read `age: 911` at 11:59, and a site's root `age: 4963`, Cloudflare's 120 minutes for a `301` sent without `Cache-Control`, [Cloudflare](https://developers.cloudflare.com/cache/how-to/configure-cache-status-code/)), `EXPIRED` with no `age` past that, `HEAD` the same, `BYPASS` for a query on a path not stored, and `HIT` for a query on a path stored on that machine, whose `Location` dropped the visitor's query (`http://vue.onrender.com/?x=1` → `https://vue.onrender.com/`).

**A static site's answers over `https://`.** Each carries `server: cloudflare`, `cf-ray` and `rndr-id`, except where noted.

| Answer | `cf-cache-status` | Notes |
| --- | --- | --- |
| A file never requested at that data center (`/manifest.json`) | `MISS` | then `HIT` with `age: 0` |
| A file stored for another host, port or path (captured 2026-12-30, w8-routine/581, below) | `MISS` | then `HIT`: each has a copy of its own |
| A file stored longer ago than its `s-maxage=300` (`/`, `/favicon.ico`, `/js/app.*.js`) | `EXPIRED` | then `HIT`, `age: 0`, with the stored answer's `rndr-id` |
| A file whose header rule says `no-store`, `no-cache`, `private`, `max-age=0, must-revalidate` or `s-maxage=0` (captured 2026-12-29, w8-routine/564, below) | `MISS` or `EXPIRED`, then `HIT` | stored for 300 seconds like any other file |
| `HEAD` of a stored file | `HIT` | with `age` |
| A matching `If-None-Match`: `304` | `HIT` | with `age` |
| A `Range` on an icon: `206`; on a script: `200` (the range ignored, w8-routine/362) | `HIT` |  |
| A path with a query, the path stored | `HIT` | the path's stored answer |
| A missing file: bare `404` `Not Found` | `BYPASS` | a fresh `rndr-id` each time |
| A missing file on a site with `404.html`: the page, `cache-control: public, max-age=0, s-maxage=300` | `BYPASS` | not stored despite its `s-maxage` |
| The empty `200` of a path that is not UTF-8, or whose key is 950 bytes or longer ([below](#the-stored-copy-of-the-empty-200-w8-routine596)) | `MISS` | then `HIT` with an `Age` for 300 seconds, then `EXPIRED` once |
| A `HEAD` of a missing path answered since its last such `HEAD`, on a site with a `404.html` or without one (below) | `MISS` | the bare `404`'s header, no body framed |
| A route redirect (`vue`'s `/* → /index.html`, `301`) | `BYPASS` | a fresh `rndr-id` each time |
| A path an external rewrite answers, whatever the destination's `Cache-Control` ([below](#an-external-rewrites-answer-w8-routine593)) | `BYPASS` | the destination's own fields; `DYNAMIC` to other methods |
| `POST`, `PUT`, `DELETE` or `OPTIONS` (bare `200`, w8-routine/319), on a file, a missing file or a route-redirect path | `DYNAMIC` |  |
| A suspended static site (`503`, `x-render-routing: suspend-by-user`) | `BYPASS` to `GET`/`HEAD` (with `vary: accept-encoding`), `DYNAMIC` to `POST` | no `rndr-id`, no `Retry-After`, no `Cache-Control`, 256-byte HTML page; `http://` redirect read `EXPIRED`/`HIT` (not read again since a running static site's reads `BYPASS`, above); re-verified 2026-12-05 ([suspended-response.md](suspended-response.md)) |
| A suspended web service (`503`) | `DYNAMIC` across `GET`/`HEAD`/`POST` (`suspend-by-user`, 256 B; `suspend`, 243 B) | re-checked 2026-12-05 across 13 owner-suspended and 2 platform-suspended web services: every one read `DYNAMIC` with no `rndr-id`, no `x-render-origin-server`, no `Retry-After`, and no `Cache-Control` ([suspended-response.md](suspended-response.md)); the lone 2026-11-27 owner-suspended web service that read `BYPASS` with `rndr-id` was an outlier |
| A host no service owns over `https://`: `404` `Not Found`, `x-render-routing: no-server` | `DYNAMIC` | no `rndr-id` |

**A `HEAD` of a missing path alternates (captured 2026-12-28, [w8-routine/547](../../.pm/w8-routine/done/547.md)).** On 2026-12-28 at 08:37–08:55 UTC, `curl` 8.5.0 over TLS with `--http1.1` and `--http2`, on `hugo`, `gatsby` and `jekyll` (each publishes a `404.html`) and `create-react-app` (none) `.onrender.com`: a `HEAD` of a path never requested reads what its `GET` reads, the page with its `Cache-Control`, `etag`, `last-modified`, HSTS and two `vary` lines, or the bare `404`, `BYPASS`. The next `HEAD` of the path reads `Content-Type: text/plain; charset=utf-8`, `rndr-id`, `vary`, `x-content-type-options`, `cf-cache-status: MISS` and `Server`, with no `Cache-Control`, `etag` or `last-modified`, and the one after it the page again. A `GET` always reads the page and leaves the next `HEAD` the `MISS`: `HEAD`, `GET`, `HEAD`, `GET`, `HEAD`, `HEAD` of one path on `gatsby` read the page, the page, `MISS`, the page, `MISS`, the page; `HEAD`s of new paths each read the page. Neither the query (`?a=1`, then `?a=2`), the connection, the protocol nor `Accept-Encoding` plays a part, and the mark a `GET` left still held after 65, 190, 310, 577 and 1,352 seconds. To a client that takes `br` the `MISS` reads `Content-Encoding: br` and `Content-Length: 1`, the Brotli of an empty body, as if Render's origin answered the `HEAD` itself, where the page's `HEAD` frames the page's Brotli (641 bytes on `hugo`) and the bare `404`'s its 14. **bex answers** the same since the static server keeps, for each missing path an answer leaves marked, a mark the path's next `HEAD` takes, at most 16,384 at once (`lego/operator/internal/staticserver/missmark.go`); `TestStaticSiteHeaderOrderOnTheDeployedTraefik` reads both answers through the pinned Traefik build. On production since pin `84d77a001cb5`: on 2026-12-29 at 02:32 UTC 64 of 64 answers of a site with a `404.html` read as `hugo.onrender.com`'s.

**A header rule's `Cache-Control` keeps no file out of the cache (captured 2026-12-29, [w8-routine/564](../../.pm/w8-routine/done/564.md)).** A script over HTTP/1.1 read 247 files of 163 static sites (`.onrender.com`, found through public `render.yaml`s, names left out) whose answer carries a `Cache-Control` a shared cache may not store or must revalidate: `no-cache` (113 files), `no-store` alone or with `no-cache` (101), `max-age=0` with no shared lifetime or `s-maxage=0` (32) and `private, max-age=31536000` (1); pages, scripts, JSON and manifests. Each was read six times at 21:17–21:18 UTC (no coding twice, `gzip`, a browser's `Accept-Encoding`, `HEAD`, `If-None-Match`) and three times from 21:23:58. None of the 2,222 answers read `BYPASS`. The first read was `MISS` (137), `EXPIRED` (31) or `HIT` (79), the other five `HIT`, the `304` too, and more than 300 seconds later 245 of 247 read `EXPIRED` and then `HIT`; the other two had been fetched again meanwhile. `Age` went up to 292. The `Cache-Control`'s spelling and the order of the fields were those of a file with no rule: all 137 copies stored by a `MISS` read `Cache-Control` at first and `cache-control` from their first `EXPIRED` on. **bex answers** with `MISS`, then `HIT`, for such a file too since w8-routine/564, where it read `BYPASS` before: on production on 2026-12-30 at 03:06 UTC, 28 of 28 answers of four files of a disposable static site under `max-age=0, must-revalidate`, `no-cache`, `no-store` and `private`.

**Each host, port and path of a file is stored apart (captured 2026-12-30, [w8-routine/581](../../.pm/w8-routine/done/581.md)).** On 2026-12-30 at 15:30–15:42 UTC, `curl` 8.5.0 over TLS with `--http1.1` and `--http2`, all through `SJC`: three static sites under their `.onrender.com` host and their custom domain (`v5-chriskrycho-com` and `v5.chriskrycho.com`, `delsol-clock` and `delsol.markgarrison.io`, `whatseasonisitinhorizon` and `whatseasonisitinhorizon.com`), and `vue` and `wc3v` `.onrender.com`. A port nobody has named (`<host>:41234`) reads a site as if nothing were stored.

| Request | Render's answer |
| --- | --- |
| a file under one of the site's two hosts, twice, then under the other, twice, then under the first (11 files, 5 of them the custom domain first) | `MISS` or `EXPIRED`, `HIT`; `MISS` or `EXPIRED`, `HIT`; `HIT` |
| the same under a port of its own, `:08081` beside `:8081` too | `MISS`, then `HIT`. The host in upper case and `:443` read the host's own copy, HTTP/1.1 and HTTP/2 the same one |
| first a `HEAD`, a `Range` (`206`), a matching `If-None-Match` (`304`) or a query, then a `GET` | `MISS`, then `HIT`: each stores the copy |
| first an `Upgrade`, then a `GET`, and again | `MISS`, `MISS`, `HIT`: an `Upgrade` stores none either |
| `/`, then `/index.html` | `MISS`, `MISS` |
| two paths a `/* → /index.html` rewrite serves (`delsol-clock`: `/deep/a`, `/deep/b`), and one with a slash after it (`/deep/a/`) | `MISS` each, then `HIT` |
| `//a`, `/./a`, `/x/../a`, an unreserved byte encoded (`/%61`, `%2E`, `%2d`), a query | `/a`'s copy |
| `%2F` for a slash, `%2C` for a comma, a space or a tab after the name (`/a%20`) | the file, `MISS`, then `HIT`: a path of its own, `%2f` the same as `%2F` |
| a missing path's `HEAD` after its `GET` under another port | `BYPASS`, as a path's first: the mark of the row above is the host's too |

Render drops every copy when a deploy goes live ([static sites](https://render.com/docs/static-sites): "immediately invalidate our CDN caches"); no public site with two hosts was caught deploying, so that both hosts' copies go was not read. **bex answers** the same since w8-routine/581, where any host and path of a site read `HIT` once one had read the file: the static server still stores a file once, and marks the hosts and paths it has answered it for, at most 65,536 at once (`lego/operator/internal/staticserver/edgemarks.go`), under the site's revision, so that a deploy leaves none. On production since pin `003121fb07fb`: on 2026-12-30 at 22:01–22:09 UTC a disposable static site under its `onbex.co` host and a custom domain read as `delsol-clock` and `delsol.markgarrison.io` on every row of the table, and a second deploy left no copy under either host.

**Not captured:** a file under a header rule that sets a `Set-Cookie`, a `Vary` past `Accept-Encoding`, a `CDN-Cache-Control` or an `Expires`: none of the 755 live static-site hosts found through 1,794 public `render.yaml`s sends one on its root page, and no such rule in those files is live. bex reads `BYPASS` there by the web services' rules (an expired `Expires` only where the `Cache-Control` names no lifetime above zero). Cloudflare documents that an edge lifetime set by its customer overrides a `CDN-Cache-Control` ([CDN-Cache-Control](https://developers.cloudflare.com/cache/concepts/cdn-cache-control/)) and stores an answer with its `Set-Cookie` removed ([cache behavior](https://developers.cloudflare.com/cache/concepts/cache-behavior/)). Nor was a header rule that names `CF-Cache-Status` itself (it needs a Render account's own site). An external rewrite was read on 2026-12-31 ([below](#an-external-rewrites-answer-w8-routine593)).

## A caller's values

| Sent by the caller | What happened |
| --- | --- |
| `CF-Connecting-IP: 203.0.113.9` | refused before the app: `403`, `content-type: text/plain; charset=UTF-8`, `content-length: 17`, body `error code: 1000` and a newline (17 bytes), `cache-control: private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0`, `expires: Thu, 01 Jan 1970 00:00:01 GMT`, `referrer-policy: same-origin`, `x-frame-options: SAMEORIGIN`, `server: cloudflare`, `cf-ray`, `alt-svc`. No `rndr-id`: Render's proxy never saw it |
| `CF-Connecting-IP: hello` | the same `403` |
| `CF-Connecting-IP: 203.0.113.7` with a `CDN-Loop` | `200`, reaches the app with Cloudflare's `cf-connecting-ip` ([below](#a-cf-connecting-ip-beside-a-cdn-loop)) |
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

### A `CF-Connecting-IP` beside a `CDN-Loop`

**Captured:** 2027-01-01 06:43 UTC, on `httpbin.onrender.com/headers`, each request sent twice. `wc3v.onrender.com` (a static site), `dashboard.render.com` and one more web service refused and served the first three rows the same way.

Render's edge refuses a caller's `CF-Connecting-IP` only when the request's first `CDN-Loop` line is missing or empty. Any value there, a forged one too, has it served, with the header replaced by the address Cloudflare saw.

| Sent with `CF-Connecting-IP: 203.0.113.7` | What happened |
| --- | --- |
| nothing else, or `CF-Ray`, `CF-Visitor`, `CF-IPCountry` or `X-Forwarded-For` | the `403` `error code: 1000` |
| `CDN-Loop: cloudflare; loops=1` | `200`; the app reads `cf-connecting-ip: <client>`, `true-client-ip: <client>` and `cdn-loop: cloudflare; loops=2` |
| `CDN-Loop: forged`, `xcloudflare`, `,`, `;` or `""` | `200`; the app reads `cf-connecting-ip: <client>` |
| an empty `CDN-Loop`, or an empty line and then `CDN-Loop: forged` | the `403` |
| `CDN-Loop: forged` and then an empty line | `200` |
| `CDN_Loop: forged` (underscore) | the `403` |
| `CDN-Loop: cloudflare; loops=16` | the `403`, as without `CF-Connecting-IP` |

So a proxy behind Cloudflare that forwards every header to a Render service works: Cloudflare's `CDN-Loop` travels with its `CF-Connecting-IP`. A proxy that forwards the address and drops `CDN-Loop` is refused.

**bex** replaces the header on every row and refuses only the last. Its access log records which of the others Render refuses ([ADR022](../ADR022-tenant-isolation.md#client-identity-headers-a-tenant-app-receives-w8-routinem123), w4/m687/t004).

### A caller's header in another punctuation

**Captured:** 2027-01-02 01:21 UTC, on `httpbin.onrender.com/headers`, every header below in one HTTP/1.1 request.

| Sent by the caller | What the app reads |
| --- | --- |
| `X_Forwarded_For`, `X_Forwarded_Proto`, `X_Real_IP` | nothing, as for `CF_Connecting_IP` above |
| `X_Forwarded_Host`, `True_Client_IP`, `X_Request_Start`, `CDN_Loop` | the caller's header |
| `X.Forwarded.For`, `X.Forwarded.Proto`, `X.Real.IP`, `True.Client.IP`, `X.Request.Start`, `CF.Connecting.IP`, `CF.IPCountry`, `CDN.Loop` | the caller's header |
| `X_Custom_App`, `X.Custom.App` | the caller's header |

**bex** passes the last row and removes the others: a header the edge sets, removes or reads reaches an app in its hyphenated spelling alone ([ADR022](../ADR022-tenant-isolation.md#client-identity-headers-a-tenant-app-receives-w8-routinem123)). The user signed that difference off on 2027-01-01.

### A caller's `Forwarded`

**Captured:** 2026-12-31 01:08 UTC and the minutes after, on `httpbin.onrender.com/headers`, over HTTP/1.1 and HTTP/2, each request sent twice beside one without the field.

| Sent by the caller | What the app received |
| --- | --- |
| no `Forwarded` | none: the edge adds none |
| `Forwarded: for=203.0.113.9;host=forged.example;proto=http` | the same value, unchanged, beside the edge's own `host`, `x-forwarded-for` and `x-forwarded-proto` |
| a list, `for="[2001:db8::1]:80", for=203.0.113.9`; text that is no RFC 7239 element | the same, unchanged (HTTP/2 only) |
| two `Forwarded` lines | the first line. The echo reads one line of `X-Dup-Test` too, so whether it or the edge dropped the second is not known |

Render's cache keeps a page for each value: of four `HEAD`s in a row to `/favicon.ico` on `create-react-app.onrender.com`, the two with a `Forwarded` of their own read `cf-cache-status: MISS`, and the two without one `EXPIRED`, then `HIT`.

**bex answers** the same: the app receives the caller's lines unchanged on a web service with or without its edge cache, on one that is waking, and through a static site's external rewrite, and the cache keeps a page for each value ([ADR004](../ADR004-app-deployment.md)). What Render sends an external rewrite's destination was not captured.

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

## A path's escapes, dot segments and repeated slashes (w6/481)

**Captured:** 2026-12-29 about 17:50 UTC, with `curl --path-as-is` over HTTP/2 and HTTP/1.1, on `go-httpbin.onrender.com`, whose `/anything` answers the URL it read. Every answer carries an `rndr-id`.

**Render hands a web service the path as the client sent it**, but for the refusals of [§ Methods, dot segments and header fields](#methods-dot-segments-and-header-fields-cloudflare-answers-itself-w8-routine498). bex's edge cleans it first: Traefik's entrypoint decodes an escaped letter, digit, `-`, `.`, `_` or `~` and writes every other escape in upper case (`normalizePath`), then merges repeated slashes and resolves `.` and `..` segments (`sanitizePath`), before it routes. No patch of bex's build touches either function.

| The client sends | The app reads on Render | The app reads on bex |
| --- | --- | --- |
| `/anything/s%72v%2Dx%7Ey%2ez` | as sent | `/anything/srv-x~y.z` |
| `/anything/a%2fb%2Fc%2a%2A%20` | as sent | `/anything/a%2Fb%2Fc%2A%2A%20` |
| `/anything/a%252fb%2572` | as sent | as sent |
| `/anything/a/%2e%2e/b` | as sent | `/anything/b` |
| `/anything/a/../b`, `/anything/a/./b` | not cleaned: the app's own Go router answers its `301` to the cleaned path | `/anything/b`, `/anything/a/b` |
| `/anything//a//b`, `/anything/https://example.com/x` | not cleaned: the same `301` | `/anything/a/b`, `/anything/https:/example.com/x` |

bex's column follows from the two functions and was read on a local `traefik:v3.7.17` in front of an app that echoes its URL, with paths of the same shapes. Where a Render host serves `/a/../b` as the cleaned path (above), the service behind it cleaned it.

**What the cleaning protects.** An Express app with `app.use('/private', requireSignIn)` ahead of `express.static`, whose folder holds `private/a.txt`, read the same day with no proxy in front and behind that Traefik:

| Path | As sent, as Render's edge hands it on | Behind Traefik |
| --- | --- | --- |
| `/private/a.txt` | `401` | `401` |
| `/%70rivate/a.txt`, `/privat%65/a.txt` | `200`, the file | `401` |
| `//private/a.txt`, `/./private/a.txt`, `/x/../private/a.txt`, `/x/%2e%2e/private/a.txt` | `200`, the file | `401` |

Express matches the guard on the path as sent, and the static handler decodes and resolves it. Render leaves that to the app. Handing paths on as sent would open the same gap in every app on bex that has it, so the difference waits for the user ([w6/481](../../.pm/w6/blocked/481.md)).

**`api.bex.co`.** Cloudflare, in front of it, hands the path on as sent: on the same zone, `https://bex.co/nope-x/%2e%2e/y` and `/nope-x//y` reach that site's origin uncleaned, which answers each with a `301` to the clean path. Cloudflare's URL normalization, where it applies to the origin, resolves dot segments and unescapes the same characters in one step, so it is off there. Only Traefik makes bex-api read `/v1/services/s%72v-<id>` as `srv-<id>`.

## A request target Go cannot parse, and `*` (w8-routine/m993)

**Captured:** 2026-12-24 23:12–23:18 UTC, with `curl` 8.5.0 and `--path-as-is` over HTTP/2 and HTTP/1.1, on `wc3v.onrender.com` and `create-react-app.onrender.com` (static sites), `httpbin.onrender.com` (a web service) and `api.render.com`. Every host answered every row alike, and no answer below carries an `rndr-id`, so none reached a service. The commands: `curl -g --path-as-is --http2 https://<host>/%zz`, the same with `--http1.1` and over `http://`, `-X HEAD`/`-X POST`/`-X TRACE` for the order, and `--request-target` for `*` and the absolute form.

**The rule.** Go's server refuses a path holding a `%` that two hex digits do not follow; Render's hosts split those targets in two:

- Cloudflare's front answers the target with its own `400` page unless the target ends inside its first bad escape. A `?` or `#` counts as a byte that is not hex, and a bad escape in the query passes.
- A target whose one fault is an escape its end cuts short (`%`, or `%` and one hex digit, as its last bytes, every earlier escape well formed) is passed on to Render's proxy, a Go server, which cannot parse it either. Over HTTPS the proxy resets it, and Cloudflare answers `520`. Over plain HTTP Cloudflare passes on the proxy's own plain-text `400`.

| Request | Render's answer |
| --- | --- |
| a bad escape the target does not end in: `/%zz`, `/a%G1b`, `/%zz/b`, `/%e/x`, `/a%/b`, `/%ez`, `/%%41`, `/50%off`, `/sale-20%-off.html`, `/%z`, `/a%g`, `/%2z`, `/%z2`, `/%e%`, `/%%`, `/%zz%e`, `/%e%41`, `/%e/`, `/%e?x=1`, `/a%?x`, `/a%2?x` | the `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488) (155 bytes, md5 `38b4930f…`), `server: cloudflare`, `content-type: text/html`, `cf-ray: -`, and over HTTP/1.1 `Connection: close`. The same to `GET`, `HEAD` and `POST`, over `https://` and over `http://`, where it comes ahead of the `301`. |
| an escape the target's end cuts short, over `https://`: `/%e`, `/a%2`, `/100%`, `/%`, `/%E`, `/%41%e`, `/a%2F%` | `520`, `content-type: text/plain; charset=UTF-8`, `content-length: 16`, the body `error code: 520` and a newline, the `cache-control`, `expires`, `referrer-policy` and `x-frame-options` of the `1000` refusal, a real `cf-ray` and `alt-svc`. Over HTTP/1.1 the status line reads `HTTP/1.1 520 <none>` and the connection stays open. |
| the same over `http://` | `400`, `content-type: text/plain; charset=utf-8`, chunked, the body `400 Bad Request` (15 bytes, Go's), a real `cf-ray`, `cf-cache-status: DYNAMIC` on the web service and `BYPASS` with `vary: accept-encoding` on a static site, ahead of the `301`, once the request's body has come; no length to a `HEAD` or over HTTP/1.0, which it closes ([w8-routine/584](../../.pm/w8-routine/done/584.md)) |
| `OPTIONS *`, `GET *`, `HEAD *`, `TRACE *` | the `400` page, over both protocols and over `http://`; `OPTIONS /` reaches the service |
| a target that is neither a path nor an absolute URL: `foo`, `a/b`, `*?x`, `**`, `http://<host>:abc/` (HTTP/1.1), and the `:path` `foo`, `*?x` or `**` over HTTP/2 | the `400` page |
| an absolute-form target over HTTP/1.1: `GET https://<host>/%zz`, `GET https://<host>/%e` | as its path: the `400` page, then the `520`, once its host is one the edge serves ([§ A host the edge does not serve](#a-host-the-edge-does-not-serve-w8-routine577)) |

**The order.** The `400` page comes ahead of every other refusal Cloudflare makes: `TRACE /%zz`, `PURGE /%zz`, `FOO /%zz`, `get /%zz`, `/%zz` with `CDN-Loop: cloudflare; loops=16` or 257 header fields, and `OPTIONS *` with that `CDN-Loop`, all get it. A cut-short escape comes after them. `TRACE /%e` gets the `405` page of [§ Methods, dot segments and header fields](#methods-dot-segments-and-header-fields-cloudflare-answers-itself-w8-routine498), `PURGE /%e` PURGE's `400`, `get /%e`, `/%00%e` and `/../%e` the `400` page, `/%e` with `CDN-Loop: cloudflare; loops=16` the `403` `error code: 1000`, and `/%e` with 257 header fields the empty `400` (with `vary: accept-encoding` on a static site). `FOO /%e` gets the `520`, so it comes before the `405` of a method Cloudflare does not pass.

**The connection.** Over HTTP/2 the next stream on the same connection is served after each answer. Over HTTP/1.1 the connection stays open after the `520` and closes after the `400` page (`curl --http1.1` sending a refused URL and `/headers` in one run: one connection, then a new one after the `400` page).

**Controls.** `/?q=%zz` and `/?q=50%` reach the service, and so does a well-formed escape (`/%41nything`); `/%25zz` is an ordinary miss with an `rndr-id`.

**bex answers** every row the same way since the tenant edge runs bex's own Traefik build ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), w8-routine/m993). The patched Go server answers before any Traefik handler, so no row reaches the service, its request log or another entrypoint's backend. The `400` page comes with `server: cloudflare`, `cf-ray: -` and, over HTTP/1.1, `Connection: close`. A cut-short escape gets the `520` with Cloudflare's body and cache headers and a minted `cf-ray` (16 hex, `-FRA`) over HTTPS, with the connection kept open, and the plain-text `400` with a minted `cf-ray` and `cf-cache-status: DYNAMIC` over plain HTTP. Each comes ahead of the `301`, and the next HTTP/2 stream is served. A cut-short escape comes after Cloudflare's other refusals, in Render's order, since the build's patch `0004` ([w8-routine/501](../../.pm/w8-routine/blocked/501.md), 2026-12-25): `get /%e`, `/%00%e` and `/../%e` get the `400` page with `cf-ray: -`, `TRACE /%e` the `405` page, `PURGE /%e` PURGE's `400`, `/%e` with `CDN-Loop: cloudflare; loops=16` the `403` `error code: 1000`, and `/%e` with 257 header fields the empty `400`, each of the last three with a minted `cf-ray`, and `FOO /%e` the `520`. The server answers before Traefik routes, so it cannot tell a static site from a web service. **Walked on production** on 2026-12-25 with pin `4bfa55e7c815` ([w8-routine/m993/t005](../../.pm/w8-routine/done/m993/done/t005.md)). A disposable Free static site and web service in `bex-canary`, and a sandbox-shaped `onbex.co` host, gave every row above and its controls over HTTP/2, HTTP/1.1 and `http://`, and no refused row was in the web service's request log. These differences stay:

- A static site's answers to a cut-short escape are a web service's: over plain HTTP it reads `cf-cache-status: DYNAMIC` with no `vary`, with 256 header fields it gets the cut-short escape's answer where Render's static sites give the empty `400`, and with 257 or more its empty `400` has no `vary: accept-encoding` ([w8-routine/501](../../.pm/w8-routine/blocked/501.md)).
- No answer carries `alt-svc` ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211).

### A target's fragment, and its bytes past ASCII (w8-routine/587)

**Captured:** 2026-12-30 20:21–20:28 UTC, about 1,300 requests by hand on `go-httpbin.onrender.com`, whose `/anything` echoes the URL its app read, `wc3v.onrender.com` (a static site) and `www.autocentriromanord.com` (a custom domain): HTTP/1.1 over TLS, on port 80 and as plain HTTP to port 443, HTTP/1.0, HTTP/0.9 and HTTP/2, whose client sent its `:path` as it was. A request target has no fragment, and browsers and `curl` cut it off an address, but a client that does not is served.

| Target | Render's answer |
| --- | --- |
| a `#` after a path: `/a#b`, `/a#`, `/#a`, `/a##b`, `/a#?q=1`, `/a?q=1#b`, `/a?q=1#b?c`, `/a%23b#c`, `https://<host>/a#b` | what the target up to its first `#` reads, on every port and over HTTP/2: the app and port 80's `Location` read `/a`, `/a?q=1` or `/a%23b`, and so do `TRACE`, `PURGE`, `FOO`, a `CDN-Loop` past 16, 300 header fields and a host the edge does not serve |
| the same, whatever the fragment holds of a space, a `?`, a `/../`, `%00` or a bad escape (`/a#b c`, `/a#%zz`, `/a#%4`), and after a bad escape in the query (`/a?q=%4#b`) | the same |
| a `#` that cuts an escape of the path short (`/%#`, `/%4#a`, `/%e#`, `/a%#%41`), or beside a path the front refuses anyway (`/%zz#a`, `/%00#a`, `/../#a`) | the `400` page, `cf-ray: -`; `/..#/a` is `/..`, which is served |
| no path ahead of the `#`: `#a`, `#/a`, `?a#b`, `a#b`, `*#`, `http://<host>#a`, `http://<host>#/a`, `http://<host>?x/#a`, `CONNECT <host>:443#a` | the same page |
| a NUL or a CR in the fragment | the same page; over HTTP/2 the stream is reset with `PROTOCOL_ERROR` |
| any other control byte in the fragment (`\x01`, a tab, `\x7f`) | the empty `400` of one anywhere in a target ([§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516)), in its order |
| a byte past ASCII anywhere in the target, UTF-8 (`/é`, `/a?q=é`, `/a#é`) or not (`\xe9`, `\x80`), on a static site too, with no space beside it ([below](#a-target-with-a-space-in-it-w8-routine594)) | the same empty `400`, in the same order; percent-encoded (`/%e9`) it is served, and in a header field's value too |

**bex answered** a `#` in the path with Traefik's empty `400`, with no `Server` and no `CF-RAY`, and a space or a bad escape in the fragment as one of the target's own; it passed a `#` in the query on, so the app read `q` as `1#b` and port 80 redirected to it. A byte past ASCII reached the app, in the path percent-encoded.

**bex answers** these rows as Render's hosts do since the build's `bex.67` index, whose patch `0051` cuts the fragment before the server parses the target ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/587](../../.pm/w8-routine/done/587.md)). `TestUnparsedTargetsOnTheDeployedTraefik`, `TestUnreadRequestsOnTheDeployedTraefik` and `TestHTTPSRedirectOnTheDeployedTraefik` pin them, and `bex.66` fails them. **Walked on production** on 2026-12-30 (pinned in `003121fb07`) on a disposable web service of the same image and a disposable static site beside `go-httpbin.onrender.com` and `wc3v.onrender.com`: of 804 requests 351 read as Render's at 20:45 UTC on `bex.66` and 668 at 21:19 UTC on `bex.67`. None of the other 136 is a row above: they are the connection bex closes after an empty `400` beside a body (ADR018 edge-headers (20)), a path Traefik cleans ((22)), an HTTP/0.9 line ([w8-routine/589](../../.pm/w8-routine/done/589.md)), `CONNECT` and the words of `TRACE`'s status line ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)).

### A target with a space in it (w8-routine/594)

**Captured:** 2026-12-31 02:11–02:19 UTC, about 1,200 requests by hand on `go-httpbin.onrender.com`, over TLS, on port 80 and as plain HTTP to port 443, with HTTP/1.1, HTTP/1.0, no version and HTTP/2, whose `:path` may hold a space too, and 21 on `wc3v.onrender.com` (a static site). The front passes a target on as it came, unless a space is anywhere in it, its fragment included. It then writes the target again from the path it read, so the app and port 80's `Location` read another one. So does nginx before 1.21.1, the last to take a space in a request line: a model of its `ngx_http_parse_complex_uri` and `ngx_escape_uri` gives every row, over HTTP/1.1 and HTTP/2 alike.

| Target | Render's app reads |
| --- | --- |
| a byte past ASCII or a control byte in the path, or anywhere in the fragment: `/café menu.pdf`, `/a \x01`, `/é#b c`, `/a#b \x01` | the path percent-encoded, in upper case, and no fragment: `/caf%C3%A9%20menu.pdf`, `/a%20%01`, `/%C3%A9`, `/a` |
| an escape in the path: `/a b%2Fc`, `/a%2F?b#c d`, `/a b%7e%2B`, `/a b%e9`, `/a b%3F%23%25` | decoded, then a space, a `#`, a `%`, a `?`, a control byte and a byte past ASCII escaped again: `/a%20b/c`, `/a/?b`, `/a%20b~+`, `/a%20b%E9`, `/a%20b%3F%23%25` |
| slashes in a row, a `.` or `..` a slash follows, escaped too: `/a b//c`, `/a b/./c`, `/a b/../c`, `/a b%2F%2e%2e%2Fc` | `/a%20b/c`, `/a%20b/c`, `/c`, `/c`; one at the target's end stays (`/a%20b/..`) |
| an escape the target's end cuts short: `/a b%e`, `/a b%` | `/a%20b`, where `/a%e` gets the `520` |
| the query: `/a b?x%2Fy`, `/a b?%zz`, `/a b?/../c//d`; an empty one, `/a b?` | as it came; without its `?` |

| Target | Render's answer |
| --- | --- |
| a space, a control byte or a byte past ASCII in the query: `/a b?é`, `/é?b c`, `/a b?c d` | the empty `400` of one in a target with no space |
| a path the front refuses: `/a b%zz`, `/a%2 b`, `/a b%00`, `/a b/../../c`, and an escape cut short ahead of a `?` or a `#` (`/a b%e?x`) | the `400` page |

It is so whatever the method, in an absolute-form target, and for every answer the edge gives itself. With no version, one it writes again reads on port 80 the 57 bytes of any other target ([§ An HTTP/0.9 request](#an-http09-request-w8-routine589)). A static site's file is found by the path written again: `/x y/../index.html` and `/index.html#a b` are `/index.html`, `HIT` once that is.

Beside it, read 02:14–02:19 UTC:

- A NUL, or a CR no line feed follows, is answered at once however long its line is, up to the 60,000 bytes sent; so are a method, a host and a version the front refuses.
- Brackets in an absolute-form target around the name the `Host` field gives are read as if they were not there: `GET http://[<host>]/a` is served, and `GET http://[a]/a` with `Host: a:0` reads the 57 bytes of a port that is none. Around any other name they are a host nobody serves.
- On port 80 the 57 bytes of empty brackets (`http://[]/a`) come with `Server: cloudflare` ahead of their `CF-RAY`, but with no `Host` have none.

**bex answered** a byte past ASCII or a control byte beside a space with the empty `400`, and wrote the space alone as `%20`: `/a b%2Fc` reached the app as `/a%20b%2Fc`, and `/a b%e` got the `520`. **bex answers** these rows as Render's hosts do since the build's `bex.70` index, whose patch `0054` writes the path again ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/594](../../.pm/w8-routine/done/594.md)). `TestUnreadRequestsOnTheDeployedTraefik`, `TestUnparsedTargetsOnTheDeployedTraefik` and `TestHTTPSRedirectOnTheDeployedTraefik` pin them, and `bex.69` fails all three. **Walked on production** on 2026-12-31 (pinned in `eeaab023d0`) on a disposable web service of the same image and a disposable static site beside `go-httpbin.onrender.com` and `wc3v.onrender.com`: of 1,149 requests 769 read as Render's at 03:00 UTC on `bex.69` and 1,026 at 03:24 UTC on `bex.70`, and so did the static site's rows. Of the other 123, 5 are alike in all but what the app or the network adds, and the rest are below.

What still differs: a path that climbs above the root is cleaned and served, with a space in it or none ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)), and a `.` or `..` at a target's end, which Render's edge leaves to the app, is resolved, as in any path (ADR018 edge-headers (22)). Two more that no client meets: over TLS a name in brackets the connection's certificate names, beside another `Host`, reads error `1003` on Render and the `403` page on bex, and with no `Host` the 57 bytes there, as a name that ends in a dot does on port 80 beside one with port `0`; and a method, a host or a version past the first 4 KiB of a line is refused as the line ends on bex.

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

**bex answers** as Render's hosts do since the build's `bex.23` index and the edge plugin of [w8-routine/533](../../.pm/w8-routine/done/533.md) ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). Patch `0019` sends an answer the edge marks with `Connection: keep-alive` at once over HTTP/1.1, as `0013` does over HTTP/1.0, never held for a body on its way, and ends the connection after it unless the whole body came with the request. The refusals Cloudflare gives once the body has arrived read it first: in the server, error `1000`, too many header fields and the `520` (`edgeRefuse`), and in the edge plugin, error `1000`, too many header fields, a method Cloudflare does not pass and a static site's field count (`readBody`). They read up to 8 MiB of it until the build's `bex.34` index and the edge plugin of [w8-routine/545](../../.pm/w8-routine/done/545.md), and since then to its end, up to a byte past the 5,000 MiB the edge's hold passes on (patch `0028`'s `edgeHeldBody`, the plugin's `discardBody`). A client that waits for `100 Continue` reads it as the body is read. `TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik` pins the rows on bex's build, and `bex.22` with the plugin before it fails 26 of them. Over HTTP/2 they answer at once until the build's `bex.41` index and the edge plugin of [w8-routine/553](../../.pm/w8-routine/done/553.md), and since then read the body the same way (patch `0031`, the plugin's `readBody`), with no `100`; `TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik` pins those rows, and `bex.40` with the plugin before it fails them. These differences stay:

- The control byte's `400` beside a declared body reads `Connection: close`, where Render's reads `keep-alive` before it closes. bex closes after it even when the whole body came, a signed-off difference ([§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516), ADR018 edge-headers (20)).
- ~~Over HTTP/2 `RST_STREAM` `NO_ERROR` follows an answer bex's edge gives before the request's body has ended, `PURGE`'s `400` and the front's pages, and the `DATA` sent later draws `STREAM_CLOSED`, where Render's edge takes the rest of the body in silence~~ **Closed by [w8-routine/561](../../.pm/w8-routine/done/561.md) (2026-12-29)**, [below](#after-an-answer-that-comes-at-once-over-http2-w8-routine561).

**Over HTTP/2**, read on 2026-12-29 08:03–08:07 UTC ([w8-routine/553](../../.pm/w8-routine/done/553.md)) on the same two hosts and `go-httpbin.onrender.com`, frames written by hand over TLS, each refusal followed on its connection by a `FOO` on the next stream, which was served every time. With `content-length: 3` or none, and no `DATA` or one byte of it sent with the `HEADERS`:

| Request | Render's answer |
| --- | --- |
| error `1000`, `FOO`'s empty `405`, the empty `400` of 257 header fields (256 on the static site) and the `520` of `POST /%e` | nothing while the body is on its way. The answer comes 0.01–0.3 s after the `END_STREAM` sent 1.5 s after the `HEADERS`, and 0.03–0.28 s after the last byte of 16 MiB sent over 4 s |
| those, with the body never ended | `RST_STREAM` `PROTOCOL_ERROR` on the stream 15.01–15.02 s after the last frame, and no answer |
| `PURGE`, `TRACE`, `get`, `/a%00b` and `/..%2f` | the answer at once, and nothing after it: the `DATA` sent later draws no frame |
| any of them, an app's `POST /anything` and `GET /get`, with `expect: 100-continue`, a body or none | as with no `Expect`, and never a `100`, a body that never comes included |

On production (`bex.39`, the same minutes, `sbx-00000000000000000000--8080.onbex.co`) every refusal came at once, 0.16–0.19 s after the `HEADERS`, followed by `RST_STREAM` `NO_ERROR`, and with 16 MiB still to send; a request passed on read a `100` first. **Walked on production** on 2026-12-29 09:11–09:15 UTC, once Argo rolled the tenant Traefik onto `bex.41` (pinned in `0925fe1036`, 10 of 10 fresh connections then waiting for the body from 09:11:25 UTC), beside `httpbin.onrender.com` in the same minutes: 106 rows read the same status, the same timing (at once, 0.16–0.21 s after the body, or 0.17–0.20 s after the last byte of 16 MiB, where Render's read 0.02–0.27 s and 0.03–0.11 s), the same reset 15.17–15.20 s after the last frame (Render's 15.01–15.04 s), no `100` and the connection's next stream served. The one difference is the stream reset after an answer given before the body has ended (32 rows, [below](#after-an-answer-that-comes-at-once-over-http2-w8-routine561)).

**Walked on production** on 2026-12-27 02:26–02:30 UTC ([w8-routine/533](../../.pm/w8-routine/done/533.md)), once Argo rolled the tenant Traefik onto `bex.23` (pinned in `1479cbfc40`, answering 10 of 10 fresh connections at once from 02:25:48 UTC): 40 rows sent over TLS and to port 80 of `sbx-00000000000000000000--8080.onbex.co`, and to `httpbin.onrender.com` at 00:31–00:46 and 02:30–02:33 UTC, read the same status, `Connection` value, timing and connection end or reuse but for three differences: `PURGE` to `Expect: 100-continue` (3 rows), the control byte's `400` (3 rows) and the 15 s cut (2 rows). Since the build's `bex.24` index a client that waits for `100 Continue` reads it first ahead of `PURGE`'s `400` too, which then reads `Connection: keep-alive`, as on Render, walked on production on 2026-12-27 ([§ A request's body over HTTPS](#a-requests-body-over-https-w8-routine525), [w8-routine/534](../../.pm/w8-routine/done/534.md)). Since the build's `bex.32` index (patch `0026`) a refusal whose body never comes (error `1000` with no body or 1 of 3 bytes, `FOO` with 1 of 3) ends 15 s after the last byte with no TLS close, as on Render, where it had ended with one; walked on production on 2026-12-28 on `bex.33` ([slow-uploads.md § How a cut ends](slow-uploads.md#how-a-cut-ends-w8-routine543), [w8-routine/543](../../.pm/w8-routine/done/543.md)). On `bex.22`, 22 of the 35 rows read before the roll differed.

### After an answer that comes at once, over HTTP/2 (w8-routine/561)

**Captured:** 2026-12-29 17:21–17:33 UTC on `httpbin.onrender.com` and `wc3v.onrender.com`, frames written by hand over TLS. Each request, sent with no `END_STREAM`, got its answer at once: `PURGE`, `TRACE`, `get`, `POST` to `/a%00b`, `/..%2f` and `/%zz`, a repeated `If-None-Match` or `Expect`, and a control byte in a value (its empty `400`). The control byte, the rows past 2 s, the 10 bytes, the client's reset, the 266 requests and the trailers were read on `httpbin.onrender.com` alone.

| What the client sends next | Render's edge |
| --- | --- |
| nothing | after the answer's `END_STREAM`, `WINDOW_UPDATE` on the stream, which opens its window to 2^31-1 (+2147418111 on the 65,536 bytes it began with), and no other frame, 75 s later too |
| 3 bytes with `END_STREAM`, 0.5, 1.5 or 75 s later; 10 bytes where the request declared 3; 1 MiB at once; the client's own `RST_STREAM` | no frame, and the next stream is served |
| `DATA` after the `END_STREAM` | no frame, and the next stream is served |
| 266 such requests on one connection, none of them ended, whose `SETTINGS` allow 256 streams | every one answered, and the next stream served: an answered stream does not count |
| trailers | `GOAWAY` `PROTOCOL_ERROR`, and the connection closes |
| 1 KiB every 10 s | no frame, and the next stream served 440 s later. A connection that got nothing after the answer ended after 400 s, with `GOAWAY` `NO_ERROR` |

`DATA` on any other stream that has ended draws no frame either: after `FOO`'s `405`, an app's `200` to a whole body and the `PROTOCOL_ERROR` that ends a body that stopped coming. On a stream whose request had ended and whose answer was still to come (`GET /delay/3`) it drew `RST_STREAM` `STREAM_CLOSED`.

**bex answered** on production (`bex.48`, `sbx-00000000000000000000--8080.onbex.co`, the same minutes) each with `RST_STREAM` `NO_ERROR` after the answer and `STREAM_CLOSED` for every `DATA` sent later, on a stream that had ended in any other way too, and ended the connection 180 s after the answer with the body still coming. **bex answers** as Render's edge does since the build's `bex.49` index, whose patch `0035` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) opens the window and closes the stream after an answer of Cloudflare's own that comes at once, discards `DATA` on any closed stream in silence, and counts the connection idle only once none comes. `TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik` pins the answers that come at once, and `bex.48` fails them. The `413` to a body past 5,000 MiB still has its stream reset with `NO_ERROR`, so that its client stops: Render's over HTTP/2 was not read. **Walked on production** on 2026-12-29 beside `httpbin.onrender.com`: of 31 streams in 12 scenarios 13 read as Render's on `bex.48` (17:21–17:24 UTC) and 31 on `bex.49` (18:59–19:00 UTC, pinned in `ab9f4aba08`), and a body of 1 KiB every 10 s was taken for 440 s and the next stream served. Node's HTTP/2 client, which reported such a request as aborted, reads its answer. An idle connection, which closed after 180 s there, stays open for Render's 400 s since [w8-routine/567](../../.pm/w8-routine/done/567.md) ([slow-uploads.md § A connection with no request on it](slow-uploads.md#a-connection-with-no-request-on-it-w8-routine567)). A control byte in a value, which reset the stream on bex, gets its answer since `bex.52` ([§ A control byte over HTTP/2](#a-control-byte-over-http2-w8-routine566)).

### The limits the edge announces over HTTP/2

**Captured:** 2027-01-01 08:59 UTC on `httpbin.onrender.com` and `go-httpbin.onrender.com` (web services) and `wc3v.onrender.com` and `create-react-app.onrender.com` (static sites), one connection over TLS to each, by the `SETTINGS` frame the edge sends first. All four read the same.

| `SETTINGS` | Render's edge | bex's, `bex.73`, the same minute |
| --- | --- | --- |
| `MAX_CONCURRENT_STREAMS` | 256 | 250, Traefik's default |
| `INITIAL_WINDOW_SIZE` | 65,536 | 1,048,576 |
| `MAX_FRAME_SIZE` | 16,777,215 | 1,048,576 |
| `MAX_HEADER_LIST_SIZE`, `HEADER_TABLE_SIZE`, `NO_RFC7540_PRIORITIES` | not sent | 1,048,896, 4,096 and 1 |

So a client may have 256 requests open on one connection. **bex's edge** announces the same 256 since `http2.maxConcurrentStreams` is set in `traefik.values.yaml`; `TestHTTP2StreamsOnTheDeployedTraefik` reads it with the flags that file passes, and `scripts/gitops-validate.sh` checks them as rendered. Production announced it on 2027-01-01 from 09:39 UTC, five minutes after the push (`4b69e13d51`), on 85 fresh connections over TLS and 5 to port 80, beside `httpbin.onrender.com`'s 256. The other values are how each server takes a request's bytes, and bex keeps Go's. Neither edge speaks HTTP/2 on port 80 (below).

### HTTP/2 without TLS

**Captured:** 2027-01-02 02:46–02:50 UTC on port 80 of `httpbin.onrender.com` and `go-httpbin.onrender.com` (web services), `wc3v.onrender.com` (a static site) and `www.autocentriromanord.com` (a custom domain), and 05:43 UTC on port 443 of `httpbin.onrender.com` and `wc3v.onrender.com`, by hand over a socket. Every host answered a row alike.

| What came, where TLS agreed on no HTTP/2 | Render's edge |
| --- | --- |
| HTTP/2's client preface (`PRI * HTTP/2.0`, an empty line, `SM`, an empty line) and a `SETTINGS` frame, on port 80, as plain HTTP to port 443, or inside TLS that agreed on HTTP/1.1 or on nothing | over HTTP/1.1 the 155-byte `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488), with `Server: cloudflare`, `Date`, `Content-Type: text/html`, `Content-Length: 155`, `Connection: close` and `CF-RAY: -`, in that order, and the end of the connection |
| `PRI *` and no more, or the preface in pieces | the same at the `*`, as for any other `*` ([§ When the front answers](#when-the-front-answers-w8-routine592)). `PRI` or `PRI ` alone waits |
| `PRI * HTTP/2.0` with a `Host`, or the preface after an answer on a kept connection | the same |
| `Upgrade: h2c` with `HTTP2-Settings` on a `GET` to port 80 | the `301` a request without them gets ([§ What a request's `Connection` does](#what-a-requests-connection-does-w8-routine572)) |

So `curl --http2-prior-knowledge` fails on every `http://` address of Render's. TLS that agreed on HTTP/2 reads the preface as ever.

**bex answered** on production (`bex.74`, `sbx-00000000000000000000--8080.onbex.co`, the same minutes) the preface on port 80 with its `SETTINGS`, and a request on that connection with the `301` over HTTP/2. It waited for more after `PRI *`. On either port it waited after the preface's first line alone, and kept the connection after its `400` page where a `Host` came with that line. The rest of port 443's rows and the `h2c` upgrade read as Render's. `dashboard.bex.co`, behind Cloudflare, read as Render's.

**bex answers** as Render's edge does since the build's `bex.75` index: patch `0058` refuses the preface's line at its `*`, and `traefik-patches/0032` has an entrypoint speak HTTP/2 over TLS alone ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). `TestUnreadRequestsOnTheDeployedTraefik` pins the rows, and `bex.74` fails them. Production has read so since 2027-01-02 07:53 UTC, under four minutes after the push (`99740b8f61`): each row, by hand over a socket, on the same sandbox host beside `httpbin.onrender.com`, byte for byte but for the date, and `PRI *` on 60 fresh connections. Nothing of bex's spoke HTTP/2 there: the load balancer's health checks are plain TCP, and every tenant host sends port 80 on to HTTPS.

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

### Early Hints (w8-routine/m1006)

**Captured:** 2027-01-01 07:07–07:46 UTC with `curl` 8.5.0 `--http2`, on two httpbins, `httpbin-1.onrender.com` and `go-httpbin.onrender.com`, whose `/response-headers` answers with the fields its query names (about 200 requests), and with 3 `GET`s on a static site's own domain whose header rule sends `Link: <https://…>; rel=preconnect; crossorigin` for `/p/*` (found through its public `render.yaml`, name left out).

Render's edge keeps the links of a page's last answer and sends them in a `103 Early Hints` before it asks the app again, with one `link` field and nothing else. This is [Cloudflare's Early Hints](https://developers.cloudflare.com/cache/advanced-configuration/early-hints/), on for `onrender.com` and for a custom domain. Render's docs do not name it. Rails sends such links by default, from `stylesheet_link_tag` and `javascript_include_tag`.

| Request or answer | Render's edge | Read |
| --- | --- | --- |
| the first `GET` of a page whose answer names links, then the next ones | `200` alone, then `103` and `200` | both httpbins, over 60 pages; the static site, on a `HIT` too |
| the same path with another query | the `103`: the query is no part of the key | both, every row below |
| `HEAD` | the `103`, and its answer's links are kept | `httpbin-1`, 2 |
| `POST`, HTTP/1.1 | no `103`, and neither keeps nor forgets links | `httpbin-1`, 2 each, and 1 each to forget |
| a request with a `Cookie`, an `Authorization`, a `Range` or an `If-None-Match` | the `103` | `httpbin-1`, 1 each |
| an answer to a request with a `Cookie`, an `Authorization` or a `Range` | kept, and sent to a request with none | `httpbin-1`, 1 each |
| an answer with `Cache-Control: private`, `no-store` or `no-cache`, a `Set-Cookie` or `Vary: Cookie` | kept, and sent to everyone | `httpbin-1`, 1 each |
| an answer that names no link | the last answer's links once more, then none | both, every row |
| 26 min and 54 min after the last answer, with nothing in between | still the `103` | `httpbin-1` and `go-httpbin`, 1 each |
| 200 links, and one link of 12 KB | all of it | `go-httpbin`, 1 each |
| the answer after a `103` | `server-timing: earlyhints` as the last field, after `alt-svc`, or `, earlyhints` after the last value of the app's own `Server-Timing` | both, 5 |

**How a link is written** (52 spellings, 1 read each): every `Link` line in one field, joined with `, `. Each link is its target, with a fragment (`#x`) taken off, then its parameters by name, the last of each name, without the quotes around a value: `</b.woff2>; as=font; crossorigin; rel=preload`. Only `rel=preload`, `preconnect` and `prefetch`, in lower case and alone, are kept: `PRELOAD`, `"preload stylesheet"`, `modulepreload`, `dns-prefetch`, `next` and `canonical` are left out, and so is a link whose parameters hold a `%`, `*`, `'`, `!` or a brace. A value is split at each `;`, quoted or not, and an `imagesrcset` loses the quotes its commas need.

**Not read on Render**, and taken from Cloudflare's page: hints are kept for a path with no extension or with `.html`, `.htm` or `.php`, on a `200`, `301` or `302`, and some crawlers' user agents get none. No httpbin answers a path of its own, or another status, with a `Link`. Also not read: what the request log lists for such a request, since no service on Render is ours, and what a `404` or a `500` does to the links kept.

**What it means for a visitor.** That edge keeps any answer's links for everyone, so a URL an app gives one signed-in visitor, in a `Link` of a page behind a cookie, goes to the next one who asks for that path, signed in or not, and a `Link` a query put in an answer goes to those who sent none.

**bex answered** with no `103` of its own, and kept an app's from the client as that edge does (above).

**bex answers** as the table says since its Traefik build's `bex.73` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)), on a web service, its edge cache and a static site, but for whose links it keeps: **one visitor's link reaches no other.** An edge pod keeps a link once the app has given it to a visitor it could not tell from others:

- to a request with no query, no `Referer` that names a page, and no field but those a browser and the edge send of themselves, so no `Cookie`, `Authorization` or API key;
- where the answer says it is one visitor's own (`private`, `no-store`, a `Set-Cookie` or `Vary: *`, and Rails marks every page `private`), only once visitors of two networks have been given it so;
- an answer to any other request keeps of its links those the page, or the host's `/`, already sends, and adds none.

So these read otherwise than on Render, by design ([ADR018 services lifecycle](../ADR018/services-lifecycle.md)): a page only signed-in visitors are given has no hints but those the host's `/` gives anyone, a link only ever sent to a request with a query has none (every row of an httpbin's `/response-headers`), and a page marked `private` has them from its third visitor on. A `200` alone names links, as the two redirects were not read on Render; a redirect or a refusal (`401`, `404`) to a `GET` forgets them. Every user agent is sent them.

The links are kept by service, host and path, apart for each service, so none reads or writes another's. They take 64 KiB a service at most, 16 KiB a field and 32 MiB in all, in each edge pod, which learns a page by itself as each of Cloudflare's data centers does; the page asked for longest ago goes first. A request the edge refuses or answers in the service's place reads no `103`: an IP rule, a suspended service and a maintenance page. `TestEarlyHintsOnTheDeployedTraefik` pins it on bex's build.

**Walked on production** on 2027-01-01 at 08:49–09:14 UTC ([w8-routine/m1006](../../.pm/w8-routine/done/m1006/README.md)), from the minute the last edge pod ran `bex.73`, on disposable Free services in `bex-canary` beside `httpbin-1.onrender.com` in the same minute: 16 rows read alike on both, and 7 rows of a link that only a visitor with a `Cookie`, an `Authorization` or a query was given, or that a `private`, `no-store` or `Set-Cookie` answer named, had that link in a `103` on Render alone, as above. A `private` page's link, given to this host and to a service on bex, was sent to both from then on; one given to this host alone never was. An app that takes 1.5 s had its `103` on the client one round trip after the TLS handshake (0.17 to 0.19 s, where a round trip takes 0.17 to 0.19), and its `200` at 1.67 to 1.69 s. A Free service asleep for lack of traffic sent its `103` 0.16 s after the handshake, and its page 15.7 s later, once it had woken. An IP rule's `403` and a suspended service's `503` came alone, 9 of 9 each. A static site's header rule and its external rewrite read as a web service's. The request log lists one line a request, with the `200` and the body's bytes. A maintenance page and a service with edge caching need a paid plan and were read on the test harness alone. A custom domain, one more host of the same route, was not read on bex.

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

**bex answers** as Render's proxy does since the tenant edge runs the build's `bex.12` index, whose Traefik patch `traefik-patches/0003` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/522](../../.pm/w8-routine/done/522.md)) gives each answer its `Vary` as its header is about to be written: the encoding handler's value comes out, and `Accept-Encoding` follows the app's values on an answer of a type the edge compresses (`edgeCompressedTypes`, `lego/operator/internal/controller/edge_compression.go`), whatever the request named, and on an answer with no type the gzip handler encoded after sniffing text in its body. `TestVaryOnTheDeployedTraefik` pins it on a web service's chain over plain HTTP and HTTPS on HTTP/2, to `gzip`, `br` and no `Accept-Encoding`. Since `bex.17` ([w8-routine/528](../../.pm/w8-routine/done/528.md)) the proxy marks an answer the app encoded (`traefik-patches/0005`), which then carries Cloudflare's `accept-encoding` in place of the type's `Accept-Encoding`, as the table says, an empty `204` of a listed type carries `Content-Encoding: br`, and every `vary` line is spelled in lower case, Cloudflare's own written after the app's fields (`patches/0017`). **Walked on production** on 2026-12-26 ([w8-routine/528](../../.pm/w8-routine/done/528.md)): disposable Free web services of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary` read, for 19 shapes over HTTP/1.1 (an app's gzip to no `Accept-Encoding`, `gzip`, a browser's and a `HEAD`, its deflate, `/response-headers` with a `Content-Encoding` beside `Vary: Origin`, `Accept-Encoding` and `*` and on an image and a byte stream, a `204` to a `GET`, `gzip` and a `HEAD`, `/json`, an app's `Vary: Origin`, an image), the status, the field order and every `vary` and `Content-Encoding` line `go-httpbin.onrender.com` read in the same minute, the framing and `alt-svc` left out, in 1 of 19 rows on `bex.16` (13:03 UTC) and in 16 and 15 of 19 in two reads once Argo rolled the tenant Traefik onto `bex.17` (15:33–15:34 UTC). The two `deflate` rows are [w8-routine/540](../../.pm/w8-routine/done/540.md)'s; the others read Render's `cf-cache-status` or `vary` one place along, where Render's own reads of the same shape move it. **Walked on production** on 2026-12-26 ([w8-routine/522](../../.pm/w8-routine/done/522.md)): disposable Free web services in `bex-canary` of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images read, for 28 paths and methods over HTTP/2 and HTTP/1.1 with `gzip`, `br` and no `Accept-Encoding`, the status and `Vary` of their Render twins in 74 of 168 rows on `bex.11` (04:53–04:56 UTC) and in 158 once Argo rolled the tenant Traefik onto `bex.12` (05:24–05:27 UTC). These differences stay:

- ~~An app's `deflate`, `br` or `zstd` answer passes on as the app encoded it to a client that names no encoding or only `gzip`, and a `HEAD`'s `gzip` to one that names no encoding, where Cloudflare decodes them~~ closed by [w8-routine/540](../../.pm/w8-routine/done/540.md) ([§ An answer the app encoded](#an-answer-the-app-encoded-w8-routine540)).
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

## Which types are encoded (w8-routine/568)

**Captured:** 2026-12-29 23:40–23:55 UTC on `go-httpbin.onrender.com`, over HTTP/1.1 and HTTP/2: `/response-headers?Content-Type=…` with a body of about 540 bytes for 330 types and 11 other spellings of them, to `gzip`, `br` and no `Accept-Encoding`; 318 further shapes of six of the types (an `ETag`, `Accept-Ranges`, a `Range`, a `HEAD`, `no-transform`, the app's own `Vary` and `Content-Encoding`); and `/base64` bodies of 40 to 80 bytes.

Two servers encode an answer, each by a list of its own:

| On whose list | Types | `gzip` | `br` or a browser's | no `Accept-Encoding` |
| --- | --- | --- | --- | --- |
| both | `text/html`, `text/plain`, `text/css`, `text/javascript`, `application/javascript`, `application/x-javascript`, `text/xml`, `application/xml`, `application/rss+xml`, `application/json`, `image/svg+xml`, `text/markdown` | the proxy's Brotli, decoded and gzipped by Cloudflare | the proxy's Brotli | decoded |
| Render's proxy's alone | `text/csv`, `text/vtt`, `application/atom+xml` | decoded, in no coding | the proxy's Brotli | decoded |
| Cloudflare's alone | the 39 below | gzipped by Cloudflare | Brotli of Cloudflare's | as the app wrote it |
| neither | the other 276, `application/problem+json`, `application/graphql-response+json`, `application/x-ndjson`, `application/hal+json`, `application/yaml`, `text/calendar`, `text/event-stream`, `application/protobuf`, `application/pdf`, `font/woff`, `font/woff2` and `image/png` among them | as the app wrote it | as the app wrote it | as the app wrote it |

Every answer of a type on the proxy's list reads the proxy's `vary: Accept-Encoding`, and no other answer does. Cloudflare's 39 alone are `application/vnd.api+json`, `application/ld+json`, `application/geo+json`, `application/graphql+json`, `application/manifest+json`, `application/xhtml+xml`, `application/x-protobuf`, `application/wasm`, `application/javascript-binast`, `application/x-perl`, `application/x-httpd-cgi`, `font/ttf`, `font/otf`, `font/x-woff`, `application/vnd.ms-fontobject`, `application/eot`, `application/font`, `application/font-sfnt`, `application/font-woff`, `application/ttf`, `application/x-ttf`, `application/otf`, `application/x-otf`, `application/truetype`, `application/opentype`, `application/x-opentype`, `image/x-icon`, `image/vnd.microsoft.icon`, `text/x-component`, `text/x-markdown`, `text/x-script`, `text/x-java-source`, `text/js`, `text/richtext`, `multipart/bag`, `multipart/mixed`, `text/vnd.turbo-stream.html`, `application/vnd.apple.mpegurl` and `application/x-mpegurl`. Its [documentation](https://developers.cloudflare.com/speed/optimization/content/compression/) lists the first 36, and neither the last three nor `text/markdown`.

A type is read up to its first `;`, whatever follows, and in the case the app wrote: `Text/HTML`, `Font/TTF` and `application/x-mpegURL` are on neither list.

| An answer only Cloudflare encodes | Render |
| --- | --- |
| to a client that takes `gzip` or `br`, to a `GET`, a `POST`, a `PUT` and a `DELETE`, and to a `GET` with a `Range` the app ignores | encoded by Cloudflare: no `vary` but the app's own, no length, a strong `ETag` weak and no `Accept-Ranges` |
| to `*`, `deflate`, `zstd`, `gzip;q=0` or no `Accept-Encoding`, and to every client under `Cache-Control: no-transform` | the app's bytes, length, `ETag` and `Accept-Ranges` |
| under 50 bytes by its `Content-Length`, to `gzip` and `br` alike | as the app wrote it |
| a `HEAD`'s, where a `GET`'s would be encoded, with a length of the app's from 50 or none | `Content-Encoding: gzip` (or `br`), and the rest as a `GET`'s; under 50, as the app wrote it |

What Cloudflare gzips of the proxy's Brotli goes by the length of that Brotli, 50 bytes too: of 11 JSON bodies of 40 to 80 bytes of English text, `gzip` read the three whose Brotli is 50 or longer gzipped, one of 50 bytes among them, and the others in no coding, two of 51 and 52 bytes among them.

A `HEAD`'s fields go by the rule of [§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548) but for the `Content-Encoding`'s place, which it has none of. The places left are those of the `ETag`, the `Content-Length`, as if it stood after the app's other fields, and the `Accept-Ranges`: the weak `ETag` takes the one after the strong one's, ahead of Cloudflare's other fields where that is the `Content-Length`'s, and of those left `cf-cache-status` the second over HTTP/1.1 and the third over HTTP/2. All 32 shapes (each kind of `ETag`, `Accept-Ranges` or none, a length or none, each protocol) read so, in 254 of 256 reads.

**bex answered** by one list for both servers. It left 35 of Cloudflare's 39 in no coding, and gave the other four, `application/wasm`, `application/ld+json`, `application/manifest+json` and `application/xhtml+xml`, the proxy's `Vary`; it gzipped `text/csv` and `application/atom+xml` for a client that takes gzip alone, and gave `text/vtt` no `Vary`. **bex answers** as the tables say, with gzip for each Brotli (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)), since the tenant edge runs the build's `bex.53` index and the operator lists each type by the server that encodes it (`edgeCompressedTypes`, `lego/operator/internal/controller/edge_compression.go`). The build's Traefik patch `traefik-patches/0024` and Go patch `0039` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) read the two lists. `TestEdgeCompressionOnTheDeployedTraefik`, `TestVaryOnTheDeployedTraefik`, `TestETagOnTheDeployedTraefik` and the two header-order tests pin it. Walked on production on 2026-12-30 at 03:10–03:12 UTC on a disposable web service beside `go-httpbin.onrender.com` ([w8-routine/568](../../.pm/w8-routine/done/568.md)): 186 of 195 shapes of 33 types read alike in each of three walks, where 98 had before the operator's list. The other nine were `application/problem+json`, `application/graphql-response+json` and `application/x-ndjson` to three clients, which bex's list had held as on both servers' since [w8-routine/m83](../../.pm/w8-routine/done/m83/README.md): gzipped, with the proxy's `Vary`. [w8-routine/571](../../.pm/w8-routine/done/571.md) took the three off the list on 2026-12-30, after `go-httpbin.onrender.com` read them at 03:16 UTC as it had the day before, as the app wrote them to `gzip`, `br`, a browser's `Accept-Encoding` and none. Walked on production the same day at 09:36–09:37 UTC on another disposable web service: the three to `gzip`, a browser and none, over HTTP/1.1 and HTTP/2, read as Render's in all 18 shapes, three times over.

One difference stays: bex gzips an answer of a type on the proxy's list from 48 bytes of its own, where Cloudflare goes by the length of a Brotli body bex does not make ([ADR018 § Deploys](../ADR018/deploys.md), small responses).

## An answer with no type (w8-routine/530)

**Captured:** 2026-12-26 19:34–20:41 UTC on `httpbin-1.onrender.com` (gunicorn) and `httpbin.onrender.com` (uvicorn), `curl` 8.5.0 over HTTP/2 and HTTP/1.1, with `Accept-Encoding: gzip`, `br`, `gzip, br` and none.

Render's proxy is a Go server. It gives an answer with a body and no `Content-Type` the type Go's server sniffs (`http.DetectContentType` of the body it holds when the header goes out), and then that type's `Vary`:

| Answer the app sends with no `Content-Type` | Render |
| --- | --- |
| gunicorn's teapot, `/status/418`: 135 bytes with a `Content-Length` | `content-type: text/plain; charset=utf-8` and `vary: Accept-Encoding`, to `gzip`, to none and over HTTP/1.1. To `br` it is brotli-encoded by the proxy (88 bytes) and still typed. |
| its `HEAD`, uvicorn's empty `/status/200` | no type, no `vary`: Go's server sniffs no body it never gets |
| uvicorn's chunked `/stream/chars/20/10` and `/stream/chars/600/300`, which arrive in pieces | `text/plain; charset=utf-8` in 6 of 8 reads, brotli-encoded to `gzip, br`, with `vary: Accept-Encoding` in 2 of them; no type in the other 2, both with no `Accept-Encoding` |

**bex answered** with no type and, unless the gzip handler encoded the answer on its own sniff, no `Vary`. Traefik's entrypoint turns Go's sniffing off (`contenttype.DisableAutoDetection`), and Go's sniff would come after the gzip handler and `varyWriter` read the type anyway. **bex answers** as Render's proxy does since the tenant edge runs the build's `bex.19` index, whose Traefik patch `traefik-patches/0007` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) hands the app a `typeWriter` below the compress middleware's encoding handlers. It holds the final status of an answer Go's server would type until 512 bytes of body, a flush, a hijack or the handler's return, then passes it on typed by the body it held. A header flushed before any body, a `HEAD`'s and an empty answer go out with none, as Go's server writes them. `TestSniffedTypeOnTheDeployedTraefik` pins it on a web service's chain. **Walked on production** on 2026-12-26 ([w8-routine/530](../../.pm/w8-routine/done/530.md)): disposable Free web services of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images in `bex-canary`, read beside their Render twins in the same minute over HTTP/2 and HTTP/1.1, read Render's type and `Vary` in 2 of 5 rows on `bex.18` (20:01 UTC) and in 5 of 5 once Argo rolled the tenant Traefik onto `bex.19` (20:39 UTC). The teapot to `br` reads identity, as bex's edge offers no Brotli (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)). Two differences stayed, both closed:

- ~~A stream's header, which the edge flushes before any body, goes out with no type in every read, where Render's types it in most~~ closed by [w8-routine/541](../../.pm/w8-routine/done/541.md) ([§ A stream with no type](#a-stream-with-no-type-w8-routine541)).
- ~~To a client that takes gzip, the gzip handler encodes such a stream with `Vary: Accept-Encoding`~~ closed by [w8-routine/552](../../.pm/w8-routine/done/552.md) (below).

### A stream with no type (w8-routine/541)

**Captured:** 2026-12-28 00:13–01:06 UTC on `httpbin.onrender.com` (uvicorn) and `httpbin-1.onrender.com` (gunicorn), `curl` 8.5.0 over HTTP/2, with `Accept-Encoding: gzip`, `br`, `gzip, br`, `identity` and none; and on 2026-12-29 06:49 UTC the same over HTTP/1.1 and HTTP/2, 4 reads of each, with `go-httpbin.onrender.com`'s `/response-headers` for what Cloudflare does to an answer it encodes itself ([w8-routine/552](../../.pm/w8-routine/done/552.md)).

Render's proxy, Go's `httputil.ReverseProxy`, flushes the header of a stream (an answer with no length) from a timer it starts as the header is written (`maxLatencyWriter`), while it reads the stream's first piece. When that piece is already there, Go's server writes the header with it and types it by its sniff; when the timer wins, the header goes out alone, with no type. So the type follows a race, not the request:

| Answer | Render |
| --- | --- |
| uvicorn's chunked `/stream/chars/20/10`, no `Content-Type`, its first piece sent right behind its header and the next a second later | `text/plain; charset=utf-8` in 23 of 29 reads, with none, `gzip`, `br`, `gzip, br` and `identity` alike; a typed read is encoded for the client, `br` by the proxy and `gzip` by Cloudflare, and carries `vary: Accept-Encoding` in 1 of the 23 (a `br` read). An untyped read is neither encoded nor varied. |
| uvicorn's `/stream/3`, three lines at once | `text/plain; charset=utf-8` in 2 of 3 reads, no `vary` |
| gunicorn's `/stream/2`, which the app types `application/json` | `vary: Accept-Encoding` in 4 of 4 reads, encoded for the client |

No public Render app streams with no type and a first piece that lags; by Go's source its header goes out at once with no type.

**Who encodes it.** Render's proxy passes most typed reads on as it got them, and Cloudflare encodes them itself. Go's server sniffs the type only as it writes the header, after the proxy has chosen to compress nothing. On 2026-12-29, 33 of 40 reads of `/stream/chars/20/10` had a type. 27 of the 33 had no `vary`, and in each of those `cf-cache-status` follows the app's fields and Cloudflare's own `content-encoding` follows it, over HTTP/1.1 and HTTP/2, where an answer it decodes reads `cf-cache-status` among the app's fields over HTTP/1.1. Their Brotli starts with other bytes (`83 04 80`) than the proxy's does (`90 00 10`, in the 3 `br` reads that carry the proxy's `vary` and its `content-encoding` among the app's fields). gunicorn's typed `/stream/2` read the proxy's order and `vary` in 40 of 40.

| An answer Render's proxy leaves as the app wrote it (`application/vnd.ms-fontobject`, `application/wasm`, `font/otf`, `font/ttf`, `image/x-icon`, `text/x-component`) | Render |
| --- | --- |
| to a client that takes `gzip` or `br` | encoded by Cloudflare: no `vary`, chunked, a strong `ETag` weak and no `Accept-Ranges` |
| to no `Accept-Encoding` | the app's length, `ETag` and `Accept-Ranges`, no `vary` |

**bex answered** with no type in every read: the edge plugin's `originServerWriter`, which flushes for the proxy under Yaegi, flushed a stream's header at once, before any body, so `typeWriter` passed it on untyped. **bex answers** with the type of the stream's first piece since the plugin (`deploy/gitops/charts/traefik-plugins/clientipheaders`, `af22c9386f`) gives the header of a stream with no `Content-Type` or `Content-Encoding`, to a request that is not a `HEAD`, a delayed flush of `streamHeadWait`, 10 ms, which the flush of the stream's first piece takes over. A header whose first piece lags past it goes out with no type, as Render's proxy writes it, and typed streams and bodies of known length flush as before. `TestSniffedTypeOnTheDeployedTraefik` pins both on a web service's chain. **Walked on production** on 2026-12-28 ([w8-routine/541](../../.pm/w8-routine/done/541.md)): a disposable Free web service of the `dmuth1/fastapi-httpbin` image in `bex-canary`, read beside `httpbin.onrender.com` in the same minute, read no type in 8 of 8 rows (`/stream/chars/20/10` to none, `gzip`, `br` and `gzip, br`, `/stream/3` to none and `gzip`, and the first two over HTTP/1.1) before the plugin rolled (00:54 UTC), where Render typed 2 of its 4, and `text/plain; charset=utf-8` in 8 of 8 once Argo rolled the tenant Traefik onto it (typed from 01:02:49 UTC, 12 of 12 fresh connections by 01:05), where Render typed 4 of 4. A client that takes `br` reads identity, and `gzip, br` gzip, as bex's edge offers no Brotli (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)).

**The stream's `Vary`, encoding and lagging header.** bex gave a stream it typed its type's `Vary: Accept-Encoding` in every read and wrote it as an answer Cloudflare decodes, and for a client that takes gzip it held the header of one whose first piece lags for that piece, then gzipped it by the gzip handler's own sniff. **bex answers** as most of Render's reads do since the tenant edge runs the build's `bex.39` index ([w8-routine/552](../../.pm/w8-routine/done/552.md)). Its Traefik patch `traefik-patches/0016` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) marks a stream the edge types and gives it no `Vary`, weakens its strong `ETag` and drops its `Accept-Ranges` only where the edge gzips it, and sends a header flushed with no type at once and the body as the app wrote it. Its Go patch `0030` writes the marked stream's `cf-cache-status` after the app's fields and `Content-Encoding` after that. `TestSniffedTypeOnTheDeployedTraefik`, `TestHeaderOrderOnTheDeployedTraefik` and `TestHTTP2HeaderOrderOnTheDeployedTraefik` pin it on a web service's chain. **Walked on production** on 2026-12-29: two disposable Free web services in `bex-canary`, read over HTTP/1.1 and HTTP/2 beside `httpbin.onrender.com`, read as its typed reads with no `vary` do in 2 of 24 rows on `bex.38` (07:11 UTC) and in 23 of 24 on `bex.39` (07:43 UTC), the last one a stream whose first piece came past the 10 ms. A lagging stream's header came to `gzip` in 0.6 s, where it had waited the app's 2 s. These differences stay:

- ~~A stream the edge gzips that carries a strong `ETag` reads the weak `etag` among the app's fields, where Cloudflare writes it after them, or in the place of the `Accept-Ranges` it dropped, and over HTTP/1.1 `cf-cache-status` after them, where Cloudflare writes it in the place of the strong `ETag`~~ closed by [w8-routine/558](../../.pm/w8-routine/done/558.md) ([§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548)). No app on Render was found that streams with an `ETag` and no type.
- ~~A stream the app types itself, whose first piece lags, still has its header held for that piece for a client that takes gzip, an event stream's too~~ closed by [w8-routine/560](../../.pm/w8-routine/done/560.md) ([§ A stream the app types whose first piece lags](#a-stream-the-app-types-whose-first-piece-lags-w8-routine560)).

### A stream the app types whose first piece lags (w8-routine/560)

**Captured:** 2026-12-29 16:12–16:28 UTC, over HTTP/1.1 and HTTP/2, on two public MCP servers whose `GET /mcp` opens an event stream (`agent-scraper-mcp.onrender.com` and `tracemind-mcp.onrender.com`, uvicorn), and on the typed streams of `go-httpbin.onrender.com` and `httpbin-1.onrender.com` (`/stream/2`), 120 reads with `Accept-Encoding: br`.

| Answer | Render |
| --- | --- |
| `agent-scraper-mcp`'s `/mcp`, `text/event-stream`, whose first event, a ping, comes 15 s after its header | the header in 0.10–0.56 s in 14 of 14 reads, with no `Accept-Encoding`, `gzip`, `br`, `gzip, br`, a browser's, `identity` and `*`, and no body byte for the 6 s a read waited, or until the ping; no `content-encoding`, no `vary`, chunked over HTTP/1.1 |
| `tracemind-mcp`'s `/mcp`, the same | the header in 0.21–0.23 s to `gzip`, `br` and a browser's, with no body byte in 6 s |
| `/stream/2`, chunked and typed (`text/plain`, `application/json`), to `br` | 38 of 120 Brotli bodies start with `0c`: a 16-bit window and the empty block a Brotli writer puts out when it is flushed before anything is written. The other 82, and 10 of 10 of `go-httpbin`'s `/drip`, whose length the app names, start with the first piece's block |

So Render's proxy names its Brotli as it writes a header of a type it compresses, and the timer that flushes a stream's header (above) sends both ahead of a first piece that has not come: a lagging one's header does not wait. Cloudflare passes that Brotli on as it came to a client that takes it, a browser. What Cloudflare does with the header for a client whose body it decodes or gzips itself was not read: no public Render app was found that types a stream so and lags.

**bex answered** a client that names no coding at once, and one that takes gzip only with the first piece, whatever the type: the compress middleware's gzip handler (`gzhttp`) ignores a flush with nothing written. A browser's `EventSource` fired `open`, and `fetch` resolved, only with the first event. **bex answers** both at once since the tenant edge runs the build's `bex.48` index, whose Traefik patch `traefik-patches/0021` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) sends a header flushed before its body as it is flushed: an event stream's, a byte stream's and any other the edge does not gzip as the app wrote it, and one it gzips with `Content-Encoding: gzip`, whose body is gzipped as it comes. A typed stream that ends with no body therefore reads an empty gzip body where it read none and no coding. `TestSniffedTypeOnTheDeployedTraefik` pins it on a web service's chain. **Walked on production** on 2026-12-29: six streams of a disposable Free web service in `bex-canary`, whose first piece comes 2 s after their header, read over HTTP/1.1 and HTTP/2 to no `Accept-Encoding`, `gzip` and a browser's, sent 16 of 36 headers ahead of it on `bex.47` (16:49 UTC) and 36 of 36 on `bex.48` (17:16 UTC). An event stream the app encodes in `br` itself waits for its first piece on both ([below](#a-stream-the-app-encodes-itself-w8-routine565)).

### A stream the app encodes itself (w8-routine/565)

**Captured:** 2026-12-29 21:42–22:00 UTC, over HTTP/1.1 and HTTP/2, on four public Express apps behind the `compression` middleware (1.8), which picks Brotli for the `gzip, br` Cloudflare asks every app for. Each opens its event stream with `res.flushHeaders()`, so its header, `Content-Encoding: br`, goes out before any event. A copy of that shape run locally (Express 5, `compression` 1.8.1) sent its header 3 ms after the request, and no body byte after it until `res.flush()`.

| Answer | Render |
| --- | --- |
| `yen-backend`'s `/api/solicitudes/stream`, `capsaicin-backend`'s `/products/stream` and `synthcity-api`'s `/api/events`, whose first event the app writes and never flushes | no header in any read: 21 of 25 s over HTTP/1.1 (no `Accept-Encoding`, `identity`, `gzip`, `br`, `gzip, br`, a browser's and `*`), 12 of 20 s over HTTP/2 (none, `gzip`, `br` and a browser's), and 2 of `yen-backend`'s of 420 s (none and `br`). `yen-backend`'s own `/api/health` counted 3 more open streams while 3 reads waited, and none once they ended. |
| `wordftw`'s `/api/v1/events`, which flushes its first event, 16 bytes of Brotli, at once | the header with that event in 0.14–0.57 s, `Content-Encoding: br` to a client that takes `br` and decoded, with none, to every other |

So Render's edge holds the header of a stream the app encoded in `br` for the body's first piece, for the 420 s the longest read waited and whatever the client takes, where it passes on at once the header of an event stream in no coding (above). A body that does not decode shows why: it loses its `Content-Encoding` ([§ An answer the app encoded](#an-answer-the-app-encoded-w8-routine540)), so the header depends on the body's start. No public Render app was found that opens a `gzip` event stream and lags. Cloudflare looks at a `gzip` body only for a client that does not take gzip, so by the same rule only that client would wait; this is inferred, not read.

**bex answers** the same: `decodeEncoded` (`traefik-patches/0011` and `0015`) reads the first piece of a body it decodes, and of a `br` one a client takes, before the header goes out, and passes an app's `gzip` on unread, header at once, to a client that takes it. bex passes the client's own `Accept-Encoding` on to the app, so one that names only `gzip` has the app gzip its stream and reads its header at once, where Render's edge asks for `br` and waits. `TestDecodedOnTheDeployedTraefik` pins both codings on a web service's chain.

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

A suspended web service's `503` read `content-length: 256` over HTTP/2 on 2026-12-05 ([suspended-response.md](suspended-response.md)). A partial (`206`) answer of a listed type keeps its length ([§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548)); Render's framing of its `no-deploy` `502` is unread.

**bex answered** with the app's framing on every answer the compress middleware did not encode, and Go's server gave a short answer it gzipped a `Content-Length` of its own; the gzip handler (`gzhttp`), which passes no flush on before it has a body, held an app's empty chunked answer until Go's server gave it `Content-Length: 0`. **bex answers** as Render's edge does since the tenant edge runs the build's `bex.20` index, whose Traefik patch `traefik-patches/0008` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) has `varyWriter` set the `Content-Length` key of an answer that carries the edge plugin's `Rndr-Id` to no value, so that Go's server writes no length of its own: on an answer whose `Vary` it gives the type's `Accept-Encoding` when the request does not name `br` with a weight above zero, as bex's Go reads it (`patches/0017`), and on an app's answer of no length and no coding. A partial answer keeps its length, and a suspended service's `503`, which carries no `Rndr-Id`, the activator's. To a client that takes Brotli bex's edge gzips (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)), and a short gzipped body then reads Go's `Content-Length`, as Render's Brotli body reads its own. `TestFramingOnTheDeployedTraefik` pins it on a web service's chain. **Walked on production** on 2026-12-26 ([w8-routine/531](../../.pm/w8-routine/done/531.md)): disposable Free web services of the `kennethreitz/httpbin` and `dmuth1/fastapi-httpbin` images in `bex-canary`, read beside `httpbin-1.onrender.com` and `httpbin.onrender.com` in the same minute, read Render's framing in 17 of 42 rows (18 paths and encodings over HTTP/1.1 and HTTP/2, 6 over HTTP/1.0) on `bex.19` (21:20–21:22 UTC) and in 42 of 42 once Argo rolled the tenant Traefik onto `bex.20` (22:59–23:01 UTC). A browser's rows read gzip on bex and `br` on Render, each with its length. An owner-suspended fixture's `503` kept `content-length: 256`, and carried a `vary: Accept-Encoding` Render's does not; since `376ba943f6` a suspended web service's route leaves the compress instance out, and on 2026-12-28 its `503` read no `vary` in 24 of 24 rows ([w8-routine/542](../../.pm/w8-routine/done/542.md)). A new service's `no-deploy` `502`, once its own route serves it, reads chunked with `Rndr-Id` and `vary: Accept-Encoding`, the line of an answer through Render's proxy; Render's own was not read.

## An answer the app encoded (w8-routine/540)

**Captured:** 2026-12-27 10:36–10:42 UTC on `go-httpbin.onrender.com` and `httpbin-1.onrender.com` (gunicorn), `curl` 8.5.0 over HTTP/1.1, and HTTP/2 for three rows, each request once, with no `Accept-Encoding`, `gzip`, `gzip, deflate`, `deflate`, `br`, `identity`, `gzip;q=0` and a browser's `gzip, deflate, br, zstd`. The rows of a body that does not decode were read again, to `br`, `gzip, br` and `*` too, on 2026-12-29 03:25–03:46 UTC ([w8-routine/550](../../.pm/w8-routine/done/550.md)). The rows to `*` were read again on 2026-12-29 13:18–13:19 UTC, each shape twice, all agreeing ([w8-routine/557](../../.pm/w8-routine/done/557.md)).

Render's edge, Cloudflare, asks the app for `gzip, br` whatever the client named (go-httpbin's `/deflate` echoed `Accept-Encoding: gzip, br` to a client that named none and to one that named `gzip, deflate`), as its [compression documentation](https://developers.cloudflare.com/speed/optimization/content/compression/) says. It passes an answer the app encoded on as it came only when its coding is `gzip` or `br` and the client takes it, and decodes every other answer in a coding it knows, a `deflate` or `zstd` one for every client:

| The app's answer | Render |
| --- | --- |
| go-httpbin's `/deflate` (a zlib stream) to no `Accept-Encoding`, `deflate` or `identity` | decoded: no `Content-Encoding`, chunked |
| the same to `gzip` or `gzip, deflate` | decoded and gzipped again, `Content-Encoding: gzip`, chunked; over HTTP/2 too |
| the same to `br` or a browser's | decoded and brotli-encoded, chunked |
| gunicorn's `/brotli` to `br` | as it came, with its length |
| the same to no `Accept-Encoding` / `gzip` | decoded / gzipped again, chunked |
| go-httpbin's `/gzip` to `deflate`, `identity` or `gzip;q=0` | decoded, chunked |
| the same to `br` | decoded and brotli-encoded, chunked |
| `HEAD /gzip` to no `Accept-Encoding` or `deflate` | no `Content-Encoding`, no length |
| `HEAD /gzip` to `gzip` | the app's `Content-Encoding` and length |
| `HEAD /deflate` to no `Accept-Encoding` | no `Content-Encoding`, no length |
| `HEAD /deflate` to `gzip` or `gzip, deflate` | `Content-Encoding: gzip`, no length; over HTTP/2 too |
| `/response-headers?Content-Encoding=foo` or `=identity`, a body in no coding, to no `Accept-Encoding` or `gzip` | as it came, the app's `Content-Encoding` and length |
| `/response-headers?Content-Encoding=gzip`, `=deflate`, `=br` or `=zstd`, a body that does not decode, to no `Accept-Encoding`, and `=gzip` or `=deflate` to `deflate` | the bytes as they came, with their length and no `Content-Encoding` |
| `=deflate` to `gzip` or a browser's | as it came, `Content-Encoding: deflate` and its length |
| `=br` or `=zstd` to `gzip` | the bytes gzipped, chunked |
| `=br` or `=zstd` to `br`, `gzip, br` or a browser's | the bytes brotli-encoded, chunked, an `ETag` weak and no `Accept-Ranges`, over HTTP/2 and to a `Range` too; `=br` on `image/png` to `br` or a browser's: the bytes with their length and no `Content-Encoding` |
| `=gzip` to `gzip`, `gzip, br` or a browser's | as it came, `Content-Encoding: gzip`, its length and its `ETag`: Cloudflare does not look at a gzip body the client takes |
| `HEAD` of `=br` to `br` or a browser's | the app's `Content-Encoding: br` |
| `/gzip` and gunicorn's `/brotli` to `*`, `*;q=0`, `*;q=0.5`, `gzip;q=0, *`, `br;q=0, *`, `identity, *`, `deflate, *` and `zstd, *`, over HTTP/2 too, and `/gzip` to `*` with a `Range` | decoded, chunked: `*` names no coding, and every other row reads to `*` as to no `Accept-Encoding`, a `HEAD`'s and a body that does not decode too |
| the same to `gzip, *` and `br, *` | as to `gzip` and to `br` |
| the same under `Cache-Control: no-transform` | [§ An answer with `no-transform`](#an-answer-with-no-transform-w8-routine555): the app's coding still goes, and Cloudflare encodes nothing again |
| `HEAD /html` to `gzip`, a type Render's proxy compresses that the app did not encode | no `Content-Encoding` |

Every such answer to a `GET` reads `vary: accept-encoding` ([§ An answer's `Vary`](#an-answers-vary-w8-routine522)), and a `HEAD`'s none. A decoded answer reads as one Cloudflare decodes ([§ The order of an answer's header](#the-order-of-an-answers-header-w8-routine526)): its `cf-cache-status` among the app's fields over HTTP/1.1, then its own `vary` and `Content-Encoding`. A `HEAD`'s `Content-Encoding: gzip` follows `cf-cache-status`, over HTTP/1.1 and HTTP/2. Where `vary` and `cf-cache-status` sit moved between reads of one shape, as w8-routine/528 read. No public Render app was found sending a body that is `zstd` indeed, and none answers a `206` it encoded: go-httpbin answers a `Range` on `/deflate` with its `200`.

**bex answered** with the app's `deflate`, `br` or `zstd` as it came to every client, and with a `HEAD`'s `gzip` and its length to a client that named no encoding: Traefik's forwarder, Go's `http.Transport`, decoded only the gzip it asked the app for itself, on a request that named no encoding, and never on a `HEAD`, and the compress middleware passes on every answer that carries a `Content-Encoding`.

**bex answers** as Render's edge does since the tenant edge runs the build's `bex.30` index, whose Traefik patch `traefik-patches/0011` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) has the proxy decode an answer it marks (`traefik-patches/0005`) as the table says: `gzip` and `br` for a client that does not take them, and `deflate` and `zstd` for every client, the decoder reading the body as the proxy copies it, so a stream reaches the client as it decodes. The proxy asks the app for gzip where Go's transport would, so the transport decodes nothing itself, and a body that does not decode from its first bytes passes on as Render's does. The compress middleware gzips a decoded answer for a client that takes gzip, at the statuses and types it gzips and with no length, but not one with no type, which Render's proxy does not type, and gives a `HEAD`'s the `Content-Encoding: gzip` a `GET`'s would get; Go's patch `0025` writes them in Cloudflare's order. A partial answer passes on as it came, and a `zstd` frame wider than the 8 MiB window RFC 9659 asks a client to support passes on as it came, for a client that decodes it itself. `TestDecodedOnTheDeployedTraefik` pins it on a web service's chain over HTTPS on HTTP/1.1 and HTTP/2, and `TestHeaderOrderOnTheDeployedTraefik` its order. **Walked on production** on 2026-12-27 ([w8-routine/540](../../.pm/w8-routine/done/540.md)): a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary`, read beside `go-httpbin.onrender.com` in the same minute, 22 shapes (the table's `/deflate`, `/gzip`, their `HEAD`s and `/response-headers` rows over HTTP/1.1, and `/deflate` and its `HEAD` to `gzip` over HTTP/2), compared by status, `Content-Encoding`, framing, `vary`, the body's coding and the field order: 5 of 22 read Render's on `bex.28` (22:49–22:50 UTC), and 19 of 22 once Argo rolled the tenant Traefik onto `bex.30` (pinned in `378cbcbff2`, 12 of 12 fresh connections decoding from 23:49:12 UTC, 23:49–23:50 UTC). The three left: a browser's `/deflate` and `/gzip` to `br`, which Render brotli-encodes (below), and the HTTP/2 `/deflate` to `gzip`, which read Render's in all but where `vary` and `cf-cache-status` sit, which moves between Render's reads. These differences stay:

- A client that takes Brotli reads gzip, and one that takes only Brotli the decoded body, where Render's edge brotli-encodes it (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)).
- ~~A `br` body that does not decode reaches a client that takes `br` as it came, where Render's edge brotli-encodes its bytes~~ closed by [w8-routine/550](../../.pm/w8-routine/done/550.md), below.
- ~~An app's own `gzip` or `br` to `*` passes on as it came, where Render's edge decodes it~~ closed by [w8-routine/557](../../.pm/w8-routine/done/557.md), below.
- ~~The `ETag` weakened on an app's own `br` answer reads after `access-control-*`, among the app's fields, where Render's reads it ahead of them~~ closed by [w8-routine/558](../../.pm/w8-routine/done/558.md) ([§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548)).

Since the tenant edge runs the build's `bex.37` index, whose `traefik-patches/0015` reads the first 256 bytes of a `br` body for a client that takes `br` too, before the header goes out, a body they show is no Brotli reads as Render's hosts give it but for the coding: a client that takes gzip reads its bytes gzipped, chunked, with a weak `ETag` and no `Accept-Ranges`, and one that takes only `br` the bytes with their length and both fields as the app sent them (difference (3) again). A type the edge does not compress reads its bytes with their length, as on Render. The check goes by the start of the body: JSON and HTML never read as Brotli, but a text that opens with `-` or `/` can, and then passes on as `br`. No public Render app names `br` on such a body, so what Cloudflare does with one is not read. `TestDecodedOnTheDeployedTraefik` pins these rows too. **Walked on production** on 2026-12-29 ([w8-routine/550](../../.pm/w8-routine/done/550.md)): a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary`, read beside `go-httpbin.onrender.com` in the same minute, 15 `/response-headers` shapes over HTTP/1.1 and HTTP/2 each, compared by status, `Content-Encoding`, the body's coding, framing, `vary`, `ETag` and `Accept-Ranges`: 16 of 30 read Render's on `bex.36` (03:46 UTC), and 18 of 30 on `bex.37` (04:21 UTC, 10 of 10 fresh connections), the other 12 Render's Brotli to a client that takes it, which bex gzips, or sends as plain bytes to `br` alone.

Since the tenant edge runs the build's `bex.45` index, whose `traefik-patches/0020` has the proxy pass an app's `gzip` or `br` on only to a client that names it, `*` names no coding, and a `HEAD`'s decoded answer names `gzip` only to a client that does. The proxy had read `*` as RFC 9110 does, as every coding not named, and passed on the app's `gzip` and `br`, and a `deflate` body that does not decode under that name. bex's static server, whose answers pass the same proxy, reads `*` so too ([ADR029](../ADR029-static-sites.md)). `TestDecodedOnTheDeployedTraefik`, `TestEdgeCompressionOnTheDeployedTraefik` and `TestStaticSiteOnTheDeployedTraefik` pin it. **Walked on production** on 2026-12-29 ([w8-routine/557](../../.pm/w8-routine/done/557.md)): a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary`, read beside `go-httpbin.onrender.com` in the same minute, 25 shapes over HTTP/1.1 and HTTP/2 each, compared by status, `Content-Encoding`, the body's coding, framing, `vary`, `ETag` and `Accept-Ranges`: 22 of 50 read Render's on `bex.44` (13:31 UTC), and 48 of 50 on `bex.45` (14:09 UTC), the other 2 `/gzip` to `br, *`, which Render brotli-encodes (difference (3) again). A disposable Free static site, read at 20:01 UTC beside `vue.onrender.com` and `hugo.onrender.com`, gave a page, a script, a stylesheet, an icon and a `404.html` miss to `*`, `*;q=0.5`, `br;q=0, *` and `gzip;q=0, *` as to `identity`, as Render's do.

## An answer's `ETag` and `Accept-Ranges` (w8-routine/548)

**Captured:** 2026-12-29 01:20–01:34 UTC on `go-httpbin.onrender.com`, `curl` 8.5.0 over HTTP/1.1 and HTTP/2, with no `Accept-Encoding`, `gzip`, `br` and a browser's `gzip, deflate, br, zstd`: `/response-headers` with an `ETag`, `Accept-Ranges: bytes` and fields around them by name, on `application/json` and `image/png`, `/etag/abc` with `If-None-Match`, `/range/2000` with a `Range`, `/gzip`, `/deflate`, their `HEAD`s and `POST /post`. The two shapes read most, a strong `ETag` to no coding over HTTP/1.1 and over HTTP/2, read it weak in 15 of 15 and 15 of 15 reads.

Render's proxy passes an app's `ETag` and `Accept-Ranges` on with the Brotli it gives an answer of a type it compresses. Where Cloudflare decodes that body, or one the app encoded, for the client, it rewrites both, as nginx does:

| The answer | `ETag` | `Accept-Ranges` |
| --- | --- | --- |
| of a type Render's proxy compresses, to no `Accept-Encoding` or to `gzip`, gzipped again or not, a `HEAD`'s, a `POST`'s, over HTTP/1.0 and under `Cache-Control: no-transform` too | a strong one weak: `"v"` reads `W/"v"` | none, whatever its value |
| the same with a weak `ETag` | as the app sent it, a second `ETag` beside it too | none |
| the same with an `ETag` that is no quoted tag (`v`, `w/"v"`) | none, a second `ETag` dropped with it | none |
| the same with two strong ones | the first alone, weak | none |
| the same to a client that takes Brotli, a `HEAD`'s too: the proxy's body as it came | the app's | the app's |
| an image; a `304` to `If-None-Match` with the strong or the weak tag | the app's (the `304` a strong `"abc"`) | the app's |
| an answer the app encoded that Cloudflare decodes, or gzips the bytes of ([§ An answer the app encoded](#an-answer-the-app-encoded-w8-routine540)): a `HEAD`'s, a `br` body that does not decode to `gzip` | weak | none |
| an answer the app encoded passed on as it came, and the bytes of a body that did not decode | the app's | the app's |

A weakened `ETag` reads out of its order by name ([§ The order of an answer's header](#the-order-of-an-answers-header-w8-routine526)), where the `Content-Encoding` Cloudflare took out stood: after `content-disposition` and before `content-language`. A weak one keeps its place.

**Where its `cf-cache-status` reads (captured 2026-12-29 09:18–09:28 UTC, [w8-routine/554](../../.pm/w8-routine/done/554.md)).** On `go-httpbin.onrender.com`, `curl` 8.5.0, `/response-headers` of `application/json` with each kind of `ETag` and none, with and without `Accept-Ranges` (`bytes` and `none` alike), `Content-Disposition`, `Content-Language` and `Expires` beside them, to no `Accept-Encoding`, `gzip`, `zstd` and `identity`, 3 to 28 reads of each shape. Cloudflare writes the `cf-cache-status` of an answer it decodes in the place of a field it took out:

| `ETag` and `Accept-Ranges` as the app sent them | `GET` and `POST` over HTTP/1.1, `POST` and `PUT` over HTTP/2 | `GET` over HTTP/2 | `HEAD` over HTTP/2 | `HEAD` over HTTP/1.1 |
| --- | --- | --- | --- | --- |
| `Accept-Ranges`, with an `ETag`, strong or weak, or none | the strong `ETag`'s, or else the `Content-Encoding`'s, between `content-disposition` and `content-language` | the `Accept-Ranges`' | the `Accept-Ranges`' in 103 of 141 reads, after the app's fields in the rest | after the app's fields |
| no `Accept-Ranges` | the same | after the app's fields | after the app's fields | after the app's fields |
| an `ETag` that is no quoted tag, which Cloudflare drops, with `Accept-Ranges` or not | the `ETag`'s | the `Content-Encoding`'s | after the app's fields | the `Content-Encoding`'s |

Every other shape read so in most of its reads: of the last 480, 424 did, and most of the rest read `cf-cache-status` after the app's fields.

**bex answered** with it after the app's fields to a `GET` and a `HEAD` over HTTP/2 whatever Cloudflare drops, and by its own name, ahead of `content-disposition`, where the first column has the `Content-Encoding`'s place or an `ETag` Cloudflare drops. **bex answers** as the table says since the tenant edge runs the build's `bex.43` index, whose Traefik patch `traefik-patches/0018` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) marks what `varyWriter` drops and whose Go patch `0032` places the field by it; a `HEAD`'s over HTTP/2 always in the `Accept-Ranges`' place. `TestHeaderOrderOnTheDeployedTraefik` and `TestHTTP2HeaderOrderOnTheDeployedTraefik` pin it. **Walked on production** on 2026-12-29 ([w8-routine/554](../../.pm/w8-routine/done/554.md)): 48 shapes of a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary` read the table's order in 20 on the build before (09:52 UTC) and in all 48 on `bex.43` (10:28 UTC), 45 of them the order `go-httpbin.onrender.com` read most in the same minute.

**In an answer the app encoded, or Cloudflare encodes itself (captured 2026-12-29 14:12–14:26 UTC, [w8-routine/558](../../.pm/w8-routine/done/558.md)).** The same `/response-headers`, `ETag`s and fields on `go-httpbin.onrender.com` and `httpbin-1.onrender.com`, `curl` 8.5.0 over HTTP/1.1 and HTTP/2. With a `Content-Encoding` of `br` or `zstd` that the JSON body is not in, to `gzip` and a browser's `Accept-Encoding`, Cloudflare decodes the answer and encodes it again ([§ An answer the app encoded](#an-answer-the-app-encoded-w8-routine540)). On `font/ttf`, which Render's proxy passes on, it encodes the app's bytes itself, as it does a stream it types ([§ A stream with no type](#a-stream-with-no-type-w8-routine541)). 1,115 of 1,196 reads to `GET`, `POST` and `PUT` read the order their shape read most, most of the others with `vary` and `cf-cache-status` changed about, and the two hosts agreed on 82 of 84 shapes of an answer the app encoded, the other two read 3 and 4 times:

| `ETag` and `Accept-Ranges` as the app sent them | An answer the app encoded, over HTTP/1.1, and over HTTP/2 to `POST` and `PUT`: `cf-cache-status` / weak `etag` / Cloudflare's `vary` | the same to a `GET` over HTTP/2 | One Cloudflare encodes itself, over HTTP/1.1, and over HTTP/2 to `POST`: `cf-cache-status` / weak `etag` | the same to a `GET` over HTTP/2 |
| --- | --- | --- | --- | --- |
| a strong `ETag` and `Accept-Ranges` | the `Content-Encoding`'s / the `Accept-Ranges`' / last | the `ETag`'s / the `Accept-Ranges`' / last | the `ETag`'s / the `Accept-Ranges`' | last / the `Accept-Ranges`' |
| a strong `ETag` alone | the `Content-Encoding`'s / last / last | the `ETag`'s / last / last | the `ETag`'s / last | last / last |
| an `ETag` that is no quoted tag, dropped, and `Accept-Ranges` | the `Content-Encoding`'s / – / the `Accept-Ranges`' | the `ETag`'s / – / last | the `ETag`'s / – | the `Accept-Ranges`' / – |
| the same `ETag` alone | the `Content-Encoding`'s / – / last | the `ETag`'s / – / last | the `ETag`'s / – | last / – |
| a weak `ETag`, which keeps its place, or none, and `Accept-Ranges` | the `Content-Encoding`'s / – / last | the `Accept-Ranges`' / – / last | the `Accept-Ranges`' / – | last / – |
| a weak `ETag` or none alone | the `Content-Encoding`'s / – / last | last / – / last | last / – | last / – |

"Last" is after the app's fields, in the order `vary`, `cf-cache-status`, `etag`, `content-encoding`. One rule gives these places and those of the table above. Cloudflare writes its own fields in the places of those it took out, in this order: the `Content-Encoding` of an answer the app encoded, the `ETag` it weakened or dropped, the `Content-Encoding` of Render's proxy, and the `Accept-Ranges`. The weak `ETag` takes the place after the strong one's. Of those left, `cf-cache-status` takes the first, or to a `GET` over HTTP/2 the second, and `vary` the second after that; a field with no place left comes last.

A `HEAD`'s weak `ETag` reads in the `Content-Encoding`'s place on both hosts, and its `cf-cache-status` in one of two orders where Cloudflare dropped the `Accept-Ranges`. In the first it reads in their place over HTTP/2 and after the app's fields over HTTP/1.1, and with an `ETag` Cloudflare dropped the other way about, in the `Content-Encoding`'s place over HTTP/1.1. In the second it reads in the `Accept-Ranges`' place over HTTP/1.1 and after the app's fields over HTTP/2, and with a dropped `ETag` in the `Content-Encoding`'s and the `Accept-Ranges`'. An answer the app encoded read the first on `httpbin-1` and the second on `go-httpbin`. JSON the app did not encode read the first, and on `go-httpbin` the second in most of the reads whose answer named `gzip`.

**The app's `Content-Length` decides between the two (captured 2026-12-29 20:16–20:20 UTC, [w8-routine/563](../../.pm/w8-routine/done/563.md)).** `httpbin-1`'s app names a length to a `HEAD`, and `go-httpbin`'s names none: the same `br` answer, passed on to a client that takes `br`, reads `Content-Length: 97` on the first and no length on the second. Asked for one (`/response-headers?Content-Length=321`), `go-httpbin` reads the first order too, with each kind of `ETag`. The same request with `Transfer-Encoding=chunked` moves Cloudflare's `vary` in an answer the app encoded:

| `ETag` and `Accept-Ranges` as the app sent them, in an answer the app encoded | `HEAD`, a length: `cf-cache-status` over HTTP/1.1 / HTTP/2 | `HEAD`, no length: the same | `vary`, chunked: over HTTP/1.1, and over HTTP/2 to `POST` and `PUT` / to a `GET` over HTTP/2 |
| --- | --- | --- | --- |
| a strong `ETag` and `Accept-Ranges` | last / the `Accept-Ranges`' | the `Accept-Ranges`' / last | the `ETag`'s / last |
| a strong `ETag` alone | last / last | last / last | the `ETag`'s / last |
| an `ETag` that is no quoted tag, dropped, and `Accept-Ranges` | the `Content-Encoding`'s / last | the `Content-Encoding`'s / the `Accept-Ranges`' | the `ETag`'s / the `Accept-Ranges`' |
| the same `ETag` alone | the `Content-Encoding`'s / last | the `Content-Encoding`'s / last | the `ETag`'s / last |
| a weak `ETag`, or none, and `Accept-Ranges` | last / the `Accept-Ranges`' | the `Accept-Ranges`' / last | the `Accept-Ranges`' / last |
| a weak `ETag` or none alone | last / last | last / last | last / last |

So a `HEAD` goes by the rule above with places of its own: in order, those of the `ETag`, the `Content-Encoding`, whoever encoded the answer, the `Content-Length`, as if it stood after the app's other fields, and the `Accept-Ranges`. The weak `ETag` takes the `Content-Encoding`'s; of those left `cf-cache-status` takes the second over HTTP/1.1 and the third over HTTP/2, and one that takes the `Content-Length`'s reads last. JSON the app did not encode reads as with a length whether the app named one or not. In an answer the app chunked, `vary` takes the place after `cf-cache-status`'s, not the second after it. All 276 shapes read of an answer the app encoded (each method, protocol, `ETag`, `Accept-Ranges`, `Accept-Encoding` and length) read the rule's order most, in 1,629 of 1,752 reads.

Where `vary` and `cf-cache-status` both come last, over HTTP/2 to a `GET`, `vary` read first in 235 of 264 reads on the two hosts, 19 of 20 of `/gzip` decoded among them, where [w8-routine/536](../../.pm/w8-routine/done/536.md) and [w8-routine/540](../../.pm/w8-routine/done/540.md) had read it second on 2026-12-27.

**bex answered** both kinds with the weak `etag` in the `Content-Encoding`'s place, `cf-cache-status` as in an answer Render's proxy encoded, or on a stream after the app's fields, and `vary` always last. **bex answers** as the table says since the tenant edge runs the build's `bex.46` index, whose Go patch `0033` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) places the three fields by that rule. `TestHeaderOrderOnTheDeployedTraefik` and `TestHTTP2HeaderOrderOnTheDeployedTraefik` pin it. **Walked on production** on 2026-12-29 ([w8-routine/558](../../.pm/w8-routine/done/558.md)): 48 shapes of a `br` answer to `gzip` from a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary` read the order `go-httpbin.onrender.com` read most in the same minute in 22 on `bex.45` (14:24 UTC) and in 42 on `bex.46` (15:06 UTC), and 48 of plain JSON in 45 and 48. That build still wrote `cf-cache-status` ahead of `vary` to a `GET` over HTTP/2 where both follow the app's fields, a `HEAD`'s after the app's fields whatever `Accept-Ranges` Cloudflare dropped, and the `vary` of an answer the app chunked as a sized one's. **bex answers** as Render's edge does there too since the tenant edge runs the build's `bex.51` index: its Traefik patch `traefik-patches/0023` marks an answer the app encoded and named no length for, and its Go patch `0037` gives every method's fields their places by the one rule. The same two tests pin it. **Walked on production** on 2026-12-29 ([w8-routine/563](../../.pm/w8-routine/done/563.md)): of 120 shapes of a disposable Free web service of the same image, `br`, `/gzip`, `/deflate` and plain JSON to a `GET` and a `HEAD`, 96 read the order `go-httpbin.onrender.com` read most in the same minutes on `bex.50` (20:33 UTC) and 119 on `bex.51` (21:06 UTC), the last one Render's in 19 of 20 further reads.

A `GET` with a `Range` is the exception to what Cloudflare asks Render's proxy for. It asks for no coding but the client's, whatever the field says (`bytes=0-9`, `foo`, an empty one), so the proxy encodes the answer for the client itself and Cloudflare decodes nothing:

| `GET` with a `Range`, a type Render's proxy compresses | Render |
| --- | --- |
| to no `Accept-Encoding`, `identity`, `zstd` or `*`: a `206`, a `416`, a `404`, and a `200` from an app that ignores the `Range` | the app's length, `ETag` and `Accept-Ranges`, and no `vary` |
| to `gzip` or a browser's | encoded by the proxy, a `206`'s part too (100 bytes of `/range/2000` read 125 in gzip), with its length, `vary: Accept-Encoding` and both fields as the app sent them, its `Content-Encoding` among the app's fields and `cf-cache-status` after them |
| a `HEAD` or a `POST` with a `Range` answered `200` | as with none: decoded, `ETag` weak |

**bex answered** with both fields as the app sent them on every answer, but for the `Accept-Ranges` of one its gzip handler encoded, which klauspost's `gzhttp` drops, and gave an answer to a `Range` its type's `Vary` and, at a `200`, no length.

**bex answers** as Render's edge does since the tenant edge runs the build's `bex.36` index, whose Traefik patch `traefik-patches/0014` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) has `varyWriter` rewrite both on an answer whose length it takes out because Render's edge decodes it, and pass a `GET` with a `Range` on as the second table says, and whose Go patch `0029` writes the weakened `ETag` in Cloudflare's place. This closes the signed-off difference (2) of [ADR018 § Deploys](../ADR018/deploys.md). `TestETagOnTheDeployedTraefik` pins it on a web service's chain over HTTPS on HTTP/1.1 and HTTP/2, and `TestHeaderOrderOnTheDeployedTraefik` its order. **Walked on production** on 2026-12-29 ([w8-routine/548](../../.pm/w8-routine/done/548.md)): a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary`, read beside `go-httpbin.onrender.com` in the same minute, 22 shapes over HTTP/1.1 and HTTP/2 each, read Render's status, `ETag`, `Accept-Ranges`, `Vary`, `Content-Encoding` and framing in 8 of 44 rows on `bex.34` (01:45 UTC) and in 37 once Argo rolled the tenant Traefik onto `bex.36` (02:20–02:21 UTC); 6 of the 7 left are Render's Brotli, and 1 a `HEAD` to `gzip`, whose `Content-Encoding: gzip` Render named in 6 of 32 reads and bex does not. A static site's files carry the tags its origin, bex's static server, gives them ([ADR029](../ADR029-static-sites.md)). This difference stays:

- A browser reads bex's gzip under the app's strong `ETag` and its `Accept-Ranges`, where Render's reads Brotli under them, and a `206` to a client that takes gzip or Brotli reads the app's bytes, where Render's proxy encodes the part (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)).

## An answer with `no-transform` (w8-routine/555)

**Captured:** 2026-12-29 10:36–10:42 UTC on `go-httpbin.onrender.com`, `curl` 8.5.0 over HTTP/1.1 and HTTP/2, `/response-headers` with a `Cache-Control` that lists `no-transform`, alone and beside an `ETag`, `Accept-Ranges`, a `Content-Type` and a `Content-Encoding`, 3 to 8 reads of each shape. Every read of a shape agreed on its status, coding, framing, `vary`, `ETag` and `Accept-Ranges`.

Under `no-transform` Cloudflare encodes nothing, and decodes what it always decodes. Render's proxy does not look at the field:

| The answer under `no-transform` | Render |
| --- | --- |
| of a type Render's proxy compresses, to a client that takes gzip and no Brotli (`gzip`, `gzip, zstd`, `gzip, br;q=0`, `gzip, *`), to a `GET`, a `POST` and a `PUT`, a `POST` with a `Range` too | the app's bytes with no `Content-Encoding`, and all else as to a client that names no coding: chunked over HTTP/1.1, `vary: Accept-Encoding`, a strong `ETag` weak and no `Accept-Ranges` |
| the same to `br`, a browser's `gzip, deflate, br, zstd` and `gzip;q=1, br;q=0.1`, a `HEAD`'s and a `POST`'s too | Render's proxy's Brotli as it came, as with no `no-transform` |
| the same to a `GET` with a `Range` the app ignores | what Render's proxy encoded for the client, as with no `no-transform`: gzip to `gzip`, Brotli to a browser's |
| one the app encoded that Cloudflare would encode again (a body that does not decode, named `br` or `zstd` to any client, or `gzip` or `deflate` to `br`), a `Range` or none | the app's bytes with their length, their `ETag` and `Accept-Ranges`, and no `Content-Encoding`, to a browser too |
| one the app encoded that Cloudflare passes on (`gzip` or `deflate` named, to `gzip` or a browser's) | as it came |
| the `HEAD` of one the app encoded that names Cloudflare's gzip or Brotli otherwise (`deflate` to `gzip` or a browser's, `br` or `zstd` to `gzip`) | no `Content-Encoding` and no length |

Its header reads in the order an answer to a client that names no coding does ([§ The order of an answer's header](#the-order-of-an-answers-header-w8-routine526)). Cloudflare reads the directive between commas, on any `Cache-Control` line, in any case and with a value or none: `NO-TRANSFORM`, `no-transform=1`, `no-transform =1` and `max-age=0 , no-transform , a` count, and so does the member inside a quoted string of `ext="a, no-transform, b"`. `"no-transform"`, `ext="a, no-transform"`, `no-transform;a`, `no-transform a`, `a=no-transform` and `xno-transform` do not. No public Render app sends `no-transform` on a stream with no type, which Cloudflare encodes itself, or on a body that is `deflate`, `br` or `zstd` indeed.

**bex answered** with its gzip to every client that takes gzip, `no-transform` or not, which was the signed-off difference (1) of [ADR018 § Deploys](../ADR018/deploys.md), and named gzip on the `HEAD` of an answer the app encoded. **bex answers** as the table says since the tenant edge runs the build's `bex.44` index, whose Traefik patch `traefik-patches/0019` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) has the gzip handler pass on as it came an answer whose coding Cloudflare would give it. A stream with no type is read the same way, by the rule and not by a capture. `TestEdgeCompressionOnTheDeployedTraefik`, `TestETagOnTheDeployedTraefik` and `TestDecodedOnTheDeployedTraefik` pin it. **Walked on production** on 2026-12-29 ([w8-routine/555](../../.pm/w8-routine/done/555.md)): 24 shapes of a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary`, over HTTP/1.1 and HTTP/2 each, read as `go-httpbin.onrender.com`'s in the same minute in 14 of 48 rows on the build before (10:48 UTC) and in 40 on `bex.44` (11:22 UTC). The other 8 are its Brotli. This difference stays:

- A client that takes Brotli reads bex's gzip, and one that takes only Brotli the app's bytes, where Render's reads its proxy's Brotli, under `no-transform` as without it (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md)).

## A request the edge cannot read (w8-routine/516)

**Captured:** 2026-12-25 16:45–17:05 UTC on `httpbin.onrender.com`, with request lines written by hand over TLS (HTTP/1.1 by ALPN), as plain HTTP to port 80 and as plain HTTP to port 443, and `/headers` and `/post` to read what the service received. Every answer with `CF-RAY: -` comes from Cloudflare's front, nginx, before anything else reads the request.

| Request | Render's answer |
| --- | --- |
| a request line nginx cannot read: `hello`, `G@T /`, a tab or a leading space, `HTTP/1`, `HTTP/01.1`, `HTTP/1.1x`, `HTTP/0.9`, `HTTP/0.8`; `CONNECT %zz:443`; an HTTP/1.1 request with no `Host`, and any request with an empty `Host` or one that is not a host (`a b`), after a good one too; a repeated `Content-Length`, one that agrees included, and one that is not a length (`abc`, `-1`, `+3`, `3, 3`, empty); a NUL or a bare CR anywhere in a field line | the 155-byte `400` page of [§ A path that decodes to a NUL](#a-path-that-decodes-to-a-nul-w8-routine488), with `Server: cloudflare`, `Date`, `Content-Type: text/html`, `Content-Length: 155`, `Connection: close` and `CF-RAY: -`, in that order; a `HEAD` gets the header alone. The connection closes at once, a declared body unread. The same on every port. |
| a transfer coding nginx does not support: `gzip`, `gzip, chunked`, `chunked, chunked`, an empty one | the same, with nginx's 163-byte `501 Not Implemented` page |
| a version whose major number is past 1: `HTTP/2.0`, `HTTP/3.0`, `HTTP/9`, `HTTP/9.9`, `HTTP/10.0` | the same, with the 185-byte `505 HTTP Version Not Supported` page |
| HTTP/0.9, a request line with no version: `GET /`, and `GET / http/1.1`, whose last word nginx reads as part of the target | a page alone, with no status line, and the connection closed: over HTTPS the 151-byte `403 Forbidden` page, on port 443 the plain-HTTP page of [§ Plain HTTP sent to port 443](#plain-http-sent-to-port-443-w8-routine512), on port 80 the 57 bytes `Cloudflare encountered an error processing this request: `. `POST /`, `HEAD /`, `FOO /` and `GET /%zz` get the `400` page alone. Read whole in [§ An HTTP/0.9 request](#an-http09-request-w8-routine589). |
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
| a space in the target's path: `GET /anything/a b HTTP/1.1`, `/a  b`, `/a b c`, `/a b?x=1`, `/a b%20c`, a `HEAD`, the absolute form `https://<host>/anything/a b` | served: the app receives each space as `%20` (`/anything/a%20b`, `/anything/a%20%20b`), and port 80's `301` names the same `Location`. The rest of such a path is [written again](#a-target-with-a-space-in-it-w8-routine594) |
| runs of spaces before the target or the version, and spaces after the version: `GET  /anything HTTP/1.1`, `GET /anything  HTTP/1.1`, `GET /anything HTTP/1.1 `, `GET  /anything/a b  HTTP/1.1  ` | served as `GET /anything HTTP/1.1` (`/anything/a%20b`) |
| a minor version nginx reads digit by digit: `HTTP/1.2`, `HTTP/1.9`, `HTTP/1.10`, `HTTP/1.99`, `HTTP/1.100`, `HTTP/1.01` | served as HTTP/1.1, with `Connection: keep-alive`, and the next request on the connection served |
| `HTTP/1.1000`, a tab after the version or between the method and the target, `GET /a Hb HTTP/1.1`, `GET /a HTTP/1.1 HTTP/1.1` (the first run of spaces an `H` follows starts the version) | the 400 page |
| a space in the query (`/anything/a?x=1 y`, `/a b c?x=1 y`), a control byte in a target with no space in it (`\t`, `\x01`, `\x7f`) | Cloudflare's empty `400` of a control byte in a field's value: `Date`, `Content-Length: 0`, `Connection: keep-alive`, a real `CF-RAY`, and the next request served |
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

**bex answers** these rows as Render's hosts do since the tenant edge runs the build's `bex.10` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md)). Its patch `0010` reads a request line, a body's framing and a host-less HTTP/1.0 request as the front reads them: the app receives `/anything/a%20b`, `identity` frames no body and two `chunked` lines one, a transfer coding beside a `Content-Length` gets the front's `400` page with a minted ray and reaches no app, and HTTP/1.0 with no `Host` gets Cloudflare's `403` in its order on each port. Its patch `0011`, through `traefik-patches/0002`, ends a lingered connection as nginx does. `TestUnreadRequestsOnTheDeployedTraefik` pins the rows on bex's build, the reset read on the container's own address; `bex.9` fails them. Before it, bex answered the request lines with the 400 page, `identity` and two `chunked` lines with the 501 page, served a transfer coding beside a `Content-Length` as chunked, read no HTTP/1.0 transfer coding, routed HTTP/1.0 with no `Host` to the unknown host's `404 page not found`, and ended every lingered connection with a FIN. Port 80's redirect reads up to 1 MiB of a body before it answers (8 MiB since [w8-routine/525](../../.pm/w8-routine/done/525.md), and the whole body, up to 5,000 MiB, since [w8-routine/545](../../.pm/w8-routine/done/545.md)), as Render's edge reads one, so a client that sends `Expect: 100-continue` reads `100 Continue` first and the redirect once the body is sent, on a connection the edge keeps (`httpsRedirect.redirect` in the edge plugin, `TestHTTPSRedirectOnTheDeployedTraefik`); before, it read the `307` at once. **Walked on production** on 2026-12-26 02:36–02:38 UTC ([w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md)), once Argo rolled the tenant Traefik onto `bex.10` (pinned in `8fcf24ede2`, answering 10 of 10 fresh connections from 02:34 UTC): a disposable Free web service in `bex-canary` of the `mccutchen/go-httpbin:2.26.0` image, a sandbox-shaped host, `httpbin.onrender.com` and `go-httpbin.onrender.com` in the same minutes gave the same edge answers, status line, header order, body (md5) and ray, for the request lines, the framing rows and HTTP/1.0 with no `Host` on each port, and the web service's app received `/anything/a%20b`, no body for `identity` and `abc` for two `chunked` lines and HTTP/1.0's `chunked`, as Render's app did. Port 80's `100 Continue` was walked at 03:15 UTC, once the tenant Traefik loaded the plugin (`6cd349a4ea`): a `POST` with `Content-Length: 3` and `Expect: 100-continue` read `HTTP/1.1 100 Continue` at once, then the `307` with `Connection: keep-alive` once the body was sent, and the next request was served, on the sandbox-shaped host and a web service's host as on `httpbin.onrender.com` and `go-httpbin.onrender.com` (10 of 10 tries). Before the roll the same rows read `bex.9`'s 400 and 501 pages, a transfer coding beside a `Content-Length` served, and the unknown host's `404`. These differences stay:

- Over plain TCP a lingered connection still ends with a FIN on production, where Render's ends with a reset. bex's edge resets it, through the PROXY-protocol wrapper too (read on the published image's container, 2026-12-26), but the Hetzner load balancer in front of it ends the client's side of a connection its backend resets with a FIN: the server's close with unread bytes reads `ECONNRESET` on the container's own address and an orderly EOF through the load balancer. Parked on the user with [w8-routine/m997](../../.pm/w8-routine/blocked/m997/README.md) (ADR018 edge-headers (17)).
- `Content-Length`, `Transfer-Encoding`, `Host` and `Connection` are read whole or the request is refused, and the connection closed, since the build's `bex.11` index (patch `0012`, [ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). A signed-off difference (user decision 2026-12-25, ADR018 edge-headers (20)): read on Render on 2026-12-26 03:30 UTC (`httpbin.onrender.com`, over TLS), two `Host` fields are served for the first, a `Content-Length`, `Transfer-Encoding` or `Connection` line with a space before the colon and a folded line are left out and the request served, and the empty `400` of a control byte keeps the connection beside a declared body too. bex answers the first two with the `400` page and closes after the third. A control byte in the value of one of the four is no difference: both answer the `400` page for a `Content-Length`, the `501` page for a `Transfer-Encoding` and the empty `400` for `Connection: close`, each with the connection closed.
- `Transfer-Encoding: identity`, and more than one `Transfer-Encoding` field, get the answers of the rows above and then the connection closes, with `Connection: close`, since the build's `bex.14` index (patch `0014`), where Render keeps it: a signed-off difference (user decision 2026-12-26, ADR018 edge-headers (21)). One `chunked` field keeps the connection on both.
- An HTTP/1.0 request that asks for keep-alive keeps its connection after port 80's redirect and the host-less `403` since the build's `bex.13` index, as on Render ([§ An HTTP/1.0 request that asks for keep-alive](#an-http10-request-that-asks-for-keep-alive-w8-routine524), [w8-routine/524](../../.pm/w8-routine/done/524.md)); and after an answer passed on with a length or no body since `bex.22` and the edge plugin of [w8-routine/532](../../.pm/w8-routine/done/532.md).
- Over HTTPS Render's edge writes `100 Continue` itself and holds a request until its body arrives, sending it on with a `Content-Length`, and so does bex's edge since [w8-routine/525](../../.pm/w8-routine/done/525.md), up to 8 MiB a request ([§ A request's body over HTTPS](#a-requests-body-over-https-w8-routine525)).
- The answers bex writes through Go's response writer, an app's, port 80's redirect, the empty `400` of a control byte and the edge plugin's front pages, read in Render's order since the build's `bex.16` index ([§ The order of an answer's header](#the-order-of-an-answers-header-w8-routine526), [w8-routine/526](../../.pm/w8-routine/done/526.md)).

### An HTTP/0.9 request (w8-routine/589)

**Captured:** 2026-12-30 22:13–22:18 UTC on `go-httpbin.onrender.com`, about 3,100 request lines by hand over TLS, on port 80 and as plain HTTP to port 443. A line with no version is an HTTP/0.9 request, which no client of today sends. The front reads a line's method, then its target, then its version, and answers the first it cannot read.

| Line | Render's answer |
| --- | --- |
| a method that holds anything but `A`–`Z`, `_` and `-` (`get /`, `G1T /`); a target that is neither a path nor a scheme, `://`, a host and a path or nothing (`foo`, `#a`, `?a`, `*`, `a:b`, `http:/x`, `1x://<host>/`, `http://<host>#a`, `http://<host>?x`, `http://<host>:x/`, `http://a_b/`); a NUL or a CR anywhere in a target | the `400` page in the front's header, with `CF-RAY: -`, and the header alone for a `HEAD`, on every port: with no version, with `HTTP/1.1`, and with a version past 1, ahead of its `505` page |
| `GET http://<host>` with nothing after it | the same. A space ahead of the line's end, and the front reads it |
| no version, and any method but `GET`; a path the front refuses in any request (`/%zz`, `/../`, `/a%00`, `/%e?a`, `/%e#a`); a host that is none (`http://a..b/`, `http:///x`, `http://:80/`) | the `400` page alone, on every port, for a `HEAD` too |
| any other `GET` with no version: `/`, `/a#b c`, `/%e`, `/a b`, `/a?b%zz`, `http://a.b/` | over TLS the `403` page alone, on port 80 the 57 bytes, on port 443 the plain-HTTP page |
| one whose target Cloudflare refuses once the front has read it: a space in the query, a control byte or a byte past ASCII | on port 80 nothing at all; the same as the row above on the others |
| one that names a host the connection's certificate names: `http://<host>/a`, `x://<host>.:0/`, `https://<another of onrender.com>/` | over TLS too what port 80 answers, the 57 bytes or nothing |

About one in 60 of the 57-byte answers reads `error code: 1003` and a line end instead, whatever the target (4 of 264 at 22:55 UTC).

Brackets that hold no address (`http://[a]/`) are a host the edge does not serve ([§ A host the edge does not serve](#a-host-the-edge-does-not-serve-w8-routine577)): with `HTTP/1.1` the `403` page over TLS and error `1003` on port 80.

**bex answered** the first row with the `400` page alone when no version followed, or, for `*`, `a:b`, `http:/x` and `http://a_b/`, with the page of a line it reads, and with the `505` page ahead of a version past 1. It gave `/%e` the `400` page, a space in the query the 57 bytes, and a host it serves the `403` page over TLS. `http://a_b/` with `HTTP/1.1` read as a host it does not serve, and `http://[a]/`, which Go does not parse, the `400` page.

**bex answers** these rows as Render's hosts do since the build's `bex.68` index, whose patch `0052` reads a target as the front does before it looks at the version ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/589](../../.pm/w8-routine/done/589.md)). `TestUnreadRequestsOnTheDeployedTraefik` pins them, and `bex.67` fails them. **Walked on production** on 2026-12-30 (pinned in `e7eb81e033`) on a disposable web service of the same image beside `go-httpbin.onrender.com`: of 1,182 lines, all but 21 with no version, 569 read as Render's at 22:51 UTC on `bex.67` and every one at 23:14 UTC on `bex.68`, and so did the rows above with a version.

### When the front answers (w8-routine/592)

**Captured:** 2026-12-31 00:09–00:27 UTC on `go-httpbin.onrender.com`, about 2,500 requests by hand over TLS, on port 80 and as plain HTTP to port 443, most of them sent up to a point and the rest 2 seconds later. The front answers what it refuses as it reads it, and closes the connection.

| What came | Render's answer |
| --- | --- |
| a byte that no method, scheme, host or port may hold (`g`, `GET foo` and a space, `GET *`, `GET http:x`, `GET http://a_`, `GET http://a:x`), one that makes the version none or past 1 (`GET / Hx`, `HTTP/0`, `HTTP/2`), a NUL, or a CR no line feed follows, in the request line or in a field | the `400` page, or the `505`, at that byte, the line not ended |
| the end of a line whose path the front refuses (`/%zz`, `/a%00`, `/../`), or whose host is none (`http://a..b/`), and of a `Host` it refuses (`a,b`, `a..b`, `:443`, an empty one), after a good one too | the `400` page at the line's end |
| a second line of a field it reads once | the `400` page as that line ends |
| no `Host` with HTTP/1.1; then a `Content-Length` that is no length, one with a control byte too; then `TRACE`; then a transfer coding it does not know, one with a control byte too | the `400` page, the `400` page, the `405` and the `501`, in that order, once the header has ended |
| what the front reads: a control byte or a space in the query, `/%e`, `PURGE`, `FOO`, a host with a port that is none | nothing until the header has ended |

The client of a request refused so that is still sending reads the page and then the end of the connection: 573 of 573 tries over TLS and on port 80, with 1 KB to 1 MB behind the line. On port 80 some of them read the end as a reset. After its `501` the front waits up to 5 seconds for a declared body, as after `TRACE`'s `405`.

CRs ahead of a request line are skipped, and so are CRs repeated at the end of a field line: `X-A: a\r\r\n` reaches the app as `a`. Two CRs at the end of the request line or of the header get the `400` page.

On port 80 an absolute-form target whose brackets are empty (`http://[]/a`, with a port or none) gets the `403` of a port that is none, with its 57 bytes, ahead of `PURGE`'s `400`, where `http://[a]/a` gets error `1003`.

**bex answered** all but a second `Content-Length` and a NUL once the header had ended, or its 15 seconds had passed; the `501` ahead of a header with no `Host`, a `Content-Length` that is no length and `TRACE`, and at once where the coding or the length held a control byte; and `http://[]/a` with error `1003`. It closed the connection after the `501` at once, and gave a CR ahead of a line, or repeated at a field line's end, the `400` page.

**bex answers** these rows as Render's hosts do since the build's `bex.69` index, whose patch `0053` answers a line it refuses as it reads it ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/592](../../.pm/w8-routine/done/592.md)). `TestUnreadRequestsOnTheDeployedTraefik` pins them, and `bex.68` fails them. **Walked on production** on 2026-12-31 (pinned in `d073970ce6`) on a disposable web service of the same image beside `go-httpbin.onrender.com`: of 1,476 requests, most of them cut short or with two faults, 786 read as Render's at 01:03 UTC on `bex.68` and 1,428 at 01:30 UTC on `bex.69`, and 672 of 672 refused uploads read the page.

Three rows left here are closed in [§ A target with a space in it](#a-target-with-a-space-in-it-w8-routine594): the `Server` of `http://[]/a` on port 80, `http://[a]/a` with `Host: a:0`, and a NUL more than 4 KiB into a line. What still differs: a path that climbs above the root and `CONNECT`'s authority still wait for the header's end ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)).

### A control byte over HTTP/2 (w8-routine/566)

**Captured:** 2026-12-29 22:13–22:19 UTC on `httpbin.onrender.com`, and in part, alike, 22:27–22:28 UTC on `wc3v.onrender.com` (a static site) and `go-httpbin.onrender.com`, frames written by hand over TLS, each request followed on its connection by a `GET` on the next stream, which was served every time.

| Request | Render's answer |
| --- | --- |
| a byte from `0x01` to `0x1f` but a tab, an LF and a CR, or a `0x7f`, in a field's value: first, last, alone or among others, in a `CONTINUATION` too | `400` with `date`, `content-length: 0` and a real `cf-ray`, in that order, and no `server`. The same for one in a `Cookie`, an `Authorization`, a `Connection`, a `Trailer` or a `CDN-Loop` |
| a NUL, an LF or a CR in a value, whatever else the request holds | `RST_STREAM` `PROTOCOL_ERROR`, with 20 KiB more of the header after it too |
| a tab, `0x80` or `0xff` in a value | served |
| the control byte beside `get`, `/a%00b`, `/../a`, `/%zz`, `OPTIONS *` or a repeated `If-None-Match`; beside `TRACE` | the front's `400` page; its `405` page |
| the control byte beside `PURGE`, `FOO`, a `CDN-Loop` past 16, 300 fields or `/%e` | the empty `400` |
| a control byte in the `:path`, a tab too, or a space in its query | the empty `400`, after the front's refusals and `TRACE`'s `405` and ahead of `PURGE` |
| one in the `:method`, the `:scheme`, the `:authority`, a `Host` or a `Content-Length` | the front's `400` page, to a `TRACE` too |
| one in a `Transfer-Encoding` | the front's `501` page, after its `400` page and `TRACE`'s `405` and ahead of the empty `400` |
| one in `Expect`, `TE`, `Keep-Alive` or `Upgrade` | served, as the edge drops the field. Over HTTP/1.1 (22:17 UTC) one in the first three is served too, and one in `Upgrade`, `Proxy-Connection` or `Trailer` gets the empty `400` |

**The body.** With `content-length: 3` or none, each answer comes at once and the body, sent with the header, 0.8 s later or 1 MiB long, draws no frame ([§ After an answer that comes at once, over HTTP/2](#after-an-answer-that-comes-at-once-over-http2-w8-routine561)). After the reset too: the body, a `RST_STREAM` and a `WINDOW_UPDATE` of the client's draw no frame, a request in flight on the connection is answered and the next one served. A new request on that stream, or on a lower one, ends the connection with `GOAWAY` `PROTOCOL_ERROR`.

**bex answered** on production (`bex.51`, `sbx-00000000000000000000--8080.onbex.co`, 22:15–22:45 UTC) every control byte but a tab with `RST_STREAM` `PROTOCOL_ERROR`, and the body, the `RST_STREAM` or the `WINDOW_UPDATE` that followed, or a `CONTINUATION` after the field, with `GOAWAY` `PROTOCOL_ERROR` and the connection's end. A tab in the `:path` got the front's `400` page, and a space in its query reached the app. Over HTTP/1.1 one in `Expect`, `TE` or `Keep-Alive` got the empty `400`. **bex answers** these rows as Render's hosts do since the build's `bex.52` index, whose patch `0038` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) reads such a value as the front does and notes the id of a stream it resets. `TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik` and `TestHTTP2HeaderOrderOnTheDeployedTraefik` pin eight of them, and `bex.51` fails both. **Walked on production** on 2026-12-29 beside `httpbin.onrender.com`: of 221 requests 57 read as Render's on `bex.51` (22:15–22:45 UTC) and 221 on `bex.52` (23:04–23:08 UTC, pinned in `700ebb8d3b`), and a request in flight beside a bad one was answered after it. What else the front reads in an HTTP/2 request, a `Connection` field, a field name HTTP does not allow or a missing `:path`, is [below](#an-http1-requests-fields-over-http2-w8-routine569).

### An HTTP/1 request's fields over HTTP/2 (w8-routine/569)

**Captured:** 2026-12-30 00:34–00:42 UTC on `go-httpbin.onrender.com`, whose `/anything` echoes what its app received, frames written by hand over TLS, 297 requests, each on a connection of its own and followed there by a `FOO` on the next stream, which was served unless a row says otherwise. "The `400` page" is the front's 155 bytes with `cf-ray: -`, and "the `400` page with a ray" the same page and field order with a real one.

| Request | Render's answer |
| --- | --- |
| `connection` with any value, once or twice, `keep-alive`, `proxy-connection`, `upgrade` (`websocket` beside `connection: Upgrade` too), `te` with any value, `trailers` too | served, and the app receives none of them. A field that `connection` names (`x-foo`, `cookie`) reaches the app |
| a first `transfer-encoding` of `chunked` or `identity`, in any case, whatever a second one says | served, without the field: the app receives the bytes of the `DATA` frames, chunk sizes in them included, with their `Content-Length` |
| any other first one: `gzip`, `gzip, chunked`, `chunked, chunked`, an empty one | the `501` page at once, after the `400` page and `TRACE`'s `405` and ahead of the next row and of an empty `400` |
| `chunked` or `identity` beside a `content-length`, in either order, `0` too | the `400` page with a ray, at once, after `TRACE`'s `405` and ahead of `PURGE`, error `1000`, a control byte and `/%e` |
| a name that holds a space, an `@`, a parenthesis, a slash, a quote, a control byte or a byte past `0x7f`, one that is `host`, `content-length`, `transfer-encoding` or `connection` but for it too, whatever the value | served, without the field |
| 300 `connection` fields, or 300 of such names | served: neither counts against the 256 |
| an upper-case letter, a NUL, a CR, an LF or a colon in a name, a pseudo-header's too | `RST_STREAM` `PROTOCOL_ERROR` |
| no `:method`, `:path` or `:scheme`, or an empty one; a pseudo-header it does not know, `:status`, `:protocol` and a `:` alone among them; two of one but `:authority`; `CONNECT` with a host alone, or with `:protocol` | the `400` page, ahead of `TRACE`'s `405` |
| a `:scheme` that is none (`1x`, `h ttp`) | the `400` page. `foo`, `http`, `HTTPS` and `a+b-c.d1` are served |
| a pseudo-header after other fields | served |
| no `:authority` and no `host`; an empty one, or one that is no host (`a b`, `u@a`, `a/b`), a second one and a `host` beside a good `:authority` among them | the `400` page |
| two `:authority`, or two `host` and no `:authority` | served for the first. A `host` beside an `:authority` decides nothing, and the app receives the `:authority` |
| a `content-length` that is none (`abc`, `-1`, `+3`, `3, 3`, `3 `, `3.0`, past 2^63, an empty one), or one above 0 on a request with no body | the `400` page |
| a body longer or shorter than its `content-length` | the `400` page with a ray, as the `DATA` that is too long or the `END_STREAM` that comes too soon arrives, ahead of `FOO`'s `405`, error `1000`, a control byte, 300 fields and `/%e`, and of `PURGE`'s `400` when the body came with the request |
| `DATA`, a `RST_STREAM` or a `WINDOW_UPDATE` on a stream no request opened | no frame. A request in flight is answered, and a later one may open that stream |

A request with two faults gets the answer of the one its fields show first, a pseudo-header's or a host's `400` page or a name's reset; a missing pseudo-header, a `content-length` that is none and a transfer coding show only at the header's end.

**bex answered** on production (`bex.53`, `sbx-00000000000000000000--8080.onbex.co`, 00:39–00:42 UTC) 48 of the 297 alike. The first row read Go's `400`, `text/plain`, `request header "Connection" is not valid in HTTP/2`, or for `te` `request header "TE" may only be "trailers" in HTTP/2`; a host that is none the unknown host's `404`; and `CONNECT` Traefik's empty `501`. A body shorter than its length read a `499`, or the answer to its method. A frame on a stream no request opened ended the connection with `GOAWAY` `PROTOCOL_ERROR`, and every other row had its stream reset. **bex answers** these rows as Render's hosts do since the build's `bex.54` index, whose patch `0040` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) reads a request's fields as the front does. `TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik` pins eleven of them and what the app receives, and `bex.53` fails it. These differences stay:

- Two `:authority`, and a name that is `host`, `content-length`, `transfer-encoding` or `connection` but for a byte it may not hold, get the `400` page, as over HTTP/1 ([§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516), ADR018 edge-headers (20)): a field that says where a request goes is never left out unread.
- Trailers end the connection on Render's edge ([above](#after-an-answer-that-comes-at-once-over-http2-w8-routine561)), and bex passes them on, so an app that reads them can.
- `CONNECT` with a path, which reads `error code: 1045` on Render, gets Traefik's empty `501`, as over HTTP/1.1, and the `400` page beside a transfer coding ([w8-routine/498](../../.pm/w8-routine/blocked/498.md)).
- A request with two faults, an empty field name, a host that nginx refuses and Go takes (`a,b`), one with a port, and a body that has its whole length and no end read other answers until `bex.57` ([below](#the-first-fault-and-a-body-of-its-length-over-http2-w8-routine573)).

**Walked on production** on 2026-12-30 01:51–01:53 UTC ([w8-routine/569](../../.pm/w8-routine/done/569.md)), once Argo rolled the tenant Traefik onto `bex.54` (pinned in `5fa69e707b`, 10 of 10 fresh connections serving a request with a `connection: close` from 01:51:22 UTC): the 297 requests to a disposable Free web service in `bex-canary` of the `mccutchen/go-httpbin:2.26.0` image and to `go-httpbin.onrender.com` in the same minutes read 260 alike by status, field names in order, page, reset and the next stream, where 48 did before the roll. The app received the same request in 88 of the 89 that reached both, the one apart a `http2-settings` field, which bex left out until `bex.56` ([below](#what-a-requests-connection-does-w8-routine572)). Of the 37 that differ 9 are the first row above, 1 the trailers, 4 `CONNECT` and 21 those of w8-routine/573; one is a body too short beside a control byte, whose empty `400` comes at once on both unless the body came first, and one a host that neither edge serves.

### The first fault, and a body of its length, over HTTP/2 (w8-routine/573)

**Captured:** 2026-12-30 04:28–04:30 UTC on `go-httpbin.onrender.com`, frames written by hand over TLS, 230 requests with one fault or two in either order and 41 with a body, each followed on its connection by a `FOO` on the next stream, which was served unless a row says otherwise.

| Request | Render's answer |
| --- | --- |
| a fault the front answers as it reads the field, and after it any that resets the stream (an upper-case letter, a NUL, a CR, an LF or a colon in a name; a NUL, a CR or an LF in a value) or an empty name: a method, a path, a scheme or a host that is none, a pseudo-header it does not know or a second one but `:authority`, a second `If-None-Match` or `Content-Length` | the `400` page, and nothing for the rest |
| one of those that reset the stream, and after it anything | `RST_STREAM` `PROTOCOL_ERROR` alone |
| what shows only at the block's end or carries a ray, whatever its place, beside one that resets the stream: a missing pseudo-header, a `content-length` that is none, a transfer coding, `TRACE`, `PURGE`, a `CDN-Loop` past 16, a control byte, `/%e`, a port that is none | `RST_STREAM` `PROTOCOL_ERROR` |
| an empty field name, first, last or in a trailer, unless a row above came first | `GOAWAY` `PROTOCOL_ERROR`, and the connection ends, a request in flight with it |
| a pseudo-header with no value, and after it a fault that resets the stream, or an empty name | the `400` page, then `GOAWAY` `PROTOCOL_ERROR` |
| the whole `content-length` in `DATA` with no `END_STREAM`, `0` with no `DATA` too, whether or not the request names a `Trailer` | served at once, and after the answer an empty `END_STREAM`, 60,000 bytes more, a `RST_STREAM` or a `WINDOW_UPDATE` draws no frame. 40 such streams left open count against no limit |
| the same, and a byte more before the answer, with the first, 1 s later while the app works, or on `FOO` | the `400` page with a ray, at once |
| the same, and a byte more once the app's answer has begun and not ended | `RST_STREAM` `INTERNAL_ERROR` |

**bex answered** on `bex.56` a fault that resets the stream wherever it stood, an empty name with that reset, and a request with a length once its stream had ended, so a byte more got the page however late it came. **bex answers** these rows as Render's hosts do since the build's `bex.57` index, whose patch `0043` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) asks what came before such a fault, and ends a body at its length. `TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik` pins them, and `bex.56` fails it. One difference stays: a request that names a `Trailer` waits for its stream's end, since bex passes trailers on, and trailers that come once a request has been answered draw no frame, where Render's edge ends the connection for any.

### What a request's `Connection` does (w8-routine/572)

**Captured:** 2026-12-30 03:31–03:36 UTC on `go-httpbin.onrender.com`, whose `/anything` echoes what its app received, over HTTP/1.1 (and HTTP/1.0 where a row says so) on TLS, each request on a connection of its own with a second one behind it.

| Request | Render's answer |
| --- | --- |
| `Connection` naming a field, alone, beside `close`, `keep-alive` or `Upgrade`, or on a line of its own: `x-foo`, `cookie`, `authorization`, `content-type`, `if-none-match`, `user-agent`, `host`, `content-length`, `transfer-encoding`, `cf-connecting-ip`, `x-forwarded-for`, `cf-ray` | served, and the app receives each of them. It never receives the `Connection` |
| `TE` or `Keep-Alive`, whatever it holds and whether `Connection` names it | served, without the field |
| `Connection` holding `close` anywhere in a line, in any case: `close, x-foo`, `close x-foo`, `keep-alive, close`, `x-close`, `closed` | the connection closes after the answer |
| otherwise `keep-alive` anywhere in a line, `x-keep-alive` too | the connection is kept, an HTTP/1.0 one too when the answer has a length |
| two lines: `keep-alive` then `close`; `close` then `keep-alive`; either and then `x-foo` | the last that holds either decides: closed; kept; as the first says |
| an `Upgrade` that names a protocol (`foo`, `foo, bar`, `TLS/1.0`), with `Connection: Upgrade`, `close`, `x-upgrade` or none, to a `POST` with a body too | served, and the app receives it with `Connection: Upgrade`. Of two lines it receives the first |
| an `Upgrade` that lists `websocket`, in any case | the same, with `Upgrade: websocket`. A WebSocket opens with `Connection: close`, `keep-alive`, `x-foo` or none, and over HTTP/1.0 |
| an empty first `Upgrade`, or one that holds `h2c` anywhere, in any case (`foo, h2c`, `xh2c`) | served, without the field, and without `HTTP2-Settings` for the second |
| `HTTP2-Settings` with no such `Upgrade`, named in `Connection` or not | served, and the app receives it |
| 300 lines of `Connection`, `TE`, `Keep-Alive` or `Upgrade`; of `HTTP2-Settings` or `Proxy-Connection` | served: no line of the first three counts against the 256, and of `Upgrade` one does; Cloudflare's empty `400` |

`Proxy-Connection`, `Proxy-Authorization` and `Trailer` reach no app on either edge.

**bex answered** on `bex.55` a field that `Connection` names by leaving it out, all but those its edge sets, and every `HTTP2-Settings`; it passed `TE: trailers` on, read `close` and `keep-alive` as whole words and `close` on any line ahead of the other, and passed an `Upgrade` on only with a `Connection: Upgrade`, so a WebSocket behind a proxy that passes `Upgrade` on and not `Connection` read the app's `400`. **bex answers** these rows as Render's hosts do since the build's `bex.56` index, whose patches `0042` and `traefik-patches/0025` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) keep of a request's `Connection` only what it asks of the connection. `TestUnreadRequestsOnTheDeployedTraefik` pins them, and `bex.55` fails it. **Walked on production** on 2026-12-30 ([w8-routine/572](../../.pm/w8-routine/done/572.md), pinned in `ab79ab0e25`) on a disposable web service of the same image beside `go-httpbin.onrender.com`: of 153 requests 83 read as Render's at 03:56 UTC on `bex.55` and 148 at 04:19 UTC on `bex.56`. These differences stay:

- A `Connection` whose value holds a control byte closes the connection after the empty `400`, which Render keeps: a field that says where a request ends is never read in part ([§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516), ADR018 edge-headers (20)).
- ~~A WebSocket's `101`, or the answer of an app that refuses it, reads otherwise~~ closed by [w8-routine/576](../../.pm/w8-routine/done/576.md) ([below](#the-answer-to-a-websockets-handshake-w8-routine576)).

A WebSocket's handshake reaches the app with `X-Forwarded-Proto: https`, as on Render, since [w8-routine/575](../../.pm/w8-routine/done/575.md) (`079d684edb`, walked on production on 2026-12-30); the edge wrote `wss` before, as Traefik does. Render's edge sends `https` whatever the handshake's `Connection`, over HTTP/1.0, and in place of a caller's own `http`, `ws` or `wss` (07:02 UTC on 2026-12-30, `go-httpbin.onrender.com`).

### The answer to a WebSocket's handshake (w8-routine/576)

**Captured:** 2026-12-30 07:39–07:46 UTC, and the last two rows at 08:56–08:59, on `go-httpbin.onrender.com` (the `mccutchen/go-httpbin` image, whose `/websocket/echo` opens a WebSocket and whose other paths refuse one), `vue.onrender.com` and a host no service owns, HTTP/1.1 and HTTP/1.0 requests by hand over TLS; 39 answers with chosen fields 3 or 4 times each, to `Upgrade: websocket`, to `Upgrade: foo` and to none.

Render's proxy does not pass a WebSocket's handshake on: it opens a WebSocket of its own with the app, and one with the client once the app has taken it. Cloudflare asks that proxy over HTTP/1.1 for a request with any `Upgrade`, and over HTTP/2 otherwise.

| Request | Render |
| --- | --- |
| a WebSocket the app opens, over HTTP/1.0 too | `101` with `Date`, `Connection: upgrade`, `Upgrade: websocket`, `Sec-WebSocket-Accept`, the app's fields, `cf-cache-status: DYNAMIC`, `Server: cloudflare`, `CF-RAY`, and no `rndr-id`. The app's fields moved between two answers |
| what the app reads of it, whatever the client's method, body, version and key | a `GET` with no body and no `Content-Length`, `Sec-WebSocket-Version: 13` and a `Sec-WebSocket-Key` of the edge's own |
| a client with no key, one that is not 16 bytes in base64, or no version 13, to an app that opens the WebSocket | `400`, `Bad Request`, with `Sec-Websocket-Version: 13`, on a kept connection; `405`, `Method Not Allowed`, for a method other than `GET` |
| a WebSocket the app refuses | the app's answer, whatever the client's handshake, with no `Rndr-Id` or `X-Render-Origin-Server`. The app's `Server` reads `cloudflare` in its place; one of the edge's own follows `cf-cache-status` where the app sent none. The connection is kept |
| the same with a body over 1,024 bytes | its first 1,024 bytes: under the app's `Content-Length: 3000`, and then the connection closed, or, of a body with no length, as if it were whole |
| any `Upgrade`, `foo` too | the origin's fields as `Etag`, `Rndr-Id`, `X-Api-Key`, not in lower case, a static site's and the unknown host's too |
| the same, where the edge puts its own fields | `cf-cache-status` after the app's, but in the place of the `Accept-Ranges` it took out with an `ETag` that is no quoted tag; the `vary` it adds in the place of the `Content-Encoding` it took out, or after `cf-cache-status` |
| any `Upgrade` over HTTP/1.0 with `Connection: keep-alive`, and an answer with a length | the connection kept |
| 256 header fields, `Connection` beside them | served: `Connection` counts nowhere, however often it comes. An `Upgrade` counts once, however often it comes, and one that holds `h2c`, which the edge leaves out, not at all; a static site's 255 are counted so too |
| a cut-short escape (`/100%`) over HTTPS with an `Upgrade` | the `400` with which Render's proxy refuses it, `400 Bad Request` as text, with `cf-cache-status`, `Server` and `CF-RAY`, on a kept connection, where one with none gets the `520` |

**bex answered** on `bex.58` with the app's own `101`, its fields sorted by name with a `Rndr-Id` and no `cf-cache-status` or `Server`, and passed the client's handshake on as it came, its method, body and key. A refusal read as any other answer, an HTTP/1.0 connection closed after one, and `Connection` counted for one field. **bex answers** as Render's hosts do since the build's `bex.60` index, whose patch `0045` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) opens a WebSocket of the edge's own with a web service, whose route the edge plugin marks. `TestWebSocketAnswerOnTheDeployedTraefik` pins it, and `bex.58` fails it. **Walked on production** on 2026-12-30 ([w8-routine/576](../../.pm/w8-routine/done/576.md), pinned in `3c69df98e7`) on a disposable web service of the same image beside `go-httpbin.onrender.com`: of 108 requests 5 read as Render's at 08:00 UTC on `bex.58` and 106 at 09:32 UTC on `bex.60`, the length of a refusal's body apart. These differences stay:

- bex passes the body of a refusal on whole. Cut at 1,024 bytes, a page or a JSON error reaches the client broken, and nothing says so. It waits for the user's sign-off (ADR018 edge-headers (23), [w8-routine/579](../../.pm/w8-routine/blocked/579.md)).
- ~~What else the app reads of a handshake, `Sec-WebSocket-Extensions` first, which Render's proxy leaves out, and a static site's stored copy, which Render's edge does not answer a request with an `Upgrade` from~~ closed by [w8-routine/580](../../.pm/w8-routine/done/580.md) ([below](#what-an-app-reads-of-a-websockets-handshake-w8-routine580)).
- An app that answers the edge's key with a wrong `Sec-WebSocket-Accept` has it passed on, so the client refuses it, as before; no public Render app does so. A `101` to another protocol than `websocket`, and one of a host that is no web service, read as before.
- A `HEAD` with an `Upgrade` to a client that takes gzip reads `Content-Encoding: gzip` on Render at times, and none on bex.

### What an app reads of a WebSocket's handshake (w8-routine/580)

**Captured:** 2026-12-30 13:19–13:40 UTC on `go-httpbin.onrender.com`, whose `/dump/request` answers with the request its app received, and on the static sites `vue.onrender.com`, `wc3v.onrender.com` and `sveltekit-static.onrender.com`, by hand over HTTP/1.1 on TLS and port 80, and over HTTP/2 where a row says so.

| Request | What Render's app reads |
| --- | --- |
| a WebSocket's handshake (`Upgrade` lists `websocket`, in any case) with `Sec-WebSocket-Extensions`, one line or two | no such field, so no app compresses a WebSocket (`permessage-deflate`). `Sec-WebSocket-Protocol`, `Origin`, `Sec-WebSocket-Accept` and any other field as sent |
| the same with no `User-Agent`, or an empty one | `User-Agent: Go-http-client/1.1` |
| the same with an `X-Request-Start`, two or none, with a body too | the caller's own, each line, or none |
| `Upgrade: foo`, or no `Upgrade`, with the same fields | the extensions as sent, no `User-Agent`, and the edge's own `X-Request-Start` |
| several `Cookie` lines, with an `Upgrade` or none, over HTTP/2 too | one, joined with `; `: `a=b` and `c=d` read `a=b; c=d`, an empty line `a=1; ; b=2`, 520 lines one field. Every other repeated field comes line by line |

| Request | Render's answer |
| --- | --- |
| more than 256 header fields, 520 and 2,500 too, over HTTP/2 as well | the empty `400` of 257, on a kept connection, once a declared body has come. The answers that come ahead of it there still do: the front's `400`, `405` and `501` pages, a control byte's empty `400`, `PURGE`'s `400` and error `1000` |
| 520 lines of `Connection`, `TE`, `Keep-Alive` or `Upgrade`, of a name that is none (`b@d`), an empty one, or folded; of `Cookie` | served: none of the first counts, of an `Upgrade` and a `Cookie` one line does. Lines with no colon and names with a `_` count |
| over HTTP/2, 520 of `connection`, `te`, `keep-alive`, `upgrade` or `transfer-encoding: chunked`; of `proxy-connection`; one `trailer` with 520 names | served; the empty `400`; `431` |
| `Upgrade: websocket` or `foo` to a static site's file, `GET` or `HEAD`, where the same with none reads `HIT` | `cf-cache-status: MISS` in a `MISS` answer's order, with no `Age`; a request with none reads `HIT` again after it, and `MISS` where nothing was stored before ([w8-routine/581](../../.pm/w8-routine/done/581.md)). `h2c` reads `HIT` |
| the same to a path the site has no file for | `BYPASS`, and the path's next `HEAD` reads as if it had not been asked for |
| the same on port 80 | the redirect with no `Vary`, a `PUT`'s `307` too, and with its `Content-Length` to every `HEAD`; the empty `400` of too many fields has no `Vary` either |

So Cloudflare's cache does not see a request with an `Upgrade`. What a client reads when the app names an extension nobody offered it is **not known**: no public Render app does so. bex passes such an answer on, so a client that offered the extension can read the frames.

**bex answered** on `bex.63` with the client's `Sec-WebSocket-Extensions` passed on, so an app that offers `permessage-deflate` compressed on bex alone, no `User-Agent`, the edge's `X-Request-Start`, each `Cookie` line, which each counted, `HIT` and the redirect's `Vary`, and more than 500 header lines, `Connection`'s among them, read Go's `431` on a closed connection. **bex answers** these rows as Render's hosts do since the build's `bex.64` index, whose patch `0048` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) makes the handshake with no extension, the edge plugin of the same day, which stamps no WebSocket and varies no redirect of an `Upgrade`, and the static server of the same day. `TestWebSocketAnswerOnTheDeployedTraefik` and `TestStaticSiteHeaderOrderOnTheDeployedTraefik` pin them, and `bex.63` with the plugin before it fails the first. **Walked on production** on 2026-12-30 ([w8-routine/580](../../.pm/w8-routine/done/580.md), pinned in `ab9c3bf8b0`) on a disposable web service of the same image and a disposable static site beside `go-httpbin.onrender.com` and `vue.onrender.com`: of 153 requests 50 read as Render's at 14:13 UTC on `bex.63`, 146 at 14:29 on `bex.64` and 149 at 15:26 with the static server's half. These differences stay:

- With no extension a WebSocket's bytes go out as the app writes them, so an app that compressed on bex until 2026-12-30 sends, and is billed for, more bytes, as on Render, and saves its compressor's memory and CPU.
- A handshake on Render also carries `Render-Cf-Start-Time-Sec`, `Render-Cf-Start-Time-Msec`, `X-Render-As-Num`, `X-Render-Threat-Score` and `X-Render-Verified-Bot`, which no other request's app reads and Render documents nowhere. bex sends none, as it sends no `render-proxy-ttl`.
- ~~A `304` to an `Upgrade`, or of any file Render's cache has not stored, lists its `X-Content-Type-Options` after its `Vary` on Render and ahead of it on bex~~ closed by [w8-routine/583](../../.pm/w8-routine/done/583.md) ([below](#a-static-sites-304-and-a-header-rules-fields-w8-routine583)).
- 257 to 500 fields of `proxy-connection` over HTTP/2, a field no client may send there, are served on bex.

### A request's host (w8-routine/573)

**Captured:** 2026-12-30 04:27–04:32 UTC on `go-httpbin.onrender.com`, whose `/anything` echoes the `Host` its app received, 78 hosts and each byte between two letters, over HTTP/1.1 on TLS, on port 80 and as plain HTTP to port 443, as an `:authority` over HTTP/2 and in an absolute-form target. "The `400` page" is the front's 155 bytes with `CF-RAY: -`.

| Host | Render's answer |
| --- | --- |
| a byte other than a letter, a digit and `.-_:[]` (`a,b`, `a+b`, `a%b`, `a~b`, `0x80`), two dots in a row, or nothing ahead of the port (`:443`, `::1`, `.`) | the `400` page, to a `TRACE` too, on every port, and for the host of an absolute-form target, where a user name (`u@<host>`) gets it too |
| a port that is no number (`:abc`, `:-1`, `:443:443`, `:4_3`), or a bracket that holds no IPv6 address (`[::1`, `[1.2.3.4]`, `a[b`, `[::1]x`) | that page with a real `CF-RAY`, after `TRACE`'s `405`, the `501` page and the plain-HTTP page, and ahead of `PURGE`, `FOO`, error `1000`, a control byte's empty `400`, 300 fields and `/%e`. A body the request declares, a chunked one too, is waited for up to 5 s; no `100 Continue` |
| an empty port, `0`, or one past 65535 | `403` with `Date`, `Content-Length: 57`, `Connection`, `Cache-Control`, `Referrer-Policy`, `Expires` and `CF-RAY`, no `Server`, and the 57 bytes `Cloudflare encountered an error processing this request: `. It comes after the row above and a control byte's empty `400` and ahead of the rest, on a kept connection, at once, after a `100 Continue` to a client that asks for one |
| any other port over HTTPS (`:80`, `:0080`, `:8080`) | served, and the app receives the host in lower case with that port. `:443`, `:00443` too, is left out |
| any other port on port 80 | the redirect, its `Location` with the port, `:443` and `:00443` too. `:80` and `:0080` are left out |
| one of these on a www/apex pair's redirecting half, over HTTPS | the hop to the canonical host, with no port (`www.autocentriromanord.com`, 04:43 UTC) |
| an absolute-form target | the `Host` field decides over TLS, and the target's port nothing |

A static site (`wc3v.onrender.com`) reads the same. **bex answered** on `bex.56` a host its front refuses and one whose port is none by the name alone, the unknown host's `404` or the app's own; over HTTPS a port other than 443 with the redirect to the host with no port; `:443` with the app, which received it; and the redirect of port 80 with every port left out. **bex answers** these rows as Render's hosts do since the build's `bex.57` index, whose patch `0043` reads the host (`httpcommon.ReadEdgeHost`), and the edge plugin's redirect of the same day. `TestUnreadRequestsOnTheDeployedTraefik` and `TestHTTPSRedirectOnTheDeployedTraefik` pin them, and `bex.56` with the plugin before it fails both. The host of an absolute-form target, a host with a dot at its end and one the edge does not serve are [below](#a-host-the-edge-does-not-serve-w8-routine577).

**Walked on production** on 2026-12-30 ([w8-routine/573](../../.pm/w8-routine/done/573.md), pinned in `7270b5bea1`) on a disposable web service of the same image beside `go-httpbin.onrender.com`: of 945 requests, these and [the first fault's](#the-first-fault-and-a-body-of-its-length-over-http2-w8-routine573), 326 read as Render's at 04:56–04:59 UTC on `bex.56` and 855 at 05:42–05:47 UTC on `bex.57`. Of the other 90, 46 are the rows above, 6 trailers, and the rest [w8-routine/498](../../.pm/w8-routine/blocked/498.md)'s and [w8-routine/576](../../.pm/w8-routine/done/576.md)'s, a refusal ADR018 edge-headers (20) signs off, the load balancer's FIN (17) and two that turn on whether a body came with its request.

### A host the edge does not serve (w8-routine/577)

**Captured:** 2026-12-30 09:40–09:52 UTC, about 700 requests by hand: over TLS with the server names (SNI) `go-httpbin.onrender.com`, a static site (`wc3v.onrender.com`), a custom domain (`www.autocentriromanord.com`) and `x.onrender.run`, over HTTP/1.1 and HTTP/2, and on port 80. "The `403` page" is the front's 151 bytes with a real `CF-RAY`, in its front's order.

| Request over TLS | Render's answer |
| --- | --- |
| a host the certificate the connection was given does not name: `a.b`, `127.0.0.1`, `[::1]`, `a.b.onrender.com`, `example.com`, a custom domain on `go-httpbin.onrender.com`'s connection, `go-httpbin.onrender.com` on a custom domain's, `<apex>` on `www.<apex>`'s | the `403` page on a kept connection, at once, with no `100 Continue`; then the front waits for a declared body, a chunked one too, up to 5 s. It comes after the front's `400` page, `TRACE`'s `405`, the `501` page and the page of a host it cannot read, and ahead of all else: a port that is none, `PURGE`, `FOO`, a control byte, 300 fields, error `1000`, `/%e` |
| another host the certificate names: `wc3v.onrender.com` or `-x_.onrender.com` on `go-httpbin.onrender.com`'s connection | served |
| a server name no certificate of Render's names, or none | the handshake fails |
| a host with a dot at its end, with a port or without (`<host>.`, `<host>.:8080`) | the unknown host's `404`, `Not Found`, once the body has come: a web service's, a custom domain's, a pair's redirecting half's, `x.onrender.run.`. A static site's reads `cf-cache-status: BYPASS` and `vary: accept-encoding` to a `GET` or `HEAD`, `DYNAMIC` with that `vary` to a `PUT`, and `DYNAMIC` alone to any other. To an `Upgrade` (`websocket`, `foo`) it has no `vary`, and either kind's reads `X-Content-Type-Options` and `X-Render-Routing` so spelled (captured 2026-12-30 15:38 UTC, w8-routine/581) |

| Request on port 80 | Render's answer |
| --- | --- |
| a name no zone of Cloudflare's holds (`a.b`, `a.1`, `0x7f.1`, `1.2.3.4.com`) | `409`, `error code: 1001`, in the header of error `1000` |
| an address, digits and dots alone, a single label, or a dot ahead of a name (`127.0.0.1`, `[::1]`, `1.1`, `256.1.1.1`, `localhost`, `a.`, `.a.b`) | `403`, `error code: 1003`, in the same header |
| either, beside another fault | after the front's pages, the page of a host it cannot read, a control byte's empty `400`, the `403` of a port that is none and `PURGE`'s `400`, and ahead of `FOO`, 300 fields, 600 fields, error `1000` and `/%e`. An IP address (`127.0.0.1`, `127.0.0.1.`, `[::1]:81`, but not `127.1`, `256.1.1.1` or `010.0.0.1`) comes ahead of `PURGE`'s `400` too (18:22–18:24 UTC, w8-routine/584). At once: a client that asks for `100 Continue` reads one first, and the connection closes unless the whole body came with the request |
| a host with a dot at its end | the redirect to the same name |
| a name two labels or more under `onrender.com` | the redirect; under a service's own name (`x.go-httpbin.onrender.com`), whose DNS record leaves the wildcard's out, `530`, `error code: 1016`, which `onrender.com` itself reads too |

A name longer than 255 bytes, its port left out, gets the `403` of a port that is none, over TLS where the certificate names it.

**An absolute-form target** (`GET https://<a>/ HTTP/1.1` with a `Host`) names the host first: over TLS the certificate has to name it, or the `403` page answers, and on port 80 it reads the table above. Then one host is served:

| `Host` | Served, over TLS | Redirected to, on port 80 |
| --- | --- | --- |
| the target's, whatever port either names | the `Host`, with its port | the `Host`, with its port |
| another the certificate names | the `Host`, with its port | the target's host, with no port |
| any other, or one with a dot at its end | the target's host, with no port and no dot | the same |

The target's host is read so whether its path parses or not: `http://a.b/%e` reads `a.b`'s answer, ahead of a `Host` whose port is none, and `http://<host>/%e` the cut-short escape's (18:27–18:29 UTC, w8-routine/584). The front reads no other shape than a scheme, `://`, a host and a path or nothing. Its `400` page answers `http://<host>?x=1`, `http://<host>#a`, `http://<host>%e`, `http:///x`, `http:/x`, `http:x`, `http://u@<host>/` and `http://a_b/`, though a `Host` may hold a `_`.

**bex answered** over TLS with the app whatever the connection's server name was; with a dot at the end, the app, which read it so; and any host no route names with Traefik's `404 page not found`, with no `cf-ray`, on either port. An absolute-form target's host decided, with its port.

**bex answers** these rows as Render's hosts do since the build's `bex.62` index. Its patch `0046` has the server set the one host a request is for before Traefik reads it (`Server.edgeSettleHost`), so a router, the edge plugin, the app and the access log go by the same one, where RFC 9112 section 3.2.2 has a server ignore the `Host` of an absolute-form request. It reads the names of the certificate the connection was given, and for a resumed one, which is given none, those of the connection it resumes. Traefik patch `0027` answers a request no router takes, and the edge plugin's `noServer` a host with a dot at its end. `platform-host-names-http` redirects a name two labels under `onbex.co`. `TestUnknownHostOnTheDeployedTraefik` pins them, and `bex.60` with the plugin before it fails each kind. **Walked on production** on 2026-12-30 ([w8-routine/577](../../.pm/w8-routine/done/577.md), pinned in `843b8cc369`) on a disposable web service of the same image and a disposable static site beside `go-httpbin.onrender.com` and `wc3v.onrender.com`: of 480 requests 184 read as Render's at 10:35 UTC on `bex.60` and 445 at 11:35 UTC on `bex.62`, resumed connections alike. These differences stay:

- A server name no certificate of bex's names gets Traefik's default certificate where Render's edge ends the handshake. The certificate then says nothing of the host, so the routes decide: one no route names gets the `403` page, and an app keeps the custom domain whose certificate is not issued yet.
- Which names a zone holds is each platform's own: `onbex.co`'s DNS has a wildcard and no record for each service, so `x.<service>.onbex.co` reads the redirect, and the edge serves neither `onbex.co` nor `onbex.run` itself, which read `1001` and the `403` page. bex's own `dashboard.bex.co` and `api.bex.co`, which no tenant route covers, serve a dot at their end.

**A request the server answers itself.** On port 80 a cut-short escape (`/%e`) read its plain-text `400` on bex whatever the host was, and 501 or more header fields their empty `400`, since Go's server answers both and knows no route. It asks Traefik's routers since the build's `bex.66` index ([w8-routine/584](../../.pm/w8-routine/done/584.md), patches `0050` and `traefik-patches/0029`): a host reads the table above unless one of them takes a request for its `/`. The same patch reads the host of an absolute-form target whose path does not parse, puts an address ahead of `PURGE`'s `400`, and gives a served host's `400` no length, once the body has come. `TestUnknownHostOnTheDeployedTraefik`, `TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik` and `TestHeaderOrderOnTheDeployedTraefik` pin it, and `bex.65` fails them. **Walked on production** on 2026-12-30 (pinned in `e6fbba2d88`) on a disposable web service of the same image and its custom domain beside `go-httpbin.onrender.com`: of 385 requests 150 read as Render's at 19:36 UTC on `bex.65` and 365 at 19:42 UTC on `bex.66`. A target with a fragment is [above](#a-targets-fragment-and-its-bytes-past-ascii-w8-routine587).

An `Upgrade` to a host with a dot at its end read the names and the `vary` of any other request there, and `.onbex.co` on port 80 the redirect, since Traefik's rule for `*.onbex.co` takes it; the edge plugin answers both as Render's edge does since w8-routine/581: on production on 2026-12-30 at 15:59 UTC, nine rows that differed at 15:40 read as on `go-httpbin.onrender.com` and `wc3v.onrender.com`.

## A field the edge reads once (w8-routine/544)

**Captured:** 2026-12-28 04:30–04:48 UTC on `httpbin.onrender.com`, request lines written by hand over TLS (HTTP/1.1 by ALPN), as plain HTTP to port 80 and to port 443, and with `curl --http2`, one request to a connection.

| Request | Render's answer |
| --- | --- |
| two lines of `Authorization`, `Content-Length`, `Content-Range`, `Expect`, `If-Match`, `If-Modified-Since`, `If-None-Match`, `If-Range` or `If-Unmodified-Since`, whatever their values: the same or not, empty or not, names in any case, other fields between them, a line whose value holds a control byte or a line with no colon among them | the front's 155-byte `400` page of [§ A request the edge cannot read](#a-request-the-edge-cannot-read-w8-routine516) at once, `CF-RAY: -`, `Connection: close`, and the connection closed, a declared body unread; a `HEAD` gets the header alone. The same over TLS, on port 80 and as plain HTTP to port 443, over HTTP/1.0 with a `Host` and with none, and over HTTP/2 on its stream (`server`, `date`, `content-type`, `content-length`, `cf-ray: -`), a repeated `content-length` whose values agree and one whose values do not |
| the same beside `TRACE`, `PURGE`, `FOO`, a cut-short escape (`/%e`), a target that does not parse (`/%zz`), a `CDN-Loop` past 16, a caller's `CF-Connecting-IP`, a control byte in another value, `Transfer-Encoding: gzip`, `chunked` beside a `Content-Length` or two `Host` fields | the same `400` page, ahead of each of their answers |
| the same with `HTTP/9` | the `505` page: the request line's answer comes first |
| a line the front leaves out (`If-Modified-Since : a`, a folded one) and one more | served |
| two lines of any other field: `Range`, `User-Agent`, `Upgrade`, `Referer`, `Content-Type`, `TE`, `Keep-Alive`, `Accept`, `Accept-Encoding`, `Accept-Language`, `Accept-Charset`, `Cookie`, `Date`, `Via`, `Forwarded`, `X-Forwarded-For`, `X-Forwarded-Host`, `X-Forwarded-Proto`, `X-Real-IP`, `True-Client-IP`, `CF-Visitor`, `CDN-Loop`, `Proxy-Authorization`, `Proxy-Connection`, `Cache-Control`, `Pragma`, `Origin`, `Content-Encoding`, `Content-MD5`, `Content-Location`, `Content-Language`, `Content-Disposition`, `Max-Forwards`, `Sec-WebSocket-Key`, `Sec-WebSocket-Version`, `Priority`, `Prefer`, `Last-Event-ID`, `Digest`, `Early-Data`, `Depth`, `Destination`, `Overwrite`, `X-HTTP-Method-Override`, `X-Foo`; `Transfer-Encoding: chunked`, `Connection` and `Host` | served (two `CF-Connecting-IP` get error `1000`, as one does) |

The nine are the fields nginx reads once (`ngx_http_process_unique_header_line`), less `Transfer-Encoding`, whose two `chunked` lines Render's front reads as one.

**bex answered** with the `400` page only a repeated `Content-Length` and, since the build's `bex.24` index, a repeated `Expect`, over HTTP/1; every other repeat reached the app: on production (`bex.30`, 2026-12-28 04:31 UTC) each of the other seven to `sbx-00000000000000000000--8080.onbex.co` read the unknown sandbox's `404`. Over HTTP/2 it served a repeated `Expect` and a repeated `content-length` whose values agree, and reset the stream with `PROTOCOL_ERROR` for values that do not.

**bex answers** as Render's hosts do since the build's `bex.33` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/544](../../.pm/w8-routine/done/544.md)). Its patch `0027` has `readEdgeHeader` refuse a request as soon as it reads a second line of one of the nine, counting the lines the front counts, so the `400` page comes before any other answer is chosen, the edge plugin's included, and gives an HTTP/2 stream that repeats one the same page (`httpcommon.EdgeReadsOnce`). `TestEdgeRefusesARepeatedFieldItReadsOnce`, `TestEdgeServesARepeatOfAnyOtherField` and `TestServerRefusesARepeatedFieldItReadsOnce` pin the rows in Go's tree. `TestUnreadRequestsOnTheDeployedTraefik` pins them on bex's build, on port 80, over TLS, as plain HTTP to websecure and over HTTP/2, ahead of the edge plugin's `TRACE`, `PURGE`, `FOO`, error `1000` and `520`, and `bex.32` fails them. **Walked on production** on 2026-12-28 06:39–06:42 UTC ([w8-routine/544](../../.pm/w8-routine/done/544.md)), once Argo rolled the tenant Traefik onto `bex.33` (pinned in `1d6b1d4e6e`, 10 of 10 fresh connections answering from 06:39:34 UTC): 71 rows to `sbx-00000000000000000000--8080.onbex.co` and to `httpbin.onrender.com` in the same minutes, each of the nine twice, other fields twice, the refusal rows, `HTTP/9`, ports 80 and 443, the line-counting rows and HTTP/2, read the same front page, `505` page or request passed on, and the same end of the connection.

## A request's body over HTTPS (w8-routine/525)

**Captured:** 2026-12-26 07:59–08:12 UTC on `go-httpbin.onrender.com` (go-httpbin, Go's server, whose `/status/<code>` never reads a body and whose `/anything` and `/headers` echo the header its app received) and `httpbin.onrender.com`, request lines written by hand over TLS (HTTP/1.1 by ALPN) with the body sent on a schedule, and `curl --http2 --limit-rate 1M`.

| Request | Render's answer |
| --- | --- |
| `Expect: 100-continue`, in any case, with a declared or chunked body, or with none (`GET /get`, `Content-Length: 0`) | `HTTP/1.1 100 Continue` and an empty line at once (60–90 ms), whatever the app does |
| `Expect: foo`, `Expect: 100-continue, foo`; HTTP/1.0 with `Expect: 100-continue` | no `100`, and the request served once its body has arrived |
| an empty `Expect` (2026-12-27) | served, with no `100` |
| two `Expect` fields, whatever their values, a `TRACE` with two among them too, over TLS and to port 80 (2026-12-27) | Cloudflare's 155-byte `400` page at once, `CF-RAY: -`, `Connection: close`, and the connection closed |
| any body, with `Expect` or without, declared or chunked, over HTTP/1.1 and HTTP/2 | held until its last byte has arrived: `POST /status/200` with `Content-Length: 3` and the body sent 2 s after the header read the app's `200` at 2.2 s; 4 MiB sent over 4 s, 32 MiB over 8 s and 128 MiB over 11 s read it 0.5–0.6 s after the last byte, and 4 MiB over HTTP/2 only after the upload |
| what the app receives | the body with a `Content-Length`, a chunked one too (`3`, and `8388608` for 8 MiB sent chunked), no `Expect` field whatever its value, and an `X-Request-Start` of the moment the body had come (3.2 s after the header for a body sent at 3 s) |
| the app's own `417` (`POST /status/417` with `Expect: 100-continue`) | `100 Continue` at once, then the `417` once the body has arrived |
| a declared `Content-Length` up to 1 GiB, no body sent | `100 Continue`, and no refusal within 3 s |

Among the edge's own answers (`httpbin.onrender.com`, `Content-Length: 3` and `Expect: 100-continue`, the body sent at 1 s), `TRACE` reads its `405` at once with no `100`; `PURGE` and a control byte in a field value read `100 Continue` and their `400` at once, and the connection closes; `FOO`'s `405`, the `520` of a cut-short escape (`/%e`) and error `1000` read `100 Continue` at once and their answer once the body has arrived, on a kept connection. Read again on 2026-12-27 02:46–02:48 UTC ([w8-routine/534](../../.pm/w8-routine/done/534.md)): the front's `400` page to `get`, `/a%00b`, `/..%2fheaders`, `OPTIONS *` and `/%zz`, the `400` page of `chunked` beside a `Content-Length` and the `501` page of `Transfer-Encoding: gzip` come with no `100` either, as `TRACE`'s `405` does.

**bex answered** with Traefik's proxy, which passed `Expect` and a chunked body on to the app as they came. Go's server wrote `100 Continue` only once the proxy's transport read the body, after the app's own `100` or the transport's 1 s `ExpectContinueTimeout`, so an app that answers without reading answered before the body was sent, with no `100`: the unknown host's `404` came 0.4 s after the header on production (2026-12-26 08:05 UTC). `X-Request-Start` named the moment the header arrived.

**bex answers** as Render's hosts do since the edge plugin holds the body ([w8-routine/525](../../.pm/w8-routine/done/525.md), `holdBody` in `deploy/gitops/charts/traefik-plugins/clientipheaders`). The plugin's instance that leads every tenant host's route, a web service's, a static site's, a sandbox port's and the unknown host's, reads an HTTPS request's body before it passes the request on: Go's server writes `100 Continue` at once to a client that waits for it, the app reads the request once its body has arrived, with its `Content-Length` and no `Expect`, and `X-Request-Start` names that moment. `TestHTTPSRedirectOnTheDeployedTraefik` pins it on bex's build over HTTP/1.1 and HTTP/2 and fails on the plugin before it. **Walked on production** on 2026-12-26 08:48–08:52 UTC, once the tenant Traefik loaded the plugin (08:46 UTC): a disposable Free web service in `bex-canary` of the `mccutchen/go-httpbin:2.26.0` image read every row above as `go-httpbin.onrender.com` did in the same minutes, the app's headers and `X-Request-Start` (0.08 s after the body's end on both) included, and 10 of 10 fresh connections to it and to a sandbox-shaped host read `100 Continue` at once and the answer after the body. These differences stay:

- ~~A body past 8 MiB (`maxHeldBody`) passes on after its first 8 MiB as the rest arrives, chunked as the client sent it: a 16 MiB chunked body reached bex's app after 8 MiB, where Render's read it whole with `Content-Length: 16777216`~~ **Closed by [w37/m1148](../../.pm/w37/blocked/m1148/README.md) (`138b5afdcb`, 2026-12-26):** the rest of the body waits in a file on the edge pod's scratch volume, up to Render's 5,000 MiB ([slow-uploads.md](slow-uploads.md)). **Walked on production** on 2026-12-27 04:54–04:57 UTC ([w8-routine/535](../../.pm/w8-routine/done/535.md)), on a disposable Free web service in `bex-canary` of `mccutchen/go-httpbin:2.26.0`. Bodies of 16 MiB and 128 MiB sent chunked reached the app with `Content-Length: 16777216` and `134217728`, the second as on `go-httpbin.onrender.com` in the same minutes. `/status/200` answered 0.18–0.31 s after the last byte of 4 MiB over 4 s, 32 MiB over 8 s and 128 MiB over 11 s, and over HTTP/2 0.21 s after the last `DATA` frame of 128 MiB. A body past its workspace's share of the pod's room (64 MiB in memory and 512 MiB on disk) or past the pod's room still passes on as it arrives ([w37/062](../../.pm/w37/blocked/062.md)).
- ~~The edge's own answers that wait for a body read 8 MiB of it, then answer and end the connection. Port 80's `307` and `FOO`'s `405` came at 2.2 s on bex for 16 MiB sent over 4 s. On Render they came after the last byte: 0.31 s and 0.28 s after 16 MiB, and the `307` 0.99 s after 128 MiB~~ **Closed by [w8-routine/545](../../.pm/w8-routine/done/545.md) (`c57029f8b1`, `bex.34`, 2026-12-28):** the edge plugin's `discardBody` and the build's `edgeReadBody` (patch `0028`) read the body to its end, up to a byte past 5,000 MiB. **Walked on production** on 2026-12-28 08:00–08:04 UTC on `sbx-00000000000000000000--8080.onbex.co`, 16 MiB sent over 4 s: port 80's `307`, `FOO`'s `405`, error `1000`'s `403` and 257 header fields' `400`, on `/anything` and on `/%e`, and over TLS the `520` of a cut-short escape, came 0.15–0.32 s after the last byte, on a connection that then served the next request, as on `go-httpbin.onrender.com` in the same hour. The `307` came 0.19 s after the last byte of 128 MiB.
- ~~Over HTTP/2 Render's edge was not read with `Expect: 100-continue`, and bex's HTTP/2 answers are as Go's server gives them: a `100 Continue` on the first read of a body, none to a stream with no body~~ **Closed by [w8-routine/553](../../.pm/w8-routine/done/553.md) (2026-12-29):** Render's edge writes no `100` over HTTP/2, ahead of an app's answer or of its own ([§ A refusal while the request's body is on its way](#a-refusal-while-the-requests-body-is-on-its-way-w8-routine533)), and since the build's `bex.41` index neither does the edge on a tenant's host. Two `Expect` fields get the front's `400` page over HTTP/2 on both since `bex.33` ([§ A field the edge reads once](#a-field-the-edge-reads-once-w8-routine544)).

**`Expect`, as bex answered** on production (`bex.23`, 2026-12-26 08:05 UTC and 2026-12-27 03:26 UTC): Go's server answered an `Expect` other than `100-continue` with its own `417 Expectation Failed` and `Connection: close`, read `100-continue, foo` and two `Expect` fields as asking for a `100` and served them, and wrote `100 Continue` only on the first read of the body, so none to a request with no body and none ahead of the edge's own answers that read no body, `PURGE`'s `400` and a control byte's, which read `Connection: close`.

**`Expect`, as bex answers** since the build's `bex.24` index ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/534](../../.pm/w8-routine/done/534.md)): its patch `0020` writes `100 Continue` as soon as the server has read an HTTP/1.1 request whose one `Expect` reads `100-continue` whole, in any case, with a body or none, unless Cloudflare's front answers the request, and serves any other `Expect`; the edge plugin hands the app none, whatever its value (`holdBody`). A repeated `Expect` gets the front's `400` page. `TestExpectOnTheDeployedTraefik` pins the rows on bex's build, port 80 and HTTPS, and `bex.23` fails 11 of them. **Walked on production** on 2026-12-27 04:31–04:45 UTC, once the tenant Traefik ran `bex.24` (from 03:53:46 UTC, 10 of 10 fresh connections then reading a body-less request's `100` at once): 18 rows over TLS and to port 80 of a disposable Free web service in `bex-canary` of `mccutchen/go-httpbin:2.26.0` and of `sbx-00000000000000000000--8080.onbex.co`, and to `httpbin.onrender.com` at 04:32–04:33 UTC, read the same `100` or none, status, `Connection` value, timing and connection end or reuse, the app's echo showing no `Expect` on both: `100-continue` in either case, with a body, with none and with `Content-Length: 0`, `foo` and `100-continue, foo` with a body and without, two `Expect` fields, `TRACE`, `get`, `PURGE`, `FOO`, the `520`, and on port 80 the `307` and the body-less `301`. The control byte's `400` reads `Connection: close` on bex, a signed-off difference (ADR018 edge-headers (20)). A repeated `If-Modified-Since` also gets the front's `400` page on Render, and on bex since `bex.33` ([§ A field the edge reads once](#a-field-the-edge-reads-once-w8-routine544)).

## The order of an answer's header (w8-routine/526)

**Captured:** 2026-12-26 08:58–09:26 UTC, request lines written by hand over TLS (HTTP/1.1 by ALPN) and to port 80, each shape read at least twice and five times where Render's order moved, on `go-httpbin.onrender.com` (Go's server, whose `/response-headers` sets the fields it is asked for), `httpbin.onrender.com`, the static sites `vue`, `hugo`, `gatsby`, `jekyll`, `create-react-app` and `sveltekit-static` (`.onrender.com`) and a host no service owns. Header field names are case-insensitive; the order and spelling below are what Render's hosts write.

Every answer Cloudflare passes on starts with `Date`, `Content-Type`, `Content-Length` or `Transfer-Encoding`, and `Connection`, the ones it has, in that order. The origin's fields follow in the order Render's proxy, a Go server, sends them: by name in lower case (`a-alpha`, `access-control-allow-origin`, `cf-cache-status`, `content-language`, `rndr-id`, `Server`, `Set-Cookie`, `vary`, `x-render-origin-server`, `x-zeta`), each value of a repeated name on its own line in its order. Cloudflare's own come last, `CF-RAY` and then `alt-svc` ending every answer.

| Answer | Render's order after `Date`, `Content-Type`, the framing and `Connection` |
| --- | --- |
| an app's answer of a type Render's proxy compresses, with a body, to a client that does not take Brotli (`/get`, `/json`, `/html`, a `404`, a `401`, a stream, `POST`, `PUT`, `DELETE`, HTTP/1.0 too) | the app's fields, `cf-cache-status` and `Server` among them, then `CF-RAY`; Cloudflare decodes the proxy's Brotli, and for a client that takes gzip its own `Content-Encoding` comes after the app's fields |
| the same to a client that takes Brotli (`Accept-Encoding: br`, a browser's `gzip, deflate, br, zstd`) | the app's fields, its `Content-Encoding: br` among them, then `cf-cache-status`, `CF-RAY` |
| an app's answer with nothing to decode: `HEAD`, a `204`, a `304`, a `302`, an image, a byte stream, `OPTIONS` | the app's fields, `Server` among them, then `cf-cache-status`, `CF-RAY` |
| Render's own answer, with no `rndr-id` or no `server` of its proxy's: the unknown host's `404`, a static site's route redirect, bare `404` and `POST` | its fields, then `cf-cache-status`, `Server`, `CF-RAY` |
| port 80's `301` and `307`, a web service's, a static site's and the unknown host's | `Vary` (a static site's), `Location`, `cf-cache-status`, `Server`, `CF-RAY`; a static site's to a `HEAD` otherwise ([§ A redirect's `Vary`](#a-redirects-vary-w8-routine549)) |
| `FOO`'s empty `405` | `cf-cache-status`, `Server`, `CF-RAY` |
| error `1000` and the `520` of a cut-short escape | `Cache-Control`, `Expires`, `Referrer-Policy`, `X-Frame-Options`, `Server`, `CF-RAY` |
| `PURGE`'s `400` | `X-Frame-Options`, `Cache-Control`, `Expires`, `Referrer-Policy`, `Server`, `CF-RAY` |
| the empty `400` to too many header fields | `Server`, `Cache-Control`, a static site's `Vary`, `CF-RAY` |
| the empty `400` to a control byte in a value | `CF-RAY` |
| the front's pages (`TRACE`'s `405`, a NUL's `400`, plain HTTP to port 443) | `Server` first, then `Date`, `Content-Type`, `Content-Length`, `Connection`, `CF-RAY` |

Render's `cf-cache-status` read among the app's fields by its name in lower case in all but one shape seen: beside a `content-language` it came after it, where the lower-case order puts it before. 3 requests of about 40 read it after the app's fields for a shape that reads it among them otherwise. Its place is not its name's but that of a field Cloudflare took out, the `Content-Encoding` where the answer has no `ETag` or `Accept-Ranges` ([§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548)).

**An app's own `Vary: Accept-Encoding` moves nothing (captured 2026-12-29 19:10–19:18 UTC, [w8-routine/562](../../.pm/w8-routine/done/562.md)).** `go-httpbin.onrender.com`'s `/response-headers` of `image/png` (with an `ETag` and `Accept-Ranges` too, and with `Vary: Origin, Accept-Encoding`), `application/octet-stream`, `application/pdf`, `font/woff2` and `font/ttf`, which Render's proxy passes on as the app wrote them, with `Vary: Accept-Encoding`, `Content-Disposition` and `Expires` beside it, `curl` 8.5.0 over HTTP/1.1 and HTTP/2: `cf-cache-status` follows the app's fields in 420 of 420 reads, to a `GET` with no `Accept-Encoding`, `gzip` and a browser's, a `HEAD`, a `POST` and a `PUT`, ahead of the `Content-Encoding` where Cloudflare encodes `font/ttf` itself. JSON with a `Content-Range` at a `200` reads as with none, decoded: `cf-cache-status` in the `Content-Encoding`'s place in 8 of 12 reads of a `GET` over HTTP/1.1 and a `POST`, and after the app's fields in the rest.

**bex answered** in Go's order: the Handler's fields sorted by name, `Cf-Cache-Status` and `Cf-Ray` first, then `Date`, `Content-Length` and `Connection` after them, so every answer began with `Cf-Cache-Status` or `Cf-Ray` and ended with `Connection`. Only the front's pages and the host-less `403` that bex's Traefik build writes itself read in Cloudflare's order.

**bex answers** in Render's order since the tenant edge runs the build's `bex.16` index, whose patch `0016` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24), [w8-routine/526](../../.pm/w8-routine/done/526.md)) writes every HTTP/1.x answer as the table says: an answer that carries a `rndr-id` reads as an app's, its `cf-cache-status` among its fields when it has a body and a `Vary` of `Accept-Encoding` and the request does not name Brotli, and its gzip `Content-Encoding` then after them; every other answer ends with `cf-cache-status` and `Server`. The `bex-client-ip-headers` plugin lists the order of port 80's redirect, `PURGE`'s `400`, too many header fields and its front's pages. `CF-RAY` and `cf-cache-status` are spelled as Cloudflare spells them. `TestHeaderOrderOnTheDeployedTraefik` pins it on bex's build. That build read any answer whose `Vary` lists `Accept-Encoding` as one Cloudflare decodes, an image whose app sends that `Vary` itself too, and wrote its `cf-cache-status` among the app's fields over HTTP/1.1, and over HTTP/2 to a method other than `GET`. Since the build's `bex.50` index the compress middleware, which knows the answer's type, marks the ones Cloudflare decodes (`traefik-patches/0022`), and Go's server reads the mark (`patches/0036`, [w8-routine/562](../../.pm/w8-routine/done/562.md)). **Walked on production** on 2026-12-29: of 84 shapes of six such types from a disposable Free web service of the `mccutchen/go-httpbin:2.26.0` image in `bex-canary`, 39 read `go-httpbin.onrender.com`'s order in the same minute on `bex.49` (19:49 UTC) and 78 on `bex.50` (19:56 UTC); the other 6 are `font/ttf` to a client that takes gzip, which only Cloudflare encodes and bex left alone until `bex.53` ([§ Which types are encoded](#which-types-are-encoded-w8-routine568)). What still differs:

- ~~An app's field names: Render's proxy sends them in lower case (`rndr-id`, `etag`, `location`), and Cloudflare writes a few it knows in its own spelling (`Server`, `Set-Cookie`, `Content-Encoding`, `Cache-Control`, `Age`, `Accept-Ranges`); bex writes Go's (`Rndr-Id`, `Etag`)~~ closed by [w8-routine/538](../../.pm/w8-routine/done/538.md) ([§ An answer's field names](#an-answers-field-names-w8-routine538)); `vary` reads in lower case since `bex.17` ([w8-routine/528](../../.pm/w8-routine/done/528.md)).
- ~~A static site's answers, which Cloudflare's cache writes: `Cache-Control` leads a file's fields, and a stored copy (`HIT`) reads `Age` after it, `Accept-Ranges` and `cf-cache-status` after its fields; a static site's own answers with no `server` (a route redirect, a bare `404`, `POST`'s `200`) end with `cf-cache-status` and `Server`, where bex's carry a `rndr-id` and read as an app's~~ closed by [w8-routine/537](../../.pm/w8-routine/done/537.md) ([§ A static site's answers](#a-static-sites-answers-w8-routine537)).
- ~~HTTP/2, whose fields are in lower case: Render writes `date`, `content-type`, `content-length` first and `cf-cache-status`, `cf-ray`, `alt-svc` last, and bex Go's sorted order with `content-length` last~~ closed by [w8-routine/536](../../.pm/w8-routine/done/536.md) ([§ Over HTTP/2](#over-http2-w8-routine536)).
- ~~The framing an app's answer reads, `Transfer-Encoding: chunked` on Render where bex keeps the app's `Content-Length` or gzips a small body whole~~ closed by [w8-routine/531](../../.pm/w8-routine/done/531.md) ([§ An answer's framing](#an-answers-framing-w8-routine531)): an answer Cloudflare decodes leads with `Transfer-Encoding`, and a `HEAD`'s with no framing field.
- `alt-svc` ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211).

### A redirect's `Vary` (w8-routine/549)

**Captured:** 2026-12-29 02:35–02:46 UTC, all through `SJC`: port 80 of the static sites `vue`, `hugo`, `gatsby`, `jekyll`, `create-react-app`, `sveltekit-static`, `gridsome` and `wc3v` (`.onrender.com`), 64 reads of each method over HTTP/1.1 and of `GET` and `HEAD` over HTTP/1.0; and the hop on to the canonical host of 12 static sites' www/apex pairs and 5 web services', found through their public `render.yaml`s (their names are left out), over HTTPS on HTTP/1.1 and HTTP/2. Each order follows `Date`, `Content-Type`, `Content-Length` and `Connection`, the ones the answer has, and `Server`, `CF-RAY` and `alt-svc` end it.

| A static site's redirect | Render's order |
| --- | --- |
| `301` to a `GET` over HTTP/1.1 and HTTP/1.0, on both hops | `Vary`, `Location`, `cf-cache-status` |
| `301` to a `HEAD`, on both hops, with or without an `Accept-Encoding` or a query | `Location`, `cf-cache-status`, `Vary` |
| `301` over HTTP/2, a `GET`'s and a `HEAD`'s | `location`, `cf-cache-status`, `vary` |
| `307` to a `PUT` over HTTP/1.1 | moves between the two: `Vary` first in 87 of 96 reads of `vue` and `hugo`, in every read of `jekyll` and `sveltekit-static` and in none of `wc3v`; on `gatsby` first for `/` and last for a new path |
| `307` to a `PUT` over HTTP/2 | `location`, `cf-cache-status`, `vary` on 4 of 6 pairs, and `vary` ahead of `cf-cache-status` on 2 |

Port 80's hop spells the field `Location` and a pair's hop on, over HTTPS, `location`, a web service's too. A web service's redirect and a `POST`'s carry no `Vary` and read one order for every method and protocol.

A static site's `301` names a `Content-Length` to the first `HEAD` of a path ([§ A redirect's `Content-Length` to a `HEAD`](#a-redirects-content-length-to-a-head-w8-routine556)).

**bex answered** every redirect in the first row's order, `Location` spelled so on both hops. **bex answers** in Render's order since the edge plugin's `redirectOrder` lists it by method, protocol and scheme, a `PUT`'s over HTTP/1.1 with `Vary` first. `TestStaticSiteHeaderOrderOnTheDeployedTraefik` pins port 80's on bex's build and `TestHostRedirectOnTheDeployedTraefik` the hop on. **Walked on production** on 2026-12-29 at 03:23 UTC ([w8-routine/549](../../.pm/w8-routine/done/549.md)): port 80 of a disposable Free static site read Render's order on 10 of 10 shapes beside `vue.onrender.com`, where 5 of 10 did before `f53222b868` rolled. No app on production has a www/apex pair, so the hop on was not read there.

### A redirect's `Content-Length` to a `HEAD` (w8-routine/556)

**Captured:** 2026-12-29 11:33–13:01 UTC, a new connection per request, all through `SJC`: port 80 of the static sites `vue`, `hugo`, `gatsby` and `jekyll` (`.onrender.com`), and the hop on to the canonical host of 52 static sites' www/apex pairs, found through their public `render.yaml`s (their names are left out), over HTTPS on HTTP/1.1, and on HTTP/2 for 3 of them.

A static site's `301` names its body's `Content-Length` to the first `HEAD` of a path, the length a `GET` of the same URL reads (70 for `/p556-a-vue` on `vue`), and none to a `HEAD` after it. What leaves a path's next `HEAD` with none:

| Answered before, on the same host and path | The `HEAD` after it |
| --- | --- |
| a `GET` or a `HEAD`, over HTTP/1.1 or HTTP/1.0, with or without an `Accept-Encoding` or a query | none |
| the path spelled another way: `%78` for `x`, `%2f` for `%2F`, `//x` for `/x`, `/a/../x` for `/x`, the host in upper case | none |
| a `POST` or a `PUT` (their `307`), an `OPTIONS` | the length |
| `/a%2Fb` before `/a/b`, `/x/` before `/x`, `/X` before `/x` | the length |
| port 80's redirect before the hop on, over HTTPS, of the same host and path, or the hop on before port 80's (52 of 52 pairs each way) | the length |
| the site's own answer over HTTPS before port 80's | the length |

Render forgets a path nobody asks for, at no fixed age. Paths of `vue`, `hugo`, `gatsby` and `jekyll`, redirected at 11:33–11:54 UTC and then asked for with a `HEAD`, some of them more than once:

| Since the path was last asked for | Forgotten: the `HEAD` names the length |
| --------------------------------- | -------------------------------------- |
| up to 22 minutes                  | 2 of 154                               |
| 27 to 40 minutes                  | 8 of 60                                |
| 47 to 65 minutes                  | 11 of 30                               |
| 67 to 87 minutes                  | 30 of 40                               |

A request keeps a path longer: of the paths redirected 87 minutes before, 1 of 6 last asked for 22 minutes before was forgotten, and 5 of 6 never asked for since. `vue`'s root was forgotten within 24 minutes on the same day ([w8-routine/549](../../.pm/w8-routine/done/549.md)).

A web service's `301` names none.

**bex answered** every `HEAD` with none, as Go's `http.Redirect` writes none. **bex answers** as Render does since the edge plugin remembers the paths whose static-site `301` it has answered to a `GET` or a `HEAD` (`redirectMarks`), by scheme, host and path. `TestStaticSiteRedirectNamesItsLengthToAPathsFirstHead` pins the rows, and `TestStaticSiteHeaderOrderOnTheDeployedTraefik` (port 80), `TestHostRedirectOnTheDeployedTraefik` (the hop on, over HTTP/1.1 and HTTP/2) and `TestHTTPSRedirectOnTheDeployedTraefik` read the answer on bex's build. The edge's pods tell each other the paths they redirect, a hash in a UDP datagram to each address the headless Service `traefik-peers` lists (`markPeers`), as Render's two addresses share one memory: the load balancer hands a client's next connection to another pod, and with a memory of its own each of the three pods named a path's length once (12:27 UTC, `dab98f50b9`). A pod forgets a path 45 to 90 minutes after its last request, sooner when more than 16,384 others come in that time, and all of them when it restarts. `TestRedirectMarksReachTheOtherPods` pins the sharing and `TestRedirectMarksForgetTheOldest` the forgetting. **Walked on production** on 2026-12-29 at 13:10 UTC ([w8-routine/556](../../.pm/w8-routine/done/556.md)): port 80 of a disposable Free static site read as `vue.onrender.com`'s on 13 of 14 rows, all but the root, which others ask for too, and on 7 of 7 spellings of a path; 10 of 14 rows did before.

### Over HTTP/2 (w8-routine/536)

**Captured:** 2026-12-27 05:08–05:46 UTC, `curl` 8.5.0 `--http2 -D -`, each shape at least twice, on `go-httpbin.onrender.com` and a host no service owns: the rows of the table above, `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS`, a `304`, `/response-headers` with `Set-Cookie` and `Content-Language`, `/gzip` (which the app encodes) to no coding, `gzip`, `br` and a browser's, `zstd`, and a path Cloudflare cannot parse.

Render writes an HTTP/2 answer's fields in an HTTP/1.1 answer's order, every name in lower case and with no `connection` or `transfer-encoding`: `date`, `content-type`, `content-length` first, the origin's fields by name, `server` among them, then `cf-cache-status`, `cf-ray` and `alt-svc`. Cloudflare's own answers read their HTTP/1.1 orders less `connection`: the front's pages (`TRACE`'s `405`, the `400` page of a path it cannot parse) `server, date, content-type, content-length, cf-ray`, and `PURGE`'s `400`, error `1000`, the `520`, too many header fields, `FOO`'s `405` and the unknown host's `404` as the table above has them. Two places differ: a `Location`'s ([below](#a-location-over-http2-w8-routine599)), and, for a `GET`:

| Answer | Over HTTP/2 after the origin's fields | Over HTTP/1.1, and over HTTP/2 to `POST`, `PUT`, `PATCH`, `DELETE` |
| --- | --- | --- |
| a `GET`'s answer Cloudflare decodes, of a type Render's proxy compresses (`/json`, a stream, a `404`, `zstd`) | `cf-cache-status`, `cf-ray`; `cf-cache-status` among them where Cloudflare drops an `Accept-Ranges` or an `ETag` ([§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548)) | `cf-cache-status` among the origin's fields |
| the same gzipped again for a client that takes gzip | `cf-cache-status`, `content-encoding`, `cf-ray` | `cf-cache-status` among them, `content-encoding` last |
| an answer the app encoded, decoded for a client that names no coding | `vary`, `cf-cache-status`, `cf-ray` (read again on 2026-12-29, [w8-routine/563](../../.pm/w8-routine/done/563.md); `cf-cache-status` first on 2026-12-27) | `cf-cache-status` among them, `vary` last |
| an answer passed on as it came (a browser's, the app's `gzip`, `HEAD`, a `204`, a `304`, an image) | `vary` (Cloudflare's own), `cf-cache-status`, `cf-ray` | the same |

1 read of 18 to another method (a `POST`) put `cf-cache-status` after the origin's fields, and 2 reads of 8 of the app's `gzip` to a browser put it ahead of Cloudflare's `vary`. To a client that takes only `br`, Cloudflare re-encodes the app's `gzip` and writes `vary`, `cf-cache-status`, `content-encoding: br`; bex passes the app's coding on ([ADR018 deploys](../ADR018/deploys.md) (3)).

**bex answered** in Go's HTTP/2 order: the Handler's fields sorted, `cf-cache-status` and `cf-ray` first, then the `content-type`, `content-length` and `date` the server adds (the unknown host's `404`: `cf-cache-status, cf-ray, content-type, date, server, x-content-type-options, x-render-routing, content-length`).

**bex answers** in Render's order since the tenant edge runs the build's `bex.26` index, whose patch `0021` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) encodes every HTTP/2 answer's final header in `0016`'s order, moved to `httpcommon` so both servers write one, with `cf-cache-status` after the app's fields of a `GET`'s answer Cloudflare decodes. `TestHTTP2HeaderOrderOnTheDeployedTraefik` pins it on bex's build, and 29 of 30 rows read Render's order on production at 06:55–06:56 UTC, the 30th Render's in 6 of its 8 reads ([w8-routine/536](../../.pm/w8-routine/done/536.md)). A static site's answers read in the order of [§ A static site's answers](#a-static-sites-answers-w8-routine537) over HTTP/2 too, since production runs `43c603af64` ([w8-routine/537](../../.pm/w8-routine/done/537.md)), and `alt-svc` stays ([ADR018 deploys](../ADR018/deploys.md)).

### A `Location` over HTTP/2 (w8-routine/599)

**Captured:** 2026-12-31 07:36–07:40 UTC, `curl` 8.5.0 `--http2`, 132 shapes on `go-httpbin.onrender.com`, twice each: its `/response-headers` with 34 values, with two and three `Location`s, and beside nine other fields, an `ETag` and an `Accept-Ranges` among them, for JSON and an image under four `Accept-Encoding`s; and its `/redirect-to` for six statuses and six methods. Three of the values were read over HTTP/1.1 too, on a `200` and a `302`.

Over HTTP/2 Render's edge writes one `Location` right after `date`, `content-type` and `content-length`, ahead of the fields it passes on, whatever the status, the method and the coding:

| The answer's `Location` | Its place |
| --- | --- |
| one that does not start with a slash: `https://example.com/a`, `HTTPS://EXAMPLE.com`, `mailto:a@b.c`, `://x`, and a relative path too, `x`, `a/b:c`, `?u=/x`, `#x` | first |
| one that does: `/get`, `//example.com/x`, `/x?u=https://x` | by name |
| an empty one | by name |
| two or three | the last that does not start with a slash is first, and the rest stand by name, in their order; where that last one is empty, all of them do |
| any, over HTTP/1.1, and a `Content-Location` | by name |

The other fields keep their places. nginx has this rule for an upstream's answer: [`ngx_http_upstream_rewrite_location`](https://github.com/nginx/nginx/blob/release-1.26.0/src/http/ngx_http_upstream.c#L5436) keeps such a `Location` apart, and its HTTP/2 header filter writes it ahead of the fields it passes on, where its HTTP/1.1 one leaves it in its place.

**A static site's own redirect rule** reads the same whatever it names, since `location` is the first of its fields by name and a header rule adds none to it: 37 live sites found through public `render.yaml`s (names left out), 21 with a URL and 16 with a path for a destination, a `GET` and a `HEAD` each, `location`, `rndr-id`, `vary`, `cf-cache-status`, `server`. An external rewrite's answer follows the table ([w8-routine/597](../../.pm/w8-routine/done/597.md)).

**bex answered** with every `Location` by name. **bex answers** as the table says since its Traefik build's `bex.72` index, whose patch `0056` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) moves that value, on a web service and in the order the static server lists. `TestHTTP2HeaderOrderOnTheDeployedTraefik` pins it on bex's build. **Walked on production** on 2026-12-31 at 08:18 UTC ([w8-routine/599](../../.pm/w8-routine/done/599.md)): 112 of the 132 shapes read alike beside Render in every field, where 34 did on `bex.71`; 9 more differ only in the Brotli Render names, and 11 the disposable service's app refused.

### A static site's answers (w8-routine/537)

**Captured:** 2026-12-27 07:04–07:27 UTC, `curl` 8.5.0 over TLS, HTTP/1.1 and `--http2`, each shape at least twice, on the static sites `vue`, `hugo`, `create-react-app`, `gatsby`, `sveltekit-static` and `wc3v` (`.onrender.com`): an icon, an image, a stylesheet, a script and a page with no `Accept-Encoding`, `gzip`, a browser's and `br`, fetched and stored, `HEAD`, a `Range`, `If-None-Match`, a `404.html` page, a route redirect, a bare `404`, `POST`, `OPTIONS`, a header rule's fields (`wc3v`) and the empty `200` of a path no key can name.

Cloudflare's cache writes a static site's answers in orders of its own. After `Date`, `Content-Type`, the framing and `Connection`, as for every answer, a file's `Cache-Control` comes first, a header rule's included, then the origin's fields by name in lower case, `Server` and a header rule's fields among them, and `CF-RAY` last; the rest moves with the copy Cloudflare holds:

| Answer | After `Cache-Control` | After the origin's fields |
| --- | --- | --- |
| a file fetched from the origin (`MISS`, `EXPIRED`) as it came: an icon or image with no coding, a type Render's origin compresses to a client that takes Brotli | `Accept-Ranges` when it has a length | `cf-cache-status` |
| the same of a type Render's origin compresses, decoded for a client that does not take Brotli, gzipped again for one that takes gzip, and its `HEAD` | `cf-cache-status`, among the fields by name | Cloudflare's `Content-Encoding` |
| the same over HTTP/2 to a `GET` | — | `cf-cache-status`, `content-encoding` |
| an icon fetched, which Cloudflare gzips | — | `cf-cache-status`, `Content-Encoding` |
| a stored copy (`HIT`), its `HEAD` too | `Age` | `Accept-Ranges` when it has a length, `cf-cache-status`, Cloudflare's `Content-Encoding` |
| a stored icon or Markdown file Cloudflare encodes (gzip or br) | `Age` | its weak `etag`, `cf-cache-status`, `Content-Encoding` |
| a stored copy's `206` | — | `Age`, `cf-cache-status` |
| a `304` | the answer's last fields, in the places of those a `304` has not ([below](#a-static-sites-304-and-a-header-rules-fields-w8-routine583)) | `cf-cache-status` |
| the `404.html` page (`BYPASS`), decoded or not | — | `cf-cache-status` |

The site's own answers, which Render's origin sends with no `server` of its own, read their fields by name, then `cf-cache-status`, `Server` and `CF-RAY`: a route redirect (`location`, `rndr-id`, `vary`), a bare `404`, its `br` form and a `HEAD`'s (`rndr-id`, `vary`, `x-content-type-options`), and the empty `200` to `POST` or `OPTIONS` (`rndr-id`). The empty `200` of a path no key can name (`/%ff`) reads `last-modified`, `Vary`, `rndr-id`, `Accept-Ranges`, `cf-cache-status`, `Server`, and in [other orders](#the-stored-copy-of-the-empty-200-w8-routine596) from a stored copy, to a `HEAD` and over HTTP/2. Over HTTP/2 every other row reads the same, in lower case and with no framing field, but the `GET` the table names. Render's images carry Cloudflare Polish's fields on a stored copy (`cf-polished`, `cf-bgj`, `priority`); bex sends the first ([static-site-images.md](static-site-images.md)). A file of a type Render's origin compresses reads `vary: Accept-Encoding` twice, side by side, in every coding, over HTTP/1.1 and HTTP/2, on its `304` and on the `404.html` page, where an icon, an image and a bare `404` read it once (re-read 2026-12-28 on `vue`, `hugo` and `create-react-app`); bex's static server sends the second line after the file's own ([w8-routine/546](../../.pm/w8-routine/done/546.md), `varyAcceptEncoding` in `lego/operator/internal/staticserver/encoding.go`), read on production on 2026-12-29 beside `vue` and `create-react-app` (pin `84d77a001cb5`).

**bex answered** as an app's (`bex.26`): its fields by name, `Accept-Ranges` ahead of `Cache-Control`, `cf-cache-status` among them wherever the answer varies by encoding and a client did not name Brotli, and `Server` among the fields of the site's own answers (a stored stylesheet: `Cache-Control, cf-cache-status, Etag, …`; a bare `404`: `cf-cache-status, Rndr-Id, Server, vary, X-Content-Type-Options`).

**bex answers** in Render's order since production runs `43c603af64`, which pins the build's `bex.27` index, whose patch `0022` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) writes an answer in the order its origin lists, and the edge plugin's static-site instance points it at `X-Bex-Edge-Order`, where the static server lists each answer's order as the table says (`listFileOrder`, `listOwnOrder` in `lego/operator/internal/staticserver/edgeorder.go`), told by the plugin which requests came over HTTP/2. The field never reaches a client, and an app's own `X-Bex-Edge-Order` passes on as any other field. An external rewrite's answer and the site's error answers read as an app's. `TestStaticSiteHeaderOrderOnTheDeployedTraefik` pins it on bex's build. On production (pin `0b50592a0e70`) at 2026-12-27 23:56 to 2026-12-28 00:03 UTC, a disposable Free static site read Render's order on all 30 shapes it has, beside `gatsby`, `vue`, `create-react-app` and `hugo` `.onrender.com` over HTTP/1.1 and HTTP/2, `Age`, `alt-svc`, Polish's fields and the second `vary` set aside, and no answer carried `X-Bex-Edge-Order` ([w8-routine/537](../../.pm/w8-routine/done/537.md)). Render's own order moved in three places, each with one of its forms on bex: an HTTP/2 `GET` of a compressed type, fetched and gzipped again, read `cf-cache-status` among the fields in 2 of 4 reads and after them in 2, as the table has it; an image's `EXPIRED` copy read a stored copy's order with Polish's fields, where its `MISS` reads the fetched order (bex writes a file `MISS` or `HIT`); a bare `404`'s `HEAD` read `BYPASS` once and `MISS` once. On 2026-12-29 a fetched file Cloudflare decodes moved so over HTTP/1.1 too: 30 of 65 answers read `cf-cache-status` among the fields and 35 after them ([w8-routine/551](../../.pm/w8-routine/done/551.md)): the size of the file's Brotli tells them apart ([below](#a-static-sites-304-and-a-header-rules-fields-w8-routine583)). bex sends no `Age` ([w4/853](../../.pm/w4/blocked/853.md)); the order lists `Age` where the table puts it. The origin's field names read as Render's since `bex.28` ([§ An answer's field names](#an-answers-field-names-w8-routine538)).

### The stored copy of the empty `200` (w8-routine/596)

**Captured:** 2026-12-31 04:43–04:58 UTC, a script over HTTP/1.1 on TLS and `curl` 8.5.0 `--http2`, all through `SJC`, on `wc3v`, `create-react-app`, `vue` and `sveltekit-static` `.onrender.com`: paths nobody had asked for, each not UTF-8 (`/zz%E9…`) or 992 bytes long, in sequences of one shape a second or more apart, each on two sites or more. Every read of a shape was the same.

Render's CDN stores the empty `200` as it does a file, under its host, port and path, whatever the query and the client's `Accept-Encoding`: spellings of one path share a copy, and `%2F`, a slash or a space after it, and another port have copies of their own. A `HEAD` or a `Range` stores it too; an `Upgrade` neither reads nor stores it, and a `POST` (`DYNAMIC`) stores none. Six first requests at once read one `MISS` and five `HIT`.

| Request | Render's answer |
| --- | --- |
| the first | `MISS`, a `Last-Modified` of that second |
| each after it, for 300 seconds (18 paths, up to an `Age` of 298) | `HIT`, its `Age`, and the first answer's `Last-Modified` and `rndr-id` |
| the first after that | `EXPIRED`, no `Age`, a new `Last-Modified` and `rndr-id`, then `HIT` again |
| an `If-Modified-Since` no older than a stored copy's `Last-Modified`, in any of HTTP's three date forms | `304`; `200` from a copy just fetched, and beside any `If-None-Match`, an empty one and `*` too |
| a `Range` of `first-last`, `first-`, `-0` or none at all (`bytes=`), first or stored | the empty `416`: `Content-Length: 0`, `content-range: bytes */0`, no `last-modified` and no `Accept-Ranges` |
| a `Range` with a suffix among its specs (`-1`, `0-1,-1`), and any beside an `If-Range`, the copy's own `Last-Modified` too | the `200` |
| `If-Match`, `If-Unmodified-Since` | the `200` |
| an `Upgrade` | `MISS`, a `Last-Modified` of that second, no `Vary`, `Rndr-Id` in that spelling; the `416` to a `Range` |

The `Vary` is Cloudflare's own, and its place moves. The fields after `Date`, `Content-Length` and `Connection`, ahead of `Server`:

| Answer | `GET` over HTTP/1.1 | `HEAD`, and either over HTTP/2 |
| --- | --- | --- |
| `200`, `MISS` or `EXPIRED` | `last-modified`, `Vary`, `rndr-id`, `Accept-Ranges`, `cf-cache-status` | `last-modified`, `rndr-id`, `Accept-Ranges`, `cf-cache-status`, `Vary` |
| `200`, `HIT` | `last-modified`, `Age`, `rndr-id`, `Accept-Ranges`, `Vary`, `cf-cache-status` | `last-modified`, `Age`, `rndr-id`, `Accept-Ranges`, `cf-cache-status`, `Vary` |
| `416` | `content-range`, `Vary`, `rndr-id`, a stored copy's `Age`, `cf-cache-status` | `content-range`, `rndr-id`, `Age`, `cf-cache-status`, `Vary` |
| `304` | `last-modified`, `rndr-id`, `Age`, `cf-cache-status`, `Vary` | the same |

**bex answered** `MISS` and the `200` to every one of these, in the first row's first order, an `Upgrade` with a `Vary` too. **bex answers** by these tables since w8-routine/596 (`lego/operator/internal/staticserver/emptymiss.go`): the static server marks the host and path it has given the `200` for, as it does a file's, and the time, and the replica that owns the path answers it. `TestTheEmpty200IsStoredPerHostAndPath`, `TestTheEmpty200sCopyLasts300Seconds` and `TestTheEmpty200AnswersConditionsAndRanges` pin them, and `TestStaticSiteHeaderOrderOnTheDeployedTraefik` the orders on bex's build. The names read as Render's over HTTP/1.1 since [w8-routine/598](../../.pm/w8-routine/done/598.md), `Vary`, and `last-modified` and `content-range` to an `Upgrade` too, where bex wrote `vary`, `Last-Modified` and `Content-Range`. A `HIT` carries the request's own `rndr-id` ([ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md), (5)).

### A static site's `304`, and a header rule's fields (w8-routine/583)

**Captured:** 2026-12-30 17:43–17:57 UTC, a script over HTTP/1.1 on TLS and `curl` 8.5.0 `--http2`, on 950 files of 196 static sites (`.onrender.com`, found through public `render.yaml`s with header rules, names left out) and the eight of the sections above. Each file was asked for with `If-None-Match` and its own `ETag`, with no coding, `gzip`, `br` and a browser's, as `GET` and `HEAD`, under a port nobody had named and again (`MISS`, then `HIT`), under its own host, and with an `Upgrade: foo`: 13,279 `304`s. 358 files whose rules set an `Access-Control-*`, a `Content-Security-Policy` or a `Content-Disposition` were read again with none, in eight shapes, a `HEAD` and a `Range` among them.

Cloudflare writes a file's fields by name in lower case. For a `304` it takes the body's fields out, and fills each place it leaves with the field that is last by then, a stored copy's `Age` being last of all:

| A `304` to | The places, in the order they fill |
| --- | --- |
| an icon, an image, a font or an archive, fetched or stored | the first and the second after `Cache-Control` |
| the same to an `Upgrade`, and a type Render's origin compresses | a third one, then those two |

The third place is `Content-Type`'s own by name, so after a `Content-Security-Policy` and a `Content-Disposition`. For a type Render's origin compresses it is the one after the first two instead on a stored copy whose Brotli that origin names a length for, and on a fetched copy whose Brotli it names none for. So a stylesheet with no header rule reads `Vary`, `Vary`, `Strict-Transport-Security`, `X-Content-Type-Options` after `Cache-Control` when fetched, and `X-Content-Type-Options`, `Vary`, `Vary`, `Age` when stored, and one with an `X-Frame-Options` reads that field first. No coding, method or protocol changes a `304`'s order. Of the 13,012 `304`s of these sites that were no polished image's and whose file's Brotli was read, 12,961 follow this rule.

What else a header rule's fields showed, in the other answers of a file:

- An `Access-Control-*` comes ahead of `Cache-Control`, by name, in all 672 answers of 42 files, and in their `304`s.
- An `ETag` Cloudflare weakens comes right after `Cache-Control`, `Age` and an early `cf-cache-status`, ahead of a `Content-Security-Policy`; after the origin's fields for an icon Cloudflare encodes, stored or to a `HEAD`. A strong one goes by name.
- `Content-Range` comes right after `Cache-Control`, ahead of a `Content-Disposition` and of a `416`'s `Age`.
- Two places read on 2026-12-30 at 20:03–20:04 UTC ([w8-routine/586](../../.pm/w8-routine/done/586.md)), 188 files of 94 of these sites, each fetched under a port nobody had named, with an `Upgrade: foo` and with both. In a `HEAD` that Cloudflare encodes and fetches, the weak `ETag` follows the origin's fields (180 of 180), but to an `Upgrade` it leads them, as in a `GET` (339 of 339). In a fetched `416`, which has no `Content-Type`, the field that is last by name reads right after `Content-Range` for a type Render's origin compresses and, for any type, to an `Upgrade`, where a `304` has its third place (457 of 460).
- `cf-cache-status` in a fetched copy Cloudflare decodes leads the fields over HTTP/1.1 exactly where Render's origin names the length of the file's Brotli: 186 of 186 files, and none of 110 others. Over HTTP/2 it follows them in every file of the second kind, and in the first it leads or follows, 327 to 182 in three reads, a `GET` and a `HEAD` alike.
- Render's origin names the length of a Brotli body of up to 4,084 bytes and of none from 4,146 up (775 files), so its limit is 4 KiB.

An image Cloudflare has polished carries three more fields (`cf-polished`, `cf-bgj`, `priority`) in no fixed place, and its other fields go by name with `Age` after them, in a `304` too ([static-site-images.md](static-site-images.md#the-headers)).

**bex answered** every `304` as a stored copy's, with fixed places for `X-Content-Type-Options` and `Vary` whatever a header rule added, an image's by name, every file's `Cache-Control` first, a weak `ETag` by name, and `cf-cache-status` ahead of a fetched copy's fields at any size. Its rule read 2,766 of the 13,012 `304`s right, and 4,383 of 9,014 other answers. **bex answers** by the rule above (`listFileOrder` and `listNotModifiedOrder` in `lego/operator/internal/staticserver/edgeorder.go`), which reads 12,905 and 8,848 of the same answers right. It writes a `304` before it encodes the file, so it takes a file of up to 18 KiB for one whose Brotli fits 4 KiB, which holds for 760 of the 775. Over HTTP/2 it writes one of the two orders Render does. `TestAHeaderRulesFieldsTakeTheirPlaces` pins the rule and `TestStaticSiteHeaderOrderOnTheDeployedTraefik` a `304` of each kind on bex's build.

### An answer's field names (w8-routine/538)

**Captured:** 2026-12-27 08:25–08:28 UTC, `curl` 8.5.0 over TLS with `--http1.1`, each request once: `go-httpbin.onrender.com`'s `/response-headers` with 70 field names (the common answer fields, the security policies, `X-API-Key`, `Alt-Svc`, the hop-by-hop fields), its `HEAD`, its `/gzip` to `Accept-Encoding: gzip` and `/response-headers` with an image's type; a host no service owns; `vue.onrender.com`'s icon fetched (`EXPIRED`) and stored (`HIT`) and its page decoded and in Brotli; `hugo.onrender.com`'s `404.html` page (`BYPASS`) and `POST`'s `200`. A static site's `Cache-Control` again on 2026-12-29 04:25–04:31 UTC, `curl` 8.5.0 `--http1.1`: 109 files of eight static sites (`vue`, `hugo`, `gatsby`, `jekyll`, `create-react-app`, `sveltekit-static`, `gridsome` and `wc3v`), each fetched once with one of eight request shapes (no coding, `gzip`, a browser's, `br`, `HEAD`, a `Range`, `If-None-Match`, `If-Modified-Since`), twice more within 20 seconds and twice more after its 300 seconds. And at 15:12–15:18 UTC, a script over HTTP/1.1, each file read 14 times over 330 seconds in five shapes in turn (no coding, `gzip`, a browser's, `HEAD`, `If-None-Match`): 110 files of thirteen other static sites, 57 of them on eleven sites a `MISS` at the first read, and 105 files of those eight.

Render's hosts write every field of an answer Render's origin sent, an app's, a static site's or Render's own, with its name as Render's proxy sends it, in lower case, whatever case the app wrote: `etag`, `expires`, `last-modified`, `location`, `link`, `pragma`, `www-authenticate`, `content-language`, `content-disposition`, `strict-transport-security`, `x-content-type-options`, `x-frame-options`, `x-api-key`, `rndr-id`, `x-render-origin-server`, the unknown host's `x-render-routing`. Cloudflare writes those it knows in its own spelling wherever they sit: `Date`, `Content-Type`, `Content-Length`, `Transfer-Encoding`, `Connection`, `Server`, `Set-Cookie`, `Content-Encoding` (an app's `gzip` and `identity` passed on, a static site's `br`), `Age`, `Accept-Ranges` and `CF-RAY`, and `cf-cache-status`, `vary` and `alt-svc` in lower case. `Cache-Control` follows the cache: an app's (`DYNAMIC`), the `404.html` page's (`BYPASS`) and a file Cloudflare fetches (`MISS`) read `Cache-Control`, the last in 62 of 62 answers of five sites, whatever the request's shape, a `206` among them, and so does the copy it then stores until its 300 seconds run out: 124 of 124 `HIT`s in the first 20 seconds, and 570 of 570 up to an `Age` of 296 seconds, whatever the request's shape. The next read of each copy, `EXPIRED`, and every `HIT` after it read the origin's `cache-control`, 109 files of 109 and then 57 of 57 (171 of 171 answers from second 304 on). The 300 seconds are every file's, whatever lifetime its `Cache-Control` names: 18 of the 57 carry a header rule's `max-age=31536000, immutable`, `max-age=86400` or `s-maxage=31536000`. A copy that had expired long before read `Cache-Control` when `EXPIRED` in 42 of 45 and in 50 of 51 and kept what it read, but `cache-control` in 81 of 85 on the eight sites read eleven hours before ([w8-routine/551](../../.pm/w8-routine/done/551.md), [w8-routine/559](../../.pm/w8-routine/done/559.md)). Cloudflare's own answers keep their spelling (error `1000`'s `Expires`, `Referrer-Policy` and `X-Frame-Options`, port 80's `Location`). It drops the app's `Keep-Alive`, `Upgrade`, `Proxy-Connection` and `Proxy-Authenticate`, as bex's proxy does, and writes its own `alt-svc` and `cf-cache-status` in place of the app's. An answer Cloudflare decodes reads no `Accept-Ranges` and a weak `etag` ([§ An answer's `ETag` and `Accept-Ranges`](#an-answers-etag-and-accept-ranges-w8-routine548)).

A `Vary` Cloudflare adds of its own reads `Vary` on a static site's answers, where an origin's reads `vary` ([§ The order of a rewritten answer's fields](#the-order-of-a-rewritten-answers-fields-w8-routine597)).

**bex answered** with Go's canonical names on every field of an app's answer, as Go's client reads them (`Rndr-Id`, `X-Render-Origin-Server`, `Etag`, `Location`, `X-Api-Key`), and of a static site's and of the unknown host's `404` (`X-Content-Type-Options`, `X-Render-Routing`).

**bex answers** as Render's hosts do since the tenant edge runs the build's `bex.28` index, whose patch `0023` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)) writes an HTTP/1.x answer that carries a `Rndr-Id` or an `X-Render-Routing`, and whose Handler lists no order of Cloudflare's own, with its fields' names in lower case but for those Cloudflare spells, and `Cache-Control` in lower case too where its `cf-cache-status` is anything but `DYNAMIC` and `BYPASS` and, since the build's `bex.38` index, `MISS`. An answer of Cloudflare's own, which carries neither, keeps its spelling. HTTP/2 writes every name in lower case already. `TestHeaderOrderOnTheDeployedTraefik` and `TestStaticSiteHeaderOrderOnTheDeployedTraefik` pin it on bex's build. On production at 09:36–09:37 UTC, side by side with `go-httpbin.onrender.com`, 9 of 11 shapes read Render's names, case included, and the other two differed only by the `Accept-Ranges` and strong `Etag` bex passed on until [w8-routine/548](../../.pm/w8-routine/done/548.md) ([w8-routine/538](../../.pm/w8-routine/done/538.md)). A static site's answers read Render's names on every shape of [w8-routine/537](../../.pm/w8-routine/done/537.md)'s walk at 2026-12-27 23:56 to 2026-12-28 00:03 UTC, case included, but for a `MISS`'s `cache-control`; since the tenant edge runs `bex.38` a `MISS` reads `Cache-Control` there too, 12 of 12 on a disposable static site on 2026-12-29 at 05:14 UTC beside 9 of 9 on `wc3v.onrender.com` ([w8-routine/551](../../.pm/w8-routine/done/551.md)). A `HIT` read `cache-control` on bex from the first, as Render's does once its copy's 300 seconds have run out. The static server, which never expires a copy, now notes when it fetched one and lists its `Cache-Control` in the order it hands the edge by that age, `cache-control` from 300 seconds on, and the tenant edge writes the name as it is listed since it runs the build's `bex.47` index, whose Go patch is `0034`: on production on 2026-12-29 at 20:07–20:12 UTC three files of a disposable static site, one of them under `max-age=31536000`, read `Cache-Control` on 36 of 36 answers up to second 282 and `cache-control` on 24 of 24 from second 309 on ([w8-routine/559](../../.pm/w8-routine/done/559.md)). A web service's stored copy reads `cache-control` on every `HIT` still; how Render's edge caching of a web service spells it was not read.

## An external rewrite's answer (w8-routine/593)

**Captured:** 2026-12-31 01:37–01:57 UTC, `curl` 8.5.0 over HTTP/2, 116 external rewrites (`type: rewrite` to an `https://` destination) of 81 live static sites (`.onrender.com`, found through public `render.yaml`s, names left out), each beside its destination asked directly: a path the destination answers `404` or an error for in most, a `200` in 24. 37 of them, chosen for their destinations' `Vary`, region and host, were read again in nine shapes (`GET` with `gzip`, `br` and a browser's `Accept-Encoding`, `HEAD` and `POST` with none and `br`, `OPTIONS`, `PUT`), 333 answers, and 52 with an empty `Cache-Control` on five more paths each.

Render relays the destination's own fields, and its CDN stores nothing:

| Field | Render's |
| --- | --- |
| a header rule of the site's | absent, whatever its path: 52 sites have a rule that `/` carries and the destination does not send (a `Content-Security-Policy`, an `X-Frame-Options`, a `Cache-Control`), and none sent one on a rewritten path, a rule for `/api/*` itself included |
| `Strict-Transport-Security` | the destination's (56) or none (60), never the static sites' default |
| `cf-cache-status` | `BYPASS` to a `GET` and a `HEAD`, twice in a row, six `200`s with a `public, max-age` of 60 to 3,600 seconds among them; `DYNAMIC` to a `POST`, `PUT` and `OPTIONS` |
| `x-render-origin-server` | the destination's (100 of 100 that sent one) |
| `rndr-id` | the request's own, then the destination's as a second field (100 of 100) |
| `x-render-routing` | the destination's: `suspend`, `suspend-by-user`, `hibernate-rate-limited` and `no-deploy` were read |
| `Set-Cookie` | the destination's, four host-only cookies read; one with a `Domain` was not |
| `Cache-Control` | the destination's (42 of 42). Where it sends none, `max-age=0` to every method and status if the destination runs outside Oregon, where Render's static sites are served from (another host, or a service in Frankfurt, Ohio, Singapore or Virginia: 31 of 31), and none if it is a service in Oregon (38 of 39; the one apart is named with capitals in its rule) |

A `GET`'s, `HEAD`'s and `PUT`'s `Vary` is rewritten by Render's CDN by the first line of what it gets, whatever the status, a `304` included, and the request's `Accept-Encoding` (222 of 222 answers); a `POST`'s and an `OPTIONS`'s passes on as it came:

| The destination's `Vary` lines | Render's |
| --- | --- |
| none | `accept-encoding` |
| the first lists `accept-encoding` in any case (`Accept-Encoding`; `Origin, Accept-Encoding` and `Accept-Encoding`) | the same lines |
| the first does not (`Origin`; `Origin` and `Accept-Encoding`; `Origin`, `Access-Control-Request-Method`, `Access-Control-Request-Headers` and `Accept-Encoding`) | that line alone with it: `Origin, accept-encoding` |

Render's origin encodes an answer of a type it compresses that comes unencoded, with Brotli to a client that takes it, and adds a `Vary: Accept-Encoding` line of its own, to every method, before the CDN reads it ([below](#an-answer-its-destination-did-not-compress-w8-routine595)).

**A destination that gives no answer** reads `502` with an empty body, `Content-Length: 0`, `x-render-routing: rewrite-error`, the request's `rndr-id` and, as above, `BYPASS` and `vary: accept-encoding`, with no header rule and no HSTS: one site whose destination's name does not resolve, and 25 of 37 sites to a `GET` with an `Upgrade: foo`.

**bex answered** with the site's header rules and the static-site HSTS default over the destination's fields, `DYNAMIC` to every method, the destination's `Vary` lines as they came, no `Cache-Control` of its own, and without `X-Render-Origin-Server`, `X-Render-Routing` and the destination's `Rndr-Id`; a destination that gave no answer read a `502` `bad gateway` with the site's rules. **bex answers** as Render does since [w8-routine/593](../../.pm/w8-routine/done/593.md) (`serveExternalRewrite` in `lego/operator/internal/staticserver/proxy.go`), read through the pinned Traefik build with `go-httpbin.onrender.com` and `example.com` as destinations. Every service of bex's runs beside the static server ([ADR128](../ADR128-regions-and-data-centers.md) D5), so the `max-age=0` is for a destination whose host is not under bex's own domain; a bex service named by its custom domain reads it too. The `Domain` cookie filter of the shared `onbex.co` host stays ([ADR103](../ADR103-security-review-static-rewrite-proxy.md) row 9).

### An answer its destination did not compress (w8-routine/595)

**Captured:** 2026-12-31 03:37–04:08 UTC, `curl` 8.5.0 and a script, over HTTP/1.1 and HTTP/2, on external rewrites of live static sites found through public `render.yaml`s (412 sites, names left out), which name 28 hosts that are not Render's. Eight of those send answers unencoded (Express, S3, Firebase Hosting, Vercel, Railway, CloudFront, ngrok and unpkg to `br` alone): pages, JSON, XML, scripts and plain text of 21 bytes to 1.4 MB, `200`, `206`, `301`, `400`, `403` and `404`.

Cloudflare asks Render's origin for `gzip, br` whatever the client takes. The origin asks the destination for the same, encodes what comes unencoded, and Cloudflare decodes that for a client that takes no Brotli, and does not gzip it again as it does a stored file. A `GET` with a `Range` is the exception, as on [a web service](#an-answers-etag-and-accept-ranges-w8-routine548): the origin reads the client's own `Accept-Encoding`.

| An answer that came unencoded | Render's |
| --- | --- |
| to a client that takes `br` at any weight above zero, `gzip;q=1.0, br;q=0.5` too; any method and status | `Content-Encoding: br`, a `Vary: Accept-Encoding` line of the origin's after the destination's, the destination's `ETag` and `Accept-Ranges`; a short one with its `Content-Length` (25 to 723 bytes of Brotli), one of 15,102 bytes chunked |
| to `gzip` alone, `identity`, `*`, `zstd` or no `Accept-Encoding` | in no coding, chunked, with that `Vary` line and no `Accept-Ranges`; a strong `ETag` reads weak on a page its destination sent in Brotli itself |
| to a `HEAD` | the same fields; `Content-Length: 1` to a client that takes `br`, an empty body's Brotli, and none to another |
| to a `GET` with a `Range` its destination ignores | in Brotli to `br`, in gzip to `gzip` or `x-gzip`; to a client that takes neither, as it came, with its length and `Accept-Ranges`, and no `Vary` of the origin's |
| a `206` to a client that takes `br` | the part in Brotli (100 bytes as 61), under the `Content-Range` of its 100 bytes |
| with no type (typed by the origin's sniff), or of a type the origin does not compress (`text/calendar`, 330,152 bytes) | as it came, with its length |

The origin's Brotli is `andybalholm/brotli`'s at quality 4 with a 64 KiB window, to the byte: four answers of 693, 21,265, 320,004 and 1,434,098 bytes read 418, 15,102, 91,664 and 385,554. The last came in chunks, and small ones that came so name their length, so the origin flushes no piece of a stream it encodes.

**A request with an `Upgrade`, over HTTP/1.1,** on 15 destinations. The origin passes the field on with Go's client, which sends no `Upgrade` but a WebSocket's over HTTP/2:

| Request | Render's |
| --- | --- |
| `Upgrade: foo` to a destination that offers HTTP/2 (13 of 13) | the empty `502` with `x-render-routing: rewrite-error` |
| `Upgrade: foo` to one that does not (S3 and another) | the destination's answer |
| a WebSocket's handshake a destination opens (Socket.IO, `101` when asked directly) | the same `502`: no WebSocket passes a rewrite |
| one a destination refuses | the destination's answer to the handshake, asked over HTTP/1.1 |
| `Upgrade: h2c`, or any `Upgrade` over HTTP/2 | as with none: Cloudflare drops it |

An answer to an `Upgrade` keeps the `Vary` it came with, and the `502` has none.

**The order of the `502`'s fields** after `Date`, `Content-Length` (a `HEAD`'s has none but to an `Upgrade`) and `Connection`:

| Request | Render's order |
| --- | --- |
| a `GET` over HTTP/1.1, a `PUT` | `Vary`, `rndr-id`, `x-render-routing`, `cf-cache-status`, `Server` |
| a `GET` over HTTP/2, a `HEAD` | `rndr-id`, `x-render-routing`, `cf-cache-status`, `Vary`, `Server` |
| any other method, and an `Upgrade` | `rndr-id`, `x-render-routing`, `cf-cache-status`, `Server` |

The `Age` of a destination's own cache is left out of an answer to a `GET` and a `HEAD` (unpkg and jsDelivr) and passes on in one to an `OPTIONS`.

**bex answered** an unencoded answer as it came to every client, without the length of one longer than 2 KiB, an image's or a download's too, and with the destination's `Accept-Ranges`; it dropped the `Upgrade` and asked the destination without it, and passed the `Age` on. **bex answers** as the tables say since [w8-routine/595](../../.pm/w8-routine/done/595.md) (`encodeRewrite` in `lego/operator/internal/staticserver/proxyencoding.go`), with Render's own encoder settings, for the types Render's origin compresses in a site's files (`originCompressed`, [ADR029 § Edge-compressed types](../ADR029-static-sites.md)): of those only the five kinds above were met on a rewrite. A Brotli body of up to 4 KiB names its length, as [a file's](../ADR029-static-sites.md) does. Of 312 shapes of nine destinations read side by side through the pinned Traefik build, 181 agreed in every field and its place and 85 in all but the order. What differs by intent:

- a `206` goes out as it came: its `Content-Range` would not count the bytes sent (signed-off difference (3) of [ADR018 § Deploys](../ADR018/deploys.md), a web service's);
- a stream that is encoded is flushed piece by piece, so it arrives as its destination sends it, and a short one is chunked where Render's names its length;
- a destination is asked for what the client takes, so one that gzips reads gzip to a gzip client, where Cloudflare has decoded it on Render.

The rest, a few fields' places and spelling, is matched since [w8-routine/597](../../.pm/w8-routine/done/597.md), below.

### The first answer of a rewritten path (w8-routine/597)

**Captured:** 2026-12-31 05:34–06:30 UTC, a script over HTTP/1.1 on TLS and `curl` 8.5.0 `--http2`, all through `SJC`, on external rewrites of live static sites found through public `render.yaml`s (names left out): 84 paths of 50 sites that answer `200`, each under a port nobody had named, twice a second apart in ten shapes, and sequences of one to five requests on ten of them. The errors of a hundred sites were read twice too, each under a path nobody had asked for.

Render's CDN stores no rewritten answer, but it notes the host, port and path it has relayed one for, as it does a file's, and reads the first request for one apart:

| Request | The first | Each after it |
| --- | --- | --- |
| a `HEAD` | the destination is asked with a `GET`: `200` from an API that refuses a `HEAD` with `405` (80 of 80), and the length of a `GET`'s answer, an error's too | it is asked with a `HEAD`: its `405`, and `Content-Length: 1` in Brotli |
| a `GET` or a `HEAD` whose `200` names a length | `Accept-Ranges: bytes`, where the destination sent none (279 of 280) | none (280 of 280) |
| one whose `200` names none: decoded for the client, or longer than 4 KiB in Brotli | none | none |

- **A mark's key.** A `GET` and a `HEAD` share it, whatever the query, the `Accept-Encoding`, a `Cookie`, a `Cache-Control: no-cache` or a `Range`. Each value of an `Origin`, an `X-Forwarded-Host`, an `X-Forwarded-Scheme` and an `X-HTTP-Method-Override` has one of its own, as [Cloudflare documents its cache key](https://developers.cloudflare.com/cache/how-to/cache-keys/), and so has a request with an `Authorization`, whatever its value. Six first requests at once read one first answer. A `POST` and an `OPTIONS` neither read nor make one.
- **An `Upgrade`** makes none and reads none, so each of its answers is a first (12 of 12 with a length).
- **How long it lasts:** all of eight held at 600 seconds, seven at 900, six at 1,800 and five at 2,700.
- **A file's copy** has these fields in its key too, but the `Authorization`, which read the `HIT`: an icon of `vue` and of `create-react-app` read `MISS` under each of two `Origin`s, then `HIT`.
- The first request goes to the destination without its conditions, which the CDN weighs itself: an `If-None-Match: *` read `304`, and then the `200` its destination answers it with. bex passes a condition on each time.

**bex answered** a `HEAD` as every later one, and added no `Accept-Ranges`. **bex answers** by the table since w8-routine/597 (`firstRelayed` in `lego/operator/internal/staticserver/proxyorder.go`): the static server marks the host, port, path and `Origin` among the files' marks, so their bound holds, and the replica that owns the path answers it. `TestAPathsFirstRelayedAnswer` pins it, and `TestEachHostAndPathOfAFileReadsMissOnce` a file's `Origin`.

### The order of a rewritten answer's fields (w8-routine/597)

**Captured:** the same hour, 5,920 answers of 107 static sites in 20 shapes: `GET`, `HEAD`, `POST`, `PUT` and `OPTIONS` with no `Accept-Encoding`, `gzip` and `br`, over HTTP/1.1 and HTTP/2, and an `Upgrade`, each twice, beside the destination asked directly; and 72 `304`s.

After `Date`, `Content-Type`, the framing and `Connection`, the fields stand by name in lower case, `rndr-id` and `Server` among them, and `CF-RAY` last. Cloudflare takes fields out of what the destination sent and writes its own. **The field that is last by then fills the place of each it takes out:**

| Answer | The order |
| --- | --- |
| to a `GET` or `HEAD`, from a destination behind Cloudflare in another region or elsewhere | its `cf-cache-status` is written over, and its `cf-ray` leaves a place: `Cache-Control`, `cf-cache-status`, `x-render-origin-server` (the last by name), `Content-Encoding`, `etag`, `rndr-id`, `Server`, `vary` |
| from one that sends no `cf-cache-status`, a service beside Render's static sites too | by name, then `cf-cache-status` |
| the first `200`, with the CDN's `Accept-Ranges` | that field in the place of the `cf-ray`, or where one would stand |
| decoded for a client that takes no `br` | the destination's `Accept-Ranges`, or the CDN's own, leaves its place to the last field, over HTTP/1.1 the `cf-cache-status` that follows the others; over HTTP/2 it closes. An `ETag` the CDN weakens stands where `Content-Encoding` did |
| a `304` | one more place, right after the `cf-ray`'s |
| to any other method | the `cf-cache-status` is taken out as well and written last by then, and there is one more place after the `cf-ray`'s: `Cache-Control`, `x-render-origin-server`, `cf-cache-status`, `vary`, `Content-Encoding`, `rndr-id`, `Server`. One in three answers reads as a `GET`'s instead, one shape both ways within a minute. A `204` has two more places |

**The `Vary` Cloudflare adds** where the destination sent none reads `Vary` over HTTP/1.1, the `rewrite-error` `502`'s too, where an origin's reads `vary`. It stands ahead of `cf-cache-status`, or first with none ahead, to a `GET` over HTTP/1.1 and in a `GET`'s `200`; last to a `HEAD`, a `PUT` and over HTTP/2; and, as `vary`, right ahead of the `Content-Encoding` of an answer the destination encoded.

`alt-svc` is Cloudflare's own in every answer, in the place of the destination's where that sent one: a Firebase Hosting destination's names four protocols, and the site's one. Over HTTP/2 a `Location` that does not start with a slash stands ahead of every other field, as on a web service ([§ A `Location` over HTTP/2](#a-location-over-http2-w8-routine599)).

**bex answered** every one by name, then `cf-cache-status`, and passed the destination's `alt-svc` on. **bex answers** by the rule since w8-routine/597 (`listRelayedOrder` in `lego/operator/internal/staticserver/proxyorder.go`), which gives 4,148 of the 4,261 answers to a `GET` or a `HEAD` and 1,166 of the 1,659 others in Render's order, always the more frequent of the two to another method; and sends no `alt-svc` ([ADR018 deploys](../ADR018/deploys.md), HTTP/3). The edge spells the `Vary` since its build's patch `0055` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). `TestRelayedAnswersListTheOrderCloudflareWritesThem` pins the order, and `TestStaticSiteHeaderOrderOnTheDeployedTraefik` the `502`'s spelling on bex's build. Read through that build beside Render in the same minute, 1,782 of the 1,915 answers to a `GET` or a `HEAD` that both had from the same destination read alike, the case of every name included; most of the others differ because a destination that compresses is asked by bex for what the client takes.

## Left for later decisions

- `server: cloudflare` names a vendor bex's edge is not. w4/m687 sends it, as the parity rule asks (ADR018, Services & lifecycle, "Edge headers a web service receives").
- `accept-encoding` normalization: Render's app saw `gzip, br` for a client that sent none. On bex, Traefik's forwarder asks a web service for `gzip` itself when the client sent none, and the static-site route marks such a request for the static server (w8-routine/363).
- `alt-svc: h3` is a signed-off difference ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211).
- `render-proxy-ttl` is undocumented and not reproduced.
- The answer's `cf-ray` ends in the client's data center and the app's in the origin's. bex has one data center, so both end in the same code.
