# w36 · m892 — Make exported Blueprints round-trip for cron and Postgres

**Worker:** worker36 **Goal:** Export valid manifests that preserve deployed configuration **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Emit cron plan IDs accepted by the pinned Blueprint schema | 45m | — |
| [t002](t002.md) | Preserve Postgres pooling and storage autoscaling in Blueprint exports | 75m | — |
| [t003](t003.md) | Render parity | 20m | t001, t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003 |
| [t006](t006.md) | Closeout | 10m | t005 |

## Definition of done

A mixed export validates and plans successfully with the same cron tier, Postgres pool, and autoscaling setting.

## Source + Goal linkage

- **Source:** w36 Render parity brainstorm, [w34-routine/286](../../w34-routine/done/286.md), [w34-routine/301](../../w34-routine/done/301.md), [ADR018](../../../docs/ADR018/deployment-sources-iac.md), and [Render documentation](https://render.com/docs/blueprint-spec).
- **Goal linkage:** ADR008 Render parity and reproducible deployments.
- **Expected outcome:** Export valid manifests that preserve deployed configuration.
- **Why now:** This closes export failures for configurations existing cron and Postgres workflows can already create.
- **Render parity:** Included for the customer-facing surfaces.
