# w9 · m1193 — Stripe webhooks page only for real faults: a newer date in the same API release is a warning, and other products' Checkout Sessions are acknowledged

**Worker:** worker9 **Goal:** the two critical billing-webhook alerts fire only when bex would mishandle an event. An event whose API version shares the SDK's release name (both `dahlia`) is counted as skew and dispatched without a page; a different release still pages. A `checkout.session.completed` for a session bex did not create (another product on the shared Stripe account) is acknowledged with a 2xx instead of failing through three days of Stripe retries. A Stripe SDK bump that changes the release fails CI until the endpoint is rotated, and the runbook says how to rotate a live endpoint. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Compare API release names, not dates, and page once per fault](t001.md) | 1h | — |
| t002 | [Acknowledge Checkout Sessions bex did not create](t002.md) | 45m | — |
| t003 | [CI ties the SDK's API release to the endpoint's, and the runbook gains the live rotation](t003.md) | 45m | — |
| t004 | [Production: 24 hours of live webhooks with no Drift and no Rejected page](t004.md) | 30m | t001, t002 |
| t005 | [Simplify](t005.md) | 15m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 10m | t006 |

Total: **7 tasks, about 3h55m**.

## Definition of done

- On production, over 24 hours of live webhook traffic: no `BillingWebhookDrift` or `BillingWebhookRejected` alert, `bex_billing_operations_total{operation="webhook_version",result="error"}` and `{operation="webhook_handler",result="error"}` do not increase, and the skew counter does.
- A Checkout Session without bex's workspace metadata is acknowledged and counted, and a bex setup session that is not complete still fails (unit tests).
- A Go test fails when `stripe.APIVersion`'s release name differs from the endpoint version the runbook and `scripts/stripe-billing-setup.py` record.
- Runbook §5 documents rotating a live endpoint's API version.

## Source + Goal linkage

- **Source:** item 3 of `/pm-brainstorm for w9 from the email alerts` (2026-12-14), from the `BillingWebhookDrift` and `BillingWebhookRejected` critical alerts that fired and resolved over and over. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170`, production logs, Prometheus and the alert history, and filed by the user's `/pm them to w9`. The verification found the second alert's separate cause (t002).
- **Re-verified 2026-12-20** by an independent read-only check against `origin/main@8a8d76c5cd`: nothing shipped or started elsewhere. `lego/backend/go.mod:30` still pins stripe-go v86.4.2 (`2026-08-26.dahlia`, the same release as the endpoint's `2026-06-24.dahlia`), and both open dependabot Go branches keep it, so t001's release-name comparison stops the pages with no rotation. `webhook.go:89-92`, `sessions.go:364-365` and both rules (`alerting_rules.yml:2642`, `:2714`) are unchanged. The runbook's lines moved: the endpoint version is at 134/139 (line 134 still says v86.1.1), the 400 text at 172, the alert list at 291 and §5's test-mode rotation at 339. Production was not readable (the Hetzner token answers 401 since the 2026-12-18 rebuild), so the counts below were not re-read and t004 waits for the post-rebuild token.
- **Version skew (Drift):**
  - Dependabot's `1e2cec03d0` (2026-10-29) moved `stripe-go` from v86.1.1 to v86.4.2. That moved `stripe.APIVersion` from `2026-06-24.dahlia` to `2026-08-26.dahlia`. The live endpoint still sends `2026-06-24.dahlia` (`docs/runbooks/stripe-billing-setup.md` lines 124, 129).
  - `lego/backend/internal/billing/webhook.go` dispatches with `IgnoreAPIVersionMismatch: true` but counts a `webhook_version` error for every event. `BillingWebhookDrift` (critical, `deploy/gitops/base/rules/alerting_rules.yml`) pages on any.
  - Loki, 2026-11-30 to 12-15: 144 version-mismatch lines on 121 events, 0 livemode mismatches, 0 signature failures.
  - Prometheus, 30 days: `webhook_version` errors about 329, `webhook_mode` 0, `webhook_signature` 0.
  - Drift fired 58 times in 15 days (124 in 30), every time from `webhook_version` alone.
- **Foreign Checkout Sessions (Rejected):**
  - Rejected fired 23 times in 15 days (48 in 30). Every one of the 27 handler errors in Loki is `checkout.session.completed` failing with "checkout session is not a completed setup session in the billing environment" (`billing/sessions.go:364-365`).
  - They come from 4 distinct live sessions, each retried 6–7 times over about 3 days. bex creates only setup-mode sessions, and the Stripe account is shared with other products (`scripts/stripe-webhook-drift.sh`).
  - The lifecycle, trust and `customer.updated` handlers already skip objects that are not bex's; the checkout handler does not.
  - Logs before 11-30 have expired, so the cause of the 11-17 to 11-25 Rejected episodes is unknown.
- **The skew is harmless in practice, but not for the reason the code gives:**
  - `webhook.go:84-87` says every handler re-reads its objects by id. `lifecycle.go`, `trust.go` and `portal_audit.go` read fields from the payload.
  - They read only long-standing fields. Stripe's changelog has no breaking stable entry for `2026-07-29` or `2026-08-26.dahlia`, and the SDK's own check compares only the release name.
- **Rotation:**
  - An endpoint's `api_version` cannot be changed in place; the update call accepts only url, enabled_events, disabled, description and metadata. A new endpoint must be created through the API with an explicit `api_version` (the Dashboard offers only the latest, now `2026-11-18.endive`).
  - `scripts/stripe-billing-setup.py` refuses two enabled endpoints on one URL, the drift script matches the exact URL, and the receiver holds one signing secret.
  - Runbook §5's rotation covers test mode only. After t001 a same-release rotation is optional, so this milestone documents it and does not run it.
  - [w2/070](../../w2/blocked/070.md) waits for the user's go-ahead to subscribe the live endpoint to `customer.updated`. A rotation that creates a new endpoint can carry that subscription in the same change once the user agrees.
- **A false claim to correct:** `webhook.go`'s comments and Rejected's description say Stripe never retries a 4xx. In live mode Stripe retries any non-2xx for up to 3 days.
- **Goal linkage:** billing operations that can be trusted ([w4/m81](../../w4/done/m81/README.md) graduated Stripe to live mode). A critical page that fires on every webhook teaches everyone to ignore the alerts that guard livemode and handler failures.
- **Expected outcome:** about 80 false critical pages every 15 days stop, a real livemode or handler fault still pages, and the next release-changing SDK bump is caught in CI rather than in production.
- **Why now:** the false pages are going out now (Drift 58 and Rejected 23 times in 15 days), and dependabot groups Stripe bumps with others.
- **Render parity is omitted:** Stripe's webhooks to bex are internal billing plumbing; nothing changes on REST, GraphQL, MCP or the dashboard.
