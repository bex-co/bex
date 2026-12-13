# w35 · m1083 — The service header shows Render's Auto-Deploy disabled banner with its reason

**Worker:** worker35 **Goal:** after a rollback or a specific-commit deploy turns Auto-Deploy off, every service page says so and why, as Render's does, and a service whose owner turned it off shows no banner **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Serve why Auto-Deploy was turned off: GraphQL `Service.autoDeployDisabledReason` | 60m | — |
| [t002](t002.md) | Render's banner in the service layout, with its copy, reasons and placement | 60m | t001 |
| [t003](t003.md) | Keep w10/m375's manual-only variant and update ADR018 | 20m | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 15m | t005, t006 |

## Definition of done

- After a dashboard rollback, every service tab except Logs, Metrics, Shell and the deploy pages shows "Auto-Deploy has been disabled to prevent accidental deploys." with "This service was rolled back to a previous deploy." and an Auto-Deploy Settings button; after Deploy a specific commit it reads "This service was deployed with a specific commit."
- Turning Auto-Deploy back on removes the banner; a service whose owner set Auto-Deploy Off shows none.
- A service whose pushes cannot reach bex keeps the manual-only banner.
- GraphQL `Service.autoDeployDisabledReason` answers `rollback`, `manual_deploy` or null.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of Render's dashboard bundle `index-DPzq91A4.js` and render.com/docs/rollbacks (read 2026-12-10), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a rollback's safeguard is visible wherever the owner is in the service, and an owner who chose Off is not told otherwise.
- **Why now:** today the safeguard is invisible outside the Deploys page and the banner misreads an owner's own choice; Render's wording is now readable, which removes the reason w3-routine/064 wrote its own.
- **Related:** w10/m375 (blocked) owns the manual-only variant of the same banner; this milestone keeps it.
- **Render parity task:** included, because GraphQL and the dashboard change.

## Evidence

- Render: render.com/docs/rollbacks: "Triggering a rollback in the Render Dashboard automatically disables autodeploys for the service."; bundle `index-DPzq91A4.js` service layout banner (condition and copy above).
- bex: `dashboard/src/features/deploys/components/deploy-history-view.tsx:49-62`, `dashboard/src/features/deploys/lib/auto-deploy-off.ts:10`, `lego/backend/internal/core/audit.go:903-905`, `lego/backend/internal/api/testdata/schema.graphql:3696`.
