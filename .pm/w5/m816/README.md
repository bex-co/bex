# w5 · m816 — A health-check restart of one instance is recorded and reported, as on Render

**Worker:** worker5 **Goal:** when Render's health check restarts one instance of a service while its other instances keep serving, bex records one `server_failed` naming that instance with Render's `reason.unhealthy`, shows it on REST, GraphQL, MCP, the webhook and the dashboard (exit 137 explained), and alerts under the workspace's failure setting. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The operator reports a health-check restart of a serving instance as an instance exit with cause `unhealthy` | 1h | — |
| [t002](t002.md) | bex-api writes one `server_failed` per health-check restart, with `instanceID` and Render's `reason.unhealthy`, while other instances keep serving | 1h15m | t001 |
| [t003](t003.md) | REST, GraphQL, MCP, the webhook and the dashboard show the restart, and explain exit 137 | 1h | t002 |
| [t004](t004.md) | A health-check restart alerts under the workspace's failure-notification setting, once per outage | 45m | t002 |
| [t005](t005.md) | Production check in `bex-canary`: one of two instances restarted for its health check | 45m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006, t007 |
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

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-06, round 14, item 1). Render: [render.com/docs/health-checks](https://render.com/docs/health-checks) (read 2026-12-06) — "If your service has other instances that are healthy, Render continues routing traffic to them.", "If an instance fails consecutive health checks for 60 seconds, Render automatically restarts the instance.", "In this case, Render notifies you according to your settings."; [render.com/docs/troubleshooting-deploys](https://render.com/docs/troubleshooting-deploys) on exit 137; Render's pinned OpenAPI `serverFailed` (`instanceID`, `reason.unhealthy`, `reason.nonZeroExit`). bex: `lego/operator/internal/controller/instance_exits.go:300` drops 137/143, `lego/backend/internal/store/reconciler.go:1988` drops an already-unready instance's exit, and [ADR018 services-lifecycle row 45](../../../docs/ADR018/services-lifecycle.md) lists a failed liveness check as not recorded, with no sign-off.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the service events feed (ADR018 Service events row, w3-routine/m7 lineage).
- **Expected outcome:** an instance that keeps failing its health check behind healthy siblings is visible in Events, webhooks and alerts, as on Render, instead of restarting silently.
- **Why now:** w5 round 13 made suspensions and the events feed precise; this is the largest remaining hole in that feed, and a crash-looping instance behind healthy ones is otherwise invisible.
- **Related:** [w4/664](../../w4/blocked/664.md) (parked: a false `server_failed` on scale-up) is a constraint on t001–t002, not part of this milestone; [w8-routine/264](../../w8-routine/blocked/264.md) owns the restart's timing.
- **Recommendation recorded (not a user decision):** [render.com/docs/notifications](https://render.com/docs/notifications) lists only "A running service becomes unhealthy", not an instance restart; the alert follows the health-checks page's "In this case, Render notifies you according to your settings". This rests on ADR008 Render parity first; the user has not signed it off.
- **Render parity:** included (t006): REST, GraphQL, MCP, the webhook and the dashboard.
