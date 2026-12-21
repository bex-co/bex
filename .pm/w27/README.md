# w27 — project workstream (worker27)

**Worker:** worker27. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [ ] **m1134** — **BLOCKED (pin must carry `0d34442c68`; and your action, as for w27/002 (`/unblock w27`): a `HCLOUD_TOKEN` in this checkout's `.env` (mode 0600) that the Hetzner API accepts, since `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 with the one there. Then w27/m1134/t004 runs `TestReaderOnRecordedHours` against production's Prometheus for 3 first-party services and reads GraphQL `monthToDateBandwidth` p95 over 48 hours after the pin, and w27/m1134/t007 closes)** — [Month-to-date bandwidth and the Outbound Bandwidth chart read each completed hour from Prometheus once](blocked/m1134/README.md) (7 tasks, ~4h35m; w27/m1134/t001, w27/m1134/t002, w27/m1134/t003, w27/m1134/t005 and w27/m1134/t006 done in `0d34442c68`: each ended hour's bytes and health are read once per replica, and a read's sources run at once) ← from `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 2, verified with bex-api's exact PromQL; one month-to-date read was 9 queries in series, about 9 s in-cluster for the busiest service
- [ ] **m1135** — [kube-state-metrics exports only the series something reads](m1135/README.md) (7 tasks, ~3h50m) ← from the same brainstorm, item 4, verified on production; 38,021 of its 43,803 series are read by nothing; triaged 2026-12-20, valid

## Inbox

- [ ] **001** — [The metrics-stream exporter reads OpenBao outside its lock, and Prometheus keeps its counters](001.md) (~45m) ← from the same brainstorm, item 5, verified on `origin/main` `39c9e63788` and production
- [ ] **002** — **BLOCKED (your action, as for w22/m1089 and w10/m1179 (`/unblock w27`): production read access with the credentials issued after the 2026-12-18 rebuild. Put a `HCLOUD_TOKEN` the Hetzner API accepts in this checkout's `.env` (mode 0600); `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 with the one there. Then confirm `prometheus-server` runs with the 2-core limit, read its CPU use and throttling and the platform nodes' free CPU, set `server.resources.requests.cpu` from them, and close)** — [Prometheus gets the CPU a long metrics read needs](blocked/002.md) (~30m; the 2-core limit and its ADR010 record are done, the CPU request is left) ← w27/m1133's first task, the one its triage kept, 2026-12-20. Before w27/m1134/t004, which needs only the limit

## Closed

- [x] **m1133** — [The Response Times and Requests charts read pre-aggregated series, so every plan's metrics window loads](done/m1133/README.md) (7 tasks) — **SUPERSEDED 2026-12-20 by w22/m1206**, nothing run: production's charts read these metrics from the request log in Loki, not from the Prometheus histogram the milestone would pre-aggregate
