# w37 · m1149 — An edge roll lets an HTTP request in flight finish, as Render's edge does

**Worker:** worker37 **Goal:** a tenant-edge roll stops cutting the uploads and answers it carries. An old edge pod takes no new connection. It finishes each HTTP request in flight for up to 16,800 s, which is Render's longest measured upload (10,800 s) plus its 100-minute answer. It ends an upgraded connection 10 s into its drain, as Cloudflare's code releases end WebSockets. Its meters are scraped until it exits, and it exits once its last request ends. Today every request still open 10 s after the old pod's preStop minute is cut, and that has happened five or more times a day. **Status:** blocked (t001 to t005, t007 and t008 done: production drains for 16,800 s since 2027-01-02T08:42Z, at most four old pods to a node; t006 showed the definition of done's second and third items on production, and waits for an edge roll to show the first)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Confirm the drain and what a roll does past it — **DONE** | 30m | — |
| [t002](done/t002.md) | bex's Traefik build ends an upgraded connection early in a drain — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | What a draining edge pod serves is metered — **DONE** | 2h | t001 |
| [t004](done/t004.md) | Production's HTTP entrypoints drain for the bound — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Prove the drain with the published image in Docker — **DONE** | 45m | t004 |
| [t006](t006.md) | Live check across an edge roll in `bex-canary` | 45m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t002, t003, t004 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t002, t003, t004 |
| [t009](t009.md) | Closeout | 10m | t006, t007, t008 |

Total: **9 tasks, ~7h30m**, plus the wait for an edge roll during t006's trickle.

## The drain this takes (proposed 2026-12-26 at `c736807a93`; t001 confirms it)

- **What Render keeps.** On Render, a 1 KiB/5 s upload of 6,235 s ([w37/001](../../done/001.md)) and one of 10,800 s (w37/m1148/t001, [slow-uploads.md](../../../../docs/render-artifacts/slow-uploads.md)) both passed whole. Render documents HTTP answers of up to 100 minutes ([render-vs-vercel-comparison](https://render.com/docs/render-vs-vercel-comparison#long-running-requests-and-jobs)). Render's edge is Cloudflare, which "may restart servers, which terminates WebSockets connections" when it releases code ([developers.cloudflare.com/network/websockets](https://developers.cloudflare.com/network/websockets/), read 2026-12-26). Render tells WebSocket clients to "include logic to reconnect", because "platform maintenance" interrupts them ([render.com/docs/websocket](https://render.com/docs/websocket), read 2026-12-26).
- **The HTTP drain.** `web` and `websecure` get `transport.lifeCycle.graceTimeOut: 16800s`, which is `readTimeout` (10,800 s) plus 6,000 s for the answer. `terminationGracePeriodSeconds` becomes 16,920: the preStop minute, the drain, and a minute for Traefik's own close. The `ssh` entrypoint keeps its hour. A 100-minute drain would not cover the 3-hour read that w37/m1148 shipped.
- **Upgraded connections end 10 s into the drain, as they do now.** Traefik's `graceTimeOut` covers them too. Its connection tracker waits for every connection the entrypoint accepted, a hijacked WebSocket included (`pkg/server/server_entrypoint_tcp.go:365` at v3.7.17). Without t002, any WebSocket would keep an old pod alive for the whole drain, and its frames would go unmetered (below).
- **A request past the drain.** At 16,800 s Traefik closes the entrypoint's servers and the connections still tracked (`server.Close()` and `tracker.Close()`, `server_entrypoint_tcp.go:340` and `:374`):
  - a request still being read gets no answer, because its connection closes;
  - an answer still being written stops short;
  - an HTTP/2 stream ends with its connection.

  The kubelet's `SIGKILL` at 16,920 s backs that up. A request still running at that point is an upload longer than any measured on Render, an answer the app had not started after 100 minutes, or a streaming answer (a long download, server-sent events). Render documents none of these. A new connection never reaches the old pod: its listeners close at `SIGTERM`, after the preStop minute, as they already do for SSH ([ADR035 § Sessions across an edge roll](../../../../docs/ADR035-ssh.md#sessions-across-an-edge-roll-w6164)).

## What the drain touches (checked 2026-12-26 at `c736807a93`)

- **Metering.** `traefik_router_responses_bytes_total` is the HTTP egress source (`egressquery.App`, `lego/backend/internal/egressquery/query.go:99`), and Traefik adds an answer's bytes to it only when the request ends (`pkg/middlewares/metrics/metrics.go:184`). At `SIGTERM` every entrypoint shuts down at once, `metrics` included (`server_entrypoint_tcp.go:148`). The `traefik`, `traefik-websocket-meter` and `traefik-request-hold` scrape jobs keep Ready pods only (`deploy/gitops/base/prometheus.yaml`, from the comment above `job_name: traefik`). So no request that ends on a draining pod is ever billed. Today that means what ends within 10 s. With the drain, it means every request in flight at a roll. The SNI proxies' drains had the same problem, solved by a drained gauge and per-target health (w6/155, `targetHealth`, `query.go:282`).
- **Stacked drains.** The edge rolled at 02:33Z, 03:14Z, 04:22Z, 05:19Z, 07:26Z, 14:50Z, 15:31Z, 19:21Z and 20:37Z on 2026-12-26. An old pod with one long request open lives up to 16,920 s, so the pods of several releases can share a node. Each has its own `bex-request-hold` emptyDir (`sizeLimit: 3Gi`, of which the plugin keeps at most 2 GiB) and its own memory. The platform nodes had 14.5–28.7 GiB of disk free (w37/m1148). The topology spread already ignores terminating pods and counts one release at a time (`matchLabelKeys`).
- **Node drains.** The `bex-platform` MachineDeployment sets no `nodeDrainTimeout` (`infra/clusterapi/overlays/hetzner-caph/cluster.yaml`), and Cluster API's default is no limit. So replacing a platform node waits for its edge pod's drain, up to the grace period. ADR035 accepted the same for the SSH hour.
- **Alerts.** `PlatformDeploymentNotReady` reads available replicas and `PlatformPodCrashLooping` reads crash loops (`deploy/gitops/base/rules/alerting_rules.yml`). Neither counts a terminating pod, and `EdgeRequestHold*` read the scrape of Ready pods. No rule fires for a pod that drains for hours.
- **The answer wait.** No tenant route sets `forwardingTimeouts.responseHeaderTimeout`, and Traefik's default for it is 0, meaning no timeout (`pkg/config/dynamic/http_config.go:604`). The Free wake path has its own limit (the activator's `proxyResponseHeaderTimeout`). Outside it, an awake app's answer may have no edge deadline at all, while [ADR022](../../../../docs/ADR022-tenant-isolation.md#renders-upload-edge-w37m1148-2026-12-26) says it "keeps its 100 minutes". t001 checks this.

## Definition of done

1. On production, a 1 KiB/5 s upload to a disposable Free web service in `bex-canary`, trickled across an edge roll, keeps going and gets its 200 with every byte. The old pod that carried it exits within seconds of its last open request, or at the bound; its exit time is checked against its access log. A connection opened after the roll is served by a new pod.
2. During that roll, a WebSocket held on an old pod ends about 10 s into the drain, and the client's reconnect is served by a new pod.
3. An answer that ends on a draining edge pod is counted in its service's HTTP egress (`egressquery` `Billed`), and the roll's hour passes `Health`. A test shows both, and the fixture's hour on production passes.
4. Guards fail with each behavior reverted:
   - The rendered-release guard (`scripts/edge-drain-validate.sh`) refuses a production HTTP drain under 16,800 s, a pod grace below the preStop pause plus the longest drain plus the margin, and an HTTP drain on the base edge, which rolls with `Recreate`.
   - A Docker test on the pinned image shows that an upload in flight at `SIGTERM` gets its 200 and the process exits after it. It also shows that an upgraded connection ends early, and that a request still running at a scaled-down bound is cut as recorded above.
5. The docs record the result:
   - [ADR022](../../../../docs/ADR022-tenant-isolation.md#bounded-request-reading-at-the-tenant-edge-w8-routine207-2026-10-28) records the drain and what a roll does past it.
   - ADR035's "Its HTTP entrypoints keep their default 10 s" is replaced.
   - [ADR018's `Request duration / upload timeout` row](../../../../docs/ADR018/services-lifecycle.md#services--lifecycle) and [slow-uploads.md](../../../../docs/render-artifacts/slow-uploads.md) item 4 record the live result.
   - [w37/m1148](../m1148/README.md)'s gate names this milestone's outcome.

## Source + Goal linkage

- **Source:** [w37/061](../../done/061.md), filed from [w37/001](../../done/001.md)'s paired run on 2026-12-26. An edge roll's 10 s HTTP drain cut a bex upload at 3,127.8 s, while Render's edge kept the same upload open. w37/m1148/t004's two 6,600 s trickles ([w37/m1148](../m1148/README.md)) were cut the same way, at 2,167.8 s (the 15:31Z roll) and 4,520.16 s (the 20:37Z roll, w8-routine/530's bex.19). That milestone raised the whole-request read to 10,800 s, which the note's 100-minute drain would not cover.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Every `*.onbex.co` host and custom domain goes through this edge, and every change to the edge's values, plugins or image rolls it.
- **Expected outcome:** an upload or a long answer survives the edge's own releases, as it does on Render. A WebSocket ends at a roll and reconnects, as it does at Cloudflare's releases. Bandwidth served by a draining pod is billed.
- **Why now:** this blocks w37/m1148's last definition-of-done item, the 6,600 s trickle, which cannot be planned around rolls that come several times a day. The note was sized at ~1h, but the drain also has to cover upgraded connections, metering, stacked drains and node drains, which adds up to more than one sitting.
- **Render parity task omitted:** the change is at the tenant edge, which no REST, GraphQL, MCP or dashboard surface exposes. t006 checks the live edge against Render's measured behavior instead.

## Parked 2026-12-26: what a 16,800 s drain costs a platform node's replacement

Each cost the drain brings, with what settles it:

- **WebSockets held open: settled.** `traefik-patches/0009` (bex.21, `2cf598e69a`) closes an upgraded connection `upgradedGraceTimeOut` into a drain. Set to `10s`, a WebSocket ends where every edge roll has ended one since w6/164. In Docker on the published bex.21 index (`sha256:35da6083…`) a WebSocket ended 2.22 s into a 20 s drain with a 2 s bound, and lived 20.1 s with the flag removed.
- **A draining pod's answers unbilled: settled.** `traefik-patches/0010` keeps the metrics entrypoint until the others have drained and a scrape has read `bex_edge_drained` (the process exited 1.0 s after that scrape in Docker, or 30 s after the bound with nobody scraping). The `traefik` and `traefik-request-hold` jobs scrape a draining pod, and `egressquery` judges the HTTP source pod by pod, which also bills the roll hours the fleet gate skipped (14 of 26 hours on 2026-12-25/26). Shipped in `bde185f8ee`; the hours bill from the first roll whose old pods run bex.21.
- **Pods stacking across rolls: bounded by the drain, and visible.** An old pod exits once its last request ends (Docker: 14.40 s after `SIGTERM` for an upload that ended at 12.04 s). With a week's traffic most old pods would leave within about 2 minutes, since bex's own `/mcp` streams end at 125 s; an `api.bex.co` `/v1/logs/subscribe` stream (seen up to 24,877 s), a tenant download (up to 3,599 s) or a long upload keeps one up to the bound. At 11 rolls a day a node could then carry about five releases' pods for 4 h 42 min. An edge pod used 137–144 MiB (`kubectl top`, 2026-12-26; nodes at 46–65% of 7.5 GiB), and each draining pod's held uploads stay within its own 256 MiB and 2 GiB room, now scraped while it drains so `EdgeRequestHold*` see them. Edge pods request no resources, so stacked pods never keep a new one from scheduling.
- **Longer node drains: the open question.** `bex-platform` sets no `nodeDrainTimeout` (Cluster API's default is no limit), and its MachineDeployment replaces one node at a time. A node's drain waits for its edge pod's drain: about 2 minutes with the traffic above, up to an hour today for an SSH session (ADR035), and up to the pod's grace, 16,920 s (4 h 42 min), once `web` and `websecure` drain for 16,800 s. A three-node roll could then take about 14 hours, and `app-cluster.yml`'s fleet wait (`TIMEOUT_SECONDS`, 3,600 s) would fail first while the roll goes on. Platform rolls are rare (Kubernetes and kernel upgrades; `rolloutAfter` 2026-11-12 was the last).

**Gate: the user's answer.** How long may replacing a platform node wait for its edge pod to finish an upload or a stream?

- **(A) Up to the pod's grace, 4 h 42 min a node** (recommended): node drains wait for the edge as they already wait an hour for SSH, uploads survive platform maintenance too, and the fleet wait in `app-cluster.yml` is raised to cover a roll. Ship w37/m1149/t004 as written.
- **(B) The SSH hour**: an edge pod whose node is being drained ends its HTTP drain an hour in (a build: the edge reads its node's cordon, or drain-guard shortens the pod's grace), so a node waits at most what ADR035 accepted, and an upload or stream older than an hour on a node being replaced is cut, as every one is today at 10 s.
- **(C) `nodeDrainTimeout` on `bex-platform`**: not recommended. Past it Cluster API deletes the machine whatever its PodDisruptionBudgets say, OpenBao's Raft members and the platform databases included.

**Next, once answered:** pin bex.21 or a later build that carries `traefik-patches/0009` and `0010`, after w8-routine/531 has pinned bex.20: its `traefik-patches/0008` changes how a compressible answer is framed, which `TestHeaderOrderOnTheDeployedTraefik` and the deployed-Traefik tests still read the old way on bex.21. The pin commit sets `upgradedGraceTimeOut=10s` on `web` and `websecure` in base values, updates `edgeTraefikImage`, restores the guard's upgraded-bound check and ships `scripts/test_edge_drain.py` with its gitops step (all in stash `loopx/w37/m1149`). Then w37/m1149/t004 with the answer, and w37/m1149/t006 across the roll after it.

## 解阻记录 2027-01-02（用户决定，`/unblock w37` D1）

- **涉及：** w37/m1149/t002 到 w37/m1149/t009，以及等它的 [w37/m1148](../m1148/README.md)。**来源：** 用户决定。**核查版本：** `origin/main` `c20b55818c`。
- **采用：** 上文的 (A)。更换一台平台节点时，最多等它的边缘 pod 4 小时 42 分（pod 的 grace，16,920 s），让上面的上传或流传完。
- **对标：** Render 的边缘让 10,800 s 的上传完整通过，并支持最长 100 分钟的应答（上文「What Render keeps」）。(A) 在边缘滚动和节点更换时都与它一致。
- **用户接受的取舍：** 最坏情况下，三台平台节点全部换完约 14 小时；按平时的流量，一台约 2 分钟。
- **剩余条件：** 无。

**2026-12-26 之后变了的事实（worker 先看这里）：**

- **不用再 pin bex.21。** w8-routine/531 已完成，生产边缘早已越过 bex.21（`BEX_REVISION` 现为 74），`traefik-patches/0009` 和 `0010` 都在其中。t002 只剩在 `web` 和 `websecure` 上设 `upgradedGraceTimeOut: 10s`。
- **暂存 `loopx/w37/m1149` 在克隆 `bex-w37` 里，不在别的检出里。** 有用的是守卫的 upgraded-bound 检查、`scripts/test_edge_drain.py` 和它的 gitops 步骤；其中的镜像 digest 已过时，不要带过来。`scripts/test_edge_drain.py` 要在当前 pin 的镜像上重跑。
- **「Edge pods request no resources」已不成立。** 生产 overlay 现在给边缘 pod 256 MiB 的 memory request 和 1,536 MiB 的 limit，所以排空中的旧 pod 会占调度额度。
- **滚动比当时估的 11 次/天更不均匀。** 动到边缘 values、插件或生产 overlay 的提交，2026-12-28 到 2027-01-01 每天是 7、27、15、2、8 次（不是每次都会滚动）。

**worker 下一步：**

1. w37/m1149/t004 第 3 步按上面两条重算叠加：一台平台节点上同时有多少个排空中的旧 pod，内存和 memory request 是否仍容得下新 pod。容不下就先解决（例如调整 request，或限制同时排空的代数），再发 16,800 s。新 pod 必须总能调度。
2. 按 (A) 完成 t004，并调高 `app-cluster.yml` 调用的 `scripts/ops/wait-capi-rollout.sh` 的 `TIMEOUT_SECONDS`（现为 3,600 s），让它覆盖一次完整的节点滚动。不设 `nodeDrainTimeout`。
3. 之后是 t005，再是 t006：在 `bex-canary` 里让一次不短于 6,600 s 的慢速上传跨过一次边缘滚动。它同时满足 w37/m1148/t004 的第二项。

**可观察的验收：** 上文的 Definition of done 不变。

## Parked again 2027-01-02: the live upload's `200`

Everything is shipped and live. A new pod always has room beside the draining ones, because at most four old pods drain on a node (w37/m1149/t004). What is left is w37/m1149/t006's first item. The upload that the 09:31Z roll caught went on for 52 minutes on the draining pod, and then the machine that sent it lost its network. The uploads started after that met no edge roll in the two hours to 12:25Z.

**Gate: the next edge roll that falls inside a trickle**, never one made by hand. The edge rolled 75 times from 2026-12-27 to 2027-01-01, 4 to 26 times a day, so rerun t006 as its `How to rerun it` says at a busier hour, from 2027-01-02T20:00Z, and then close with t009.
