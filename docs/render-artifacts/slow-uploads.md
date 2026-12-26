# Slow uploads: Render's edge against bex's (w37/001, 2026-12-26)

Measured on 2026-12-26 for [w37/001](../../.pm/w37/done/001.md). One Free web service ran in the disposable Render test workspace (its ids left out) and the same service ran on bex in `bex-canary` (`srv-dcnlub007rvc73b53s00`, (disposable)). The same client uploaded to both. Both services were deleted afterwards, and each answered `404`. This settles the upload-phase limit that [ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md#services--lifecycle)'s `Request duration / upload timeout` row recorded as unmeasured.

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

## What differs, and who builds it

1. Render's edge holds a body until it is whole, and the app then reads it at once. bex streams it to the app as it arrives. An app whose own body read has a deadline (Gunicorn's sync worker, 30 s by default) meets a slow client only on bex.
2. Render's edge ends a request whose client sends nothing for 15 s, with no answer, at any stage. bex keeps a silent request until its 6,000 s deadline, or until the edge load balancer drops a flow idle for an hour.
3. Render passed on an upload that took 6,235 s. bex's whole-request deadline would cut it at 6,000 s.
4. An edge roll ends bex's in-flight requests 10 s after the old pod's preStop minute, and the edge rolled five times on 2026-12-26 by 07:30Z.

[w37/m1148](../../.pm/w37/m1148/README.md) builds items 1–3. [w37/061](../../.pm/w37/061.md) builds item 4.
