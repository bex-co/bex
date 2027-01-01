# w8-routine · m1006 — A page that names its assets in a `Link` header gets `103 Early Hints`, as on Render

**Worker:** worker8 **Goal:** a browser starts on a page's CSS, scripts and fonts while the app is still answering, for every service whose app sends a preload `Link`, as Render's edge lets it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The open rules of Render's Early Hints are read and recorded — **DONE** | 45m | — |
| [t002](done/t002.md) | The tenant edge remembers a path's hints and sends them in a `103` over HTTP/2 — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The answer after a `103` names `server-timing: earlyhints` where Render's does — **DONE** | 30m | t002 |
| [t004](done/t004.md) | The edge build ships, and production is walked beside Render — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

On production, over HTTP/2, against a disposable Free web service whose `GET /` sends `Link: </a.css>; rel=preload; as=style`:

- the second `curl --http2 -D - https://<service>.onbex.co/` reads `HTTP/2 103` with `link: </a.css>; as=style; rel=preload`, then `HTTP/2 200` with `server-timing: earlyhints`;
- the first one, one over HTTP/1.1, a `POST`, and a path that never sent such a header read no `103`;
- a service that takes 1.5 s to answer has its `103` on the client within 100 ms of a round trip;
- no `103` reaches a source the service's inbound IP rules refuse, a suspended service's visitor, or a request for another host.

## Repro

Released `bex` v0.12.0 (Render CLI v2.46.1), production pin `6a7307d2dd9f`, workspace `bex-canary`, human device login, 2027-01-01 07:03–07:25 UTC, `curl` 8.5.0.

```bash
bex services create --type web_service --plan free --runtime <ruby|node> --name qa-hints … --confirm   # any app that sends Link
curl -s --http2 -o /dev/null -D - https://qa-hints.onbex.co/    # twice
```

Two apps on bex: a public Rails 7.1 app built from its own `render.yaml`, whose layout tags make Rails send the header, and a small Node service that answers after 1.5 s. Seven `GET`s read `HTTP/2 200` with the app's `link`, and never a `103`.

The same Rails app on Render's Free plan, three `GET`s in a row:

```text
HTTP/2 103
link: </assets/application-….css>; as=style; nopush; rel=preload, </assets/application-….js>; as=script; nopush; rel=preload

HTTP/2 200
link: </assets/application-….css>; rel=preload; as=style; nopush,</assets/application-….js>; rel=preload; as=script; nopush
…
alt-svc: h3=":443"; ma=86400
server-timing: earlyhints
```

Its `103` came 30, 21 and 19 ms after the request and the `200` after 90, 104 and 164 ms, for a page the app renders in 3 ms.

## Render's rules, read on `httpbin-1.onrender.com`

`/response-headers?Link=…`, 27 `GET`s, one `HEAD` and one `POST`, 07:07–07:21 UTC. This is Cloudflare's Early Hints ([its page](https://developers.cloudflare.com/cache/advanced-configuration/early-hints/)), on for the whole of `onrender.com`; Render's docs do not name it.

| Request | Render |
| --- | --- |
| the first `GET` of a path whose answer carries the header | `200` alone |
| the next ones, with the same or another query string | `103`, then `200` with `server-timing: earlyhints` |
| one whose answer carries no `Link` any more | the last answer's hints once more, then none |
| 6 min 26 s after the last answer, with nothing in between | still the `103` |
| `HEAD` | `103`, then `200` |
| `POST` | none, and its `Link` is not remembered |
| HTTP/1.1 | none, and no `server-timing` |
| `application/json` as well as `text/html` | `103` |
| `rel=preload`, `preconnect`, `prefetch` | passed on |
| `rel=modulepreload`, `dns-prefetch`, `canonical`, `next`, `"preload stylesheet"` | left out; with nothing left, no `103` |
| several `Link` fields, or several links in one | one `link` field, joined with `, ` |
| each link's parameters | sorted by name and without quotes: `</b.woff2>; as=font; crossorigin; rel=preload` |
| an app that sends `Server-Timing: db;dur=5` itself | `server-timing: db;dur=5, earlyhints`, in the app field's place |

## Cause

Nothing at bex's edge sends an interim answer of its own. Go patch `0008` (`deploy/traefik/patches/`, [edge-headers.md § An app's interim answers](../../../../docs/render-artifacts/edge-headers.md#an-apps-interim-answers-w8-routine513)) stops the app's, as Render's edge does, and no record mentions the ones Cloudflare makes.

## Who meets it

- Rails sends the header from `stylesheet_link_tag` and `javascript_include_tag` by default since 6.1 (`config.action_view.preload_links_header`). Other frameworks have it built in or as an option.
- Chrome and Edge act on a `103` of a page load; other clients ignore it. Nothing breaks without it: a page loads later by about the time the app takes to answer, which on a Free instance is often several hundred milliseconds.

## Source + Goal linkage

- **Source:** routine `cli-qa` sweep `b5e2`, 2027-01-01: a public repository's service built on bex with its own settings and compared with the one Render runs. Searched `.pm` (open, blocked and done), `docs/` and `deploy/` for `Early Hints`, `earlyhints` and `103`: [w8-routine/502](../502.md) and [w8-routine/513](../513.md) only, neither about the edge's own.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** pages of a service that sends preload links start loading their assets one app response earlier, with no change by the customer.
- **Why now:** it is one of the few edge differences left that a visitor can feel, and the edge build that would carry it is maintained here. Minor, parity.
- **Render parity task:** included, since every visitor of a service gets it. No REST, GraphQL, MCP or dashboard field is involved on either side.
