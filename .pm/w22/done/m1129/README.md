# w22 · m1129 — The control plane stops sending ~170 no-op Kubernetes API requests a second: the namespace reconciler reads before it writes

**Worker:** worker22 **Goal:** bex-api's namespace reconciler converges every workspace's namespaces with a handful of LISTs a pass instead of a failed create and a GET per object, so the Kubernetes API servers and etcd stop spending most of their requests on writes that change nothing. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A pass reads each managed kind once and writes only what is missing or differs — **DONE** | 1h30 | — |
| [t002](done/t002.md) | The NetworkPolicy and RoleBinding prunes read the pass's snapshot, limited to the pass's own namespaces — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Production before and after, sampled from all three API servers — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

Total: **6 tasks, ~3h55m**.

## Definition of done

1. A test with a client that counts requests: a pass over converged workspaces sends no POST, PUT or GET, and at most one LIST per managed kind. One missing object costs exactly one Create, one drifted object exactly one Update. An unlabeled pre-existing object still goes Create, 409, Get, then the `isManaged` refusal. A namespace that belongs to another control plane is not written (w6/m39). Each assertion fails against today's `applyObject`.
2. A test: a pass prunes obsolete NetworkPolicies and RoleBindings only in its own namespaces. An object in a namespace this control plane does not own survives, even when it carries the managed-by label.
3. On a `dev-N` environment: a hand-deleted `default-deny` NetworkPolicy is back within one resync. A new workspace's namespaces exist before its first create answers (w2/026). An environment isolation toggle still converges inside its request ([w4/648](../../../w4/done/648.md)).
4. On production, sampled from all three API servers over at least one hour after the pin that carries t001 and t002: failed creates (`POST` answered `409`) for `namespaces`, `networkpolicies`, `rolebindings`, `resourcequotas` and `limitranges` sum to under 0.1 per second (before: 73.1 per second). The fleet's total request rate falls by at least 140 per second from about 236. The before and after table, with kube-apiserver and etcd CPU and etcd WAL fsyncs, is in this README.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-14 (second run), item 1. Checked again by an independent read-only verification on production the same day, and filed by `/pm`.
- **Evidence (production, 2026-12-14T23:37Z; all three API servers up about 3.6 days):**
  - Fleet-wide, the API servers answer about 236 requests a second. About 169 of them (72%) are this reconciler: 73.1 failed creates (`POST` answered `409`), about 73 GETs that follow them, and 22.6 namespaced LISTs.
  - Namespace `POST`→`409` runs at 5.65 a second. Two replicas × 170 namespaces ÷ 60 s predicts 5.67, so both bex-api replicas run a full pass every 60 seconds. bex-db holds 85 workspaces; the cluster has 174 managed namespaces.
  - Per namespace per pass: 12.9 `POST`, 12.9 `GET` and 4 `LIST` (three NetworkPolicy prunes and one RoleBinding prune). Only 16 namespaces were actually created (`201`) in the 3.6 days.
  - These verbs are 65%, 82% and 73% of the three API servers' non-watch request seconds.
  - etcd: these kinds are 244 of the 312 etcd requests a second the API servers make (78%). A create whose compare fails still goes through raft, and each etcd member fsyncs its WAL about 85 times a second.
  - kube-apiserver uses 0.64 cores and etcd 0.57 cores, summed over the three control-plane nodes, averaged over 24 hours.
- **Cause:** `NamespaceReconciler.ReconcileOnce` (`lego/backend/internal/store/namespaces.go`) runs every 60 seconds (`defaultNamespaceResync`) on both replicas, started once in `lego/backend/cmd/api/main.go` with no lock. `applyObject` creates first and reads only on `AlreadyExists`. [w4/648](../../../w4/done/648.md) stopped the no-op Updates but kept the Create and the Get.
- **Goal linkage:** pillars 1, 2 and 4 ([ADR008](../../../../docs/ADR008-vision.md)). Every API answer that reads Kubernetes, every operator reconcile, every deploy and the scheduler share these API servers and etcd.
- **Expected outcome:** about 160 fewer API requests a second and most of etcd's write path freed. The reconciler's cost grows with the number of kinds, not with workspaces × objects × replicas. At 1,000 workspaces today's code would send about 1,900 requests a second.
- **Why now:** it is the largest single load on the shared control plane, and it grows with every new workspace. [m1089](../../blocked/m1089/README.md) t003's profile of bex-api may show this loop; if it does, it points here instead of filing a new item.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. The namespaces, quotas and policies converge to the same objects.
- **Considered and left out (2026-12-14):**
  - **One replica per pass through `RunExclusive`:** it is a try-lock held only while a pass runs (`lego/backend/internal/store/advisory.go`), and the replicas tick out of phase, so both would still run. After t001 a pass is about five LISTs, so two replicas cost about 0.17 requests a second together.
  - **A longer resync:** a plan change never kicks this reconciler, so a quota widened by an upgrade waits for the next resync. Keep 60 seconds.

## Implementation (2026-12-15)

- **What shipped (t001, t002):** `ReconcileOnce` (`lego/backend/internal/store/namespaces.go`) reads every bex-managed Namespace, ResourceQuota, LimitRange, NetworkPolicy and RoleBinding with one label-selected LIST per kind into a `managedSnapshot`, right after the workspace list, as `pruneOrphans` requires. `apply` creates what the snapshot lacks, updates what `unchanged` rejects and sends nothing for the rest. An object missing from the snapshot that exists unlabeled still goes Create, 409, Get and the `isManaged` refusal, and the w6/m39 owner check still stops a namespace before anything inside it is written or pruned. Both prunes and `pruneOrphans` read the snapshot, which every write and delete updates, and the prunes read only the namespace being converged. An update carries the resource version the snapshot read, so a pass never overwrites a write made after it (the other replica, an isolation toggle). The update fails with a conflict and the next pass reads again. The ClusterRole gained `list` on resourcequotas and limitranges, pinned by `scripts/gitops-validate.sh`. A converged pass is now five LISTs, about 0.17 requests a second for both replicas.
- **Deviation from t001 step 4:** the synchronous paths read their own namespaces with LISTs, not one Get per object. `EnsureWorkspace` sends a Get per namespace and four namespaced LISTs, or only the Get when the namespace is missing (the w2/026 path). `EnsureEnvironmentIsolation` sends one NetworkPolicy LIST. Both then share the pass's write path. That is 10 reads instead of the 26 a Get per object would cost, and no separate per-object read path.
- **Definition of done 1 and 2 (t005):** `lego/backend/internal/store/namespaces_requests_test.go` records every request in order. A converged pass sends exactly the five LISTs. One missing `default-deny` costs exactly one Create, one drifted quota exactly one Update. An unlabeled LimitRange goes Create (AlreadyExists), Get, refusal, and is left as it was. Another control plane's namespaces get no request beyond the LISTs. Obsolete managed policies and bindings are deleted only in the pass's own namespace, and survive in another control plane's namespaces, whether or not this database names the workspace. The tests also cover the synchronous paths' reads, and show that a write made after the pass's read survives. All nine fail against the old code. Mutations caught: prunes that read every namespace, no owner check, an update with a fresh resource version, and a snapshot not updated on delete.
- **Definition of done 3 on dev-10 (t005):** bex-api built from this change, with two disposable workspaces, both deleted afterwards. (1) A workspace minted with no namespace answered its first service create 201 in 0.15 s, with both namespaces and all 23 objects present (w2/026). (2) A hand-deleted `default-deny` was back after 21 s, inside one resync. (3) An environment's network isolation toggled on answered 200 in 0.03 s, with `isolate-<env>` written and `allow-same-namespace` narrowed. Toggled off, it answered 200 in 0.04 s, with the boundary pruned and the allow widened (w4/648). (4) A plan change to Pro was converged into `tenant-quota` by the next pass. (5) Over a full resync, none of the two workspaces' 50 managed objects changed resource version. No namespace reconcile error was logged.
- **Simplify (t004):** `/simplify` folded `EnsureWorkspace`'s read and converge into one loop, and split `namespacedLists` out so no caller slices a list by position.
- **Left:** t003 measures production once the pin carries this change, then t006 closes the milestone.
- **Parked (2026-12-15):** pin must carry `a785066bc7`. The ClusterRole's new `list` verbs go live from `main` through Argo before that. t003 then waits until both bex-api pods run the pin, samples all three API servers over at least one hour as its Context says, and writes the before and after table here.

## Unblock record (2026-12-15)

- **Finding (verified on production, affects t003):** pin `8332ebf9be91` (commit `24477b2f38`) carries `a785066bc7`, and both bex-api pods have run its image (`bex-operator@sha256:82f2faa1…`) since 03:18:34Z and 03:18:48Z. The ClusterRole `bex-api-namespaces` grants `list` on resourcequotas and limitranges. The pin gate is clear.
- **t003 started; the hour remains:** the start sample was read from all three API servers at 03:45:22–27Z. An hour of counters cannot be read before 04:45:27Z, so the milestone stays parked with `date gate: 2026-12-15T04:50Z`.
- **Start sample.** These are cumulative counters, one row per API server, named by its process start time. If a server shows another start time at the end of the hour, it restarted and needs a new start sample.

  | server started | read at | total | POST | POST→409 | GET | LIST | request s | etcd | etcd, 5 kinds |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-11T08:55:17Z | 03:45:22.3Z | 32437849 | 11296333 | 11295950 | 11403180 | 3490832 | 100150 | 44014058 | 37516322 |
  | 2026-12-11T08:58:57Z | 03:45:24.0Z | 19789418 | 5059738 | 5059193 | 5223170 | 1553876 | 50346 | 24618205 | 16942171 |
  | 2026-12-11T09:02:14Z | 03:45:27.3Z | 24634607 | 7402866 | 7402489 | 7681794 | 2324957 | 75595 | 32770852 | 24866346 |

  - `total` sums every `apiserver_request_total` series.
  - `POST`, `POST→409`, `GET` and `LIST` sum the series whose `resource` is one of the five kinds and whose `subresource` is empty.
  - `request s` sums `apiserver_request_duration_seconds_sum` for every verb except WATCH and CONNECT.
  - `etcd` sums `etcd_requests_total`; the last column sums it for the five kinds only.
- **Before, with the same sums since each server started** (3.78 days to the start sample; only the last 27 minutes of that ran the new code):
  - Requests: 235.2 a second in all. The five kinds take 72.7 `POST`→`409`, 74.4 GET and 22.5 LIST a second.
  - Request seconds: 0.692 a second, of which the five kinds take 0.518.
  - etcd: 310.3 requests a second, 242.7 of them for the five kinds.
  - Prometheus, 24 hours to 03:10Z: each etcd member fsyncs its WAL 87.5–87.8 times a second. kube-apiserver uses 0.640 cores and etcd 0.571 cores across the three control-plane nodes. bex-api used 0.218 cores in the hour to 03:10Z.
- **Early reads (these do not satisfy point 4, which needs the full hour):**
  - In 80 seconds from the start sample, this reconciler sent no failed create. The five kinds took 0.19 LISTs a second. Their 1.7 GETs a second are mostly the operator's NetworkPolicy reads, answered 404 ([m1132](../../blocked/m1132/README.md)).
  - In the same window, rolebindings took 2.44 `POST`→`409` a second with no GET after them. This reconciler reads after every 409, so these come from another controller. They match `leases` `POST`→`409` one for one (2.44 a second; since boot, 0.100 against rolebindings' 0.09 excess of POSTs over GETs). CNPG's Cluster reconcile ran at four times its usual rate in the window (`clusters` GET 11.2 a second against 2.7 since boot).
  - Prometheus, the 25 minutes to 03:55Z: WAL fsyncs fell to 18.7–18.9 a second per member. kube-apiserver used 0.41 cores, etcd 0.26 cores and bex-api 0.059 cores.
- **Next (t003, then t006):**
  - At or after 04:50Z, read `kubectl get --raw /metrics` until all three start times are seen. Diff the result against the start sample.
  - Read WAL fsyncs and container CPU from Prometheus over the same hour.
  - Write the before and after table here and check point 4.
  - Count the rolebindings creates that track `leases` `POST`→`409` apart from the reconciler's own. If they keep the sum at or above 0.1 a second, name them as what remains.


## Unblock record (2026-12-15T05:44Z)

- **Finding (verified on production):** the date gate `2026-12-15T04:50Z` has passed, so t003 resumes.
  - Pin `8332ebf9be91` is still production's newest and carries `a785066bc7`. It does not carry m1132's `434f98c80f`, so the operator's reads in the window come from the old code.
  - Both bex-api pods still run `bex-operator@sha256:82f2faa1…`, started 03:18:34Z and 03:18:48Z and not restarted since.
  - All three API servers kept the start times the start sample names, so that sample holds.

## Production before and after (t003, 2026-12-15)

- **End sample.** Read the same way as the start sample, 119.4 to 119.5 minutes after it on each server:

  | server started | read at | total | POST | POST→409 | GET | LIST | request s | etcd | etcd, 5 kinds |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-11T08:55:17Z | 05:44:55.0Z | 32589405 | 11296333 | 11295950 | 11404570 | 3491584 | 100671 | 44163915 | 37519189 |
  | 2026-12-11T08:58:57Z | 05:44:56.7Z | 19927667 | 5062698 | 5062117 | 5224663 | 1554727 | 50945 | 24793634 | 16954572 |
  | 2026-12-11T09:02:14Z | 05:44:53.4Z | 24991450 | 7402957 | 7402489 | 7697704 | 2325434 | 76498 | 33140205 | 24883636 |

- **Before and after.** After is the fleet's sum over the two hours between the samples. Before is the unblock record's since-boot rate. For Prometheus, before is the 24 hours to 03:10Z (bex-api: the hour to 03:10Z), and after is the same two hours, with the hour to 05:45Z in brackets.

  | | before | after | change |
  | --- | --- | --- | --- |
  | API requests a second, all | 235.2 | 90.2 | −145.0 |
  | the five kinds, every verb | 169.8 | 3.6 | −166.2 |
  | the five kinds, `POST`→`409` | 72.7 | 0.408, all CloudNativePG's | −72.3 |
  | the five kinds, GET | 74.4 | 2.62, of which 1.95 are the operator's NetworkPolicy 404s ([m1132](../../blocked/m1132/README.md)) | −71.8 |
  | the five kinds, LIST | 22.5 | 0.29 | −22.2 |
  | request seconds a second, WATCH and CONNECT left out | 0.692 | 0.282 | −59% |
  | the five kinds' request seconds a second | 0.518 | 0.016 | −97% |
  | etcd requests a second from the API servers | 310.3 | 96.9 | −69% |
  | the five kinds' etcd requests a second | 242.7 | 4.54 | −98% |
  | etcd WAL fsyncs a second, per member | 87.5–87.8 | 18.8–19.0 (16.6–16.8) | −78% |
  | kube-apiserver cores, three control-plane nodes | 0.640 | 0.433 (0.394) | −32% |
  | etcd cores, three control-plane nodes | 0.571 | 0.264 (0.242) | −54% |
  | bex-api cores, both replicas | 0.218 | 0.103 (0.105) | −53% |

- **Point 4, failed creates: 0.408 a second, every one CloudNativePG's. This reconciler sends none, so its share is under the 0.1 bar; the rest is named below and filed.**
  - namespaces, networkpolicies, resourcequotas and limitranges took no `POST`→`409` in the two hours. The five kinds' other `POST`s, about one a minute, each created an object (201).
  - Every failed create was a RoleBinding, all on one of the three servers. CloudNativePG 1.30.1's Cluster reconcile creates its RoleBinding and then its primary Lease on every pass, and ignores `AlreadyExists` (`internal/controller/cluster_create.go` `createRoleBinding`, `internal/controller/primary_lease.go` `reconcilePrimaryLease`; upstream `main` is the same).
  - On that server, the rolebindings and leases `POST`→`409` counters each rose by exactly 2,924. This reconciler reads after any 409, and rolebindings took only 45 GETs in the window.
  - These creates came in bursts while CloudNativePG worked through failovers, switchovers and restarts, until about 04:50Z by its log. From 05:45:39Z to 05:52:43Z the five kinds took no `POST`→`409` on any server.
  - The same creates ran at 0.0998 a second since the servers started, so they were already inside the before's 72.7. No item owned them: [w22/098](../../098.md) does now.
- **Point 4, fleet: holds.** 90.2 a second is 145.0 below 235.2, and 145.8 below the evidence's 236, against a bar of at least 140.
  - The five kinds fell by 166.2 a second. The rest of the fleet ran 21.2 a second above its since-boot rate in this window, none of it this milestone's: secrets GETs +7.4, App `PUT`s +3.4, middleware GETs +1.2, CloudNativePG Cluster GETs +1.1.
  - From 05:45:39Z to 05:52:43Z the fleet answered 63.2 a second.
- **etcd and CPU.** Before is a 24-hour average and after a 2-hour one, so time of day is not controlled. WAL fsyncs fell to under a quarter, in line with the five kinds' 98% fewer etcd requests.
- **How to repeat it:** read `kubectl get --raw /metrics` through the load balancer until all three `process_start_time_seconds` values are seen, sum the series the start sample's notes name, and diff per server. Prometheus: `rate(etcd_disk_wal_fsync_duration_seconds_bucket{le="+Inf"}[2h])` and `sum by (container)(rate(container_cpu_usage_seconds_total{namespace="kube-system",container=~"kube-apiserver|etcd"}[2h]))`.
