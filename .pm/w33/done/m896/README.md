# w33 · m896 — Show Postgres replica apply lag beside replay lag

**Worker:** worker33 **Goal:** Help Postgres operators distinguish replay delay from delayed application of received changes. **Status:** done (verified 2026-12-14)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Verify the Postgres apply lag signal](done/t001.md) — **DONE** | 1h | — |
| t002 | [Project apply lag by replica](done/t002.md) — **DONE** | 90m | t001 |
| t003 | [Chart both kinds of replica lag](done/t003.md) — **DONE** | 90m | t002 |
| t004 | [Check Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify the changed work](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Verify regression coverage](done/t006.md) — **DONE** | 20m | t004 |
| t007 | [Close the milestone](done/t007.md) — **DONE** | 5m | t005, t006 |

## Definition of done

A primary with two read replicas shows four labeled series. Selecting a replica shows its own two series. Production acceptance requires verified replica identity under w6/m871.

## Source + Goal linkage

- **Source:** [w6/260](../../../w6/done/260.md), following [w6/m871](../../../w6/done/m871/README.md)
- **Goal linkage:** Help Postgres operators distinguish replay delay from delayed application of received changes.
- **Expected outcome:** A primary with two read replicas shows four labeled series. Selecting a replica shows its own two series. Production acceptance requires verified replica identity under w6/m871.
- **Why now:** Replica identity shipped in w6/m871 and its acceptance review found the missing series in the Extended metrics row of ADR018. Render parity applies to the affected customer-facing surfaces.

## Production gate

The w6/m871 owner must verify that a disposable production primary and its two read replicas have distinct, populated replay metrics. ADR009 records that CNPG can omit those receiver gauges when its exporter connects to the unset default database. Once that check holds and the production platform carries this change, verify that existing replica senders have reconnected with the configured names, and that the primary and selected-replica views show four and two lines respectively.

## Unblocked and closed 2026-12-14

The [w6/m871 production check on December 10](../../../w6/done/m871/README.md#production-check-2026-12-10-closed) met t007 on pin `58b9a011d998`. Both REST lag endpoints and GraphQL returned separate series for each of the two disposable replicas. The primary chart showed replay and apply lag for both readers. Selecting `reader-b` left only its replay and apply lines. The run disabled HA to fit the second reader and deleted the fixtures afterwards.

Pin `011ba2f04197` contains both the sender change `e6d6f368aa` and the receiver fix `5ffd9bf5c8`. A read-only count of production CNPG clusters with a replica source or replica mode enabled found zero remaining senders to check for reconnection. The operator replica spec and database name tests, the backend's `TestReplicationApplyLagScopesBothReplicaViewsAcrossSurfaces` and all 102 tests in `datastore-metrics-panel.test.tsx` passed locally. No gates remain.
