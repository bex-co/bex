# Slow uploads: Render's edge against bex's (w37/001, 2026-12-26)

Measured on 2026-12-26 for [w37/001](../../.pm/w37/done/001.md). One Free web service ran in a Render workspace that also holds real services (its ids left out) and the same service ran on bex in `bex-canary` (`srv-dcnlub007rvc73b53s00`, (disposable)). The same client uploaded to both. Both services were deleted afterwards, and each answered `404`. This settles the upload-phase limit that [ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md#services--lifecycle)'s `Request duration / upload timeout` row recorded as unmeasured.

## Method

- **The service.** The image is `docker.io/library/python:3.12-alpine`, Free plan, region `oregon` on both, with health check `/healthz`.
  - The Docker Command is `sh -c printenv SRV | base64 -d > /tmp/s.py && exec python3 -u /tmp/s.py`. It holds no `$` and no quote, so both platforms run it the same way ([docker-command.md](docker-command.md)). The script comes in the `SRV` variable, base64-encoded.
  - The script is a standard-library `ThreadingHTTPServer` with a socket timeout of 7,800 s, above the test window. `POST /upload?id=<id>` reads the body with `read1`, by `Content-Length` or chunked framing, and records for that id: when its headers arrived, every byte as it arrived, the last byte's time, and how the read ended (`complete`, or the `EOFError` of a cut). It answers 200 with the byte count and seconds only once the body is whole. `GET /status` returns every id's record and the process's start time, which shows any restart.
- **The client.** Python over TLS with ALPN `http/1.1`, one request per connection, `Content-Length` set, `Connection: close`.
  - Between sends it waits on the socket, and stops at the first application data or EOF, which counts as a cut. It logs the time from its headers, the bytes it has sent, and any status line.
  - A TLS 1.3 session ticket makes the socket readable with no data. A first draft read that as an answer and closed a 1 MiB control after 4 s, so the client tries a non-blocking read before it decides.
  - HTTP/2 checks used curl 8.5.0, `--http2 -T - -X POST`, fed by `head -c 1024 /dev/zero; sleep N; head -c 1024 /dev/zero`.
- **The edges.** Render's answers carried `server: cloudflare` and a `cf-ray` ending `-SJC`. bex's came from its own edge, with `cf-ray` ending `-FRA` ([edge-headers.md](edge-headers.md)).

## How the run was bounded

- Each silence probe on Render lasted at most 60 s. On bex, a silence lasted at most 300 s.
- The two large bodies on Render (8 and 64 MiB at full speed, then 1 KiB every 5 s) were stopped by the client after 85 s.
- The long trickle sent 1,024 B every 5 s (204.8 B/s), which stays below the 15 s silence that Render cuts. Its `Content-Length` of 1,277,952 B ends the body at 6,235 s, just past bex's 6,000 s whole-request read deadline ([ADR022](../ADR022-tenant-isolation.md#bounded-request-reading-at-the-tenant-edge-w8-routine207-2026-10-28)). The client then waits at most 300 s for an answer. If neither side cut, nothing was held open past about 6,535 s.
- A poller read `GET /status` every 60 s on its own connection, which also kept both Free instances awake.

## Results

### Controls

1 MiB at full speed: Render answered 200 in 0.24 s and 0.39 s (the origin read it in 0.054 s and 0.241 s), and bex answered 200 in 1.24 s (the origin read it in 1.059 s). Both origins received every byte.

### A client's silence

| Probe (HTTP/1.1 unless named) | Render | bex |
| --- | --- | --- |
| 1 KiB, then 8, 12 or 14 s of silence, then 1 KiB | 200, origin got 2,048 B in `0.0` s | not run |
| 1 KiB, then 16 s, 20 s or 60 s of silence (five runs) | closed 15.06–15.07 s after the last byte, no answer; the origin never saw the request | — |
| headers only, then 60 s | closed at 15.06 s, no answer; nothing reached the origin | — |
| 11 KiB at 1 KiB/s, then 60 s | closed at 25.01 s, 15.01 s after the last byte | — |
| half a header block, then 14 s, then the rest | 200 | — |
| half a header block, then 20 s | closed at 15.00 s, no answer | — |
| 1 KiB, then 300 s of silence, then 1 KiB | — | 200, the origin got 2,048 B, its read lasting 299.80 s |
| headers only, then 300 s, then 1 KiB | — | 200, 1,024 B in 299.80 s |
| half a header block, then 60 s, then the rest | — | 200 |
| HTTP/2: 1 KiB, then 12 or 14 s, then 1 KiB | 200 | 200 at 14 s |
| HTTP/2: 1 KiB, then 16, 20, 30 or 60 s, then 1 KiB | the stream failed (curl: `HTTP/2 stream 1 was not closed cleanly: PROTOCOL_ERROR`) when curl sent again, no status | 200 at 20 s and 60 s, the origin got 2,048 B (read lasting 59.73 s at 60 s) |

Render's edge ends a request whose client sends nothing for 15 s. That holds mid-headers, after the headers and mid-body. Over HTTP/1.1 it closes the connection without a status line. A 14 s silence passes. curl 8.5.0 reports the HTTP/2 failure only when it next sends, so when the stream ended is not measured. bex holds a silent request until the whole-request deadline, or until its edge load balancer drops a flow idle for an hour.

### What the app sees before the body is whole

- Render: nothing. During a 27 s trickle at 1 KiB/s, and while 8 MiB and 64 MiB bodies were still being sent, `GET /status` showed no record of the request. Uploads the client stopped never reached the origin at all. A body that arrived whole reached the origin at once: its read took `0.0` s after a 14 s silence. Render's edge holds back at least 64 MiB.
- bex: every byte as it arrives. During the long trickle the origin's count followed the client's (150,528 B read at 730 s of 153,600 B sent at 745 s).

### The long trickle

1,024 B every 5 s from 06:35:35Z, `Content-Length` 1,277,952, the same client on both hosts at once.

|  | Render | bex |
| --- | --- | --- |
| Client | sent every byte and got 200 at 6,235.26 s, 0.25 s after the last byte | cut at 3,127.8 s (07:27:43Z) with no answer, 641,024 B sent |
| Origin | saw nothing until 6,235 s, then read all 1,277,952 B in 0.124 s (`complete`) | had read each of the 641,024 B as it came, then an `EOFError` at 3,127.5 s |
| Instance | never restarted (start time unchanged for 6,546 s) | never restarted |

- **Render** kept a steady upload open for 6,235 s, past bex's 6,000 s whole-request read deadline, and passed it on whole. The upload phase did not seem to count against the 100 minutes Render documents for an answer. 6,235 s is a lower bound: the run stopped there.
- **bex's cut was an edge roll, not its deadline.** The production edge's Traefik ReplicaSet rolled at 07:26:30Z, when all three new pods started. Once they are Ready, an old pod sleeps 60 s in `preStop`, then its HTTP entrypoints drain for Traefik's default 10 s (`deploy/gitops/overlays/prod/values/traefik.values.yaml`; only the `ssh` entrypoint drains for an hour). That accounts for the cut 73 s after the roll began. The edge's ReplicaSets that day were created at 02:33Z, 03:14Z, 04:22Z, 05:19Z and 07:26Z. bex held the trickle for at least 3,127 s before the roll. Its 6,000 s whole-request deadline is the configured `readTimeout` that `scripts/gitops-validate.sh` checks and `scripts/test_edge_websocket.py` proves at 3 s. It was not reached live, and the run was not repeated to reach it.

## What the build copies (w37/m1148)

Measured on 2026-12-26 for [w37/m1148](../../.pm/w37/blocked/m1148/README.md)'s first task, with a second Free web service in the same Render workspace (`qa-20261226-m1148-upload`, (disposable), its ids left out), the same image, script and Docker Command as above. The script also records the framing headers the origin got. The client is the HTTP/1.1 one above, which now notes how the connection ended (`close_notify`, an end without it, or a reset), and a minimal HTTP/2 client that reads every frame while it waits, answering `SETTINGS` and `PING`. A poller read `GET /status` every 60 s.

### The largest body

| Body at full speed (`Content-Length`) | Answer | When the origin saw the request |
| --- | --- | --- |
| 128 MiB, 256 MiB, 512 MiB, 1 GiB, 2 GiB | 200, every byte | 0.06–0.10 s after the client's last byte (it then read for 1.4–25.9 s) |
| 5,242,880,000 B (5,000 MiB) | 200, every byte | 0.14 s after the last byte; its read lasted 179 s |
| 5,242,880,001 B | Cloudflare's `413 Payload Too Large`, 0.37 s after the last byte, then `close_notify` | never |
| 5 GiB (twice) | the same `413`, once the client had sent about 5,000 MiB | never |

Render documents no limit, and Cloudflare's documents up to 5 GB on its Enterprise plan. The `413` comes only once the limit has been read, whatever length the client declared. It is 167 bytes of `text/html; charset=UTF-8` with `Connection: close`, Cloudflare's never-cache headers and a `cf-ray`, and no `rndr-id`. The table's bodies all declared their length. A chunked body past the limit was not measured: a smaller one reaches the origin with a `Content-Length` ([below](#framing-headers-and-http2)), so Render's edge holds it whole too, and bex gives it the same limit and the same answer.

### Framing, headers and HTTP/2

| Probe | Render |
| --- | --- |
| chunked body, 1 KiB, 10 s, 1 KiB | 200. The origin got `Content-Length: 2048` and no `Transfer-Encoding`, at once after the last chunk |
| chunked body, 1 KiB, then 20 s | closed 15.02 s after the last byte, with no answer (read as `close_notify`, which [§ How a cut ends](#how-a-cut-ends-w8-routine543) found to be no TLS close) |
| `Expect: 100-continue` | `100 Continue` from the edge in 0.01 s. After 10 s and a second KiB, 200, and the origin saw no `Expect`. After 20 s of silence, closed 15.00 s after the last byte |
| 1 KiB then 16 s; headers only then 20 s; half a header block then 20 s | closed at 15.01, 15.01 and 14.99 s, each with no answer (read as `close_notify`, which [§ How a cut ends](#how-a-cut-ends-w8-routine543) found to be no TLS close) |
| half a header block, 14 s, the rest | 200 |
| the headers one byte every 5 s for 60 s, after the request line; and from the first byte | closed at 14.98 s and 14.97 s from the end of the TLS handshake, 5 s after the last byte, with no answer |
| HTTP/2: 1 KiB of a 2,048 B body, then 14 s | 200 |
| HTTP/2: 1 KiB of a 2,048 B body, then 16 s or 20 s; and with no `content-length`, then 20 s | `RST_STREAM` `PROTOCOL_ERROR` on the stream 15.01 s after the last `DATA`, no `HEADERS` and no `GOAWAY`. The origin saw nothing |
| HTTP/2: no `content-length`, 1 KiB, 10 s, 1 KiB | 200. The origin got `Content-Length: 2048` |

So the headers get 15 s in all, counted from the end of the TLS handshake for a connection's first request, and the body gets 15 s for each silence. The cut sends no status line. Over TLS it sends no TLS close either, which this client read as an orderly close ([§ How a cut ends](#how-a-cut-ends-w8-routine543)). Over HTTP/2 only the stream ends.

### A steady upload

1,024 B every 5 s from 08:35:55Z, `Content-Length` 2,211,840, sized to end at 10,800 s (3 h). The client then waited at most 300 s for an answer, so nothing stayed open past 11,400 s.

|  | Render |
| --- | --- |
| Client | sent every byte, the last at 10,826.9 s, and got 200 at 10,827.4 s |
| Origin | saw nothing until then, then read all 2,211,840 B in 0.297 s (`complete`) |
| Instance | never restarted: its start time was unchanged for the whole run |

Render's edge cut no steady upload in 3 h. 10,827 s is a lower bound: the run stopped there. Two shorter probes agree: a 1 KiB/5 s trickle of 30 s, polled every second, never showed on the origin until its last byte, and a client that sent 1 KiB of a 4 KiB body and went away never reached it.

The service lived 183 minutes, from 08:33Z, and answered `404` once deleted at 11:37Z.

## bex on production (w37/m1148/t004, 2026-12-26)

Once production's edge ran the build (bex.16 with `readHeaderTimeout` and `readGapTimeout` at 15 s and `readTimeout` at 10,800 s, the edge plugin holding bodies, the new pods Ready at 14:50Z), the same probes ran against the same fixture in `bex-canary` (`srv-dcnt6fa8km9c73b9lc00`, (disposable), Free, created 14:46Z) through `qa-20261226-m1148-upload.onbex.co`. bex's edge sits about 0.17 s further from this client than Render's, so its cuts read 15.17 s where Render's read 15.01 s.

| Probe (HTTP/1.1 unless named) | bex |
| --- | --- |
| 1 KiB, then 8, 12 or 14 s of silence, then 1 KiB | 200, the origin read 2,048 B in `0.0` s |
| 1 KiB, then 16 s or 60 s; headers only, then 20 s; half a header block, then 20 s | closed 15.17 s after the last byte, with `close_notify` and no answer; the origin saw nothing |
| half a header block, 14 s, the rest | 200 |
| the headers one byte every 5 s for 60 s | closed at 15.16 s from the end of the TLS handshake, with no answer |
| chunked body, 1 KiB, 10 s, 1 KiB; and then 20 s | 200 with `Content-Length: 2048` at the origin; cut 15.17 s after the last byte |
| `Expect: 100-continue`, then 10 s; and then 20 s | `100 Continue` at once, then 200 with no `Expect` at the origin; cut 15.17 s after the last byte |
| HTTP/2: 1 KiB of 2,048 B, then 14 s | 200, the origin read 2,048 B in 0.004 s |
| HTTP/2: 1 KiB, then 16 s or 20 s, with or without `content-length` | `RST_STREAM` `PROTOCOL_ERROR` 15.16 s after the last `DATA`, no `HEADERS`, no `GOAWAY`; the origin saw nothing |
| 1 KiB of 4 KiB, then the client goes away | the origin never saw it |
| 1 KiB every 5 s for 55 s, polled every second | the origin saw nothing until 0.08 s after the last byte, then 12,288 B at once |
| 64 MiB at full speed | the origin saw the request 0.11 s after the client's last byte, then read it in 3.7 s |

A 1 KiB/5 s trickle sized for 6,600 s started at 14:56:26Z. An edge roll, someone else's Traefik change whose pods started at 15:31:05Z, ended it at 2,167.8 s (15:32:34Z) with `close_notify`, 1.1 s after its last byte and before any answer; the origin saw none of it, as the hold kept the body from the app. That is [w37/m1149](../../.pm/w37/blocked/m1149/README.md)'s 10 s drain, not the 10,800 s read budget, which the edge pods' flags carried (`readTimeout=10800s`). The trickle is rerun once the edge keeps an upload across a roll, or in a stretch with no roll.

The fixture lived 66 minutes, from 14:46Z, and answered `404` once deleted at 15:52Z.

### The rerun (2026-12-26, 19:23Z)

Production's pin `774949a27ce0` carried `138b5afdcb`, so the fixture's redirect named its workspace for its share of the hold. No deploy was queued, and the next push deploy could start no earlier than 22:01Z. The run waited for the edge change that was pending, bex.18, whose pods started at 19:21:57Z. The fixture was `srv-dco17009uhjc73bt7rkg` ((disposable), Free, the same image and script), created 19:20:32Z.

A 1 KiB/5 s trickle sized for 6,600 s (`Content-Length` 1,352,704) started at 19:23:57Z, with `GET /status` every 60 s on its own connection. It ended at 4,520.16 s (20:39:17Z) with an EOF and no answer, 0.16 s after its last byte, with 926,720 B sent. All 77 polls showed no record of it at the origin, and the instance never restarted.

The cause was another edge roll, bex.19 (w8-routine/530), committed at 20:21:53Z. Its pods started at 20:37:59Z and were Ready by 20:38:10Z, and the old pods were stopped from 20:38:07Z. Their 60 s `preStop` and 10 s HTTP drain ended at 20:39:17Z. bex held this upload 4,520 s, which still falls short of 6,000 s. A 6,600 s upload waits for [w37/m1149](../../.pm/w37/blocked/m1149/README.md): the edge rolled at 14:50Z, 15:31Z, 19:21Z and 20:37Z that day.

The fixture lived 80 minutes and answered `404` once deleted at 20:40:31Z.

### Past 6,000 seconds, and across an edge roll (w37/m1149, 2027-01-02)

Production's edge has drained HTTP requests for 16,800 s since 08:42:48Z ([ADR022 § An edge roll's drain](../ADR022-tenant-isolation.md#an-edge-rolls-drain-w37m1149-2026-12-26)). The fixture was `srv-dcsbf7ef0b8c73b4l1p0` ((disposable), Free, the same image) in `bex-canary`, created 08:38:54Z and deleted 12:25:29Z (`404`).

- **A steady upload past 6,000 s passes.** A 1 KiB/5 s trickle of 1,372,160 B, sent by the fixture itself to its public host so that no home network lay on its way, got its `200` at 6,695.1 s. The origin saw nothing of it until it was whole, and then every byte in 0.09 s. No edge roll fell inside it.
- **An upload an edge roll catches keeps going.** A 1 KiB/5 s trickle sized for 10,000 s started at 08:44:40Z from the machine the other runs used. Another change, bex.77, rolled the edge at 09:31:01Z, 2,781 s in, and the trickle's pod got `SIGTERM` at 09:32:09Z. The 10 s drain would have cut it at 09:32:19Z, and the upload went on for 52 minutes more on the draining pod, past 6,000 s. It got no answer: that machine lost its network at about 10:24:50Z, and the edge ended the silent request by its 15 s gap. The pod, which held nothing else, had drained and been scraped by 10:25:30Z.
- **A WebSocket** on another old pod, whose `SIGTERM` came at 09:32:07Z, ended at 09:32:17Z, 10 s into the drain. The client's next connection opened in the same second, and every new connection after the roll reached a new pod.
- **The hours are billed.** `egressquery`'s own `Health` for the fixture read 1 for HTTP and WebSocket egress in every hour from 08:00Z to 12:00Z, the ones with a roll and the one a draining pod left in among them.

A `200` to an upload that a roll caught is still to be seen ([w37/m1149](../../.pm/w37/blocked/m1149/README.md)).

## How a cut ends (w8-routine/543)

**Read again** on 2026-12-28 01:36–01:41 UTC ([w8-routine/543](../../.pm/w8-routine/done/543.md)) on `httpbin.onrender.com` (a web service) and `wc3v.onrender.com` (a static site), request lines written by hand over TLS (HTTP/1.1 by ALPN), with Python's `ssl` told to report an end that sends no TLS close (`suppress_ragged_eofs=False`). By default it reads such an end as an orderly one, an empty read, which is how the client of [§ What the build copies](#what-the-build-copies-w37m1148) read every cut as `close_notify`: with the default, the 1 KiB of 2 KiB row below read `close_notify` at 15.02 s again.

| Request | Render's edge |
| --- | --- |
| `POST` with `Content-Length: 3` and no body; 1 KiB of a 2 KiB body | no answer; the connection ends 15.06 s after the header and 15.01 s after the last byte, with no TLS close |
| error `1000` (`CDN-Loop: cloudflare; loops=16`) with no body or 1 of 3 bytes; `FOO` with 1 of 3 bytes | no answer; it ends 15.01–15.07 s after the last byte, with no TLS close |
| the static site: a `POST` with no body, and one with 256 header fields and no body | no answer; it ends 15.02–15.07 s after the header, with no TLS close |
| half a header block | no answer; it ends 14.96 s after it, with no TLS close |
| nothing after the handshake | it ends 14.96 s after the handshake, with a TLS close |
| HTTP/2: error `1000` with `content-length: 3` and no `DATA` | `RST_STREAM` `PROTOCOL_ERROR` 15.04 s after the `HEADERS`, and no answer |

So Render's edge ends an HTTP/1.1 request it cuts at 15 s with no TLS close once any of it has come, whether it refuses the request or would pass it on, and gives a connection that sent nothing its TLS close.

**bex answered** on production (`bex.30`, `sbx-00000000000000000000--8080.onbex.co`, the same client, 01:37–01:41 UTC) a `POST` with no body, error `1000` with no body, half a header block and 1 KiB of 2 KiB with no answer and `close_notify` 15.16–15.37 s after the last byte, and a connection that sent nothing with `close_notify` at 15.17 s. Patch `0026` of the build ends the first four with no TLS close ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). Over HTTP/2 bex answered error `1000` at once, where Render's edge waits for the body; since the build's `bex.41` index it waits too, and resets the stream 15 s after the last frame of a body that never comes ([w8-routine/553](../../.pm/w8-routine/done/553.md)).

**Walked on production** on 2026-12-28 06:46:58–06:47:36 UTC on `bex.33`, which carries patch `0026`, with the same client and one request to a fresh connection: on `sbx-00000000000000000000--8080.onbex.co` the `POST` with no body, 1 KiB of 2 KiB, error `1000` with no body and with 1 of 3 bytes and `FOO` with 1 of 3 bytes got no answer and ended 15.37–15.43 s after the last byte with no TLS close, and half a header block 15.17–15.18 s after it with none, each on four connections; a connection that sent nothing got its TLS close at 15.17 s. `httpbin.onrender.com` read the same seven rows in the same minute: no TLS close at 15.06–15.09 s and, for half a header block, 14.78 s, and its TLS close at 14.83 s. bex's edge now ends each cut as Render's does, 0.3–0.4 s later, as on `bex.30`.

## What differs, and who builds it

1. Render's edge holds a body until it is whole, and the app then reads it at once. bex streams it to the app as it arrives. An app whose own body read has a deadline (Gunicorn's sync worker, 30 s by default) meets a slow client only on bex.
2. Render's edge ends a request whose client sends nothing for 15 s, with no answer, at any stage. bex keeps a silent request until its 6,000 s deadline, or until the edge load balancer drops a flow idle for an hour.
3. Render passed on an upload that took 6,235 s. bex's whole-request deadline would cut it at 6,000 s.
4. An edge roll ended bex's in-flight requests 10 s after the old pod's preStop minute, and the edge rolled five times on 2026-12-26 by 07:30Z. Since 2027-01-02 an old pod lets them finish for 16,800 s.

[w37/m1148](../../.pm/w37/blocked/m1148/README.md) builds items 1–3. [w37/m1149](../../.pm/w37/blocked/m1149/README.md) built item 4.

## The wait for an answer (w37/063)

Measured on 2026-12-27 for [w37/063](../../.pm/w37/blocked/063.md), with a Free web service in the same Render workspace (`qa-20261227-w37-063-answer-wait`, (disposable), Oregon, its ids left out), w37/001's image and Docker Command, and a script that records when each request arrived and when its connection ended. `GET /hang` reads the request and never answers. `GET /late` answers after the seconds it is given. `GET /stall` sends its header and a first chunk at once and then nothing. `GET /drip` sends a chunk every 60 s. Each request went out at 09:49:56Z, unless the table says otherwise, on its own connection, with `GET /status` every 60 s on another, which also kept the instance awake. Clients waited at most 7,300 s.

| Request | Render |
| --- | --- |
| `/hang` over HTTP/1.1, as curl sends it (`Accept: */*`) | `HTTP/1.1 524 <none>` 6,000.13 s after the request, then the connection closed |
| `/hang` with a browser's `Accept` and `User-Agent` | the same `524`, 6,000.15 s after the request |
| `/hang` over HTTP/2 (curl 8.5.0) | `HTTP/2 524`, the same fields in lower case and no `connection` |
| `/hang` over HTTP/1.0 with `Connection: keep-alive`, sent at 10:20:00Z | the `524` with `Connection: keep-alive` at 6,000.28 s, and the next request on the connection served |
| `/late`, answered at 5,990 s | `200` with every byte at 5,990.20 s |
| `/stall`: its header and 6 bytes at once, then silence | the header and 6 bytes at 0.16 s; then the connection ended (`close_notify`) at 6,000.17 s, read then as the chunked body unfinished: read again on 2026-12-29, the edge ends the body there as if whole, `0\r\n\r\n`, and keeps the connection ([§ An answer that goes silent](#an-answer-that-goes-silent-w37071)) |
| `/drip`: a chunk every 60 s | every chunk, past 6,000 s too |

The app saw each `/hang` and `/stall` connection end at 6,000.0 s, as its edge gave up. The `524` reads, byte for byte but for the date and the ray:

```
HTTP/1.1 524 <none>
Date: Sun, 27 Dec 2026 11:29:56 GMT
Content-Type: text/plain; charset=UTF-8
Content-Length: 16
Connection: close
Cache-Control: private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0
Expires: Thu, 01 Jan 1970 00:00:01 GMT
Referrer-Policy: same-origin
X-Frame-Options: SAMEORIGIN
Server: cloudflare
CF-RAY: a7076b0bcd2a6af7-SJC
alt-svc: h3=":443"; ma=86400

error code: 524
```

That is the `520`'s shape ([edge-headers.md § An app's interim answers](edge-headers.md#an-apps-interim-answers-w8-routine513)) with its code: no `rndr-id`, `x-render-origin-server` or `cf-cache-status`, the request's `Connection: close` echoed, an HTTP/1.0 connection that asks for keep-alive kept as after the `520`, and the fields in the same order over both protocols. A browser's `Accept` gets the same plain text, not an HTML page.

So Render's edge, Cloudflare, waits 6,000 s at most between two reads from the origin, its Proxy Read Timeout, Render's 100 minutes. An app that has started no answer gets the `524`. An answer that has started and then sends nothing for 6,000 s ends with no more bytes. An answer that keeps sending is not cut, however long it lasts.

**bex answers** an app that has started no answer as Render's edge does since the tenant edge runs its Traefik build's `bex.29` ([ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). Its default ServersTransport, which every route uses, waits 6,000 s for an answer's header (`--serversTransport.forwardingTimeouts.responseHeaderTimeout`), from the moment the whole request, a held body included, has been sent. Patch `0024` then answers Cloudflare's `524` with the header above, over HTTP/1.1 and HTTP/2, and the app's connection closes. `TestAnswerWaitOnTheDeployedTraefik` pins it with the wait scaled down to 2 s, and `bex.28` fails it with an empty `502`. Before it, bex waited as long as the app took. Since `bex.42` an answer that has started and then sends nothing for 6,000 s ends there too, as if whole, as does a WebSocket whose app sends nothing that long ([§ An answer that goes silent](#an-answer-that-goes-silent-w37071), [w37/071](../../.pm/w37/blocked/071.md)).

### bex on production (2026-12-28)

Walked on 2026-12-28 for [w37/063](../../.pm/w37/blocked/063.md), with a Free web service in `bex-canary` (`srv-dcp9pv16h2oc73e1vbh0`, (disposable), deleted afterwards, `404`), the same image, Docker Command and paths, and the tenant edge on bex.34 with the 6,000 s wait. Each request went out at 17:33:00Z on its own connection, with `GET /status` every 60 s on another, which read `200` and one process start throughout. No edge pod restarted and no server joined or left the cluster during the run.

| Request | Through the edge load balancer | Straight to an edge pod |
| --- | --- | --- |
| `/hang` over HTTP/1.1, as curl sends it | no answer, the connection closed at 3,600.5 s | `HTTP/1.1 524 <none>`, `error code: 524`, 6,000.0 s after the request |
| `/hang` with a browser's `Accept` and `User-Agent` | the same close at 3,600.6 s |  |
| `/hang` over HTTP/2 (curl 8.5.0) | the stream failed at 3,600.7 s |  |
| `/hang` over HTTP/1.0 with `Connection: keep-alive` | the connection closed with no byte at 3,600.7 s |  |
| `/hang` with the client's TCP keepalive off | the same close at 3,600.5 s |  |
| `/late`, answered at 5,990 s | no answer, the connection closed at 3,600.5 s | `200` with every byte at 5,990.8 s |
| `/stall` | the header and 6 bytes at 0.5 s; the connection closed at 3,600.5 s |  |
| `/drip` | every chunk, and the end at 6,120 s |  |

The edge pod's `524` reads as Render's, field for field and in its order, but `Connection: keep-alive` for a request that sent no `Connection` (Render's edge keeps such a connection after its own answers, [edge-headers.md](edge-headers.md)) and the missing `alt-svc`, which no bex answer carries. The app saw each `/hang` and `/stall` connection end when the edge gave its request up: 3,600.0 s after it through the load balancer, where the edge logged the client's close as `499`, and 6,000.0 s after it straight to the pod.

So the edge waits as Render's does, and the Hetzner load balancer in front of it ends a flow that carries no byte either way for 3,600 s first, as it ends an idle datastore stream ([ADR009](../ADR009-postgresql-management.md), [w6/149](../../.pm/w6/done/149.md)). Through it, an app that has not answered within the hour gets an empty close where Render's gives the `524` at 6,000 s, and an answer it starts later never arrives. A client's TCP keepalive does not hold the flow. Which way bex closes that gap is the user's decision ([w37/063](../../.pm/w37/blocked/063.md)).

## An answer that goes silent (w37/071)

Measured on 2026-12-29 for [w37/071](../../.pm/w37/blocked/071.md) with a Free web service in the same Render workspace (`qa-20261229-w37-071-answer-gap`, (disposable), Oregon, its ids left out), w37/001's image and Docker Command, and a script that records when each request arrived, what it sent and when its connection ended. `GET /stall` sends its header and 6 bytes at once and then nothing; `/stalllen` does the same with `Content-Length: 1000`; `/dripstall?n=` sends a chunk every 60 s, n times, and then nothing; `/ws` answers a WebSocket upgrade and then sends nothing, or a frame every 60 s. The clients read over TLS with Python's `ssl` told to report an end with no TLS close (`suppress_ragged_eofs=False`, [§ How a cut ends](#how-a-cut-ends-w8-routine543)), HTTP/1.1 with no `Connection` field and HTTP/2 frame by frame. The requests went out at 07:02:56Z and 07:20:40Z, each on its own connection, with `GET /status` every 60 s, which read `200` and one process start throughout. Clients waited at most 7,000 s.

| Request | Render |
| --- | --- |
| `/stall` over HTTP/1.1 | the header and 6 bytes at once; 6,000.18 s after them, the chunked body's end, `0\r\n\r\n`, as if the body were whole, and the connection kept |
| `/stalllen` over HTTP/1.1 | the edge passed it on chunked; the same end at 6,000.61 s, and Cloudflare's idle close of the kept connection, a TLS close, 400 s later |
| `/stall` over HTTP/2 | an empty `DATA` frame with `END_STREAM` at 6,000.08 s and no reset; the connection's `GOAWAY` (`NO_ERROR`) 400 s later |
| `/dripstall?n=10` over HTTP/2 | every chunk, then `END_STREAM` at 6,540.09 s, 6,000 s after the last |
| a WebSocket, nothing sent either way after its `101` | a TLS close and no close frame at 6,000.17 s |
| a WebSocket whose client sends a frame every 60 s and whose app sends nothing | the same close at 6,010.20 s |
| a WebSocket whose app sends a frame every 60 s | every frame, to the client's 7,000 s |

The app saw each answer's connection end 6,000.0–6,000.5 s after its last byte (6,540.0 s for the `/dripstall`), just before its client read the end, and each silent WebSocket's 20 s after the client's close (6,020.0 s and 6,030.0 s).

Three other answers ended early, each at a time of its own while the others stayed open, and each with the app's connection: an HTTP/1.1 `/dripstall` at 687 s, 147 s after its last chunk, with a TLS close and its body unfinished; an HTTP/1.1 `/stall` at 3,497.8 s with the chunked body's end, its app's connection closing at 3,649.6 s; and an HTTP/2 `/dripstall` at 4,126.3 s with `RST_STREAM` `INTERNAL_ERROR`. They are Render's own interruptions, not a bound.

So once an answer has started, Render's edge waits 6,000 s at most between two reads from the app too. An answer that then sends nothing that long ends as if it were whole: the chunked body's end over HTTP/1.1 with the connection kept, `END_STREAM` over HTTP/2, and the app's connection closed. A WebSocket whose app sends nothing for 6,000 s closes with a TLS close and no frame, whatever its client sends, and one whose app keeps sending is kept. § The wait for an answer's `/stall` row is this end.

**bex** ends both the same way since its Traefik build's `bex.42`: the default ServersTransport waits 6,000 s at most for each of an answer's next bytes, and for each of an upgraded connection's bytes from the app (`--serversTransport.forwardingTimeouts.responseGapTimeout`, `traefik-patches/0017`, [ADR022 § The tenant edge's own Traefik build](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). When a read waits that long the app's connection closes, an answer ends as if whole, and a WebSocket's client connection closes with a TLS close. `TestAnswerGapOnTheDeployedTraefik` pins it with the gap scaled down to 2 s. `bex.40`, the first build with the gap, ended such an answer with the proxy's abort instead, its chunked body unfinished and a TLS close, or `RST_STREAM` `INTERNAL_ERROR`, and kept the WebSocket.

### bex on production (2026-12-29)

Walked twice for [w37/071](../../.pm/w37/blocked/071.md) with a Free web service in `bex-canary` (`srv-dcpmj7jl746c738q447g`, (disposable), deleted afterwards, `404`), the same image, Docker Command and script, straight to one edge pod over `kubectl port-forward` with the host's SNI and through the edge load balancer, with `GET /status` every 60 s, which read `200` and one process start throughout. An edge roll cut each walk before its 6,000 s: the first, on `bex.40` from 08:23:51Z, at 2,894 s, when another change's pin rolled the edge at 09:10:30Z; the second, on `bex.42` from 09:40:08Z, at 2,494–2,507 s, when another change to the edge's values rolled it at 10:20:31Z. Until each roll nothing ended early: every silent answer and WebSocket was still open, and every answer and WebSocket that kept sending had passed each piece. The edge runs `bex.42` with the 6,000 s gap, and the walk waits for a stretch of 110 minutes with no edge roll ([w37/m1149](../../.pm/w37/blocked/m1149/README.md) lets a roll finish what is in flight). Through the load balancer its 3,600 s idle close comes first, as [§ The wait for an answer](#bex-on-production-2026-12-28) found for an answer that has not started.

## A connection with no request on it (w8-routine/567)

**Captured:** 2026-12-29 23:11–23:31 UTC on `httpbin.onrender.com` (a web service), `wc3v.onrender.com` (a static site), `render.com`, `api.render.com` and `dashboard.render.com`, each connection its own, left alone after one answer. The clients are written by hand: HTTP/1.1 and HTTP/2 frames over TLS, with Python's `ssl` told to report an end with no TLS close, and HTTP/1.1 and HTTP/1.0 with `Connection: keep-alive` to port 80, whose answer is the `301` to HTTPS.

| Connection | Render's edge |
| --- | --- |
| HTTP/1.1 over TLS, to all of them but `render.com` | a TLS close 399.3–400.1 s after the answer |
| HTTP/2, to all five | `GOAWAY` (`NO_ERROR`) at 398.8–400.1 s, and the end with it, with no TLS close |
| HTTP/2 that sent its preface and `SETTINGS` and no request | the same at 400.4 s |
| HTTP/1.1 and HTTP/1.0 on port 80, to a web service and a static site | the end at 399.99–400.02 s on nine connections; a tenth had read none at 439 s |
| a second request 300 s after the first, over HTTP/1.1, HTTP/2 and on port 80, and one after 390 s over HTTP/1.1 | served on the same connection, which ends 400 s after the second answer |
| HTTP/2, one frame from the client 150 s after the answer: `PING` or its ACK, `SETTINGS`, an ACK of settings the edge never sent, `WINDOW_UPDATE`, `PRIORITY`, `RST_STREAM` or `DATA` on the closed stream, `HEADERS` that reset their stream, or one of an unknown type (w8-routine/570 read the two ACKs, the `RST_STREAM`, the `DATA` and the `HEADERS`, 2026-12-30) | the end 400 s after that frame, at 550.1 s |
| HTTP/2 with no request, a `PING`, `SETTINGS` or a frame of an unknown type at 150 s; a `PING` 390 s after an answer (w8-routine/570) | the end 400 s after that frame, at 550.1 s and 790.1 s |
| HTTP/2, a `PING` every 60 s | still open at 800 s |
| HTTP/2, a `PING` every 60 s or every 350 s, after an answer and with no request, four connections (w8-routine/570, 2026-12-30 01:57–03:02 UTC, `go-httpbin.onrender.com` one of them) | still open at 3,860 s; a request at 3,700 s was served on each, with no `GOAWAY` after it |
| nothing sent after the handshake over HTTP/1.1, or to port 80 | the end at 15.0 s ([§ How a cut ends](#how-a-cut-ends-w8-routine543)) |
| nothing sent after a handshake that agreed on HTTP/2, two connections (w8-routine/574, 2026-12-30) | the edge's own `SETTINGS` at once, and `GOAWAY` (`NO_ERROR`) at 400.0 s |

**bex ended** each of those at 180 s on production (`sbx-00000000000000000000--8080.onbex.co`, the same minutes): HTTP/1.1 over TLS and on port 80 at 179.96–180.00 s, and HTTP/2, with no request too, with the same `GOAWAY` at 180.0–180.3 s. That was Traefik's default. `api.bex.co` and `dashboard.bex.co`, which are behind Cloudflare, read 400.1–400.4 s, as Render's own do. **bex's edge** now waits 400 s too: `respondingTimeouts.idleTimeout` on both entrypoints ([ADR022 § An idle connection](../ADR022-tenant-isolation.md#an-idle-connection-w8-routine567-2026-12-29)). After an HTTP/2 connection's `GOAWAY` bex ends it a second later, with a TLS close, where Render ends it at once with none; the client has been told by then not to use it. bex's Go server counted the 400 s from the last answer whatever frames the client sent after it ([w8-routine/570](../../.pm/w8-routine/done/570.md)): on production's `bex.54`, 2026-12-30 01:57–02:07 UTC, each connection above read its `GOAWAY` at 400.0–400.4 s but the one that sent `DATA` on a closed stream, at 550.3 s, and an ACK of settings it never sent ended the connection at once, with `PROTOCOL_ERROR`. `bex.55` counts from the client's last frame, whatever it is, and reads such an ACK as one (`0041` in [ADR022](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). A frame cut short is [§ A frame its client does not finish](#a-frame-its-client-does-not-finish-w8-routine574)'s.

**Walked on production** on 2026-12-29 23:29–23:36 UTC, once Argo had rolled the tenant Traefik onto `f5dd1e32b8`'s values (a connection opened at 23:27:20 UTC, three minutes after the push, was the first to outlast 180 s), beside `httpbin.onrender.com` in the same minutes: four connections over HTTP/1.1, one over HTTP/1.0 that asked for keep-alive and three on port 80 ended 400.0–400.1 s after the answer, five over HTTP/2 read `GOAWAY` at 400.0–400.1 s and one with no request at 400.4 s, and Render's four read 400.0–400.1 s. A second request was served on the same connection 300 s after the first over HTTP/1.1, HTTP/2 and on port 80, and 390 s after it over HTTP/1.1. A connection that sent nothing still ended at 15.2 s.

**Walked on production again** on 2026-12-30 02:40–02:56 UTC, on `bex.55` (every new connection was on it two minutes after the push), beside `httpbin.onrender.com` in the same minutes, 14 HTTP/2 connections: left alone, with no request or with half a frame at 150 s, `GOAWAY` at 400.2–400.6 s; one frame at 150 s, on nine connections and of eight of the kinds above, an ACK of settings the edge never sent among them, at 550.3–550.6 s, where Render's two read 550.3 and 550.4 s; a `PING` at 390 s, at 790.2 s; and a `PING` every 60 s, still open after 960 s on both, with a request at 900 s served on the same connection.

## A frame its client does not finish (w8-routine/574)

**Captured:** 2026-12-30 05:54–06:06 and 06:18–06:21 UTC on `httpbin.onrender.com` and `go-httpbin.onrender.com`, 66 HTTP/2 connections, frames written by hand over TLS. Unless the row says otherwise one request was answered first, and what the row names was sent a second after the answer, and then nothing. Times count from the last byte sent.

| The client sends | Render's edge |
| --- | --- |
| 5 of a frame header's 9 bytes, 1 s, 150 s (w8-routine/570) or 380 s after the answer, or with no request before it; 12 of a `PING`'s 17 bytes | `GOAWAY` `PROTOCOL_ERROR` at 30.0 s, and the end with it: at 410 s for the third, past the 400 s of an idle connection |
| half its preface, its preface alone, or its preface and half of its `SETTINGS`, and no request | the same at 30.0 s; a first `SETTINGS` 20 s after the preface, or in two parts 28 s and 50 s after it, was read, and the request after it served |
| a `PING`, a byte each 5 s; its first five, a byte each 25 s | the `PING`'s ACK at 81 s; `GOAWAY` 30.0 s after the fifth: each byte starts the 30 s again |
| that half of a header while an answer is on its way, of 4 s to 16 s, begun or not | `GOAWAY` 30.0 s after the answer's end on 9 of 10 connections, and 63 s after it on the other |
| a `HEADERS` with no `END_HEADERS`, with half of its block, or its 9-byte header alone | `RST_STREAM` `PROTOCOL_ERROR` at 15.0 s, and that `GOAWAY` 30.0 s after the reset; the reset came at 15.0 s though an answer was on its way as they went out |
| a `HEADERS`, a byte each second, or with a `CONTINUATION` each 5 s and no last one | the reset 15.0 s after the first frame's own header, while the bytes came; `GOAWAY` 30.0 s after the last byte |
| a `HEADERS`, and its `CONTINUATION` 10 s or 20 s on | served; or reset at 15.0 s, the rest then read with no frame, and the next request served on the connection |
| a request's `HEADERS`, and a `DATA` frame's header with none or half of its 20 bytes | the stream's reset at 15.0 s, and `GOAWAY` 30.0 s after it |
| that `DATA` frame, a byte each 5 s; 32 KiB in two frames of 16 KiB, at 850 bytes a second | served as the last byte came, at 100 s and 39 s |

So a frame has no time of its own, only its silence: 30 s from its last byte while no request is open, 15 s for a body's. A request's header block has 15 s in all, as over HTTP/1.1.

**bex answered** on production (`bex.57`, `sbx-00000000000000000000--8080.onbex.co`, the same minutes) none of the rows with a frame cut short in the 135 s they were read, and served the block whose `CONTINUATION` came at 20 s. It reset both bodies that came slowly at 15.2 s, while their bytes came: the server counted from the last whole frame. bex's `SETTINGS` let a client send `DATA` frames of 1 MiB, and Go's client sends 512 KiB, which takes over 15 s below 35 KB/s. It ended a connection with no preface, or one sent a byte each 3 s, at 10.2 s, and one with no `SETTINGS` at 2.2 s, each with a TLS close and no `GOAWAY`.

**bex's edge** reads each row as Render's does since its Traefik build's `bex.58` (`0044` in [ADR022](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)). The 15 s are the entrypoint's `readGapTimeout` and the 30 s twice that. After a `GOAWAY` it ends the connection a second later, as after any.

**Walked on production** on 2026-12-30 beside `go-httpbin.onrender.com` in the same minutes ([w8-routine/574](../../.pm/w8-routine/done/574.md), pinned in `fc49e71a51`), 27 connections to a disposable web service of the same image, by each frame that ended a stream or a connection and its time to within a second: 3 read as Render's on `bex.57` (06:18 UTC) and 26 on `bex.58` (06:51 UTC, two minutes after the push), both slow bodies served among them. The other is a client that stops reading its answer, whose stream Render's edge resets after 60 s ([§ A client that stops reading its answer](#a-client-that-stops-reading-its-answer-w8-routine578)). A connection that sent nothing over HTTP/2 ended at 400.2 s, and one with half a frame's header 380 s after its answer at 410.3 s, as Render's did.

## A client that stops reading its answer (w8-routine/578)

**Captured:** 2026-12-30 11:43–12:14 UTC on `go-httpbin.onrender.com` and `httpbin-1.onrender.com` (web services) and `wc3v.onrender.com` (a static site), 75 HTTP/2 connections whose frames were written by hand over TLS and 11 over HTTP/1.1. An HTTP/2 client says how many bytes it takes: its `SETTINGS` give each stream a window, the connection has one of 65,535 bytes beside it, and `WINDOW_UPDATE` opens either further.

| The client, with an answer of 2,000 bytes unless the row says otherwise | Render's edge |
| --- | --- |
| gives the stream 100 bytes, or none, and no more | those bytes at once, and `RST_STREAM` `PROTOCOL_ERROR` 60.0 s after them, or after the header when none went out; a request 10 s later is served on the connection, which ends 400 s after its last stream, as an idle one does |
| the same, and a `PING` each 20 s, or a window opened on the connection alone | the same at 60.0 s |
| opens 100 bytes each 40 s, by `WINDOW_UPDATE` or its `SETTINGS`, or 1 byte each 50 s | each at once, and the reset 60.0 s after the last |
| gives the stream 2 MiB and the connection no more than its 65,535, for 1 MiB | the same 60.0 s after the 65,535th byte |
| gives no window to the edge's own `400` page, an app's `404`, a static site's file or its `404` | the same |
| gives 1 byte to an app that sends a byte a second for 9 s | the reset 60.0 s after the app's last byte, not after its second, which found no window |
| the same, to an app that goes on sending, about 840 bytes a second | no reset in the 290 s it was read |

So the 60 s count from the last byte that went out, or that came from the app since: the edge reads on into its own buffers. An app that is silent for 60 s with its answer unfinished was not read.

One timer serves the connection. It is set for the stream that was the last to come to wait, and resets those before it with it:

| Streams that wait, each from the second named | Render's edge |
| --- | --- |
| two, from 0 s and 30 s, for their own windows or the connection's | both reset at 90 s; a `PING`, a window on the connection or another stream's answer at 40 s changes nothing |
| three, from 0 s, 20 s and 40 s | all at 100 s; with the last served at 45 s, the other two at 80 s |
| two, from 0 s and 58 s, the second served at 63 s | the first at 63 s |
| two, and any frame of the client's once the first's 60 s are over: a `PING` or a window at 65 s, a request at 80 s | the first at once, the other at its own time |

**A client that opens its windows and does not read its socket** fills the socket's buffers first. Its receive buffer was 4 KiB and the answer 1 MiB:

| The client | Render's edge |
| --- | --- |
| over HTTP/2 begins to read 50 s to 120 s after the request, 12 connections | the whole answer |
| over HTTP/2 begins at 122 s to 200 s, 10 connections | what its socket held, and the end with no TLS close |
| over HTTP/2 reads 16 KiB each 40 s | the whole answer |
| over HTTP/1.1 reads 5,000 bytes, and then nothing until 50 s to 900 s after the request, 10 connections | the whole answer |

So over HTTP/2 the connection ends 120–122 s after its client last read, and over HTTP/1.1 nothing ended one in 15 minutes. What the 120 s count from is below.

**bex held** each of those streams on production's `bex.62` for the 190 s it was read (12:37 UTC, a disposable web service of the same image). **bex's edge** resets them as Render's does since its Traefik build's `bex.63` (`0047` in [ADR022](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)), the 60 s four times the entrypoint's `readGapTimeout`. Its proxy does not read on from an app while the client waits: it asks the kernel when the app last sent. A client that reads nothing from its socket was still being served at 130 s, over HTTP/1.1 as on Render, and over HTTP/2, where Render's edge has ended the connection (below).

**Walked on production** on 2026-12-30 beside `go-httpbin.onrender.com` in the same minutes ([w8-routine/578](../../.pm/w8-routine/done/578.md), pinned in `6aafba627e`), 40 of the connections above, by each stream's bytes, end and reset and their times to within 1.5 s: 2 read as Render's on `bex.62` (12:37 UTC), an answer that fits its window and one whose client opens a byte each 50 s and so is not reset within the 190 s, and 39 on `bex.63` (13:12 UTC, on every edge pod four minutes after the push). In the other a third stream came to wait at 60.2 s: on Render the first's 60 s were over by then and it was reset, and on bex, where 65,535 bytes take 0.3 s longer to arrive, they were not.

## A client that stops reading its socket (w8-routine/582)

**Captured:** 2026-12-30 16:04–16:45 UTC on `go-httpbin.onrender.com`, 36 HTTP/2 connections whose frames were written by hand over TLS, their windows 16 MiB or wider, and 5 over HTTP/1.1. The answer is 1 MiB, and the client's receive buffer 4 KiB (`SO_RCVBUF`), unless the row says otherwise. The edge tells a client that does not read nothing of the end, so a `PING` each 2 s found it: the socket of a connection that is gone answers one with a reset.

| The client | Render's edge |
| --- | --- |
| reads nothing, 6 connections; or nothing of 64 KiB; or has a receive buffer of 64 KiB; or sends another request at 60 s | the connection closed at 120–122 s |
| sends a `PING` each 2 s or 20 s from the start | the same |
| reads nothing of 16 KiB until 200 s | the whole answer, which its socket and the edge's held |
| reads 1, 4 or 8 KiB at 61 s, and then nothing | closed at 122 s |
| reads 16, 32 or 64 KiB at 61 s, and then nothing | closed at 182–184 s |
| reads 1 KiB each 5 s or 10 s, 4 KiB each 25 s or 30 s, 16 KiB each 40 s, 100 s or 110 s, for 260 s to 325 s | the connection kept, and the rest of the answer when it then reads it |
| has a desktop's receive buffer, 6 MB, reads 4 MiB of 12 answers at once and then 1 KiB or 2 KiB a second | closed at 123 s and 223 s |
| the same, and then 4 KiB or 8 KiB a second | kept for the 420 s it was read |
| over HTTP/1.1 reads nothing, or 64 KiB and then nothing, until 20, 25, 30 and 40 minutes after the request | the whole answer |

So the 120 s count from the last time the edge's socket took a byte, as nginx's `send_timeout` does. The edge keeps about 16 KiB waiting there, and its socket takes more once the client has taken that much. What counts is what the client's kernel acknowledges, not what the client reads: a kernel whose buffer is full takes more in steps, some 260 KB of a desktop's 6 MB, which a client that reads 2 KiB a second takes about 120 s to make room for. What a client reads after the end is what the two sockets held, 15 KB at most past its own buffer, and then the end with no `GOAWAY` and no TLS close.

**bex held** each of those connections for the 200 s to 420 s it was read, on production's `bex.64` (16:11–16:33 UTC, a disposable web service of the same image). **bex's edge** closes them since its Traefik build's `bex.65` (`0049` in [ADR022](../ADR022-tenant-isolation.md#the-tenant-edges-own-traefik-build-w8-routinem993-2026-12-24)), the 120 s eight times the entrypoint's `readGapTimeout`. Its server asks the kernel what the client has acknowledged while a write waits. A write itself goes on only once a third of the socket's buffer is free, up to 1 MB of it, so that a write's own deadline would cut a client that is only slow: on production one that read 4 KiB a second had no write go on for 172 s.

**The load balancer's steps.** On production the edge's client is the load balancer, which holds megabytes of an answer for a client that reads slowly, and takes more in steps as that client reads. A paced answer, 1 MB a second, showed them (16:34 UTC): 213 KB to a client with a receive buffer of 4 KiB, 262 KB to one of 64 KiB and 262 KB to 393 KB to one of 6 MB. HAProxy in front of a sender that logged its own acknowledgements, 150 ms from its client, takes steps of that size too. It also tells a client that does not read nothing of the end, not even one that sends a `PING`, so the app's side timed it there.

**Walked on production** on 2026-12-30 beside `go-httpbin.onrender.com` in the same minutes ([w8-routine/582](../../.pm/w8-routine/done/582.md), pinned in `f73a8f51a8`), 15 connections with 4 MiB or more to read, by whether each was closed or kept for 300 s: 7 read as Render's on `bex.64` (16:26 and 17:00 UTC) and 14 on `bex.65` (17:18 UTC, five minutes after the push). The other, a client with a desktop's buffer that reads 2 KiB a second, was closed at 127 s on Render and kept on bex, and in a later run closed there too, at 128 s.

| The client, on production's `bex.65` | The app's connection |
| --- | --- |
| reads nothing, with a receive buffer of 4 KiB, 64 KiB or its own, 4 connections, or sends a `PING` each 5 s | closed at 121.7 s |
| reads nothing until 100 s, and then all it can | kept |
| reads 1, 2 or 4 KiB a second, or 16 KiB each 40 s, with a receive buffer of 4 KiB | kept for 600 s; for 285 s at 4 KiB, not read further |
| reads 1 KiB each 5 s, with a receive buffer of 4 KiB | closed at 412 s, where Render's edge kept the connection for 600 s |
| reads 8 MiB and then 1 KiB or 2 KiB a second, with a desktop's receive buffer | closed at 126 s and 128 s; in another run 2 KiB a second was kept for 285 s |
| the same, and then 4 KiB or 8 KiB a second | kept for the 285 s it was read |
| reads nothing over HTTP/1.1 | kept for 600 s |

So a client that reads some 200 bytes a second is one that takes nothing for 120 s to bex's edge, and not to Render's: [w8-routine/585](../../.pm/w8-routine/blocked/585.md) puts that to the user.
