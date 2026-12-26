# w8-routine · m997 — Requests Cloudflare's front reads one way and Go's server another get Render's answers from a tenant host: spaces in a request line, the framing of a body, HTTP/1.0 with no host, the lingered connection's reset and `100 Continue` before port 80's redirect

**Worker:** worker8 **Goal:** the five request shapes [w8-routine/516](../../done/516.md) left (ADR018 edge-headers divergences (14)–(18)) get on a tenant host what they get on Render's. A request line nginx reads and Go's parser does not (`GET  /headers HTTP/1.1`, `GET /headers  HTTP/1.1`, `GET /headers HTTP/1.1 `, `GET /a b HTTP/1.1`, `GET /headers HTTP/1.10`) reaches the app with the target Render's app receives. `Transfer-Encoding: identity` reaches it with no body and two `chunked` lines as one; `chunked` beside a `Content-Length` gets the `400` Render answers; an HTTP/1.0 request's `chunked` body reaches the app and another coding gets the `501` page. HTTP/1.0 with no `Host` gets Cloudflare's `403`. A plain-TCP connection the edge lingered on ends with a reset. A `POST` with `Expect: 100-continue` to port 80 reads `100 Continue` before its `307`. **Status:** blocked (t001–t007, t009–t011 done; t008 walked, its reset row parked on the user)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The ledger reads what the note left open on Render: the target an app receives, the version, the framing rows and their place in Cloudflare's order, the host-less `403` on every port, the reset, and `100 Continue` over HTTPS — **DONE** | 1h | — |
| [t002](done/t002.md) | Go's server reads a request line as nginx reads it: runs of spaces, a space after the version, a space inside the target and a two-digit minor version — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Go's server frames a request body as Cloudflare does: `identity`, repeated `chunked` lines, a transfer coding beside a `Content-Length`, and HTTP/1.0's transfer codings — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | An HTTP/1.0 request with no `Host` gets Cloudflare's `403` on every port, in place of the unknown host's `404` — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Once the edge has lingered for a body it left unread, a plain-TCP connection ends with a reset — **DONE** | 1h | t001 |
| [t006](done/t006.md) | Port 80's redirect reads a body the client waits to send, so `100 Continue` comes before the `307` — **DONE** | 45m | t001 |
| [t007](done/t007.md) | The deployed-Traefik tests pin each row; the image is built and tested locally, then published and pinned — **DONE** | 1h30m | t002, t003, t004, t005 |
| [t008](t008.md) | Production walk: each row on a disposable Free web service and a sandbox-shaped host, against `httpbin.onrender.com` in the same minute | 45m | t006, t007 |
| [t009](done/t009.md) | Render parity — **DONE** | 20m | t008 |
| [t010](done/t010.md) | Simplify — **DONE** | 15m | t009 |
| [t011](done/t011.md) | Test coverage — **DONE** | 30m | t009 |
| [t012](t012.md) | Closeout | 10m | t010, t011 |

Total: **12 tasks, about 9h30m**.

## Definition of done

1. On production, as the QA user in `bex-canary`, a disposable Free web service (`--plan free`) and a sandbox-shaped host answer every row t001 records as `httpbin.onrender.com` does in the same minute, over TLS, to port 80 and as plain HTTP to port 443, compared by status line, header order, body (md5), a ray of `-` or a minted one, and how and when the connection ends. At least these hold: the five request lines reach the app with the target and version Render's app receives; `Transfer-Encoding: identity` reaches it with no body and two `chunked` lines as one; `chunked` beside `Content-Length: 3` gets Render's `400`, with the body never reaching the app; an HTTP/1.0 request's `chunked` body reaches the app and `gzip` gets the `501` page; HTTP/1.0 with no `Host` gets Cloudflare's `403` on each port as t001 records it; after the 5-second linger, plain TCP ends with a reset (`ECONNRESET` on the client); and a `POST` with `Content-Length: 3` and `Expect: 100-continue` to port 80 reads `HTTP/1.1 100 Continue`, then the `307` once the body is sent. The fixture is deleted and answers `404`.
2. No request whose body two readers could frame differently reaches an app: a request with both `Transfer-Encoding` and `Content-Length` never does, and each body the edge passes on is the one its framing declared, sent on by Traefik's proxy with its own framing. A `net/http` test pins each case.
3. bex's Traefik build carries the changes (`deploy/traefik/UPSTREAM` `BEX_REVISION` 10 or later). Its `net/http` and Traefik tests fail with each part reverted. The deployed-Traefik tests pin each row and fail on `bex.9`, and every deployed-Traefik test and `scripts/test_edge_websocket.py` passed on the locally built image (`BEX_TRAEFIK_IMAGE`) before the pin was pushed. `traefik-image.yml` published the index that `deploy/gitops/base/values/traefik.values.yaml` and `edgeTraefikImage` pin.
4. `docs/render-artifacts/edge-headers.md` § A request the edge cannot read records Render's answers from t001 and says bex answers them. The ADR018 edge-headers row (`docs/ADR018/services-lifecycle.md`) strikes (14)–(18) as closed by this milestone, or keeps only what t001's capture shows the build cannot match, each with an owner.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/521](../../done/521.md) on 2026-12-25 by `/loopx w8-routine`. [w8-routine/516](../../done/516.md) filed that note from its production walk of 2026-12-25 (18:14–18:16 UTC) and its capture of `httpbin.onrender.com` (16:45–17:05 UTC), recorded in [edge-headers.md § A request the edge cannot read](../../../../docs/render-artifacts/edge-headers.md#a-request-the-edge-cannot-read-w8-routine516).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for every tenant host's edge, in every workspace: ADR018's edge-headers row (`docs/ADR018/services-lifecycle.md`), divergences (14)–(18).
- **Expected outcome:** a client that sends one of these requests to a bex host gets what it gets from a Render host: the app's answer where Render's app answers, Render's page where Render's edge refuses, the same end of the connection, and `100 Continue` where Render writes it.
- **Why now:** w8-routine/516 made bex's edge read every other request as Cloudflare's front does, so these five are what is left between the two edges' reading of a request. The framing rows also close a gap where Go's server serves a request that carries both a `Transfer-Encoding` and a `Content-Length`, which Render's edge refuses.
- **Render parity is included** because the change alters what every tenant host answers. No REST, GraphQL, MCP or dashboard verb exposes these answers, on Render or on bex, so t009 checks the hosts: web services, a static site, and a sandbox's public URL.
- **Not in this milestone:** [w8-routine/498](../498.md) (`TRACE`'s reason phrase, `CONNECT`'s `501`, parked on the user) and [w8-routine/522](../../done/522.md) (the compress middleware's `vary`).

## Findings from triage (2026-12-25, `64de59dba3`)

**The premise holds on `origin/main`.** No commit since w8-routine/516 changes what bex's build answers these requests with. Production's tenant Traefik runs `traefik-3.7.17-bex.9-54f42b1c2482` (`traefik.values.yaml:156`), whose patch `0009` is w8-routine/516's.

- **Request lines.** `edgeUnreadLine` (patch `0009`, `src/net/http/edgeread.go`) answers every line Go cannot read with the `400` page unless it has no version: a target that begins with a space (`rest[0] == ' '`) is a `400`. For `GET /a b HTTP/1.1` the first `" H"` starts the version and the line is still a `400`, and `HTTP/1.10` is not past 1, so it is a `400` too.
- **Framing.** `edgeUnreadAs` maps every `unsupportedTEError` to the `501` page. Go's `parseTransferEncoding` (`src/net/http/transfer.go`) refuses anything but one field reading `chunked` (the patch's own row `Transfer-Encoding: chunked, chunked` is `notImplemented`). It drops a `Content-Length` beside `chunked` and ignores a transfer coding on HTTP/1.0 (Issue 12785).
- **HTTP/1.0 with no `Host`.** `edgeHostRefused(hosts, needed)` needs a host only for HTTP/1.1 (`req.ProtoAtLeast(1, 1)`, the `server.go` hunk), so the request reaches Traefik's routing and the unknown host's `404` (the `platformFallback` route, `lego/operator/config/activator/platform-host-fallback-https.yaml`).
- **The linger.** `(*conn).edgeTeardown` ends every connection with `c.closeWriteAndWait()`, a FIN. `c.rwc` is Traefik's wrapper, not a `*net.TCPConn`, so no `SetLinger(0)` is reachable from there today.
- **The redirect.** `httpsRedirect.redirect` (`deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go:740`) calls `http.Redirect` without reading the body. Go's server writes `100 Continue` only on the handler's first read of the body, so it never writes one.

**Why a milestone.** The five shapes touch three layers: Go's `net/http` patches (t002–t005), a Traefik patch for the connection wrappers (t005), and the edge plugin (t006). The note itself names four reads to make on Render before any change. The image is built, tested locally, published and pinned, then walked. That is about 9h30m across 12 tasks.

**How a change reaches production.** Argo applies `traefik.values.yaml` and the plugin's ConfigMap from `main` at push time, before the platform pin. w8-routine/517's `bex.8` caused a 19:37–20:31 UTC production regression that way. So t006's plugin change and t007's image pin each pass the deployed-Traefik tests on the image they will run with before they are pushed.

**Choices the worker makes, and reports under `decisions:`.**

- **The target `/a b` passes on.** Go's proxy writes a path with a space as `%20` (`URL.RequestURI`). Pass on what t001 records Render's app receiving, and say so in the ledger.
- **Where the minted-ray answers come from.** `chunked` beside a `Content-Length` and HTTP/1.0 with no `Host` get Render answers with a real `CF-RAY`, which come after the front's refusals. The server can mint one (`edgeRay`, `edgeRefuse` in `edgerefusal.go`, patch `0004`), or mark the request for the edge plugin. Pick by where t001 places each in Cloudflare's order, and record which route was taken, and why.
- **How much body the redirect reads.** t006 reads a body only as far as t001 records Render reading one, and bounds the read.

## Worked (2026-12-25)

- **t001** read every row on Render ([edge-headers.md § A request the edge cannot read](../../../../docs/render-artifacts/edge-headers.md#a-request-the-edge-cannot-read-w8-routine516)). Beyond the note: a space in the query or a control byte in the target gets Cloudflare's empty `400` on a kept connection; the first `Transfer-Encoding` field alone decides the framing; the host-less `403` keeps an HTTP/1.0 connection that asks for keep-alive, as port 80's redirect does; over TLS the linger ends with no TLS close, and on port 80 a byte arriving after the answer resets the connection at once; over TLS Cloudflare writes `100 Continue` itself and holds the request until the body arrives.
- **The target `/a b` passes on as `/a%20b`**, which is what `go-httpbin.onrender.com` received and what port 80's `Location` names. A space in the query is refused as Render refuses it.
- **Both minted-ray answers come from the server** (`edgeRefuse`, patch `0010`), not the edge plugin. t001 places the `400` for a transfer coding beside a `Content-Length` right after the front's refusals, `TRACE`'s `405` and the plain-HTTP page, and the host-less `403` right after it, both ahead of `PURGE`, a `CDN-Loop` past 16, 257 fields, a control byte and a cut-short escape. The server already answers the plain-HTTP page, the control byte and the cut-short escape in that one switch, with the front's refusals ahead of them, so both answers sit there in Render's order. The plugin runs only after the server, so it could not answer ahead of a cut-short escape, and a request with both fields must never reach a handler at all.
- **The port-80 redirect reads up to 1 MiB of a body** before it answers (`maxRedirectBody`), the largest t001 saw Render read in full (1 MB over 4 s). Past it the redirect goes out and Go's server ends the connection, as for any body a handler leaves unread.
- **t002–t005** shipped as `deploy/traefik/patches/0010` and `0011` and `deploy/traefik/traefik-patches/0002`, `BEX_REVISION=10`. `go test net/http/...` passes on the patched Go 1.27.3 tree, and every new `net/http` and Traefik test fails with its part reverted. The local build (`docker build deploy/traefik`) passes `TestUnreadRequestsOnTheDeployedTraefik`'s new rows, which fail on `bex.9` (52 checks); the reset is read on the container's own address, since Docker's port proxy answers a reset with a FIN.
- **t006** shipped in `1767826bed`; it reached the tenant Traefik only with `6cd349a4ea`, which names the plugin's new content-hashed ConfigMap in `traefik.values.yaml`. **t007** pinned `bex.10` in `8fcf24ede2`.
- **t008** walked every row on production (02:36–02:38 and 03:15 UTC) against `httpbin.onrender.com` and `go-httpbin.onrender.com` in the same minutes, and every row held but one: over plain TCP a lingered connection ends with a FIN on production where Render's ends with a reset. The edge resets it (read on the published image, through the PROXY protocol too), and the Hetzner load balancer in front of it turns the reset into a FIN, as a server close with unread bytes shows: `ECONNRESET` on the container's own address, an orderly EOF through the load balancer.
- **t009–t011** done; t009 filed [w8-routine/524](../../done/524.md), [w8-routine/525](../../done/525.md) and [w8-routine/526](../../done/526.md).

## Parked (2026-12-26)

**Gate:** the user's decision on ADR018 edge-headers divergence (17): sign off the FIN the Hetzner load balancer writes where bex's edge resets a plain-TCP connection it lingered on (record it in `docs/ADR018/services-lifecycle.md`), or put the tenant edge where a reset reaches the client (a load-balancer arrangement that passes a backend's reset on, which needs the Terraform credentials only the user holds). DoD 1's reset row is the only one that does not hold; everything else is shipped and walked.

**Next:** with a sign-off, record it on the ADR018 row, note it in the ledger's list, and run t012 (closeout). With a new load-balancer path, walk t008's reset rows again (`TRACE` with `Content-Length: 3` and no body on ports 80 and 443, and the rest sent at 1 s on port 80) against `httpbin.onrender.com`, then t012.
