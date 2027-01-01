# w4 · m687 — A web service gets the Cloudflare request headers a Render app gets, and a forged `CF-Connecting-IP` is refused 403 as on Render

**Worker:** worker4 **Goal:** an app moved from Render reads the client's address, country and request ray from the same `CF-*` headers on bex, and a public request that forges `CF-Connecting-IP` gets Render's `403 error code: 1000`. **Status:** blocked (t001–t003 and t005–t009 done; t004 records since 2027-01-01T07:53Z what a refusal would hit, and waits for 24 hours of it, `date gate: 2027-01-02T08:00Z`; then the refusal, then t010, see § Record — 2027-01-01)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's edge headers in `docs/render-artifacts/edge-headers.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | Set `CF-Connecting-IP`, `CF-Visitor`, `CF-Ray` and `CDN-Loop` on requests from a non-Cloudflare peer — **DONE** | 1h | t001 |
| [t003](done/t003.md) | `CF-IPCountry` from a country table — **DONE** | 2h | t002 |
| [t004](t004.md) | A forged `CF-Connecting-IP` from a non-Cloudflare peer answers 403 `error code: 1000` | 45m | t002 |
| [t005](done/t005.md) | Responses carry `cf-ray`, and an uncached web-service response `cf-cache-status: DYNAMIC` — **DONE** | 45m | t002 |
| [t006](done/t006.md) | Amend ADR022 and ADR018, then verify on production with a disposable echo service — **DONE** | 45m | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 25m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007, t008 |
| [t010](t010.md) | Closeout | 10m | t009 |

Total: **10 tasks, about 7h05m**.

## Definition of done

- A request from a non-Cloudflare peer reaches a web service with `CF-Connecting-IP` (the client), `CF-IPCountry`, `CF-Ray`, `CF-Visitor` and `CDN-Loop` in the shapes Render's app receives (`docs/render-artifacts/edge-headers.md`); a caller's values for them never reach the app.
- A public request carrying its own `CF-Connecting-IP` and no `CDN-Loop` from a non-Cloudflare peer gets `403` `text/plain` `error code: 1000`, byte for byte as on Render, which serves one that carries a `CDN-Loop` too (captured 2027-01-01).
- A request from a tenant's own Cloudflare proxy keeps Cloudflare's values, as today.
- Responses carry `cf-ray` equal to the request's ray, and an uncached web-service response reads `cf-cache-status: DYNAMIC`; `server: cloudflare` is sent or its absence is a signed-off ADR018 divergence.
- ADR022's table and a new ADR018 row record the contract, and a disposable echo service on a named production pin shows it.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6`, 2026-11-26 (the aspect: what Render publishes outside its API pins that bex's parity ledger never read — its docs pages, its pricing page, and the Cloudflare headers its docs tell apps to use), filed to w4 by `/pm them to w4 and ship`. Re-checked at `origin/main` `f32c8164fb` before filing: no open, blocked or done item on any workstream owns it. Item 1.
- **Render:** every Render host sits behind Cloudflare, and Render's docs tell apps to use what it adds: [uptime-best-practices](https://render.com/docs/uptime-best-practices) ("Render includes this header in the request it sends along to your service", for `CF-Ray`) and the [PocketBase article](https://render.com/articles/host-pocketbase-on-render) (`trustedProxy.headers = ["CF-Connecting-IP"]`). Live captures from `httpbin.onrender.com` on 2026-11-27 are in t001.
- **bex today:** `deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go`:88-95 removes every `CF-*` header from a non-Cloudflare peer (w8-routine/m123's "absent"), so a Render-configured app reads no client address, no country and no ray. Tenant hosts are DNS-only, not behind Cloudflare ([w21/126](../../../w21/blocked/126.md)).
- **Relation to w21/126:** that note waits for the user's decision on putting tenant hosts behind Cloudflare. This milestone does not wait for it: the plugin's trusted-Cloudflare-peer branch keeps Cloudflare's own values if that decision lands, and the parity rule says parity work is never parked on an optional decision.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): an app moved from Render keeps its rate limits, audit logs and geo logic.
- **Expected outcome:** a PocketBase (or any) app configured as Render's docs say sees each user's real address on bex, and a support request can quote a `cf-ray` both sides log.
- **Why now:** Render's own articles now point apps at `CF-Connecting-IP`; w8-routine/m123 chose "absent" without a live Render capture, which this milestone now has.
- **Render parity:** included: the edge contract is tenant-facing, though REST, GraphQL and MCP do not change.

## Record — 2026-11-27

- **Shipped:** `883f00c2ab` (the headers, the country table, the refusal, the answer headers, ADR022, the ADR018 row, w4/736 and w4/737 filed), then `e068a54afa` (the refusal of a forged `CF-Connecting-IP` turned off).
- **On production** (Argo CD applies the edge's values and plugin from `main`; the new edge served from about 03:20 UTC, the fix from 03:34 UTC), a disposable echo service in `bex-canary` received `CF-Connecting-IP` (the client), `CF-IPCountry: US`, `CF-Ray` (`-FRA`, the `Rndr-Id`'s hex), `CF-Visitor: {"scheme":"https"}` and `CDN-Loop: forged, cloudflare; loops=1` for a request that forged all five, and answered `server: cloudflare`, the same `cf-ray` and `cf-cache-status: DYNAMIC` (t006). Both fixtures were deleted.
- **Incident:** the refusal answered every request that a tenant's own Caddy on bex forwards, with Cloudflare's `CF-Connecting-IP`, to another bex service through the public edge. `beancount.io` (the `bex` workspace's `reverse-proxy-poc`) and `bex.co` answered `403 error code: 1000` from about 03:20 to 03:34 UTC, until `e068a54afa` rolled out. Every other part of the change stayed on.
- **Gate:** whether bex refuses a forged `CF-Connecting-IP` as Render does is the user's call (t004): keep replacing it and sign off ADR018's difference (4), or have the affected proxies drop the header first and let a worker restore the refusal. The rest of the definition of done holds on production.

## 解阻记录 2026-12-31（用户决定，`/unblock w4` D3）

涉及 t004、t010。

- **来源：** 用户选了“先改代理再拒绝”，即 § Record 2026-11-27 的 (b)。
- **采用与授权：** worker 可以修改并推送私有仓库 `bex-co/block-eden-mono` 里的 Caddyfile，只为不再转发 `CF-Connecting-IP`，不改其他内容；两个网站确认正常、访问日志确认不会误伤其他客户后，重新开启 `403 error code: 1000`。
- **理由与对标：** 2026-12-31 核实，带伪造 `CF-Connecting-IP` 的请求在 Render 得到 403，在 bex 会放行（bex 把值换成真实地址）。拒绝后两边一致，ADR018 的差异 (4) 可以删除。
- **剩余 gate：** 无。如果日志显示还有别的客户在转发这个头，先不要开启：把受影响的请求量和处理办法写进本节，再停放给用户。不要写客户的名称、ID 或域名。
- **worker 下一步：** t004 § 剩余步骤 2026-12-31，然后 t010。

## Record — 2027-01-01

- **Render refuses less than t001 recorded.** It answers `403` only when the request's first `CDN-Loop` line is missing or empty ([edge-headers.md](../../../../docs/render-artifacts/edge-headers.md#a-cf-connecting-ip-beside-a-cdn-loop)). A proxy that forwards every header carries Cloudflare's or bex's own `CDN-Loop`, and is served. The 2026-11-27 incident came from a refusal wider than Render's.
- **No proxy needs a change, and none was made.** The sites of § 解阻记录 2026-12-31 no longer pass through a Caddy, and every request they forward carries a `CDN-Loop`. Refusing every one, as planned, would also have hit another customer's service.
- **Shipped:** `9a86dbb56c` (the edge records such requests and refuses none), and `48493bd017` (an edge test the ship gate runs, which could not pass on Docker Desktop).
- **Gate:** 24 hours of that record, then t004 § 剩余步骤 2027-01-01.
