# w35 · m1083 — The service header shows Render's Auto-Deploy disabled banner with its reason

**Worker:** worker35 **Goal:** after a rollback or a specific-commit deploy turns Auto-Deploy off, every service page says so and why, as Render's does, and a service whose owner turned it off shows no banner **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Serve why Auto-Deploy was turned off: GraphQL `Service.autoDeployDisabledReason` — **DONE** | 60m | — |
| [t002](done/t002.md) | Render's banner in the service layout, with its copy, reasons and placement — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Keep w10/m375's manual-only variant and update ADR018 — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t005, t006 |

## Definition of done

- After a dashboard rollback, every service tab except Logs, Metrics, Shell and the deploy pages shows "Auto-Deploy has been disabled to prevent accidental deploys." with "This service was rolled back to a previous deploy." and an Auto-Deploy Settings button; after Deploy a specific commit it reads "This service was deployed with a specific commit."
- Turning Auto-Deploy back on removes the banner; a service whose owner set Auto-Deploy Off shows none.
- A service whose pushes cannot reach bex keeps the manual-only banner.
- GraphQL `Service.autoDeployDisabledReason` answers `rollback`, `manual_deploy` or null.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of Render's dashboard bundle `index-DPzq91A4.js` and render.com/docs/rollbacks (read 2026-12-10), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a rollback's safeguard is visible wherever the owner is in the service, and an owner who chose Off is not told otherwise.
- **Why now:** today the safeguard is invisible outside the Deploys page and the banner misreads an owner's own choice; Render's wording is now readable, which removes the reason w3-routine/064 wrote its own.
- **Related:** w10/m375 (blocked) owns the manual-only variant of the same banner; this milestone keeps it.
- **Render parity task:** included, because GraphQL and the dashboard change.

## Evidence

- Render: render.com/docs/rollbacks: "Triggering a rollback in the Render Dashboard automatically disables autodeploys for the service."; bundle `index-DPzq91A4.js` service layout banner (condition and copy above).
- bex: `dashboard/src/features/deploys/components/deploy-history-view.tsx:49-62`, `dashboard/src/features/deploys/lib/auto-deploy-off.ts:10`, `lego/backend/internal/core/audit.go:903-905`, `lego/backend/internal/api/testdata/schema.graphql:3696`.

## Outcome (2026-12-14)

- Triage found `w4/m992` (`e08c7b464f`) already shipped `AnnotationAutoDeployDisabledReason`, GraphQL `Service.autoDeployDisabledReason`, and an initial `AutoDeployDisabledNotice`, but left real parity and DoD gaps verified against Render's live public bundle (`index-CyDLP_q0.js` / `index-C1TLYQNg.js`, read 2026-12-14):
  - **t001:** Switched `Service.autoDeployDisabledReason` from `gqlutil.StrField` to `gqlutil.OptionalStrField` so GraphQL answers `null` instead of `""`; gated immediate rollback's reason stamp (`openSelectedRelease`) on `a.Spec.AutoDeploy` under the trigger lock so rolling back an owner-Off service never stamps `rollback`; cleared the reason on Blueprint `AutoDeployTrigger` changes; added `autoDeployDisabledReason` to `SetAutoDeploy` and `SetAutoDeployTrigger` dashboard mutations.
  - **t002:** Styled `AutoDeployDisabledNotice` as a warning alert with a secondary small button linking to `${base}/$serviceId/settings#deploy` (fixing static sites), kept it visible alongside Maintenance Mode (`Lye` `renderBanners`), omitted it on cron jobs (`VC`), added skeleton reservation, wired `#deploy` onto `<DeployCard>` inside `BuildDeploySection` + `useScrollToHashedSection`, and removed the owner-Off banner from Deploys (`HW` has none).
  - **t003:** Kept `w10/m375`'s "Deploys are manual" banner on Deploys for `pushDeliveryMethod: unavailable` (`showsManualOnlyBanner`), removed the four unused `deploys.autoDeployOff*` keys in all eight locales, and updated `docs/ADR018/deploys.md`.
  - **t004–t007:** Verified Render bundle parity (REST/MCP unchanged), ran `/simplify` (`disableAutoDeployWithReason`, `AutoDeployDisabledBannerReason`, hash-reset cleanup, unified scroll test), expanded backend and dashboard tests, and closed out.
