# w37 · m1148 — A web service's upload is held at the edge until it is whole, and cut after 15 seconds of silence, as on Render

**Worker:** worker37 **Goal:** a client uploading to a web service meets Render's edge on bex. The app receives the request only once the whole body has arrived. A client that sends nothing for 15 seconds, mid-headers or mid-body, loses the connection with no answer. A steady upload is not cut at 6,000 seconds: Render's edge passed on one that took 6,235. Today bex streams the body to the app as it arrives, keeps a silent upload open for up to an hour, and ends every request at 6,000 seconds. **Status:** blocked (t001, t002, t003, t005, t006 done; t004's live check passed the definition of done's first item on production, and a 6,695.1 s trickle passed its second on 2027-01-02, run by [w37/m1149](../m1149/README.md); left: t004's record and t007)

## Tasks (in order)

| id                | title                                                                | est   | depends_on       |
| ----------------- | -------------------------------------------------------------------- | ----- | ---------------- |
| [t001](done/t001.md) | Measure the rest of Render's upload edge that the build needs — **DONE** | 1h    | —                |
| [t002](done/t002.md) | The tenant edge cuts a request whose client is silent for 15 seconds — **DONE** | 1h30m | t001             |
| [t003](done/t003.md) | The tenant edge holds a request until its body is whole — **DONE** | 2h    | t001             |
| [t004](t004.md) | Live check in `bex-canary`                                           | 30m   | t002, t003       |
| [t005](done/t005.md) | Simplify — **DONE** | 20m   | t002, t003       |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m   | t002, t003       |
| [t007](t007.md) | Closeout                                                             | 10m   | t004, t005, t006 |

Total: **7 tasks, ~6h15m** (t001's 3-hour Render run in the background).

## The limits t002 and t003 take (t001, 2026-12-26)

Measured on Render's edge ([slow-uploads.md § What the build copies](../../../../docs/render-artifacts/slow-uploads.md#what-the-build-copies-w37m1148)), with the choice the evidence did not settle marked:

- **The headers:** 15 s in all, from the end of the TLS handshake. A byte every 5 s was cut at 14.98 s and 14.97 s, with no answer. bex sets Go's `ReadHeaderTimeout` to 15 s on `web` and `websecure` (`readHeaderTimeout`).
- **The body:** 15 s for each silence, at any stage: after `100 Continue`, in a chunked body, over HTTP/2. A body that keeps coming is not cut: a 1 KiB/5 s trickle passed after 10,827 s. bex sets `readGapTimeout` to 15 s. The whole-request `readTimeout` becomes 10,800 s, the longest trickle measured, as Render cut none.
- **The cut:** over HTTP/1.1, no status line and an orderly TLS close (`close_notify`) about 15.0 s after the last byte. Over HTTP/2, `RST_STREAM` with `PROTOCOL_ERROR` 15.01 s after the last `DATA`, no `HEADERS`, and no `GOAWAY`: the connection serves on.
- **The hold:** every body is held until it is whole. 128 MiB to 5,000 MiB at full speed reached the origin 0.06–0.14 s after the client's last byte. A chunked body and one with no length over HTTP/2 reach the origin with `Content-Length`. `Expect: 100-continue` is answered by the edge at once and never reaches the origin.
- **The largest body:** 5,242,880,000 B (5,000 MiB) passed, and 5,242,880,001 B got Cloudflare's 167-byte `413 Payload Too Large` page 0.37 s after the last byte, never at once from the declared length. Render documents no limit.
- **The room (a bex choice, bounded as the dispatch required):** an edge pod holds at most 256 MiB of bodies in memory (8 MiB of one body) and 2 GiB on its 3 GiB scratch volume, and a workspace at most a quarter of each. A body past its workspace's share or the pod's room goes on to its app with what is held and the rest as it arrives, as before the hold. The platform nodes had 14.5–28.7 GiB of disk free on 2026-12-26, and the kubelet evicts below 10%.

## Definition of done

1. On production, w37/001's probe ([slow-uploads.md § Method](../../../../docs/render-artifacts/slow-uploads.md#method)) against a disposable Free web service in `bex-canary` gives Render's answers:
   - Silences of 8, 12 and 14 seconds pass, and the app then answers 200 with every byte.
   - A silence of 16 seconds or more ends an HTTP/1.1 connection 15 seconds after the client's last byte, with no HTTP answer. The same holds with half a header block sent, with the headers sent and no body, and mid-body.
   - Over HTTP/2 the stream fails, and the client never gets a status.
   - The app never sees a request whose body did not arrive whole: its byte count stays 0 for the 1 KiB/5 s trickle until the last byte, and for a client that stops early.
2. A steady trickle that never pauses 15 seconds is not cut at 6,000 seconds, because Render's edge passed on a 6,235-second upload whole ([slow-uploads.md § The long trickle](../../../../docs/render-artifacts/slow-uploads.md#the-long-trickle)). The whole-request read budget becomes the cut t001 measures on Render or, if it finds none, at least t001's longest trickle. A WebSocket keeps no deadline, as [ADR022](../../../../docs/ADR022-tenant-isolation.md#a-websocket-carries-no-read-deadline-w6m639-2026-11-25) records, and the wait for an app's answer keeps its 100 minutes.
3. Each behavior ships with a test that fails with it reverted, beside `scripts/test_edge_websocket.py`'s guard for the pinned Traefik image.
4. The `Request duration / upload timeout` row of [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md#services--lifecycle) records the live result in place of its unsigned divergence, and `python3 scripts/adr018-owners.py` passes.

## Source + Goal linkage

- **Source:** [w37/001](../../done/001.md)'s paired measurement on 2026-12-26 ([docs/render-artifacts/slow-uploads.md](../../../../docs/render-artifacts/slow-uploads.md)). Free web services ran on Render and on bex, and the same client uploaded to both.
  - On Render, the edge (Cloudflare, POP SJC) held every body until it was whole. The origin saw nothing of a 64 MiB body still being sent, nor of a 1 KiB/5 s trickle. It cut the client 15.00–15.07 seconds after its last byte, eight times over HTTP/1.1, headers included. HTTP/2 failed the same way at gaps of 16 seconds or more.
  - A 1 KiB/5 s trickle took 6,235 seconds on Render, past bex's 6,000-second whole-request read deadline, and reached the origin whole with a 200.
  - bex passed each byte to the app as it arrived, and held silences of 60 and 300 seconds. Its trickle was cut at 3,127.8 seconds by an edge roll, which [w37/m1149](../m1149/README.md) fixes.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). This is the tenant edge every web service's `*.onbex.co` host and custom domain goes through.
- **Expected outcome:** an app written for Render's edge behaves the same on bex.
  - A Gunicorn sync worker, whose 30-second default timeout ends a worker stuck reading a slow body, never sees a slow client, because the edge hands it the body whole.
  - A client that stalls loses its upload in 15 seconds, as on Render, instead of holding an app connection for up to an hour.
- **Why now:** this was the last unmeasured part of the read budget that w4/853 put to the user. The measurement shows a build is needed, not a sign-off.
- **Render parity task omitted:** the change is at the tenant edge, which no REST, GraphQL, MCP or dashboard surface exposes. t004 checks the live edge against Render's measured answers instead.

## Unblocked 2026-12-26

- **Affected:** w37/m1148/t004, then w37/m1148/t007.
- **Source:** verified evidence. Production's newest rolled pin, `774949a27ce0` (`chore(deploy)` at 16:01Z), carries `138b5afdcb` (`git merge-base --is-ancestor` succeeds), so the operator's `workspace` field for each route's share of the hold is live.
- **Next:** rerun t004's 1 KiB/5 s trickle of at least 6,600 s in `bex-canary` as the QA user, in a stretch with no edge roll due (the deploy queue, the next pin's six-hour mark and `kubectl -n traefik get rs` checked before and after), confirm the fixture's redirect Middleware names its workspace, then close the milestone (t007). If an edge roll cuts the trickle again, park on [w37/m1149](../m1149/README.md).

## Parked again 2026-12-26: a second edge roll cut the rerun

- **Checked before the run.** No deploy was queued, and the newest pin, `774949a27ce0` (16:01Z), puts the next push deploy no earlier than 22:01Z; a pin rolls no edge pod anyway. A tenant Traefik change was due, w8-routine/529's bex.18 in a teammate's clone, so the run waited for it: it landed at 19:18Z and its pods started at 19:21:57Z. No other edge change was pending in any clone when the trickle started.
- **Fixture.** Free web service `srv-dco17009uhjc73bt7rkg` (disposable), `qa-20261226-ba0347-m1148-upload`, in `bex-canary`, with the image, Docker Command and recording script that [slow-uploads.md § Method](../../../../docs/render-artifacts/slow-uploads.md#method) describes, created 19:20:32Z and deleted 20:40:31Z after 80 minutes; `404` afterwards. $0 at list price. Its redirect Middleware reads `{"httpsRedirect":true,"workspace":"tea-daif693dqjvc73e7as3g"}`, so its share of the hold is its workspace's. The QA user's run key `qa-20261226-ba0347-w37-m1148` was revoked (`204`) and the session logged out.
- **The rerun.** 1 KiB every 5 s from 19:23:57Z, `Content-Length` 1,352,704 B, sized to end at 6,600 s, with `GET /status` every 60 s on its own connection. It was ended at 4,520.16 s (20:39:17Z) by an EOF with no answer, 926,720 B sent, 0.16 s after its last byte. The app saw none of it: all 77 polls showed no record of the request, and the instance never restarted.
- **The cause.** w8-routine/530's `the tenant Traefik runs bex.19` (`6a23a36a77`, committed 20:21:53Z after its build landed at 19:57Z) rolled the edge. The new pods started at 20:37:59Z and were Ready by 20:38:10Z, and the old pods were stopped from 20:38:07Z. Their 60 s `preStop` and 10 s HTTP drain end at 20:39:17Z, the cut. That is [w37/m1149](../m1149/README.md)'s drain again, not the 10,800 s budget, which the new pods' flags carry.
- **Gate.** The edge rolled at 14:50Z, 15:31Z, 19:21Z and 20:37Z on 2026-12-26, so a 6,600 s stretch with no roll cannot be planned while the edge keeps changing. Rerun t004's trickle once [w37/m1149](../m1149/README.md) lets an edge roll finish an upload in flight, then close with t007.

## The second item was shown 2027-01-02

[w37/m1149/t006](../m1149/t006.md)'s live run sent a 1 KiB/5 s trickle of 1,372,160 B to a Free web service in `bex-canary`. It got its `200` at 6,695.1 s, past 6,000 s and the 6,600 s asked here, and the app saw nothing of it until it was whole, then every byte ([slow-uploads.md § Past 6,000 seconds, and across an edge roll](../../../../docs/render-artifacts/slow-uploads.md#past-6000-seconds-and-across-an-edge-roll-w37m1149-2027-01-02)). Production's edge also lets an upload in flight at a roll go on since that day. So nothing holds t004 any more: its worker records this and closes with t007.
