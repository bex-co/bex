# w10 · m780 — An evicted instance is reported as an eviction with its cause, as Render's `evicted` and `evictionReason`

**Worker:** worker10 **Goal:** When the platform evicts a service's instance (most often for writing past its ephemeral filesystem limit), the owner sees one Instance Failed event that says it was evicted and why, on REST, GraphQL, MCP, the alert email and the dashboard, as Render's `server_failed` carries `evicted` and `evictionReason`, instead of nothing or a misleading failed health check. **Status:** blocked (t001–t003, t006, t007 done, and t004's dev-10 leg; t004's production leg waits for the pin to carry `cf58a2ceab`, then t005 and t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Operator: a served release's evicted instance is recorded with the kubelet's reason — **DONE** | 1h | — |
| [t002](done/t002.md) | `server_failed` says `evicted: true` with an `evictionReason` in Render's words, not a failed health check — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | GraphQL, MCP, the alert email, push and the dashboard Events row carry the eviction; `deploy_ended` too — **DONE** | 1h30m | t002 |
| [t004](t004.md) | Live check: a disposable Free service writes past its ephemeral limit on dev-10, then on production | 1h | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, about 6h**.

## Definition of done

1. On production, a disposable Free service in `bex-canary` that writes past its ephemeral filesystem limit produces `server_failed` with `reason.failure.evicted: true` and an `evictionReason` naming the ephemeral filesystem limit.
2. REST, GraphQL, MCP, the alert email and the dashboard Events row (all eight locales) say the same thing; no `readiness_failed` is reported for the same outage, and a replacement instance serves.
3. `deploy_ended`'s `reason.failure` carries `evictionReason` when a deploy fails by eviction.
4. ADR018's Service events row records the change; the touched suites (`make test`, `cd lego/backend && go test ./...`, `dashboard` `yarn test`) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w10 for only one aspect of render parity (focus on the deep core values)` (2026-12-04, item 5), filed by `/pmx 1,2,5 to w10` after a re-verification on `origin/main` `e9f9c5a1fa`: `instance_exits.go:240-247` skips evicted pods; tenant containers carry an `ephemeral-storage` limit (`app_controller.go:2528`); `rest.go:233` maps only cron evictions; w8/m146 left `evictionReason` unmapped and no board item followed.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): Render's events schema carries `evicted` and `evictionReason`, and its docs tell owners that "repeated instance evictions can indicate that your service is exceeding the storage limit of its ephemeral filesystem" ([troubleshooting-deploys](https://render.com/docs/troubleshooting-deploys)).
- **Expected outcome:** An owner whose service fills its filesystem reads "evicted: exceeded its ephemeral filesystem limit" and fixes the writes, instead of debugging a healthy health-check endpoint or seeing nothing.
- **Why now:** The current answer is wrong, not missing: the w1/m185 case shows an eviction surfacing as a failed health check, which sends owners down the wrong path.
- **Recommendations recorded (not user decisions):** The `evictionReason` wording for node-pressure evictions is bex's (Render documents only the ephemeral-storage case); t005 records it in ADR018.
- **Render parity:** included (t005): the change touches REST, GraphQL, MCP, the alert email and the dashboard.

## Parked (2026-12-05)

The code shipped in `cf58a2ceab`: the operator records a serving instance the kubelet evicted, bex-api reports it as one `server_failed` with `reason {evicted: true, evictionReason}` and no `readiness_failed`, `deploy_ended` carries `evictionReason` when a rollout's pod was evicted, and GraphQL, MCP, the alert email, the push and the dashboard Events row (8 locales) say the same. On dev-10 a disposable Free service evicted for writing 1300 MiB read the same on REST, GraphQL, MCP and the alert email (t004 Progress). DoD 1–2 need production: the gate is `pin must carry `cf58a2ceab``. Next: t004 steps 2–3 on production with the QA user in `bex-canary`, then t005 (compare every surface, including the Events row at 1280 px and 390 px) and t008.
