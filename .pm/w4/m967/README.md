# w4 · m967 — The Custom Domains section shows the plan's included domains, what each extra costs, and whether one more can be added, as Render's does

**Worker:** worker4 **Goal:** bex implements Render's `customDomainCountsByService` and `owner.customDomainCreateEligibility` and the dashboard shows Render's usage banner, per-service popover, "Additional Charges" line and eligibility message, so a workspace sees an extra domain's price and any refusal before it adds one **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | GraphQL `customDomainCountsByService(ownerId, limit)` | 45m | — |
| [t002](t002.md) | GraphQL `owner(ownerId).customDomainCreateEligibility {allowed reason message}` | 45m | t001, w33/m919/t003 |
| [t003](t003.md) | Dashboard: Render's usage banner, per-service popover and Additional Charges line | 1h15m | t001 |
| [t004](t004.md) | Dashboard: the eligibility message replaces the Add button when an add is not allowed | 30m | t002, w33/m919/t004 |
| [t005](t005.md) | Correct the ledger: the ADR018 custom-domains row and the two `dashboard-operations.md` dispositions | 20m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

9 tasks, 295m (4h55m).

## Definition of done

- GraphQL `customDomainCountsByService(ownerId, limit)` returns `{count, service {id name userFacingTypeSlug}}` per service with custom domains, counted by the same rule as `CountedCustomDomains`, and `owner(ownerId).customDomainCreateEligibility` returns `{allowed reason message}`: `PAYMENT_METHOD_REQUIRED` exactly when w33/m919 t003's add would answer `402`, `BILLING_BLOCKED` exactly when its t001 enforcement gate would refuse, otherwise `allowed: true`.
- On a dev environment with the custom-domain meter on, a Hobby workspace with two counted domains sees "You have used 2 / 2 custom domains included in your plan …" with the per-domain price, the Add dialog shows "Additional Charges … $0.175 per month", and without a payment method the Add button is replaced by the eligibility message. With the meter off, the banner shows the count only and no price.
- The ADR018 custom-domains row no longer says "No domain is refused for the count, as Render refuses none", and `docs/render-artifacts/dashboard-operations.md` marks the two operations matched only once they exist.
- Each point has a test, in all eight locales for the dashboard copy.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 3 (custom domains, as Render's [custom-domains](https://render.com/docs/custom-domains) and [blueprint-spec](https://render.com/docs/blueprint-spec) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09) show; three read-only research agents, each claim re-checked by hand at `origin/main` `2420f36a7e` and the citations below re-checked at `717563c18a` before filing; deduplicated with `scripts/pm-search.py`, including w33's custom-domain items filed 2026-12-09), filed by `/pm them to w4`.
  - Render's bundle: `query customDomainCountsByService($ownerId: String!, $limit: Int) { customDomainCountsByService(ownerId: $ownerId, limit: $limit) { count service { id name userFacingTypeSlug } } }`, `query customDomainCreateEligibility($ownerId: String!) { owner(ownerId: $ownerId) { id customDomainCreateEligibility { allowed reason message } } }`, the `PAYMENT_METHOD_REQUIRED` reason, "needs a payment method to add more custom domains" and "Additional Charges". Render's OpenAPI declares `402` on `create-custom-domain`.
  - bex: `git grep` finds neither operation in `lego/` or `dashboard/src`, yet `docs/render-artifacts/dashboard-operations.md:327-328` marks both "matched"; the ADR018 custom-domains row still says no domain is refused for the count.
  - **Reshaped before filing:** the brainstorm's first task (the `402` itself) and the dialog's refusal copy are already w33/m919 t003 and t004, filed 2026-12-09 after the brainstorm's base revision; this milestone builds on them and does not repeat them.
  - **Proposal's choice, not Render's documented rule or a user decision:** the price lines show only while the custom-domain meter is on (`BEX_STRIPE_CUSTOM_DOMAIN_METER=1`), matching w33/m919's choice to ask for a card only then; with the meter held (w7/080), no charge exists to show. The price is bex's $0.175 a domain-month (Render's $0.25 × 0.70, [ADR030 §16](../../../docs/ADR030-pricing.md)).
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and billing transparency ([ADR030 §16](../../../docs/ADR030-pricing.md); ledger row [ADR018 § custom domains](../../../docs/ADR018/custom-domains.md)).
- **Expected outcome:** a customer sees what an extra custom domain costs where they add it, and the dashboard says why an add is refused before they try; the ledger no longer reports these two operations as covered.
- **Why now:** extra custom domains are charged as soon as w7/080 releases the meter, and w33/m919 adds the refusal now; the price and eligibility should be visible before the first charge, and the false "matched" rows hide the gap from the drift check.
- **Render parity task:** included, because this milestone changes customer-facing GraphQL and dashboard behavior.
