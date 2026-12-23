# Render's removed payment method: the Remove Card dialog and the suspended service's banner

**Captured:** 2026-12-23 · **Scope:** [w10/m1208](../../.pm/w10/blocked/m1208/README.md) · **Sources:** Render's public dashboard bundle (`index-DNaoEKxd.js`, `Billing-BiRh_gWV.js`, fetched without sign-in), Render's docs and terms, and Stripe's docs, all read 2026-12-23. Nothing here was seen on a live Render workspace.

## Removing a card on Render

| Claim | Source |
| --- | --- |
| The dialog refuses while paid services run: "You must have a valid card while there is an active, paid service in your workspace. To remove your card, you must downgrade, suspend, or delete your paid services." | `Billing-*.js` |
| What counts: a service that is not a static site, is on a paid plan and has no suspender; a paid Postgres with no suspender; any Key Value on a paid plan, suspended or not; custom domains above the included number. | `Billing-*.js` |
| Unbilled charges must be paid first, and a workspace above Hobby must change to Hobby. | `Billing-*.js` |
| No card can be added again until the 1st of the next month; the customer confirms "I understand that removing my card means that I cannot create / restore my paid services and features until after" that date. | `Billing-*.js` |
| Paid use needs "a current, valid payment method on file with Render at all times". Suspension is named only for an unpaid invoice or a failed payment, with no period. | [render.com/terms](https://render.com/terms) |

## The banner of a service it suspended

`Payment Method Removed` is a suspender of its own. The service banner checks it after the unpaid invoice, the monthly quota, the free usage limit, high egress and a crash loop, and before the user's own suspension. It is the inline, informative banner:

- **Title:** the one an owner's suspension has, "Suspended by you" on Hobby and "Manually suspended" on other plans.
- **Message:** "Service suspended as a result of your credit card being removed."
- **Action:** none. A user's own suspension has Resume in the same place.

**Unverified:** when Render adds this suspender (the dialog leaves no paid service running), whether Postgres and Key Value get it, how long Render waits, whether it mails the owner, and whether a new card resumes anything by itself. No public source says.

## Removing a card in Stripe's Billing Portal, which bex uses

- The portal's **Payment methods** setting is one switch, "Let customers update their payment methods". Stripe's docs state no rule against removing the last card, nor against removing it under a live Subscription ([configure the portal](https://docs.stripe.com/customer-management/configure-portal)).
- A removal sends `payment_method.detached`, and `customer.updated` when it was the default ([integrate the portal](https://docs.stripe.com/customer-management/integrate-customer-portal)).
- **Not checked in test mode:** whether the portal really lets the last card go under a live Subscription. It needs a test-mode key for bex's Stripe account (`rk_test_…`, or a Stripe CLI login), and this checkout has neither.
