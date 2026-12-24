# w9-routine · m1194 — A tenant node roll disrupts each service at most once, and drain-guard reports what it did

**Worker:** worker9 **Goal:** during a planned roll of a tenant pool, a rolling-update service is handed over once with zero downtime. A disk-backed service or single-instance datastore, which drain-guard leaves to the drain as Render takes them down for maintenance, goes down at most once and briefly. Replacements stop landing on a node the same roll will drain next. drain-guard's holds and releases are visible in Loki and Prometheus, and a release on timeout alerts. **Status:** done (2026-12-23)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Replacements avoid every node the roll will still drain](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [drain-guard's decisions reach Loki and Prometheus, and a timeout release alerts](done/t002.md) — **DONE** | 1h | — |
| t003 | [Mock drill: a three-node roll disrupts each service at most once](done/t003.md) — **DONE** | 1h15m | t001, t002 |
| t004 | [Measure a disk-backed service's downtime in a roll and cut its largest share](done/t004.md) — **DONE** | 1h15m | t003 |
| t005 | [Production: the next tenant roll disrupts each service at most once](done/t005.md) — **DONE** | 45m | t003, t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, about 6h55m**.

## Definition of done

- On the CAPD mock, rolling three tenant nodes under a request loop (1 s interval): each rolling-update service is handed over exactly once with no failed request, each disk-backed service and single-instance Postgres goes down exactly once, and no replacement pod lands on a node of the outgoing MachineSet (t003).
- On production, the next tenant-pool roll (or one replaced `bex-tenant-0` Machine): no `server_failed` for a rolling-update service, no service or database down more than once in the roll, and drain-guard's metrics and Loki logs show every hold with its release reason.
- A release on timeout fires an alert (promtool test).

## Drill and fix (t001, t003, t004; 2026-12-21, CAPD mock, Kubernetes v1.36.1)

`scripts/tenant-roll-drill.sh` rolls a disposable three-node tenant pool under a 1 s request loop (t003). Records are kept outside the repository (`~/.cache/bex/tenant-roll-drill/`). One run each.

| run | rolling-update services | disk services | Postgres | holds |
| --- | --- | --- | --- | --- |
| drain-guard as it was | — | `disk-one` down **twice**, from t+59 s and t+140 s | — | no record |
| steering (t001, t002) | 0 failed requests | each down once, about 6 s (small images) | down once | 3, all `ready`, 21–23 s |
| steering, bex Apps with ~370 MB images | 0 failed requests | each down once: 18 s and 44 s from the old instance's end to Ready, of which the **image pull 14 s and 34 s** | down once, 33 s | — |
| and images pulled ahead (t004, `run-20261221T223238Z`) | 0 failed requests | each down once: 17 s and 15 s, **image pull 0 s** | down once, 20 s | 3, all `ready`, 58, 32 and 22 s |
| the same on a slow registry link (`run-20261221T231803Z`) | 0 failed requests | each down once: 26 s (pull 12 s) and 4 s (pull 1 s) | down once, 25 s | 3, all `ready`, 91, 82 and 33 s |
| the shipped code (`run-20261221T233141Z`) | 0 failed requests | each down once: 14 s and 14 s, **image pull 1 s and 0 s**, one pre-pull each | down once, 21 s | 3, all `ready`, 74, 58 and 42 s |

- **The rows with pull-ahead differ mostly in things this milestone does not change:** detach and attach took 1–12 s from run to run, and the registry's speed varied. The comparison to read is the image pull's share.
- **The bound was reached once.** In the slow run a node that had just joined could not start the pull's pod for 40 s (its network was not up), so the 90 s ended 32 s before the pull did. The drain went on as designed, and that service still pulled for 12 s.
- **What the earlier rows ran on:** the first two used an earlier layout of the fixtures (plain Deployments with small images), and the first ran the drain-guard of before this milestone. The third is this code with the wait for images switched off.
- **Not shown on the mock:** Hetzner's detach and attach (25–32 s), and Loki. A Postgres's images are not pulled ahead.

## Production (t005, 2026-12-22)

**Unblocked and run:** production's pin `882ad4b76eee` carries `6551ffe782`. No tenant roll was under way or dated, so the fallback this milestone was filed with applied: one `bex-tenant-0` Machine, `bex-tenant-0-gk6gs-8fj84`, was deleted at 05:36:03Z. It was chosen because every tenant pod on it belonged to the `bex` workspace: two rolling-update services and one disk service, no database. Before it, all Machines were Ready, 40 of 44 Primary IPs were used, the `bex-drain-guard` target was up and Loki had its stream. Pods, nodes and Machines were sampled about every 3 s to 05:52Z, with a 1 s request loop on three public services.

| time (Z) | what happened |
| --- | --- |
| 05:36:04 | node cordoned, drain held; two replacements started, and the disk service's images asked for on another node |
| 05:36:24, 05:36:27 | both rolling-update services handed over (`zero_downtime_redeploy_ended`) |
| 05:36:35 | drain released after 31 s, reason `ready`: 1 disk service, 0 datastores left to the drain |
| 05:36:35–05:37:14 | the disk service down once, 39 s by its facts: about 30 s of volume detach and attach, image pull 0.7 s |
| 05:38:09 | old Machine gone, replacement created; Ready by 05:39:14 |

| criterion | result |
| --- | --- |
| no `server_failed` for a rolling-update service | **missed as written.** The two services moved had none, and no failed request during the move. A third, on a node that was not touched, recorded one (05:36:45–05:37:16) and answered 27 requests with 502: its own health check returns 503 while the disk service it depends on is down |
| no service or database down more than once | met: the two above once each, no datastore fact |
| every hold has its release reason | met: 2 holds and 2 releases, both `ready`, in Prometheus and Loki. The second (1 s) was the autoscaler removing an empty node it no longer needed |

- **Found and fixed:** the operator counted the pull ahead (`bex_disk_prepulls_total{result="ahead"}` 1 on its own `/metrics`), but the `bex-operator` scrape's keep-list dropped the series. The list now keeps it, and drain-guard's dashboard panel shows it.
- **Not shown:** steering, because one replaced Machine marks no other node, and a database's move, because the node had none.
- **Side effect:** the autoscaler added a node for the headroom slot while the replacement was also coming, then removed the spare at 05:50Z. No service moved for it.
- Seven requests timed out between 05:40 and 05:46, after the drain. Six hit all three services in the same second, which points at the client's own network. No failure fact matches them.

**Decision needed (`/unblock w9-routine`):** does a rolling-update service count as failed by the roll when its own health check reports a disk service or single-instance database it depends on, during that one's single downtime?

- **No (recommended):** the record above meets the definition of done, and t005 and t008 close. This milestone's analysis of 2026-12-14 already counted such failures apart, as knock-on. Disk services and datastores take a brief downtime in Render's maintenance too, and drain-guard cannot prevent it for their dependents.
- **Yes:** the definition of done stays unmet, and needs new work to keep such a service's failure from being recorded or emailed during platform maintenance.

## Source + Goal linkage

- **Source:** item 2 of `/pm-brainstorm for w9-routine from the email alerts` (2026-12-14), from the "Service unavailable" emails of 2026-12-14's morning. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170` and production (event facts, `kube_pod_info`, Loki), and filed by the user's `/pm them to w9-routine`. The verification overturned the brainstorm's suspects: drain-guard was not starved of capacity, and the fix is narrower.
- **Re-verified 2026-12-20** by an independent read-only check against `origin/main@8a8d76c5cd`: nothing shipped or started elsewhere, and the premise holds (`drainguard.go:181-191`, `:298`, `:327-328`; `cmd/drain-guard/main.go:101`). The log shipper's keep rule moved to `deploy/gitops/base/log-shipper.yaml:553-558` (regex at `:556`, extended for other components by `14b834c166`) and still drops drain-guard. The `bex-tenant-lg` roll named under **Why now** will not happen: the 2026-12-18 incident rebuild (`24bac13c94`) created every pool fresh at v1.35.12, and no tenant roll has run since 12-14. So t005 uses its fallback, one replaced `bex-tenant-0` Machine, once the post-rebuild Hetzner token exists (`scripts/ops/fetch-app-kubeconfig.sh` exits 56 today). For t001, the scheduler scores with `MostAllocated` (`cluster.yaml:1743-1748`), so the mock must show the `PreferNoSchedule` taint outweighs it.
- **The roll:** the tenant worker roll of [w5/m988](../../../w5/done/m988/README.md) t007 (2026-12-14 04:25–07:38Z, to v1.35.12), which replaced the old MachineSet `bex-tenant-0-xv5gl` among others.
  - 16 `server_failed` facts on 11 services, in `bex` and one customer workspace, each paired with `server_available`. Outages lasted 28 s to 7 min 26 s, and 48 alert emails went out.
  - drain-guard ([w1/m186](../../../w1/done/m186/README.md)) worked as designed. It handed 18 services over with zero downtime (`zero_downtime_redeploy_started/_ended`) across 7 holds of 15 s to 4 min 44 s, none near its 10-minute limit. Every replacement pod was scheduled in the second it was created, and no tenant pod was unschedulable from 04:20 to 07:45. The Hetzner quota was not a factor.
- **What went down, and why:**
  - 12 outages were disk-backed (`Recreate`) services, each within seconds of drain-guard releasing their node. drain-guard skips them by design: a `Recreate` Deployment cannot overlap two pods (`lego/operator/internal/drainguard/drainguard.go:304-308`, `:327-329`). Database pods carry no App label and are never looked at (`:298`).
  - 3 were knock-on failures: two services whose single-instance Postgres sat on a drained node answered 500, and one failed 10 s after the disk-backed ClickHouse it depends on went down.
  - 1 was unrelated: 28 s during the platform-pool roll.
  - **The defect:** drain-guard cordons only the node that is leaving (`drainguard.go:181-191`). With the pool rolling at maxSurge 1 and maxUnavailable 0, two disk-backed services moved from `lqd5f` onto `xlwgw`, another old node, and went down again when it drained. Five rolling-update services were handed over twice.
- **Blind spots:** drain-guard exports no metrics (`lego/operator/cmd/drain-guard/main.go:101`, `BindAddress: "0"`), and the log shipper's keep rule (`deploy/gitops/base/log-shipper.yaml:544`) drops its logs. The roll was reconstructed from the zero-downtime facts and pod placement.
- **Traffic:** Loki has 390×502 and 74×503 in 03:30–08:30. That is not elevated against earlier days (421, 147, 298 and 1,682 errors in the same window), and 378 of the 502s were one disk-backed service during its own outages.
- **Render:** for services that can run with zero downtime, maintenance "is completely transparent", with new instances started "before deprovisioning the old ones". Disk-backed services, Postgres and Key Value take a brief downtime in a maintenance run ([platform-maintenance](https://render.com/docs/platform-maintenance)). bex neither schedules nor announces its maintenance (the user's signed-off divergence, [ADR018 § Maintenance runs](../../../../docs/ADR018/platform-events-integrations.md)). This milestone adds no notice (`.pm/DO_NOT_DO.md`, maintenance runs); it keeps each downtime to what Render's would be, once and brief.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); disks as Render keeps them ([ADR082](../../../../docs/ADR082-persistent-disks.md): single instance, `Recreate`).
- **Expected outcome:** a tenant roll costs a disk-backed service one short outage instead of two long ones, costs a rolling-update service nothing, and leaves a record of every hold.
- **Why now:** [w5/m988](../../../w5/done/m988/README.md)'s `bex-tenant-lg` roll is queued (date gate 2026-12-17), and every later Kubernetes upgrade repeats this.
- **Render parity is omitted:** nothing changes on REST, GraphQL, MCP or the dashboard; tenants see only availability.
- **Not in this milestone:**
  - The platform-pool roll's 22 503s on bex-api, the dashboard, Kratos and Hydra at 06:52 and 07:14Z, which drain-guard does not cover (compare [w3-routine/m175](../../../w3-routine/blocked/m175/README.md)).
  - A pre-roll capacity check in `scripts/ops/wait-capi-rollout.sh` (tenant-0 is at its maximum of 7 nodes). [w5/m1151](../../../w5/done/m1151/README.md) already adds a substrate headroom check to that script.

## Decision and close, 2026-12-23 (`/unblock w9-routine`)

- **Affected:** t005 and t008.
- **User decision:** no. A rolling-update service does not count as failed by a node roll when its own health check reports a disk service or single-instance database it depends on, during that one's single downtime.
- **What a customer sees:** an app whose health check depends on a disk service answers errors and gets a failure notice while that service moves (39 s in the 2026-12-22 run). An app that does not depend on one notices nothing.
- **Reference:** Render's [platform-maintenance](https://render.com/docs/platform-maintenance) (re-read 2026-12-23) says services with a disk, Postgres and Key Value take a brief downtime and stateless services stay available. It does not say what happens to a stateless service that depends on one; that part is an inference.
- **Result:** with that reading, the 2026-12-22 run meets the definition of done, and the milestone closes.
- **Still unread:** `bex_disk_prepulls_total` had no series in Prometheus on 2026-12-23. The operator exposes one only after a pull ahead, so the keep-list fix (`84e27cf96d`) shows at the next move of a disk service.
