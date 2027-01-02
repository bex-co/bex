# Render's billing email: who sets it, on which plan, and what reaches it

**Captured:** 2026-11-25 · **Scope:** [w6/m627](../../.pm/w6/blocked/m627/README.md) · **Sources:** Render's public docs and feedback board, read on 2026-11-25; the community forum through search summaries where noted; a signed-in Pro and a signed-in Hobby workspace and Render's dashboard bundle, read on 2026-12-31 for [w4/886](../../.pm/w4/done/886.md)

## What Render does

| Claim | Source (read 2026-11-25) | Verified |
| --- | --- | --- |
| A new workspace's form has a required **Billing Email**, prefilled from the signed-in account. Hobby "resets billing email to the account email and disables editing"; Pro and Scale "allow a different valid email". | [new-workspace.md](new-workspace.md) (Render's form, captured for w5/m90) | yes |
| A separate billing email exists. Render's team closed "Add billing email address" (filed 2021-08-26: "I need this so invoices are automatically sent to my acountant") as complete with "We have separate billing and team emails now!" | [feedback.render.com/features/p/add-billing-email-address](https://feedback.render.com/features/p/add-billing-email-address) | yes |
| Render does not offer it on the individual plan. Its team wrote on 2023-08-03: "we don't plan to make this feature available on the Individual plan", "which (by definition) assumes a single individual with a single email". | same page | yes |
| The request "Separate email for billing and failure notifications" (2022-02-04: "Our accountant needs to receive invoices, dev team needs failure notices") was merged into it. | same page | yes, the merge; what each address receives is not stated |
| "Billing email address is available on the Pro plan and above"; it is "not available for hobby plan customers - hobby plan is intended for individual usage where the customers == the billing contact". | `community.render.com/t/how-to-add-billing-mailadres/39286`, a staff reply, through a search summary | **no** (summary only) |
| Render sends payment-failure reminders by email before it suspends a workspace's services. In 2021 a team's reminders went to its team email, which was misspelled, so nobody saw them. | `community.render.com/t/everything-suspended-because-of-invoice-failed/1663`, through a search summary | **no** (summary only) |
| The Billing role "Has full access to the workspace's billing settings, including updating payment method", but edits no other workspace setting. Admin and Billing edit billing; Developer views billing details without editing them; Contributor and Viewer do neither. | [render.com/docs/team-members](https://render.com/docs/team-members) | yes |
| Render's audit log records no billing or email event. Its event list has no name mentioning billing, payment or email. | [render.com/docs/audit-logs](https://render.com/docs/audit-logs) | yes |
| Render emails a receipt, "Your Render receipt", which carries the receipt number the Billing page does not show. A user wrote so on 2020-09-02; to whom Render sends it is not stated. | [feedback.render.com/features/p/download-invoice-as-pdf](https://feedback.render.com/features/p/download-invoice-as-pdf) | yes, as of 2020 |

**The forum could not be read.** `community.render.com` answers `301` to `render.discourse.group`, which did not resolve on 2026-11-25 (`getaddrinfo ENOTFOUND`), as on 2026-11-24. The Pro-and-above rule rests on the new-workspace form and the feedback board. The forum adds only the staff wording.

**Read signed in, 2026-12-31** (`Billing-BcdbpJ3V.js`, `NewTeamForm-DJ9Q7QLY.js`, `BillingUpdatePlan-CdEglvmW.js` and `logout-D0xpof0x.js`; nothing was saved):

- **Where it is.** The Billing page's **Billing Information** card has a **Billing email** row: "Provide an email address for invoices and other billing notifications." So billing notices go there, not invoices alone.
- **No verification.** The client checks the address's format and saves it. It names no confirmation and no membership.
- **Hobby has no such row.** A Hobby workspace's Billing Information card holds only Additional Information. The new-workspace form disables the field on Hobby ("For hobby workspaces, billing email cannot be changed"), and one of the server's refusals the client knows reads "for Hobby workspaces, email must match creating user's email". So a Hobby workspace's billing email is the account's.
- **A move to Hobby.** The plan page sends the workspace's email, billing email and name again with the new plan, and its downgrade warnings name no email. The moment itself was not watched, since that takes a plan change.
- **Usage emails.** "Render notifies you via email when you're approaching a usage limit, and then again if you exceed that limit." ([render.com/docs/free](https://render.com/docs/free#monthly-usage-limits), under Tracking usage, which names the Billing page's Monthly Included Usage.) That is two emails per limit, as bex sends; the docs give no percentage and no addressee. No setting names them: the workspace's Notifications page has only the destination (email or Slack), the default for services and previews, and its Settings page has only the pipeline minutes' spend limit.

**Unverified:** whether receipts go to the billing email too, and which Render email goes to the workspace's own address instead ("Email address for workspace updates, such as system notifications.").

## Stripe's own customer emails

Stripe emails a Customer's `email` its receipts and finalized invoices only when the account's **Settings → Customer emails** say so. bex's Stripe account is shared with other products, and that setting is read in the Stripe Dashboard: the API exposes no read of it. This capture did not read it and changes nothing there.

## What bex does (w6/m627)

- A Pro, Scale or Enterprise workspace's Admin or Billing member sets its billing email on the Billing page, over GraphQL (`setWorkspaceBillingEmail`), REST (`PUT /v1/workspaces/{workspaceId}/billing/email`) and MCP (`update_billing_email`). bex changes the Stripe Customer's email first, then its own record, so a Stripe failure changes nothing.
- Admin, Developer and Billing read it (`workspaceBillingEmail`, `GET /v1/workspaces/{workspaceId}/billing/email`, `get_billing_email`), as Render's "View billing details". On Hobby the read is the owner's account email and `configurable` is false.
- On Hobby the write is refused with `PLAN_FEATURE_REQUIRED` (`feature: billingEmail`, `requiredPlan: pro`). A move to Hobby clears the stored address and sets the Stripe Customer's email back to the owner's account email.
- When the owner changes their account email, the Stripe Customer of each workspace whose billing email is that account email (Hobby, or a higher plan with no address of its own) moves to the new one ([w7/105](../../.pm/w7/done/105.md)). Kratos calls bex-api after it saves the change, in the background, and never waits on the answer (`/internal/kratos/settings-changed`, `response.ignore`). A workspace with an address of its own keeps it.
- When the account whose email a Pro or higher workspace set as its billing email is deleted, the workspace reads as having none of its own: every surface answers the owner's account email, and the notices go there ([w3-routine/384](../../.pm/w3-routine/done/384.md)). The Stripe Customer keeps the deleted account's address until the billing email is set again ([w3-routine/386](../../.pm/w3-routine/386.md)).
- A Stripe Customer bex creates later takes the billing email too ([w6/179](../../.pm/w6/done/179.md)): a workspace's first Checkout sends it as `customer_email`, the Customer usage creates carries it, and completion sets it on a Checkout-created Customer whose email differs, such as one a member typed because bex could not read the owner's account email when Checkout opened. Where bex cannot name one, Checkout asks for it, as before.
- bex's own billing notices also go to a Pro or higher workspace's billing email, once, when no Admin who gets them already has that address: grace, suspension and recovery, and the Free instance hours, build minutes, included bandwidth and Free database expiry notices. The workspace's own email, a separate setting, gets them too ([workspace-lifecycle.md](workspace-lifecycle.md#workspace-email), w39/m6).
- On Hobby the Billing page shows the address read-only, where Render shows no such row: [w4/891](../../.pm/w4/891.md).
- bex's Stripe portal no longer offers an email change (`scripts/stripe-billing-setup.py`, whose `--check-portal` is the drift check). The live configuration was updated on 2026-11-25; the test-mode one waits for a test-mode key.
- Render's audit log has no event for the change. bex's lists it under its own verb, `workspaces.SetBillingEmail`, as it lists every write outside Render's event enum: in GraphQL, the dashboard's Audit Log and CSV export, and in REST with `includeBexEvents=true` (w22/m903).
