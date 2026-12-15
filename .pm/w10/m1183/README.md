# w10 · m1183 — A failed scale-up names its cause: autoscaler and Hetzner provider logs reach Loki, autoscaler metrics are scraped, and a stock-out alerts

**Worker:** worker10 **Goal:** when the cluster-autoscaler cannot add a tenant node, an alert names the pool, the server type and Hetzner's reason within minutes, and the logs are still there days later; the evidence goes to the user's open spend decision (w6/143). **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `bex-capi` logs (cluster-autoscaler, CAPH) reach Loki, with the autoscaler's verbosity lowered so they cover days | 1h | — |
| [t002](t002.md) | Autoscaler metrics are scraped, and a failed scale-up or a Hetzner refusal raises a warning naming pool, type and reason | 1h | t001 |
| [t003](t003.md) | The stock-out evidence and the options go on w6/143's spend decision | 30m | — |
| [t004](t004.md) | Production: the autoscaler's lines are in Loki after a day, and the new rules load | 30m | t001, t002 |
| [t005](t005.md) | Simplify | 20m | t004 |
| [t006](t006.md) | Test coverage | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, ~4h10m**.

## Definition of done

1. Autoscaler and CAPH log lines from a day earlier are queryable in Loki on production, and `cluster_autoscaler_*` metrics are scraped.
2. A failed scale-up or a Hetzner refusal raises a warning naming the pool, the server type and the reason (rule tests on recorded data).
3. w6/143 records this week's stock-out evidence and both capacity options with their limits.

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14), item 5; the verifier disproved "the autoscaler never scaled" (it scaled and Hetzner refused cx33 for lack of stock), so the fix itself is the user's spend decision (w6/143) and this milestone makes the failure visible.
- **Verified on production:** the Dec 15 refusals, the six stuck Pro pods Dec 11–13 (`kube_pod_status_unschedulable`), the 5-minute autoscaler log window and no autoscaler metrics.
- **Goal linkage:** [ADR053 node instance types](../../../docs/ADR053-node-instance-types.md) (stock-outs and fallback types); [ADR010](../../../docs/ADR010-observability.md) (a failure must name its cause).
- **Expected outcome:** the next "Deploy failed" for lack of room comes with an alert that says why, and the spend decision rests on recorded evidence.
- **Why now:** a Pro deploy is failing again tonight on the same full pool; the cause had to be reconstructed by hand from an hour of events.
- **Render parity task:** omitted. Platform observability only; no customer surface.
