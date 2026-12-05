# w5 · m777 — A Free web service that sends an uncommonly high volume of traffic to the public internet is suspended until it moves to a paid plan

**Worker:** worker5 **Goal:** as render.com/docs/free § Service-initiated traffic threshold says, a Free web service whose service-initiated public-internet traffic passes a threshold is suspended, cannot be resumed while it stays on Free, and comes back when moved to any paid plan; REST, GraphQL, MCP and the dashboard say why. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record the threshold, the suspender and the restore path — **DONE** | 45m | — |
| [t002](done/t002.md) | A sweeper suspends Free web services over the threshold, under their own marker — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A manual resume is refused while the service is on Free; a paid plan lifts the suspension — **DONE** | 45m | t002 |
| [t004](done/t004.md) | REST, GraphQL, MCP and the dashboard say why the service is suspended and offer the upgrade — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Live check on dev-5 with a lowered threshold, then production with the default — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 5h**.

## Definition of done

1. A sweeper suspends a Free web service whose rolling 24h direct egress passes the recorded threshold, in every workspace.
2. Resume is refused while it runs Free; moving to a paid plan and deploying lifts it.
3. `suspenders`, `billingSuspension` and the dashboard banner name the hold and offer the upgrade.
4. ADR018, ADR023 and the `free` row of `docs/render-artifacts/docs-pages.md` record the threshold and the restore path.
5. On production the first sweep suspends no service under the default.
6. `cd lego/backend && go test ./...`, `make lint` and `dashboard` `yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 5), verified the same day against render.com/docs/free § Service-initiated traffic threshold and render.com/docs/service-metrics. bex: [`docs/render-artifacts/docs-pages.md`](../../../../docs/render-artifacts/docs-pages.md) marks `free` matched, but nothing in `docs/`, `.pm/` or `lego/` implements this claim; the direct meter (`lego/operator/internal/egressmeter/meter.go`) already counts the traffic per service for billed bandwidth.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and the Free tier's limits ([ADR030](../../../../docs/ADR030-pricing.md)).
- **Expected outcome:** a Free web service used to push or pull bulk data off-platform is stopped as on Render, and its owner is told how to restore it.
- **Why now:** signup is open (user decision 2026-11-21, [ADR029](../../../../docs/ADR029-static-sites.md)), and [ADR125](../../../../docs/ADR125-stable-tenant-egress.md) (w21/m616, proposed) would send all tenant egress through two shared published IPs, which one abusive Free service could get block-listed for every tenant.
- **Recommendations recorded (not user decisions):** Render publishes no threshold: a rolling 24h direct-egress limit, configurable, defaulting to a value no Free web service of the last 30 days reached; the suspender follows Render's dashboard bundle, falling back to `billing`; restore only by a paid plan, as Render's page says. These rest on ADR008 Render parity first; the number itself is bex's choice where Render is silent.
- **Render parity:** included (t006): REST, GraphQL, MCP and the dashboard.

## Results (2026-12-05, parked)

**Verdict: work.** Nothing in `lego/` suspended a service for its own outbound traffic, while the `free` row of `docs-pages.md` was marked matched. Render's page and its dashboard bundle (`Free Tier High Egress`, `suspension_type: free_tier_high_egress`, the "Service suspended" banner) confirm the behavior.

- **Shipped in `bb2db098e6`:** `highegress.Sweeper` suspends a web service running Free that sent at least `BEX_FREE_HIGH_EGRESS_BYTES` (10 GiB when unset) to the public internet in the last 24 hours, every five minutes, in every workspace, under the platform hold `app.bex.co/high-egress-suspended`. It reports `billing` on REST, GraphQL and MCP and `billingSuspension: "free_tier_high_egress"`; resume on Free is refused (`FREE_TIER_HIGH_EGRESS`, precondition `high_egress`; REST keeps Render's codes); a paid plan lifts it at once, with the deploy of a saved one, or at the next sweep. The dashboard shows Render's banner with Upgrade compute plan. Records: [ADR023 § Service-initiated traffic threshold](../../../../docs/ADR023-usage-metering.md#service-initiated-traffic-threshold-w5m777), the ADR018 services-lifecycle row, the docs-pages `free` row.
- **The default's evidence:** production's Prometheus, 2026-12-05: over the 29 days it held, no service sent more than 0.13 GiB in any rolling day; the sweep's own query, run before the deploy, returned 551 services with 0.06 GiB the most and none at 10 GiB.
- **Checks:** `cd lego/backend && go test ./...`, `make test` and `make lint` (four modules) from `lego/operator/`, dashboard `yarn lint` and `yarn test` (1017 files, 14866 tests); mutation checks in [t008](done/t008.md).
- **Left (t005, then t009):** after production's pin carries `bb2db098e6`, read bex-api's `free high egress: first read` line and confirm no service was suspended. The dev-5 lowered-threshold walk could not run: the shared local cluster has served no API since 2026-11-24 and its rebuild needs the host's inotify limits raised ([t005](done/t005.md)).

## Production check (2026-12-05, t005, pin `5d12d65a8c7e`)

Pin `5d12d65a8c7e` (`85273133c8`, carries `bb2db098e6`): both `bex-api` replicas ran `bex-operator@sha256:fa40ea003c1e…` from 11:06 UTC. Details and the table of calls: [t005](done/t005.md).

- **The first sweep (DoD 5):** each replica logged `free high egress: first read: 9 Free web services, the most sent 69354528 bytes in 24h0m0s, threshold 10737418240 bytes` (the other 69335632), about 0.065 GiB against 10 GiB. Through 11:54 UTC no replica logged a suspension or a sweep error, and none of production's 35 Apps carries `app.bex.co/high-egress-suspended`.
- **The path (DoD 2, 3), on production in place of dev-5:** the shared local cluster is still down, so the lowered-threshold walk could not run. Instead, as the QA user in `bex-canary`, on a Free web service created for it (disposable), `qa-20261205-m777-web` (`srv-dc9vj0tdeenc73d9r1og`), the hold's mark was set with the production kubeconfig over a REST suspend. REST, GraphQL and MCP then listed `["billing","user"]`; REST resume answered 202 and left it suspended with `["billing"]`; resume then answered REST's 400, GraphQL's `FREE_TIER_HIGH_EGRESS` and MCP's refusal naming the paid plan, with GraphQL `billingSuspension: "free_tier_high_egress"`; the 11:51 sweeps kept the hold on Free; and `updateServicePlan` to Starter lifted it at once (`suspender_removed` with `actor: "billing"`, `plan_changed`, `service_resumed`, deploy live at 11:52:27). The production dashboard bundle maps the hold to the "Service suspended" banner with Upgrade compute plan; the banner was not seen rendered, as no browser was available. The meter's trigger itself was not driven on production and rests on `highegress_test.go`.
- **CI (DoD 6):** `deploy.yml` passed on `5d12d65a8c7e` and on every later `main` commit through `e097d80b24`.
- **Records (DoD 4):** ADR018's services-lifecycle row now records this check.

**Cleanup:** the service was deleted (`DELETE` 204, by-id `GET` 404, nothing left in the namespace), the run-minted key was revoked, the QA session logged out, and the state file, jar and kubeconfigs were deleted.

## Decisions

- **2026-12-05, `/loopx w5` (verified evidence, no user decision):** the gate, pin must carry `bb2db098e6`, holds. The newest pin on `origin/main` is `85273133c8` `chore(deploy): pin platform images to 5d12d65a8c7e`, `git merge-base --is-ancestor bb2db098e6 5d12d65a8c7e` exits 0, and production's `bex-api` runs that pin's `bex-operator@sha256:fa40ea003c1e…` (both replicas started 11:06 UTC). Affects t005 and t009. Next: t005 reads bex-api's `free high egress: first read` line and checks that no App carries `app.bex.co/high-egress-suspended` (the only source of `billingSuspension: "free_tier_high_egress"`); the dev-5 walk runs only if the shared local cluster is back; t009 closes the milestone if the definition of done holds. No gate remains.
- **2026-12-05, `/loopx w5`, closed:** t005's production check held on pin `5d12d65a8c7e` (§ Production check): the first sweep read 9 Free web services, the most 69 MB in a day, and suspended none; with the hold placed on a disposable Free web service, every surface named it and refused a resume on Free, a sweep kept it, and an upgrade to Starter lifted it at once. The dev-5 walk was replaced by that production walk, as the local cluster is still down. t009 moved the milestone to `done/`.
