# w22 · m1129 — The control plane stops sending ~170 no-op Kubernetes API requests a second: the namespace reconciler reads before it writes

**Worker:** worker22 **Goal:** bex-api's namespace reconciler converges every workspace's namespaces with a handful of LISTs a pass instead of a failed create and a GET per object, so the Kubernetes API servers and etcd stop spending most of their requests on writes that change nothing. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A pass reads each managed kind once and writes only what is missing or differs | 1h30 | — |
| [t002](t002.md) | The NetworkPolicy and RoleBinding prunes read the pass's snapshot, limited to the pass's own namespaces | 30m | t001 |
| [t003](t003.md) | Production before and after, sampled from all three API servers | 45m | t001, t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 45m | t003 |
| [t006](t006.md) | Closeout | 10m | t005 |

Total: **6 tasks, ~3h55m**.

## Definition of done

1. A test with a client that counts requests: a pass over converged workspaces sends no POST, PUT or GET, and at most one LIST per managed kind. One missing object costs exactly one Create, one drifted object exactly one Update. An unlabeled pre-existing object still goes Create, 409, Get, then the `isManaged` refusal. A namespace that belongs to another control plane is not written (w6/m39). Each assertion fails against today's `applyObject`.
2. A test: a pass prunes obsolete NetworkPolicies and RoleBindings only in its own namespaces. An object in a namespace this control plane does not own survives, even when it carries the managed-by label.
3. On a `dev-N` environment: a hand-deleted `default-deny` NetworkPolicy is back within one resync. A new workspace's namespaces exist before its first create answers (w2/026). An environment isolation toggle still converges inside its request ([w4/648](../../w4/done/648.md)).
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
- **Cause:** `NamespaceReconciler.ReconcileOnce` (`lego/backend/internal/store/namespaces.go`) runs every 60 seconds (`defaultNamespaceResync`) on both replicas, started once in `lego/backend/cmd/api/main.go` with no lock. `applyObject` creates first and reads only on `AlreadyExists`. [w4/648](../../w4/done/648.md) stopped the no-op Updates but kept the Create and the Get.
- **Goal linkage:** pillars 1, 2 and 4 ([ADR008](../../../docs/ADR008-vision.md)). Every API answer that reads Kubernetes, every operator reconcile, every deploy and the scheduler share these API servers and etcd.
- **Expected outcome:** about 160 fewer API requests a second and most of etcd's write path freed. The reconciler's cost grows with the number of kinds, not with workspaces × objects × replicas. At 1,000 workspaces today's code would send about 1,900 requests a second.
- **Why now:** it is the largest single load on the shared control plane, and it grows with every new workspace. [m1089](../blocked/m1089/README.md) t003's profile of bex-api may show this loop; if it does, it points here instead of filing a new item.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantic or error shape changes. The namespaces, quotas and policies converge to the same objects.
- **Considered and left out (2026-12-14):**
  - **One replica per pass through `RunExclusive`:** it is a try-lock held only while a pass runs (`lego/backend/internal/store/advisory.go`), and the replicas tick out of phase, so both would still run. After t001 a pass is about five LISTs, so two replicas cost about 0.17 requests a second together.
  - **A longer resync:** a plan change never kicks this reconciler, so a quota widened by an upgrade waits for the next resync. Keep 60 seconds.
