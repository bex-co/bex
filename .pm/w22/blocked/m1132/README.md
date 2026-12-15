# w22 · m1132 — The operator stops reading Traefik middlewares, and a build-namespace NetworkPolicy that no longer exists, from the API server on every App pass

**Worker:** worker22 **Goal:** the operator serves its unstructured reads from the informer cache wherever its ClusterRole may list the kind, and stops sweeping for a legacy object production no longer has, so most of its 404s and middleware reads leave the API server. **Status:** blocked (t001, t002, t004, t005 done in `434f98c80f`; t003 waits for production's pin to carry it, then measures for 24 hours)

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
