# w8-routine · m993 — The tenant edge runs bex's own Traefik build, so a path with a malformed `%` escape and `OPTIONS *` get Cloudflare's answers, as on every Render host

**Worker:** worker8 **Goal:** every tenant host answers a request target Go's parser refuses the way Render's Cloudflare front does. A `%` not followed by two hex digits (`/%zz`, `/50%off`) gets Cloudflare's 155-byte `400` page. A truncated escape at the end (`/%e`, `/100%`) gets `520` `error code: 520`, or whatever rule t001 pins. `OPTIONS *` gets the `400` page. Each answer comes over HTTP/2 and HTTP/1.1 alike, with no `rndr-id`, and never reaches the site or the app. Today HTTP/2 resets the stream with `PROTOCOL_ERROR`, HTTP/1.1 gets Go's plain-text `400`, and `OPTIONS *` gets Go's empty `200`. Only a Traefik built with a patched Go `net/http` can change that. bex builds it the way it already builds Hydra and the CloudNativePG operator: an `UPSTREAM` file, `patches/`, a Dockerfile and an image workflow. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The ledger pins Render's answers to a target Go cannot parse and to `OPTIONS *`: which escapes get `400` and which `520`, their bytes and headers, the order — **DONE** | 45m | — |
| [t002](done/t002.md) | `deploy/traefik/` builds Traefik v3.7.17 with Go's `net/http` patched to answer those targets and `OPTIONS *` as Cloudflare does — **DONE** | 2h30m | t001 |
| [t003](done/t003.md) | The deployed-Traefik tests read each row over HTTP/1.1, HTTP/2 and plain HTTP on bex's build, and show that no backend on any entrypoint sees such a target — **DONE** | 1h | t002 |
| [t004](done/t004.md) | `traefik-image.yml` publishes the build, and production, the local stacks and the tests pin its digest; the ledgers say what bex answers — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | Production walk: each row on a disposable Free static site and web service, with the controls — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h45m**.

## Definition of done

1. On production, in `bex-canary` as the QA user, a disposable Free static site and a disposable Free web service each answer the rows t001 records, with `curl --path-as-is` over HTTP/2 and HTTP/1.1. At least these hold: `/%zz`, `/a%G1b`, `/50%off` and `/sale-20%-off.html` get the 155-byte `400` page with `cf-ray: -`, no `rndr-id`, and `Connection: close` over HTTP/1.1. `/%e`, `/a%2`, `/100%` and `/%` get Render's `520` answer. `OPTIONS *` (`curl -X OPTIONS --request-target '*'`) gets the `400` page. The controls behave as on Render: `/?q=%zz` and `/?q=50%` reach the app, and `/%25zz` is an ordinary miss with an `rndr-id`. Both fixtures are deleted and answer `404`.
2. Production's tenant Traefik runs bex's build. `.github/workflows/traefik-image.yml` publishes it from `deploy/traefik/` (`UPSTREAM`, `patches/`, `Dockerfile`), and `deploy/gitops/base/values/traefik.values.yaml` pins its digest. The Dockerfile refuses a tag that no longer names `UPSTREAM`'s commit and a patch that no longer applies, and it runs the patched packages' tests.
3. A request target Go cannot parse reaches no backend on any entrypoint. A deployed-build test shows it on a tenant entrypoint and on one without the sanitizer (`metrics` or Traefik's own).
4. The deployed-Traefik tests cover each row over HTTP/1.1, HTTP/2 and plain HTTP, with the controls, and they fail on the official `traefik:v3.7.17` image.
5. `docs/render-artifacts/edge-headers.md` records Render's answers and bex's in a section of their own. The ADR018 edge-headers row (`docs/ADR018/services-lifecycle.md`) says bex answers them, and lists only the differences t001's capture found that the server layer cannot match without breaking DoD 3, each with an owner (amended 2026-12-24, below). `docs/ADR022-tenant-isolation.md` records why the tenant edge runs a bex build, what the patches change and how a Traefik or Go bump carries them.

## Findings from triage (2026-12-24, `fbf425911f`)

**The premise holds on `origin/main`.** No commit since the note was filed changes what Go answers before Traefik's handlers.

- On the pinned image `traefik:v3.7.17@sha256:30ff6249…`, run locally with a TLS entrypoint in front of `traefik/whoami`, `curl` 8.5.0 reads the note's table. `/%zz`, `/50%off`, `/%e` and `/100%` over HTTP/2 end in `curl: (92) HTTP/2 stream 1 was not closed cleanly: PROTOCOL_ERROR (err 1)`. Over HTTP/1.1 they get `400`, `text/plain; charset=utf-8`, 15 bytes. `OPTIONS *` gets `200` with only `content-length: 0` and `date` on both protocols, and the backend never sees it. `/?q=%zz` and `/%25zz` reach the backend on both.
- No stock setting changes it. `traefik --help` on that image lists these `entrypoints.<name>.http.*` options: `aliasheadersstrategy`, `encodedcharacters.*`, `encodequerysemicolons`, `maxheaderbytes`, `maxheadervaluecount`, `middlewares`, `redirections.*`, `sanitizepath`, `tls.*` and `underscoreheadersstrategy`. None of them reaches `Server.DisableGeneralOptionsHandler` or a target that fails to parse.
- The binary is built with `go1.27.3`, `-trimpath`, `CGO_ENABLED=0`, from `vcs.revision=04e8ccf84ada1dcb450cec06554fe27812903134` (`go version -m`). Its HTTP/2 server is the standard library's own `net/http/internal/http2`. The `golang.org/x/net/http2` (v0.62.0) it links is the client side only: `Framer`, `ClientConn`, `Transport` and `hpack`, and no `(*serverConn)`. So one patched Go `net/http` covers all three rows, and no `x/net` fork is needed.
- The three places in Go 1.27's `net/http`, as the note found them. A `:path` that `url.ParseRequestURI` refuses is a stream error with `InvalidReason: "bad_path"` (`internal/httpcommon/httpcommon.go`, around line 606). An HTTP/1.1 request line that fails there (`request.go`, `readRequest`) is answered with `const publicErr = "400 Bad Request"` in `(*conn).serve`, and the connection closes. `serverHandler.ServeHTTP` swaps in `globalOptionsHandler` for `OPTIONS *` unless `DisableGeneralOptionsHandler` is set, and Traefik never sets it.
- The sanitizer cannot answer any of these, because it never sees them. It is `deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go`, with `ServeHTTP` at `:251`, `edgeRefusal` at `:346`, `badRequestBody` at `:492` and `frontRefusal` at `:501`, on the `web` and `websecure` entrypoints (`traefik.values.yaml:102`, `:111`). The `ssh` and `metrics` entrypoints do not carry it.
- bex already builds patched upstream images this way. `deploy/hydra/` (`UPSTREAM`, `patches/0001-…patch`, `Dockerfile`, `.github/workflows/hydra-image.yml`) builds on one runner per architecture, then merges, signs and attests the index into `ghcr.io/bex-co/bex-operator`. `deploy/cnpg-operator/` and `deploy/hcloud-csi/` follow the same pattern.
- These places read the Traefik pin today. `traefik.values.yaml:145-148` holds the tag. `edgeTraefikImage` (`lego/operator/internal/controller/edge_compression_traefik_test.go:43`) must equal it, as `edge_compression_test.go:93` checks. `scripts/test_edge_websocket.py:96-97` builds `docker.io/traefik:` plus the tag, and honors `BEX_TRAEFIK_IMAGE`. `scripts/mock-cluster.sh` runs the image the values pin. `.github/workflows/backend-test.yml` and `s3-contract.yml` trigger on the values file.

**Why a build, and not a divergence awaiting sign-off.** The note offered both: (a) a layer of bex's own that reads the request before Go's parser, or (b) recording the three rows as a divergence and parking on the user. ADR008 says optional decisions never block parity, and (a) reaches Render's answers in every workspace. It also follows a pattern bex already runs in production. So (a) is the parity-sufficient choice, and it is more than an hour across several tasks.

**Choices the worker makes, and reports under `decisions:`.**

- **Where the answer is made.** It can come from the patched server itself, which writes Cloudflare's bytes, or from the sanitizer, which would receive the request marked. Start from the patched server. It never hands a target Go cannot parse to Traefik's routing, its `sanitizePath` or any backend, on any entrypoint, which is the safety line DoD 3 holds. And Render's `400` and `520` answers carry no `rndr-id`, so Render's request logs never record them either. Take the sanitizer route only if t001 shows an answer the server layer cannot give, such as a header only the sanitizer knows. Record which route was taken, and why.
- **The `520`'s ray.** A real `cf-ray` on the `520` needs one minted in the shape the sanitizer mints (16 hex, `-FRA`). The patched server mints it the same way, or the `520` takes the sanitizer route.
- **The image's name and tag.** Put the build in the `ghcr.io/bex-co/bex-operator` package beside Hydra's, with a tag that still reads as `v3.7.17` to the chart's version check. Chart 41.0.0 reads the part before `@`; check that it renders.

**Not tasked here.**

- w8-routine/498's divergences (5)–(8) stay with [w8-routine/498](../../blocked/498.md) and the user's decision: the `/../` cleaning, `CONNECT`'s `501`, `TRACE`'s reason phrase, and a static site's 257-field `vary`. Once this build exists, `/unblock w8-routine` can send (6) and (7) to it. This milestone does not take them.
- Custom domains and sandbox public URLs go through the same entrypoints and the same server. t005 reads one sandbox URL only if a disposable sandbox fits the walk's $1 limit. Otherwise t006 notes it as unread.
- A static-site path of 950 bytes or more is [w8-routine/500](../../blocked/500.md).

## Decisions and findings (2026-12-24, worker)

- **The answer is made in the patched server.** t001 found that Render answers a cut-short escape (`/100%`) only after Cloudflare's other refusals (`TRACE`, `PURGE`, a method with a lowercase letter, a NUL, a climb, a `CDN-Loop` past 16, 257 header fields). Only the sanitizer could give that order, and it would need Go to hand an unparsable target to Traefik's router and every entrypoint's backends, which DoD 3 rules out. So the server answers first, and the order is ADR018 divergence (9), owned by [w8-routine/501](../../blocked/501.md).
- **DoD 5 is amended** for that reason. "Lists no new divergence" held only before t001's capture. The row now lists (9) and (10) (a static site's plain-HTTP cache status, which the server cannot know) under [w8-routine/501](../../blocked/501.md), and (11) (the `520`'s reason phrase, Go's `status code 520`) under [w8-routine/502](../../502.md), as unsigned divergences with owners.
- **Every `*` target** gets the `400` page, `GET *` and `HEAD *` included, as Render's hosts answer them. `PRI *` is left to Go for the HTTP/2 preface.
- **The image** lives in `ghcr.io/bex-co/bex-operator`, published as `traefik-3.7.17-bex.1-<sha>` and pinned as `registry`, `repository` and `tag: v3.7.17@<index digest>`, which chart 41.0.0's version check reads as `v3.7.17`.
- **Argo follows `main`** for the Traefik values (`deploy/gitops/base/traefik.yaml`), so production's tenant Traefik rolls onto the build once Argo syncs the pin commit, ahead of the next platform pin.

## Parked — 2026-12-25

The build shipped in `19b96abfe9` and its pin in `f6c8d24b0b`. Argo syncs the Traefik values from `main`, so production's tenant edge rolled onto the build within minutes. An unknown host read from outside at 00:55 UTC 2026-12-25 already answers as Render's hosts do: `https://<unknown>.onbex.co/%zz`, `/50%off` and `OPTIONS *` get the 155-byte `400` page with `cf-ray: -` over HTTP/2 and HTTP/1.1, `/100%` and `/%e` the `520` with a minted `cf-ray`, and `http://…/100%` the plain-text `400` with `cf-cache-status: DYNAMIC`. Before the roll, at 00:53 UTC, the same `/%zz` reset over HTTP/2. This host has no `HCLOUD_TOKEN`, so `scripts/ops/fetch-app-kubeconfig.sh` fails and the Traefik pods' images were not read. t005 waits, as planned, for a platform pin that carries `f6c8d24b0b`. It then walks the fixtures, reads the pods' images if a kubeconfig is at hand, and goes on to t006 and t009.

## Unblocked — 2026-12-25

- **Affected:** w8-routine/m993/t005, t006, t009.
- **Source:** verified evidence. Production's pin `4bfa55e7c815` (`chore(deploy): pin platform images to 4bfa55e7c815`, `4ba1b7dc61`, 01:18 UTC) carries `f6c8d24b0b`: `git merge-base --is-ancestor f6c8d24b0b 4bfa55e7c815` exits 0. The gate is cleared, and no user decision was needed.
- **Since the park:** [w8-routine/501](../../blocked/501.md) shipped the build's patch `0004` (`84458a8e9d`) and pinned `traefik-3.7.17-bex.2-84458a8e9d34` (`217401d5b1`, `tag: v3.7.17@sha256:68e8ed67…`). Argo applies the Traefik values from `main`, so the walk reads the `bex.2` build. Patch `0004` changes only where a cut-short escape falls among Cloudflare's other refusals, which t001's rows and the controls do not send.
- **Next:** t005 walks DoD 1 to 3 on a disposable Free static site and web service in `bex-canary` as the QA user, deletes both and checks `404`. Then t006 re-reads Render's hosts and t009 closes the milestone.

## Walked on production — 2026-12-25

The definition of done holds.

1. **DoD 1** holds on production pin `4bfa55e7c815`, in `bex-canary` as the QA user, on the static site `qa-20261225-m993-stat` (`srv-dcmufdg45n1s738hee40`, disposable) and the web service `qa-20261225-m993-web` (`srv-dcmufdo45n1s738hee60`, disposable). Both were Free, lived about 6 minutes and cost $0, and both now answer `404`. Every row and control answered as Render's column over HTTP/2, HTTP/1.1 and `http://`, and the request log held only the controls ([t005](done/t005.md)).
2. **DoD 2.** No kubeconfig was at hand (`HCLOUD_TOKEN` is absent here), so the pods' image was read from the values Argo applies from `main`. They pin `traefik-3.7.17-bex.2-84458a8e9d34`, w8-routine/501's build on top of this milestone's patches. The answers themselves are the build's: the stock image resets `/%zz` over HTTP/2 and answers `OPTIONS *` with `200`. `traefik-image.yml`, `deploy/traefik/` and the Dockerfile's checks shipped in t002 and t004.
3. **DoD 3 and 4** are t003's and t008's deployed-build tests.
4. **DoD 5.** The ledger and ADR018's edge-headers row now record the walk. They also record t006's one new difference, `Connection: keep-alive` and the HTTP/1.0 status line, as divergence (12), owned by [w8-routine/508](../../508.md).

**For `/unblock w8-routine` on w8-routine/498's (6) and (7).** This was not taken here. The build puts both within reach of seams its patches already use:

- **(6) `CONNECT`'s `501`.** Traefik's `denyConnect` is a handler, and Go's `serverHandler.ServeHTTP` runs before it. Patch `0003` answers `*` targets at that seam, so a patch there could give `CONNECT` Cloudflare's answers: `error code: 1045` over HTTP/1.1 and the `400` page over HTTP/2.
- **(7) `TRACE`'s reason phrase.** Patch `0004` already carries Cloudflare's `405 Not Allowed` page and the order of its refusals. Writing `405 Not Allowed` on the status line needs a reason-phrase table in `writeStatusLine`, which [w8-routine/502](../../502.md) needs for `520 <none>` and w8-routine/508 for the HTTP/1.0 status line, so one patch could serve all three.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/499](../499.md) on 2026-12-24 by `/loopx w8-routine`. Routine `cli-qa` sweep 9626 filed it the same day, on production pin `5582f3d1acad`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) for the edge's own answers ([edge-headers.md](../../../../docs/render-artifacts/edge-headers.md), ADR018's edge-headers row in [services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md)). Every tenant host has them: web services, static sites, custom domains and sandbox URLs.
- **Expected outcome:** a link with a stray `%`, such as `https://<site>.onbex.co/sale-20%-off.html`, gets an ordinary `400` page in every browser, as on Render, instead of a protocol error with no page. `OPTIONS *` no longer answers `200`.
- **Why now:** sibling w8-routine/498 shipped every refusal the sanitizer can make (`684d63573b`). These three are the edge rows left that only a layer ahead of Go's parser can answer, and every HTTP/2 client meets the reset today. Render parity is included because the change alters what every tenant host answers in every workspace. No REST, GraphQL, MCP or dashboard verb exposes the edge, on bex or on Render.
