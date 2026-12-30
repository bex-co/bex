# w22 · m1236 — A web image release with a Health Check Path is checked on the port discovery would choose, so it goes live within seconds with one instance

**Worker:** worker22 **Goal:** while a `web-image-v1` release's HTTP port is being discovered, its Health Check Path is checked on the port discovery would choose, not on the provisional primary. The candidate then turns Ready on its real port, the look at Ready chooses that port, and the pod template does not change, so no second instance starts. **Status:** blocked (t001, t002, t003, t005, t006, t007 done; t004's fixture deploys are timed, and its `metrics-grafana` reading waits for that service's first deploy after the pin)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The health-probe helper checks a path on the port HTTP discovery would choose — **DONE** | 1h | — |
| [t002](done/t002.md) | A web image release whose port is being discovered runs that check, with one pod template for the release — **DONE** | 1h45m | t001 |
| [t003](done/t003.md) | The look at Ready logs why it declined — **DONE** | 30m | — |
| [t004](t004.md) | Production: a `bex-canary` fixture and `metrics-grafana`'s next deploys | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~5h35m**.

## Definition of done

1. Tests show what the check does while a `web-image-v1` release's HTTP port is being discovered. Its Health Check Path is checked on the port discovery would choose: the lowest declared port that answers HTTP, else the lowest listener that does, with Render's reserved ports left out.
   - These ports are passed over: a declared port nothing listens on, a lower listener that answers something other than HTTP (RabbitMQ's epmd and AMQP), and the declared 3000 of an image that listens on `$PORT`.
   - A lower listener that is not declared and answers HTTP (a debug port) does not take the check from a declared HTTP port.
   - The pod template is the same before and after the port is chosen, on a first release, a rolling one and a `Recreate` one, whether the chosen port was declared or not.
   - A later release whose port is known keeps `check --port N`. A release with no path keeps the open-port check.
   - RabbitMQ's case of [w8-routine/m141](../../../w8-routine/done/m141/README.md) still waits the grace and picks 15672.
2. When the look at Ready declines a candidate, it writes one operator log line for it that says why: no listener reader, the reader's error, no listener outside the reserved ports, the probe's error, no listener answering HTTP yet, a lower listener (naming both ports), or a port that has not answered yet.
3. On production, a `bex-canary` web service has a Health Check Path and an image that declares a lower port than the one it listens on. It goes live within about 5 s of its app answering, on its first deploy and on a rolling one, with one ReplicaSet and one instance per deploy.
4. `metrics-grafana`'s next deploys after the pin go live under 10 s after their app starts, with one ReplicaSet each.

## Triage findings (2026-12-29, `/loopx w22`, `main` at `0974338fa7`)

**The premise holds on `main`, by the code.**

- `checksAnyOpenPort` (`lego/operator/internal/controller/deployment_projection.go`) returns false for any release with a Health Check Path. So `projectContainer` builds `healthProbeExecHandler(httpPath, p.port, …)`, where `p.port` is the network's provisional primary: 10000 when the image declares it (`preferredPort`), else the lowest declared port. It also lists `network.Ports` as container ports.
- `httpPortAtReady` (`web_image_http.go`) returns 0 for a pod that is not Ready. A candidate checked on a port nothing listens on is therefore first looked at after `portDetectGrace` (20 s).
- `chooseWebHTTPPort` then moves `PrimaryPort`, and appends a port that was not declared to `Ports`. That changes the probe's `--port` and the container ports, so the Deployment rolls a second ReplicaSet.
- Under `Recreate` (a service with a disk) the same thing happens, with downtime: `detectsAtReady` needs a Ready pod too, so the release rolls twice.
- `httpPortAtReady` returns 0 on seven paths, and none of them writes a log line.

**Notes for t001 and t002.** These come from triage and do not bind the implementation.

- **Declared ports come first.** Checking only "the lowest listener answering HTTP", the note's sketch, would break a service that deploys today. Take an image that declares 8080 and also opens a lower debug or metrics port, such as pprof's 6060. Its `/healthz` answers 404 on 6060, so the check would never pass, where today it passes on 8080. So the helper takes the declared ports as an argument and tries them first, as discovery's `httpport.Probe(…, network.Ports)` does. It falls back to the pod's own listeners (`healthprobe.Listening()`) only when no declared port answers HTTP.
- **One template for the release.** The ports passed to the helper must not change when the port is chosen. But `chooseWebHTTPPort` appends a port that was not declared to `network.Ports`. That happens for an image with `EXPOSE 3000` that listens on `$PORT`, and for an image with no `EXPOSE`, whose `Ports` is `[10000]` and becomes the port found. So a release keeps the ports its stored template carries (same `labelRevision`), as `checksAnyOpenPort` keeps the open-port check and `retainedProbeHost` keeps its Host. The mode pins no container port, as the open-port check does not.
- **One request per port.** The helper finds the HTTP port with the check's own `GET <path>`. A `GET /` first would hit the app's root, often server-rendered, every 5 s for as long as the release runs.
- **The probe's readers.** The check names no port, so `healthProbeExecArgs` reads port 0, and its readers must handle that:
  - `probeGET` and `probeStallText` must not print "port 0". A stall only shows once the port is chosen: `reportWebHTTPSelection` hides health-check stalls while the port is pending.
  - `healthCheckKind` must stay HTTP.
  - `retainedProbeHost` and `probedHealthCheckPath` must keep reading the Host and the path.
  - The drain (`healthProbeCheckArgs`) passes the arguments through, so `drain … check …` must accept the new form.
- **The customer's Free deploy of 2026-12-19.** Its image declares only 10000; it was Ready at 15 s and its port was chosen at 20.5 s. The likeliest decline is `found.Unanswered`: a first `GET /` that ran past `httpport`'s 3 s `portTimeout` on 0.1 CPU. The look runs once per pod (`httpReadyScanned`), so it never looks again. t003's log line will show the reason. If it confirms this, retrying a look that met an unanswered port is a follow-up note, not part of this milestone.

## Implementation (2026-12-29, `/loopx w22`)

- t001, t002, t003, t006 and t007 shipped together: the helper's `check --ports`, the projection and its readers, the decline log line, `/simplify`, and the coverage cases. Evidence is in each `done/` task.
- t006 and t007 ran ahead of t005 because t004 and t005 need production. If t005 changes code, run both again over that change.
- **For t005 step 3:** while a release carries this check, a failing check's stall reads "the configured health check", with the path advice and no port. It does not name the path, because naming it would have needed the App's chosen port in the stall diagnosis or a new reason code with dashboard wording. The check's last result names the HTTP failure, such as `HTTP health check failed with status code 503`. When no port answers HTTP and some port accepted, it reads `HTTP health check failed: no open HTTP ports detected`.

## Production walk (2026-12-30, `/loopx w22`)

**The gate cleared.** `chore(deploy): pin platform images to bb57edb6331b` (`470a28a8a5`) is the newest pin on `main`, its `deploy (bex via Argo)` run succeeded, and `git merge-base --is-ancestor bcb44ac291 bb57edb6331b` holds. `bex-controller-manager` runs that pin's operator digest (`sha256:71728f03…`) since 2026-12-30T02:22:38Z.

**Fixture (t004, points 3 and 1).** The QA user worked in `bex-canary` with a key minted for the run (`qa-20261230-9c86aa-m1236`, revoked). It created `qa-20261230-9c86aa-whoami` (`srv-dcq749id556c739pqd7g`, disposable), a Free web service running `docker.io/traefik/whoami`, which declares only 80, with `WHOAMI_PORT_NUMBER=8080` and the Health Check Path `/health`, then deployed two other tags over it. Every release's checks were `health-probe check --ports 80 --path /health …`. Times are UTC on 2026-12-30. Container start and Ready are the kubelet's whole seconds, the app's start is its own `Starting up on port 8080` line in `GET /v1/logs`, the port choice is the operator's `Detected HTTP on port 8080; serving it` line, and live is `finishedAt`.

| deploy | container started | app's start line | Ready | port chosen | live | app → live | ReplicaSets, pods |
| --- | --- | --- | --- | --- | --- | --- | --- |
| first, `v1.10.3` | 02:53:31 | 02:53:31.695 | 02:53:35 | 8080 at 02:53:35.369 | 02:53:35.690 | 4.0 s | 1, 1 |
| rolling, `v1.11.0` | 02:54:37 | 02:54:37.632 | 02:54:40 | 8080 at 02:54:40.594 | 02:54:41.209 | 3.6 s | 1, 1 |
| rolling, `v1.10.1` | 02:55:35 | 02:55:35.684 | 02:55:40 | 8080 at 02:55:40.719 | 02:55:41.087 | 5.4 s | 1, 1 |

- Each release was Ready on its first check, with no `Unhealthy` event: the check passed on 8080, a listener the image does not declare, and the look at Ready chose 8080 in the same second. Each revision (`app.bex.co/revision` rev-1 to rev-3) has one ReplicaSet and started one pod, so the template did not change when the port was chosen. Before this milestone the same shape waited the 20 s grace and started a second instance (w22/174's `metrics-grafana`, 30.3 to 32.3 s).
- What is left between the app's start and live is the Free plan's exec check at 0.1 CPU, which w22/m1175 measured at 1.2 to 2.3 s a run. On 2026-12-29 the same image on 80 with the open-port check took 2.9 and 4.2 s from container start.
- The URL answered `/health` with 200 and whoami's page, which only 8080 serves.
- The operator wrote no `HTTP port left to the startup grace` line from its start at 02:23Z to 03:04Z. Its only `Detected HTTP` lines were these fixtures' and one of another QA run's `bex-canary` fixture, so the look at Ready declined no candidate. The t005 fixture below, whose instance never turns Ready, had its port chosen by the scan after the grace.

**`metrics-grafana` (t004, point 4): not yet.** Its newest ReplicaSet is rev-13's, of 2026-12-28T07:36Z. It builds from `bex-co/block-eden-mono` with auto-deploy on and deployed 7 times from 2026-12-15 to 2026-12-29, so a push there brings the next one; t004 does not deploy it. Parked until 2027-01-02 for that reading.

**Render parity (t005).** The deploy log, the status on REST, GraphQL and MCP, and the stall wording agree, and none names port 0; the details are in [t005](done/t005.md). A second Free fixture, `qa-20261230-9c86aa-stall` (`srv-dcq75qpqkkdc73bi93b0`, disposable), ran `docker.io/mccutchen/go-httpbin:v2.15.0`, which declares 8080 and listens on 10000, with the Health Check Path `/status/503`. Its one ReplicaSet kept `check --ports 8080 --path /status/503` after the scan chose 10000, and its stall says "the configured health check" rather than the path: filed as [w22/176](../../done/176.md).

**Fixtures.** Both Free, so $0 at list price. `whoami` lived 02:53:26 to 03:01:12 (8 min) and `stall` 02:56:43 to 02:59:02 (2 min). Each `DELETE` answered 204 and then `GET` 404, and no pod, ReplicaSet, Deployment, Service or App of theirs was left at 03:02:32. The key is revoked and both QA sessions are logged out. `bex-canary` also lists fixtures of other runs, left in place.

## Source + Goal linkage

- **Source:** promoted from [w22/174](../../done/174.md) on 2026-12-29. [w22/m1175](../m1175/README.md)'s t003 found it in the 14-day reading, and t004 found the same thing in the Render parity walk.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render health-checks the port its scan detects, so a deploy goes live once that port answers its health check. This milestone also unblocks w22/m1175's definition of done point 3.
- **Expected outcome:** a `web-image-v1` service with a Health Check Path, whose image declares a port it does not listen on, goes live within seconds of its app answering, with one instance per deploy. Today it takes about 30 s and two instances. `metrics-grafana` deploys go live in under 10 s, and a disk service in the same shape no longer goes through `Recreate` twice.
- **Why now:** w22/m1175 is parked on point 3. 7 of the 8 deploys that missed that point had this shape, and t004's reading here is the one the point needs.
- **Render parity included:** a deploy's timing, its deploy log and the wording of a failing check's stall all change on the deploy surfaces (t005).
