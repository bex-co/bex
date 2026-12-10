# w5 · m928 — Shell, SSH and Maintenance Mode follow the plan a service's instances run, and so do the dashboard's Free notices

**Worker:** worker5 **Goal:** a saved plan change can neither unlock a live paid-only feature on a Free-running service nor take one away from a paid-running service before the deploy that applies it, on REST, GraphQL, MCP, the SSH gateway and the dashboard. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Shell and SSH follow the running plan | 1h15m | — |
| [t002](t002.md) | Maintenance Mode can be turned on only while both the running and the saved plan are paid | 45m | — |
| [t003](t003.md) | The dashboard's Shell dialog, SSH remedy and Free notices read the running plan | 1h30m | t001 |
| [t004](t004.md) | Render parity | 20m | t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h45m**.

## Definition of done

1. On production in `bex-canary`, with a disposable Free web service: after REST `PATCH /v1/services/{id}` `{"serviceDetails":{"plan":"starter"}}` (save-only), REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession` and an SSH connection are refused with an answer naming the saved plan to deploy, and turning Maintenance Mode on is refused on REST, GraphQL and MCP; after `POST /v1/services/{id}/deploys` applies Starter, Shell connects.
2. On a disposable Starter web service: after a save-only `plan: free`, Shell and SSH still connect and turning Maintenance Mode on is refused; turning it off succeeds.
3. The dashboard shows each case: the Shell tab's upgrade dialog and SSH remedy, the Free Metrics page and the Free usage and auto-sleep notices follow the running plan; the pre-deploy hint follows the saved plan.
4. ADR018 § Services & lifecycle rows SSH into a running instance, Tenant-facing Maintenance Mode and Change instance plan / type record it, and w34-routine/385 is closed by this milestone.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-09, round 16: compute-plan changes), filed by `/pmx them to w5`; read at `origin/main@e4f90afd1d` and re-checked at `b4c45f341d`. Item 1. Absorbs [w34-routine/385](../../w34-routine/done/385.md) (moved to `w34-routine/done/` as source evidence; not fixed by the move). The dashboard surfaces in t003 are this round's own finding.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). [render.com/docs/compute-plans](https://render.com/docs/compute-plans): "The Update service endpoint does _not_ trigger a new deploy" and "your service's compute plan does not change until the first successful deploy _after_ you update it". bex saves a plan change for the next deploy since w6/m609 and reads the running plan with `App.RunningTier()` (`lego/types/v1alpha1/app_types.go`); billing and Free hours (w6/m609), edge caching (w2/m770) and scaling (w6/m795) follow it, and disks are w35/m825 (parked). The operator is already right: its reconcile substitutes the running release's spec in memory (`withPendingReleaseView`, `lego/operator/internal/controller/app_controller.go`).
- **Expected outcome:** paid-only live features cannot be unlocked by a saved plan alone, and a saved downgrade does not take away what the service still runs and pays for.
- **Why now:** Shell, SSH and Maintenance Mode are the live features still judged on the saved plan after w6/m609, w2/m770 and w6/m795; Maintenance Mode takes effect at the save, so a $0 Free service can run a paid-only feature today.
- **Recommendations recorded in place of open decisions (not user decisions):** Shell and SSH follow the running plan alone, because they are live features of the running instance (Render's ssh and free pages with the compute-plans rule); enabling Maintenance Mode needs both plans paid, w6/m795's convention. Render's API behavior under a pending plan change is not captured (that needs a Render account, the `w10/blocked/002` gate), so ADR018 records both as unverified.
- **Render parity:** included (t004): REST, GraphQL, MCP, the SSH gateway and the dashboard.
