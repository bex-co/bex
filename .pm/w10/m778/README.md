# w10 · m778 — A control-plane restore or a wrong database never deletes a running service

**Worker:** worker10 **Goal:** bex-api's projector and namespace pruner delete an App CR or a tenant namespace only when the control-plane database records that the service or workspace was deleted. Pointing bex-api at an empty, re-created, restored-to-an-earlier-time or foreign database deletes nothing: every tenant pod keeps running, the refusal is counted and alerts, and an ordinary delete still removes its App within one pass. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Design: the projector and the namespace pruner delete only what the database records as deleted | 30m | — |
| [t002](t002.md) | Store: a deleted service or workspace leaves a tombstone, whatever path deleted it | 1h15m | t001 |
| [t003](t003.md) | The projector and the namespace pruner delete only tombstoned objects, and a breaker refuses a mass delete | 1h15m | t002 |
| [t004](t004.md) | Restore safety: `BEX_CP_PRUNE_PAUSED`, a control-plane restore runbook, `bex-db` guarded against deletion, stale statements fixed | 45m | t001 |
| [t005](t005.md) | Alert and panel for a refused prune | 30m | t003 |
| [t006](t006.md) | Drill on dev-10: an empty database and an earlier restore delete nothing; a real delete still does | 1h15m | t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 6h25m**.

## Definition of done

1. On `dev-10`, pointing bex-api at an empty migrated database, and at a copy restored to before 5 services and a workspace were created, deletes no App CR and no namespace; every tenant pod keeps running; `bex_cp_prune_refused_total` counts the kept objects and `BexControlPlanePruneRefused` evaluates firing.
2. Deleting a service through REST, and deleting a workspace, still removes its App CR and namespace within one projection pass.
3. Tests cover the tombstone rule (empty database, missing rows, tombstoned rows), the breaker and `BEX_CP_PRUNE_PAUSED`; `cd lego/backend && go test ./...`, `make test` and `make lint` pass.
4. `docs/runbooks/control-plane-restore.md` exists and ADR031's restore section links it; the `bex-db` Cluster carries `Delete=false`.
5. Production carries the change and `bex_cp_prune_refused_total` stays 0 through 24 h of normal traffic (any non-zero value is triaged before closing).

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w10 for only one aspect of render parity (focus on the deep core values)` (2026-12-04, Render's "the service stays up" promise, item 1), filed by `/pmx 1,2,5 to w10` after a re-verification on `origin/main` `e9f9c5a1fa`: `reconciler.go:903-928` and `namespaces.go:477-509` delete on a bare not-found; `store.go:1780` hard-deletes; ownership is `BEX_CP_IDENTITY` alone; the re-verification also found that `bex-db` bootstraps with `initdb` and has no Argo CD `Delete=false` (`deploy/gitops/charts/bex-postgres/cluster.yaml:41`), so an empty database is reachable without any restore.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): Render's platform maintenance "never changes a service's configuration details or compute plan" ([platform-maintenance](https://render.com/docs/platform-maintenance)); an operation on bex's own database must never delete a customer's service.
- **Expected outcome:** Restoring the control-plane database to an earlier time, re-creating it empty, or pointing bex-api at the wrong one raises an alert and deletes nothing; the operator decides each kept orphan with the runbook.
- **Why now:** A namespace delete takes the workspace's datastores and their volumes, so this failure loses data, not only uptime; registration is open, so the workspaces at risk are customers'; the fix is about 6 h.
- **Recommendations recorded (not user decisions):** Tombstone-based deletion replaces the proposal's install-id label (t001 confirms or reverses it), on the principle that an absent row is not evidence of a delete; the breaker bound is t001's choice.
- **Render parity:** omitted: no REST, GraphQL, MCP or dashboard change; the work is projector internals, operations config and docs.
