# w9 · m1194 — A tenant node roll disrupts each service at most once, and drain-guard reports what it did

**Worker:** worker9 **Goal:** during a planned roll of a tenant pool, a rolling-update service is handed over once with zero downtime. A disk-backed service or single-instance datastore, which drain-guard leaves to the drain as Render takes them down for maintenance, goes down at most once and briefly. Replacements stop landing on a node the same roll will drain next. drain-guard's holds and releases are visible in Loki and Prometheus, and a release on timeout alerts. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Replacements avoid every node the roll will still drain](t001.md) | 1h30m | — |
| t002 | [drain-guard's decisions reach Loki and Prometheus, and a timeout release alerts](t002.md) | 1h | — |
| t003 | [Mock drill: a three-node roll disrupts each service at most once](t003.md) | 1h15m | t001, t002 |
| t004 | [Measure a disk-backed service's downtime in a roll and cut its largest share](t004.md) | 1h15m | t003 |
| t005 | [Production: the next tenant roll disrupts each service at most once](t005.md) | 45m | t003, t004 |
| t006 | [Simplify](t006.md) | 15m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t007 |

Total: **8 tasks, about 6h55m**.

## Definition of done

- On the CAPD mock, rolling three tenant nodes under a request loop (1 s interval): each rolling-update service is handed over exactly once with no failed request, each disk-backed service and single-instance Postgres goes down exactly once, and no replacement pod lands on a node of the outgoing MachineSet (t003).
- On production, the next tenant-pool roll (or one replaced `bex-tenant-0` Machine): no `server_failed` for a rolling-update service, no service or database down more than once in the roll, and drain-guard's metrics and Loki logs show every hold with its release reason.
- A release on timeout fires an alert (promtool test).

## Source + Goal linkage

- **Source:** item 2 of `/pm-brainstorm for w9 from the email alerts` (2026-12-14), from the "Service unavailable" emails of 2026-12-14's morning. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170` and production (event facts, `kube_pod_info`, Loki), and filed by the user's `/pm them to w9`. The verification overturned the brainstorm's suspects: drain-guard was not starved of capacity, and the fix is narrower.
- **Re-verified 2026-12-20** by an independent read-only check against `origin/main@8a8d76c5cd`: nothing shipped or started elsewhere, and the premise holds (`drainguard.go:181-191`, `:298`, `:327-328`; `cmd/drain-guard/main.go:101`). The log shipper's keep rule moved to `deploy/gitops/base/log-shipper.yaml:553-558` (regex at `:556`, extended for other components by `14b834c166`) and still drops drain-guard. The `bex-tenant-lg` roll named under **Why now** will not happen: the 2026-12-18 incident rebuild (`24bac13c94`) created every pool fresh at v1.35.12, and no tenant roll has run since 12-14. So t005 uses its fallback, one replaced `bex-tenant-0` Machine, once the post-rebuild Hetzner token exists (`scripts/ops/fetch-app-kubeconfig.sh` exits 56 today). For t001, the scheduler scores with `MostAllocated` (`cluster.yaml:1743-1748`), so the mock must show the `PreferNoSchedule` taint outweighs it.
- **The roll:** the tenant worker roll of [w5/m988](../../w5/blocked/m988/README.md) t007 (2026-12-14 04:25–07:38Z, to v1.35.12), which replaced the old MachineSet `bex-tenant-0-xv5gl` among others.
  - 16 `server_failed` facts on 11 services, in `bex` and one customer workspace, each paired with `server_available`. Outages lasted 28 s to 7 min 26 s, and 48 alert emails went out.
  - drain-guard ([w1/m186](../../w1/done/m186/README.md)) worked as designed. It handed 18 services over with zero downtime (`zero_downtime_redeploy_started/_ended`) across 7 holds of 15 s to 4 min 44 s, none near its 10-minute limit. Every replacement pod was scheduled in the second it was created, and no tenant pod was unschedulable from 04:20 to 07:45. The Hetzner quota was not a factor.
- **What went down, and why:**
  - 12 outages were disk-backed (`Recreate`) services, each within seconds of drain-guard releasing their node. drain-guard skips them by design: a `Recreate` Deployment cannot overlap two pods (`lego/operator/internal/drainguard/drainguard.go:304-308`, `:327-329`). Database pods carry no App label and are never looked at (`:298`).
  - 3 were knock-on failures: two services whose single-instance Postgres sat on a drained node answered 500, and one failed 10 s after the disk-backed ClickHouse it depends on went down.
  - 1 was unrelated: 28 s during the platform-pool roll.
  - **The defect:** drain-guard cordons only the node that is leaving (`drainguard.go:181-191`). With the pool rolling at maxSurge 1 and maxUnavailable 0, two disk-backed services moved from `lqd5f` onto `xlwgw`, another old node, and went down again when it drained. Five rolling-update services were handed over twice.
- **Blind spots:** drain-guard exports no metrics (`lego/operator/cmd/drain-guard/main.go:101`, `BindAddress: "0"`), and the log shipper's keep rule (`deploy/gitops/base/log-shipper.yaml:544`) drops its logs. The roll was reconstructed from the zero-downtime facts and pod placement.
- **Traffic:** Loki has 390×502 and 74×503 in 03:30–08:30. That is not elevated against earlier days (421, 147, 298 and 1,682 errors in the same window), and 378 of the 502s were one disk-backed service during its own outages.
- **Render:** for services that can run with zero downtime, maintenance "is completely transparent", with new instances started "before deprovisioning the old ones". Disk-backed services, Postgres and Key Value take a brief downtime in a maintenance run ([platform-maintenance](https://render.com/docs/platform-maintenance)). bex neither schedules nor announces its maintenance (the user's signed-off divergence, [ADR018 § Maintenance runs](../../../docs/ADR018/platform-events-integrations.md)). This milestone adds no notice (`.pm/DO_NOT_DO.md`, maintenance runs); it keeps each downtime to what Render's would be, once and brief.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); disks as Render keeps them ([ADR082](../../../docs/ADR082-persistent-disks.md): single instance, `Recreate`).
- **Expected outcome:** a tenant roll costs a disk-backed service one short outage instead of two long ones, costs a rolling-update service nothing, and leaves a record of every hold.
- **Why now:** [w5/m988](../../w5/blocked/m988/README.md)'s `bex-tenant-lg` roll is queued (date gate 2026-12-17), and every later Kubernetes upgrade repeats this.
- **Render parity is omitted:** nothing changes on REST, GraphQL, MCP or the dashboard; tenants see only availability.
- **Not in this milestone:**
  - The platform-pool roll's 22 503s on bex-api, the dashboard, Kratos and Hydra at 06:52 and 07:14Z, which drain-guard does not cover (compare [w3-routine/m175](../../w3-routine/blocked/m175/README.md)).
  - A pre-roll capacity check in `scripts/ops/wait-capi-rollout.sh` (tenant-0 is at its maximum of 7 nodes). [w5/m1151](../../w5/blocked/m1151/README.md) already adds a substrate headroom check to that script.
