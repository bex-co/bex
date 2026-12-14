# w22 · m1090 — Stripe never holds a dashboard page's GraphQL batch, and every batch member is timed under its own name

**Worker:** worker22 **Goal:** a dashboard page's reads answer without waiting for Stripe. Billing readiness makes half the Stripe calls and goes out on its own request. bex-api's GraphQL metrics give each batched operation its own time, so slow operations are ranked by what they cost instead of what they were batched with. **Status:** blocked (t001, t002, t003, t005, t006 done; t004 step 1 done 2026-12-14)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Each member of a GraphQL batch is timed under its own operation, not the first member's — **DONE** | 45m | — |
| [t002](done/t002.md) | Billing readiness reads Stripe's account-wide tax registrations once and caches them, and fetches the customer and its subscription together — **DONE** | 1h15m | — |
| [t003](done/t003.md) | The dashboard sends billing readiness on its own request, so a page's other reads do not wait for Stripe — **DONE** | 30m | — |
| [t004](t004.md) | Production: honest per-operation ranking, billing readiness before and after, and the next slow operation filed | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~4h25m**.

## Definition of done

1. A test sends a three-member batch and finds three observations in `bex_api_graphql_operation_duration_seconds`, each under its own member's operation, with its own duration. A single operation is observed as before.
2. One `workspaceBillingReadiness` call makes at most one `TaxRegistrations.List` call, and none while the cached count is fresh. `Customers.Get` and `Subscriptions.List` run concurrently. A unit test with a fake Stripe client that counts and delays calls shows both. The readiness answer is unchanged for every case the existing billing tests cover.
3. The dashboard's `BillingReadiness` query goes out alone, never inside a batch. A dashboard test asserts the link sends it unbatched.
4. On production, for the QA user's Pro workspace, `workspaceBillingReadiness` answers in at most 0.2 s of server time. Before: about 0.42 s (2026-12-13, round trip subtracted).
5. On production, the recorded mean for `user` drops from 0.54 s to under 0.05 s; its resolver costs about 1 ms alone. The re-ranked per-operation table, with honest numbers, is in this README, and the slowest operation that remains has its own board item.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-12, item 2. It was reshaped after verification on production on 2026-12-13 and filed by `/pm` to w22.
- **Misattributed timings:** bex-api runs a batch's members one after another and records the whole batch under its first member's operation (`lego/backend/internal/api/server.go:2419-2421`, `:2488-2502`). The dashboard batches every read that carries no signal and is not marked `unbatched`, up to 32 to a request (`dashboard/src/common/apollo/factory.client.ts:35-53`). So the 7-day table credits `user` with a mean of 0.54 s and a p95 of 1.26 s, the largest total of any operation.
- **Measured on 2026-12-13:** the QA user's session sent each query alone against production, with the round trip (about 0.27 s) subtracted.
  - `user` costs about 0.001 s as `UserThemeSettings` and 0.02 s as `UserOtpEnabled`.
  - `workspaceBillingReadiness` costs about 0.42 s.
  - The three in one batch cost about 0.56 s.
- **Why the fix is not parallel batch execution:** a batch's time is its slowest member's, plus a little. Parallel execution would save only the fast members' few milliseconds, and it would add CPU bursts to a bex-api that [m1089](../m1089/README.md) is still un-throttling. So the fix takes Stripe off the shared path instead.
- **Stripe calls:** `StripeClient.Readiness` (`lego/backend/internal/billing/sessions.go:63-103`) calls Stripe in series.
  - `taxReadiness` runs twice, at the start and again with the subscription. Each run lists the account's active tax registrations (`:570-600`), a list that is the same for every workspace.
  - `findCustomer` searches Stripe when the workspace has no customer row (`stripe.go:351-373`).
  - Then `Customers.Get` and `Subscriptions.List`.
  - The shell's payment gate (`dashboard/src/features/onboarding/components/payment-setup-gate.tsx:48`) and the billing pages (`dashboard/src/features/usage/hooks/use-billing-onboarding.ts:124`) read it, and the payment dialog polls it every 2 s (`dashboard/src/features/usage/context/payment-required.tsx`).
- **Goal linkage:** pillar 1 ([ADR008](../../../../docs/ADR008-vision.md)). The dashboard's GraphQL is how people operate bex, and every page's chrome is in the batch Stripe holds.
- **Expected outcome:** a page's chrome and content no longer wait 0.4 to 1 s for Stripe, and billing pages answer in about half the time. bex's GraphQL metrics rank operations by their own cost, so the next optimization is chosen from data.
- **Why now:** the per-operation table is wrong today, and the obvious next targets (`user`, `workspaces`, `firstServiceCreationCompleted`) are artifacts of it. The board's next performance work should not be chosen from misattributed numbers. Sequence: after [m1089](../m1089/README.md)'s limit lands, so t004's numbers are free of throttling.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. Readiness answers what it answers today, the metric is internal, and t003 changes only which HTTP request carries a query. One thing is visible: a tax registration added in Stripe reaches readiness's `registrationCount` up to the cache's lifetime later. That is an operator-side Stripe setting, and no tenant can change it.

## Parked (2026-12-13)

- **Shipped in `0022694050`:** each batch member observed under its own operation (t001); billing readiness counts the account's tax registrations once, from a 5-minute cache, and fetches the Customer beside its Subscription (t002); the dashboard sends `BillingReadiness` and `WorkspaceBillingInfo` in requests of their own (t003); `/simplify` (t005) and the tests (t006).
- **Measured for t002 step 4 (production, 2026-12-13):** 75 of 92 workspaces have no live mapping row, so each of their readiness reads still costs a `Customers.Search`. The miss stays uncached, for the reason in t002's record. t004's table gives `workspaceBillingReadiness`'s honest count, which says how often that is.
- **Not yet live:** the Grafana description changes when Argo applies `main`, but bex-api and the dashboard change only once production's pin carries `0022694050`. [m1089](../m1089/README.md)'s CPU limit has been live since 2026-12-13T22:37Z, so t004's numbers will not be throttled.
- **Gate:** pin must carry `0022694050`. Then:
  1. t004 step 1: as the QA user (`bash scripts/qa-login.sh`), time `BillingReadiness` alone 7 times for the Pro workspace against `https://api.bex.co/graphql`, subtract a `query { __typename }` round trip, and record the median (definition of done point 4, at most 0.2 s). Log the session out.
  2. Park again until 48 hours after that pin for step 2's re-ranked table (point 5) and step 3's board item for the slowest operation left. Then t007.

## Gate cleared, point 4 measured, parked again (2026-12-14)

- **Gate (verified evidence):** production pin `97f461a0ab26` (`a80bd981b3`, 2026-12-14T00:30Z) carries `0022694050` (`git merge-base --is-ancestor 0022694050 97f461a0ab26`). Production runs it: both `bex-system/bex-api` pods and `dashboard/dashboard` run the pinned digests, and the `bex-api` pods started at 00:35:53Z and 00:36:11Z.
- **t004 step 1, definition of done point 4 (holds):** `BillingReadiness` was sent alone 7 times for the QA user's Pro workspace, on 2026-12-14 between 01:25:40Z and 01:26:15Z. The QA session was logged out afterwards.
  - Server time is read from `bex_api_graphql_operation_duration_seconds{operation="workspaceBillingReadiness"}` on each `bex-api` pod, before and after each call. The count rose by exactly 1 per call, so no other caller was mixed in.
  - Median: **0.191 s** (range 0.177 to 0.208 s). Before: about 0.42 s.
  - An earlier run of 7 calls, each on a fresh connection, gave a median of 0.193 s (0.176 to 0.326 s).
  - Measured from the client, each call rode a connection that a `query { __typename }` had just warmed, and that round trip was subtracted. The median was 0.17 s. Round trips from this host ranged from 0.22 to 0.63 s, so client timing alone could not resolve the gate, and the histogram is the figure of record.
- **Not yet:** point 5 needs 48 hours of honest per-operation data after the pin. So does t004 step 3's item for the slowest operation left.
- **Gate now:** date gate 2026-12-16T00:40Z. Then:
  1. t004 step 2: re-rank `bex_api_graphql_operation_duration_seconds` over the 48 hours since 2026-12-14T00:36Z by total time, with count, mean, p95 and p99, and put the table in this README. Check that `user`'s mean is under 0.05 s.
  2. t004 step 3: file the slowest operation left as its own board item.
  3. t007.
