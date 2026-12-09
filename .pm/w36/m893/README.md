# w36 · m893 — Make HTTP request log validation and eligibility consistent

**Worker:** worker36 **Goal:** Use consistent query validation and request-log eligibility for list and follow **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Normalize validation and resource scoping before request-log plan checks | 60m | — |
| [t002](t002.md) | Apply consistent request-log eligibility at each entry point | 30m | t001 |
| [t003](t003.md) | Render parity | 20m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003 |
| [t006](t006.md) | Closeout | 10m | t005 |

## Definition of done

Malformed static-site requests produce validation errors. Well-formed queries agree on request-log eligibility and gating across list, follow, and label discovery.

## Source + Goal linkage

- **Source:** w36 Render parity brainstorm, [w34-routine/343](../../w34-routine/done/343.md), [ADR018](../../../docs/ADR018/logs.md), and [Render documentation](https://render.com/docs/logging).
- **Goal linkage:** ADR008 Render parity and observability.
- **Expected outcome:** Use consistent query validation and request-log eligibility for list and follow.
- **Why now:** Static sites and build sources can currently show an irrelevant plan upsell, and malformed queries can silently return an empty success.
- **Render parity:** Included for the customer-facing surfaces.
