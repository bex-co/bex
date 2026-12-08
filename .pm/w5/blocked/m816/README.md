# w5 · m816 — A health-check restart of one instance is recorded and reported, as on Render

**Worker:** worker5 **Goal:** when Render's health check restarts one instance of a service while its other instances keep serving, bex records one `server_failed` naming that instance with Render's `reason.unhealthy`, shows it on REST, GraphQL, MCP, the webhook and the dashboard (exit 137 explained), and alerts under the workspace's failure setting. **Status:** blocked (t001–t004 and t006–t008 done and shipped in `ccd3537b00`; t005, the production walk in `bex-canary`, waits for a production pin carrying `ccd3537b00` — on 2026-12-08 the newest pin, `92f17359a2c8`, does not; t009 closeout follows t005)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The operator reports a health-check restart of a serving instance as an instance exit with cause `unhealthy` — **DONE** | 1h | — |
| [t002](done/t002.md) | bex-api writes one `server_failed` per health-check restart, with `instanceID` and Render's `reason.unhealthy`, while other instances keep serving — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | REST, GraphQL, MCP, the webhook and the dashboard show the restart, and explain exit 137 — **DONE** | 1h | t002 |
| [t004](done/t004.md) | A health-check restart alerts under the workspace's failure-notification setting, once per outage — **DONE** | 45m | t002 |
| [t005](t005.md) | Production check in `bex-canary`: one of two instances restarted for its health check | 45m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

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
