# w10 · m1183 — A failed scale-up names its cause: autoscaler and Hetzner provider logs reach Loki, autoscaler metrics are scraped, and a stock-out alerts

**Worker:** worker10 **Goal:** when the cluster-autoscaler cannot add a tenant node, an alert names the pool, the server type and Hetzner's reason within minutes, and the logs are still there days later; the evidence goes to the user's open spend decision (w6/143). **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `bex-capi` logs (cluster-autoscaler, CAPH) reach Loki, with the autoscaler's verbosity lowered so they cover days — **DONE** | 1h | — |
| [t002](done/t002.md) | Autoscaler metrics are scraped, and a failed scale-up or a Hetzner refusal raises a warning naming pool, type and reason — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The stock-out evidence and the options go on w6/143's spend decision — **DONE** | 30m | — |
| [t004](done/t004.md) | Production: the autoscaler's lines are in Loki after a day, and the new rules load — **DONE** | 30m | t001, t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, ~4h10m**.

## Definition of done

1. Autoscaler and CAPH log lines from a day earlier are queryable in Loki on production, and `cluster_autoscaler_*` metrics are scraped.
2. A failed scale-up or a Hetzner refusal raises a warning naming the pool, the server type and the reason (rule tests on recorded data).
3. w6/143 records this week's stock-out evidence and both capacity options with their limits.

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14), item 5; the verifier disproved "the autoscaler never scaled" (it scaled and Hetzner refused cx33 for lack of stock), so the fix itself is the user's spend decision (w6/143) and this milestone makes the failure visible.
- **Verified on production:** the Dec 15 refusals, the six stuck Pro pods Dec 11–13 (`kube_pod_status_unschedulable`), the 5-minute autoscaler log window and no autoscaler metrics.
- **Goal linkage:** [ADR053 node instance types](../../../../docs/ADR053-node-instance-types.md) (stock-outs and fallback types); [ADR010](../../../../docs/ADR010-observability.md) (a failure must name its cause).
- **Expected outcome:** the next "Deploy failed" for lack of room comes with an alert that says why, and the spend decision rests on recorded evidence.
- **Why now:** a Pro deploy is failing again tonight on the same full pool; the cause had to be reconstructed by hand from an hour of events.
- **Render parity task:** omitted. Platform observability only; no customer surface.

## Progress (2026-12-20)

- **Shipped in `14b834c166`** (t001, t002, t005, t006): the autoscaler, the node fence and CAPH ship to Loki as `type=platform` (CAPH runs in `caph-system`, not `bex-capi`); the autoscaler runs at `--v=2` with `--emit-per-nodegroup-metrics`; Prometheus scrapes it; kube-state-metrics reads HCloudMachines' `ServerCreateSucceeded`; `HetznerServerCreateRefused`, `ClusterAutoscalerScaleUpFailed` and `ClusterAutoscalerMetricsMissing` are rule-tested on the 2026-12-15 replay. t003's evidence and options are on [w6/143](../../../w6/blocked/143.md).
- **Blocked on the deploy, a day, and production access.** t004 reads production's Loki and Prometheus, which needs the cluster. `scripts/ops/fetch-app-kubeconfig.sh` fails (exit 56): the Hetzner API answers 401 to this checkout's `HCLOUD_TOKEN` since the 2026-12-18 rebuild, the same gate as w10/m1179, m1181 and m1182.
- **Next, once production carries `14b834c166`, a day has passed and the cluster is reachable:** t004 as written in [t004](done/t004.md), then t007 closes.

## Unblocked and closed (2026-12-23)

Verified evidence, no user decision needed: production's pin `93e023a28f2b` carries `14b834c166`, the date gate passed, and `scripts/ops/fetch-app-kubeconfig.sh` reaches the cluster again. The live check then met the definition of done:

1. Autoscaler and CAPH lines more than a day old are in Loki, and `cluster_autoscaler_*` is scraped ([t004](done/t004.md)).
2. The three rules are loaded and healthy on production; that they fire with the pool, type and reason is proven by the rule tests on the 2026-12-15 replay ([t002](done/t002.md)), since no refusal has happened since.
3. [w6/143](../../../w6/blocked/143.md) holds the stock-out evidence and both options with their limits.
