# w7 · m1027 — A slow request that wakes a free web service is held through the spin-up and served, as on Render

**Worker:** worker7 **Goal:** a non-browser request that wakes a spun-down Free web service gets the app's own answer however long the app takes (up to w8-routine/329's 100-minute bound), never the activator's `502 {"error":"bad gateway"}` 12–33 seconds after the wake. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Reproduce on production and name the hop that cuts the held request](t001.md) | 1h | — |
| t002 | [Fix the writer or hop so a held request survives the wake](t002.md) | 1h30m | t001 |
| t003 | [A regression test at that hop](t003.md) | 45m | t002 |
| t004 | [Production: five slow wake requests all answer 200](t004.md) | 30m | t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 30m | t005 |
| t008 | [Closeout](t008.md) | 10m | t007 |

Total: **8 tasks, ~5h15m**.

## Definition of done

1. Five fresh production runs of [w8-routine/330](../../w8-routine/done/330.md)'s method (a disposable free whoami web service in `bex-canary`, hibernated, then one `curl -sS -m 400 -D - https://<svc>.onbex.co/?wait=130s`) all answer 200 with whoami's echo; a 10 s and a 60 s wait answer 200 too.
2. Unchanged: a browser still gets the loading page; suspended, maintenance and first-deploy answers are as before; w8-routine/178's 90 s wake bound and w8-routine/329's 100-minute response-header bound hold.
3. A regression test at the hop t001 names fails before t002's fix and passes after.
4. `docs/ADR018/services-lifecycle.md` records the evidence.

## Source + Goal linkage

- **Source:** [w8-routine/330](../../w8-routine/done/330.md) (`/qa-find-bugs-cli` sweep 1298, 2026-11-14; major), promoted here 2026-12-11 by `/pm-brainstorm` "one aspect of render parity for w7". It was blocked on production activator and operator logs plus the App's Service, EndpointSlice and Ingress history (the w8-routine/287 gate), or a mock-cluster reproduction. Production read access works from w7's checkout: on 2026-12-11 `scripts/fetch-app-kubeconfig.sh` succeeded and `kubectl auth can-i get apps.app.bex.co -A` answered yes.
- **Still open on `main` at `f299f25fa3`:** no change to the wake path since the note except w6/m485 (`b0bd8c550c`, 2026-11-18). That gave the activator a drain on its own SIGTERM so a release no longer drops a held request, which Traefik had answered with 502. Here, the activator itself answered (`x-render-routing: no-server`, the proxy `ErrorHandler` in `lego/operator/cmd/activator/hold.go`) with no release during the runs, so it is a different cut.
- **Render** (read 2026-12-11): [render.com/docs/free](https://render.com/docs/free), "A Free web service spins back up whenever it next receives an HTTP request or new WebSocket connection. This process takes about one minute." and "Render displays a loading page to connecting browsers while a service is spinning up"; Render's dashboard notice for free instances, "can delay requests by 50 seconds or more" (w8-routine/178).
- **Goal linkage:** ADR008 § Render parity first, on the free tier's cold path, which every Free web service hits; webhooks, bots and API clients lose the request today.
- **Expected outcome:** a slow first request after idle is served as on Render.
- **Why now:** a major bug in 4 of 5 runs whose gate has cleared.
- **Render parity included:** a tenant-facing edge answer; t005 checks it against Render and that the events surfaces are unchanged.

