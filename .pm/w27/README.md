# w27 — project workstream (worker27)

**Worker:** worker27. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [ ] **m1135** — **BLOCKED (your decision, `/unblock w27`: definition of done 3 asks for 35% fewer head series on production, and they fell 25%: this exporter's cut was 32% of them, and more pods were replaced afterwards. A, recommended: accept 25% and close, since kube-state-metrics itself fell 84% and w27/009 holds the rest. B: keep 35%, and the milestone waits for w27/009. Then w27/m1135/t007)** — [kube-state-metrics exports only the series something reads](blocked/m1135/README.md) (7 tasks, ~3h50m; w27/m1135/t001, w27/m1135/t002, w27/m1135/t003, w27/m1135/t005 and w27/m1135/t006 done in `7787455e33`; w27/m1135/t004 measured production on 2026-12-23: 41,077 series are now 6,434, every listed metric kept its samples, and no alert changed state because of it) ← from the same brainstorm, item 4, verified on production; 38,021 of its 43,803 series were read by nothing
- [ ] **m1136** — [A Google Artifact or ECR credential needs no host, as on Render](m1136/README.md) (11 tasks, ~9h15m) ← from `/pm-brainstorm one aspect of render parity for w27`, 2026-12-23, item 3, verified before filing

## Inbox

- [ ] **004** — **BLOCKED (pin must carry `a8a3812b1f`. Then read the busiest service's 30-day and 29-day charts through bex-api: close if the 30-day one takes no longer and `TestChartOnRecordedHours` times its later read under 0.05 s of Prometheus time)** — [The 30-day Outbound Bandwidth chart reads every sample in its window again on every poll](blocked/004.md) (~1h; `8b6924be51` keeps each ended hour's points, but on production, 2026-12-23, a plan's longest chart still read its whole window: a median of 0.48 s in bex-api, against 0.065 s for 29 days. `a8a3812b1f` fixes that; from a checkout against production's Prometheus a later read takes 0.008 s) ← found by w27/m1134/t004 on production, 2026-12-21
- [ ] **005** — [One OpenBao login that hangs no longer queues every other secret read behind it](005.md) (~45m) ← found by w27/001, 2026-12-21
- [ ] **006** — [An ECR credential entered as Render instructs can pull](006.md) (~60m) ← same brainstorm, item 1; w27/m1136's pull work builds on it
- [ ] **007** — [A deploy names the registry credential that pulled its image](007.md) (~1h30m, minor) ← same brainstorm, item 5
- [ ] **008** — [A bex-api restart no longer makes the first bandwidth read of a service re-read the whole month](008.md) (~1h) ← found by w27/m1134 on production, 2026-12-23: 0.71 s at five days of history, growing about 0.15 s a day
- [ ] **009** — [Prometheus stops storing the Traefik and cAdvisor series nothing reads](009.md) (~1h) ← found by w27/m1135/t004 on production, 2026-12-23: about 23,900 of 79,900 active series

## Closed

- [x] **m1134** — [Month-to-date bandwidth and the Outbound Bandwidth chart read each completed hour from Prometheus once](done/m1134/README.md) (7 tasks) ← from `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 2 — **DONE 2026-12-23** (`0d34442c68`): the figures are the old queries' on three services, and `monthToDateBandwidth` has a p95 of 0.42 s over 48 hours on production (2.4 s before); a replica's first read still grows with the month (w27/008)
- [x] **001** — [The metrics-stream exporter reads OpenBao outside its lock, and Prometheus keeps its counters](done/001.md) (~45m) ← from the `/pm-brainstorm` of 2026-12-14, item 5 — **DONE 2026-12-21** (`b5ae16bd00`): each workspace's push reads its token on its own, and production's Prometheus has `bex_metrics_exporter_points_sent_total`
- [x] **m1133** — [The Response Times and Requests charts read pre-aggregated series, so every plan's metrics window loads](done/m1133/README.md) (7 tasks) — **SUPERSEDED 2026-12-20 by w22/m1206**, nothing run: production's charts read these metrics from the request log in Loki, not from the Prometheus histogram the milestone would pre-aggregate
- [x] **003** — [`TenantPostgresBaseBackupStale` can never fire: `bex_cnpg_cluster_info` has no series](done/003.md) (~40m) ← found by w27/m1135 on 2026-12-20, running the pinned kube-state-metrics with the rendered configuration — **DONE 2026-12-20** (`4e3e74394a`): production exports one series per Cluster (10 of 10), the alert is live and inactive, and it leaves suspended databases out
- [x] **002** — [Prometheus gets the CPU a long metrics read needs](done/002.md) (~30m) ← w27/m1133's first task, the one its triage kept, 2026-12-20 — **DONE 2026-12-21** (`d33be544d6`, `29040aa5eb`): production's `prometheus-server` runs with a 100m request and a 2-core limit; 7 of 80,307 CFS periods throttled under it, against 1.7% before
