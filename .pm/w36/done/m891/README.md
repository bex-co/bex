# w36 · m891 — Preserve a serving hostname when disabling the platform subdomain

**Worker:** worker36 **Goal:** Keep public services reachable through domain changes **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Apply verified-domain eligibility in create and Blueprint workflows — **DONE** | 60m | — |
| [t002](done/t002.md) | Keep services reachable when removing the last verified custom domain — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

Create, Blueprint preview and apply, and removal preserve a serving hostname. A verified custom hostname permits disabling the platform hostname.

## Source + Goal linkage

- **Source:** w36 Render parity brainstorm, [w34-routine/132](../../../w34-routine/done/132.md), [w34-routine/138](../../../w34-routine/done/138.md), [ADR018](../../../../docs/ADR018/custom-domains.md), and [Render documentation](https://render.com/docs/custom-domains).
- **Goal linkage:** ADR008 hosting availability and Render parity.
- **Expected outcome:** Keep public services reachable through domain changes.
- **Why now:** The existing write paths can leave an otherwise healthy service unreachable.
- **Render parity:** Included for the customer-facing surfaces.

## Verification

The managed create and Blueprint workflows check the verified domain set before mutation. The domain deletion handler keeps the service reachable and returns a 400 when removing its last verified serving domain with the platform hostname disabled. This preserves the customer's disabled setting and uses the existing dashboard refusal toast. Render's exact last-domain deletion response was unavailable in public documentation.

The three domain reachability regressions fail against the prior code and pass with the fix. The dashboard custom-domain suite passed all 50 tests.
