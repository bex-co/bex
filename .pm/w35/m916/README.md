# w35 · m916 — Require ownerId on public REST log queries and live tails

**Worker:** worker35 **Goal:** All three REST operations reject missing ownerId with a documented 400. Explicit queries and subscriptions succeed through the CLI and dashboard. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Send ownerId from first-party REST log callers | 40m | — |
| [t002](t002.md) | Restore required ownerId on log REST operations | 45m | w35/m916/t001 |
| [t003](t003.md) | Document required log workspace selection | 15m | w35/m916/t002 |
| [t004](t004.md) | Render parity | 15m | w35/m916/t003 |
| [t005](t005.md) | Simplify | 15m | w35/m916/t004 |
| [t006](t006.md) | Test coverage | 30m | w35/m916/t004 |
| [t007](t007.md) | Closeout | 15m | w35/m916/t005, w35/m916/t006 |

## Definition of done

All three REST operations reject missing ownerId with a documented 400. Explicit queries and subscriptions succeed through the CLI and dashboard.

## Source + Goal linkage

Render marks ownerId required for [log reads](https://api-docs.render.com/reference/list-logs), [label values](https://api-docs.render.com/reference/list-logs-values), and [subscriptions](https://api-docs.render.com/reference/subscribe-logs). bex relaxes it and defaults to a workspace. Explicit workspace selection matters for multi-workspace clients. See [ADR018 Application logs](../../../docs/ADR018/logs.md). w4/m883 already shipped label filtering, so the prior sequencing dependency on the local draft m865 is unnecessary.

Render parity applies to the customer-facing changes.
