# w37 · m1148 — A web service's upload is held at the edge until it is whole, and cut after 15 seconds of silence, as on Render

**Worker:** worker37 **Goal:** a client uploading to a web service meets Render's edge on bex. The app receives the request only once the whole body has arrived. A client that sends nothing for 15 seconds, mid-headers or mid-body, loses the connection with no answer. A steady upload is not cut at 6,000 seconds: Render's edge passed on one that took 6,235. Today bex streams the body to the app as it arrives, keeps a silent upload open for up to an hour, and ends every request at 6,000 seconds. **Status:** todo

## Tasks (in order)

| id                | title                                                                | est   | depends_on       |
| ----------------- | -------------------------------------------------------------------- | ----- | ---------------- |
| [t001](t001.md) | Measure the rest of Render's upload edge that the build needs        | 1h    | —                |
| [t002](t002.md) | The tenant edge cuts a request whose client is silent for 15 seconds | 1h30m | t001             |
| [t003](t003.md) | The tenant edge holds a request until its body is whole              | 2h    | t001             |
| [t004](t004.md) | Live check in `bex-canary`                                           | 30m   | t002, t003       |
| [t005](t005.md) | Simplify                                                             | 20m   | t002, t003       |
| [t006](t006.md) | Test coverage                                                        | 45m   | t002, t003       |
| [t007](t007.md) | Closeout                                                             | 10m   | t004, t005, t006 |

Total: **7 tasks, ~6h15m** (t001's 3-hour Render run in the background).

## Definition of done

1. On production, w37/001's probe ([slow-uploads.md § Method](../../../docs/render-artifacts/slow-uploads.md#method)) against a disposable Free web service in `bex-canary` gives Render's answers:
   - Silences of 8, 12 and 14 seconds pass, and the app then answers 200 with every byte.
   - A silence of 16 seconds or more ends an HTTP/1.1 connection 15 seconds after the client's last byte, with no HTTP answer. The same holds with half a header block sent, with the headers sent and no body, and mid-body.
   - Over HTTP/2 the stream fails, and the client never gets a status.
   - The app never sees a request whose body did not arrive whole: its byte count stays 0 for the 1 KiB/5 s trickle until the last byte, and for a client that stops early.
2. A steady trickle that never pauses 15 seconds is not cut at 6,000 seconds, because Render's edge passed on a 6,235-second upload whole ([slow-uploads.md § The long trickle](../../../docs/render-artifacts/slow-uploads.md#the-long-trickle)). The whole-request read budget becomes the cut t001 measures on Render or, if it finds none, at least t001's longest trickle. A WebSocket keeps no deadline, as [ADR022](../../../docs/ADR022-tenant-isolation.md#a-websocket-carries-no-read-deadline-w6m639-2026-11-25) records, and the wait for an app's answer keeps its 100 minutes.
3. Each behavior ships with a test that fails with it reverted, beside `scripts/test_edge_websocket.py`'s guard for the pinned Traefik image.
4. The `Request duration / upload timeout` row of [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md#services--lifecycle) records the live result in place of its unsigned divergence, and `python3 scripts/adr018-owners.py` passes.

## Source + Goal linkage

- **Source:** [w37/001](../done/001.md)'s paired measurement on 2026-12-26 ([docs/render-artifacts/slow-uploads.md](../../../docs/render-artifacts/slow-uploads.md)). Free web services ran on Render and on bex, and the same client uploaded to both.
  - On Render, the edge (Cloudflare, POP SJC) held every body until it was whole. The origin saw nothing of a 64 MiB body still being sent, nor of a 1 KiB/5 s trickle. It cut the client 15.00–15.07 seconds after its last byte, eight times over HTTP/1.1, headers included. HTTP/2 failed the same way at gaps of 16 seconds or more.
  - A 1 KiB/5 s trickle took 6,235 seconds on Render, past bex's 6,000-second whole-request read deadline, and reached the origin whole with a 200.
  - bex passed each byte to the app as it arrived, and held silences of 60 and 300 seconds. Its trickle was cut at 3,127.8 seconds by an edge roll, which [w37/061](../061.md) fixes.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). This is the tenant edge every web service's `*.onbex.co` host and custom domain goes through.
- **Expected outcome:** an app written for Render's edge behaves the same on bex.
  - A Gunicorn sync worker, whose 30-second default timeout ends a worker stuck reading a slow body, never sees a slow client, because the edge hands it the body whole.
  - A client that stalls loses its upload in 15 seconds, as on Render, instead of holding an app connection for up to an hour.
- **Why now:** this was the last unmeasured part of the read budget that w4/853 put to the user. The measurement shows a build is needed, not a sign-off.
- **Render parity task omitted:** the change is at the tenant edge, which no REST, GraphQL, MCP or dashboard surface exposes. t004 checks the live edge against Render's measured answers instead.
