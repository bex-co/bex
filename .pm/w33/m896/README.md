# w33 · m896 — Show Postgres replica apply lag beside replay lag

**Worker:** worker33 **Goal:** Help Postgres operators distinguish replay delay from delayed application of received changes. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Verify the Postgres apply lag signal](t001.md) | 1h | — |
| t002 | [Project apply lag by replica](t002.md) | 90m | t001 |
| t003 | [Chart both kinds of replica lag](t003.md) | 90m | t002 |
| t004 | [Check Render parity](t004.md) | 30m | t003 |
| t005 | [Simplify the changed work](t005.md) | 15m | t004 |
| t006 | [Verify regression coverage](t006.md) | 20m | t004 |
| t007 | [Close the milestone](t007.md) | 5m | t005, t006 |

## Definition of done

A primary with two read replicas shows four labeled series. Selecting a replica shows its own two series. Production acceptance requires verified replica identity under w6/m871.

## Source + Goal linkage

- **Source:** [w6/260](../../w6/done/260.md), following [w6/m871](../../w6/blocked/m871/README.md)
- **Goal linkage:** Help Postgres operators distinguish replay delay from delayed application of received changes.
- **Expected outcome:** A primary with two read replicas shows four labeled series. Selecting a replica shows its own two series. Production acceptance requires verified replica identity under w6/m871.
- **Why now:** Replica identity shipped in w6/m871 and its acceptance review found the missing series in the Extended metrics row of ADR018. Render parity applies to the affected customer-facing surfaces.
