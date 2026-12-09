# w36 · m892 — Make exported Blueprints round-trip for cron and Postgres

**Worker:** worker36 **Goal:** Export valid manifests that preserve deployed configuration **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Emit cron plan IDs accepted by the pinned Blueprint schema — **DONE** | 45m | — |
| [t002](done/t002.md) | Preserve Postgres pooling and storage autoscaling in Blueprint exports — **DONE** | 75m | — |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

A mixed export validates and plans successfully with the same cron tier, Postgres pool, and autoscaling setting.

## Source + Goal linkage

- **Source:** w36 Render parity brainstorm, [w34-routine/286](../../../w34-routine/done/286.md), [w34-routine/301](../../../w34-routine/done/301.md), [ADR018](../../../../docs/ADR018/deployment-sources-iac.md), and [Render documentation](https://render.com/docs/blueprint-spec).
- **Goal linkage:** ADR008 Render parity and reproducible deployments.
- **Expected outcome:** Export valid manifests that preserve deployed configuration.
- **Why now:** This closes export failures for configurations existing cron and Postgres workflows can already create.
- **Render parity:** Included for the customer-facing surfaces.

## Verification

The pinned schema requires `4c-16g` and `8c-32g` for these cron tiers. The supported Postgres settings export as `connectionPool: pgbouncer` and `storageAutoscalingEnabled: true`. The mixed fixture plans both resources as no-ops and an actual Blueprint apply keeps its cron tier, Postgres settings, and pool connection binding. Creating a new service from this file prompts for the environment value. This follows [Render’s generated Blueprint behavior](https://render.com/docs/infrastructure-as-code#generating-a-blueprint-from-existing-services).

The test fails on the baseline for both high-tier cron plans and for the missing database fields with a Starter cron. The fixed implementation passes, along with existing REST, GraphQL, and MCP export agreement tests and the dashboard’s 16 Generate Blueprint tests.
