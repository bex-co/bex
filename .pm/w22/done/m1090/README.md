# w22 · m1090 — Stripe never holds a dashboard page's GraphQL batch, and every batch member is timed under its own name

**Worker:** worker22 **Goal:** a dashboard page's reads answer without waiting for Stripe. Billing readiness makes half the Stripe calls and goes out on its own request. bex-api's GraphQL metrics give each batched operation its own time, so slow operations are ranked by what they cost instead of what they were batched with. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Each member of a GraphQL batch is timed under its own operation, not the first member's — **DONE** | 45m | — |
| [t002](done/t002.md) | Billing readiness reads Stripe's account-wide tax registrations once and caches them, and fetches the customer and its subscription together — **DONE** | 1h15m | — |
| [t003](done/t003.md) | The dashboard sends billing readiness on its own request, so a page's other reads do not wait for Stripe — **DONE** | 30m | — |
| [t004](done/t004.md) | Production: honest per-operation ranking, billing readiness before and after, and the next slow operation filed — **DONE** | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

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
- **Why the fix is not parallel batch execution:** a batch's time is its slowest member's, plus a little. Parallel execution would save only the fast members' few milliseconds, and it would add CPU bursts to a bex-api that [m1089](../../blocked/m1089/README.md) is still un-throttling. So the fix takes Stripe off the shared path instead.
- **Stripe calls:** `StripeClient.Readiness` (`lego/backend/internal/billing/sessions.go:63-103`) calls Stripe in series.
  - `taxReadiness` runs twice, at the start and again with the subscription. Each run lists the account's active tax registrations (`:570-600`), a list that is the same for every workspace.
  - `findCustomer` searches Stripe when the workspace has no customer row (`stripe.go:351-373`).
  - Then `Customers.Get` and `Subscriptions.List`.
  - The shell's payment gate (`dashboard/src/features/onboarding/components/payment-setup-gate.tsx:48`) and the billing pages (`dashboard/src/features/usage/hooks/use-billing-onboarding.ts:124`) read it, and the payment dialog polls it every 2 s (`dashboard/src/features/usage/context/payment-required.tsx`).
- **Goal linkage:** pillar 1 ([ADR008](../../../../docs/ADR008-vision.md)). The dashboard's GraphQL is how people operate bex, and every page's chrome is in the batch Stripe holds.
- **Expected outcome:** a page's chrome and content no longer wait 0.4 to 1 s for Stripe, and billing pages answer in about half the time. bex's GraphQL metrics rank operations by their own cost, so the next optimization is chosen from data.
- **Why now:** the per-operation table is wrong today, and the obvious next targets (`user`, `workspaces`, `firstServiceCreationCompleted`) are artifacts of it. The board's next performance work should not be chosen from misattributed numbers. Sequence: after [m1089](../../blocked/m1089/README.md)'s limit lands, so t004's numbers are free of throttling.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. Readiness answers what it answers today, the metric is internal, and t003 changes only which HTTP request carries a query. One thing is visible: a tax registration added in Stripe reaches readiness's `registrationCount` up to the cache's lifetime later. That is an operator-side Stripe setting, and no tenant can change it.

## Parked (2026-12-13)

- **Shipped in `0022694050`:** each batch member observed under its own operation (t001); billing readiness counts the account's tax registrations once, from a 5-minute cache, and fetches the Customer beside its Subscription (t002); the dashboard sends `BillingReadiness` and `WorkspaceBillingInfo` in requests of their own (t003); `/simplify` (t005) and the tests (t006).
- **Measured for t002 step 4 (production, 2026-12-13):** 75 of 92 workspaces have no live mapping row, so each of their readiness reads still costs a `Customers.Search`. The miss stays uncached, for the reason in t002's record. t004's table gives `workspaceBillingReadiness`'s honest count, which says how often that is.
- **Not yet live:** the Grafana description changes when Argo applies `main`, but bex-api and the dashboard change only once production's pin carries `0022694050`. [m1089](../../blocked/m1089/README.md)'s CPU limit has been live since 2026-12-13T22:37Z, so t004's numbers will not be throttled.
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

## Gate cleared, 48-hour ranking, closed (2026-12-16)

- **Gate (verified evidence):** the date gate 2026-12-16T00:40Z had passed when this was checked at 05:31Z. Production's pin is `14b240d06635` (`f1b49e891e`, 2026-12-16T00:13Z), which carries `0022694050`, and both `bex-system/bex-api` pods started at 00:19:24Z and 00:19:37Z. Every bex-api pod in the window below ran a pin carrying it.
- **Method:** Prometheus, `bex_api_graphql_operation_duration_seconds`, 2026-12-14T00:36Z to 2026-12-16T00:36Z. For each series (operation, outcome, pod), the highest count, sum and bucket values in the window, less their values at its start, summed by operation over every bex-api pod. No series reset in the window. Quantiles are interpolated within the histogram's buckets, as `histogram_quantile` does.

### Per-operation ranking (t004 step 2)

172 operations, 42,908 calls, 1,684.7 s of server time. The top 20 take 85% of it.

| # | Operation | Calls | Server time | Share | Mean | p95 | p99 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `workspaceBillingReadiness` | 1,687 | 321.9 s | 19.1% | 0.191 s | 0.433 s | 0.487 s |
| 2 | `logLabelValues` | 1,605 | 185.1 s | 11.0% | 0.115 s | 0.768 s | 1.820 s |
| 3 | `viewerCapabilities` | 2,461 | 171.2 s | 10.2% | 0.070 s | 0.203 s | 0.248 s |
| 4 | `server` | 2,232 | 151.7 s | 9.0% | 0.068 s | 0.235 s | 0.947 s |
| 5 | `serverActions` | 4,173 | 121.4 s | 7.2% | 0.029 s | 0.091 s | 0.190 s |
| 6 | `deploys` | 2,064 | 55.7 s | 3.3% | 0.027 s | 0.087 s | 0.193 s |
| 7 | `metrics` | 674 | 47.7 s | 2.8% | 0.071 s | 0.211 s | 0.477 s |
| 8 | `repos` | 40 | 42.4 s | 2.5% | 1.059 s | 2.500 s | 13.0 s |
| 9 | `logs` | 328 | 40.3 s | 2.4% | 0.123 s | 0.228 s | 2.080 s |
| 10 | `serviceInstances` | 1,872 | 39.7 s | 2.4% | 0.021 s | 0.069 s | 0.131 s |
| 11 | `usage` | 11 | 35.2 s | 2.1% | 3.199 s | 9.083 s | 9.817 s |
| 12 | `services` | 1,835 | 32.1 s | 1.9% | 0.018 s | 0.055 s | 0.097 s |
| 13 | `serviceEvents` | 682 | 30.3 s | 1.8% | 0.044 s | 0.142 s | 0.231 s |
| 14 | `agentSessions` | 1,577 | 28.7 s | 1.7% | 0.018 s | 0.040 s | 0.093 s |
| 15 | `projects` | 2,149 | 26.0 s | 1.5% | 0.012 s | 0.050 s | 0.211 s |
| 16 | `agentSession` | 759 | 25.6 s | 1.5% | 0.034 s | 0.078 s | 0.110 s |
| 17 | `workspaces` | 2,238 | 21.1 s | 1.3% | 0.009 s | 0.023 s | 0.043 s |
| 18 | `service` | 449 | 16.9 s | 1.0% | 0.038 s | 0.170 s | 0.234 s |
| 19 | `user` | 1,447 | 16.4 s | 1.0% | 0.011 s | 0.025 s | 0.061 s |
| 20 | `monthToDateBandwidth` | 31 | 16.1 s | 1.0% | 0.519 s | 3.625 s | 8.450 s |

- **Point 5, `user`:** mean 0.011 s (p95 0.025 s), down from the 0.54 s it was credited with while it carried its batch, and 19th instead of first. `workspaces` (0.009 s) and `firstServiceCreationCompleted` (0.004 s, 36th) were artifacts of the old timing too.
- **Billing readiness, per call:** a mean of 0.191 s over every workspace; its 1,507 `ok` answers average 0.211 s, 1,230 of them within 0.25 s. Point 4 (the QA user's Pro workspace, a median of 0.191 s on 2026-12-14) is unchanged.
- **Errors:** readiness has 180 answers other than `ok` (95 `internal`, 81 `unavailable`) and `viewerCapabilities` 152. Most fall between 2026-12-15T12:00Z and 13:59Z (131 and 85), when a bex-api pod was rescheduled (12:45Z) and Prometheus restarted (12:48Z). Not investigated here.

### What moved, and what moved it

The window is cut where the other changes production took in these 48 hours went live. A: 2026-12-14T00:36Z to 2026-12-15T03:19Z, 4,308 calls in 26.7 hours, a quiet stretch. B: to 10:08Z, after the roll to `8332ebf9be91` that carried [m1129](../m1129/README.md)'s namespace pass, 21,903 calls. C: to 2026-12-16T00:36Z, after the roll to `e65ee82b85b8` that carried [m1131](../../blocked/m1131/README.md), [m1176](../../blocked/m1176/README.md) and [m1130](../../blocked/m1130/README.md)'s queries (bex-db ran `jit=off` from about 10:07Z), 16,697 calls. [m1199](../m1199/README.md)'s CloudNativePG build went live during C.

| Operation | A: calls, mean, share | B: calls, mean, share | C: calls, mean, share |
| --- | --- | --- | --- |
| `workspaceBillingReadiness` | 138, 0.209 s, 7.1% | 847, 0.194 s, 23.7% | 702, 0.183 s, 22.0% |
| `logLabelValues` | 423, 0.260 s, 27.2% | 981, 0.069 s, 9.7% | 201, 0.039 s, 1.3% |
| `viewerCapabilities` | 331, 0.060 s, 4.9% | 1,356, 0.070 s, 13.6% | 774, 0.073 s, 9.7% |
| `server` | 210, 0.383 s, 19.9% | 1,032, 0.036 s, 5.4% | 990, 0.034 s, 5.8% |
| `serverActions` | 272, 0.030 s, 2.0% | 1,880, 0.029 s, 7.7% | 2,021, 0.029 s, 10.2% |
| `user` | 103, 0.008 s, 0.2% | 779, 0.008 s, 0.9% | 565, 0.017 s, 1.6% |

- **`logLabelValues` moved with m1131, not m1090:** first in A (27%, p95 1.54 s), 1.3% of C with a mean of 0.039 s, once the Logs tab stopped reading `host` on every poll. The 48-hour table confirms [m1131](../../blocked/m1131/README.md)'s premise, so it is linked and not filed again.
- **`server` fell at the roll that carried m1129:** a mean of 0.383 s (p50 0.110 s) in A, 0.036 s in B and 0.034 s in C. m1090 changed nothing `server` does. A carried little traffic, so this table cannot say how much of that fall is m1129's and how much is A's different mix. `metrics`, `logs` and `serviceInstances` also read lower from B on, for the same mixed reasons.
- **Nothing here moved with m1130, m1176 or m1199:** no other operation fell at the 10:08Z cut. m1176's effect is on its busiest services' reads, which a fleet-wide mean does not isolate, and m1199 changed CloudNativePG's reconcile, which no GraphQL operation runs.

### The slowest operation left (t004 step 3)

- **`workspaceBillingReadiness`** is first in the 48 hours and in B and C. Its cost per read is the 0.19 s this milestone brought it to, and it stays first because the dashboard polls it: every 2 s on the payment setup page and in the payment-required dialog, every 15 s on the billing pages, and every read is a Stripe round trip. [w36/m1148](../../../w36/m1148/README.md) t002 and t004 already cut part of that. The rest, the 2 s polls and the Stripe read behind every poll, is filed as [w22/101](../../blocked/101.md).
- **`logLabelValues`**, second: [m1131](../../blocked/m1131/README.md), confirmed above.
- **Next after those, not filed here:** `viewerCapabilities` (10.2%, p50 0.066 s). Every open tab polls it every 25 s, and `members.Service.Capabilities` (`lego/backend/internal/members/service.go`) makes up to 11 OpenFGA checks one after another. Only positive answers are cached, for 30 s on each replica, and its focus, workspace and reconnect refreshes skip that cache. m1148 t001 coalesces its focus refreshes, not its cost per call. Then `server` and `serverActions`. `repos` (8th, 40 calls) has the worst p99 of the top ten, 13 s.

### Closeout (t007)

1. **Holds:** `TestGraphQLBatchMembersAreTimedUnderTheirOwnOperations` (`lego/backend/internal/api/graphql_batch_metrics_test.go`), and on production each operation above is timed on its own.
2. **Holds:** `TestStripeReadinessFetchesCustomerAndSubscriptionTogether` and the tax-registration cache tests in `lego/backend/internal/billing/readiness_stripe_test.go`.
3. **Holds:** `dashboard/src/common/apollo/__tests__/factory-client-batching.test.ts` sends `BillingReadiness` alone.
4. **Holds:** a median of 0.191 s, measured 2026-12-14 (above).
5. **Holds:** `user`'s mean is 0.011 s, the table is above, and the slowest operation left has its own item ([w22/101](../../blocked/101.md)).
