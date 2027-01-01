# Render's invoice list: PDF download, Pay Now, and who sees them

**Captured:** 2026-11-24 from Render's public docs and feedback board, for [w6/m625](../../.pm/w6/blocked/m625/README.md); 2026-12-31 from a signed-in Pro workspace's Billing page and Render's dashboard bundle, for [w4/886](../../.pm/w4/done/886.md). Where the two disagree, [the signed-in reading](#read-in-a-signed-in-workspace-2026-12-31) holds.

## What Render shows

| Claim | Source (read 2026-11-24) | Verified |
| --- | --- | --- |
| The Billing page is under **Workspace → Billing** and lets a member "View and update your plan", "Update your payment method" and "View invoices for past months". | [render.com/docs/render-dashboard](https://render.com/docs/render-dashboard) | yes |
| Each past invoice downloads as a PDF from the Billing page. Render's team closed the request "Download invoice as PDF" (filed 2019-11-07) on 2021-09-02 with "Users can now download their .pdf invoices at https://dashboard.render.com/billing." | [feedback.render.com/features/p/download-invoice-as-pdf](https://feedback.render.com/features/p/download-invoice-as-pdf) | yes |
| The list shows no invoice number. A user wrote on 2020-09-02 that "there is no indication of invoice/receipt number" on the Billing page. | same page | yes, as of 2020 |
| An unpaid invoice has **Pay Now** in its row's three-dot menu, and it opens Stripe for that invoice. | community answers read through search summaries on 2026-11-24 | **no**: it is **Pay Invoice**, and not in the menu alone ([read 2026-12-31](#read-in-a-signed-in-workspace-2026-12-31)) |
| An invoice is paid on Stripe's page. A member who tried to pay a past invoice there read Stripe's own refusal: "This invoice can no longer be paid on Stripe. Please contact Render (support@render.com) who will arrange an alternative method to pay this invoice, or issue you a new invoice." | `community.render.com/t/payment-failed-cannot-pay-previous-month-bill/15763`, through a search summary | **no** (summary only) |
| "View billing details" is granted to **Admin, Developer and Billing**; **Contributor** and **Viewer** are not. Contributor "Can't view sensitive fields (billing info, connection strings, environment variables, and so on)", and so does Viewer. | [render.com/docs/team-members](https://render.com/docs/team-members#role-permissions) | yes |
| "Edit payment method" is Admin and Billing only. | same page | yes |
| Render's public API has no invoice or billing endpoint: the 166 paths of `api-docs.render.com/openapi/render-public-api-1.json` name neither. | the OpenAPI document, fetched 2026-11-24 | yes |

**The forum could not be read.** `community.render.com` now answers `301` to `render.discourse.group`, which did not resolve on 2026-11-24 (`curl: (6) Could not resolve host`). So the Stripe refusal above rests only on a search summary. Render's docs list no role that may view invoices but not pay them, so bex gives both links to every role that can view billing details.

## Read in a signed-in workspace (2026-12-31)

The Billing page of a Pro workspace with a card, read as its Admin, and the chunks that draw it: `Billing-BcdbpJ3V.js` and `invoice-table-utils-oSr9WW39.js`. Nothing was saved or paid.

- **The card** is **Invoice History**, "View or download your past invoices.", or "No past invoices." when there are none. It reads 3 invoices, and **View more** reads more, up to 12 at a time. The columns are Date (the month, linking to `/usage/<id>/view`), Status, Total, Applied Credits and Billed Total, then the row's menu.
- **Statuses** are `PAID`, `UNPAID`, `CARRIED_OVER`, `PENDING` and `UNKNOWN`, shown as a badge ("paid", "carried over"). There is no uncollectible and no void.
- **Pay Invoice** is the label, not "Pay Now". The rule is one: the invoice has a hosted Stripe link and is not `PAID`. So it shows on an unpaid, a carried-over and an unknown invoice alike. It shows twice: a link beside the status badge, which opens a new tab, and the first item of the row's menu.
- **The row's menu**, in order: Pay Invoice, **View Usage** (`/usage/<id>/view`), **View Invoice** (only for an invoice from before August 2021) and **Download Invoice** (Stripe's PDF, when there is one). On the live page a paid row had View Usage and Download Invoice.
- **Last month's invoice shows before it is final.** On 2026-12-31 the list began with December 2026 as `pending`, with its total and with empty hosted and PDF links. Its menu had Pay Invoice, disabled, and View Usage. The badge's tooltip reads "We're currently generating invoices. Check back soon to view your final invoice and, if applicable, make any manual payments."
- **Unpaid Invoices**, a critical notice over the table while any invoice is `UNPAID`: "You have 2 unpaid invoices. Please pay invoices to avoid service disruption.", then each month with its Pay Invoice link. Read from the bundle, not seen live.
- **Roles.** The client puts no permission on the card, its links or the sidebar's Billing entry. Payment Method, Billing Information and Credit Balance are the cards it hides from a member without `updateBilling`. So the links reach whoever Render's server answers the invoice list to, which its docs give as "View billing details": Admin, Developer and Billing. A Developer's own page was not looked at.

## What bex does (w6/m625)

- Each invoice in the Billing page's history has a row menu. **Download PDF** opens Stripe's `invoice_pdf`. **Pay Now** opens Stripe's `hosted_invoice_url` in a new tab. It appears on an invoice that still owes: `open`, or `uncollectible`, which bex's own settlement still collects (`unpaidInvoiceStatuses`, `lego/backend/internal/billing/settle.go`) and Stripe's page still takes payment for.
- REST `GET /v1/usage` (`billing.invoices[]`), GraphQL `BillingInvoice` and MCP `get_usage` carry the same two links as `hostedInvoiceUrl` and `invoicePdfUrl`. A link Stripe does not supply is left out, and is `null` on GraphQL. This goes beyond Render, whose public API has no invoice read. bex has served the invoice list on all three surfaces since m48/m50, under ADR006's one core with three adapters.
- Both links ride the usage read's `can_view_billing` gate ([w9-routine/m620](../../.pm/w9-routine/done/m620/README.md)): Admin, Developer and Billing, as Render's "View billing details". Contributor and Viewer get no `billing` object and so no link. Render's client adds no gate of its own either.
- Statuses read in the dashboard's language instead of Stripe's raw words: in English, Unpaid (`open`), Paid, Void and Uncollectible.
- What the 2026-12-31 reading leaves to build: Render's words, menu, notice and empty state ([w4/888](../../.pm/w4/888.md)), and last month's invoice as `pending` ([w4/889](../../.pm/w4/889.md)). Pay Now on an `uncollectible` invoice is Render's own rule, a hosted link on an invoice that is not paid.
