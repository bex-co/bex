# w8-routine · m970 — A brokered credential on a host changes nothing else about that host's traffic: slow responses, WebSockets, HTTP/2, `//` paths and other query parameters reach it as they do without one

**Worker:** worker8 **Goal:** once a sandbox group has a brokered credential for a host, every HTTPS request a sandbox sends to that host still reaches it and gets its answer, as Render's egress gateway "injects the credential into any matching request, then forwards the request to its destination". Today the credential puts `bex-ssh-gateway`'s HTTP/1.1 man-in-the-middle in front of the whole host, and the MITM cuts a response that starts after 60 s, breaks WebSocket handshakes, refuses HTTP/2-only clients such as gRPC, refuses any path with `//`, and rewrites every query parameter beside the injected one. None of this depends on whether the credential matches the request. **Status:** done (t001–t009 in `621be05d2e`; t010 replayed checks 1–6 on production pin `74e0dd66cd07` on 2026-12-11)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A response that starts after 60 s reaches the sandbox through the MITM, as it does through the passthrough tunnel — DONE | 20m | — |
| [t002](done/t002.md) | A WebSocket handshake to a credentialed host gets its `101` and the connection stays open, with the credential in the handshake when it matches — DONE | 1h | — |
| [t003](done/t003.md) | The MITM speaks HTTP/2 when the client offers it, so gRPC and other h2-only clients reach a credentialed host — DONE | 1h30m | t002 |
| [t004](done/t004.md) | A path with an empty segment, a dot segment or an encoded backslash is forwarded unchanged and never gets a credential, instead of a broker `400` — DONE | 30m | — |
| [t005](done/t005.md) | Query injection sets only its own parameter and leaves the rest of the raw query as the sandbox sent it — DONE | 30m | — |
| [t006](done/t006.md) | Blast radius: the agent-session egress proxy and model proxy share the hop-header and timeout code — DONE | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Render parity — DONE | 20m | t006 |
| [t008](done/t008.md) | Simplify — DONE | 15m | t007 |
| [t009](done/t009.md) | Test coverage — DONE | 45m | t007, t008 |
| [t010](done/t010.md) | Closeout: production replay with the bex CLI — DONE | 30m | t009 |

Total: **10 tasks, about 6h10m**.

## Definition of done

On production, in `bex-canary`, with the bex CLI: a disposable sandbox group, one sandbox in it, and a header credential for `httpbin.org` with `--paths '/anything/h/**'`. Each check below runs from the sandbox (`bex sandboxes exec <sbx> -- sh -c '…'`) through its default `HTTPS_PROXY`, and each passes with the credential as it does with none:

1. A response that starts 75 s after the request (a sandbox port `https://<sbx>--8080.onbex.co` served by `node` that waits 75 s, with a second credential for that hostname) answers `200` at about 75 s, not `502 bex sandbox broker: upstream request failed` at 60 s.
2. `curl -i -N --http1.1 -H 'Connection: Upgrade' -H 'Upgrade: websocket' -H 'Sec-WebSocket-Version: 13' -H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' https://ws.postman-echo.com/raw` with a credential for `ws.postman-echo.com` answers `HTTP/1.1 101 Switching Protocols`, and a frame sent on it is echoed. With `--paths` covering `/raw`, the handshake the upstream sees carries the injected header.
3. `openssl s_client -proxy bex-ssh-gateway.bex-system.svc.cluster.local:8086 -connect httpbin.org:443 -servername httpbin.org -alpn h2` negotiates `ALPN protocol: h2`, and `curl --http2 https://httpbin.org/anything/h/x` reads `http_version` `2` with the header injected. A gRPC call over h2 (for example `grpcurl` against a public reflection server given a credential) returns its status and trailers.
4. `curl https://httpbin.org/anything/https://example.com/` answers httpbin's `200`, not `400 bex sandbox broker: ambiguous or non-canonical request path`, and the credential is not injected into it.
5. With a query credential (`--injection-type query --injection-name api_key --paths '/anything/q/**'`), `https://httpbin.org/anything/q/x?z=1&a=hello%20world&flag&list=1,2&api_key=mine` reaches httpbin with `url` ending `?z=1&a=hello%20world&flag&list=1,2&api_key=<value>` (the other parameters in their order and encoding, the sandbox's own `api_key` replaced), and `…/anything/q/x?a=1;b=2` answers `200` with `api_key` set, not `502 bex sandbox broker: credential injection failed`.
6. The matching rules, the four injection types, disable/restore cut-off and the passthrough tunnel for an uncredentialed host behave as before (ADR122 D1, D6).

## Sweep evidence (2026-12-11, pin `6cd8f5d7e37c`)

Found by routine `cli-qa` sweep r-1bb7, 03:00–03:10 UTC. QA user by device login, bex built at `e5f40dea92` (Render CLI v2.43.0) with an isolated config, workspace `bex-canary`. Fixtures, all deleted or terminated by the sweep: group `qa-20261211-1bb7-sbg` (`sbg-dcdmen6a754s73a6logg`, 404 after delete), sandbox `qa-20261211-1bb7-a` (`sbx-dcdmeo5urgus73e3jshg`, plan `1c-2g`, `allow-all`, terminated), credentials `qa-h`, `qa-q`, `qa-c`, `qa-b`, `qa-ws` and `qa-port` with harmless marker values. The sandbox's environment carries `HTTPS_PROXY=http://bex-ssh-gateway.bex-system.svc.cluster.local:8086` whether or not its group has credentials. The image has `curl` 7.88.1, `openssl` 3.0 and Node 24, and no Python.

Credentials, created with `bex sandbox-groups credentials create <id> --group <sbg> --domain httpbin.org …`: `qa-h` header `X-Qa-Token`, template `Bearer ${SECRET}`, paths `/anything/h/**`; `qa-q` query `api_key`, paths `/anything/q/**`; `qa-c` cookie `session`, `/anything/c/**`; `qa-b` basic, `/anything/b/**`. Header, cookie (merged with the request's other cookies), basic and the path filters all injected as ADR122 says. What failed:

| case (from the sandbox) | no credential on the host | a credential on the host |
| --- | --- | --- |
| `GET https://sbx-…--8080.onbex.co/<p>?s=75` (the sandbox's own exposed port; `node` waits 75 s, then answers; credential `qa-port`, paths `/inj/**`) | `200` at 75.2 s (also with `--noproxy '*'`) | `502`, body `bex sandbox broker: upstream request failed`, at 60.1 s, for `/inj/y` (covered) and `/other` (not covered) alike |
| WebSocket handshake above to `ws.postman-echo.com/raw` (credential `qa-ws`, paths `/never/**`, which do not cover `/raw`) | `HTTP/1.1 101 Switching Protocols` | `HTTP/1.1 404 Not Found` from the upstream: the `Upgrade` and `Connection` headers were stripped |
| `openssl s_client -proxy …:8086 -alpn h2` | `postman-echo.com`: `ALPN protocol: h2` | `httpbin.org`: `tlsv1 alert no application protocol` (alert 120), `No ALPN negotiated` |
| `curl --http2 -o /dev/null -w '%{http_version}'` | `postman-echo.com`: `2` | `httpbin.org/anything/zz`: `1.1` (curl falls back; an h2-only client cannot) |
| `GET https://httpbin.org/anything/https://example.com/` (and `/anything//zz`, `/anything/a/./b` with `--path-as-is`, `/anything/a%5Cb`) | `200` (`--noproxy '*'`) | `400`, `Connection: close`, body `bex sandbox broker: ambiguous or non-canonical request path`; none of these paths is covered by a credential |
| `GET …/anything/q/x?z=1&a=hello%20world&flag&list=1,2&api_key=mine` | uncovered control `…/anything/zz?…`: `url` `?z=1&a=hello%20world&flag&list=1,2` | `url` `?a=hello+world&api_key=qa1bb7-q-val&flag=&list=1%2C2&z=1`: sorted, `%20` → `+`, `flag` → `flag=`, `,` → `%2C` |
| `GET …/anything/q/x?a=1;b=2` and `…?a=%zz` | uncovered control: `200`, `args {"a": "1;b=2"}` | `502`, body `bex sandbox broker: credential injection failed` |

Controls on the same pin: `https://httpbin.org/drip?duration=6&numbytes=6` streamed through the MITM with its first byte at 0.51 s (0.40 s direct), so responses are not buffered; `postman-echo.com/delay/10` passed through in 10.5 s. The CLI walk of the seven credential commands matched ADR122 D1: validation `400`s for a port, an IP, `rnd-`, `basic` with a name, `Host`, a template without `${SECRET}`, a path with `?`, `TRACE` and `localhost`; `409` for a duplicate id; `404` for an unknown id; `delete` of an unknown id answers success; five value updates keep versions 2–5, restoring evicted version 1 is `404`, restoring 2 makes version 6 with `restoredFromVersionId: 2`, and four distinct configurations stay retained.

## Source + Goal linkage

- **Source:** routine `cli-qa` (`/qa-find-bugs-cli w8-routine`), sweep r-1bb7, 2026-12-11, production pin `6cd8f5d7e37c`. Brokered credentials had not been walked by the CLI sweeps before; Render made them generally available on 2026-12-10 (`w22/m958`).
- **Root cause:** all in `lego/backend/internal/sshgateway/sandboxbroker/`. `serve` sends every `CONNECT host:443` for a host with any enabled credential to `serveMITM` (`broker.go`, `HasCredentialForHost`), whether or not a request on it will match. In the MITM:
  - the upstream `http.Transport` sets `ResponseHeaderTimeout: defaultResponseHeaderTimeout`, one minute (`broker.go:48`, `:336`), while the passthrough tunnel has no such bound;
  - both TLS configs offer only `NextProtos: []string{"http/1.1"}` (`broker.go:287`, `:299`), so Go's server answers a client that offers only `h2` with `no_application_protocol`;
  - `sshgateway.RemoveHopHeaders(outReq.Header)` (`broker.go:436`, `proxyutil.go:77`) deletes `Upgrade` and `Connection`, and `handleMITMRequest` writes one `http.Response` back (`broker.go:473`) with no `101` bidirectional copy;
  - `hasAmbiguousRequestPath` (`broker.go:377`, `:511`) refuses the request before any credential is matched;
  - `injectQuery` (`inject.go:109-117`) runs `url.ParseQuery` and `q.Encode()` over the whole query, which sorts and re-encodes it and fails on `;` or a bad escape.
- **Render:** render.com/docs/sandboxes-brokered-credentials (read 2026-12-11): the group's egress gateway "automatically injects the credential into any matching request, then forwards the request to its destination"; its FAQ lists why a credential is not injected and names no request the gateway refuses. Render's image runtime overrides `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` with the other TLS variables so gRPC clients trust the intercepting gateway (bex's copy of that list is w3-routine/m765). render.com/docs/sandboxes-limits documents three brokered-credential limits (25 a group, a 5 KB value, 4 retained configurations) and no gateway request timeout or protocol limit. How Render's gateway forwards WebSockets, HTTP/2, `//` paths and query strings is not documented and was not measured; this milestone holds bex to "forwards the request to its destination".
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md) D6 (the Pod-bound broker). Its open divergence 1 (HTTPS_PROXY instead of transparent interception) stays as it is.
- **Expected outcome:** an agent in a bex sandbox that uses a brokered key for an LLM or data API can make long non-streaming calls, open its realtime WebSocket, use its gRPC client and fetch URL-in-path endpoints (for example a reader API called as `https://<host>/https://example.com`) on the credentialed host, as it can before the credential exists.
- **Why now:** credential brokering became generally available on Render the day before, and its main use is model and API keys for agents, whose calls routinely run past 60 s, stream over WebSockets or speak gRPC. Adding a credential today silently breaks those calls for the whole host, even calls the credential does not match, and the only way back is to remove the credential.
- **Render parity task included:** the broker is the data plane every sandbox uses; t007 re-reads Render's pages and updates ADR122 and the ADR018 sandbox row.
- **Unverified:** the passthrough tunnel's 5-minute idle cut and 1-hour cap (`broker.go:44-45`, `splice`) apply to every proxied HTTPS connection from every sandbox; this sweep could not hold a silent connection past Cloudflare's 100 s on a sandbox port to measure them. t001 checks them.

## Unblock (2026-12-11, verified finding)

- **Affected:** t010. **Source:** verified evidence, `/loopx w8-routine` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `74e0dd66cd07` (`0e35b5e5bf`), carries `621be05d2e` (`git merge-base --is-ancestor 621be05d2e 74e0dd66cd07` succeeds). It also carries w8-routine/444's `ab92de98bc`, and not w8-routine/445's `ce86b8fc05`, so the replay below does not judge a terminated connection's 1-hour bound.
- **Next:** t010's replay of checks 1–6 in `bex-canary`, then close. Nothing is needed from the user.

## Production replay (2026-12-11, pin `74e0dd66cd07`)

08:06–08:17 UTC, the QA user by device login, bex built at `e5f40dea92` (Render CLI v2.43.0) with an isolated config, workspace `bex-canary`. Fixtures: group `qa-20261211-m970-sbg` (`sbg-dcdqu7jigkoc73cbdbug`, disposable) and in it sandbox `qa-20261211-m970-a` (`sbx-dcdqu8jigkoc73cbdc00`, disposable; no `--plan`, so the default `1c-2g`; `allow-all`, `--timeout 3600 --idle-timeout 0`), with a `node` server on 8080 that waits `?s=` seconds, exposed at `https://sbx-dcdqu8jigkoc73cbdc00--8080.onbex.co`. On the WebSocket upgrade, the server answers `101` with an `X-Qa-Token-Seen` header naming whether the injected header arrived, then echoes frames. Seven credentials were created with random marker values from files. Values were never printed, and the sandbox's output was redacted against them before it left the sandbox:

- `qa-h`: header `X-Qa-Token`, `Bearer ${SECRET}`, `/anything/h/**`.
- `qa-q`: query `api_key`, `/anything/q/**`.
- `qa-c`: cookie `session`, `/anything/c/**`, `GET` only.
- `qa-b`: basic, `/anything/b/*`.

These four are on `httpbin.org`. The other three:

- `qa-ws`: header on `ws.postman-echo.com`, `/raw`.
- `qa-port`: header `Bearer ${SECRET}` on the port's hostname, `/inj/**`.
- `qa-g`: header on `grpcb.in`, `/grpcbin.GRPCBin/*`.

Every check ran from the sandbox through its default `HTTPS_PROXY`, first with no credential in the group and then with the credentials.

| check | no credential | with the credentials |
| --- | --- | --- |
| 1. the port, `?s=75` | `/inj/y` and `/other`: `200` at 75.14 s | `200` at 75.23 s on `/inj/y` (covered, header injected) and 75.25 s on `/other` (not covered, none) |
| 2. WebSocket | curl handshake `101`; a frame echoed by `ws.postman-echo.com/raw` and by the port | curl's handshake answers `HTTP/1.1 101 Switching Protocols`, and a frame sent through the MITM (broker CA leaf) is echoed by `ws.postman-echo.com/raw`. On the port, the upstream answered `101` and saw the injected header on `/inj/ws` (covered) and none on `/other/ws`, and both echoed a frame. `ws.postman-echo.com` cannot show what headers its handshake got, so the port stood in for "the upstream sees the injected header" |
| 3. HTTP/2, gRPC | `openssl s_client … -alpn h2`: `ALPN protocol: h2` (Let's Encrypt leaf) | `ALPN protocol: h2` with the broker CA leaf for `httpbin.org` and `grpcb.in`. `curl --http2 https://httpbin.org/anything/h/x`: `http_version` `2` with `X-Qa-Token: Bearer <marker>`. `grpcurl` v1.9.4 (checksum-verified) `grpcbin.GRPCBin/HeadersUnary` returned OK with `x-qa-token` in the server's metadata. `SpecificError` with code 5 returned `NotFound` and its message from the trailers |
| 4. ambiguous paths | `200` each | `/anything/https://example.com/`, `/anything//zz`, `/anything/a/./b` and `/anything/a%5Cb` (`--path-as-is`) answer httpbin's `200` with no `X-Qa-Token`. So do `/anything/h/./x` and `/anything/h//x`, which `qa-h`'s pattern would cover once normalized |
| 5. query | `url` as sent | `…/anything/q/x?z=1&a=hello%20world&flag&list=1,2&api_key=mine` reached httpbin as `?z=1&a=hello%20world&flag&list=1,2&api_key=<marker>`. `?a=1;b=2` answered `200` with `api_key` appended (httpbin prints `a=1%3Bb=2` with or without the credential), and so did `?a=%zz`. The uncovered `/anything/zz?…&api_key=mine` was unchanged |
| 6. matching, types, cut-off, passthrough | none injected | The header is injected on `/h/x` and `/h/x/y`, not on `/h` (`**` needs a segment), and replaces the sandbox's own `X-Qa-Token`. The cookie merges (`a=1; b=2; session=<marker>`) on `GET` and stays the sandbox's on `POST`. Basic goes on `/b/x`, not `/b/x/y`, and the query on `/q/x`. `/anything/zz` gets nothing. `postman-echo.com` stays passthrough (Let's Encrypt leaf, h2, nothing injected). Disabling `qa-h` and `qa-ws` (version 2) took effect within 2 s: no header, and `ws.postman-echo.com` back on passthrough. Restoring version 1 (version 3, `restoredFromVersionId: 1`) brought both back within 1 s |

Two `CONNECT 502`s on the first credentialed run of check 2 were the probe script's own empty hostname (`--8080.onbex.co`), not the broker. With the hostname fixed, both passed. Cleanup: the seven credentials deleted (list `[]`), the sandbox stopped (`terminated` at 08:16:26Z), the group deleted (`GET /v1/sandbox-groups/sbg-dcdqu7jigkoc73cbdbug` → `404 sandbox group not found`), the CLI and the QA session logged out. No production kubeconfig was fetched.
