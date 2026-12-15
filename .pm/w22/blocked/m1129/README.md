# w22 · m1129 — The control plane stops sending ~170 no-op Kubernetes API requests a second: the namespace reconciler reads before it writes

**Worker:** worker22 **Goal:** bex-api's namespace reconciler converges every workspace's namespaces with a handful of LISTs a pass instead of a failed create and a GET per object, so the Kubernetes API servers and etcd stop spending most of their requests on writes that change nothing. **Status:** blocked (t001, t002, t004, t005 done in `a785066bc7`; t003 waits for a production pin that carries it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A pass reads each managed kind once and writes only what is missing or differs — **DONE** | 1h30 | — |
| [t002](done/t002.md) | The NetworkPolicy and RoleBinding prunes read the pass's snapshot, limited to the pass's own namespaces — **DONE** | 30m | t001 |
| [t003](t003.md) | Production before and after, sampled from all three API servers | 45m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t003 |
| [t006](t006.md) | Closeout | 10m | t005 |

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
- **Why now:** it is the largest single load on the shared control plane, and it grows with every new workspace. [m1089](../m1089/README.md) t003's profile of bex-api may show this loop; if it does, it points here instead of filing a new item.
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

