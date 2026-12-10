# w33 · m899 — Count removed-domain traffic in its original hour

**Worker:** worker33 **Goal:** Keep outbound bandwidth usage consistent with the traffic a service served. **Status:** blocked (implementation done, production replay pending)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Resolve router history for each metered hour](done/t001.md) — **DONE** | 60m | — |
| t002 | [Reconcile the removal hour in Metrics and Usage](done/t002.md) — **DONE** | 60m | t001 |
| t003 | [Check Render parity](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | t003 |
| t005 | [Verify test coverage](done/t005.md) — **DONE** | 20m | t003 |
| t006 | [Close the milestone](t006.md) | 5m | t004, t005 |

## Definition of done

For a disposable service, the removal hour contains its eligible HTTP and WebSocket bytes exactly once, even when metered late or retried. Compare the same window in Metrics and Usage after production carries the history support.

## Source + Goal linkage

- **Source:** [w6/258](../../../w6/done/258.md) and the [ADR018 Core metrics row](../../../../docs/ADR018/metrics.md#metrics).
- **Goal linkage:** Keep outbound bandwidth usage consistent with the traffic a service served.
- **Expected outcome:** For a disposable service, the removal hour contains its eligible HTTP and WebSocket bytes exactly once, even when metered late or retried. Compare the same window in Metrics and Usage after production carries the history support.
- **Why now:** The chart already uses router history from w6/m869. The hourly meter still uses pass-time router names and can omit traffic before a domain removal. Render parity applies to the customer-facing result.

## Production gate

The production pin `58b9a011d998` already carries `532ec11fa1`; two API replicas were available on 2026-12-10. The replay needs a disposable web service with a verified QA-owned custom hostname. The API requires a verified custom domain before disabling the platform subdomain, and no QA-managed DNS hostname or DNS credential was available in this session. No production fixture was created.

Once a QA-owned hostname is available, serve HTTP and WebSocket traffic on the disposable service, disable its public subdomain before rollup, and compare the completed removal hour in Metrics and Usage. Record the retry evidence without writing additional billable usage.

The w33 draft used m897. The workstream transfer in `81ebcd7d2b` assigned that number to a different item in w37, so this milestone uses m899.
