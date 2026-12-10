# w33 · m919 — Adding and verifying a custom domain pass the billing gates

**Worker:** worker33 **Goal:** a workspace under billing enforcement can neither add a custom domain nor make one live, as for every other billable create, and an add that would be charged asks for a payment method first, the `402` Render's create-custom-domain documents. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Add and verify refuse under billing enforcement | 30m | — |
| [t002](t002.md) | The verification sweep holds promotion while a workspace is enforced | 30m | t001 |
| [t003](t003.md) | An add past the included custom domains asks for a payment method while the meter is live | 45m | t001 |
| [t004](t004.md) | The dashboard's Add Custom Domain dialog explains both refusals | 30m | t001, t003 |
| [t005](t005.md) | Replay the definition of done on a dev environment | 30m | t002, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Nine tasks, 240m (4h).

## Definition of done

- With a workspace's billing lifecycle `enforcing`, `enforced` or `recovering`, adding a custom domain and verifying one answer `409` `BILLING_ENFORCED` on REST, GraphQL, MCP and the dashboard, and write nothing. The background sweep promotes none of the workspace's pending claims, and promotes them on its first pass after enforcement lifts.
- With the custom-domain meter on (`BEX_STRIPE_CUSTOM_DOMAIN_METER=1`), an add that takes a workspace without a payment method past its plan's included custom domains answers `402` `PAYMENT_REQUIRED` (GraphQL `payment_info_required`), and the dashboard offers to add a payment method. With the meter off, or within the allowance, adds behave as today.
- Both replays are recorded in this README.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/356](source.md), from `/qa-find-bugs-mcp w31` 2026-11-30, transferred by `/pm-brainstorm one aspect render parity aspect for w33` (custom domains), item 3, 2026-12-09.
  - Reproduced on `e4f90afd1d` with the existing `enforcingBillingGate` test double: under enforcement, `AddDomain` and `VerifyDomain` both succeed and never consult the gate, while `Scale` answers "workspace billing enforcement is active".
  - Cause: `addOne` and `VerifyDomain` / `checkAndPromoteClaim` (`lego/backend/internal/apps/domains.go`) call no billing gate. The sweep in `domain_verification_worker.go` runs the same promote path.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and bex's billing rule. Render's [create-custom-domain](https://api-docs.render.com/reference/create-custom-domain) reference lists `402` "You must enter payment information to perform this request" (read 2026-12-09). Render's plans include 2, 15 or 25 custom domains, then $0.25 a domain-month ([custom-domains](https://render.com/docs/custom-domains)), which bex meters ([ADR030 §16](../../../docs/ADR030-pricing.md), [ADR018 custom domains](../../../docs/ADR018/custom-domains.md)). [ADR040](../../../docs/ADR040-billing-metronome.md) says "billable creates, upgrades, deploys, and tenant resume attempts are gated while enforcement/recovery is active".
- **These are the proposal's choices, not Render's documented rules or user decisions:**
  - asking for a payment method only past the allowance and only while the meter is live. The Stripe meter is held until w7/080 creates the live price, and without this condition a card would be asked for a charge that does not exist yet;
  - holding the sweep under enforcement. Render documents nothing about custom domains during unpaid billing.
- **Expected outcome:** a workspace with unpaid billing can no longer add metered domains or make them live, and a workspace without a card is asked for one before a domain it would be charged for.
- **Why now:** an extra custom domain is a metered item, and its charge starts as soon as w7/080 releases the meter. The gate should be in place before the first charge.
- **Render parity:** included, because the refusals reach REST, GraphQL, MCP and the dashboard.
