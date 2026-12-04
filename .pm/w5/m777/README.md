# w5 · m777 — A Free web service that sends an uncommonly high volume of traffic to the public internet is suspended until it moves to a paid plan

**Worker:** worker5 **Goal:** as render.com/docs/free § Service-initiated traffic threshold says, a Free web service whose service-initiated public-internet traffic passes a threshold is suspended, cannot be resumed while it stays on Free, and comes back when moved to any paid plan; REST, GraphQL, MCP and the dashboard say why. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record the threshold, the suspender and the restore path | 45m | — |
| [t002](t002.md) | A sweeper suspends Free web services over the threshold, under their own marker | 1h | t001 |
| [t003](t003.md) | A manual resume is refused while the service is on Free; a paid plan lifts the suspension | 45m | t002 |
| [t004](t004.md) | REST, GraphQL, MCP and the dashboard say why the service is suspended and offer the upgrade | 45m | t003 |
| [t005](t005.md) | Live check on dev-5 with a lowered threshold, then production with the default | 30m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h**.

## Definition of done

1. A sweeper suspends a Free web service whose rolling 24h direct egress passes the recorded threshold, in every workspace.
2. Resume is refused while it runs Free; moving to a paid plan and deploying lifts it.
3. `suspenders`, `billingSuspension` and the dashboard banner name the hold and offer the upgrade.
4. ADR018, ADR023 and the `free` row of `docs/render-artifacts/docs-pages.md` record the threshold and the restore path.
5. On production the first sweep suspends no service under the default.
6. `cd lego/backend && go test ./...`, `make lint` and `dashboard` `yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 5), verified the same day against render.com/docs/free § Service-initiated traffic threshold and render.com/docs/service-metrics. bex: [`docs/render-artifacts/docs-pages.md`](../../../docs/render-artifacts/docs-pages.md) marks `free` matched, but nothing in `docs/`, `.pm/` or `lego/` implements this claim; the direct meter (`lego/operator/internal/egressmeter/meter.go`) already counts the traffic per service for billed bandwidth.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and the Free tier's limits ([ADR030](../../../docs/ADR030-pricing.md)).
- **Expected outcome:** a Free web service used to push or pull bulk data off-platform is stopped as on Render, and its owner is told how to restore it.
- **Why now:** signup is open (user decision 2026-11-21, [ADR029](../../../docs/ADR029-static-sites.md)), and [ADR125](../../../docs/ADR125-stable-tenant-egress.md) (w21/m616, proposed) would send all tenant egress through two shared published IPs, which one abusive Free service could get block-listed for every tenant.
- **Recommendations recorded (not user decisions):** Render publishes no threshold: a rolling 24h direct-egress limit, configurable, defaulting to a value no Free web service of the last 30 days reached; the suspender follows Render's dashboard bundle, falling back to `billing`; restore only by a paid plan, as Render's page says. These rest on ADR008 Render parity first; the number itself is bex's choice where Render is silent.
- **Render parity:** included (t006): REST, GraphQL, MCP and the dashboard.
