# w27 · m1135 — kube-state-metrics exports only the series something reads

**Worker:** worker27 **Goal:** Prometheus stops storing about 38,000 kube-state-metrics series that no rule, dashboard, code or runbook reads (about 40% of its head series, most of them growing with every tenant namespace), and CI fails a reference to one the allowlist drops. **Status:** todo (t001–t003, t005, t006 done in `7787455e33`; t004's figures all hold since 2026-12-24, when the head series averaged 44% fewer than before with w27/009 live; close t004, then t007)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | List every kube-state-metrics metric something reads — **DONE** | 45m | — |
| [t002](done/t002.md) | kube-state-metrics exports only that list — **DONE** | 30m | t001 |
| [t003](done/t003.md) | The scrape keep-list check fails a reference to a kube-state-metrics metric the list drops — **DONE** | 45m | t002 |
| [t004](t004.md) | Production: series, WAL and memory before and after, and no alert changes state | 45m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t003, t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, ~3h50m**.

## Definition of done

1. kube-state-metrics exports only the metrics that rules, Grafana dashboards, bex-api and operator code, scripts and runbooks read; the list and where each is read are in this README.
2. `scripts/obs-scrape-keep-check.sh` fails a reference to a `kube_*` metric outside the list, with tests.
3. On production, kube-state-metrics series are at most 8,000 (before: 43,803) and head series fall at least 35% (before: 95,871).
4. No alert changes state because of the change (24 hours of `ALERTS` compared).
5. WAL size, steady working set and a replay peak before and after are recorded in this README and ADR010.

## The list

`kube-state-metrics.metricAllowlist` in `deploy/gitops/base/prometheus.yaml`: 30 metrics on 2026-12-20, 31 since 2026-12-22. "Panels" counts Grafana queries (`deploy/gitops/base/values/grafana.values.yaml`).

| Metric | Alerts and recording rules | Panels | Read elsewhere |
| --- | --- | --- | --- |
| `bex_caph_hcloudmachine_server_create_succeeded` | `ClusterAutoscalerScaleUpFailed`, `HetznerServerCreateRefused` | 1 | |
| `bex_cnpg_backup_stopped_at_seconds` | `PostgresBaseBackupStale`, `TenantPostgresBaseBackupStale` | 1 | |
| `bex_cnpg_cluster_info` | `TenantPostgresBaseBackupStale` | | |
| `bex_cnpg_cluster_ready_instance` (added by w1/297, 2026-12-22) | `bex:postgres_ha_primary_ready` | | |
| `kube_cronjob_created`, `kube_cronjob_spec_suspend`, `kube_cronjob_status_last_successful_time` | `BackupCronJobStale`, `bex:analytics_datasource_probe_age_seconds` | 1 each | |
| `kube_deployment_spec_replicas` | `PlatformDeploymentNotReady` | 1 | |
| `kube_deployment_status_replicas_available` | `BexApiDown`, `PlatformDeploymentNotReady`, `StaticHostingPathDown` | 1 | |
| `kube_lease_renew_time` | | | by hand, during a control-plane roll ([w9-routine/m1192](../../w9-routine/done/m1192/README.md)) |
| `kube_node_info` | `EgressMeterTargetMissing`, `NodeDiskPressureSignalMissing`, `bex:log_delivery_collector_expected`, `bex:log_delivery_inventory_present` | 2 | |
| `kube_node_labels` | `TenantNodeFilesystemInventoryMissing`, `bex:tenant_node_filesystem_expected` | 1 | |
| `kube_node_role` | `ControlPlaneNodeNotReady`, `NodeNotReady`, `EtcdMetricsMissing` | 3 | |
| `kube_node_spec_taint` | `EgressMeterTargetMissing` | 1 | |
| `kube_node_status_allocatable` | | 4 | |
| `kube_node_status_condition` | `ControlPlaneNodeNotReady`, `NodeNotReady`, `NodeDiskPressure`, `NodeDiskPressureRecovered`, `NodeDiskPressureSignalMissing` | 3 | |
| `kube_persistentvolumeclaim_resource_requests_storage_bytes` | | | the Postgres storage meter (`lego/backend/internal/usage/service.go`) |
| `kube_pod_container_info` | `TenantRegistryImagePullFailing` | 1 | |
| `kube_pod_container_resource_limits` | | | percentage charts (`lego/backend/internal/metrics/source.go`) |
| `kube_pod_container_resource_requests` | | 1 | |
| `kube_pod_container_status_restarts_total` | `BexApiRestarting` | 1 | |
| `kube_pod_container_status_waiting_reason` | `PlatformPodCrashLooping`, `StrandedNodeLocalImages`, `TenantRegistryImagePullFailing` | 3 | |
| `kube_pod_created` | `DiskBackupPending`, `bex:disk_backup_pod_pending_over_30m` | 1 | pod incarnations (`lego/backend/internal/metrics/source.go`) |
| `kube_pod_info` | `DiskBackupPending` | | |
| `kube_pod_labels` | `DiskBackupPending`, `bex:disk_backup_pod_pending_over_30m` | | |
| `kube_pod_owner`, `kube_pod_status_unschedulable` | `TenantPodUnschedulable` | 1 each | |
| `kube_pod_status_phase` | `bex:disk_backup_pod_pending_over_30m` | 2 | |
| `kube_secret_created` | `AdminCertExpiringSoon` | 1 | |
| `kube_statefulset_replicas`, `kube_statefulset_status_replicas_ready` | `KratosCourierNotReady`, `SfsStoreDown`, `ZotRegistryNotReady` | 3 each | |

No runbook names one. How the list was proven complete without production is in [t001](done/t001.md).

## Unblocked: the head target holds with w27/009 live (2026-12-24)

**Source:** verified evidence from w27/009, not a user decision. Nobody chose between A and B below, and nobody has to: the 35% stands as written and is now met, so both lead to t007.

- **The figure:** the head averaged **61,834** series over the 24 hours to 2026-12-24T23:07Z. That is 44% under the 109,964 before this milestone, and at most the 71,476 option B waited for. It is also 35.5% under the 95,871 of 2026-12-14 that the definition of done names. [w27/009](../done/009.md) went live on 2026-12-23 at 17:07Z.
- **What brought it there:** this milestone's cut, then w27/009's. Part of the last day's fall is Traefik's pods being replaced three times. Without that the average would be about 68,400 at most, still under 71,476.
- **The other half of definition of done 3 still holds:** kube-state-metrics stored 7,129 series at most over the same day, against a limit of 8,000.

**Next:** close t004, whose criteria all hold, then run t007. No gate remains.

## Unblocked, measured and parked again (2026-12-23)

**The two gates cleared** (verified evidence, not a decision). `bash scripts/ops/fetch-app-kubeconfig.sh` exits 0 and the kubeconfig reads the cluster, and 2026-12-22T09:00Z has passed. Production's exporter runs with the 31 metrics of `main`'s list.

**The change went live between 06:41:00Z and 06:41:30Z on 2026-12-21**, two minutes after the push: one scrape fell from 41,848 samples to 6,274. All figures below come from Prometheus's own history. "Before" is the 24 hours to 2026-12-21T05:15Z, just ahead of two restarts that preceded the change. Day 1 is 6 to 30 hours after the change, and day 2 is the 24 hours to 2026-12-23T12:00Z.

| | Before | Day 1 | Day 2 | Day 2 against before |
| --- | --- | --- | --- | --- |
| kube-state-metrics series, average (highest) | 41,077 (41,885) | 6,322 (6,748) | 6,434 (6,811) | −84% |
| Head series, average | 109,964 | 90,973 | 82,349 | **−25%** |
| Head series, lowest to highest | 98,434 to 126,553 | 66,428 to 122,847 | 62,864 to 104,520 | |
| Active series, average | 103,602 | 76,608 | 70,005 | −32% |
| Samples a second | 4,404 | 4,245 | 3,844 | −13% |
| WAL, average (highest) | 301 MB (425) | 298 MB (448) | 269 MB (395) | −11% |
| Working set, median (highest) | 543 MiB (1,309) | 590 MiB (1,069) | 642 MiB (1,411) | +18% |

**Replay peak** (highest working set in the 15 minutes after a start): 652 MiB at the last restart before the change (2026-12-21T06:27Z, 13.3 s of replay), 578 MiB at the first one after it (07:33Z, 5.1 s). The second replayed a WAL that still held the dropped series (its head had 123,860), so it does not show the full effect. Prometheus has not restarted since.

**Against the definition of done:**

1. **Holds.** The list above is the exporter's.
2. **Holds.** `scripts/obs-scrape-keep-check.sh` and its test pass on `main`.
3. **Half holds.** kube-state-metrics has at most 6,811 series (target 8,000). Head series are down 25%, not 35%. No fair reading reaches the target:
   - The instants t004 names, an hour before and six hours after, give 113,732 and 79,361, −30%. A day after it was 108,237. Against the 95,871 of 2026-12-14 the target is 62,316, and the lowest head since the change is 62,864.
   - The exporter's cut alone could not reach it: 34,643 fewer series are 32% of the head before. The 40% estimated on 2026-12-14 was of a smaller head, 95,871, in which this exporter held 46%; by the change it held 37%.
   - The rest is pod turnover. 428 pods started in the day before and 968 on day 2, and a replaced pod's series stay in the head until it is truncated, so the head held about 12,000 series beyond the active ones, up from about 6,000. The other jobs' active series barely moved (62,509 before, 63,569 on day 2: bex-api up 6,100, cAdvisor up 1,100, Traefik down 8,100).
   - About 23,900 of the active series left, from Traefik and cAdvisor, are read by nothing: [w27/009](../done/009.md).
4. **Holds.** 33 of the 174 alert rules read a kube-state-metrics series, directly or through a recording rule, and every metric they read is on the list. None that was pending or firing in the 24 hours before went silent in the 24 hours after. Eleven were pending or firing for a different time, each for a real cause:
   - `NodeNotReady`, `EtcdMetricsMissing`, `LogDeliveryCollectorMissing` and `TenantNodeFilesystemTelemetryMissing` were pending for a minute or two, each within a minute of its node joining or leaving.
   - `EgressMeterTargetMissing` fired three times for 3 to 4 minutes, while a node being removed still ran its meter.
   - `BexApiRestarting` fired four times (once before). The `api` containers' restart counts rose at each of them.
   - `TenantNodeFilesystemFillingSoon` and `TenantNodeFilesystemSpaceLow`: free space really fell on the three nodes named, on one from 86% to 26%.
   - `TenantPodUnschedulable` was pending twice, until a new node joined. `PlatformDeploymentNotReady` and `SfsStoreDown` were pending for 1 to 3 minutes at a time, as before the change.
5. **Holds.** The WAL, working set and replay figures are above and in [ADR010](../../../docs/ADR010-observability.md#production-replay-budget-w4m144-2026-10-02). Steady memory did not fall.

**Every listed metric that had samples an hour before the change had them an hour after.** The exporter's metric names went from 198 to 34, Prometheus's own bookkeeping series included. Two listed metrics have no sample at either time, since they exist only while a container waits or a pod cannot be scheduled.

**What is left is the user's to decide** (`/unblock w27`): whether definition of done 3 keeps its 35%.

- **A, recommended: accept 25% and close.** The exporter's cut is done and nothing more can come from it: with no kube-state-metrics series at all, the head would be about 6,400 smaller. w27/009 holds the rest with its own target. A worker then records the decision in definition of done 3 and runs t007.
- **B: keep 35%.** The milestone stays parked until w27/009 is live and the 24-hour average is at most 71,476. Removing its 23,900 series should bring it to about 58,000 (projected, not measured).

## Triage (2026-12-20): valid, with two corrections

Checked on `89635b41e9`: `deploy/gitops/base/prometheus.yaml` still sets no metric allowlist, and nothing else on the board covers it.

- **t002's open question is answered.** The pinned chart's kube-state-metrics subchart (5.25.1, app 2.13.0) takes `metricAllowlist` and renders `--metric-allowlist`.
- **A second custom-resource family exists since w10/m1183:** `bex_caph_hcloudmachine_*`, which `HetznerServerCreateRefused` reads. The list must hold it beside `bex_cnpg_*`, or that alert goes silent.

The series counts below are from before the 2026-12-18 production rebuild. t004 reads new "before" figures from Prometheus's own history, and needs the `HCLOUD_TOKEN` issued after the rebuild.

## Source + Goal linkage

- **Source:** `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 4; verified on production the same day and filed by `/pm` to w27.
- **Evidence (production, 2026-12-14):** kube-state-metrics is the largest scrape job, 43,803 of 95,871 head series. Of its 196 metric names, those named anywhere in the repository account for 5,611 series; 38,021 are read by nothing (`kube_resourcequota` 5,116 — about 30 per tenant namespace over 171 namespaces — `kube_secret_*` about 4,900, `kube_pod_tolerations` 1,563, `kube_limitrange` 1,539). The chart values set no metric allowlist and the scrape job has no keep-list (`deploy/gitops/base/prometheus.yaml:107-111`, `561-564`). Dashboards are inline in the repository and no code builds a `kube_*` name, so the reference check is complete.
- **Goal linkage:** platform reliability behind every metrics read ([ADR010](../../../docs/ADR010-observability.md) § Production replay budget): fewer head series mean less memory, a shorter WAL replay and cheaper index lookups for tenant charts (pillars 1 and 3, [ADR008](../../../docs/ADR008-vision.md)).
- **Expected outcome:** about 40% fewer head series, a smaller WAL and replay, and series that no longer grow with each tenant namespace for metrics nobody reads.
- **Why now:** Prometheus's working set peaked at 1,531 MiB of its 2 GiB limit over 7 days, w4/m144 was an out-of-memory replay outage, and w22/m1206 may add per-minute recorded series for every service; this makes room for them.
- **Render parity omitted:** platform-internal; no tenant-facing surface changes.
