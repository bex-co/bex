# w9-routine · m1191 — Sandbox usage reaches Stripe again: every meter value fits Stripe's 15 digits, and the rejected hours are written off

**Worker:** worker9 **Goal:** every meter event bex sends fits Stripe's value limits (at most 15 digits and at most 12 decimal places) on every branch of `stripeMeterEvent`. The sandbox CPU and memory hours Stripe rejected since the 2026-11-18 cutover are acknowledged with a reason and not replayed (user decision 2026-12-23). A reject queue that grows pages someone the same day instead of sitting in a digest. **Status:** done (2026-12-25)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Every meter value fits Stripe's 15 digits and 12 decimal places](done/t001.md) — **DONE** | 45m | — |
| t002 | [A growing reject queue pages, and the warning that fired for three weeks is explained](done/t002.md) — **DONE** | 45m | — |
| t003 | [`repair` works the whole reject queue oldest first, with a guarded live mode](done/t003.md) — **DONE** | 1h | — |
| t004 | [Production: acknowledge the rejected sandbox hours](done/t004.md) — **DONE** | 45m | t001, t003 |
| t005 | [Production: the queue is empty and a day of usage adds no reject](done/t005.md) — **DONE** | 30m | t002, t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, about 4h40m**.

## Definition of done

- No meter event bex emits has more than 15 digits or more than 12 decimal places: a property test covers every branch of `stripeMeterEvent`, and the production example `223374.301675977651` is sent as `223374.301675978`.
- On production, `max(bex_billing_export_rejected_rows)` reads 0. Every row open on 2026-12-23 was acknowledged with an actor and a reason (user decision 2026-12-23: no replay).
- 24 hours of sandbox usage add no reject.
- A reject queue that grows over 6 hours fires a critical alert (promtool test in `alerts_test.yml`).

## Source + Goal linkage

- **Source:** item 1 of `/pm-brainstorm for w9-routine from the email alerts` (2026-12-14), from the daily digests' 3–7 `BillingPermanentReject` lines. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170` and production, and filed by the user's `/pm them to w9-routine`. No workspace id, customer id or amount is recorded here.
- **Measured on production (2026-12-15 03:45Z):**
  - `billing_export_issues` holds 1,311 open `permanent_reject` rows: 654 `sandbox_cpu_seconds` and 657 `sandbox_memory_gb_seconds`. 1,297 are in `bex` and 14 in one customer workspace, all in a single hour.
  - Their windows run from 2026-11-21 05:00Z to 2026-12-13 03:00Z, and rejects still arrive at 70–100 a day (76 on 12-13, 80 on 12-14).
  - Every open row carries the same error: `invalid_request_error`, "The value in the event payload can have at most 15 digits". Only one sandbox row has ever reached Stripe, an hour whose value happened to round to exactly 15 digits. In effect, no sandbox CPU or memory has been billed since the [w22/m314](../../../w22/done/m314/README.md) cutover on 2026-11-18.
- **Cause (`origin/main`):**
  - `scaleUnits` (`lego/backend/internal/pricing/pricing.go:220-228`) rounds with `TrimDecimal(…, 12)` and never caps the total digits. `SandboxUsageWeightedUnits` (`:311`, `:315`) uses it.
  - The CPU factor is about 938.55 units per CPU-second and the memory factor about 148.6 per GiB-second, and neither decimal terminates. So 2 CPU-seconds or 7 GiB-seconds already make 16 digits.
  - The value is sent from `stripeMeterEvent` (`lego/backend/internal/billing/stripe.go:656`) through `IngestBatch` (`:440`). No cap exists anywhere.
  - At risk but not yet hit:
    - `CronComputeUnits` (`pricing.go:363`, factor about 1.001) fails once a cron job runs 999 seconds or more in an hour. The longest since 12-01 was 44 seconds.
    - `scaleDown` (`stripe.go:703-708`) fails at 1,000 GiB of egress, or 1,000 GB-hours of storage, disk or snapshot, in one hour. Production's largest is about 20.
  - Stripe documents neither limit. Its error text names both: "at most 15 digits" (now) and "at most 12 decimal places" (the egress rows [w3-routine/036](../../../w3-routine/done/036.md) repaired).
- **Replay horizon and invoices:**
  - Retry is refused once `window_start` is more than 34 days old (`billing_operations.go:30,178`), and the emitter uses the same cut-off (`emitter.go:47,222`).
  - The earliest 2 rows are lost at 2026-12-25 05:00Z, so retry them by 04:00Z, while an hourly emitter run can still pick them up. The bulk (from 11-26) is lost at 2026-12-30 00:00Z, and the customer's rows at 2027-01-01 03:00Z.
  - Stripe adds a late event to no invoice that is already finalized (the default grace is 1 hour). `bex` renews on the 16th, so hours replayed after about 2026-12-16 01:00Z reach the meter summaries but not December's invoice. `bex` is a first-party workspace, so no customer's charge moves.
  - The customer's 14 rows are stamped before its subscription began, so they fall outside any billing period whether replayed or not.
- **Repair path:** `scripts/stripe-billing-reconcile.sh`.
  - `issues` and `repair`'s lookup see only the oldest 100 open rows (`api.go:340`).
  - `repair <txn> retry <actor> <reason>` handles one row per call, is a dry run unless `APPLY=1`, and refuses a live key unconditionally ("a guarded live repair needs its own decision").
  - A retry sets the row back to pending, and the next emitter run recomputes the value from the stored quantity. So t001 must be on production before t004 replays anything; a retry before that is rejected again and reopens the issue.
- **Alert:** `BillingPermanentReject` (`deploy/gitops/base/rules/alerting_rules.yml:2363`) is a warning at `> 0`. It has fired on both bex-api pods since about 2026-11-21 and reached only the daily digest, and no board item owned it.
- **Goal linkage:** usage billing as on Render ([ADR023](../../../../docs/ADR023-usage-metering.md); sandboxes are billed for the CPU they use and the memory they are allocated, [w6/m566](../../../w6/done/m566/README.md)). A meter Stripe rejects bills nothing.
- **Expected outcome:** sandbox usage bills again in every workspace, the three weeks of rejected hours reach Stripe's meter summaries, and the next new class of reject pages within 6 hours.
- **Why now:** every day adds 70–100 rejected hours, and the oldest are lost on 2026-12-25. The same missing cap waits in cron compute and in the egress and storage meters.
- **Render parity is omitted:** nothing changes on REST, GraphQL, MCP or the dashboard. Values are rounded in their 15th digit.
- **Decision state:** t004 is a live repair. The script's own rule makes it wait for the user's go-ahead; the user's `/pm them to w9-routine` filed it but did not give that go-ahead.

## Findings (2026-12-15, t001–t003)

- **Why the warning went unnoticed.** `BillingPermanentReject` is `severity: warning`, and Alertmanager routes every warning to `platform-digest`: one email a day listing every open warning (`deploy/gitops/base/prometheus.yaml`). A reject queue that grew by 70–100 rows a day looked the same in that digest as one row awaiting a decision. `BillingPermanentRejectGrowing` (critical, to the paging route) now fires when the queue is larger than 6 hours earlier.
- **Whether the warning should name the oldest row's horizon.** No metric carries the oldest open row's hour: `bex_billing_export_rejected_rows` is a count. The warning now says a rejected hour can be retried until 34 days after it, and `repair-all`'s dry run prints the oldest window and lists every row past the horizon. A gauge of the oldest open reject's hour would let the warning name the date; it is not needed for the page and was not added.
- **For t005:** when this was written, `scripts/stripe-billing-reconcile.sh report` did not convert sandbox CPU and memory rows to weighted units. [w2/m1177](../../../w2/blocked/m1177/README.md) t002 (`5ca833b4db`) now does (`normalized_value` in `scripts/stripe_billing_reconcile.py`), so `report` compares `sandbox_compute_seconds` like with like.
- **Retry order.** A retried row is sent again with the value the running code computes from its stored quantity. So t004 replays nothing before production runs t001's commit (`git log --grep 'w9-routine/m1191 t001'`): a retry before that is rejected again and reopens its issue.

## Landing (2026-12-20)

- t001–t003 were rebased over [w2/m1177](../../../w2/blocked/m1177/README.md)'s `5ca833b4db`, which had shipped the 15-digit rounding for the scaled meters (`pricing.StripeMeterDecimal`) the day after this milestone was filed. That rule is now the only one: `fitMeterValue` delegates to it and `TrimDecimal` is gone. This milestone adds the fit on every branch, the `meter_value_too_large` hold, a fix to `StripeMeterDecimal` for whole numbers of 15 digits, the paging alert, the paged issues API and `repair-all`.
- Production already carries `5ca833b4db` (pin `391bac72e236`, 2026-12-20), so new sandbox hours should no longer be refused for their digits, and a retried sandbox row would be accepted. `repair-all` reads past the oldest 100 rows only once production runs t001's commit (the paged `GET /v1/billing/export-issues`); against an older bex-api each run works the oldest 100.
- **The same rows are w2/m1177 t004's.** That task acknowledges them by default (nothing is sent to Stripe) and retries only if your approval is recorded in its README. Your go-ahead for t004 here decides both: a retry here, or an acknowledgement there. Whichever runs first settles the rows.

## Decision 2026-12-23 (`/unblock w9-routine`)

- **Affected:** t004, t005 and the definition of done. It settles [w2/m1177](../../../w2/blocked/m1177/README.md) t004's rows too: they are the same ones, and that task's default was already to acknowledge.
- **User decision:** acknowledge every open row and replay none. The user accepts writing off about $26, nearly all of it bex's own usage; one customer workspace's share is under $1.
- **Read on production 2026-12-23** (read-only SQL, counts only): 1,331 open rows, 1,317 in the first-party workspace and 14 in one customer workspace, with windows from 2026-11-21 05:00Z to 2026-12-13 09:00Z. The last was first seen on 2026-12-15 09:18Z, and rows since 2026-12-20 are `emitted`, so the fix holds.
- **Why not replay:** every window is in the period that ended 2026-12-16 00:00Z. Stripe finalizes a cycle invoice at most 72 hours later and puts later usage on no invoice, so a replay would change meter summaries and bill nothing. That the invoice is final is inferred from this rule: `.env` holds no Stripe key, so it was not read. The decision does not depend on it.
- **Reference:** none applies. No customer-facing behavior or charge changes.
- **Remaining gates:** none. Production's pin carries `6c14678862` (t001, t003).

## Result 2026-12-25

- **Acknowledged:** all 1,331 open rows (664 CPU, 667 memory), with the actor `bex-operator` and the reason of t004. None was retried and nothing was sent to Stripe. No row of another class was open.
- **Read on production afterwards:** `max(bex_billing_export_rejected_rows)` is 0 and `BillingPermanentReject` has ended. In the 24 hours to 05:00Z, 90 sandbox CPU and memory rows were exported and none was refused; since 2026-12-20, 18,065 rows of every kind, and none was refused. The figures are in [t005](done/t005.md).
- **The script:** `repair-all … acknowledge` no longer asks for a Stripe key; `retry` still does ([t004](done/t004.md)).
- **Left as it was:** the pending usage from 2026-12-13 10:00Z to 2026-12-18 08:00Z and its alert `BillingUsageBelowFloor` wait for the decision in [w9-routine/165](../../blocked/165.md).
