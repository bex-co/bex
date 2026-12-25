# w22 · m1089 — bex-api stops being CPU-throttled: a limit sized to its bursts, pprof on loopback, and the replica that spends 2.4× the CPU explained

**Worker:** worker22 **Goal:** bex-api answers every route at the speed its unthrottled replica already shows, because its CPU limit no longer clips its bursts, and the background work that makes one replica spend more than twice the other's CPU is named. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api's CPU limit fits its bursts: `limits.cpu` 200m → 1, a request that covers what it uses — **DONE** | 30m | — |
| [t002](done/t002.md) | bex-api serves pprof on its pod's loopback, as the operator does, and the throttling alert says how to reach it — **DONE** | 40m | — |
| [t003](done/t003.md) | Profile the replica that spends 2.4× its sibling's CPU at the same request rate, and name what it runs — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Production before and after: throttling, same-route latency on both replicas, and the App projection pass — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t003, t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~3h35m**.

## Definition of done

1. On production, over the 24 hours after the deploy that carries t001, each bex-api replica's `api` container is throttled in at most 5% of its CFS periods. Before: the steady-state per-replica 5-minute ratio had a median of 11.7% and a p90 of 60% over the 7 days to 2026-12-13, and one replica read 84% over the last 3 hours.
2. `BexPlatformContainerCPUThrottled` does not fire for a bex-api pod in the 7 days after that deploy. It fired for 9 bex-api pods in the 7 days to 2026-12-13.
3. The same routes answer alike on both replicas, at or below what the unthrottled replica answered before: means of at most 0.07 s for `/v1/agent-session-model-credentials` and at most 0.015 s for `GET /metrics`, and a p95 of at most 0.5 s for `/v1/agent-session-credentials`.
4. The App projection pass (`bex_controlplane_reconcile_pass_seconds`) averages at most 1 s on each replica. Before: 2.7 s on the throttled replica and 0.85 s on the other.
5. bex-api's pprof listens on loopback only, and a test fails if it binds anywhere else. The t003 profile names what the busier replica spends its CPU on, and any fix beyond the limit has its own board item.
6. The before and after table is in this README.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-12, item 1. It was verified on production on 2026-12-13 and filed by `/pm` to w22.
  - **Limit:** `limits.cpu: 200m` has stood since bex-api's first commit (`lego/operator/config/api/deployment.yaml:797`). `d56ade4bf3` (w4/671) raised the memory limit and left the CPU limit alone.
  - **Steady-state throttling:** sampled per replica, excluding each pod's first 15 minutes so startup bursts do not count. Over 7 days, 27% of 5-minute samples were at or above 25% throttling, and 13.5% were at or above 50%.
  - **Same-window comparison (last 3 hours):** two replicas of the same ReplicaSet, one 84% throttled and the other 13%, at the same request rate (0.34 and 0.33 req/s).
    - The throttled replica answered `/v1/agent-session-model-credentials` in a mean of 0.119 s against 0.069 s.
    - It answered `/v1/agent-session-credentials` at a p95 of 0.849 s against 0.489 s.
    - It answered `GET /metrics` in a mean of 0.120 s against 0.012 s.
    - Its projection pass averaged 2.7 s against 0.85 s.
  - **Unexplained CPU:** the throttled replica used 0.083 cores and the other 0.035 at the same request rate. bex-api has no leader election, and both replicas run every background loop and the projection pass, so something on that pod is spending the difference. bex-api serves no pprof, so nobody can see what.
- **Goal linkage:** pillars 1 and 3 ([ADR008](../../../../docs/ADR008-vision.md)): every REST, GraphQL and MCP answer and every dashboard read passes through bex-api.
- **Expected outcome:** the tail latency of every route falls to what the unthrottled replica already answers. Every later measurement of a bex-api change is free of throttling noise.
- **Why now:** w21/m421 fixed the same starvation in the operator and added `BexPlatformContainerCPUThrottled`. That alert has fired for bex-api for a week and nothing acted on it. This is the cheapest change with the widest effect, and it goes first so that [m1090](../../done/m1090/README.md)'s before and after numbers are not throttling noise.
- **Render parity omitted:** this changes only the platform deployment, a debug listener and an alert. No REST, GraphQL, MCP or dashboard field, semantic or error shape changes.
- **Considered and not filed (2026-12-13):**
  - **Namespace-scoped App lookups:** cluster-wide label-selected Lists cost no more than namespaced ones on production's apiserver (median 0.58 s against 0.56 s from a client, almost all round trip). `ListByTenant` stays cluster-wide on purpose (`lego/backend/internal/core/purge.go:40-46`). `outboundIps` on `server` added no measurable time.
  - **A separate projection-pass scaling milestone:** at 39 Apps, the unthrottled replica's pass averages 0.85 s, well inside w5/m369's 10 s bound. Point 4 above covers it.

## Parked (2026-12-13)

- **Shipped in `a0c8b6849a`:** `limits.cpu` 200m → 1 and `requests.cpu` 10m → 100m (t001); bex-api's pprof on `127.0.0.1:6060`, refused at startup on any other address, and the alert's description (t002); `/simplify` (t005) and the tests (t006).
- **The limit is live; pprof is not yet.** Argo's `bex-operator` app tracks `main`, so the new limit rolled out at 2026-12-13T22:37Z, and both replicas run on the platform pool (t001). The pprof listener is in the image, which production runs once the pin carries `a0c8b6849a`.
- **Gate:** pin must carry `a0c8b6849a`, and date gate: 2026-12-14T23:00Z (24 hours after the rollout, as t004 waits). Then:
  1. t003: take a 60 s CPU profile from each replica at the same time (`kubectl -n bex-system port-forward pod/<bex-api> 6060`, then `go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=60`) and name what the busier one runs.
  2. t004: write the before and after table from the 24 hours after the rollout, excluding each pod's first 15 minutes (the pin's rollout restarts them again).
  3. Park again until 2026-12-20T23:00Z for definition of done point 2, seven days without `BexPlatformContainerCPUThrottled` for a bex-api pod, then t007.

## Gate cleared, t003 profiled, t004's table, parked again (2026-12-14)

- **Gate (verified evidence):** production pin `011ba2f04197` (`f45500bd95`, 2026-12-14T20:38Z) carries `a0c8b6849a` (`git merge-base --is-ancestor a0c8b6849a 011ba2f04197`), as do the two pins before it. Production runs it: both `bex-system/bex-api` pods (ReplicaSet `7788cb4c74`, started 20:45Z) run that pin's `bex-operator` digest with `BEX_PPROF_ADDR=127.0.0.1:6060`, `limits.cpu: 1` and `requests.cpu: 100m`, and pprof answered over `kubectl port-forward`. Every port-forward was stopped afterwards, and the profiles stay out of the repository.

### t003: what the busier replica runs (definition of done point 5)

- **How:** a 60 s CPU profile from each replica at the same time, 2026-12-14T23:57:50Z to 23:58:53Z (`/debug/pprof/profile?seconds=60` over `kubectl -n bex-system port-forward pod/<bex-api> <port>:6060`, read with `go tool pprof -top -cum`). Over the 3 hours before, `vw92c` used 0.120 cores and `9rrq6` 0.093, at 0.46 and 0.47 requests a second, and neither was throttled in more than 0.3% of its periods.
- **Both replicas run the same work, and most of it is one loop.** The profiles hold 5.98 s and 4.51 s of samples (1.33×):

  | Where the samples are | `vw92c` (busier) | `9rrq6` |
  | --- | --- | --- |
  | `store.(*NamespaceReconciler).ReconcileOnce` → `ensureNamespace` → `applyObject` (a client `Create`, then a `Get` after `AlreadyExists`) | 2.00 s (33%) | 1.58 s (35%) |
  | The HTTP/2 client goroutines that carry bex-api's API server requests, almost all of them this loop's (`http2.(*clientStream).doRequest`, `(*ClientConn).readLoop`) | 2.44 s (41%) | 1.82 s (40%) |
  | Scheduler and runtime | 0.62 s (10%) | 0.36 s (8%) |
  | Every other background loop (the App projection pass `store.(*Reconciler).timedReconcileOnce` 0.22 s and 0.16 s, `apps.(*CheckedDeployWorker).tick` 0.08 s and 0.07 s, the rest under 0.03 s each) | 0.43 s (7%) | 0.33 s (7%) |
  | GC | 0.25 s (4%) | 0.28 s (6%) |
  | Serving HTTP (`net/http.(*conn).serve`) | 0.08 s (1.3%) | 0.05 s (1.1%) |

  The top flat frame on both is `internal/runtime/syscall/linux.Syscall6` (25% and 23%), under `crypto/tls.(*Conn).Write` and `Read` on the API server connection.

- **The loop:** every 60 s, each replica re-applies every managed object in the cluster's 174 managed tenant namespaces (340 ResourceQuotas, 170 LimitRanges, 765 NetworkPolicies, 680 RoleBindings and the Namespaces themselves). Each object costs a `Create` that the API server refuses as `AlreadyExists`, then a `Get`, and each namespace adds three NetworkPolicy `List`s and one RoleBinding `List`. Goroutine dumps every 8 s or so, from 2026-12-15T00:02:49Z to 00:11Z, found the pass in flight in 25 of 60 samples on `vw92c` and 23 of 60 on `9rrq6`: about 23 to 25 s of every minute on each replica.
- **Why one replica spends more:** it does not run a different loop. Diffing the two profiles puts 1.04 s of the 1.47 s gap in this loop's API server traffic, 0.26 s in the scheduler and 0.10 s in the other loops. The busier replica pays more for the same calls: its pass stays in flight longer, and its App projection pass is slower too (0.99 s against 0.70 s since 20:45Z). The gap follows the pod, not the request rate or the node. The lighter pod's node runs 1.9 times the container CPU of the busier pod's (0.94 against 0.50 cores). It also changes from one rollout to the next: 2.0× in pair `6f8878db8d` (0.126 against 0.063 cores) and 1.2 to 1.3× in the three pairs since. Each replica holds a single long-lived HTTP/2 connection to one of the three API servers, and the two pods of today's pair hold theirs to different ones (Cilium's conntrack on each node). That is the likeliest difference, but this run did not measure the three API servers' latencies.
- **Follow-up:** [w22/m1129](../../done/m1129/README.md) already owns the fix. A pass will read each managed kind once and write only what is missing or differs, and that milestone's definition of done counts the requests. So no new item is filed. After it, a pass is about five `List`s a replica, so the API server a replica is pinned to stops mattering for this loop.

### t004: before and after (definition of done points 1, 3 and 4)

- **Window:** 2026-12-13T22:37Z, when Argo applied the limit, to 2026-12-14T22:37Z. Five pairs of pods ran in it as pins rolled. Ten more ReplicaSets came and went within 15 minutes while rollouts stepped through, and count for nothing. Each pod's first 15 minutes are left out, as in the before sample, and so are the two pods that started before the window, which ran the old 200m spec until 23:38Z.
- **Reproduce:** `kubectl -n monitoring port-forward svc/prometheus-server 19090:80`. Sum `increase(…[5m])` per pod at a 5-minute step over the window, and drop each sample whose 5 minutes start within 15 minutes of the pod's `kube_pod_start_time`. The series are `container_cpu_cfs_throttled_periods_total` over `container_cpu_cfs_periods_total{container="api"}`, `bex_api_http_request_duration_seconds_{sum,count,bucket}` by `route` (`GET /metrics` is a route of it), and `bex_controlplane_reconcile_pass_seconds_{sum,count}`.

| Point | Measure | Before (2026-12-13, throttled / unthrottled) | After: all pods | After: worst pod | Bound | Holds |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | `api` throttled CFS periods | 5-minute samples: median 11.7%, p90 60%; one replica 84% over 3 h | 5-minute samples: median 0.13%, p90 0.55%, none at 5% | 0.64% (`6f8878db8d-8tj75`), worst 5-minute sample 1.9% | ≤ 5% per replica | **yes** |
| 3 | `/v1/agent-session-model-credentials` mean | 0.119 s / 0.069 s | 0.087 s (3,700 requests) | 0.119 s (`7788cb4c74-vw92c`) | ≤ 0.07 s | **no**: alike on both replicas, slower on both (below) |
| 3 | `/v1/agent-session-credentials` p95 | 0.849 s / 0.489 s | 0.495 s (858 requests) | 0.875 s (`7788cb4c74-vw92c`, 37 requests) | ≤ 0.5 s | **yes** for all pods together and 9 of 10 pods (below) |
| 3 | `GET /metrics` mean | 0.120 s / 0.012 s | 0.016 s (10,571 scrapes) | 0.025 s (`5475fc5f89-2m2wt`) | ≤ 0.015 s | **no**: alike on both replicas, larger answer (below) |
| 4 | App projection pass mean | 2.7 s / 0.85 s | 0.802 s (6,032 passes) | 1.024 s (`5475fc5f89-2m2wt`) | ≤ 1 s per replica | **9 of 10 pods**; one by 0.024 s (below) |

Per pair, busier pod first:

| Pair | Hours counted | Throttled | Model-credentials mean | Agent-session-credentials p95 | `GET /metrics` mean | Projection pass mean | CPU (cores) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `587474c5d7` | 1.6 | 0.16% / 0.07% | 0.070 / 0.064 s | 0.487 / 0.487 s | 0.006 / 0.004 s | 0.757 / 0.524 s | 0.085 / 0.058 |
| `6f8878db8d` | 6.3 / 6.0 | 0.64% / 0.05% | 0.075 / 0.064 s | 0.497 / 0.490 s | 0.015 / 0.007 s | 0.916 / 0.544 s | 0.126 / 0.063 |
| `5475fc5f89` | 6.2 | 0.38% / 0.09% | 0.105 / 0.089 s | 0.495 / 0.494 s | 0.025 / 0.023 s | 1.024 / 0.689 s | 0.118 / 0.089 |
| `fbcb755d` | 6.5 | 0.17% / 0.14% | 0.093 / 0.096 s | 0.498 / 0.492 s | 0.018 / 0.014 s | 0.998 / 0.692 s | 0.113 / 0.095 |
| `7788cb4c74` | 1.6 | 0.23% / 0.09% | 0.119 / 0.108 s | 0.875 / 0.487 s | 0.012 / 0.012 s | 0.992 / 0.704 s | 0.126 / 0.099 |

- **Model-credentials mean, a miss with its cause elsewhere:** throttling is gone, and the replicas answer alike, but both got slower as the day went on. The means were 0.064 to 0.075 s until 07:18Z, 0.089 to 0.105 s after it, and 0.108 to 0.119 s after 20:45Z. The profile shows this is not bex-api's CPU, since serving HTTP is about 1% of both profiles. The mint waits on bex-db's spend-ceiling query, which scans every recorded model request of the workspace that holds almost all of them, so its cost grows each day. [w22/m1130](../../done/m1130/README.md) owns that fix, with its own bound of 0.05 s.
- **Agent-session-credentials on `vw92c`:** 2 of its 37 requests in 1.6 hours took over 0.5 s. It is the busier replica, the same one t003 names, and too few requests to tell its tail apart from the upstreams the route calls. The other nine pods and all pods together keep 95% within 0.5 s.
- **`GET /metrics`, a miss with its cause in the answer's size:** the replicas answer it alike, about 6 µs a sample before and after. Each answer is larger now, though. Today's `vw92c` has served 89 distinct routes, against 29 for the before pair, so a scrape carries 2,900 to 4,900 samples instead of about 1,150. That is traffic, not throttling.
- **Projection pass on `5475fc5f89-2m2wt`:** 1.024 s. The busier pod of every pair runs the pass at 0.76 to 1.02 s and its sibling at 0.52 to 0.70 s, which is the same per-replica gap t003 names.
- **Point 2, not yet:** `BexPlatformContainerCPUThrottled` fired after the rollout only for `5f56b89dd7-vqnpt`, a pod of the old spec (`limits.cpu` 0.2) that drained until 23:38Z. That alert fired until 23:43Z and was pending until 23:47Z. No pod with the new limit had fired by 2026-12-15T00:12Z.
- **Gate now:** date gate 2026-12-20T23:00Z, seven days after the rollout. Then:
  1. t004 step 3: read `ALERTS{alertname="BexPlatformContainerCPUThrottled",pod=~"bex-api-.*"}` from 2026-12-13T23:47Z, after the old-spec pod's alert ended, to the gate. Record point 2 with its date. Re-read points 3 and 4 over the seven days with the method above, and say which misses the 24-hour table explains.
  2. t007: close the milestone against this record. The misses above have their causes named, and m1129 and m1130 own their fixes.

## Gate cleared, production unreadable, parked again (2026-12-21)

- **Affected:** w22/m1089 t004 step 3, then t007.
- **Source:** verified evidence, `/loopx w22` dispatch at 2026-12-21T04:18Z. Both parts of the parked gate hold. The newest production pin, `b30b6c89aab8` (`9d6e17e042`, 2026-12-21T00:03Z), carries `a0c8b6849a` (`git merge-base --is-ancestor a0c8b6849a b30b6c89aab8`), and 2026-12-20T23:00Z has passed.
- **New gate: this checkout cannot read production.** `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 at its Hetzner server listing. The Hetzner API answers `.env`'s `HCLOUD_TOKEN` with 401 `the token you have provided is invalid`, and `~/.kube/config` holds no context. Prometheus and Alertmanager are reachable only inside the cluster, Alertmanager's only receivers are email, and `api.bex.co/metrics` answers 404. It is the same gate as w10/m1179, m1181, m1182 and m1183 and w6/305: the 2026-12-18 incident rebuild (`24bac13c94`) rotated the credentials.
- **The rebuild may have cost point 2 part of its window.** The rebuild replaced the cluster on 2026-12-18. If it started Prometheus on a new volume, the rebuilt Prometheus holds nothing from 2026-12-13T23:47Z to the rebuild. This run could not check that. The pre-rebuild days are kept for at most 10 days (`retention: 10d` and `retentionSize: 7GB` in `deploy/gitops/base/prometheus.yaml`), so 2026-12-13T23:47Z ages out around 2026-12-23T23:47Z even if the volume survived. The rebuilt cluster runs the same limit: `lego/operator/config/api/deployment.yaml` still sets `limits.cpu: "1"` and `requests.cpu: 100m`, and Argo applies it from `main`. The rebuild's operator image, built from `8332ebf9be91`, also carries `a0c8b6849a`.
- **Decision:** none. The milestone's scope and definition of done are unchanged. Step 3 below reads a later seven days only if Prometheus lost the first ones, and the record must then say so.
- **Remaining gate (the user's, `/unblock w22`):** the production read credentials issued after the rebuild. Put a `HCLOUD_TOKEN` the Hetzner API accepts in this checkout's `.env` (mode 0600). If the rebuild replaced the `bex` SSH key or the control-plane host key, install that key and pin it as well (`~/.ssh/bex_cp_host_ed25519.pub` or a verified `BEX_SSH_KNOWN_HOSTS_FILE`).
- **Next, once `fetch-app-kubeconfig.sh` works:**
  1. Read the earliest sample the Prometheus holds (`prometheus_tsdb_lowest_timestamp_seconds`), and the start time and `limits.cpu` of every bex-api pod since the rebuild.
  2. t004 step 3: read `ALERTS{alertname="BexPlatformContainerCPUThrottled",pod=~"bex-api-.*"}` from 2026-12-13T23:47Z, or from the earliest sample held, to the read. Re-read points 3 and 4 over the same span with the method above. Record point 2 with the dates it covers.
  3. If Prometheus no longer holds the days before the rebuild, say so in the record, and count point 2 over the seven days from the rebuilt cluster's first bex-api pod with `limits.cpu: 1`, under the same limit and the same rule. If those seven days have not passed yet, park again until they have.
  4. t007: close the milestone against this record. The misses in the 24-hour table have their causes named, and m1129 and m1130 own their fixes.

## Production readable again, the days before the rebuild gone, parked to 2026-12-25 (2026-12-21, second run)

- **Affected:** w22/m1089 t004 step 3, then t007.
- **Source:** verified evidence, and the user's `/unblock` finding of 2026-12-21. The 401 recorded above was not the token. `.env`'s SSH key and known-hosts paths named files on another machine, and the 2026-12-18 rebuild replaced Hetzner's `bex` key. `.env` now names the new key. From this checkout, `bash scripts/ops/fetch-app-kubeconfig.sh` exited 0 at 2026-12-21T22:26Z with the control-plane host key pinned, and 20 nodes were Ready. That clears the gate above. The kubeconfig stayed outside the repository and was deleted after the read, and the one port-forward was stopped.
- **The rebuilt Prometheus does not hold the first window.** `prometheus_tsdb_lowest_timestamp_seconds` reads 2026-12-18T07:57:57Z. The rebuilt cluster's `prometheus-server` runs on a new volume (its PVC was 3 days 14 hours old), so 2026-12-13T23:47Z to the rebuild is gone, not about to age out. The 10 days in the record above is the base chart's figure. Production runs `--storage.tsdb.retention.time=30d` (`deploy/gitops/overlays/prod/kustomization.yaml`), so nothing read below ages out before 2027-01-17.
- **So point 2 counts from the rebuilt cluster, as step 3 of the record above says.** Its first bex-api pods, both of ReplicaSet `74576d66dc`, were created at 2026-12-18T09:13Z. Every one of the 61 bex-api pods since then ran `limits.cpu: 1` and `requests.cpu: 100m` (`kube_pod_container_resource_limits` and `_requests`), and today's Deployment still does, with `BEX_PPROF_ADDR=127.0.0.1:6060`. The seven days end 2026-12-25T09:13Z. The alert's rule group `bex` was loaded from 2026-12-18T07:58:50Z on.
- **Decision:** none new. Scope and definition of done are unchanged.

### t004 step 3 so far: 2026-12-18T09:13Z to 2026-12-21T22:45Z

- **Method:** as in the 24-hour table. Each pod's `increase(…[5m])` is summed at a 5-minute step, dropping each sample whose 5 minutes start within 15 minutes of the pod's `kube_pod_created` (`kube_pod_start_time` is missing for the pods created after 2026-12-21T07:10Z). 24 of the 61 pods lived long enough to count, 163 pod-hours in all. The rest came and went within rollouts.

| Point | Measure | Before (2026-12-13, throttled / unthrottled) | First 24 hours (2026-12-14) | Rebuilt cluster so far: all pods | Worst pod | Bound | Holds so far |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `api` throttled CFS periods | median 11.7%, p90 60% | median 0.13%, p90 0.55% | 1,954 samples: median 0.35%, p90 1.34%, highest 3.3%, none at 5% | 1.53% (`5bf6fd58b5-xz67d`) | ≤ 5% per replica | **yes** |
| 2 | `BexPlatformContainerCPUThrottled` for a bex-api pod | fired for 9 pods in 7 days | — | `ALERTS` holds no such alert for any pod. The rule's own expression, startup included, peaked at 18.3% for a bex-api pod (`7f54c56964-jwmsn`), against its 50% held for 30 minutes | — | none in 7 days | **yes** for 3 days 13.5 hours of 7 |
| 3 | `/v1/agent-session-model-credentials` mean | 0.119 s / 0.069 s | 0.087 s | 0.015 s (7,370 requests) | 0.019 s (`6964fd5ff9-67sdm`) | ≤ 0.07 s | **yes**, every pod |
| 3 | `/v1/agent-session-credentials` p95 | 0.849 s / 0.489 s | 0.495 s | 0.953 s (21,187 requests) | 0.973 s (`75ffcc9bbb-bf6vl`) | ≤ 0.5 s | **no**: alike on every pod, the wait is GitHub's (below) |
| 3 | `GET /metrics` mean | 0.120 s / 0.012 s | 0.016 s | 0.008 s (38,837 scrapes) | 0.018 s (`6b475db57d-4c7vp`) | ≤ 0.015 s | **yes** for all pods together; 3 of 24 pods over (below) |
| 4 | App projection pass mean | 2.7 s / 0.85 s | 0.802 s | 0.640 s (23,844 passes) | 0.904 s (`6cf68d5bd-5vnb9`) | ≤ 1 s per replica | **yes**, every pod |

- **Model-credentials mean, now within its bound:** every request counted ran on an image carrying `b495df8daa` ([w22/m1130](../../done/m1130/README.md)), which production runs since 2026-12-20T00:37Z. No counted pod served the route before 2026-12-20T06:39Z.
- **Agent-session-credentials p95, a miss with its cause outside bex-api:** each of the 14 pods that served the route reads 0.85 to 0.97 s, throttled in at most 1.5% of its periods. 49% of requests answer within 0.5 s and 99.7% within 1 s. Each request mints a new GitHub installation token (`Minter.Mint` → `MintSessionInstallationToken`, `lego/backend/internal/github/client.go:269`, a `POST` to GitHub's access-token endpoint). The model-credentials route answers 99.8% within 0.1 s on the same pods. It runs the same signed envelope, nonce claim and session read, but calls no GitHub. The other GitHub mint route, `/v1/agent-session-github-read-credentials`, has the same shape: 42% within 0.5 s and 99.8% within 1 s (653 requests). On 2026-12-14, 95% of the route's requests answered within 0.5 s. The GitHub round trip from the rebuilt cluster is therefore slower than from the old one. This run did not time that round trip directly. The route also carries about 7,800 requests a day now, against 858.
- **`GET /metrics` on three pods:** `6b475db57d-4c7vp` (0.018 s), `6964fd5ff9-67sdm` (0.018 s) and `569fd49fd6-n7nfn` (0.016 s) are each the busier pod of their pair. Each was throttled in at most 1.44% of its periods. This is the per-replica gap t003 names.
- **t003's gap survives w22/m1129, at a fifth of the CPU or less:** pods now use 0.008 to 0.026 cores, against 0.058 to 0.126 in the first 24 hours, before [w22/m1129](../../done/m1129/README.md). Seven pairs counted more than six hours. In five of them, one pod used about twice its sibling's CPU (0.020 to 0.026 against 0.010 to 0.012 cores) and ran the projection pass slower (0.76 to 0.90 s against 0.45 to 0.61 s). In the other two, `7b55d69c48` and `7966b8484b`, the pods matched.
- **Gate now:** date gate: 2026-12-25T09:13Z. Then:
  1. t004 step 3: read `ALERTS{alertname="BexPlatformContainerCPUThrottled",pod=~"bex-api-.*"}` and the rule's expression for bex-api pods from 2026-12-18T09:13Z to 2026-12-25T09:13Z. Re-read points 1, 3 and 4 over the same seven days with the method above, and record point 2 with those dates.
  2. If the agent-session-credentials p95 still misses, file the GitHub round trip of each mint as its own w22 note before closing: the rebuilt cluster's route to GitHub, or the reuse of a session's token within its hour. Name the misses that remain against the causes above.
  3. t007: close the milestone against this record.

## Gate cleared, seven days read, closed (2026-12-25)

- **Unblock (verified evidence, `/pm unblock w22/m1089`):** the date gate 2026-12-25T09:13Z had passed when this was checked at 09:13:39Z. Production's newest pin, `46118435a76a` (`5f3c450fdf`, 2026-12-25T07:51Z), carries `a0c8b6849a`. Both `bex-system/bex-api` pods run its `bex-operator` digest (`1ae91fafe273…`) with `limits.cpu: 1`, `requests.cpu: 100m` and `BEX_PPROF_ADDR=127.0.0.1:6060`. `bash scripts/ops/fetch-app-kubeconfig.sh` exited 0 with the control-plane host key pinned, and 20 nodes were Ready. Prometheus still holds samples from 2026-12-18T07:57:57Z, so it kept its volume. The kubeconfig stayed outside the repository and was deleted after the read, and the one port-forward was stopped.
- **Window:** 2026-12-18T09:13Z, when the rebuilt cluster's first bex-api pods were created, to 2026-12-25T09:13Z.
- **Pins and pods:** 145 bex-api pods ran in the window, and every one ran `limits.cpu: 1` and `requests.cpu: 100m` throughout (the lowest and highest of `kube_pod_container_resource_limits` and `_requests`). One of them, `77fb6fb4df-7lqzv`, never reported a container. The rest ran 20 images, and all 20 carry `a0c8b6849a`:
  - the rebuild's `8332ebf9be91` (`82f2faa1c369…`), until 2026-12-20T00:43Z;
  - then each of the 19 pins from `dbce7dcd7a03` (2026-12-20T00:37Z) to `46118435a76a` (2026-12-25T07:51Z).
- **Which pods count:** 51 pods of 26 ReplicaSets lived past their first 15 minutes, 322.8 pod-hours in all. Each of the 20 images has at least one of them. The other 94 pods came and went within rollouts.
- **Method:** as in the 24-hour table, counting from each pod's `kube_pod_created`. Prometheus restarted three times on 2026-12-21 (05:20Z, 06:27Z, 07:33Z) and lost no minute. `up{job="prometheus"}`, the `api` container's CFS series and bex-api's own scrape each have a sample in every minute of the seven days.

| Point | Measure | Before (2026-12-13, throttled / unthrottled) | First 24 hours (2026-12-14) | Seven days on the rebuilt cluster: all pods | Worst pod | Bound | Holds |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `api` throttled CFS periods | median 11.7%, p90 60% | median 0.13%, p90 0.55% | 3,873 samples: median 0.42%, p90 1.34%, one at 5.06% and none other at 5% | 1.80% (`6559967998-rr7qf`) | ≤ 5% per replica | **yes**, every pod |
| 2 | `BexPlatformContainerCPUThrottled` for a bex-api pod | fired for 9 pods in 7 days | — | none. The rule's expression peaked at 34.3% for one minute (below) | — | none in 7 days | **yes**, 2026-12-18T09:13Z to 2026-12-25T09:13Z |
| 3 | `/v1/agent-session-model-credentials` mean | 0.119 s / 0.069 s | 0.087 s | 0.016 s (24,497 requests) | 0.029 s (`57499cb559-mtkv7`) | ≤ 0.07 s | **yes**, every pod |
| 3 | `/v1/agent-session-credentials` p95 | 0.849 s / 0.489 s | 0.495 s | 0.958 s (31,315 requests) | 0.973 s (`5489645c85-mkcgg`) | ≤ 0.5 s | **no**: alike on every pod, the wait is GitHub's ([w22/133](../../blocked/133.md)) |
| 3 | `GET /metrics` mean | 0.120 s / 0.012 s | 0.016 s | 0.0158 s (77,193 scrapes) | 0.056 s (`6559967998-rr7qf`) | ≤ 0.015 s | **no**: 27 of 51 pods; larger answers, and the busier pod of a pair ([w22/134](../../blocked/134.md)) |
| 4 | App projection pass mean | 2.7 s / 0.85 s | 0.802 s | 0.707 s (58,054 passes) | 1.028 s (`8474674b77-gfjhf`) | ≤ 1 s per replica | **48 of 50 pods**; both pods over are the busier pod of their pair ([w22/134](../../blocked/134.md)) |

- **Point 1:** the one 5-minute sample at 5% or more is `57499cb559-mtkv7`'s 5.06%, from 2026-12-25T03:53Z, 40 minutes after the pod was created. Over its 4.4 counted hours that pod was throttled in 1.14% of its periods.
- **Point 2, held for seven days:**
  - `ALERTS` and `ALERTS_FOR_STATE` hold no `BexPlatformContainerCPUThrottled` series in the window, pending or firing, for any pod.
  - Alerting was live: `ALERTS` holds 143 firing and 392 pending series of other alerts over the same days.
  - Rule group `bex` was loaded with health `ok`, the rule unchanged (`for: 30m`), and ran every minute: about 10,077 iterations against 10,080 minutes, none missed and no evaluation failed.
  - Evaluated every minute for every bex-api pod, the rule's expression peaked at 34.3% for one minute. That was `55d8dc4c55-8256p` at 2026-12-24T10:58Z, 15 seconds after it was created. No other minute passed 25%, so no pod came near 50% held for 30 minutes. The next highest peak is the 18.3% the 2026-12-21 record found (`7f54c56964-jwmsn`).
- **`/v1/agent-session-credentials`, a miss with its cause outside bex-api:** each of the 38 pods that served it reads 0.85 to 0.97 s at p95. 43.8% of requests answer within 0.5 s and 99.7% within 1 s. Each request mints a new GitHub installation token. `/v1/agent-session-github-read-credentials` also mints one, and reads the same (p95 0.961 s). `/v1/agent-session-model-credentials` makes the same checks and calls no GitHub; it answers at a p95 of 0.031 s on the same pods. Filed as [w22/133](../../blocked/133.md), as the 2026-12-21 record said.
- **`GET /metrics`, a miss with two causes, neither of them throttling:**
  - **Larger answers.** A scrape carried 700 to 1,150 samples until 2026-12-20T07:41Z, and 2,000 to 9,300 since. Today's `78bb95cdcb-x9mfl` exposes 5,885 series. Most are 16-bucket histograms, one per MCP tool (1,568 bucket series), HTTP route (1,488) and GraphQL operation (1,120) the pod has served. At 2.5 to 3.5 µs a sample, a lighter pod answers 9,000 samples in about 0.024 s. The unthrottled replica spent about 6 µs a sample before, so the cost of a sample has halved. The 0.015 s bound was set for an answer of about 1,150 samples.
  - **The busier pod of a pair** spends 5.0 to 12.8 µs a sample, against 2.7 to 4.9 µs for its sibling, on answers of the same size. That is t003's gap, which outlived [w22/m1129](../m1129/README.md) (below).
- **Projection pass on two pods:** `8474674b77-gfjhf` (1.028 s) and `5895f795f4-lkfhh` (1.010 s), each the busier pod of its pair. Every other pod is within 1 s.
- **t003's gap, filed:** in 17 of the 25 counted pairs, one pod used 1.9 to 2.6 times its sibling's CPU, spent about twice its time on each `/metrics` sample and ran the projection pass slower. The other 8 pairs matched. t003 put most of both replicas' CPU in the namespace reconciler's pass, and w22/m1129 cut that pass, so w22/m1129 no longer owns this gap. Filed as [w22/134](../../blocked/134.md), with the evidence and t003's lead: the API server each replica's connection reaches.
- **Decision:** none new. Scope and definition of done are unchanged. The milestone closes against this record, as the 2026-12-14 and 2026-12-21 records planned. Its change, the limit, holds (points 1 and 2). Each miss left in points 3 and 4 has its cause named outside the limit, and its own item.

### Closeout (t007)

1. **Holds:** every bex-api pod was throttled in at most 1.80% of its periods over the seven days (worst 5-minute sample 5.06%), and in at most 0.64% in the first 24 hours.
2. **Holds:** no `BexPlatformContainerCPUThrottled` for a bex-api pod from 2026-12-18T09:13Z to 2026-12-25T09:13Z, seven days all under `limits.cpu: 1`. The first seven days after the 2026-12-13 deploy were lost with the old Prometheus volume (the 2026-12-21 records).
3. **Partly:**
   - The model-credentials mean holds on every pod (0.016 s).
   - The agent-session-credentials p95 misses alike on every pod, at 0.958 s. The wait is GitHub's token mint ([w22/133](../../blocked/133.md)).
   - `GET /metrics` misses at 0.0158 s for all pods together. Its answers are 2 to 8 times the size, and the busier pod of each unequal pair is slower ([w22/134](../../blocked/134.md)).
   - Neither miss is throttling.
4. **48 of 50 pods:** 0.707 s for all pods together. The two over 1 s, by 0.010 and 0.028 s, are the busier pods of their pairs ([w22/134](../../blocked/134.md)).
5. **Holds:** pprof listens on `127.0.0.1:6060` only, and production runs it there. `TestLoadConfigPprofAddr` and `TestThePublicListenerServesNoPprof` (`lego/backend/cmd/api/pprof_test.go`) fail on any other address or on a pprof path on the API mux. t003's profile names the busier replica's work. The fixes beyond the limit have their own items: [w22/m1129](../m1129/README.md), [w22/m1130](../m1130/README.md), [w22/133](../../blocked/133.md) and [w22/134](../../blocked/134.md).
6. **Holds:** the tables are above.
