# w27 — project workstream (worker27)

**Worker:** worker27. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [ ] **m1134** — **BLOCKED (date gate: 2026-12-23T08:05Z, when 48 hours of GraphQL calls exist since the rollout. Then w27/m1134/t004 reads the `monthToDateBandwidth` p95 from 2026-12-21T08:02Z to 2026-12-23T08:02Z, target under 0.5 s, and w27/m1134/t007 closes; production has run `0d34442c68` since 2026-12-21T07:17Z)** — [Month-to-date bandwidth and the Outbound Bandwidth chart read each completed hour from Prometheus once](blocked/m1134/README.md) (7 tasks, ~4h35m; w27/m1134/t001, w27/m1134/t002, w27/m1134/t003, w27/m1134/t005 and w27/m1134/t006 done in `0d34442c68`: each ended hour's bytes and health are read once per replica, and a read's sources run at once; w27/m1134/t004's figures matched on three services, and the busiest one's month to date answers in 0.035 s after a replica's first read) ← from `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 2, verified with bex-api's exact PromQL; one month-to-date read was 9 queries in series, about 9 s in-cluster for the busiest service
- [ ] **m1135** — **BLOCKED (your action, as for w27/002 (`/unblock w27`): a `HCLOUD_TOKEN` in this checkout's `.env` (mode 0600) that the Hetzner API accepts, since `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 with the one there; and date gate: 2026-12-22T09:00Z, when 24 hours of alerts exist after the change. Then w27/m1135/t004 compares series, WAL size, memory and `ALERTS` before and after from Prometheus's own history, and w27/m1135/t007 closes)** — [kube-state-metrics exports only the series something reads](blocked/m1135/README.md) (7 tasks, ~3h50m; w27/m1135/t001, w27/m1135/t002, w27/m1135/t003, w27/m1135/t005 and w27/m1135/t006 done in `7787455e33`: 30 metrics are listed, and CI fails a reader of any other) ← from the same brainstorm, item 4, verified on production; 38,021 of its 43,803 series were read by nothing

## Inbox

- [ ] **004** — [The 30-day Outbound Bandwidth chart reads every sample in its window again on every poll](004.md) (~1h) ← found by w27/m1134/t004 on production, 2026-12-21
- [ ] **005** — [One OpenBao login that hangs no longer queues every other secret read behind it](005.md) (~45m) ← found by w27/001, 2026-12-21

## Closed

- [x] **001** — [The metrics-stream exporter reads OpenBao outside its lock, and Prometheus keeps its counters](done/001.md) (~45m) ← from the `/pm-brainstorm` of 2026-12-14, item 5 — **DONE 2026-12-21** (`b5ae16bd00`): each workspace's push reads its token on its own, and production's Prometheus has `bex_metrics_exporter_points_sent_total`
- [x] **m1133** — [The Response Times and Requests charts read pre-aggregated series, so every plan's metrics window loads](done/m1133/README.md) (7 tasks) — **SUPERSEDED 2026-12-20 by w22/m1206**, nothing run: production's charts read these metrics from the request log in Loki, not from the Prometheus histogram the milestone would pre-aggregate
- [x] **003** — [`TenantPostgresBaseBackupStale` can never fire: `bex_cnpg_cluster_info` has no series](done/003.md) (~40m) ← found by w27/m1135 on 2026-12-20, running the pinned kube-state-metrics with the rendered configuration — **DONE 2026-12-20** (`4e3e74394a`): production exports one series per Cluster (10 of 10), the alert is live and inactive, and it leaves suspended databases out
- [x] **002** — [Prometheus gets the CPU a long metrics read needs](done/002.md) (~30m) ← w27/m1133's first task, the one its triage kept, 2026-12-20 — **DONE 2026-12-21** (`d33be544d6`, `29040aa5eb`): production's `prometheus-server` runs with a 100m request and a 2-core limit; 7 of 80,307 CFS periods throttled under it, against 1.7% before
