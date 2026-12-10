# w5 · m931 — Moving onto Free, and Blueprints that leave out `plan`, are checked against the plan the service will run

**Worker:** worker5 **Goal:** no plan change, Blueprint sync or Blueprint export leaves a Free web service holding a paid-only setting that Render's own validation refuses. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A Blueprint that leaves out `plan` is checked against the service's own plan | 1h15m | — |
| [t002](t002.md) | A move to Free is refused while a maintenance page URI is stored, and exports never carry one on Free | 1h30m | — |
| [t003](t003.md) | Render parity | 20m | t001, t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003, t004 |
| [t006](t006.md) | Closeout | 10m | t005 |

Total: **6 tasks, about 4h**.

## Definition of done

1. For an existing Free web service, each plan-gated field in a Blueprint that leaves out `plan` is refused with the same located error as `plan: free`, on REST, MCP and GraphQL validate, plan and sync.
2. No surface moves a web service holding a `maintenanceMode.uri` to Free, and `generate_blueprint` → `validate_bex_yml` round-trips for every service in `bex-canary` on production.
3. ADR018 § Deployment sources & IaC: Blueprint / `render.yaml` IaC and § Services & lifecycle: Tenant-facing Maintenance Mode record it; w34-routine/338 and 397 are closed by this milestone.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-09, round 16: compute-plan changes), filed by `/pmx them to w5`; read at `origin/main@e4f90afd1d` and re-checked at `b4c45f341d`. Item 4. Absorbs [w34-routine/338](../../w34-routine/done/338.md) and [w34-routine/397](../../w34-routine/done/397.md), moved to `w34-routine/done/` as source evidence; not fixed by the move.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). [render.com/docs/compute-plans](https://render.com/docs/compute-plans): "The Update service endpoint does _not_ trigger a new deploy" and "your service's compute plan does not change until the first successful deploy _after_ you update it". bex saves a plan change for the next deploy since w6/m609 and reads the running plan with `App.RunningTier()` (`lego/types/v1alpha1/app_types.go`); billing and Free hours (w6/m609), edge caching (w2/m770) and scaling (w6/m795) follow it, and disks are w35/m825 (parked). The operator is already right: its reconcile substitutes the running release's spec in memory (`withPendingReleaseView`, `lego/operator/internal/controller/app_controller.go`). [render.com/docs/maintenance-mode](https://render.com/docs/maintenance-mode): available only for paid web services.
- **Expected outcome:** no write, sync or export leaves a configuration that Render's validation would refuse.
- **Why now:** the last paths that save a paid-only setting on a service moving to Free; an invalid export breaks the Blueprint round trip Render's CLI and Terraform provider rely on.
- **Recommendation recorded in place of an open decision (not a user decision):** a Free web service that already holds a URI exports without it and its read reports it, rather than the export failing.
- **Render parity:** included (t003): REST, GraphQL, MCP and Blueprints.
