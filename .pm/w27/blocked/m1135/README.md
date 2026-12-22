# w27 · m1135 — kube-state-metrics exports only the series something reads

**Worker:** worker27 **Goal:** Prometheus stops storing about 38,000 kube-state-metrics series that no rule, dashboard, code or runbook reads (about 40% of its head series, most of them growing with every tenant namespace), and CI fails a reference to one the allowlist drops. **Status:** blocked (t001–t003, t005, t006 done in `7787455e33`; t004 waits for production access, then t007 closes)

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

`kube-state-metrics.metricAllowlist` in `deploy/gitops/base/prometheus.yaml`: 30 metrics. "Panels" counts Grafana queries (`deploy/gitops/base/values/grafana.values.yaml`).

| Metric | Alerts and recording rules | Panels | Read elsewhere |
| --- | --- | --- | --- |
| `bex_caph_hcloudmachine_server_create_succeeded` | `ClusterAutoscalerScaleUpFailed`, `HetznerServerCreateRefused` | 1 | |
| `bex_cnpg_backup_stopped_at_seconds` | `PostgresBaseBackupStale`, `TenantPostgresBaseBackupStale` | 1 | |
| `bex_cnpg_cluster_info` | `TenantPostgresBaseBackupStale` | | |
| `kube_cronjob_created`, `kube_cronjob_spec_suspend`, `kube_cronjob_status_last_successful_time` | `BackupCronJobStale`, `bex:analytics_datasource_probe_age_seconds` | 1 each | |
| `kube_deployment_spec_replicas` | `PlatformDeploymentNotReady` | 1 | |
| `kube_deployment_status_replicas_available` | `BexApiDown`, `PlatformDeploymentNotReady`, `StaticHostingPathDown` | 1 | |
| `kube_lease_renew_time` | | | by hand, during a control-plane roll ([w9-routine/m1192](../../../w9-routine/blocked/m1192/README.md)) |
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

## Triage (2026-12-20): valid, with two corrections

Checked on `89635b41e9`: `deploy/gitops/base/prometheus.yaml` still sets no metric allowlist, and nothing else on the board covers it.

- **t002's open question is answered.** The pinned chart's kube-state-metrics subchart (5.25.1, app 2.13.0) takes `metricAllowlist` and renders `--metric-allowlist`.
- **A second custom-resource family exists since w10/m1183:** `bex_caph_hcloudmachine_*`, which `HetznerServerCreateRefused` reads. The list must hold it beside `bex_cnpg_*`, or that alert goes silent.

The series counts below are from before the 2026-12-18 production rebuild. t004 reads new "before" figures from Prometheus's own history, and needs the `HCLOUD_TOKEN` issued after the rebuild.

## Source + Goal linkage

- **Source:** `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 4; verified on production the same day and filed by `/pm` to w27.
- **Evidence (production, 2026-12-14):** kube-state-metrics is the largest scrape job, 43,803 of 95,871 head series. Of its 196 metric names, those named anywhere in the repository account for 5,611 series; 38,021 are read by nothing (`kube_resourcequota` 5,116 — about 30 per tenant namespace over 171 namespaces — `kube_secret_*` about 4,900, `kube_pod_tolerations` 1,563, `kube_limitrange` 1,539). The chart values set no metric allowlist and the scrape job has no keep-list (`deploy/gitops/base/prometheus.yaml:107-111`, `561-564`). Dashboards are inline in the repository and no code builds a `kube_*` name, so the reference check is complete.
- **Goal linkage:** platform reliability behind every metrics read ([ADR010](../../../../docs/ADR010-observability.md) § Production replay budget): fewer head series mean less memory, a shorter WAL replay and cheaper index lookups for tenant charts (pillars 1 and 3, [ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** about 40% fewer head series, a smaller WAL and replay, and series that no longer grow with each tenant namespace for metrics nobody reads.
- **Why now:** Prometheus's working set peaked at 1,531 MiB of its 2 GiB limit over 7 days, w4/m144 was an out-of-memory replay outage, and w22/m1206 may add per-minute recorded series for every service; this makes room for them.
- **Render parity omitted:** platform-internal; no tenant-facing surface changes.
