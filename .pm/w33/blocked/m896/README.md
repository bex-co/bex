# w33 · m896 — Show Postgres replica apply lag beside replay lag

**Worker:** worker33 **Goal:** Help Postgres operators distinguish replay delay from delayed application of received changes. **Status:** blocked (t001–t006 done, production closeout pending)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Verify the Postgres apply lag signal](done/t001.md) — **DONE** | 1h | — |
| t002 | [Project apply lag by replica](done/t002.md) — **DONE** | 90m | t001 |
| t003 | [Chart both kinds of replica lag](done/t003.md) — **DONE** | 90m | t002 |
| t004 | [Check Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify the changed work](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Verify regression coverage](done/t006.md) — **DONE** | 20m | t004 |
| t007 | [Close the milestone](t007.md) | 5m | t005, t006 |

## Definition of done

A primary with two read replicas shows four labeled series. Selecting a replica shows its own two series. Production acceptance requires verified replica identity under w6/m871.

## Source + Goal linkage

- **Source:** [w6/260](../../../w6/done/260.md), following [w6/m871](../../../w6/blocked/m871/README.md)
- **Goal linkage:** Help Postgres operators distinguish replay delay from delayed application of received changes.
- **Expected outcome:** A primary with two read replicas shows four labeled series. Selecting a replica shows its own two series. Production acceptance requires verified replica identity under w6/m871.
- **Why now:** Replica identity shipped in w6/m871 and its acceptance review found the missing series in the Extended metrics row of ADR018. Render parity applies to the affected customer-facing surfaces.

## Production gate

The w6/m871 owner must verify that a disposable production primary and its two read replicas have distinct, populated replay metrics. ADR009 records that CNPG can omit those receiver gauges when its exporter connects to the unset default database. Once that check holds and the production platform carries this change, verify that existing replica senders have reconnected with the configured names, and that the primary and selected-replica views show four and two lines respectively.
