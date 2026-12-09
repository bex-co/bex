# w36 · m891 — Preserve a serving hostname when disabling the platform subdomain

**Worker:** worker36 **Goal:** Keep public services reachable through domain changes **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Apply verified-domain eligibility in create and Blueprint workflows | 60m | — |
| [t002](t002.md) | Keep services reachable when removing the last verified custom domain | 60m | t001 |
| [t003](t003.md) | Render parity | 20m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003 |
| [t006](t006.md) | Closeout | 10m | t005 |

## Definition of done

Create, Blueprint preview and apply, and removal preserve a serving hostname. A verified custom hostname permits disabling the platform hostname.

## Source + Goal linkage

- **Source:** w36 Render parity brainstorm, [w34-routine/132](../../w34-routine/done/132.md), [w34-routine/138](../../w34-routine/done/138.md), [ADR018](../../../docs/ADR018/custom-domains.md), and [Render documentation](https://render.com/docs/custom-domains).
- **Goal linkage:** ADR008 hosting availability and Render parity.
- **Expected outcome:** Keep public services reachable through domain changes.
- **Why now:** The existing write paths can leave an otherwise healthy service unreachable.
- **Render parity:** Included for the customer-facing surfaces.
