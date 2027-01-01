# w33 · m899 — Count removed-domain traffic in its original hour

**Worker:** worker33 **Goal:** Keep outbound bandwidth usage consistent with the traffic a service served. **Status:** done (2027-01-01)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Resolve router history for each metered hour](done/t001.md) — **DONE** | 60m | — |
| t002 | [Reconcile the removal hour in Metrics and Usage](done/t002.md) — **DONE** | 60m | t001 |
| t003 | [Check Render parity](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | t003 |
| t005 | [Verify test coverage](done/t005.md) — **DONE** | 20m | t003 |
| t006 | [Close the milestone](done/t006.md) — **DONE** | 5m | t004, t005 |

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

The draft used w33/m897. The workstream transfer in `81ebcd7d2b` assigned that number to a different item in w37, so this milestone uses w33/m899.

## 解阻记录 2026-12-30（复核证据，`/unblock w33`）

- **不再需要用户提供域名。** 重放只要一个能通过校验的自定义域名，流量走平台子域名。bex 接受“解析到边缘地址”的域名（`lego/backend/internal/apps/domains.go`，`pointsAt` 的 (b)）。公共解析服务 `sslip.io` 能给出这样的名字：`<任意前缀>.<边缘 IP，点换成连字符>.sslip.io`，当天已查到它解析到边缘地址。证书签不下来也不影响，因为不用它收流量。
- **不要用 `bexdns.com`：** 它现在是通配符证书的委派域，必须保持为空（w4/m326）。
- **尚未在生产上试过。** 如果校验不接受 `sslip.io`，再停下并请用户给一个测试域名。
- **worker 下一步：** 见 t006 的步骤。

## Closeout evidence (2027-01-01)

Replayed on production pin `6a7307d2dd9f`, which carries `532ec11fa1`, as the QA user in `bex-canary`. The fixture was `qa-20270101-m899-ws` (`srv-dcrj6fj7ookc73f01720`, disposable): a Free web service on `python:3.12-alpine` whose own small server answers HTTP and WebSocket. The meter's passes ran at 06:02Z and 07:02Z. All figures are bytes.

- **An `sslip.io` name passes verification.** `qa-20270101-m899-60f8e8.49-12-20-236.sslip.io` read verified 5 seconds after it was added, and got a certificate.
- **The platform subdomain, removed in the hour it served (05:00Z).**
  - Sent through `qa-20270101-m899-ws.onbex.co` from 05:02Z to 05:04Z: 1,200,003 of HTTP and 1,000,404 of WebSocket. Scanners took 1,166 from the custom domain.
  - The subdomain was turned off at 05:06Z. At 06:00:30Z, before the pass, its route was gone from the Ingress, the address answered 404 and Usage had no figure for the service.
  - After the pass Usage read **2,201,573**, which is 1,200,003 + 1,000,404 + 1,166 exactly. Without the history, the 1,200,003 would be missing.
  - Metrics (REST `/v1/metrics/bandwidth`) read 2,152,239 for the hour, 2.2% less.
- **The custom domain, removed in the hour it served (06:00Z).**
  - Sent through it from 06:00Z to 06:07Z: 2,995,120 of HTTP and 1,502,400 of WebSocket. It was deleted at 06:07:40Z, after the subdomain was turned on again, which bex requires before the last domain goes.
  - The 07:02Z pass added **4,502,244**: 2,995,156 on the removed domain's route (36 of them scanners') and 1,507,088 of WebSocket, where `increase()` extrapolates 0.3%.
  - Metrics read 4,547,236 for the hour, 1.0% more.
- **Once, and unchanged by a later pass.** After the 07:02Z pass Usage read 6,703,817 in all. Less the second hour's 4,502,244, that leaves the first hour's 2,201,573 as it was, and its Metrics point was the same too. The hours were told apart by subtraction, not by reading the stored rows.
- **Metrics and Usage agree.** `monthToDateBandwidth`, the Metrics page's "Usage this month", read 6.3932578 MiB, which is Usage's 6,703,817. The hourly chart points differ by the 1 to 2% above because they add up `increase()` over short steps, which misses what a new counter held at its first scrape and extrapolates bursts.
- **Retry.** No failure was provoked on production. `TestEgressHistoryReadFailurePreservesCursorIncludingInitialization` and `TestRemovedRouterTrafficMatchesMetricsAndMetersOnce` cover a failed history read and a second run of the same hour, and passed again that day.
- **Found:** for about 25 seconds after the subdomain was turned off, its address still answered through the platform's fallback route, and those bytes (18 here) are on no service's usage. Filed as [w33/048](../../048.md).
- **Cost and cleanup.** $0: a Free service, 1 of the workspace's 25 included custom domains, and under 7 MB of its 1,000 GB. The domain lived from 05:02Z to 06:07Z and the service from 05:01Z to 07:03Z. Both answer 404, nothing of them is left in the cluster, and the QA session is logged out.
