# w37 · m1149 — An edge roll lets an HTTP request in flight finish, as Render's edge does

**Worker:** worker37 **Goal:** a tenant-edge roll stops cutting the uploads and answers it carries. An old edge pod takes no new connection. It finishes each HTTP request in flight for up to 16,800 s, which is Render's longest measured upload (10,800 s) plus its 100-minute answer. It ends an upgraded connection 10 s into its drain, as Cloudflare's code releases end WebSockets. Its meters are scraped until it exits, and it exits once its last request ends. Today every request still open 10 s after the old pod's preStop minute is cut, and that has happened five or more times a day. **Status:** todo (t001 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Confirm the drain and what a roll does past it — **DONE** | 30m | — |
| [t002](t002.md) | bex's Traefik build ends an upgraded connection early in a drain | 1h30m | t001 |
| [t003](t003.md) | What a draining edge pod serves is metered | 2h | t001 |
| [t004](t004.md) | Production's HTTP entrypoints drain for the bound | 45m | t002, t003 |
| [t005](t005.md) | Prove the drain with the published image in Docker | 45m | t004 |
| [t006](t006.md) | Live check across an edge roll in `bex-canary` | 45m | t005 |
| [t007](t007.md) | Simplify | 20m | t002, t003, t004 |
| [t008](t008.md) | Test coverage | 45m | t002, t003, t004 |
| [t009](t009.md) | Closeout | 10m | t006, t007, t008 |

Total: **9 tasks, ~7h30m**, plus the wait for an edge roll during t006's trickle.

## The drain this takes (proposed 2026-12-26 at `c736807a93`; t001 confirms it)

- **What Render keeps.** On Render, a 1 KiB/5 s upload of 6,235 s ([w37/001](../done/001.md)) and one of 10,800 s (w37/m1148/t001, [slow-uploads.md](../../../docs/render-artifacts/slow-uploads.md)) both passed whole. Render documents HTTP answers of up to 100 minutes ([render-vs-vercel-comparison](https://render.com/docs/render-vs-vercel-comparison#long-running-requests-and-jobs)). Render's edge is Cloudflare, which "may restart servers, which terminates WebSockets connections" when it releases code ([developers.cloudflare.com/network/websockets](https://developers.cloudflare.com/network/websockets/), read 2026-12-26). Render tells WebSocket clients to "include logic to reconnect", because "platform maintenance" interrupts them ([render.com/docs/websocket](https://render.com/docs/websocket), read 2026-12-26).
- **The HTTP drain.** `web` and `websecure` get `transport.lifeCycle.graceTimeOut: 16800s`, which is `readTimeout` (10,800 s) plus 6,000 s for the answer. `terminationGracePeriodSeconds` becomes 16,920: the preStop minute, the drain, and a minute for Traefik's own close. The `ssh` entrypoint keeps its hour. A 100-minute drain would not cover the 3-hour read that w37/m1148 shipped.
- **Upgraded connections end 10 s into the drain, as they do now.** Traefik's `graceTimeOut` covers them too. Its connection tracker waits for every connection the entrypoint accepted, a hijacked WebSocket included (`pkg/server/server_entrypoint_tcp.go:365` at v3.7.17). Without t002, any WebSocket would keep an old pod alive for the whole drain, and its frames would go unmetered (below).
- **A request past the drain.** At 16,800 s Traefik closes the entrypoint's servers and the connections still tracked (`server.Close()` and `tracker.Close()`, `server_entrypoint_tcp.go:340` and `:374`):
  - a request still being read gets no answer, because its connection closes;
  - an answer still being written stops short;
  - an HTTP/2 stream ends with its connection.

  The kubelet's `SIGKILL` at 16,920 s backs that up. A request still running at that point is an upload longer than any measured on Render, an answer the app had not started after 100 minutes, or a streaming answer (a long download, server-sent events). Render documents none of these. A new connection never reaches the old pod: its listeners close at `SIGTERM`, after the preStop minute, as they already do for SSH ([ADR035 § Sessions across an edge roll](../../../docs/ADR035-ssh.md#sessions-across-an-edge-roll-w6164)).

## What the drain touches (checked 2026-12-26 at `c736807a93`)

- **Metering.** `traefik_router_responses_bytes_total` is the HTTP egress source (`egressquery.App`, `lego/backend/internal/egressquery/query.go:99`), and Traefik adds an answer's bytes to it only when the request ends (`pkg/middlewares/metrics/metrics.go:184`). At `SIGTERM` every entrypoint shuts down at once, `metrics` included (`server_entrypoint_tcp.go:148`). The `traefik`, `traefik-websocket-meter` and `traefik-request-hold` scrape jobs keep Ready pods only (`deploy/gitops/base/prometheus.yaml`, from the comment above `job_name: traefik`). So no request that ends on a draining pod is ever billed. Today that means what ends within 10 s. With the drain, it means every request in flight at a roll. The SNI proxies' drains had the same problem, solved by a drained gauge and per-target health (w6/155, `targetHealth`, `query.go:282`).
- **Stacked drains.** The edge rolled at 02:33Z, 03:14Z, 04:22Z, 05:19Z, 07:26Z, 14:50Z, 15:31Z, 19:21Z and 20:37Z on 2026-12-26. An old pod with one long request open lives up to 16,920 s, so the pods of several releases can share a node. Each has its own `bex-request-hold` emptyDir (`sizeLimit: 3Gi`, of which the plugin keeps at most 2 GiB) and its own memory. The platform nodes had 14.5–28.7 GiB of disk free (w37/m1148). The topology spread already ignores terminating pods and counts one release at a time (`matchLabelKeys`).
- **Node drains.** The `bex-platform` MachineDeployment sets no `nodeDrainTimeout` (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`), and Cluster API's default is no limit. So replacing a platform node waits for its edge pod's drain, up to the grace period. ADR035 accepted the same for the SSH hour.
- **Alerts.** `PlatformDeploymentNotReady` reads available replicas and `PlatformPodCrashLooping` reads crash loops (`deploy/gitops/base/rules/alerting_rules.yml`). Neither counts a terminating pod, and `EdgeRequestHold*` read the scrape of Ready pods. No rule fires for a pod that drains for hours.
- **The answer wait.** No tenant route sets `forwardingTimeouts.responseHeaderTimeout`, and Traefik's default for it is 0, meaning no timeout (`pkg/config/dynamic/http_config.go:604`). The Free wake path has its own limit (the activator's `proxyResponseHeaderTimeout`). Outside it, an awake app's answer may have no edge deadline at all, while [ADR022](../../../docs/ADR022-tenant-isolation.md#renders-upload-edge-w37m1148-2026-12-26) says it "keeps its 100 minutes". t001 checks this.

## Definition of done

1. On production, a 1 KiB/5 s upload to a disposable Free web service in `bex-canary`, trickled across an edge roll, keeps going and gets its 200 with every byte. The old pod that carried it exits within seconds of its last open request, or at the bound; its exit time is checked against its access log. A connection opened after the roll is served by a new pod.
2. During that roll, a WebSocket held on an old pod ends about 10 s into the drain, and the client's reconnect is served by a new pod.
3. An answer that ends on a draining edge pod is counted in its service's HTTP egress (`egressquery` `Billed`), and the roll's hour passes `Health`. A test shows both, and the fixture's hour on production passes.
4. Guards fail with each behavior reverted:
   - The rendered-release guard (`scripts/edge-ssh-drain-validate.sh` or its successor) refuses a production HTTP drain under 16,800 s, a pod grace below the preStop pause plus the longest drain plus the margin, and an HTTP drain on the base edge, which rolls with `Recreate`.
   - A Docker test on the pinned image shows that an upload in flight at `SIGTERM` gets its 200 and the process exits after it. It also shows that an upgraded connection ends early, and that a request still running at a scaled-down bound is cut as recorded above.
5. The docs record the result:
   - [ADR022](../../../docs/ADR022-tenant-isolation.md#bounded-request-reading-at-the-tenant-edge-w8-routine207-2026-10-28) records the drain and what a roll does past it.
   - ADR035's "Its HTTP entrypoints keep their default 10 s" is replaced.
   - [ADR018's `Request duration / upload timeout` row](../../../docs/ADR018/services-lifecycle.md#services--lifecycle) and [slow-uploads.md](../../../docs/render-artifacts/slow-uploads.md) item 4 record the live result.
   - [w37/m1148](../blocked/m1148/README.md)'s gate names this milestone's outcome.

## Source + Goal linkage

- **Source:** [w37/061](../done/061.md), filed from [w37/001](../done/001.md)'s paired run on 2026-12-26. An edge roll's 10 s HTTP drain cut a bex upload at 3,127.8 s, while Render's edge kept the same upload open. w37/m1148/t004's two 6,600 s trickles ([w37/m1148](../blocked/m1148/README.md)) were cut the same way, at 2,167.8 s (the 15:31Z roll) and 4,520.16 s (the 20:37Z roll, w8-routine/530's bex.19). That milestone raised the whole-request read to 10,800 s, which the note's 100-minute drain would not cover.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). Every `*.onbex.co` host and custom domain goes through this edge, and every change to the edge's values, plugins or image rolls it.
- **Expected outcome:** an upload or a long answer survives the edge's own releases, as it does on Render. A WebSocket ends at a roll and reconnects, as it does at Cloudflare's releases. Bandwidth served by a draining pod is billed.
- **Why now:** this blocks w37/m1148's last definition-of-done item, the 6,600 s trickle, which cannot be planned around rolls that come several times a day. The note was sized at ~1h, but the drain also has to cover upgraded connections, metering, stacked drains and node drains, which adds up to more than one sitting.
- **Render parity task omitted:** the change is at the tenant edge, which no REST, GraphQL, MCP or dashboard surface exposes. t006 checks the live edge against Render's measured behavior instead.
