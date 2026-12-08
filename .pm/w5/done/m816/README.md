# w5 · m816 — A health-check restart of one instance is recorded and reported, as on Render

**Worker:** worker5 **Goal:** when Render's health check restarts one instance of a service while its other instances keep serving, bex records one `server_failed` naming that instance with Render's `reason.unhealthy`, shows it on REST, GraphQL, MCP, the webhook and the dashboard (exit 137 explained), and alerts under the workspace's failure setting. **Status:** done (t001–t004 and t006–t008 done and shipped in `ccd3537b00`; t005 passed on production pin `9ec74c2746af` on 2026-12-08; t009 closed out)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The operator reports a health-check restart of a serving instance as an instance exit with cause `unhealthy` — **DONE** | 1h | — |
| [t002](done/t002.md) | bex-api writes one `server_failed` per health-check restart, with `instanceID` and Render's `reason.unhealthy`, while other instances keep serving — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | REST, GraphQL, MCP, the webhook and the dashboard show the restart, and explain exit 137 — **DONE** | 1h | t002 |
| [t004](done/t004.md) | A health-check restart alerts under the workspace's failure-notification setting, once per outage — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Production check in `bex-canary`: one of two instances restarted for its health check — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 6h**.

## Definition of done

1. A liveness-killed serving instance is reported by the operator with cause `Unhealthy` and its exit code; a rollout, drain, scale-down or suspend reports nothing.
2. Each health-check restart yields one `server_failed` with `instanceID` and `reason.unhealthy` (`nonZeroExit` when non-zero), with other instances serving; one outage still yields one event.
3. REST, GraphQL, MCP, the webhook and the dashboard agree, and the dashboard explains exit 137 in all eight languages.
4. An alert is sent once per restart outage under the failure-notification setting.
5. ADR018's Service events row no longer lists a failed liveness check as unrecorded.
6. On production, in `bex-canary`, a 2-instance service with one instance failing its health check shows all of the above.
7. `make test` (operator), `cd lego/backend && go test ./...`, `make lint` and `dashboard` `yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-06, round 14, item 1). Render: [render.com/docs/health-checks](https://render.com/docs/health-checks) (read 2026-12-06) — "If your service has other instances that are healthy, Render continues routing traffic to them.", "If an instance fails consecutive health checks for 60 seconds, Render automatically restarts the instance.", "In this case, Render notifies you according to your settings."; [render.com/docs/troubleshooting-deploys](https://render.com/docs/troubleshooting-deploys) on exit 137; Render's pinned OpenAPI `serverFailed` (`instanceID`, `reason.unhealthy`, `reason.nonZeroExit`). bex: `lego/operator/internal/controller/instance_exits.go:300` drops 137/143, `lego/backend/internal/store/reconciler.go:1988` drops an already-unready instance's exit, and [ADR018 services-lifecycle row 45](../../../../docs/ADR018/services-lifecycle.md) lists a failed liveness check as not recorded, with no sign-off.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the service events feed (ADR018 Service events row, w3-routine/m7 lineage).
- **Expected outcome:** an instance that keeps failing its health check behind healthy siblings is visible in Events, webhooks and alerts, as on Render, instead of restarting silently.
- **Why now:** w5 round 13 made suspensions and the events feed precise; this is the largest remaining hole in that feed, and a crash-looping instance behind healthy ones is otherwise invisible.
- **Related:** [w4/664](../../../w4/blocked/664.md) (parked: a false `server_failed` on scale-up) is a constraint on t001–t002, not part of this milestone; [w8-routine/264](../../../w8-routine/blocked/264.md) owns the restart's timing.
- **Recommendation recorded (not a user decision):** [render.com/docs/notifications](https://render.com/docs/notifications) lists only "A running service becomes unhealthy", not an instance restart; the alert follows the health-checks page's "In this case, Render notifies you according to your settings". This rests on ADR008 Render parity first; the user has not signed it off.
- **Render parity:** included (t006): REST, GraphQL, MCP, the webhook and the dashboard.

## Progress

- **Triage 2026-12-06 (/loopx w5): work.** At `main@de4e55bb9a`, `instance_exits.go:299-301` discarded 137 and 143 unless the container was killed for memory, `reconciler.go:1988` skipped every exit marked `afterUnready` (every liveness kill is), and ADR018's Service events row listed "a failed liveness check" as not recorded, with no sign-off.
- **t001 (operator).** For an exit of a run that had been serving (the instance went unready after the run started), the operator lists the pod's events once through the API reader. A kubelet `Killing` event "Container app failed liveness probe" dated inside the run marks the exit `unhealthy`, keeps its status (137 and 143 included) and records what the newest `Unhealthy` event says the check got back (`healthCheckResult`). A rollout, a drain, a scale-down or a suspend deletes the pod and is never asked about. So is a run that never became ready, such as a scale-up's new instance (w4/664) or a replacement still failing. An exit that followed the outage waits up to 10 s for the event, so it is never recorded as a plain exit first. Tests: `health_check_restart_test.go` and `health_check_restart_envtest_test.go`, which fails when the event reader is removed.
- **t002 (bex-api).** An `unhealthy` exit becomes one `server_failed` with reason code `health_check_restart` (migration 0380), `instanceID`, the check's result and the exit status when it is not 0. While a sampled outage that began up to 15 minutes earlier is still open, the restart adds nothing, so one outage stays one event. A restart of one instance among serving ones gets its `server_available` the way a crash the sampler never saw does. Real-Postgres tests: `TestPGAnInstanceExitIsTheOutagesOnlyServerFailed` (one of several instances, and a restart after the outage recovered) and `TestPGAHealthCheckRestartDuringItsOutageAddsNothing`, which fails when the 15-minute window is removed.
- **t003 (surfaces).** REST, MCP and the webhook's event read Render's `reason {evicted: false, unhealthy, nonZeroExit}`. GraphQL reads `reasonCode health_check_restart`, `unhealthy`, `exitCode` and `instanceId` (`TestServerFailedHealthCheckRestartAgreesOnEverySurface`). The dashboard's Events row says "The instance kept failing its health check and was restarted. Last result: …", and adds Render's reading of 137 or the status the process exited with, in all eight languages. jsdom has no layout, so the 390 px and 1440 px look is part of t005's browser walk.
- **t004 (alerts).** The failure email reads "An instance failed its health check and was restarted." plus the check's result. The push reads "<service> restarted an instance that failed its health check.". Both go out under the failure-notification setting, and none goes to a service set to "none" or to a member who turned failure email off. Each restart is one fact, and a restart inside a recorded outage adds no fact, so there is one alert per outage.
- **t006–t008.** The ADR018 Service events row and ADR004 § health checks record the behavior and cite Render. The surfaces were compared in-process; t005 compares them live. `/simplify` reused `eventLastSeen` and dropped a cast. Each behavior's test was checked by reverting the code it covers.

## Unblock record (2026-12-08)

- **Affected:** `w5/m816` (`t005`, `t009`).
- **Source:** verified evidence (`git merge-base --is-ancestor ccd3537b00 9ec74c2746af` exits 0; newest pin `4d19ff048d` `chore(deploy): pin platform images to 9ec74c2746af [skip ci]`; live `bex-controller-manager` and `bex-api` run `bex-operator@sha256:491ddc993c32…`, and `dashboard/dashboard` runs `bex-dashboard@sha256:d78593aa87bf…`).
- **Gate status:** `pin must carry ccd3537b00` cleared; no remaining gates.
- **Next:** run `t005` in `bex-canary` as the QA user with a disposable 2-instance paid web service, verify health-check restart, healthy sibling serving throughout, REST/GraphQL/MCP/webhook/dashboard (390 px and 1440 px) and alert delivery, clean up every created resource and session, then close out with `t009`.

## Production check (t005, 2026-12-08): PASS

- **Pin.** `chore(deploy): pin platform images to 9ec74c2746af` (`4d19ff048d`), the newest pin on `origin/main`, carries `ccd3537b00`. Live `bex-controller-manager` and `bex-api` ran `bex-operator@sha256:491ddc993c32…`, and `dashboard/dashboard` ran `bex-dashboard@sha256:d78593aa87bf…`.
- **Fixture.** As the QA user in `bex-canary` (`tea-daif693dqjvc73e7as3g`, notification settings `emailEnabled: true`, `notificationsToSend: "failure"`), created `loopx-w5-m816-web` (disposable, `srv-dcbv5avr1omc73b6mkc0`, Starter, `numInstances: 2`, `healthCheckPath: /healthz`, `python:3.12-alpine` ignoring `SIGTERM` so a liveness kill exits `137`, with `POST /fail` flipping only the instance that handles it to `503` on `/healthz`), `loopx-w5-m816-whrecv` (disposable, `srv-dcbv5an9kblc73a8js8g`, Free webhook receiver), webhook `loopx-w5-m816-wh` (disposable, `whk-dcbv5fv9kblc73a8jsd0`, filtered to `server_failed` and `server_available`), and a disposable API key (`loopx-w5-m816-key`).
- **Restart & traffic.** At `12:09:32Z`, `POST /fail` hit instance `srv-dcbv5avr1omc73b6mkc0-5qapa` (pod `…-bxflq`). By `T+11.7s` it left readiness while sibling `srv-dcbv5avr1omc73b6mkc0-tqdlu` (pod `…-j27fh`) stayed `Ready=true` with 0 restarts. Kubelet emitted `Killing` (`Container app failed liveness probe, will be restarted`) after ~55–60 s of 503s, then terminated the `SIGTERM`-ignoring container with exit `137` at `12:11:03Z` (`T+91s`, after the 35 s liveness grace period). Across the entire 100 s window, **66/66** `GET /` probes answered HTTP `200` (62 served by the healthy sibling `…-tqdlu`, 4 by `…-5qapa` before drop / after recovery).
- **Operator.** `App.status.instanceExits` recorded one entry: `{afterUnready: true, exitCode: 137, finishedAt: "2026-12-08T12:11:03Z", healthCheckResult: "HTTP health check failed with status code 503", instance: "…-bxflq", restartCount: 1, unhealthy: true}`.
- **Surfaces.** Every surface agreed on the single `server_failed` (`evt-98ea2sl5sjbrk2s826oi`, `12:11:03Z`) and paired `server_available` (`evt-dmtvfimveun5ealjjomp`, `12:11:06Z`):
  - **REST** (`GET /v1/services/{id}/events` and `GET /v1/events/evt-98ea2sl5sjbrk2s826oi` via Bearer API key): `details.instanceID: "srv-dcbv5avr1omc73b6mkc0-5qapa"`, `details.reason: {"evicted": false, "nonZeroExit": 137, "unhealthy": "HTTP health check failed with status code 503"}`.
  - **GraphQL** (`serviceEvent` and `serviceEvents`): `details.reasonCode: "health_check_restart"`, `instanceId: "srv-dcbv5avr1omc73b6mkc0-5qapa"`, `unhealthy: "HTTP health check failed with status code 503"`, `exitCode: 137`, `evictionReason: ""`.
  - **MCP** (`/mcp` `get_service_event` and `list_service_events` via Bearer API key): `structuredContent` and text matched REST identically.
  - **Webhook** (`whk-dcbv5fv9kblc73a8jsd0`): receiver logged exactly 2 deliveries (`server_failed` with `webhook-id: evt-98ea2sl5sjbrk2s826oi`, `server_available` with `webhook-id: evt-dmtvfimveun5ealjjomp`), hydrating via `GET /v1/events/{id}` to the exact REST payload.
  - **Dashboard** (`https://dashboard.bex.co/services/srv-dcbv5avr1omc73b6mkc0/events`, headless Chrome at **1440×900** and **390×844**): rendered `Instance failed` with `"The instance kept failing its health check and was restarted. Last result: HTTP health check failed with status code 503. · Instance srv-dcbv5avr1omc73b6mkc0-5qapa"` and `"Exit code 137 (SIGKILL): the instance did not shut down gracefully when it was restarted because of repeated health check failures."` with `Service recovered` above it; 0 horizontal overflow (`1440/1440` and `390/390`), 0 console errors, 0 HTTP ≥400 responses, and clean visual layout on both widths.
- **Alert.** `alert_email_streams` in `bex-db` held one row for `tea-daif693dqjvc73e7as3g` / `srv-dcbv5avr1omc73b6mkc0` / `server_failed` with `detail: "An instance failed its health check and was restarted. HTTP health check failed with status code 503"`, mailed at `2026-12-08 12:11:10Z` (`pending_count: 0`, `attempts: 0`).
- **Cleanup.** Deleted both disposable services (`204`, then `GET` `404`), deleted the disposable webhook (`204`, then `GET` `404`), revoked the disposable API key (`revokeApiKey: true`, Bearer `GET /v1/owners` `401`), confirmed k8s `app/deploy/svc/ingress` cleared in `tea-daif693dqjvc73e7as3g`, logged out the QA session (`bash scripts/qa-login.sh --logout`, `GET /v1/owners` `401`), and deleted the local jar, storage state, API key file and fetched kubeconfig. No code changed in t005, so t006–t008 stand.
