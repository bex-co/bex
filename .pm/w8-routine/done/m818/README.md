# w8-routine · m818 — An image web service that starts listening on `$PORT` after 90 seconds is served on that port, as on Render, and a redeploy looks for its port again

**Worker:** worker8 **Goal:** a web service on a prebuilt image or a Docker build, with no port and no `PORT` of its own, is routed and health-checked on the port its process actually listens on, even when it starts listening after bex's 90-second HTTP discovery window, for as long as Render's port scan would still find it. A redeploy of the same image looks for the port again instead of keeping a fallback nothing listens on, and no release reads `live` while its routed port has no listener. **Status:** done (t001–t007 shipped in `3011ffd54d`; t008 replayed on production pin `9ef8575b234c` on 2026-12-10)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Keep looking for the HTTP port past the 90-second window while the release rolls out, and adopt a late listener — **DONE** | 1h15m | — |
| [t002](done/t002.md) | A `fallback` choice is not kept by the next release of the same image — **DONE** | 30m | t001 |
| [t003](done/t003.md) | A release never reads `live` while its routed port has no listener — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Blast radius: Docker-build web services, private services and the existing discovery cases — **DONE** | 30m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout: production replay of the three fixtures — **DONE** | 30m | t007 |

Total: **8 tasks, about 4h15m**.

## Definition of done

1. On production, in `bex-canary`, a Free web service created with `bex services create --type web_service --image ghcr.io/umami-software/umami:3 --plan free --health-check-path /api/heartbeat` (plus `DATABASE_URL`, `REDIS_URL` and `APP_SECRET` from a Free Postgres and a Free Key Value in the same region) goes `live` on its first deploy, and `GET /api/heartbeat` on its `onbex.co` URL answers 200. Its first start runs Umami's migrations and listens on `0.0.0.0:10000` about 100 s after the container starts.
2. A Free web service on the same image whose `dockerCommand` sleeps 150 s and then serves HTTP on `$PORT` goes `live`, its deploy log reads `==> Detected service running on port 10000`, REST `serviceDetails.port` and `openPorts` and GraphQL `port`/`portDetected` read 10000, and its URL answers 200. The 30-second control still does the same.
3. After a deploy that ended on the fallback port (a service that never listened during the scan), `bex deploys create` on a release that listens on `$PORT` within seconds goes `live` on that port: the next release looks for its port again.
4. No release of a web image service reads `live`, logs `==> Your service is live 🎉`, or sends `deploy_ended` `succeeded` while nothing listens on its routed port.
5. The existing discovery cases still hold: RabbitMQ's management port (w8-routine/m141), nginx on 80, `traefik/whoami` on a port its env names (w9-routine/072), an image with no `EXPOSE` that binds late (w8-routine/389), a listener only on localhost (w8-routine/388), a disk-bearing service (w6/162), and an explicit `PORT` or configured port, which turns detection off (w8-routine/416).

## Production count (t004, 2026-12-06)

A read-only count on production, before the fix: 36 Apps, 12 of them `web-image-v1`, and 1 with `httpSelection: fallback`, in a customer workspace (not first-party). It is Running with a Health Check Path that passes, on primary 3000 with no recorded `processPort`: it was resolved before w4/615, so its process was given `PORT=3000` and listens there. It serves, and its next deploy discovers its port again under `PORT=10000`. None is on 10000 and none serves nothing, so there is no follow-up.

## Unblocked (2026-12-10)

- **Affected:** t008. **Source:** verified evidence. The gate `pin must carry 3011ffd54d` cleared by itself: production pin `9ef8575b234c` carries it (`git merge-base --is-ancestor 3011ffd54d 9ef8575b234c` succeeds). No decision was needed and none was made. Next step: t008's production replay, recorded below.

## Production replay (t008, 2026-12-10)

Pin `9ef8575b234c`. The QA user by device login, bex v0.9.0 with an isolated config, workspace `bex-canary`, Free plans in `oregon`, 06:45–07:01 UTC. Every fixture is named `qa-20261210-m818-*` (disposable). Image `ghcr.io/umami-software/umami:3` throughout (`EXPOSE 3000`); bex started each process with `PORT=10000`. The `dockerCommand` services were created with `POST /v1/services`, and the HTTP server is `node -e` on `process.env.PORT`, as in the sweep.

| fixture | what it did | what bex did |
| --- | --- | --- |
| `umami` (`srv-dcd4lum58ujs73c7ulg0`) | `bex services create --type web_service --image ghcr.io/umami-software/umami:3 --plan free --region oregon --health-check-path /api/heartbeat` at 06:47:21, with `DATABASE_URL` and `REDIS_URL` set to the internal URLs of `qa-20261210-m818-pg` (`dpg-dcd4kr9ivvnc73bhguag`, Free, Postgres 17) and `qa-20261210-m818-kv` (`red-dcd4krm58ujs73c7ul8g`, Free), and `APP_SECRET`. First line 06:47:47, 27 migrations applied by 06:48:34, `- Network: http://0.0.0.0:10000` and `✓ Ready` at 06:48:42 | deploy `dep-dcd4lum58ujs73c7ulgg`: port chosen 10000 (REST `port` 10000 by 06:49:36); the release rolled once onto it (second start 06:49:30, `Ready` on 10000 at 06:50:21); `==> Detected service running on port 10000` and `live` at 06:50:54. `GET /api/heartbeat` `200 {"ok":true}`; REST `port` 10000, `openPorts [10000]`; GraphQL `port` 10000, `openPorts [10000]` |
| same, redeployed | `bex deploys create … --confirm -o json` at 06:52:18 | `dep-dcd4o8m58ujs73c7ulmg`: `Ready` on 10000 at 06:53:13, `live` at 06:53:44; `/api/heartbeat` answered 200 on every read through the roll |
| `late30` (`srv-dcd4l5e58ujs73c7ula0`), control | `sleep 30`, then HTTP on `$PORT`; started 06:46:01, `binding 10000` at 06:46:31 | `dep-dcd4l5e58ujs73c7ulag`: `==> Detected service running on port 10000` and `live` at 06:46:42; URL 200; REST `port` 10000, `openPorts [10000]`; GraphQL `port` 10000, `portDetected` false, `openPorts [10000]` |
| `late150` (`srv-dcd4l5hivvnc73bhgucg`) | `sleep 150`, no Health Check Path; started 06:46:52, `binding 10000` at 06:49:22 | `dep-dcd4l5hivvnc73bhgud0`: `==> No open ports detected, continuing to scan...` at 06:47:15, 06:48:15 and 06:49:15, then `==> Detected service running on port 10000` and `live` at 06:49:33, `deploy_ended` `succeeded`; URL 200 from then on; REST and GraphQL read as the control |
| `late150hc` (`srv-dcd4o5e58ujs73c7ulig`) | the same with `healthCheckPath: /`, created 06:52:04; started 06:52:09, `binding 10000` at 06:54:39 | `dep-dcd4o5e58ujs73c7ulj0`: port chosen 10000, the release rolled once onto it (second start 06:54:49, `binding 10000` at 06:57:19); `Detected … 10000` and `live` at 06:57:31; URL 200; REST and GraphQL 10000 |
| `fallback` (`srv-dcd4l5m58ujs73c7ulcg`) | a Node TCP server on `0.0.0.0:3000` that accepts and never answers, nothing on `$PORT`; `listening tcp 3000` at 06:46:01 | `dep-dcd4l5m58ujs73c7uld0`: `==> No open HTTP ports detected on 0.0.0.0, continuing to scan...` at 06:46:46, then `live` on the fallback 3000 at 06:47:33, 92 s after the listener started, with no `Detected` line; REST and GraphQL `port` 3000, `openPorts [3000]`; URL requests hung on the silent listener |
| same, redeployed | `PATCH /v1/services/<id>` to an HTTP server on `$PORT` at 06:52:10 (no deploy started), then `bex deploys create … --confirm -o json` at 06:52:13; `quick-http port=10000` at 06:52:18 | `dep-dcd4o7m58ujs73c7ullg`: `==> Detected service running on port 10000` and `live` at 06:52:39; URL 200; REST and GraphQL `port` 10000, `openPorts [10000]` |
| `never` (`srv-dcd4l5pivvnc73bhgueg`) | `sleep`, never listens, no Health Check Path; started 06:46:02 | `dep-dcd4l5pivvnc73bhguf0`: five `No open ports detected` lines, `==> Port scan timeout reached, no open ports detected. …` at 06:51:38, `==> Timed Out` and `update_failed` at 07:00:51, `deploy_ended` `failed`; never `live`, no `Your service is live` line; URL 502 throughout |

**Against the definition of done:**

1. Met. Umami on Free went `live` on its first deploy with `GET /api/heartbeat` 200, after running its migrations and listening on `0.0.0.0:10000`. This time its first start listened about 55 s in (81 s after the deploy began, against about 150 s in the sweep), inside the 90-second window; a listener past the window with a Health Check Path is `late150hc`, which went `live` on 10000.
2. Met. `late150` and the control both logged `==> Detected service running on port 10000`, went `live` and answered 200, with REST `port`/`openPorts` and GraphQL `port`/`openPorts` at 10000. GraphQL `portDetected` reads `false` on both, the control included: the field marks a Settings port detected for a native-runtime service (w8-routine/338, `AppView.PortDetected`), not an image's HTTP port, so it has no 10000 to read.
3. Met. After `fallback`'s first release ended on the fallback port 3000, `bex deploys create` of a process listening on `$PORT` at once went `live` on 10000 in 26 s. Since t001, a service that never listened cannot end on the fallback (it keeps looking, as `never` did), so the fixture that falls back listened on its `EXPOSE` port without answering HTTP.
4. Met. No fixture read `live` or logged `Your service is live 🎉` before a listener was on its routed port. `late150` stayed `update_in_progress` until its listener was detected, and `never` failed at its budget with `deploy_ended` `failed`.
5. Met in the operator suite at `e4f90afd1d` (`go test ./internal/controller/ -run 'TestWebHTTP|TestWebImage|Localhost|TestStallWithoutALocalhostFindingKeepsTheImageHint|PortDetect|Recreate|RabbitMQ|Explicit'`, all passing): RabbitMQ's slower lower port, nginx on 80 (sticky), whoami's partial scan, no `EXPOSE`, localhost-only listeners, a disk's `Recreate` candidate, and an explicit port or `PORT` clearing detection. The one later commit to the discovery files, `25566eab8f` (w34-routine/074), is in the pin.

**Follow-up:** `never`'s `failureReason` tells the user to "Bind the server to 0.0.0.0 on one of those ports" (3000) and never names the `PORT` (10000) bex gave the process. Filed as [w8-routine/431](../431.md).

**Cleanup:** the six services, the Postgres and the Key Value were deleted by id at 07:01:50–07:01:53 and each read 404. `bex-canary` is back to its four earlier resources. The CLI session was logged out, and the Kratos session was revoked and its jar removed.

## Source + Goal linkage

- **Source:** routine `cli-qa` sweep `f616`, 2026-12-06 23:48 – 2026-12-07 00:30 UTC, `/qa-find-bugs-cli w8-routine`. bex CLI v0.9.0 release and a HEAD build (`de4e55bb9a`, Render CLI v2.41.1); production pin `915739057174`, unchanged through the sweep; the discovery code is the same on `origin/main` `ecf9e8afa8`. QA human device-flow login, isolated CLI config, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`). The journey walked Render's new `render-examples/umami` template (added 2026-11-22) on Free plans through the CLI.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): Render routes a web service to the port its process binds, and its official Umami template relies on it.
- **Expected outcome:** images that read `PORT` and take more than 90 s to start listening, typically a Next.js or Prisma app running migrations at start on Free's 0.1 CPU, deploy on bex as they do on Render, instead of timing out at 15 minutes or reading `live` while every request gets `502`.
- **Why now:** since w4/615 (2026-11-14) bex gives such a process `PORT=10000` whatever its image declares, but the m141 fallback (2026-10-28) still routes to the declared `EXPOSE` port when nothing answered in 90 s. The two decisions now disagree for every image that honors `PORT` and starts slowly, and the redeploy keeps the wrong choice, so the user has no way out but setting `PORT` by hand.
- **Render parity task:** included. The change moves what REST `serviceDetails.port`/`openPorts`, GraphQL `port`/`portDetected`/`openPorts`, MCP service reads, the dashboard's Settings → Port placeholder and the deploy log say about the port.

## Finding

### A web image service that listens on `$PORT` after 90 s is routed to its `EXPOSE` port and never served there

- **Severity:** major. With a Health Check Path the first deploy times out at 15 minutes, and so does every redeploy of the same image. Without one, the first deploy reads `live` and logs `==> Your service is live 🎉` while its URL answers `502 Bad Gateway` to every request.
- **Attribution:** operator (`lego/operator/internal/controller/`). The CLI and REST requests are valid Render requests and are not at fault.
- **Image:** `ghcr.io/umami-software/umami:3` declares `ExposedPorts {3000/tcp}` and `ENV PORT=3000` (`skopeo inspect --config`, 2026-12-07). bex starts its process with `PORT=10000`, and Next.js listens there.

**Fixtures** (all Free, `region: oregon`, `bex-canary`, names `qa-20261206-f616-*` (disposable); deleted at the end of the sweep):

| fixture | how it was made | process listens on 10000 | what bex did |
| --- | --- | --- | --- |
| `qa-20261206-f616-umami` (`srv-dcavbth0ttls739kncgg`) | `bex services create --type web_service --name qa-20261206-f616-umami --image ghcr.io/umami-software/umami:3 --plan free --region oregon --health-check-path /api/heartbeat --env-var DATABASE_URL=<internal URL of a Free PG 17> --env-var REDIS_URL=<internal URL of a Free Key Value> --env-var APP_SECRET=<random> --confirm -o json` | deploy 1 `dep-dcavbth0ttls739knch0` started 23:55:35; migrations ran to 23:57:53; `- Network: http://0.0.0.0:10000` and `✓ Ready` at 23:58:06 | probed `GET /api/heartbeat on port 3000` until the budget; `update_failed` at 00:10:38 with `==> Timed Out` and `timedOutSeconds: 900`, 12.5 minutes after the app was listening |
| same, redeployed | `bex deploys create srv-dcavbth0ttls739kncgg --confirm -o json` at 00:10:54 (migrations already applied) | `✓ Ready` on `0.0.0.0:10000` at 00:11:49, 55 s in | its first stall, at 00:10:54, already read `GET /api/heartbeat on port 3000 … No port answered HTTP during startup discovery`: no discovery ran. See the outcome line below the table |
| `qa-20261206-f616-late30` (`srv-dcavet90ttls739kndm0`), control | `POST /v1/services`, same image, `dockerCommand` `sh -c 'echo late-start-30 port=$PORT; sleep 30; echo binding $PORT; exec node -e "<http server on process.env.PORT>"'` (the pinned CLI refuses `--start-command` off native runtimes) | started 00:02:11, `binding 10000` at 00:02:41 | `==> Detected service running on port 10000`, `live` at 00:02:53; `openPorts [10000]`; URL `200 ok` |
| `qa-20261206-f616-late150` (`srv-dcavetauip2c738g6qr0`) | the same with `sleep 150` | started 00:02:10, `binding 10000` at 00:04:40 | `dep-dcavetauip2c738g6qrg` `live` at 00:04:51 with `==> Your service is live 🎉` and `==> Available at your primary URL …`, no `Detected` line; REST `port: 3000`, `openPorts [3000]`, GraphQL `portDetected: false`; the URL answered `502 Bad Gateway` on every read from 00:04:51 to 00:19 |
| same, redeployed | `PATCH /v1/services/<id>` to `sleep 5`, then `bex deploys create … --confirm -o json` at 00:16:55 | `binding 10000` at 00:17:19 | stall `…waiting: a TCP connect to port 3000. … Nothing accepted a TCP connection on port 3000, the primary port selected from the image's declared TCP ports (3000). Bind the server to 0.0.0.0 on one of those ports, or set the service's port to the one it listens on. … No port answered HTTP during startup discovery`; still `update_in_progress` at 00:19:45 |

- Umami's redeploy `dep-dcavj3iuip2c738g6sk0` ended `update_failed` at 00:25:56 with `==> Timed Out`, `timedOutSeconds: 900` and the same `GET /api/heartbeat on port 3000` reason, 14 minutes after its process was listening on 10000.

The late150 stall walked `No port answers HTTP yet; continuing to scan while the container starts` (00:02:49), `Detecting the container's HTTP port` (00:03:09) and `…waiting: a TCP connect to any open port on the instance` (00:03:49), and its deploy log printed `==> No open ports detected, continuing to scan...` at 00:02:47, 00:03:47 and 00:04:47. While the first deploys waited, the URLs answered `502` with `x-render-routing: no-deploy` (w9-routine/m789's first-deploy answer).

**Root cause (traced, operator source at the pin):**

- `webHTTPDiscoveryWindow = 90 * time.Second` (`lego/operator/internal/controller/web_image_http.go:40`). Once it passes with no port answering HTTP, `selectWebImageHTTP` (`:134`, the window test at `:171`) commits `HTTPSelectionFallback` (`:212`) on the network's primary port, the image's first declared `EXPOSE` port. After that `webImageHTTPSelectionPending` is false and nothing probes again for this release.
- Since w4/615 the process gets `PORT=10000` whatever the image declares (`imageNetworkProcessPort`, `lego/operator/internal/controller/image_network.go:255`, called at `:334`; [ADR004 § Web services on their image's port](../../../../docs/ADR004-app-deployment.md)). So for an image that reads `PORT`, the `EXPOSE` fallback is a port nothing listens on. Before w4/615, `PORT` was the selected port and the fallback was right. m141's README says the 90-second window and the fallback are bex policy, not Render's.
- `retainWebHTTPSelection` (`web_image_http.go:86`, the branch at `:100`) keeps any non-empty selection, `fallback` included, for every later release of the same image (`retainableWebHTTPSelection` compares image, configured port and `ProcessPORT`, not the command). So a redeploy that listens on `$PORT` in 5 s is still probed and routed on 3000.
- A first release with no Health Check Path is started with the any-open-port check (`healthProbeOpenPortHandler`, `lego/operator/internal/controller/health_probe.go:76`, chosen at `deployment_projection.go:531-532`). It passes on 10000 while routing, the Services and `openPorts` stay on the fallback port 3000, so the release settles `live` and serves `502`.

**Render:**

- "The default value of `PORT` is `10000` for all Render web services", and "If you bind your HTTP server to a different port, Render is _usually_ able to detect and use it. If Render fails to detect a bound port, your web service's deploy fails" ([web-services § Port binding](https://render.com/docs/web-services#port-binding), read 2026-12-07). Render's docs never mention `EXPOSE`.
- Render's troubleshooting page names the failure "`Port scan timeout reached`: … Render's port scan timed out before your service started listening on a port" ([troubleshooting-deploys](https://render.com/docs/troubleshooting-deploys), read 2026-12-07). So a service that starts listening while the scan runs is served.
- Render's scan runs about five minutes: deploy logs users posted show `==> No open ports detected, continuing to scan...` once a minute, five times, then `==> Port scan timeout reached …` about five minutes after the first ([w8-routine/385](../385.md), [ADR018 § Logs](../../../../docs/ADR018/logs.md)); bex's own deploy log narrates that cadence (w8-routine/389). That it would detect a port bound at 100 s or 150 s is inferred from that cadence, not observed on Render.
- Render's `render-examples/umami` template runs this image as a web service with `healthCheckPath: /api/heartbeat` and no `PORT`, and its README says to log in "when the deploy is live". So on Render the health check follows the port the process listens on, not the image's `EXPOSE 3000`.

**Dedupe:** w9-routine/072 (done) fixed the port scan itself; w8-routine/m141 (done) designed the window and the fallback; w4/m350 (done) the single roll; w6/184 (done) walked this template on Starter, where Umami listens well inside 90 s; w8-routine/394 (blocked) is a localhost-only listener read `live` once, a different path; w34-routine/373 (open) is `PortMode` not updated on source changes. None covers a listener that appears after the window or the kept fallback. Searched `.pm` and `docs` for `fallback port`, `HTTPSelectionFallback`, `webHTTPDiscoveryWindow`, `discovery window`, `EXPOSE`, `umami`.

**Workaround today (verified):** set `PORT` on the service to the port the image declares, which turns detection off (w8-routine/416). `PUT /v1/services/srv-dcavbth0ttls739kncgg/env-vars/PORT` `{"value":"3000"}` and `bex deploys create` at 00:26:09 went `live` at 00:27:35; `/api/heartbeat` answered 200 and Umami's first login (`POST /api/auth/login`, the README's default user) returned a token, so the Postgres and Key Value internal URLs worked.

**Unverified:** that Render serves a port first bound 100–150 s in (inferred from its scan cadence above); whether Render overrides an image's own `ENV PORT` with 10000 (it does not change the fix: bex gives the process 10000); how many production services sit on a `fallback` choice today (t004 counts them).
