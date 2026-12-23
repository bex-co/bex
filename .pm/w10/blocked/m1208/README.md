# w10 · m1208 — A workspace whose payment method is removed has its paid resources suspended, and a new card resumes them

**Worker:** worker10 **Goal:** paid resources do not keep running with no payment method to charge, as on Render, and no workspace is stopped by surprise. **Status:** blocked (t002 done; t003 to t005 are written and tested, and kept in the stash `loopx/w10/m1208`; t001 waits for production, and nothing that can suspend a workspace ships before its count is read)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Production exposure, read-only: which existing workspaces a removal would suspend | 20m | — |
| [t002](done/t002.md) | Settle what counts as removed, what is held and how long the wait is, and amend ADR046 § 7 — **DONE** | 40m | — |
| [t003](t003.md) | A removed-card hold of its own, beside dunning's | 90m | t002 |
| [t004](t004.md) | The wait, the notice and the resume | 60m | t003 |
| [t005](t005.md) | The reason on REST, GraphQL, MCP and the dashboard, and Resume refused | 60m | t003 |
| [t006](t006.md) | Render parity, and ship | 40m | t001, t004, t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 40m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~6h20m**.

## Resuming

1. First weigh again whether suspension is still needed. The rules were settled before w10/085 found that Stripe's portal refuses to remove the last card under an active Subscription, and [w10/m1209](../../m1209/README.md) (from w10/086) adds a removal of bex's own that refuses while paid resources run. Write the answer here before applying the stash.
2. Do t001. Its count goes here, with no ids.
3. Apply the stash `loopx/w10/m1208` (`git stash apply`, then drop it once shipped). Its migration is `0442_payment_method_holds`: renumber it if `main` has taken 0442.
4. Finish t006 to t009. `make lint` now refuses a function only tests call (w22/m1219), and it has not run on this code. Neither has the ship gate.
5. In ADR046 § 7, change "built, not shipped" to what shipped, and update ADR018's "Paid-intent payment-method gate" row.

## Definition of done

1. A workspace whose payment method was removed has its paid services, Postgres and Key Value suspended once the wait recorded in ADR046 § 7 ends. Free resources, static sites, and excluded and comped workspaces are not touched.
2. REST, GraphQL, MCP and the dashboard say why, with Render's sentence, and refuse a manual resume while the hold applies.
3. Binding a card resumes exactly what the removal suspended, and leaves dunning's holds and the owner's.
4. The number of existing workspaces it would hit was read on production before it shipped.
5. The divergence in ADR018's "Paid-intent payment-method gate" row is removed or narrowed to what is left, and [w1/306](../../../w1/blocked/306.md) can read the state.

## Evidence (read 2026-12-23)

- **Render refuses the removal while paid services run.** Its Billing page's Remove Card dialog (public bundle, `Billing-BiRh_gWV.js`) says "You must have a valid card while there is an active, paid service in your workspace. To remove your card, you must downgrade, suspend, or delete your paid services." The check covers a paid service that is not a static site and has no suspender, a paid Postgres with no suspender, and any paid Key Value.
- **The rest of the dialog.** Unbilled charges must be paid first. A workspace above Hobby must change to Hobby. No card can be added again until the 1st of the next month, and the customer confirms "I understand that removing my card means that I cannot create / restore my paid services and features until after" that date.
- **So the note's premise was too broad.** Removing a card in Render's dashboard does not stop a running paid service. The `Payment Method Removed` suspender and its sentence exist, with Resume disabled, but the bundle does not show when Render adds it. Two readings fit: it holds services already suspended, or it covers a card lost another way.
- **No wait is published.** Render's docs (`llms-full.txt`) say nothing about a removed card. Its [terms](https://render.com/terms) require "a current, valid payment method on file with Render at all times" for paid use, and name suspension only for an unpaid invoice or a failed payment, with no period.
- **bex differs at the source** (corrected 2026-12-23, [w10/085](../../done/085.md)). Its card is removed in Stripe's Billing Portal, whose FAQ says it refuses to remove the last card under an active Subscription, whatever runs. A paid service can still be running when a card goes another way: a detach through Stripe's API or Dashboard, or a Subscription that is not active. The refusal was read, not seen in test mode.
- **Production:** t001 holds the upper bound, 3 healthy workspaces running paid resources. The true count could not be read yet.

## Source + Goal linkage

- **Source:** promoted from [w10/084](../../done/084.md), filed by w10/080.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR046 § 7](../../../../docs/ADR046-payment-onboarding-and-paid-gating.md#7-card-lifecycle-drift-is-dunnings-job).
- **Expected outcome:** no paid resource runs on with nothing to charge, and its owner is told before it stops.
- **Why now:** w10/080 records the removal, and [w1/306](../../../w1/blocked/306.md) waits for the state.
- **Render parity task:** included (t006), since the reason and the refusal reach REST, GraphQL, MCP and the dashboard.
