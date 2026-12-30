# w22 · m1175 — A web deploy goes live within seconds of its app listening: a 1 s startup check for every web service, and port detection at Ready

**Worker:** worker22 **Goal:** a web deploy goes live within a few seconds of its app answering, as disk services already do, without the 10 s startup check period or the fixed 20 s wait before an image's port is detected. **Status:** blocked (t001, t002, t005, t006 done in `fe9168f6a6`; t003 and t004 done 2026-12-29: the 14-day reading misses definition of done 2 and 3, the README names why, and [w22/174](../../done/174.md) and [w22/175](../../done/175.md) follow; point 2's reading rule decided 2026-12-30; t007 waits for w22/m1236's 14 days on production, `date gate: 2027-01-13T03:00Z`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Every service with a startup check gets a 1 s period and the same total deadline, adopted at its next deploy as m547 did — **DONE** | 1h | — |
| [t002](done/t002.md) | Port detection runs at Ready when the HTTP port found is the lowest open listener, and keeps the 20 s grace otherwise — **DONE** | 2h | — |
| [t003](done/t003.md) | Production: app start → live over 14 days, by configured and detected port — **DONE** | 1h | t001, t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~5h35m**.

## Definition of done

1. Tests: every web service's startup probe has a 1 s period and the same total deadline as today; port detection adopts a single-port image's listener at its first scan; a multi-port image whose lowest listener is not HTTP still waits the grace and picks its HTTP port ([w8-routine/m141](../../../w8-routine/done/m141/README.md)).
2. On production, over 14 days after the pin: app start → live has a p50 of at most 3 s for configured-port web deploys (before: 8.5 s). A deploy whose app answered its own health check with an HTTP error status after it listened is read from its first passing check instead of its start (decided 2026-12-30, below).
3. Over the same 14 days: a p50 of at most 5 s for image deploys whose lowest listener is the HTTP port (before: 22 to 27 s), and no deploy goes live on the wrong port.

## Progress (2026-12-15)

- **t001, t002, t005, t006 done.**
  - **Startup check (t001).** Every service with a startup check runs it every second with the 15-minute budget (`startupPeriodSeconds`, 1 s × 900), as disk services have since [w6/m547](../../../w6/done/m547/README.md). A stored 10 s template keeps it until the service's next deploy, restart or settings change, so the operator upgrade rolls no service. Readiness (5 s × 3) and liveness (10 s × 6) are unchanged.
  - **Port at Ready (t002).** A rolling web image candidate inside the 20 s grace is looked at once, when it is Ready. Its port is chosen then when its node's listener reader names the lowest port it listens on (Render's reserved ports aside) and that port is the one the scan after the grace would choose: the lowest declared port answering HTTP, else the lowest listener that does. Every other candidate keeps the grace and the scans: RabbitMQ's epmd-first start, a lower listener that has not answered yet, an image whose lowest listener is HTTP but which declares a higher one that is too, and a node with no reader, which is not swept for it. `Recreate` keeps w6/162's choice at Ready. The log's `Detected HTTP on port N; serving it` line is unchanged.
  - **Records.** ADR004 (the startup probe, the disk section), ADR089 § HTTP-aware public-port selection and ADR018's open-ports row.
  - **t005, t006.** `/simplify` shared the detected-port line between both choice paths, generalized the test listeners and dropped a hollow check. Each test was checked by breaking its behavior, eight breaks in all (t006).
- **Expected on production.** A configured-port web deploy's startup check passes within about 1 s of its server listening, where it waited up to 10 s. An image deploy whose lowest listener answers HTTP has its port chosen within about a second of Ready, where it waited for the grace (20 s from the container's start).
- **Side effect to check in t004.** A stall diagnosis waits for one probe period plus its timeout (`probeHadTimeToFail`). For a web service whose server is not yet listening, the deploy log's first `==> No open ports detected, continuing to scan...` line can now come about 6 s after start instead of 15 s, as it already did for disk services.
- **For t003.** Before figures: 30 days to 2026-12-15, `deploys.app_started_at` → `finished_at` for live deploys. Every deploy writes a new template, so each one after the operator upgrade carries the 1 s check; running instances keep 10 s until then. The production operator needs its node listener readers Ready for the port to be chosen at Ready.

## Unblock record (2026-12-15, `/loopx w22`): production runs `fe9168f6a6`, and t003's fixture deploys are timed

- **Affected:** t003 (step 1 done, step 2 waits), then t004 and t007. **Source:** verified evidence, no user decision.
- **The pin gate holds.** Pin `6891292baf61` (commit `196bbabe0e`) carries `fe9168f6a6`, and so did the pin before it, `e65ee82b85b8` (commit `02e4a6c9e7`, 10:00Z), the first to carry it (`8332ebf9be91` does not).
- **When it first ran.**
  - Pin `e65ee82b85b8` moved the operator to `bex-operator@sha256:f2672a87…`, built by deploy run 49507234541 at `e65ee82b85b8`. Its pod took the leader lease at 2026-12-15T10:05:02Z and was Ready at 10:05:15Z. Pin `6891292baf61` replaced it with `sha256:3cd3a891…` at 16:40:41Z, with no gap.
  - So the 14 days run from 2026-12-15T10:05Z to 2026-12-29T10:05Z. No web deploy went live on production between 10:05Z and the fixtures below.
  - `bex-listener-reader` is Ready on all 7 tenant nodes that run services. The 3 tenant nodes without one are build-only (`bex.co/build-only` taint) and run no service.
- **The two groups, as the before figures read them.**
  - _Configured port_: a web service whose `apps.port_mode` is empty, a native runtime (Node, Python, …) or a Docker service still on the older mode. It is checked on its configured port, 10000.
  - _Image_: `web-image-v1`, every Docker web service created since image ports, Git-built or prebuilt. Its HTTP port is detected (`deploys.detected_http_port`).
  - Over the 30 days to 2026-12-15T10:05Z: configured port 37 deploys, p50 8.3 s, none on the free plan; image 22 deploys, p50 22.8 s, 2 on the free plan.
- **Fixture deploys.** The QA user worked in `bex-canary` with a key minted for the run (`qa-20261215-w22-m1175`, revoked). It created three free web services and deployed each one again:
  - `qa-20261215-w22-m1175-node` (`srv-dcgs4fk93tss73cpg1gg`, disposable): `render-examples/express-hello-world`, `node`, no health check path. Configured port, with the kubelet's TCP check.
  - `qa-20261215-w22-m1175-port` (`srv-dcgs1vk93tss73cpg1a0`, disposable): bex's `examples/hello-go`, Docker, health check path `/healthz`. Image group, its port detected as 10000.
  - `qa-20261215-w22-m1175-image` (`srv-dcgs20s93tss73cpg1c0`, disposable): `docker.io/traefik/whoami` `v1.10.3`, then `v1.11.0` and `v1.10.1`. Each is a new image, so each deploy detected its port again.

  Times are UTC on 2026-12-15. Container start and Ready are the kubelet's whole seconds (kube-state-metrics), so a start → live can be up to 1 s shorter than it reads. The port choice is the operator's `Detected HTTP on port N; serving it` line, and live is `deploys.finished_at`.

  | deploy | container started | Ready | port chosen | live | start → live |
  | --- | --- | --- | --- | --- | --- |
  | node, first | 22:45:28 | 22:45:33 | configured 10000 | 22:45:34.466 | 6.5 s |
  | node, redeploy | 22:49:15 | 22:49:19 | configured 10000 | 22:49:19.781 | 4.8 s |
  | hello-go, first | 22:38:34 | 22:38:39 | 10000 at 22:38:39.161 | 22:38:39.719 | 5.7 s |
  | hello-go, redeploy (a new build) | 22:46:51 | 22:46:55 | 10000 at 22:46:55.480 | 22:46:56.147 | 5.1 s |
  | whoami `v1.10.3`, first | 22:36:58 | 22:37:03 | 80 at 22:37:04.170 | 22:37:06.960 | 9.0 s |
  | whoami `v1.11.0`, rolling | 22:42:19 | 22:42:22 | 80 at 22:42:23.086 | 22:42:24.504 | 5.5 s |
  | whoami `v1.10.1`, rolling | 22:46:21 | 22:46:25 | 80 at 22:46:25.605 | 22:46:26.934 | 5.9 s |

- **What the change did.** Every new template carried the 1 s startup check (`periodSeconds: 1`, `failureThreshold: 900`). Every image deploy had its port chosen within 1.2 s of the second its pod turned Ready, 4.1 to 6.2 s after its container started, where the grace waited 20 s. The ports were whoami's 80 and hello-go's 10000, and every public URL answered 200: none went live on the wrong port.
- **Where the rest of the time goes.**
  - _Container start → Ready, 3 to 5 s in every deploy._ The node app listened about 3 s after its container started: on its first deploy the startup check failed 3 times, 1 s apart, then passed. hello-go and whoami listen at once, but their checks are bex's `health-probe` run as an exec probe (hello-go's health check path, whoami's open-port check), and the exec runs inside the instance's CPU limit. On the free plan's 0.1 CPU the kubelet timed each run at 1.2 to 2.3 s on average: startup 1.16 s and 1.81 s, readiness 1.41 s and 2.26 s.
  - Across production's tenant pods, an exec readiness check takes a median 1.25 s per run at 0.1 CPU (8 pods, these fixtures among them), 0.32 s at 0.25 CPU (4), 0.26 s at 0.5 CPU (8) and 0.15 to 0.2 s at 1 and 2 CPU (7). A TCP check takes 1 to 2 ms.
  - _Ready → live, 0.7 to 4.0 s._ The port choice above, then bex-api closed the deploy between 0.5 s before and 2.7 s after the operator logged `app running`.
- **Against the definition of done, so far.** These are seven deploys of free fixtures, not the 14-day reading.
  - Point 3 (image, at most 5 s): hello-go took 5.7 and 5.1 s and the rolling whoami deploys 5.5 and 5.9 s, against a before p50 of 22.8 s. The 20 s grace is gone from each; what is left is mostly the free plan's exec checks.
  - Point 2 (configured port, at most 3 s): node took 6.5 and 4.8 s, against a before p50 of 8.3 s, about 3 s of it the app's own start. The before group had no free deploys, and its apps start as they start, so the 14-day reading decides. If the p50 stays above 3 s, t003 names why (the app's own start, the readiness run after the startup check, bex-api's close) and files the item that follows.
- **For the 14-day reading (t003 step 2).**
  - Read the deploys created from 2026-12-15T10:05:02Z to 2026-12-29T10:05:02Z with `status` `live` or `deactivated`, for web services (`apps.type` empty or `web_service`): `finished_at - app_started_at[1]`.
  - Split them by `apps.port_mode` (empty, `web-image-v1`) and by `deploys.plan`, since a free instance's exec check costs about 1 s more per run.
  - For the wrong port, compare each image deploy's `detected_http_port` with its service's earlier deploys: a change names a deploy to look at.
  - The fixtures above were deleted with their deploys, so they are not in it.
- **Fixtures:** all three free, $0 at list price. `node` lived 22:42:06–22:51:08 (9 min), `port` 22:36:46–22:51:08 (14 min) and `image` 22:36:51–22:51:08 (14 min). Each `DELETE` answered 204 and then `GET` 404. `bex-canary` lists only `hello-go`, no pod or Job of theirs is left, the key is revoked and the QA session is logged out.
- **Remaining gate:** `date gate: 2026-12-29T10:06Z`, which needs nobody. Then t003 step 2, t004 and t007.

## Unblock record (2026-12-29, `/loopx w22`): the date gate passed

- **Affected:** t003 step 2, t004, t007. **Source:** verified evidence, no user decision.
- The date gate of 2026-12-29T10:06Z had passed when the worker ran, at 22:45Z. Production's newest pin, `6bf2db0d4fd7` (commit `baefa155fd`, 19:48Z), carries `fe9168f6a6`.

## 14-day reading (t003 step 2, 2026-12-29): point 2 and point 3 do not hold

- **What was read.** Deploys created from 2026-12-15T10:05:02Z to 2026-12-29T10:05:02Z with `status` `live` or `deactivated`, for web services: `finished_at - app_started_at[1]`. The query ran on the replica `bex-db-2` with `default_transaction_read_only`. The same query over the 30 days before returns the unblock record's before figures: configured port 37 deploys, p50 8.3 s; image 22 deploys, p50 22.8 s.

  | group | before, 30 days | after, 14 days | target |
  | --- | --- | --- | --- |
  | configured port (`apps.port_mode` empty) | 37, p50 8.3 s | 87, p50 3.5 s (p25 2.7 s, p75 6.8 s, p90 8.7 s) | at most 3 s |
  | image (`web-image-v1`), all | 22, p50 22.8 s | 31, p50 7.0 s | — |
  | image, its port detected at this deploy | — | 10, p50 30.6 s | — |
  | image, its lowest listener the HTTP port | — | 8, p50 30.6 s | at most 5 s |
  | image, its port already known (`PORT`, a configured port, or kept for the same image) | — | 21, p50 3.3 s | — |
  | `web-image-configured-v1` | — | 2, 3.1 and 3.3 s | — |

- **Point 2 (configured port, at most 3 s) does not hold: 3.5 s.** By service, before → after:
  - `beancount-cms-v2` (workspace `bex`, Pro, Docker): 15 deploys at p50 7.7 s → 24 at 2.8 s.
  - One customer's Starter Node service: 3 at 9.0 s → 11 at 2.6 s.
  - `block-eden-mono` (`bex`, Starter, Node): 2 at 14.4 s → 10 at 5.8 s. Its Next.js server logs `Ready in 2.2s` 3.1 to 3.3 s after its container starts, and the deploy goes live 1.9 to 2.6 s after that.
  - `eden-cms-v2` (`bex`, Standard, Docker): 14 at 8.0 s → 39 at 7.2 s, 45% of the group. Its 19 deploys up to 2026-12-28T06:00Z had a p50 of 3.2 s. Its 20 since then had 8.4 s, in two bands, 7.2 to 8.9 s (13) and 12.3 to 13.9 s (7), 5 s apart: the check's timeout and the readiness period are both 5 s.
  - Three single deploys: 2.7 s (a customer's Node service), 2.7 s (a `bex-canary` QA fixture) and 4.6 s (`block-eden-mono-1`, Go).
- **Why: `eden-cms-v2`'s own health check.** Since its 2026-12-28 builds, its `/healthz` answers late.
  - On 2026-12-29 at 06:21 its server logged `Listening on: http://localhost:3000/` 1.6 s after its container started, and the deploy went live 12.3 s after that.
  - Its newest deploy, at 22:50 (after the window), started its container at 22:50:09. The startup check then failed 5 times between 22:50:11 and 22:50:14 with `HTTP health check failed with status code 503`, and the instance was Ready at 22:50:15 (pod events).
  - Its pods also log `Readiness probe failed: HTTP health check failed (timed out after 5 seconds)` while serving.
  - Render's health check waits for that path too, so no platform item follows from it.
  - Without its 20 deploys since 2026-12-28 the group's p50 is 3.0 s (67 deploys); 34 of the 87 took at most 3 s.
- **Point 3 (image, lowest listener the HTTP port, at most 5 s) does not hold: 30.6 s.** The 10 image deploys whose port was detected:
  - `metrics-grafana` (`bex`, Starter), 7 deploys, 30.3 to 32.3 s. Its image declares 3000 and 3030 and listens on 3030 alone (its node's listener reader, 2026-12-29). With its health check path `/healthz`, each release's first instance is checked on 3000, never turns Ready, and so is never looked at when it is Ready. The scan after the 20 s grace chooses 3030 (22.5 to 23.6 s after the start), and a second instance, checked on 3030, goes live 5 to 7 s after it starts. Filed as [w22/174](../../done/174.md).
  - `tenant-view-canary` (`bex-canary`, Free), 1 deploy, 4.3 s: port 10000 chosen at Ready, 3.9 s after its start.
  - Two Free deploys in one customer workspace. One opened a lower listener, 8000, beside 10000, so the grace applies by design (40.6 s). The other declares only 10000: it was Ready 15 s after its start, but its port was chosen at the grace (20.5 s) and it went live at 21.0 s. The operator logs nothing when the look at Ready declines, so why it declined is not recorded; w22/174 asks for that line.
- **No deploy went live on the wrong port.** Every image service's `detected_http_port` in the window is the one its earlier deploys had. The only image service whose port ever changed, `bex`'s `metrics-loki-gateway` (80, then 10000), changed when a settings change of 2026-11-03 configured 10000. The t004 fixture's URL answered 200.
- **For the next reading.** Since w27/m1135 (2026-12-21), kube-state-metrics exports no pod start or Ready times, so start → Ready can no longer be told apart from Ready → live in Prometheus. The deploy rows, the operator's `Detected HTTP on port N; serving it` lines in Loki and the pod events of the hour remain.
- **What follows.**
  - Point 3: [w22/174](../../done/174.md), a release with a health check path checked on the port discovery would choose. Then read the image deploys again over 14 days.
  - Point 2: a user decision. Either point 2 keeps counting each service's own health-check wait, and holds only when the services deploying happen to answer at once, or it is read per service or from the first passing check.

## Render parity (t004, 2026-12-29)

- **Fixture.** The QA user worked in `bex-canary` with a key minted for the run (`qa-20261229-d8459f-mcp`, revoked). It created `qa-20261229-d8459f-m1175` (`srv-dcq3moj22cqc738dgg10`, disposable), a Free web service running `docker.io/traefik/whoami` `v1.10.3`, then deployed `v1.11.0` over it. Times are UTC on 2026-12-29. Container start is the kubelet's whole second, the port choice is the operator's `Detected HTTP on port 80; serving it` line, and live is `finishedAt`.

  | deploy | container started | port chosen | live | start → live | on 2026-12-15 |
  | --- | --- | --- | --- | --- | --- |
  | first, `v1.10.3` | 22:59:50 | 22:59:52.736 | 22:59:52.926 | 2.9 s | 9.0 s |
  | rolling, `v1.11.0` | 23:00:23 | 23:00:26.744 | 23:00:27.235 | 4.2 s | 5.5 and 5.9 s |

- **The deploy log.** Both deploys read the same on `GET /v1/logs`, in this order:
  1. `==> Deploy queued` and `==> Deploying image docker.io/traefik/whoami:<tag>`.
  2. `==> Setting WEB_CONCURRENCY=1 by default, based on available CPUs in the instance`.
  3. The app's own `Starting up on port 80`.
  4. `==> Your service is live 🎉` at `finishedAt`, then the primary URL block 1 to 6 ms after.
  5. Five minutes after the second deploy went live, `==> Detected service running on port 80` and its docs line. The first deploy, replaced before then, has none.

  These are the lines and the order that [live-deploy-following.md](../../../../docs/render-artifacts/live-deploy-following.md) records from Render's docs and public deploy logs. No Render account was available, so no Render deploy was run beside it. Render's rollout lines for a prebuilt image are still uncaptured ([w32/085](../../../w32/blocked/085.md)). This milestone moves only when `Your service is live 🎉` comes. No scan line was written, because whoami listened before the 6 s stall mark.
- **Status on every surface.** REST `GET /v1/services/{id}/deploys/{id}`, GraphQL `deploy(serviceId, deployId)` (the query of the dashboard's deploy page) and MCP `get_deploy` were read in turn, about every 0.4 s. Every read that began after `finishedAt` answered `live` with the same `finishedAt`, and every read before it `update_in_progress`. On the first deploy MCP saw `live` 0.1 s after `finishedAt`, REST 0.8 s and GraphQL 1.2 s after; on the rolling deploy REST 0.1 s, GraphQL 0.5 s and MCP 1.0 s after. All three read the same deploy row, so the dashboard shows `live` at the same moment.
- **Differences, each filed.**
  - The flagged side effect holds: a web service not yet listening now gets its first `==> No open ports detected, continuing to scan...` line about 6 s after its start. In the one timed public Render log the first line came 54 s after its process started. Filed as [w22/175](../../done/175.md).
  - A release with a health check path on a declared port it does not listen on waits the grace and starts a second instance (point 3 above). Render checks the port its scan detects. Filed as [w22/174](../../done/174.md).
- **Fixture cleanup.** Free, so $0 at list price; it lived 22:59:46 to 23:05:51 (6 min). `DELETE` answered 204 and `GET` 404, and its last pod had drained and was gone by 23:10. The key was revoked and the QA session logged out. `bex-canary` also lists `qa-20261226-tailwalk2`, a fixture of another run, left in place.

## Decision (2026-12-30, `/unblock w22`): point 2 reads from the app's first passing check

- **Affected:** definition of done 2, t007. **Source:** decided by Claude as platform owner on the user's delegation ("你帮我解决", 2026-12-30), the question the 2026-12-29 reading left for the user.
- **Chosen.** Point 2 keeps its 3 s target. A deploy whose app answered its own health check with an HTTP error status (such as `eden-cms-v2`'s `/healthz` 503 for about 5 s after `Listening on`) is read from its first passing check, not from its start. Every other configured-port web deploy is still read from app start → live. Where a deploy's first passing check cannot be read (its pod events have expired and Loki holds no probe line), it is left out and counted.
- **Why.** The Goal is "within a few seconds of its app answering". Render also keeps a deploy from going live until its health check path answers 2xx or 3xx, so the time an app spends answering 503 is the customer's app, not the platform; bex cannot shorten it. Counting it would make point 2 a reading of one tenant's warm-up.
- **Remaining gate.** Point 3 waits for [w22/m1236](../m1236/README.md), whose change production has run since 2026-12-30T02:22:38Z (pin `bb57edb6331b`): `date gate: 2027-01-13T03:00Z`, which needs nobody.
- **Worker next.** t007 reads point 2 by this rule and point 3 over 2026-12-30T02:22:38Z to 2027-01-13T02:22:38Z, with the 2026-12-29 query and the operator's probe and `Detected HTTP on port N` lines. If both hold, it closes. If w22/m1236 is not done by then, or either point misses, it parks again with the reading and a new gate.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 4. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 30 days to 2026-12-15):**
  - App start → live: p50 8.5 s for deploys with a configured port (35), and 22 to 27 s by week for image deploys whose port is detected (23).
  - [w6/m547](../../../w6/done/m547/README.md) measured the 10 s startup check period costing 7 to 9 s per deploy, and gave the 1 s period to disk services only.
  - Port detection for image services waits a fixed 20 s after the container starts (`portDetectGrace` in `port_detect.go`).
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md). How fast a deploy goes live is core Render-alternative behavior.
- **Expected outcome:** web deploys go live 5 to 20 s sooner.
- **Why now:** m547 proved the 1 s period on disk services, so extending it is small, and image deploys wait the longest.
- **Render parity included:** when a deploy goes live, and what its log says on the way, change.
