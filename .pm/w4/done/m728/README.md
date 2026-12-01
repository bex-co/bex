# w4 · m728 — A Free web service's Metrics page shows Render's Application Metrics upgrade card instead of its CPU and memory charts

**Worker:** worker4 **Goal:** a Free web service's Metrics page matches Render's: Application Metrics is a greyed upgrade card, and the cards Render keeps on Free stay. **Status:** done (2026-12-01: all 7 tasks; walked on dev-4 and on production pin `fe6c44514c5c` at 1440 and 390 px)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's Free Metrics card and what stays visible — **DONE** | 30m | — |
| [t002](done/t002.md) | A Free web service's Metrics page shows Render's upgrade card in place of Application Metrics — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Eight locales, and a walk on dev-4 and production — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 3h45m**.

## Definition of done

1. A Free web service's Metrics page shows Render's "Application Metrics" card with greyed mock Memory and CPU charts, "Upgrade to any paid compute plan to view application metrics like memory and CPU usage." and an Upgrade button to Compute, and sends no CPU or memory query.
2. A paid service's Metrics page, and a suspended paid service's, are unchanged; the cards t001 records as kept on Free stay.
3. REST, GraphQL and MCP metric reads are unchanged, and ADR018 § Metrics records that Render's API answer for a Free service is unverified.
4. All eight locales; walked at 1440 and 390 px (t003).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-11-30 (the aspect: the Free compute plan — what Render refuses, tells and withholds on a Free instance, as [render.com/docs/free](https://render.com/docs/free) and Render's public dashboard bundle, entry `index-D5V4ZgbE.js` read 2026-11-30 without sign-in, show), filed by `/pmx them to w4` at `origin/main` `3cf8c29a61`, item 5.
- **Evidence:** Render's `ServiceMetrics-*.js` chunk (`hasAppMetrics` gates the real card; `isFree` renders `Lt`, quoted in t001). bex's `application-metrics-card.tsx` shows Free services' real CPU and memory, a difference ADR018 § Metrics does not record.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the Metrics page of a Free service reads as Render's does.
- **Why now:** the difference is unrecorded and unsigned; Free users are the largest new group since signup opened (2026-11-21).
- **This removes something Free users see today.** Hiding a Free service's CPU and memory charts is the proposal's recommendation under ADR008 (not a user decision); the user may instead sign off keeping them in ADR018 § Metrics, which retires this milestone.
- **Render parity task:** included (t004): the dashboard changes; REST, GraphQL and MCP do not.

## Render's Free Metrics page (t001, 2026-12-01)

Read again without sign-in from Render's public bundle (`index-D5V4ZgbE.js` → `ServiceMetrics-DcvnFzFK.js`, `src-3ULxvRkx.js`, `freeTierPlans-PE7Ufc9i.js`), recorded with hashes in [metrics-page.md § Free service Metrics page](../../../../docs/render-artifacts/metrics-page.md#free-service-metrics-page-w4m728-2026-12-01):

- `isFree` is `plan.name === "Free"`, whatever the type. It clears `hasAppMetrics`, `hasTotalRequests` and `hasResponseTimes`, so **only Outbound Bandwidth stays**: no Total Requests or Response Times, no Status Code, Host or Path filters, and no "Aggregated across all instances" subtitle. The toolbar stays. The milestone filed this as "the network, HTTP and bandwidth cards stay"; Render keeps the bandwidth chart alone.
- The Free card comes **under** Network Metrics. It has an "Application Metrics" heading, then a banner with a `PAID` badge (bolt icon), "Upgrade to any paid compute plan to view [application metrics](https://render.com/docs/service-metrics) like memory and CPU usage." (new tab) and **Upgrade** to the plan page. Below that, at 50% opacity with no pointer events: Percentage/Total, then Memory and CPU with "Limit" and the plan's limits, each drawing one mock point. No Total Instances.
- `hasBandwidthOnly` also drops Last 30 minutes, Last hour and Last 4 hours from the range picker. That is filed as [w4/766](../../766.md).
- Render's REST answer for a Free service's metrics is unverified, so bex's REST, GraphQL and MCP reads stay as they are.

## What shipped (t002–t007)

- **Page:** `showsFreeMetricsCard` (`dashboard/src/features/metrics/lib/free-plan.ts`) covers a service on `free`, but not a static site or a cron job. On such a page, `services.$serviceId.metrics.tsx` mounts no Application card and sends no CPU, memory, limit, target or instance read. The Network card shows Outbound Bandwidth alone, and `FreeApplicationMetricsCard` sits under it. The card's charts are inert static lines naming the Free tier's limits (pinned to `tiers.yaml`). The docs link opens [bex.co/docs/platform/metrics](https://bex.co/docs/platform/metrics), and Upgrade opens the Compute page. The Network card's subtitle now shows only with request charts, as Render's does, which drops it from worker, private service and cron job pages too.
- **Loading frames:** the route's frame (from the parent's loaded service) and the service layout's frame (from the cached service, `useCachedFreeMetricsCard`) draw the same card, inert, under the bandwidth frame.
- **Month-to-date line (t003's production walk):** while `monthToDateBandwidth` settles, the Network card holds the "used this month" line's place with a 20 px placeholder (`network-metrics-card.tsx`), as the route's frame does, so the Free card under it no longer drops 44 px when the figure lands.
- **Locales (t003):** `metrics.freeUpgradeNotice`, `…NoticeLink`, `…Action` and `…Badge` are in en, zh, ko, ja, es, pt, ru and de.
- **Parity (t004):** [ADR018 § Metrics](../../../../docs/ADR018/metrics.md) "Core metrics" row, "Free service page", records what matches and three differences for the user's sign-off: the docs link target, the limits written as bex writes them ("512 MiB", "0.100 cores"), and static mock lines. The range picker drift is filed as w4/766.
- **Simplify (t005):** `/simplify` ran. It found the code clean apart from an unrelated formatting hunk the formatter had added to `network-metrics-card.tsx`, which it dropped.
- **Tests (t006):** tests now cover the card (with the accessibility pass and no Apollo provider), the predicate, the Free limits against `tiers.yaml`, the page's cards for Free, sleeping and suspended Free, paid, suspended paid, untiered, static site and cron job, the route's pending frame, the layout's pending frame, the skeleton's Free region and subtitle rule, the Network card's subtitle and the cached decision. Each of 15 guarded lines was reverted in turn, and its test failed.

## Walk on dev-4 (t003, 2026-12-01, 12:00–12:15 UTC)

The tree's dashboard (`yarn dev --port 50040`) ran against dev-4's bex-api, signed in as a throwaway Kratos identity created through dev-4's Kratos admin API, in its workspace `tea-dc7bfh1jg4r6h1ravbug` (disposable). It used a Free web service `m728-free` and a Starter one `m728-paid`, both `docker.io/traefik/whoami:v1.10.1`, created through GraphQL and deleted after the walk, along with the identity. The pages were walked in headless Chromium at 1440 and 390 px:

- **Free:** Network Metrics (Outbound Bandwidth alone, no subtitle) came first, then Application Metrics. At 1440 the card was 1136 × 700 and its banner one 58 px row: PAID, the sentence and Upgrade. At 390 the card was 358 × 698, and the banner 176 px, with the badge, the sentence and Upgrade on rows of their own. Upgrade's `href` was `/services/<id>/compute` and the docs link's `https://bex.co/docs/platform/metrics`. The mock was inert. The only `Metrics` read the page sent was `BANDWIDTH`, at both widths. There was no horizontal overflow.
- **Starter:** the page was unchanged: Application Metrics, then Network Metrics with its subtitle, Total Requests, Response Times and Outbound Bandwidth. It read `CPU`, `MEMORY`, their limits and targets, `INSTANCES`, `HTTP_REQUESTS`, `HTTP_LATENCY` and `BANDWIDTH`.
- **Loading:** a client-side navigation into the Free service's Metrics page held every GraphQL request for 5 s. The page drew from the cached service at once, with the Free card in its ready place (top 582 px, 700 px tall) and only the bandwidth chart still loading. The skeleton frames (route and layout) are pinned by tests.

**Production half:** recorded below (§ Walk on production).

## Unblocked 2026-12-01 (loopx w4)

- **Affected:** w4/m728/t003 (production half), w4/m728/t007.
- **Source:** verified evidence. The newest pin on `origin/main` is `b09178fd07` (`chore(deploy): pin platform images to fe6c44514c5c`, 2026-12-01 13:49 UTC), which moves `deploy/gitops/base/dashboard.yaml`, and `git merge-base --is-ancestor ace8247dee fe6c44514c5c` succeeds. `dashboard.bex.co`'s main bundle (`/_assets/index-CuIGwaKn.js`, fetched 14:50 UTC) carries "Upgrade to any paid compute plan to view".
- **Gate left:** none. bex-canary bills as `operator_excluded`, and short-lived Starter fixtures there are approved (w4/306 D3, 2026-10-31), so the paid web service costs nothing.
- **Next:** walk t003's production half as the QA user in `bex-canary` on a disposable Free and a disposable Starter web service at 1440 and 390 px, record it below, delete both, then close with t007.

## Walk on production (t003, 2026-12-01, 14:50–15:05 UTC)

Production pin `fe6c44514c5c`, signed in as the QA user (`scripts/qa-login.sh`, session revoked afterwards) in `bex-canary`. A Free web service `qa-20261201-m728-free` (`srv-dc7dtns1picc73ecbho0`, disposable) and a Starter one `qa-20261201-m728-paid` (`srv-dc7dtoqm2ujc73di0b7g`, disposable), both `docker.io/traefik/whoami:v1.10.1`, were created through GraphQL and deleted after the walk; the canary's own services were not touched. Headless Chromium, at 1440 and 390 px:

- **Free:** Network Metrics (Outbound Bandwidth alone, then "0 B used this month", no subtitle) came first, then Application Metrics. At 1440 the card was 1136 × 700 at y 582 and its banner one 58 px row: PAID, "Upgrade to any paid compute plan to view application metrics like memory and CPU usage." and Upgrade. At 390 the card was 358 × 698 at y 526 and the banner 176 px, with the badge, the sentence and Upgrade on rows of their own. Upgrade's `href` was `/services/<id>/compute`, and the docs link opened `https://bex.co/docs/platform/metrics` in a new tab. The mock was inert at 50% opacity with no pointer events and read "Percentage Total Memory Limit 512 MiB CPU Limit 0.100 cores". The only `Metrics` read the page sent was `BANDWIDTH`, at both widths. No page scrolled sideways.
- **Starter:** unchanged: Application Metrics, then Network Metrics with "Aggregated across all instances", Total Requests, Response Times and Outbound Bandwidth. It read `CPU`, `MEMORY`, their limits and targets, `INSTANCES`, `HTTP_REQUESTS`, `HTTP_LATENCY` and `BANDWIDTH`. Suspended (`suspendService`), its page kept the same two cards and the subtitle at both widths.
- **Loading:** a click on the sidebar's Metrics (at 390, inside the sidebar sheet) from the Free service's Events, with every GraphQL request held 5 s, drew the Free card at once, but 44 px above its ready place (y 538 against 582 at 1440, 482 against 526 at 390). The Network card's bandwidth chart held its height, but the "used this month" line stayed silent until `monthToDateBandwidth` answered. No card sat under the Network card before this milestone, so the late line moved nothing. Fixed with this close: the line's place is held by a placeholder of the route frame's size (`h-5 w-48`) while the first result settles. The tree's dashboard on dev-4 (a throwaway Kratos identity and a Free service `m728-frame-free`, both deleted afterwards) reproduced the drop with the fix reverted (538 against 582) and, with it, drew the card at 582 pending and ready at 1440 and at 526 both ways at 390. Test: `network-metrics-card.test.tsx` "holds the month-to-date line's place while the first result is still settling", which fails with the placeholder removed.
