# w22 · m1199 — CloudNativePG's Cluster reconcile reads its RoleBinding and primary Lease before creating them, so its passes stop sending failed creates

**Worker:** worker22 **Goal:** bex's CloudNativePG build stops sending a `POST` answered `409` for each Cluster's RoleBinding and primary Lease on every reconcile. Production's API servers then send under 0.1 failed creates a second for the five kinds [w22/m1129](../m1129/README.md) counts, failovers included. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Patch 0004: the Cluster reconcile reads its RoleBinding and primary Lease from the manager's cache and creates only on NotFound, keeping the Lease's adoption; tests fail against 1.30.1's create-first calls — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Publish build `bex.5`, qualify it as a candidate on kind on both architectures, show on a local cluster that a switchover sends neither failed create, and pin it — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Offer the change upstream: a branch on `bex-co/cloudnative-pg` against upstream `main`, with the user's DCO-signed issue and pull request filed as their own note in w21/123's shape — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Production: every instance moves to `bex.5`'s manager with no PostgreSQL restart. Over an hour that includes a failover, rolebindings and leases `POST`→`409` each stay under 0.01 a second — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t003, t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~4h40m**.

## Definition of done

1. `deploy/cnpg-operator/patches/0004-*.patch` applies to v1.30.1. The package's tests use a client that counts requests. A reconcile of a Cluster whose RoleBinding and Lease exist sends no `Create` for either. A missing one costs exactly one `Create`. An orphaned Lease is still adopted, and a Lease another controller owns is still refused. A `Create` that finds the object already there (a cache behind the API server) still ends well. Each create-count assertion fails with 1.30.1's `createRoleBinding` and `reconcilePrimaryLease` restored. The Dockerfile runs the `internal/controller` package's tests, and the image build passes.
2. `cnpg-operator-qualify.yml` passes with `operator=candidate` on the `bex.5` build, on arm64 and amd64. On a local cluster (the mock or a `dev-N`) running `bex.5`, a switchover on an HA Cluster sends no RoleBinding or Lease `POST`→`409` from the operator. The same run on `bex.4` sends both.
3. `deploy/gitops/base/cnpg-operator.yaml`, `scripts/gitops-validate.sh`, `qualificationCNPGImage` and ADR092 § The CloudNativePG build name `bex.5` and patch 0004.
4. On production, after Argo applies the pin, every instance runs `bex.5`'s manager with no PostgreSQL restart. Over at least one hour that includes a Cluster failover or switchover, read from all three API servers' `/metrics`:
   - rolebindings and leases `POST`→`409` each stay under 0.01 a second (before: 0.408 each);
   - the five kinds m1129 counts (`namespaces`, `networkpolicies`, `rolebindings`, `resourcequotas`, `limitranges`) sum to under 0.1 a second.
5. The upstream branch exists, and the user's step to open the issue and the DCO-signed pull request is on the board as its own item.

## Decision (2026-12-15, `/loopx w22`, from w22/098's evidence and CloudNativePG v1.30.1 `2a35abb46`)

- **Read from the manager's cache, not the API.** `ClusterReconciler.Client` wraps `mgr.GetClient()` (`internal/controller/cluster_controller.go:122`), so `r.Get` reads an informer.
  - **Leases are already cached.** The controller owns them (`Owns(&coordinationv1.Lease{}, builder.WithPredicates(primaryLeasePredicate))`, `cluster_controller.go:1293`). The predicate filters events, not the cache, so a read costs nothing new.
  - **RoleBindings are not.** No `Owns` or `Watches` names them, so the first cached read starts a cluster-wide RoleBinding informer. `createOrPatchRole` already does the same for Roles with a cached `r.Get` (`cluster_create.go:770`). The chart bex pins, `cloudnative-pg` 0.29.1, grants the ClusterRole `get`, `list` and `watch` on `rolebindings` and on `leases` (`templates/_helpers.tpl`, the `rbac.authorization.k8s.io` and `coordination.k8s.io` rules).
  - **Not chosen:** a read through the API reader would turn each failed create into a quorum `GET`, still a request a pass. A label-filtered cache (`app.kubernetes.io/managed-by: cloudnative-pg`, `pkg/specs/rolebinding.go`) would add a second hunk to `internal/cmd/manager/controller/controller.go`. A RoleBinding made without that label would also read as missing on every pass and go back to `409`. t002 records the informer's cost as the operator's resident memory before and after.
- **Keep 1.30.1's semantics.** An existing RoleBinding is left as it is, because 1.30.1 never updates one. The Lease keeps `classifyLeaseAdoption` and its three outcomes. A `Create` answered `AlreadyExists` after a cache miss means the cache is behind. The RoleBinding treats it as success, as 1.30.1 does. The Lease classifies the object the API holds, and t001 picks and tests how it reads that object.
- **Correction (2026-12-15, t001):** RoleBindings are already in the manager's cache. The Pooler controller owns them (`internal/controller/pooler_controller.go:180`), so the new read starts no informer.
- **A local patch, not an upstream wait.** v1.30.1, v1.30.3 and v1.31.0 (2026-12-10) and `main` at `1869d08408` (2026-12-14) all create first: `cluster_create.go` `r.Create(ctx, &roleBinding)` at line 1110 (1114 in v1.31.0), `primary_lease.go` `r.Create(ctx, &lease)` at line 60. No upstream issue or pull request names it (searched for `createRoleBinding`, `rolebinding 409`, `lease 409`, `primary lease` and `AlreadyExists reconcile create`). The patch comes out once a release carries an equivalent fix (t003).

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/098](../098.md), found by [w22/m1129](../m1129/README.md) t003 on 2026-12-15. From 03:45Z to 05:45Z, all three production API servers saw rolebindings and leases `POST`→`409` each rise by exactly 2,924 (0.408 a second). They came in bursts of about 2.4 a second during failovers and restarts, and averaged 0.0998 a second since the servers started. bex-api's reconciler sent none after m1129.
- **Goal linkage:** pillars 1, 2 and 4 ([ADR008](../../../../docs/ADR008-vision.md)). Every API answer that reads Kubernetes, every operator reconcile and every deploy share these API servers and etcd. A create whose compare fails still costs etcd a raft round and a WAL fsync, as m1129 measured.
- **Expected outcome:** about 0.8 fewer failed creates a second across a failover-heavy two hours. That brings m1129's under-0.1 bar within reach for the API servers as a whole, not only bex-api. The cost no longer grows with the number of Clusters × reconciles.
- **Why now:** the item's own size. It spans a patch, an image build, a qualification, a pin, an upstream branch and an hour on production around a failover, which is more than an hour across more than one task.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. The databases, their RoleBindings and their Leases stay the same objects.
- **Restarts:** the pin rolls the CloudNativePG operator Deployment. With `ENABLE_INSTANCE_MANAGER_INPLACE_UPDATES` the operator then swaps each instance's manager in place, as `bex.1` and `bex.4` did with no PostgreSQL restart (ADR092 § The CloudNativePG build, Adoption). The failover in t004 runs on a disposable HA database in `bex-canary`, never on a platform or customer database.
