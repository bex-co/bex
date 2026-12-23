# w10 · m1209 — A workspace that runs nothing paid can remove its card

**Worker:** worker10 **Goal:** a workspace that has stopped paying for anything can take its card off bex, as on Render, and one that still runs paid resources is told why it cannot. **Status:** blocked (t001 to t004 and t006 to t008 shipped 2026-12-23; t005 waits for a Stripe test-mode key, and t009 for t005)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | What bex refuses, settles and locks, written into ADR046 § 7 — **DONE** | 15m | — |
| [t002](done/t002.md) | The removal: refuse, settle, detach, lock — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Remove card on REST, GraphQL and MCP — **DONE** | 15m | t002 |
| [t004](done/t004.md) | Remove card on the Billing page — **DONE** | 20m | t003 |
| [t005](t005.md) | Stripe test-mode run: the portal's refusal and one real removal | 15m | t002 |
| [t006](done/t006.md) | Render parity, and ship — **DONE** | 35m | t003, t004 |
| [t007](done/t007.md) | Simplify — **DONE** | 10m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 15m | t006 |
| [t009](t009.md) | Closeout | 5m | t005, t007, t008 |

Total: **9 tasks, ~2h40m** of a `/loopx` worker's time, the ship gate included.

## Resuming

**Gate:** a Stripe test-mode key for bex's Stripe account, from the user: `rk_test_…` as `BEX_TEST_STRIPE_KEY`, or a Stripe CLI login in test mode. Then a `/loopx w10` run does t005 and t009.

Remove card works without it: the whole flow was walked on a local cluster and database against a stub of Stripe's API (the refusal with its resources, a declined charge that kept both cards, the charge and detach on a retry, and the wait). t005 checks what the design takes from Stripe's documentation, so a result there can change [ADR046 § 7](../../../../docs/ADR046-payment-onboarding-and-paid-gating.md#7-card-lifecycle-drift-is-dunnings-job) and the code. The check that is stricter than Render's waits for the user in [w10/087](../087.md).

## Definition of done

1. A workspace that runs nothing paid removes its last card on the Billing page, REST, GraphQL and MCP, and `paymentMethodRemoved` then reads true.
2. One that runs paid resources is refused with Render's sentence on every surface, and its card stays.
3. Unbilled usage is charged before the card goes. A declined charge leaves the card in place and names the invoice.
4. Nothing paid can start while a removal is in progress, and usage that arrives after the settle is handled as ADR046 § 7 says.
5. The unsigned divergence about removing a card in ADR018's "Paid-intent payment-method gate" row is removed.
6. t005's test-mode run is recorded.

## Evidence (read 2026-12-23)

- **Render's rules and sentences:** [payment-method-removed.md](../../../../docs/render-artifacts/payment-method-removed.md), "Removing a card on Render". They come from its public bundle; nobody has seen the dialog on a live workspace.
- **bex has no removal of its own.** `CreatePortalSession` (`lego/backend/internal/billing/sessions.go`) is the only way to one, and Stripe's FAQ says the portal refuses the last card under an active Subscription ([w10/085](../../done/085.md)).
- **The settle exists.** `Settler.SettleWorkspace` (`billing/settle.go`) exports pending usage and charges the balance, and answers `BILLING_BALANCE_DUE` or the retryable `BILLING_SETTLING`. It was written for a delete, which cancels the Subscription afterwards; here the Subscription lives on.
- **The detach exists.** `detachPaymentMethod` (`billing/cards.go`) is idempotent and already runs for refused cards, so the runtime key has the permission.
- **The state exists.** `SetPaymentMethodPresent` (`store/billing.go`) stamps `payment_method_removed_at`, which refuses paid intent and sets `paymentMethodRemoved`.
- **No test-mode key** was found on this machine (last looked 2026-12-23: no `BEX_TEST_STRIPE_KEY`, and no test-mode login in the Stripe CLI). Only t005 needs one.

## Source + Goal linkage

- **Source:** promoted from [w10/086](../../done/086.md), filed by w10/085.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR046 § 7](../../../../docs/ADR046-payment-onboarding-and-paid-gating.md#7-card-lifecycle-drift-is-dunnings-job).
- **Expected outcome:** a customer who has stopped using paid resources can remove their card without deleting the workspace or writing to support.
- **Why now:** [w10/m1208](../m1208/README.md) decides what happens to a workspace left with no card. This settles how a customer gets there, so whoever resumes w10/m1208 can weigh both.
- **Render parity task:** included (t006), since REST, GraphQL, MCP and the dashboard all change.
