# w33 · m895 — Match Render’s outbound bandwidth chart

**Worker:** worker33 **Goal:** Give users accurate hourly outbound bandwidth charts and compatible GraphQL values. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Verify bandwidth units on GraphQL and REST](done/t001.md) — **DONE** | 45m | — |
| t002 | [Align GraphQL bandwidth units and dashboard formatting](done/t002.md) — **DONE** | 75m | t001 |
| t003 | [Read and label hourly outbound bandwidth buckets](done/t003.md) — **DONE** | 60m | t002 |
| t004 | [Check Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify the changed work](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Verify regression coverage](done/t006.md) — **DONE** | 20m | t004 |
| t007 | [Close the milestone](done/t007.md) — **DONE** | 5m | t005, t006 |

## Definition of done

Service, Postgres and Key Value charts show one point per UTC hour with the resolution note. Traffic-type values sum to the fixture hourly total after conversion and GraphQL uses the verified unit.

## Source + Goal linkage

- **Source:** [w6/256](../../../w6/done/256.md), [w6/257](../../../w6/done/257.md)
- **Goal linkage:** Give users accurate hourly outbound bandwidth charts and compatible GraphQL values.
- **Expected outcome:** Service, Postgres and Key Value charts show one point per UTC hour with the resolution note. Traffic-type values sum to the fixture hourly total after conversion and GraphQL uses the verified unit.
- **Why now:** The traffic-type breakdown has shipped, and its acceptance review identified chart resolution and unit gaps in the Core metrics row of ADR018. Render parity applies to the affected customer-facing surfaces.

## Outcome

The [parity record](../../../../docs/ADR018/metrics.md#outbound-bandwidth-units-and-resolution) describes the contract and its reference evidence.
