# w22 · m1132 — The operator stops reading Traefik middlewares, and a build-namespace NetworkPolicy that no longer exists, from the API server on every App pass

**Worker:** worker22 **Goal:** the operator serves its unstructured reads from the informer cache wherever its ClusterRole may list the kind, and stops sweeping for a legacy object production no longer has, so most of its 404s and middleware reads leave the API server. **Status:** blocked (t001, t002, t004, t005 done in `434f98c80f`; production's operator has run it again since pin `dbce7dcd7a03` (2026-12-20T00:37Z), after the 2026-12-18 rebuild put it back on an older image and voided t003's 2026-12-15 start sample; production is readable again, and t003 took a new start sample at 2026-12-21T23:00Z and waits until 2026-12-22T23:01Z for its end sample; see the 2026-12-21 records below)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Unstructured reads come from the manager's cache, with `ObjectStore` and every kind the operator may not list left uncached — **DONE** | 1h15 | — |
| [t002](done/t002.md) | The legacy build-namespace execution-egress sweep stops reading a policy no App has — **DONE** | 30m | — |
| [t003](t003.md) | Production before and after: the operator's reads by resource, its 404s and its memory | 30m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 40m | t003 |
| [t006](t006.md) | Closeout | 10m | t005 |

Total: **6 tasks, ~3h20m**.

## Definition of done

1. A test with a cached client: `deleteOptionalObject` for an absent Middleware and `upsertOwned` for a present one send no GET to the API server. A Database reconcile still reads its barman `ObjectStore` directly and completes without permission to list ObjectStores.
2. A test: an App pass sends no read for the build namespace's execution-egress NetworkPolicy when the App has none.
3. On production, over 24 hours after the pin that carries t001 and t002, on the API server the operator is connected to: the operator's middleware GETs and LISTs together are under 0.1 per second (before: 5.1 GETs and 0.73 LISTs a second), its GETs answered 404 are at most 0.5 per second (before: 4.46), and its resident memory stays under 200 MiB (limit 256 MiB; before 128 to 132 MiB). The remaining reads by resource are in this README, tenant Secrets listed and unchanged.

## Implementation (2026-12-15)

- **t001:** the operator's manager builds its client from `ManagerClientOptions()` (`lego/operator/internal/controller/manager_client.go`), so its unstructured Gets and Lists read the informer cache. Middleware, Certificate, Challenge, Backup, ScheduledBackup and Pooler get informers the first time they are read; the CNPG Cluster, Database, Publication and Subscription reuse the ones the Database controller's `Owns` already runs. Barman's `ObjectStore`, which the ClusterRole may get but not list, stays direct (`uncachedUnstructuredKinds`), and a test fails any new kind that is neither listable nor named there. A `CreateOrUpdate` that meets `AlreadyExists` after a stale cached read now returns a Conflict, which every failure path retries without recording. The kind table is in [t001](done/t001.md).
- **t002:** the per-pass sweep for the build namespace's `bld-<app>-execution-egress` NetworkPolicy is removed; the App finalizer still deletes an owned one. Production and the shared local cluster hold none. Why removal and not once per App is in [t002](done/t002.md).
- **What t003 should see:** the middleware GETs and LISTs leave the API server, and so do the build-namespace NetworkPolicy 404s and the Certificate reads. The 404s left are mostly tenant Secrets, which stay uncached by design. The new informers hold about 540 objects, so memory should stay well under the 200 MiB bar.
- **A fresh before, operator side** (`rest_client_requests_total` read twice through a port-forward, 2026-12-15T04:30:24Z to 04:35:22Z, pin `8332ebf9be91`, which has none of this milestone): 22.7 GETs answered 200 and 7.96 answered 404 a second, 1.6 PUTs, resident memory 114 to 120 MiB. The 404 rate is up from 4.46 when the milestone was filed, so t003 splits the after sample by resource before it judges point 3.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-14 (second run), item 4. Reshaped by an independent read-only verification on production the same day, and filed by `/pm`.
- **Evidence (production, 2026-12-14):**
  - The operator's `rest_client_requests_total` over its 10,536-second uptime: GET answered 200 at 15.3 a second, GET answered 404 at 4.76, PUT at 0.85. All of it goes over one connection to one API server, so that server's `apiserver_request_total` splits it by resource.
  - Of about 18.8 GETs a second: tenant Secrets about 9.5 (uncached by design, see below), Traefik middlewares 5.1 (2.59 found and 2.53 not found, about 3.5 and 3.4 per App pass at 0.74 passes a second), build-namespace NetworkPolicy 1.46 (all not found), Certificates 0.18. A middleware LIST adds 0.73 a second.
  - Of 4.46 not-found GETs a second: middlewares 2.53, the build-namespace NetworkPolicy 1.46, Secrets 0.27, Certificates 0.10.
  - **Cause 1:** `upsertOwned`, `deleteOwned` and `deleteOptionalObject` (`lego/operator/internal/controller/database_controller.go`) read `unstructured.Unstructured`. controller-runtime serves unstructured reads from cache only when the manager's client sets `Cache.Unstructured`, and `lego/operator/cmd/manager/main.go` does not. [w7/m84](../../../w7/done/m84/README.md) recorded this in `deleteOptionalObject`'s comment ("the request count is unchanged") and did not decide against caching.
  - **Cause 2:** `reconcileExecutionNetworkPolicy` (`lego/operator/internal/controller/app_controller.go`) sweeps a legacy per-App execution-egress NetworkPolicy from the build namespace on every pass, through the uncached build-plane client. Pre-deploy Jobs moved into the App's own namespace (ADR043 D8), and production holds none of these policies.
- **In context:** the API servers answer about 225 requests a second. bex-api's namespace reconciler is about 162 of them ([m1129](../../done/m1129/README.md)); the operator is 19.6 (8.7%), and this milestone removes about 7.5 of those. Once m1129 lands, the operator is about a third of what remains.
- **Permissions (checked with `kubectl auth can-i` as the operator's service account):** it may list and watch, cluster-wide, Traefik middlewares, CloudNativePG clusters, backups, scheduled backups, poolers and databases, certificates and challenges. It may not list or watch barman `ObjectStore`, which `database_controller.go` reads with `r.Get`: a cached read of it would wait for an informer that can never sync and hang that Database worker, since reconciles have no deadline. New informers would start for Middleware (151 objects), Certificate (34), Backup (340), ScheduledBackup (10) and Challenge (1).
- **Goal linkage:** pillars 2 and 4 ([ADR008](../../../../docs/ADR008-vision.md)): the operator's load shares the API servers every deploy and every App status read go through.
- **Expected outcome:** about 7.5 fewer operator requests a second, and almost no not-found reads.
- **Why now:** after [m1129](../../done/m1129/README.md), the operator is the largest remaining avoidable load on the API servers, and the fix follows a pattern the repository already uses in `lego/operator/cmd/drain-guard/main.go` and `lego/operator/cmd/node-fence/main.go`. Sequence it after m1129 so each change's effect is measured on its own.
- **Render parity omitted:** an operator-internal read path. No REST, GraphQL, MCP or dashboard field, semantic or error shape changes.
- **Out of scope by design:** tenant Secrets stay uncached ([ADR043](../../../../docs/ADR043-tenant-namespace-isolation.md) D8.2, `lego/operator/internal/controller/secret_cache.go`): the operator's ClusterRole cannot list Secrets cluster-wide, on purpose. They are about half the operator's reads.

## Unblock record (2026-12-15T21:39Z)

- **Finding (verified on production, affects t003):** pin `6891292baf61` (commit `196bbabe0e`) carries `434f98c80f`, and so did the pin before it, `e65ee82b85b8` (10:00Z). The operator's one pod has run `bex-operator@sha256:3cd3a891…` since 16:41:22Z with no restart, and GHCR serves that digest as the image tagged with `6891292baf61`'s full SHA, so the running image carries t001 and t002. The pin gate is clear.
- **t003 started; the 24 hours remain:** the start sample below was read at 21:38:55–58Z. Twenty-four hours of counters cannot be read before 2026-12-16T21:39Z, so the milestone stays parked with `date gate: 2026-12-16T21:39Z`.
- **The operator's API server.** The operator's requests to `10.96.0.1:443` reach the API server started 2026-12-11T09:02:14Z. In the seven minutes after the start sample, that server answered 0.394 GETs a second with 404 and the operator counted 0.398; the other two servers answered 0.069 and 0.014.
- **Start sample, operator side** (`rest_client_requests_total` and `process_resident_memory_bytes` through a port-forward at 21:38:55Z; the process started 16:41:21Z): GET answered 200 `217291`, GET answered 404 `9078`, PUT answered 200 `16527`; resident memory 128.1 MiB.
- **Start sample, API servers.** These are cumulative `apiserver_request_total` counters, read with `kubectl get --raw /metrics` through the load balancer until all three `process_start_time_seconds` values were seen. There is one row per server, named by its process start time; the operator's is the last. If a server shows another start time at the end, it restarted and its row no longer holds.

  | server started | read at | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-11T08:55:17Z | 21:38:58Z | 33715338 | 14617639 | 270742 | 816073 | 12135 | 302595 | 43534 | 88730 | 6612 | 7121 | 73575 | 274370 |
  | 2026-12-11T08:58:57Z | 21:38:55Z | 20949594 | 9590058 | 488023 | 1077120 | 33752 | 530440 | 75994 | 152477 | 12961 | 11028 | 58334 | 428951 |
  | 2026-12-11T09:02:14Z | 21:38:57Z | 26405038 | 12108154 | 990327 | 2453108 | 56307 | 1092669 | 156538 | 316359 | 29481 | 24206 | 91249 | 348460 |

  - `total` sums every series. `GET 200` and `GET 404` sum every GET series with that code, subresources and non-resource paths included.
  - The other columns sum one resource's series with no subresource, every code where none is named: core `secrets`, `traefik.io` `middlewares`, `networking.k8s.io` `networkpolicies`, `cert-manager.io` `certificates`, `barmancloud.cnpg.io` `objectstores` and `postgresql.cnpg.io` `clusters`.

- **Early reads (these do not satisfy point 3, which needs 24 hours):**
  - Since the pod started (4.96 hours to the start sample), the operator sent 12.17 GETs answered 200, 0.508 answered 404 and 0.926 PUTs a second. Before (04:30Z, pin `8332ebf9be91`): 22.7, 7.96 and 1.6.
  - In the seven minutes after the start sample (to 21:45:55Z), it sent 11.25 GETs answered 200, 0.398 answered 404 and 0.854 PUTs a second.
  - Its API server took no middleware GET and one middleware LIST in those seven minutes (0.002 a second; before, 5.1 and 0.73). None of the three servers took a NetworkPolicy GET (before, 1.46 a second, all 404).
  - The 404s left on its server are tenant Secrets (0.295 a second) and Certificates (0.100), which the Key Value controller reads through `APIReader` on purpose. Secrets took 9.90 GETs answered 200 a second there, against about 9.5 when the milestone was filed; they stay uncached by design.
  - Memory: the pod's working set stayed between 110.3 and 131.7 MiB since it started (Prometheus, `container_memory_working_set_bytes`), and the operator reported 123.4 to 128.5 MiB resident in seven reads from 21:38Z to 21:46Z.
- **Next (t003, then t006):**
  - At or after 2026-12-16T21:39Z, read the operator's `rest_client_requests_total` and resident memory again. A new pin restarts the pod and its counters: then read the rate since the new process start, and name the image it runs.
  - Read `kubectl get --raw /metrics` until all three start times are seen, and diff each row against the start sample. Find the operator's server again by matching its 404s, since a new pod may connect to another one.
  - Read the working set's maximum over the 24 hours from Prometheus, across every operator pod in the window.
  - Write definition of done point 3's table here, with the remaining reads by resource and tenant Secrets beside the 9.5 a second they were. File each read still over the bar, then t006.

## Gate cleared, production access lost, parked again (2026-12-21T04:35Z)

- **Gate (verified evidence):** 2026-12-16T21:39Z has passed, and the newest production pin `b30b6c89aab8` (`9d6e17e042`, 2026-12-21T00:03Z) carries `434f98c80f` (`git merge-base --is-ancestor`). `main` still carries t001 and t002: `cmd/manager/main.go` builds its client from `controller.ManagerClientOptions()`, and the only `execution-egress` read left in `app_controller.go` is the finalizer's owner-gated delete.
- **New gate: this checkout cannot read production.** `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 at 2026-12-21T04:35Z: the Hetzner API answers `.env`'s `HCLOUD_TOKEN` with 401. It is the same gate as [w22/m1089](../m1089/README.md) and [w10/m1179](../../../w10/blocked/m1179/README.md): the 2026-12-18 incident rebuild (`24bac13c94`) rotated the credentials. t003 cannot be read any other way: Prometheus's `bex-operator` job keeps neither `rest_client_requests_total` nor `process_resident_memory_bytes`, and no job scrapes `apiserver_request_total` (`deploy/gitops/base/prometheus.yaml`), so both are read live, and Prometheus itself is reachable only inside the cluster.
- **The rebuild voided the 2026-12-15T21:39Z start sample and moved the window.**
  - The three API servers in the start sample (started 2026-12-11) are gone with the old cluster, so no end sample can be subtracted from that table. No end sample was read before the rebuild.
  - The rebuild also put the operator back on `bex-operator@sha256:82f2faa1…`, the image of `8332ebf9be91` (`24477b2f38`), which does not carry `434f98c80f`. Every image built after the restore point was discarded as built while CI ran attacker code (`24bac13c94`), `6891292baf61`'s included. The first pin after the rebuild with this milestone is `dbce7dcd7a03` (`c0dad54d74`, 2026-12-20T00:37Z, `sha256:f46d6fdb…`). Each pin since then has a new operator image and restarted the pod: `36945351f56d` (`sha256:069e5911…`, 07:34Z), `391bac72e236` (`sha256:5e7d96e1…`, 16:44Z) and `b30b6c89aab8` (`sha256:7864dffc…`, 2026-12-21T00:03Z).
  - So the operator's own counters never cover more than one pin's lifetime. The rebuilt API servers most likely started before R, the moment the operator first ran `sha256:f46d6fdb…`, so their counters mix in the old image's reads.
- **Next, once production can be read (t003, then t006):**
  1. Name the image the operator's pod runs, its process start time, and R, the start time of the first operator pod that ran `sha256:f46d6fdb…`. Read `process_start_time_seconds` from each of the three API servers with `kubectl get --raw /metrics`, retrying until all three are seen.
  2. If every API server started after R and at least 24 hours ago, the counters since each server's start are the window: read them once. Otherwise take a new start sample, in the same shape as the 2026-12-15 table, of all three servers' `apiserver_request_total` and the operator's `rest_client_requests_total` and resident memory. Park with `date gate:` 24 hours later.
  3. At the end of the window, read everything again and diff each server's row. Judge the middleware GETs and LISTs against the bar summed over all three servers first. That sum includes other clients, so if it is under 0.1 per second, the operator's share is too. Split by the operator's server, found by matching its 404s, only if the sum misses. For the operator's 404 rate, use its own counter over the window. If a pin restarted the pod, use the rate since the new process started, and name its image and how many hours it covers.
  4. For memory, read the maximum `container_memory_working_set_bytes{namespace="bex-system",container="manager"}` over the window from Prometheus, across every operator pod. Then write definition of done point 3's table here, with the remaining reads by resource and tenant Secrets beside the 9.5 a second they were. File each read still over the bar, then t006.

## Production readable again, a new start sample, parked 24 hours (2026-12-21T23:00Z)

- **Unblock (verified finding, affects t003):** the user restored production read access on 2026-12-21. `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repository>` fetched the app cluster's kubeconfig at 22:58Z. The cause was `.env`'s SSH key paths, not the token, so the 04:35Z record's "the Hetzner API answers `.env`'s `HCLOUD_TOKEN` with 401" is stale. The access gate is clear; only the 24 hours below remain.
- **Step 1 of the 04:35Z record's next steps:**
  - The operator's one pod runs `bex-operator@sha256:86240ad8…`, the image of pin `96819d121ef8` (`6397ec5ead`), and its process started 2026-12-21T20:30:26Z, with no restart.
  - R is 2026-12-20T00:42:40Z, when the first operator pod on `sha256:f46d6fdb…` (pin `dbce7dcd7a03`) started (Prometheus `kube_pod_start_time` and `kube_pod_container_info`). Every operator pod since then carries this milestone: nine pods on seven images, each pin restarting it, and one restart without a new image at 2026-12-21T09:39Z.
  - The three API servers started 2026-12-18T07:15:29Z, 07:18:54Z and 07:20:26Z, before R, so their counters mix in `sha256:82f2faa1…`'s reads. Step 2 therefore took the new start sample below.
- **Start sample, operator side** (`rest_client_requests_total` and `process_resident_memory_bytes` through a port-forward at 23:00:25Z): GET answered 200 `102250`, GET answered 404 `4284`, PUT answered 200 `7770`, PUT answered 409 `1`; resident memory 107.1 MiB.
- **Start sample, API servers.** The same columns and method as the 2026-12-15 table. The operator's server is the first row: in the ten minutes after the sample, it answered 209 GETs with 404 and the operator counted 208.

  | server started | read at | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-18T07:15:29Z | 23:00:28Z | 8913779 | 4234315 | 584971 | 2350012 | 76091 | 620310 | 88605 | 178300 | 13044 | 23727 | 88928 | 317008 |
  | 2026-12-18T07:18:54Z | 23:00:26Z | 9413747 | 1986586 | 94399 | 363161 | 8446 | 78815 | 11654 | 23254 | 3475 | 5734 | 23602 | 257043 |
  | 2026-12-18T07:20:26Z | 23:00:27Z | 4536912 | 2185858 | 11403 | 164607 | 6444 | 598 | 199 | 182 | 909 | 1594 | 23899 | 154691 |

- **Early reads (these do not satisfy point 3, which needs 24 hours):**
  - In the ten minutes after the start sample (to 23:10:30Z), the operator sent 10.63 GETs answered 200, 0.344 answered 404 and 0.848 PUTs a second. Since its process started (2.5 hours to the start sample): 11.36, 0.476 and 0.864. Before (2026-12-15T04:30Z, pin `8332ebf9be91`): 22.7, 7.96 and 1.6.
  - The three servers together took no middleware GET and one middleware LIST in those ten minutes (0.002 a second against the bar's 0.1), and no NetworkPolicy GET.
  - On the operator's server, the 404s are tenant Secrets (0.244 a second) and Certificates (0.099). Secrets took 9.56 GETs answered 200 a second there, against about 9.5 when the milestone was filed. The second server answered 1.18 GETs a second with 404, none of them the operator's.
  - Memory: the working set's maximum since R, across every operator pod, is 143.9 MiB (Prometheus, `container_memory_working_set_bytes`); the operator reported 106.6 to 107.1 MiB resident at the two reads.
- **Next (t003, then t006), at or after 2026-12-22T23:01Z:** read the operator and all three API servers again, and diff each server's row against the table above. A server whose start time changed restarted, so its row no longer holds: name it, and use its counters since its new start. Then follow steps 3 and 4 of the 04:35Z record: judge the middleware GETs and LISTs summed over all three servers, the operator's own 404 rate (since its process start if a pin restarted it, naming the image and the hours covered), and the working set's maximum over the window across every operator pod. Write definition of done point 3's table here, file each read still over the bar, then t006.
