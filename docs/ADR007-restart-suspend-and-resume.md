# ADR: restart, suspend, resume — lifecycle verbs as contract fields

**Status:** accepted — implemented 2026-07-05 (operator + envtest; live rollout pending the next operator deploy). The SRE escape hatch (`kubectl rollout restart deployment/<app>`) remains available but is no longer the only path.

## Context

bex is an open-source Render: users manage _services_, not k8s objects. Render exposes lifecycle verbs — Restart, Suspend, Resume — as product actions. We need the same, and the way we build them sets the precedent for every future verb (scale, rollback, redeploy).

Two paths exist to "restart a pod's service" today:

| path | what it is | role |
| --- | --- | --- |
| `kubectl rollout restart deployment/<app>` | a human with cluster credentials imperatively poking the k8s object | **escape hatch** — stays available to operators, never the product |
| App CR → operator | intent written into the contract; the operator converges reality | **the product path** — what this ADR designs |

The architecture rule (see [ADR003-control-plane.md](ADR003-control-plane.md)): product actions flow **control plane (policy) → App CR (contract) → operator (mechanism)**. The operator exposes no API and nothing ever calls it — it subscribes to the contract and acts. A lifecycle verb is therefore _not_ an endpoint or a wrapped command; it is **a new word in the contract** plus **a new convergence behavior in the operator**.

Existing pieces this builds on: the CRD already defines `PhaseHibernated` and `spec.idleTTLSeconds` ("sleep = free"); the opensandbox runtime already has real pause/resume snapshots (~80 ms wake); the kubernetes runtime rolls Deployments via `CreateOrUpdate` and gates `Running` on replica readiness.

## Decision

Add two spec fields carrying three verbs; the operator projects them onto each runtime. All are ordinary spec changes, so they bump `metadata.generation` and trigger reconcile through the existing watch — no new plumbing.

```yaml
spec:
  restartedAt: "2026-07-05T12:00:00Z" # verb-as-timestamp; empty = never requested
  suspended: true # desired: not serving (config, URL, certs all kept)
```

### restart — `spec.restartedAt`

The operator copies the value to the pod template annotation `app.bex.co/restarted-at`. A changed template is exactly how Kubernetes models "same config, new pods": the built-in RollingUpdate starts the new pod before stopping the old — no downtime, and it's the same mechanism `kubectl rollout restart` uses, just recorded in the contract instead of fired-and-forgotten. Setting the same timestamp twice is a no-op (idempotent, replay-safe).

### suspend — `spec.suspended: true`

The operator scales the owned Deployment to **0 replicas** and sets `status.phase: Hibernated`. Everything else stays: the Service, the Ingress, the hostname, and the TLS secrets — cert renewals keep working while asleep, because cert-manager's HTTP-01 solver runs its own challenge pods and doesn't need the app. Requests to a suspended web service or static site are answered by `notserving.WriteSuspended` with Render's exact `503` `text/html; charset=utf-8` "Service Suspended" page (256 bytes `"This service has been suspended by its owner."` + `X-Render-Routing: suspend-by-user` for owner suspensions; 243 bytes `"This service has been suspended."` + `X-Render-Routing: suspend` for platform suspensions; empty body with matching `Content-Length` on `HEAD`), for every HTTP method and `Accept` header, with no `Retry-After` and no `Cache-Control` ([suspended-response.md](render-artifacts/suspended-response.md), `w9-routine/m788`). Requests to an auto-hibernated host route to the activator: it wakes the Deployment, serves browsers a 503 loading interstitial that probes every five seconds and reloads after 45 seconds, and preserves the immediate 503 JSON + `Retry-After` contract for API clients. The exact content-negotiation contract and Render comparison are captured in [wake-interstitial.md](render-artifacts/wake-interstitial.md).

**The route moves before the instance stops (`w34-routine/659`, 2026-12-27).** Traefik rebuilds its routes at most every 2 s. While the operator scaled down first, a rebuild between the two writes kept a route with no instance behind it until the next one, and visitors read `502` before the suspended page. Every suspend, the owner's or the platform's, now points the public route at the activator first (`routeBeforeSuspend`).

- An instance told to stop serves the old route through its 60 s drain. A service with a disk has no drain ([ADR004](ADR004-app-deployment.md#disk-attached-services-roll-with-recreate-w6m547)), so its instance keeps running for 5 s after the route has moved (`suspendRoutingGrace`).
- A route that cannot be written never keeps a suspended service running: the instance stops at once, and the route is retried.
- A static site has no instance: the static server answers the suspended page itself until the route has moved. A delete removes the route before the instance, and a plan change rolls the new instance in before the old one leaves, so neither goes through this step.

`spec.replicas` is untouched — it keeps meaning "how many when running", so resume knows what to restore. The manual-**scale** verb (`POST /v1/services/{id}/scale`, `{numInstances}`; the first verb built on this precedent — see [ADR006-bex-api.md](ADR006-bex-api.md)) writes exactly this field the same row-first way, and suspend still wins: the operator's `effectiveReplicas` forces 0 while `suspended`, so scaling a suspended App takes visible effect on resume.

### resume — `spec.suspended: false` (or field removed)

The operator scales back to `spec.replicas`, and the existing readiness gate flips the phase back to `Running` once pods are ready. Cold start on the kubernetes runtime = pod start time (seconds).

**A user's Resume comes back through a new deploy (w5/m773, 2026-12-04).** As Render's does (`render-oss/render-mcp-server@e293e857`, `resume_service`), bex-api opens a `service_resumed` deploy of the branch's latest commit (an image service's saved image reference) and leaves `spec.suspended: true` while it rolls out, marking the release with `app.bex.co/resume-release-generation` (`App.ResumeRolling`). The operator builds and rolls that release out at `spec.replicas` behind the suspended answer, and the control plane clears `spec.suspended` once its deploy is live; a deploy that fails or is canceled drops the mark, and the operator parks the service again on the release it served. A web service on the Free plan, the platform's own resumes and a resume while another deploy is in flight clear `spec.suspended` at once, as described above. See [ADR018's Suspend / Resume row](ADR018/services-lifecycle.md).

### One contract, two runtimes

The same fields mean the same thing everywhere; only the mechanism differs — this is the point of the CR being the contract:

| verb | kubernetes runtime | opensandbox runtime |
| --- | --- | --- |
| restart | template annotation → RollingUpdate | recreate sandbox |
| suspend | Deployment → 0 replicas | `pause` (checkpoint snapshot) |
| resume | scale back to `spec.replicas` | `resume` (~80 ms restore) |

### Phase transitions

![Phase transitions: a restartedAt change keeps Running (rolling, no gap); suspended=true moves Running to Hibernated (scale to 0); suspended=false moves Hibernated back to Running (scale back, readiness-gated)](assets/ADR007-restart-suspend-and-resume.svg)

### Maintenance-mode interaction (w1/m37)

Maintenance mode is a separate public-routing intent, not another lifecycle phase. A paid web service with `spec.maintenanceMode.enabled: true` keeps its Deployment and tenant Kubernetes Service unchanged while the operator points every public platform/custom-host Ingress rule at the maintenance responder (through an App-owned namespace-local alias when the responder is in another namespace). Deploys continue and preserve the field; a toggle or URI edit does not change `restartedAt` or open a deploy record.

The precedence is explicit:

1. Maintenance mode owns the public Ingress backend when enabled.
2. Otherwise an auto-sleep-capable service routes through the wake activator.
3. Otherwise public traffic routes directly to the tenant Service.

Valid API state does not normally combine maintenance and auto-sleep because maintenance is paid-only while bex auto-sleep is free-plan behavior; the ordering still makes hand-applied legacy CRs deterministic. Suspension continues to scale the Deployment to zero but does not clear maintenance state or its public page; resume restores the configured replica count behind that page. Render does not publish these combined-state rules, so the suspend/auto-sleep precedence is a tested bex policy rather than a parity claim. A plan downgrade to free is rejected until maintenance is disabled; REST accepts a disable and downgrade in the same PATCH and applies the disable first.

The default maintenance page writes Render's `503 text/html; charset=utf-8` response directly (`writeDefaultMaintenancePage`, with no `X-Render-Routing` and no `Cache-Control`, empty body on `HEAD`, `w9-routine/146`); custom-page maintenance responses keep `Cache-Control: no-store` and carry no `X-Render-Routing`. The wake path uses `notserving.WriteHTMLPage` for `503`, `Cache-Control: no-store`, and `HEAD` behavior. Maintenance never wakes the workload. The wake path always updates last-active and restores one replica before selecting its response: an explicit acceptable `text/html` range gets the polling page; JSON, a missing `Accept`, or only `*/*` is a non-browser client, and since w8-routine/178 it is **held** through the cold start as Render does: the request that wakes a sleeping service, and any such request arriving while it wakes, waits until the Deployment has a ready replica (polled every 500 ms by one poller per App), then is reverse-proxied to the App's Service with its method, headers (the trusted ingress's `X-Forwarded-*` included), public `Host`, body and WebSocket upgrades intact, streamed rather than buffered. A connection refused while the endpoint propagates is retried until the bound. An App's held requests reach it one after the other ([below](#releasing-the-held-requests-w34-routine661)). Past 90 s (Render's "about one minute" spin-up) the client gets `504 {"error":"service did not wake in time"}`. At most 256 requests (64 per App) are held at once; the rest keep the immediate retryable `503` (`hibernate-pending-wake`). An awake-but-unready App (the readiness hold of w6/m94, not in a cold-start wake) is never held and answers `502` tagged `X-Render-Routing: no-deploy` without `Retry-After` (`w9-routine/m789`). The held request outlives the server's read and write deadlines (`http.ResponseController`). The activator reaches tenant pods through its own additive `allow-activator-ingress` NetworkPolicy (activator pods of `bex-system` only). A browser still gets the polling page, as on Render's loading page.

### No serving instance: first deploy in progress, failed/canceled first release, and readiness hold (`w4/m235`, amended to Render parity by `w9-routine/m789`)

A public web service or static site is reachable at its URL from creation, and the dashboard links it from then. Until its first release serves (`status.activeRevision` empty) — whether that first deploy is still building/starting, failed (`w1/m179`), or was canceled (`w1/132`) — and whenever an awake service on the readiness hold (`w6/m94`, not in a cold-start wake) has no ready instance, the activator answers Render's `502 Bad Gateway` tagged `X-Render-Routing: no-deploy`.

- **Render.** Render's [Troubleshooting Your Deploy](https://render.com/docs/troubleshooting-deploys) lists _"Your service has never had a successful deploy"_ and _"Your service's only instance is failing repeated health checks"_ under **`502 Bad Gateway`**, while listing only suspended services, Free services spinning up, and maintenance mode under **`503 Service Unavailable`**. Independent public operational reports consistently observe `502 Bad Gateway` with `x-render-routing: no-deploy` and no `Retry-After` across these states ([no-deploy-response.md](render-artifacts/no-deploy-response.md)). Render does not separate an in-progress first deploy from a failed one under `503`.
- **Contract.** `502 Bad Gateway`, `X-Render-Routing: no-deploy`, `Cache-Control: no-store`, `Content-Type: text/plain; charset=utf-8`, `Content-Length: 12`, `X-Content-Type-Options: nosniff`, body `Bad Gateway\n` (empty body on `HEAD`), and no `Retry-After`, for every HTTP method and `Accept` header (static sites included). Exact Render `no-deploy` body bytes and secondary headers remain unverified until a live `no-deploy` host can be captured ([no-deploy-response.md](render-artifacts/no-deploy-response.md)).
- **Open alternative (`w4/m235`).** Before `w9-routine/m789`, bex answered an in-progress first deploy with a negotiated `503` + `Retry-After: 10` polling page (`w4/m235`) and a failed/canceled first release with `503 service unavailable` + `X-Render-Routing: no-server`. Under [ADR008 § Render parity first](ADR008-vision.md#render-parity-first), `w9-routine/m789` ships Render's `502` + `no-deploy`; restoring the `w4/m235` `503` polling page while a first deploy is building remains an open alternative if explicitly signed off in [ADR018](ADR018/services-lifecycle.md).
- **A route's Middlewares outlive a suspension (`w34-routine/657`).** Traefik reads Middlewares and Ingresses separately, at most every 2 s each, and answers `404` on a route that names a Middleware it has not read. `<app>-origin-server`, which a suspended service's route leaves out, was deleted at a suspend and created again at the resume, so a host just resumed could answer `404` for a moment. The operator now keeps the object and only takes it off the route.
- **Direct routes (w7/m1028).** For an awake web service routed to its own Kubernetes Service, Traefik can lose all ready endpoints before the operator reconciles. Its load balancer answers 503 locally. The route's origin-server middleware translates that response to the same 502 contract. A first response byte from upstream identifies the app's own response, preserving even a 503 with Traefik's exact text. Only direct routes enable this check.
- **Routing.** The operator writes a never-served public App's first route to the activator alias before anything can halt the pass: a first build or publish, the registry gate, or a first-release pre-deploy command (`routeFirstDeploy`). After that, the release path owns the backend with the Deployment's real readiness. `ingressBackend` keeps a never-served App on the activator on every plan until a pod is ready. A paid App used to route to its own endpoint-less Service, which Traefik answers with "no available server". The cost is one operator pass plus a Traefik reload between the first ready pod and the first 200 for a paid App, which a Free App already paid. A static site's first publish records its revision, then hands the host to the static-server one pass later (`staticHandoverDelay`), so the route never reaches the static-server before it can serve the site. A newer deploy arriving inside that window moves the host to the static-server first, so the served revision answers through the new build.
- **Host knowledge.** The activator names each App's platform host from its spec (`BEX_BASE_DOMAIN`), and both the activator's index and the static-server's resolver rebuild on every App watch event (`internal/appwatch`), with their periodic rebuild kept as a backstop.
- **Precedence.** The activator decides maintenance, then suspended, then never-served public Apps (first deploy in progress, failed, or canceled: `502` + `no-deploy`, never waking anything), then static-site handover (proxied to `static-server` when `activeRevision` is set, else `502` + `no-deploy`), then a sleeping App's `/robots.txt`, then wake vs readiness hold. A hibernated App always served once, so it still wakes if its status lost the revision. An awake App with no ready instance on the readiness hold (`!waking`) is never held and answers `502` + `no-deploy`.
- **Asleep, waking or failing (`w34-routine/657`, 2026-12-26).** The phase alone does not say which. A deploy moves it to `Building` or `Deploying` over a service that still sleeps, and a resume leaves `Hibernated` within a second.
  - **Asleep** is phase `Hibernated` or a Deployment scaled to zero, whatever the phase. The request that finds a served App so starts a wake and is answered as one.
  - **Waking** is a wake stamped in the last 120 s ([below](#platform-routing-tag-w8-routine213)), by a request or by the operator when it starts a parked Free service itself, for a deploy or any resume.
  - **Failing** is the rest: an instance runs, or should, and none is ready. Only this gets the `502`. Until `w34-routine/657` a visitor got it for as long as the instance took to start, and a webhook that arrived then was lost.
  - A paid plan saved over a sleeping or suspended Free service applies with its deploy, and the Free instance starts first. The route stays on the activator until that one is ready (`startsFree`), as for any Free service.
  - Render: a Free service "spins back up whenever it next receives an HTTP request", behind a loading page ([free](https://render.com/docs/free#spinning-down-on-idle)), and its `502` is for a service with no successful deploy or a failing instance ([troubleshooting](https://render.com/docs/troubleshooting-deploys)). Its docs do not say what a Free service answers while a deploy runs over it asleep, or while it resumes. A private service still gets no public route. IP allow-list edits made during a first build apply when the release writes its route; until then the host serves only this response.

**No path is reserved from the tenant (w4/m162).** The activator used to answer `/healthz` (and anything decoding to it, such as `/health%7a` or `/healthz?x`) with an empty 200 before host resolution, so a suspended service passed a status-only monitor and a sleeping one never woke on health-path traffic. That platform readiness path is retired: every path on every routed host now reaches the maintenance → suspended → wake decision above, and the activator's own readiness probe is a TCP check on its serving port 8888 (`config/activator/deployment.yaml`). That probe was only ever a listener check, and the host cache is primed before the listener opens, so nothing about readiness changed but the transport. No debug path is reserved either (w6/m485): the activator links `net/http/pprof` and `expvar` (through controller-runtime and the Prometheus client), which register `/debug/pprof/` and `/debug/vars` on `http.DefaultServeMux`, and the activator served that mux. Until w6/m485 every host routed to it, unclaimed platform hosts included, answered those paths with the activator's own profiles, goroutine dumps and memory statistics (checked on production 2026-11-18). It now serves its own mux (`tenantMux`), so those paths reach the tenant decision like any other.

**The one exception: `/robots.txt` of a spun-down service (w8-routine/185).** Render answers `GET`/`HEAD /robots.txt` while a free service is spun down with a standard disallow-all file, and the request neither reaches the service nor spins it up ([render.com/docs/free](https://render.com/docs/free)). The activator does the same for a sleeping App, by its phase or, while a deploy runs over it, by its Deployment at zero (`w34-routine/657`): after the maintenance, suspended and first-deploy decisions and before the wake, it answers `200 text/plain` `User-agent: *` / `Disallow: /` (`Cache-Control: no-store`), with no replica patch and no last-active write. A waking or awake service gets `/robots.txt` from the app like any path.

### Releasing the held requests (w34-routine/661)

Until `w34-routine/661` (2026-12-27) every request held for an App connected to it in the instant it woke. A server that queues few connections (5 in Python's `http.server`) then lost some, and their clients read `502`: 20 `POST`s at once lost 6 and 7 on production. A full SYN queue makes Linux answer with SYN cookies, so a connection opens that the accept queue has no room for, and is reset once the request's second packet arrives.

- **One at a time.** An App's held requests now connect in order of arrival, each once the one before has its connection, and 10 ms apart (`takeTurn`, `cmd/activator/hold.go`). The last of 64 waits 0.64 s more. An App that accepts more slowly leaves the next connection unopened, so nothing has been sent and nothing is lost.
- **Pacing alone was not enough.** At a Free instance's 0.1 CPU, 64 requests 10 ms apart still lost 6 to 19 where the app needs 3 ms of CPU for each, or answers one at a time.
- **Never sent twice.** Only a connection that did not open is tried again. A reset after that is a `502`, because the App may have handled the request. No request reuses another's connection, which an App may be closing.
- **Bounds.** A request waiting to connect keeps no hold slot, so an App that accepts nothing cannot use up those of other Apps (R25-02, [ADR110](ADR110-security-review-round25.md)). It still answers `504` at the 90 s bound. After a second's wait it reads the ready instance again, as that may have been replaced.
- Render's docs do not say how it releases the requests it held.

### Draining on a platform release (w6/m485)

Every platform release replaces both activator pods, and Render's promise that a request to a spun-down free service loses nothing has to hold through them. Until w6/m485 the activator had no signal handler, so the Go runtime exited at once on SIGTERM and cut every request it was holding or proxying. Now SIGTERM starts a drain (`cmd/activator/drain.go`):

- **Window.** For 10 s (`BEX_ACTIVATOR_DRAIN_SECONDS`) the activator keeps accepting new connections. Kubernetes withdraws a terminating pod's endpoint by itself, since readiness is a TCP probe with nothing to flip, and the window covers the moment Traefik and the nodes' service load balancing take to stop routing here.
- **Bound.** It then stops accepting and waits up to 120 s for what it still serves: the 90 s hold bound for a request admitted at the end of the window, plus 30 s for the woken App's answer. It exits as soon as nothing is open, with status 0. Upgraded streams count: `http.Server.Shutdown` forgets a hijacked connection, so the drain also waits for the handler that copies it.
- **Deployment.** `terminationGracePeriodSeconds: 150` covers the window plus the bound, and the rollout surges before an old pod drains (`maxUnavailable: 0`, `maxSurge: 1`), so one replica always accepts. `TestTheDeploymentGivesTheDrainItsBound` fails if the manifest stops covering the code's numbers.
- **Limit.** A proxied response or hijacked stream still open at the bound is cut when the process exits, so a long download or a WebSocket through the activator ends at most 130 s after SIGTERM; its client has to reconnect, and then reaches the App directly. A request arriving on a connection the server closes as idle at the end of the window can still race that close, as with any HTTP/1.1 keep-alive server.

### Platform routing tag (w8-routine/213)

When Render's edge answers in place of a service, it tags the response with `X-Render-Routing`. The header is undocumented, but developers and their agents use it to tell an edge 404/502/503 from the app's own. The activator sets the same header on every answer it gives instead of the App. A request it proxies to a woken App is the App's own response and never carries the header.

| Activator answer | `X-Render-Routing` | Source |
| --- | --- | --- |
| Unknown host (`404`) | `no-server` | Render, captured 2026-10-28 |
| Suspended (`503`, Render HTML page, no `Retry-After` or `Cache-Control`) | `suspend-by-user` (owner) / `suspend` (platform) | Render, captured 2026-12-05 ([suspended-response.md](render-artifacts/suspended-response.md)) |
| Wake page / wake JSON of a sleeping or waking App, whatever its phase, and a held request's `504` wake timeout | `hibernate-pending-wake` | Render, captured 2026-07-16 ([wake-interstitial.md](render-artifacts/wake-interstitial.md)) |
| Failed or canceled first release, first deploy in progress, or an awake App failing its health check on the readiness hold or direct Service route (`502`, no `Retry-After`) | `no-deploy` | Render docs & public observations, 2026-12-05 ([no-deploy-response.md](render-artifacts/no-deploy-response.md), `w9-routine/m789`) |
| A proxy `502` | `no-server` | No Render capture; "nothing to route to" is the documented fallback |
| Maintenance mode (`503`, Render HTML page, no `Cache-Control` on default page) | _(absent)_ | Render, captured 2026-12-05 on `maintenance-mode-example.onrender.com` ([maintenance-mode.md](render-artifacts/maintenance-mode.md), `w9-routine/146`) |

**The unknown-host answer itself (w8-routine/320, captured 2026-11-13 on a nonexistent `onrender.com` host)** is Render's for every client: plain HTTP first gets a permanent redirect to HTTPS, then `404` with `Content-Type: text/plain; charset=utf-8`, `X-Content-Type-Options: nosniff`, the tag above and the body `Not Found`, whatever the `Accept` header, with no cache directive. Until w8-routine/320 the activator negotiated a branded HTML page, JSON or "There is no service at this address." with `Cache-Control: no-store` (w4/m235 t008, never compared with Render), and the platform-host fallback Ingress answered plain HTTP without redirecting. That Ingress now leads with a Middleware of the same redirect spec as every App route's (`config/activator/platform-host-fallback-https.yaml`), which sends Render's 301 or 307 (w8-routine/357). Not captured: Render's answer for a private service's would-be host, which bex treats as unknown.

Maintenance mode and the `/robots.txt` disallow-all of a spun-down service are untagged: Render omits `X-Render-Routing` on `maintenance-mode-example.onrender.com` (`w9-routine/146`), and `/robots.txt` is content rather than a "not served" signal (Render's tag on it was not captured). The tag is decided before the wake path runs. Once the wake has started, the cached phase cannot tell a cold start from a readiness hold, so the request that wakes a sleeping App also stamps the App annotation `app.bex.co/wake-started` (w8-routine/216). The operator stamps it too, before it scales a parked Free service up itself (`stampWakeStarted`, w34-routine/657): the user's Resume, a new month's Free hours or bandwidth, a paid invoice, or a deploy. Both write the stamp before the scale-up, and the activator reads the App back after it has read the Deployment, so a request never takes a wake it did not see begin for a failing instance. For 120 s after that stamp (the 90 s hold bound plus 30 s), a request to any activator replica joins the wake: it is held if it is not a browser request, and tagged `hibernate-pending-wake` if answered. Before w8-routine/216, such a request got an immediate `503` tagged `no-server`. A per-process record covers the moment before a replica's App cache sees the stamp. A saved static-site header rule cannot forge the tag on these responses: the static server applies those rules, and the activator never does.

**A suspension is a set of holds (w5/m776, 2026-12-04).** As on Render (`render-oss/render-mcp-server@e293e857`, #291, read from Render's API source), `spec.suspended` is held by every suspender `suspenders` lists: the user's (`app.bex.co/user-suspended`) and the platform's (`app.bex.co/free-hours-suspended`, `app.bex.co/bandwidth-suspended`, `app.bex.co/crashloop-suspended`, the dunning `billing.bex.co/enforcement`). A suspension from before the user's annotation reads as the user's unless a platform mark alone holds it. `App.HoldSuspension` adds a hold and `App.LiftSuspension` lifts the named ones, clearing `spec.suspended` only when none is left, so the platform lifting its own hold never resumes a service its user suspended, and a user's resume leaves a billing hold in place. The store row (`SetAppSuspended`) follows the same answer. See [ADR018's Suspend / Resume row](ADR018/services-lifecycle.md).

### Who writes the fields

Two ways, same field write:

- **`kubectl patch app <name> --type merge -p '{"spec":{"suspended":true}}'`** — the escape hatch.
- **bex-api** (the control-plane seed, implemented) — a bearer-authed service at `api.<base-domain>` exposing the verbs over **both REST and GraphQL**, shaped to Render's public API (verified against its OpenAPI spec) and dashboard operation names, each a thin adapter over one shared `Core` that patches these spec fields. See [ADR006-bex-api.md](ADR006-bex-api.md). It needs only App-write RBAC, never Deployment access.

```sh
curl -X POST -H "Authorization: Bearer $TOKEN" https://api.bex.co/v1/services/eden-cms-v2/restart
```

**These verbs do not belong in `render.yaml`**: the manifest declares how the app runs (repo config); restart/suspend are runtime intent with no home in git.

## Alternatives considered

- **Wrap `kubectl` (or client-go calls against the Deployment) in an API service** — rejected. No record of intent (no audit/replay), fights the Deployment's owner (the operator's `CreateOrUpdate` rewrites what others change), needs broad RBAC in the API service, and one-shot imperative commands don't survive crashes the way level-triggered reconciliation does.
- **Annotations on the App instead of spec fields** — rejected. The controller filters events with `GenerationChangedPredicate`; annotation-only changes don't bump generation and would never reconcile. Spec is also the audited contract; annotations are not.
- **`spec.replicas: 0` as suspend** — rejected. Conflates "should it run" with "how many when running" and forgets the replica count to restore on resume.
- **A custom imperative subresource / dedicated verb API** — heavier machinery for no gain at this stage; can be layered later without changing the contract.

## Consequences

- Every verb is auditable, idempotent, and replayable — rebuilding the cluster from App CRs reproduces suspended state correctly.
- A suspended App still owns its hostname and Ingress. Without maintenance mode, visitors follow the ordinary suspended/activator behavior; with maintenance mode enabled, the 503 maintenance page remains public while the workload is scaled to zero.
- Resume is **manual** for an explicitly suspended service: it clears `spec.suspended` and is intentionally idempotent when that intent is already clear. It does not override a replica count chosen by auto-sleep or autoscaling. Auto-hibernate (`idleTTLSeconds` after no traffic) and wake-on-request are implemented by the traffic-aware activator at the public edge, so only web services with that wake path participate. Private services are excluded: their in-cluster traffic neither reaches the activator nor supplies its activity signal. For agent **sandboxes**, idle-hibernate + wake-on-connect remains the separate design in [ADR014-sandboxes.md](ADR014-sandboxes.md) (gateway-observed `autoPause` over opensandbox's real pause/resume).
- **What `idleTTLSeconds: 0` means (decided, w6/m116):** `0` — the value a free service is created with, and the CRD's unset default — means **the platform default idle window of 15 minutes**, resolved in the operator; a **positive** value overrode it, up to a 7-day `MaxIdleTTLSeconds` ceiling, until w1/m1124 fixed the window at 15 minutes, as on Render: every surface now refuses any value but `0`. It does **not** mean "never sleep": a free web service always auto-hibernates (on the default if it sets nothing), matching Render's fixed, always-on free spin-down, so "off" is deliberately inexpressible for the free tier. The literal `0` is stored **unrewritten** — the API never substitutes the concrete default on write — so the platform default can change without migrating stored Apps, and the dashboard's "Platform default" option stays distinct from an explicit "15 min". 15 minutes anchors on Render's free spin-down window and is one of the presets the Settings select already offers. Paid tiers ignore the field entirely (always-on).
- Implementation size: 2 CRD fields + ~40 lines in `reconcileKubernetes` + envtest cases (suspend keeps Ingress/TLS and zeroes replicas; restart changes only the template annotation; resume restores and readiness-gates).

## Verification (when implemented)

1. `kubectl patch app eden-cms-v2 --type merge -p '{"spec":{"restartedAt":"<now>"}}'` → new pod starts before old terminates; site never drops; `status.activeRevision` bumps.
2. Patch `suspended: true` → replicas 0, phase `Hibernated`, `kubectl get certificate` still Ready, host still resolves.
3. Patch `suspended: false` → pods return, phase `Running`, site serves 200 with prior content.
