# w22 · m1132 — The operator stops reading Traefik middlewares, and a build-namespace NetworkPolicy that no longer exists, from the API server on every App pass

**Worker:** worker22 **Goal:** the operator serves its unstructured reads from the informer cache wherever its ClusterRole may list the kind, and stops sweeping for a legacy object production no longer has, so most of its 404s and middleware reads leave the API server. **Status:** done (t001, t002, t004, t005 done in `434f98c80f`; every operator pod since pin `dbce7dcd7a03` (2026-12-20T00:37Z) runs it. t003's end sample of 2026-12-22T23:10Z to 23:30Z found that the middleware reads, the NetworkPolicy 404s and memory meet point 3, and the operator's GETs answered 404 do not: tenant Secrets that Database passes read, filed as [w22/119](../../done/119.md). w22/119's fix shipped in `7c467b8416` and has run on production since 2026-12-23T14:13:44Z. Each pin restarts the operator, so its own counter covers only the running process: 0.521 GETs answered 404 a second over 3.72 hours on 2026-12-24, lifted over the bar by the passes of Apps being deleted, filed as [w22/131](../../done/131.md), whose fix has run on production since 2026-12-24T17:36Z. Over the 24 hours from 2026-12-24T14:44Z, the three API servers answered 0.411 GETs a second with 404, every kind and every client, so point 3 holds; t003 and t006 done 2026-12-25, see the 2026-12-25T15:20Z record below)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Unstructured reads come from the manager's cache, with `ObjectStore` and every kind the operator may not list left uncached — **DONE** | 1h15 | — |
| [t002](done/t002.md) | The legacy build-namespace execution-egress sweep stops reading a policy no App has — **DONE** | 30m | — |
| [t003](done/t003.md) | Production before and after: the operator's reads by resource, its 404s and its memory — **DONE** | 30m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 40m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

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
- **New gate: this checkout cannot read production.** `bash scripts/ops/fetch-app-kubeconfig.sh` exits 56 at 2026-12-21T04:35Z: the Hetzner API answers `.env`'s `HCLOUD_TOKEN` with 401. It is the same gate as [w22/m1089](../m1089/README.md) and [w10/m1179](../../../w10/done/m1179/README.md): the 2026-12-18 incident rebuild (`24bac13c94`) rotated the credentials. t003 cannot be read any other way: Prometheus's `bex-operator` job keeps neither `rest_client_requests_total` nor `process_resident_memory_bytes`, and no job scrapes `apiserver_request_total` (`deploy/gitops/base/prometheus.yaml`), so both are read live, and Prometheus itself is reachable only inside the cluster.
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

## End sample: middlewares, NetworkPolicies and memory hold, the operator's 404s do not (2026-12-22T23:30Z)

- **Unblock (verified finding, affects t003):** the date gate 2026-12-22T23:01Z has passed. Production's newest pin, `ef22e67e8d9f` (`c4a373050d`, 22:33Z), carries `434f98c80f` (`git merge-base --is-ancestor`). `bash scripts/ops/fetch-app-kubeconfig.sh` fetched the app cluster's kubeconfig at 23:09Z.
- **The window's operator pods.** Four pods ran between the start sample and the end sample, one after another. Each was started by a pin whose commit carries `434f98c80f`, and none restarted (Prometheus `kube_pod_info`, `container_start_time_seconds` and `kube_pod_container_info`):

  | image | pin | process started | last seen | working set max in the window |
  | --- | --- | --- | --- | --- |
  | `sha256:86240ad8…` | `96819d121ef8` | 2026-12-21T20:30:27Z | 2026-12-22T04:55Z | 116.2 MiB |
  | `sha256:edeee514…` | `882ad4b76eee` | 2026-12-22T04:56:18Z | 15:39Z | 146.8 MiB |
  | `sha256:3d8d35d6…` | `d5815b32e711` | 2026-12-22T15:39:29Z | 22:37Z | 144.9 MiB |
  | `sha256:52555a41…` | `ef22e67e8d9f` | 2026-12-22T22:38:17Z | running | 141.8 MiB |

- **The API servers.** The servers started 2026-12-18T07:15:29Z and 07:20:26Z kept their start times. The one started 07:18:54Z is gone: its control-plane node was replaced, and the new node's API server started 2026-12-22T05:09:24Z. That server's start-sample row no longer holds. The new server's counters since its start stand in for it, and the old server's 6.1 hours from the start sample to its replacement were never read.
- **End sample, API servers.** The same columns and method as the start sample. The operator's server is now the second row:

  | server started | read at | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-18T07:15:29Z | 23:10:46Z | 11875577 | 5861804 | 635421 | 3062392 | 116136 | 620653 | 88762 | 178796 | 15225 | 30073 | 137070 | 420354 |
  | 2026-12-18T07:20:26Z | 23:10:44Z | 6294090 | 2839024 | 29616 | 445923 | 17632 | 613 | 204 | 304 | 1829 | 4448 | 38899 | 245770 |
  | 2026-12-22T05:09:24Z | 23:10:47Z | 259733 | 162980 | 125 | 734 | 7 | 7 | 4 | 0 | 8 | 0 | 108 | 2076 |

- **The window, per second.** The first two rows are the end sample minus the start sample, over 87,018 and 87,017 seconds. The new server's row runs from its start, over 64,882 seconds. Counts are in brackets where the rate rounds to almost nothing:

  | server started | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-18T07:15:29Z | 34.04 | 18.70 | 0.580 | 8.19 | 0.460 | 0.0039 (343) | 0.0018 (157) | 0.0057 (496) | 0.025 | 0.073 | 0.553 | 1.188 |
  | 2026-12-18T07:20:26Z | 20.19 | 7.51 | 0.209 | 3.23 | 0.129 | 0.0002 (15) | 0.0001 (5) | 0.0014 (122) | 0.011 | 0.033 | 0.172 | 1.047 |
  | 2026-12-22T05:09:24Z | 4.00 | 2.51 | 0.002 | 0.011 | 0.0001 (7) | 0.0001 (7) | 0.0001 (4) | 0 | 0.0001 (8) | 0 | 0.002 | 0.032 |

- **Point 3, middlewares: holds.**
  - The three servers took 365 middleware GETs and 166 LISTs in the window. Together that is 0.0061 a second, against the bar's 0.1. Before: 5.1 GETs and 0.73 LISTs a second.
  - That sum counts every client. The replaced server's unread 6.1 hours would need about 8,170 more reads, 0.37 a second, to reach the bar. In the ten minutes after the start sample, all three servers together took one middleware LIST.
  - The build-namespace NetworkPolicy 404s are gone too: the three servers answered 618 NetworkPolicy GETs with 404, 0.0071 a second. Before: 1.46.
- **Point 3, memory: holds.**
  - The working set's maximum over the window, across the four pods, is 146.8 MiB (Prometheus `container_memory_working_set_bytes{namespace="bex-system",container="manager"}`). The bar is 200 MiB and the limit 256 MiB. No pod restarted or was killed for memory.
  - The running operator reported 139.1 to 140.7 MiB resident in four reads from 23:10Z to 23:26Z. Before: 128 to 132 MiB at filing.
- **Point 3, the operator's 404s: do not hold.** A pin restarted the pod at 22:38Z, so the operator's own counter covers only 0.86 hours. The pod runs `sha256:52555a41…` (pin `ef22e67e8d9f`), and its process started at 22:38:17Z:

  | operator read at | GET 200 | GET 404 | PUT 200 | PUT 409 | resident |
  | --- | --- | --- | --- | --- | --- |
  | 23:10:28Z | 31647 | 956 | 2166 | 163 | 140.1 MiB |
  | 23:12:16Z | 32703 | 991 | 2251 | 163 | 140.2 MiB |
  | 23:15:22Z | 34654 | 1056 | 2409 | 163 | 140.7 MiB |
  | 23:26:18Z | 43878 | 2407 | 2976 | 163 | 139.1 MiB |
  | 23:29:40Z | 46414 | 2507 | — | — | — |

  - Since its process started, the operator sent 0.81 GETs answered 404 a second, against the bar's 0.5. Before: 4.46 at filing, and 7.96 on 2026-12-15.
  - The rate was 0.34 a second from 23:10:28Z to 23:15:22Z, 2.06 from 23:15:22Z to 23:26:18Z, and 0.52 from 23:26:50Z to 23:29:40Z.
  - The 404s are the operator's own reads of tenant Secrets and Certificates. Its server was found by matching 404s, as before.
    - From 23:12:16Z to 23:15:22Z, that server answered 0.348 GETs a second with 404 and the operator counted 0.349: tenant Secrets 0.250 and Certificates 0.098.
    - From 23:15:22Z to 23:26:18Z, it answered 2.088 and the operator counted 2.059: tenant Secrets 1.960 and Certificates 0.101.
    - Over the same 14 minutes the other two servers answered 0.010 and 0.001 a second with 404, none of them for a Secret.
  - The burst comes from Database passes. The Database controller ran 10.45 passes a second from 23:20Z to 23:22Z (Prometheus `controller_runtime_reconcile_time_seconds_count`), about 1,250 passes, against about 1,350 extra 404s. Every pass of a Database without a pooler GETs its pooler connection Secret through the uncached Secret client before it deletes it (`deletePoolerConnectionSecret`), so each such pass sends one GET answered 404.
  - Over the whole window, the three servers answered 0.791 GETs a second with 404: tenant Secrets 0.589 and Certificates 0.106. The Certificates match the operator's own 0.098 to 0.101.
  - The window held about 25,000 Database passes: 72 an hour in quiet hours, and 4,778 in the hour to 12:00Z. Since 2026-12-21 they have run at 1,022 to 11,236 every six hours. From 2026-12-19T06:00Z to 2026-12-21 they ran at 228 to 491. The operator's 404s over the window were most likely about 0.7 a second, above the bar.
  - Nothing in this milestone changed a Secret read, and Database passes stayed at 228 to 491 every six hours through the first day after R, so the rise came later. Both the per-pass Secret read and the rise are filed as [w22/119](../../done/119.md).
- **The reads left, on the operator's server, between bursts.** These are from 23:12:16Z to 23:15:22Z, when the operator sent 10.49 GETs answered 200, 0.349 answered 404 and 0.849 PUTs a second:
  - tenant Secrets: 9.48 GETs a second answered 200 and 0.250 answered 404. When the milestone was filed they were about 9.5 and 0.27, so they are unchanged. They stay uncached by design.
  - Certificates: 0.130 GETs a second, 0.098 of them answered 404, the Key Value controller's reads through `APIReader`.
  - barman ObjectStores: 0.168 GETs a second, read directly by design (`uncachedUnstructuredKinds`).
  - Traefik middlewares and NetworkPolicies: none.
  - CloudNativePG Clusters took 1.13 GETs a second on that server and 1.33 on a server the operator is not connected to. They are other clients' reads; the operator reads Clusters from its cache.
  - The operator's other GETs, about 0.6 a second, go to kinds that other clients read too: pods, deployments and namespaces, each under 0.14 a second.
- **Writes.** In the new pod's first 20 minutes, 163 `PUT`s were answered 409. 159 of them were one Database's CloudNativePG Cluster, from 22:42Z to 22:57Z, while Database passes ran at 3.87 and 1.55 a second. None came after 23:10Z. In the operator's logs in Loki since 2026-12-18, these were its first conflicts on a CloudNativePG Cluster. w22/119 records them.
- **Next (t003, then t006):** wait until w22/119's fix is on production. When it ships, its worker rewrites this milestone's gate as ``pin must carry `<sha>` `` with a `date gate:` 24 hours later. Then read the operator's `rest_client_requests_total` again over those 24 hours. If a pin restarted the pod, read it since the new process started, and name its image and the hours it covers. If its GETs answered 404 are at most 0.5 a second, write that here and run t006. Point 3's middleware and memory parts need no new read. If the 404s are still over 0.5, name each read that is left and park again.

## w22/119 shipped; the gate waits for its pin and 24 hours (2026-12-23)

- **The fix (`7c467b8416`, pushed 2026-12-23T05:21Z):** a Database with pooling off reads its pooler Secret only while its Pooler, read from the manager's cache, or a recorded pooler host says it may still have one. A Database that never had a pooler therefore sends no pooler Secret GET on any pass, and turning a pooler off still deletes its Secret. The record is in [w22/119](../../done/119.md).
- **The rise in Database passes** since 2026-12-21 is QA's disposable Postgres in `bex-canary`: each new Database costs 500 to 1,100 passes just before its Cluster reports Ready. It is filed as [w22/124](../../done/124.md), with the read replica Cluster conflicts this record's 2026-12-22 section saw. Those passes no longer each read a pooler Secret, but they still run.
- **Expected:** in the 24 hours to 2026-12-22T23:10Z, about 0.25 tenant Secret 404s a second came from outside Database passes, 0.106 from Certificates, and about 1.2 per Database pass. If one of those 1.2 was the pooler read, the same day would have come to about 0.41 a second, under the bar.
- **Gate:** ``pin must carry `7c467b8416` `` and `date gate: 2026-12-24T12:00Z`. The date is an estimate: pins have come every 6 to 8 hours, the newest at 2026-12-22T22:33Z, and each restarted the operator within 5 minutes of its commit.
- **Next (t003, then t006):**
  1. Name the first operator process on a pin that carries `7c467b8416`: its image and its process start. If it started after 2026-12-23T12:00Z, park again with a date gate 24 hours after that start.
  2. Read the operator's `rest_client_requests_total` GETs answered 404 since that start, or since a later process's start if a pin restarted the pod, naming its image and the hours it covers. The bar is 0.5 a second.
  3. Split what is left by resource on the operator's API server, found by matching its 404s as before, and name each tenant Secret read left with its rate. Point 3's middleware and memory parts need no new read.
  4. If the 404s are at most 0.5 a second, write that here and run t006. If not, name each read over the bar and park again.

## The fix's first 24 hours end at 14:14Z, not 12:00Z: re-dated (2026-12-24T12:15Z)

- **Finding (verified evidence, affects t003):** the 2026-12-23 record's date gate, 2026-12-24T12:00Z, assumed the first operator process carrying `7c467b8416` started by 2026-12-23T12:00Z. It started later, so the gate cleared about two hours before the 24 hours it stands for.
  - Production already carries `7c467b8416`. The newest pin is `9041f9a5e17a` (`6e416172ed`, 2026-12-24T10:56Z), and the operator's current ReplicaSet was created on it at 11:00:35Z.
  - The first pin whose images carry it is `a55a8a10e691` (`7e820ba141`, committed 2026-12-23T14:09:38Z). The pin before it, `93e023a28f2b` (`593bfa5cea`, 05:33Z), names a commit that does not carry `7c467b8416` (`git merge-base --is-ancestor`), so its operator image, `sha256:b59cd739…`, has no fix.
  - The operator's ReplicaSet on `a55a8a10e691`'s image, `sha256:ba6e5399…`, was created 2026-12-23T14:13:07Z, and its `manager` container started at 14:13:44Z (Prometheus `container_start_time_seconds`). Every operator pod since runs a pin that carries the fix: `e3d8daead8cf` from 14:47:22Z, then `c021b2d71208`, `21240698efad` and `9041f9a5e17a`.
- **Not read:** at 12:15Z the window is 22 hours, so t003 took no reading.
- **Gate:** `date gate: 2026-12-24T14:30Z`, 24 hours after the 14:13:44Z start, with a quarter of an hour's margin.
- **Next (t003, then t006):** the 2026-12-23 record's steps 2 to 4, with the window starting at 2026-12-23T14:13:44Z on `sha256:ba6e5399…`.

## The fix's 24 hours: the latest process reads 0.52 a second, so a start sample for a read across processes (2026-12-24T14:45Z)

- **Unblock (verified finding, affects t003):** the date gate 2026-12-24T14:30Z has passed, and production's newest pin, `9041f9a5e17a` (`6e416172ed`, 10:56Z), carries `7c467b8416` (`git merge-base --is-ancestor`). `bash scripts/ops/fetch-app-kubeconfig.sh` fetched the app cluster's kubeconfig at 14:30Z.
- **The window's operator pods.** Six pods ran from 2026-12-23T14:13:44Z, one after another, each on a pin that carries `7c467b8416`. None restarted (Prometheus `kube_pod_created`, `kube_pod_container_info`, `kube_pod_container_status_restarts_total`):

  | image | pin | pod created | last seen | working set max |
  | --- | --- | --- | --- | --- |
  | `sha256:ba6e5399…` | `a55a8a10e691` | 2026-12-23T14:13:07Z | 14:47Z | 90.7 MiB |
  | `sha256:ea751f1a…` | `e3d8daead8cf` | 2026-12-23T14:46:50Z | 21:48Z | 136.0 MiB |
  | `sha256:29f7b302…` | `c021b2d71208` | 2026-12-23T21:48:26Z | 2026-12-24T00:34Z | 111.2 MiB |
  | `sha256:29f7b302…` | `c021b2d71208`, rolled again with the same image | 2026-12-24T00:34:21Z | 04:23Z | 155.1 MiB |
  | `sha256:a8c9c979…` | `21240698efad` | 2026-12-24T04:22:59Z | 11:01Z | 159.8 MiB |
  | `sha256:b06187ce…` | `9041f9a5e17a` | 2026-12-24T11:00:35Z | running | 115.9 MiB |

- **Point 3, the operator's 404s: the only direct read is over the bar.** Each pin restarts the pod, and Prometheus keeps no `rest_client_requests_total`, so the operator's own counter covers only the running process: `sha256:b06187ce…`, started 11:01:13Z.
  - By 14:44:18Z, 3.72 hours, it sent 6,973 GETs answered 404: 0.521 a second against the bar's 0.5. At 14:33:06Z it stood at 0.502. Before: 0.81 from 2026-12-22T22:38Z, 4.46 at filing and 7.96 on 2026-12-15.
  - It also sent 13.63 GETs answered 200 and 1.02 PUTs a second. 267 PUTs were answered 409, and its logs name App objects for 103 of the conflicts and no CloudNativePG Cluster.
  - Its API server is the one started 2026-12-18T07:20:26Z: from 14:33:20Z to 14:42:39Z, that server answered 560 GETs with 404 and the operator counted 556. Of the 560, 442 were tenant Secrets, 64 Certificates, 40 NetworkPolicies and 12 Jobs.
  - Quiet, from 14:39:57Z to 14:47:07Z, the operator sent 0.333 a second. On its server from 14:42:44Z to 14:47:13Z: tenant Secrets 0.224 and Certificates 0.101.
  - What lifts it over the bar is the passes of Apps being deleted. From 14:34:03Z to 14:40:00Z the server answered 486 GETs with 404, 1.36 a second. In those minutes the operator logged 36 `App finalization … pending` passes for four Apps QA deleted in `bex-canary` (14:36:12Z to 14:36:28Z) and only its steady App and Key Value passes besides. That is about 9 GETs answered 404 per finalization pass: 7.6 build-namespace Secrets, 1 execution-egress NetworkPolicy and 0.3 Jobs. The finalizer GETs each of them through the uncached build-plane client on every pass, two seconds apart, gone or not. Filed as [w22/131](../../done/131.md).
  - Database passes no longer cost a 404: the operator ran 72 to 352 of them an hour in the window (Prometheus `controller_runtime_reconcile_time_seconds_count`), and ran 0.06 a second or fewer through the burst above.
- **Across the 24 hours, an estimate, not a reading.** Loki holds 378 `App finalization` lines from the operator in the 24 hours to 14:13:44Z, for 75 Apps, 146 of them in the running process's 3.7 hours. With a last unlogged pass per App and 9 404s each, that is about 0.05 a second over the day. Added to the quiet 0.33 and each process's startup pass, the window most likely came to about 0.4 a second. The running process saw about 39 finalization passes an hour, against 16 over the day.
- **Point 3, middlewares and NetworkPolicies: hold again.** From the 2026-12-22T23:10Z end sample to the start sample below, the three servers took 644 middleware GETs and 282 LISTs, and answered 1,050 NetworkPolicy GETs with 404. That longer window contains the fix's 88,236 seconds, so in those seconds there were at most 0.0105 middleware reads and 0.0119 NetworkPolicy 404s a second, every client included. Before: 5.1 middleware GETs and 0.73 LISTs, and 1.46 NetworkPolicy 404s a second.
- **Point 3, memory: holds again.** The working set's maximum over the window, across the six pods, is 159.8 MiB, under the bar of 200 MiB; no pod restarted. The running operator reported 119.7 to 122.9 MiB resident in its reads from 14:33Z to 14:47Z.
- **The reads left, on the operator's server, quiet (14:42:44Z to 14:47:13Z):**
  - tenant Secrets: 11.09 GETs a second answered 200 and 0.224 answered 404. They were about 9.5 and 0.27 at filing, and 9.48 and 0.250 on 2026-12-22. Nothing in this milestone or w22/119 adds a Secret read; the 200s follow App passes, which ran 1.12 a second in the running process against 0.86 to 1.10 on 2026-12-22. They stay uncached by design.
  - Certificates: 0.101 GETs a second answered 404, the Key Value controller's reads through `APIReader`, about one per Key Value pass.
  - barman ObjectStores: 0.149 GETs a second, read directly by design (`uncachedUnstructuredKinds`).
  - Traefik middlewares and NetworkPolicies: none.
  - CloudNativePG Clusters: 1.12 GETs a second on this server and 1.32 on the server started 07:15:29Z, which the operator is not connected to: other clients' reads, as on 2026-12-22.
  - The operator's other GETs go to kinds other clients read too: pods, deployments, nodes and endpoints, each under 0.6 a second.
- **Start sample, API servers.** The same columns and method as the earlier tables, with Jobs answered 404 added. No server restarted since 2026-12-22: the start times are those of the 2026-12-22 end sample.

  | server started | read at | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET | jobs GET 404 |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-18T07:15:29Z | 14:44:20Z | 16297676 | 8192855 | 678230 | 3839611 | 146488 | 621238 | 88869 | 179323 | 17594 | 37758 | 182766 | 608913 | 1132 |
  | 2026-12-18T07:20:26Z | 14:44:19Z | 9034896 | 3899660 | 51875 | 875560 | 31828 | 650 | 248 | 546 | 3164 | 8487 | 57478 | 405625 | 264 |
  | 2026-12-22T05:09:24Z | 14:44:22Z | 1917681 | 1013293 | 19682 | 390091 | 13008 | 29 | 135 | 281 | 1248 | 3662 | 3691 | 13692 | 167 |

- **Start sample, operator side** (14:44:18Z, process started 11:01:13Z on `sha256:b06187ce…`): GET answered 200 `182415`, GET answered 404 `6973`, PUT answered 200 `13681`, PUT answered 409 `267`; resident memory 122.0 MiB.
- **Gate:** `date gate: 2026-12-25T15:00Z`, 24 hours after the start sample with a quarter of an hour's margin.
- **Next (t003, then t006), at or after 2026-12-25T15:00Z:**
  1. Read all three API servers again, retrying until all three start times are seen, and diff each row against the table above. A server whose start time changed restarted: name it, use its counters since its new start, and say how many hours went unread.
  2. Sum the three servers' tenant Secret, Certificate, NetworkPolicy and Job GETs answered 404 over the window. That sum counts every client's reads of those kinds, and the operator's 404s are those kinds: 558 of the 560 above. It is therefore at least the operator's 404s across every process in the window. Write it here with the three servers' GETs answered 404 of every kind beside it, and the operator's own counter since its process start, naming its image and the hours it covers.
  3. If the sum is at most 0.5 a second, point 3 holds: write that here, mark t003 done and run t006. If it is over, find the operator's server by matching its 404s over ten minutes, name each read over the bar with its rate, and park again until [w22/131](../../done/131.md)'s fix has run on production for 24 hours.

## The 24 hours across every process: point 3 holds, closed (2026-12-25T15:20Z)

- **Unblock (verified finding, affects t003):** the date gate 2026-12-25T15:00Z has passed. `bash scripts/ops/fetch-app-kubeconfig.sh` fetched the app cluster's kubeconfig at 15:01Z.
  - The newest pin is `e62bf451d981` (`8bd4b04b0a`, 14:19:39Z). It carries `434f98c80f`, `7c467b8416` and w22/131's `100e4b4e7b` (`git merge-base --is-ancestor`).
  - The operator did not run it yet. Argo's `bex-operator` sync, started 08:43:18Z, was still waiting for the health of the `bex-egress-meter` DaemonSet and two more resources. So the operator's one pod still ran the image of the pin before, `46118435a76a`, which carries all three commits too.
- **The window's operator pods.** Four pods ran from the start sample at 2026-12-24T14:44Z, one after another, none restarted (Prometheus `kube_pod_created`, `kube_pod_container_info`, `kube_pod_container_status_restarts_total`, `container_memory_working_set_bytes`). The first ran without w22/131's fix for the window's first 2.86 hours; every later one carries it:

  | image | pin | pod created | working set max in the window |
  | --- | --- | --- | --- |
  | `sha256:b06187ce…` | `9041f9a5e17a` | 2026-12-24T11:00:35Z | 118.1 MiB |
  | `sha256:cb246985…` | `5582f3d1acad` | 2026-12-24T17:35:36Z | 102.0 MiB |
  | `sha256:b1f9907e…` | `4bfa55e7c815` | 2026-12-25T01:20:33Z | 158.5 MiB |
  | `sha256:1ae91faf…` | `46118435a76a` | 2026-12-25T07:55:39Z | 111.8 MiB |

- **End sample, API servers.** The same columns and method as the 2026-12-24 start sample. No server restarted: all three kept the start times they had then.

  | server started | read at | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET | jobs GET 404 |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-18T07:15:29Z | 15:01:24Z | 18654113 | 9429196 | 689223 | 4168075 | 153521 | 621534 | 88880 | 179342 | 18539 | 40629 | 208738 | 724605 | 1192 |
  | 2026-12-18T07:20:26Z | 15:01:27Z | 10484091 | 4416707 | 57240 | 997928 | 35062 | 662 | 290 | 593 | 3513 | 9567 | 67431 | 503356 | 299 |
  | 2026-12-22T05:09:24Z | 15:01:26Z | 3481048 | 1899635 | 39287 | 974520 | 26055 | 46 | 244 | 307 | 2916 | 8940 | 5777 | 14221 | 265 |

- **The window, per second.** Each row is the end sample minus the start sample, over 87,424 to 87,428 seconds. Counts are in brackets where the rate rounds to almost nothing:

  | server started | total | GET 200 | GET 404 | secrets GET 200 | secrets GET 404 | middlewares GET | middlewares LIST | networkpolicies GET 404 | certificates GET 200 | certificates GET 404 | objectstores GET | clusters GET | jobs GET 404 |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | 2026-12-18T07:15:29Z | 26.95 | 14.14 | 0.126 | 3.76 | 0.080 | 0.0034 (296) | 0.0001 (11) | 0.0002 (19) | 0.011 | 0.033 | 0.297 | 1.323 | 0.0007 (60) |
  | 2026-12-18T07:20:26Z | 16.58 | 5.91 | 0.061 | 1.40 | 0.037 | 0.0001 (12) | 0.0005 (42) | 0.0005 (47) | 0.004 | 0.012 | 0.114 | 1.118 | 0.0004 (35) |
  | 2026-12-22T05:09:24Z | 17.88 | 10.14 | 0.224 | 6.69 | 0.149 | 0.0002 (17) | 0.0012 (109) | 0.0003 (26) | 0.019 | 0.060 | 0.024 | 0.006 | 0.0011 (98) |
  | all three | 61.41 | 30.19 | 0.411 | 11.84 | 0.267 | 0.0037 (325) | 0.0019 (162) | 0.0011 (92) | 0.034 | 0.106 | 0.435 | 2.447 | 0.0022 (193) |

- **Point 3, the operator's 404s: hold.**
  - The three servers answered 23,314 tenant Secret, 9,229 Certificate, 92 NetworkPolicy and 193 Job GETs with 404 over the window. That is 32,828, or 0.375 a second, against the bar's 0.5. It counts every client's reads of those kinds, so the operator's own, across all four processes, were at most that.
  - Of every kind and from every client, the three servers answered 35,963 GETs with 404, 0.411 a second. Every operator request reaches one of these servers, so the operator's GETs answered 404 of any kind came to at most 0.411 a second over the window.
  - Both sums include the window's first 2.86 hours, to 17:36:15Z, which ran without w22/131's fix, at about 0.52 a second (the 2026-12-24T14:45Z record).
  - The operator's own counter covers its running process: `sha256:1ae91faf…`, started 07:56:18Z. By 15:02:28Z, 7.10 hours, it had sent 9,002 GETs answered 404, 0.352 a second. It also sent 13.45 GETs answered 200 and 1.06 PUTs a second; 237 PUTs were answered 409. Before: 0.521 over 3.72 hours on 2026-12-24, 0.81 on 2026-12-22, 4.46 at filing and 7.96 on 2026-12-15.
- **Point 3, middlewares and NetworkPolicies: hold.** The three servers took 325 middleware GETs and 162 LISTs, 0.0056 a second against the bar's 0.1, every client included. Before: 5.1 GETs and 0.73 LISTs a second. They answered 92 NetworkPolicy GETs with 404, 0.0011 a second. Before: 1.46.
- **Point 3, memory: holds.** The working set's maximum over the window, across the four pods, is 158.5 MiB, under the bar of 200 MiB (limit 256 MiB); no pod restarted. The running operator reported 125.2 MiB resident at 15:02:28Z. Before: 128 to 132 MiB at filing.
- **The reads left, every client, from the window's table:**
  - Tenant Secrets: 11.84 GETs a second answered 200 and 0.267 answered 404. The operator's share on its server, quiet, was 11.09 and 0.224 on 2026-12-24, and about 9.5 and 0.27 at filing. Its 200s follow App passes. They stay uncached by design ([ADR043](../../../../docs/ADR043-tenant-namespace-isolation.md) D8.2).
  - Certificates: 0.106 GETs a second answered 404, the Key Value controller's reads through `APIReader`, as on 2026-12-24 (0.101).
  - barman ObjectStores: 0.435 GETs a second. The operator reads them directly by design (`uncachedUnstructuredKinds`): 0.149 a second on its server on 2026-12-24.
  - CloudNativePG Clusters: 2.45 GETs a second, other clients' reads; the operator reads Clusters from its cache.
  - The finalizer's `deleteTLSSecrets` read that [w22/131](../../done/131.md) recorded and left unfiled comes to 0.004 to 0.011 a second. No read is over the bar, so nothing new is filed.
- **t003 done; t006 closes the milestone.** Definition of done points 1 and 2 hold in `manager_client_envtest_test.go` and `predeploy_test.go` (`434f98c80f`, still on `main` in `lego/operator/internal/controller/`), and point 3 holds above.
