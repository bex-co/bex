# w10 · m778 — A control-plane restore or a wrong database never deletes a running service

**Worker:** worker10 **Goal:** bex-api's projector and namespace pruner delete an App CR or a tenant namespace only when the control-plane database records that the service or workspace was deleted. Pointing bex-api at an empty, re-created, restored-to-an-earlier-time or foreign database deletes nothing: every tenant pod keeps running, the refusal is counted and alerts, and an ordinary delete still removes its App within one pass. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Design: the projector and the namespace pruner delete only what the database records as deleted — **DONE** | 30m | — |
| [t002](done/t002.md) | Store: a deleted service or workspace leaves a tombstone, whatever path deleted it — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | The projector and the namespace pruner delete only tombstoned objects, and a breaker refuses a mass delete — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Restore safety: `BEX_CP_PRUNE_PAUSED`, a control-plane restore runbook, `bex-db` guarded against deletion, stale statements fixed — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Alert and panel for a refused prune — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Drill on dev-10: an empty database and an earlier restore delete nothing; a real delete still does — **DONE** | 1h15m | t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 6h25m**.

## Definition of done

1. On `dev-10`, pointing bex-api at an empty migrated database, and at a copy restored to before 5 services and a workspace were created, deletes no App CR and no namespace; every tenant pod keeps running; `bex_cp_prune_refused_total` counts the kept objects and `BexControlPlanePruneRefused` evaluates firing.
2. Deleting a service through REST, and deleting a workspace, still removes its App CR and namespace within one projection pass.
3. Tests cover the tombstone rule (empty database, missing rows, tombstoned rows), the breaker and `BEX_CP_PRUNE_PAUSED`; `cd lego/backend && go test ./...`, `make test` and `make lint` pass.
4. `docs/runbooks/control-plane-restore.md` exists and ADR031's restore section links it; the `bex-db` Cluster carries `Delete=false`.
5. Production carries the change and `bex_cp_prune_refused_total` stays 0 through 24 h of normal traffic (any non-zero value is triaged before closing).

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w10 for only one aspect of render parity (focus on the deep core values)` (2026-12-04, Render's "the service stays up" promise, item 1), filed by `/pmx 1,2,5 to w10` after a re-verification on `origin/main` `e9f9c5a1fa`: `reconciler.go:903-928` and `namespaces.go:477-509` delete on a bare not-found; `store.go:1780` hard-deletes; ownership is `BEX_CP_IDENTITY` alone; the re-verification also found that `bex-db` bootstraps with `initdb` and has no Argo CD `Delete=false` (`deploy/gitops/charts/bex-postgres/cluster.yaml:41`), so an empty database is reachable without any restore.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): Render's platform maintenance "never changes a service's configuration details or compute plan" ([platform-maintenance](https://render.com/docs/platform-maintenance)); an operation on bex's own database must never delete a customer's service.
- **Expected outcome:** Restoring the control-plane database to an earlier time, re-creating it empty, or pointing bex-api at the wrong one raises an alert and deletes nothing; the operator decides each kept orphan with the runbook.
- **Why now:** A namespace delete takes the workspace's datastores and their volumes, so this failure loses data, not only uptime; registration is open, so the workspaces at risk are customers'; the fix is about 6 h.
- **Recommendations recorded (not user decisions):** Tombstone-based deletion replaces the proposal's install-id label (t001 confirms or reverses it), on the principle that an absent row is not evidence of a delete; the breaker bound is t001's choice.
- **Render parity:** omitted: no REST, GraphQL, MCP or dashboard change; the work is projector internals, operations config and docs.

## Drill record (t006, dev-10, 2026-12-04)

bex-api built from this milestone's tree on `dev-10` (`BEX_CP_IDENTITY=dev-10`; projector resync 30 s, namespace resync 60 s; status-watch kicks add projector passes). Fixtures: one disposable Kratos user and three workspaces, A (disposable, 5 `traefik/whoami` services), B (disposable, 1 service) and C (disposable, 5 services), every pod Running before each step. Each step compared App CR, namespace and pod UIDs, phases and restart counts with the step's baseline, and read `bex_controlplane_prune_refused_total` from bex-api's `/metrics` every 15 s.

1. **Empty database** (23:26:21Z). bex-api restarted on a new, empty database in dev-10's `bex-db` Cluster, migrated on startup. After 3 namespace passes and 10 projector passes (2 min): A's and B's 6 App CRs, 4 namespaces and 6 pods unchanged (same UIDs, 0 restarts). Counter: `app/no_tombstone` 60 (6 × 10 passes), `namespace/no_tombstone` 12 (4 × 3 passes). One `controlplane: keeping` log line per object.
2. **Restore to before a workspace and 5 services existed** (23:30:02Z). Dump at 23:29:06Z with A and B in it, then C and its 5 services created, then the dump restored into a new database and bex-api cut over to it. After 3 namespace passes: all 11 App CRs, 6 namespaces and 11 pods unchanged. The counter counted C alone, `app/no_tombstone` 50 (5 × 10) and `namespace/no_tombstone` 6 (2 × 3), with one log line per C object. A and B, whose rows the copy held, refused nothing and kept projecting.
3. **Ordinary deletes on the live database** (23:32:42Z). A REST `DELETE /v1/services/{id}`: its App CR gone in 1 s. A row-only delete through the internal API (`DELETE /v1/apps/{id}`), which leaves the CR to the projector's tombstone path: gone in 1 s. GraphQL `deleteWorkspace` of B: its App CR gone in 1 s, both namespaces deleting at once. Later, `deleteWorkspace` of C (5 services, one workspace, within the breaker bound): all its App CRs gone and its namespaces deleting within 2 s. The counter stayed absent throughout; `projection_tombstones` held exactly the deleted ids.
4. **Alert.** `promtool test rules` with the real `alerting_rules.yml`, fed the 87 counter samples the drill read every 15 s: `BexControlPlanePruneRefused` silent before step 1, firing for `kind=app` and `kind=namespace` (`reason=no_tombstone`, critical) 90 s into step 1 and 90 s into step 2, and resolved 11 minutes after the last refusal on the live database.
5. **Cleanup.** Workspaces A and C deleted through `deleteWorkspace`, the identity deleted through Kratos' admin API, the three drill databases dropped; dev-10's `bex` database holds no tenant or app.

Definition of done: items 1 and 2 hold on dev-10 (steps 1 to 4); item 3 holds (`go test ./...` with real Postgres, `make test`, `make lint`); item 4 holds (`docs/runbooks/control-plane-restore.md`, ADR031's link, `Delete=false`); item 5 waits for production.

## Parked 2026-12-04

t001–t008 are done and on `main` (`4789412657`). DoD 1–4 hold (the drill record above, the suites, the runbook and `Delete=false`). DoD 5 needs production: the pin must carry `4789412657`, and `bex_controlplane_prune_refused_total` must stay 0 through 24 h of normal traffic after that rollout. When the gate clears: confirm the pin's `deploy.yml` run deployed bex-api, read `sum by (kind, reason) (increase(bex_controlplane_prune_refused_total[24h]))` from production Prometheus for the 24 h after the rollout (`bash scripts/ops/fetch-app-kubeconfig.sh`, then a port-forward to the `monitoring` Prometheus), and triage any non-zero value with [the runbook](../../../../docs/runbooks/control-plane-restore.md) before closing. A delete committed before migration 0364 left no tombstone, so an object still standing from one shows up as `no_tombstone` at the rollout. Also confirm `schema_migrations` reached 363 and the live `bex-db` Cluster carries `Delete=false`, then run t009.

## Unblocked (2026-12-06)

- **Affected:** w10/m778 t009.
- **Source:** verified evidence. Both gates cleared: `git merge-base --is-ancestor 4789412657 4fe8b6138cc7` exits 0 (production first carried `4789412657` at pin `34931b9411e2`, `d5946b6034`, `2026-12-05T04:22:31Z`, `deploy.yml` run `47475877868`, and currently runs pin `4fe8b6138cc7`, `06af5b7515`, `2026-12-06T06:53:51Z`, `deploy.yml` run `47617736810`), and the date gate `2026-12-06T06:00Z` passed (checked `2026-12-06T08:40Z`, >28 h after rollout).
- **Remaining gates:** none.
- **Next:** read `bex_controlplane_prune_refused_total` over the 24 h+ window in production Prometheus, verify `schema_migrations` (past 0364) and the live `bex-db` Cluster's `Delete=false`, and close t009.

## Closed (2026-12-06)

DoD 5 verified in production at `2026-12-06T08:40Z` (>28 h after pin `34931b9411e2` rolled out `4789412657` on `2026-12-05T04:22Z`; live `bex-api` running 2/2 replicas on pin `4fe8b6138cc7`, `ghcr.io/bex-co/bex-operator@sha256:18224b67480b84f0d0949bdedbfa22c993bd205985b3e3a59676dc521de6af96`):

- **Prometheus (`monitoring/prometheus-server`):** `sum by (kind, reason) (increase(bex_controlplane_prune_refused_total[24h]))`, `[30h]`, and `max_over_time(bex_controlplane_prune_refused_total[48h])` all returned empty (CounterVec never incremented: 0 refusals) while `job="bex-api"` stayed continuously scraped (2/2 replicas up, 11,690 `bex_controlplane_reconcile_pass_seconds_count` passes over 28 h). `BexControlPlanePruneRefused` alert rule is loaded (`health: ok`, `state: inactive`, 0 alerts). `bex-api` pod logs have zero `controlplane: keeping` lines.
- **Database (`bex-system` CNPG `bex-db`, primary `bex-db-2`, healthy):** `schema_migrations` is at version `372` (`dirty = false`, past migration `0364_projection_tombstones`); both `AFTER DELETE` triggers (`apps_record_projection_tombstone` on `apps`, `tenants_record_projection_tombstone` on `tenants`) are active; `projection_tombstones` recorded 147 app deletes (`2026-12-05T04:52:26Z`..`2026-12-06T08:25:55Z`) and 18 workspace deletes (`2026-12-05T04:43:48Z`..`2026-12-05T21:19:49Z`) with zero prune refusals.
- **Live Cluster protection:** `clusters.postgresql.cnpg.io/bex-db` carries annotation `argocd.argoproj.io/sync-options: SkipDryRunOnMissingResource=true,Delete=false`.

DoD 1–5 all hold (DoD 1–4 verified on `4789412657` and `dev-10`). Closed and moved to `done/m778/`.
