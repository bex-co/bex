# w33 · m1050 — Workspace billing email and billing-info writes validate addresses before Stripe, reject malformed `taxId.type`, and roll back orphaned Stripe Tax IDs atomically across REST, GraphQL and MCP

**Worker:** worker33 **Goal:** make workspace billing email and billing-info / Tax ID writes reject invalid caller inputs cleanly as `400` before touching Stripe or Postgres, and roll back newly created Stripe Tax IDs when `Customers.Update` fails so invoices and billing-info reads are never corrupted. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | Reject dotless/Stripe-invalid billing emails upfront as 400 and classify Stripe email `invalid_request_error` as 400 instead of 503 — **DONE** | 35m | — |
| t002 | Roll back newly created Stripe Tax IDs in `SetCustomerBillingInfo` when `Customers.Update` fails — **DONE** | 35m | — |
| t003 | Route `taxId.type` through `billingInfoField` and return a value-free `BILLING_INFO_INVALID` error — **DONE** | 25m | — |
| t004 | Render parity — verify billing email and billing-info error shapes and rollback semantics across REST, GraphQL, MCP, and dashboard — **DONE** | 20m | t001, t002, t003 |
| t005 | Simplify — run `/simplify` over changed billing and workspaces code — **DONE** | 20m | t004 |
| t006 | Test coverage — verify unit and mock-Stripe regression tests fail pre-fix and pass all suites — **DONE** | 25m | t005 |
| t007 | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- Sending `a@localhost`, `user@internal`, or a >254-byte address to REST `PUT /v1/workspaces/{id}/billing/email`, GraphQL `setWorkspaceBillingEmail`, or MCP `update_billing_email` returns `400` (`"billing email is invalid"`) with zero Stripe calls and zero Postgres writes; a Stripe `invalid_request_error` on `email` maps to `400 core.ErrBadRequest`, while Stripe 5xx/network errors still map to `503`.
- In `billing.StripeClient.SetCustomerBillingInfo`, when `TaxIDs.New` succeeds and `Customers.Update` fails (`400` or `500`), `createdTaxID` is deleted via `TaxIDs.Del` (bounded `context.WithoutCancel`, 5 s timeout, ignoring `resourceMissing`), pre-existing/reused Tax IDs are untouched, and subsequent `CustomerBillingInfo` reads remain unchanged.
- In `billing.normalizeBillingInfo`, `taxId.type` passes through `billingInfoField("taxId.type", t.Type, maxTaxIDTypeLength)` (rejecting control chars and >64-char strings) and unknown values return a value-free `BILLING_INFO_INVALID` reason without echoing caller input across REST, GraphQL, and MCP.
- `cd lego/backend && go test ./internal/billing/... ./internal/workspaces/... ./internal/api -run 'TestBilling'` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (2026-12-12, item 3), verified against [docs/render-artifacts/billing-email.md](../../../../docs/render-artifacts/billing-email.md), [docs/render-artifacts/billing-info.md](../../../../docs/render-artifacts/billing-info.md), and `origin/main` `7fe1164001`; transfers [w34-routine/236](../../../w34-routine/done/236.md), [w34-routine/248](../../../w34-routine/done/248.md) (whose duplicate `w34-routine/done/332.md` was already archived), and [w34-routine/139](../../../w34-routine/done/139.md) from `w34-routine`.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [ADR040](../../../../docs/ADR040-billing-metronome.md) — completes [ADR018/billing-invoicing.md](../../../../docs/ADR018/billing-invoicing.md) (**Billing email** and **Billing info on invoices: company name, address, VAT or tax ID**).
- **Expected outcome:** Caller typos never masquerade as Stripe `503` outages or poison Postgres before Customer creation, failed billing-info updates never leave orphaned Tax IDs corrupting active billing info and invoices, and `taxId.type` validation matches every other billing-info field.
- **Why now:** All three defects are verified live on `origin/main` `7fe1164001` (`a@localhost` reproduces live as `503`), and unlike `w6/m625`–`m628` they require no external Stripe test-mode key to fix and test thoroughly offline.
- **Render parity closing task:** Included (`t004`) because this milestone fixes customer-facing billing email and billing-info APIs across REST, GraphQL, MCP, and dashboard error paths.
