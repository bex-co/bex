# w9-routine · m448 — Every cron job is charged at least $1 a month, as on Render

**Worker:** worker9 **Goal:** a cron job whose runs cost less than $1 in a billing month is charged up to $1 on that month's invoice, and one whose runs cost $1 or more is charged nothing extra, as Render's "minimum monthly charge of $1 per cron job service" **Status:** blocked (date gate: 2027-01-03T01:00Z; t001–t009 done; t011's cron job was created, run and deleted in `bex` on 2026-12-24, and its December minimum is charged from that time)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture Render's $1 cron minimum: proration, suspended and deleted cron jobs, invoice line — **DONE** | 45m | — |
| [t002](done/t002.md) | Amend ADR030 and the ADR018 cron row: bex charges the $1 minimum — **DONE** | 20m | t001 |
| [t003](done/t003.md) | Top up each cron job's billing-period run charge to $1 with a deterministic micro-USD meter event — **DONE** | 1h 30m | t001 |
| [t004](done/t004.md) | Provision the cron-minimum Stripe meter and price and sync them onto every contract — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Show the minimum: a "Cron job minimum" charges line and "$1/month minimum" on the cron create form and Plan page — **DONE** | 1h | t003 |
| [t006](done/t006.md) | Real-Postgres tests of the top-up: no runs, runs over $1, deleted mid-period, re-run idempotent — **DONE** | 45m | t003 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t011](t011.md) | Production: one cron job in `bex` puts a real "Cron job minimum" item on a Stripe invoice | 30m | t009 |
| [t010](t010.md) | Closeout | 15m | t008, t009, t011 |

## Definition of done

- On production, a cron job in a paid workspace that ran nothing (or ran for cents) during a billing period shows a "Cron job minimum" line on that period's Stripe invoice that brings its charge to exactly $1.00, and a cron job whose runs cost more than $1 in the same period has no such line.
- Settling the same period twice (a retried seal, a manual `SettleWorkspace`) does not charge the minimum twice.
- The New Cron Job form and a cron job's Plan page say a cron job is billed per second of run time with a $1/month minimum, in every dashboard language; the workspace charges card lists the minimum as its own row.
- `docs/ADR030-pricing.md` no longer says bex "adds no $1 monthly floor", and `docs/ADR018-render-parity.md`'s Cron job row records the minimum with evidence.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for one aspect of render-parity` (2026-11-16), filed by `/pmx … for w9-routine`. Evidence:
  - [render.com/docs/cronjobs](https://render.com/docs/cronjobs) (read 2026-11-16): "Billing is prorated by the second, based on active running time during a given month." and "There is a minimum monthly charge of $1 per cron job service."
  - `docs/ADR030-pricing.md` (w8-routine/048 paragraph, "Extended to Cron Jobs 2026-10-15") cites that sentence and then says "bex's per-second compute billing applies as for any paid service; it adds no $1 monthly floor." `docs/ADR018-render-parity.md` records no such divergence and no user sign-off for it.
  - [w4/546](../../../w4/done/546.md) shipped per-minute cron pricing and left the floor as "ADR030's separate decision".
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): every customer-facing behavior matches render.com, and a divergence stands only when ADR018 records it with the user's sign-off. Closes the last cron-billing difference on ADR018's Cron job row.
- **Expected outcome:** cron jobs bill as on Render: per second of run time, never less than $1 per cron job per month. Price surfaces state the minimum before someone creates one.
- **Why now:** cron jobs are paid-only (w8-routine/048) and priced per minute of run time (w4/546); the floor is the one remaining cron-billing difference, and ADR030 currently carries an unsigned divergence that the AGENTS.md parity rule requires amending. Each month it stays open is another invoice period billed differently from Render.
- **Decision state:** this milestone implements the `/pm-brainstorm` **recommendation**, matching Render, because the repository's parity rule makes that the default (ADR008; parity work is never parked on an optional decision). It is not a user decision. The alternative, keeping no floor, is a divergence that would need the user's sign-off recorded in ADR018; until then the tasks implement the floor.
- **Render parity task:** included. The milestone changes GraphQL (charges breakdown) and the dashboard (charges card, cron create form, Plan page). REST and MCP have no billing surface on Render, so they stay `—`.

## Progress (2026-11-16)

- **Shipped:** t001–t009. The minimum is **$0.70**, Render's $1 × 0.70 under ADR030 §2, not $1 as the goal line above says ([t001 findings](done/t001.md)). Charging $1 stays a variant for the user (ADR030 §18). The definition of done's "$1.00" reads as the cron job minimum, $0.70.
- **Design change from t004:** the Stripe catalog is at its 20-item limit, so the top-up is a pending "Cron job minimum" invoice item on the Subscription, not a meter and Price. No live-Stripe step is needed.
- **Gate (clears by itself, no user action):**
  1. The production pin must carry this milestone's commit. Check `git merge-base --is-ancestor "$(git log -1 --format=%H --grep="w9-routine/m448" origin/main -- lego/backend)" <the newest "pin platform images to" commit on main>`.
  2. Then a calendar month has to close with a cron job in a paid workspace. November 2026 is charged from 2026-12-03 01:00 UTC.
  3. Then t010 checks the Stripe invoice item on that workspace's Subscription and the `cron_minimum_microusd` row (one per cron job, none for a cron job whose runs cost $0.70 or more), and confirms a second sweep added nothing.

## Unblock & production check (2026-12-05, `/pm unblock w9-routine/m448`, verified evidence)

- **Affected:** t010. **Source:** verified evidence, not a user decision.
- **Prior gate cleared:** production pin `4216b9728a2c` (`d4544d820c`) carries both `70a8575b3` and `71e50bee4` (`git merge-base --is-ancestor` exits 0 for both), and `2026-12-03T01:00Z` has passed.
- **Verified live on production (2026-12-05, read-only queries on `bex-db-1`, plus live REST/GraphQL as the QA user):**
  - `usage_meter_cursors` has `cron_minimum_microusd` at `2026-11-01 00:00:00+00`.
  - `cron_minimum_months` for `2026-11-01` recorded 11 active cron jobs, all in `bex-canary` (`tea-daif693dqjvc73e7as3g`).
  - `usage_hourly` (`kind = 'cron_minimum_microusd'`, `window_start = '2026-11-30 23:00:00+00'`) holds 11 rows totaling `7,696,523` micro-USD (`$7.70`), matching exact micro-USD top-ups to `$0.70` across zero-run and partial-run cron jobs (e.g. `700000` for 0s runs; `697651` for 1260s starter; `699217` for 420s starter; `699832` for 90s starter; `699912` for 47s; `699950` for 27s; `699961` for 21s).
  - Subsequent hourly sweeps (>50 hours since `2026-12-03T01:00Z`) wrote nothing further (still 11 rows, cursor unchanged, 0 `billing_export_issues` rows).
  - Live REST `GET /v1/usage?ownerId=tea-daif693dqjvc73e7as3g&period=2026-11` and GraphQL `usage(ownerId: "tea-daif693dqjvc73e7as3g", period: "2026-11")` both report the `cron_minimum_microusd` meter (`$7.70`) and all 11 retired cron job resources with retained names and `$0.70` total each.
- **Why t010 remains blocked:**
  - All 11 November 2026 cron jobs belonged to `bex-canary` (`tea-daif693dqjvc73e7as3g`), which has `billing_excluded = true`. Because the billing outbox intentionally skips `billing_excluded` workspaces, all 11 rows stay `billing_export_state = 'pending'` and never reached Stripe.
  - Zero non-excluded (`billing_excluded = false`) workspaces had a cron job active in November 2026 (`0` rows in `cron_minimum_months` for `billing_excluded = false`), and zero cron jobs currently exist on production (`apps WHERE type = 'cron_job'` is `0`, `cron_minimum_months` for `2026-12-01` is `0`).
  - `addCronMinimumItem` (`lego/backend/internal/billing/cron_minimum.go`) has therefore never run against real Stripe (neither in Stripe sandbox — no `BEX_TEST_STRIPE_KEY` is present in this checkout — nor in production Stripe), and t004 deferred its Stripe sandbox criterion to t010.
- **Remaining gate (needs the user via `/unblock w9-routine`):** choose one to unblock t010:
  1. Provide a Stripe test-mode key (`BEX_TEST_STRIPE_KEY`) so t010 can exercise `addCronMinimumItem` against Stripe sandbox and confirm the `"Cron job minimum: <name>, <Month YYYY>"` invoice item end to end;
  2. Authorize creating a cron job in a non-excluded billable workspace (e.g. `bex`, `tea-d98210cbbpdc73dcrkvg`, incurring $0.70 when the calendar month closes) and waiting for that month's close to observe the live Stripe invoice item; or
  3. Decide that the live November 2026 sweep + REST/GraphQL verification in `bex-canary` (alongside t004's stub-Stripe tests and t006's real-Postgres tests) is sufficient to close `w9-routine/m448` without a live Stripe invoice item.

## Decision 2026-12-23 (`/unblock w9-routine`)

- **Affected:** t010, and the new t011.
- **User decision:** option 2 of 2026-12-05. The worker may create one cron job in the user's own `bex` workspace before 2026-12-31, run it once and delete it, at a cost of $0.70.
- **Why:** the invoice item has never been written to a real Stripe account, and the first paying customer with a cron job should not be the one to find a fault in it. Render charges a minimum of $1 per cron job a month ([cronjobs](https://render.com/docs/cronjobs)); $0.70 is that price under ADR030 §2.
- **Read on production 2026-12-23:** `cron_minimum_months` has 11 rows for November and 9 for December, all in `billing_excluded` workspaces, so nothing else will test this by itself.
- **Next:** t011 now; after the cron job is created and deleted, park the milestone on `date gate: 2027-01-03T01:00Z`.

## The test cron job (2026-12-24, t011 step 1)

- **Created, run once, deleted** in `bex` (`tea-d98210cbbpdc73dcrkvg`) under the user's decision of 2026-12-23, signed in as the QA user, an admin there (`scripts/qa-login.sh`; no API key was made): `crn-dcma154ru6gs73e6gf40` (disposable), named `cron-minimum-check`, Starter, image `busybox:1.37`, schedule `0 0 1 7 *` so that it never fired by itself.
  - Created 04:33:24Z. Its one run, `crr-24ld2rrrrbj62i8ntk4d`, was triggered by hand and succeeded (04:33:43Z to 04:34:45Z).
  - Deleted 05:02:12Z, after 29 minutes. `GET /v1/services/{id}` answers 404, and the workspace's namespace holds nothing of it.
- **Why it lived past 05:02Z:** only the hourly sweep, at two minutes past the hour, writes `cron_minimum_months`, and only for cron jobs that exist at that moment. One created and deleted between two sweeps leaves no row and owes no minimum.
- **Recorded on production (read-only, `bex-db-1`):**
  - The 05:02Z sweep wrote one `cron_minimum_months` row for it, month `2026-12-01`, still there after the delete. It is the only December row in a workspace that is billed.
  - Its run is metered as 62 `cron_instance_seconds` (tier `starter`, window 04:00Z).
  - Its name is retained in `resource_display_names`.
- **What December must charge:** 62 s × $0.0000018667 = 116 micro-USD of runs, so a top-up of **699,884 micro-USD** and an invoice item of **$0.70** named "Cron job minimum: cron-minimum-check, December 2026".
- **When it can be read without a Stripe key:**
  - `bex`'s Stripe period runs 2026-12-16 to 2027-01-16, so on 2027-01-03 the item is pending on the upcoming invoice. bex shows only that invoice's total.
  - From 2027-01-16 the closed invoice's `invoicePdfUrl` (`GET /v1/usage?ownerId=…`, `billing.invoices[0]`) lists every line by name. Checked 2026-12-24 on the invoice that closed on 2026-12-16.
- **Next, from 2027-01-03T01:00Z:** t011 step 3. The first sweep that charges December is at 01:02Z, the export follows it, and the "no second item" check needs the 02:02Z sweep.
