# w35 · m1082 — Manual Deploy asks "Cancel in-progress deploy?" under Override and offers Render's items per service type

**Worker:** worker35 **Goal:** in an Override workspace a deploy click that would cancel a running deploy asks first, and the Manual Deploy menu offers Restart and build deploys exactly where Render's does **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's "Cancel in-progress deploy?" confirmation under Override, on every Manual Deploy item — **DONE** | 60m | — |
| [t002](done/t002.md) | The same confirmation on a build source's deploy-to-services actions — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Menu items per service type and state: no Restart on static sites; an existing build stays deployable when pipeline minutes are spent — **DONE** | 30m | — |
| [t004](done/t004.md) | Locales and ADR018 rows — **DONE** | 15m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- In a workspace whose Overlapping Deploy Policy is Override, with a deploy in progress, every Manual Deploy item that starts a deploy and every build-source deploy-to-service action first opens "Cancel in-progress deploy?" with Render's text; Never mind sends nothing.
- Under Wait, or with no deploy in progress, no confirmation appears.
- A static site's Manual Deploy menu has no Restart service.
- With pipeline minutes used up, a build-source-linked service can still deploy an existing build from the menu.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of Render's dashboard bundle `index-DPzq91A4.js` (read 2026-12-10), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** nobody cancels a running deploy by accident, and the menu offers only actions Render offers.
- **Why now:** in an Override workspace one click silently cancels a running deploy; the fix is dashboard-only and cheap.
- **Render parity task:** included, because the dashboard changes.

## Evidence

- Render: public dashboard bundle (`https://dashboard.render.com/assets/index-CyDLP_q0.js`, chunk `index-C1TLYQNg.js`, read as text 2026-12-14 via `scripts/lib/render_dashboard_ops.py`):
  - `Qle` / `ex().confirmThenDeploy` (`Cancel in-progress deploy?`, shown when `deployHandling === CANCEL_AND_DEPLOY_LATEST` and an in-progress deploy exists) has exactly two callers across all 504 chunks: (1) service Manual Deploy (`eG` / `Mye`) and (2) Build Source Services tab (`oue`) per-row deploy menu (`ble` / `nue`: `Deploy latest build` and `Deploy a specific build`).
  - Render's `Manual Build` (`Yce` / `Kce`), `Rebuild and deploy` (`c8` / `Uce` = `BuildAndDeployLinkedServices`) and Build Detail (`ArtifactDrawer`) never open `Cancel in-progress deploy?` (they start a new carrier build via `buildArtifactSourceV2`, which in bex creates `awaiting_build` rows on linked services rather than canceling an in-flight deploy immediately, or have no deploy action).
- Triage & deviations:
  - `t001` and `t003` (`ManualDeployButton` Override confirmation, static-site Restart removal, and spent-minutes menu behavior) were already substantially landed by `w4/m993` (`4b580e2596`). Extracted shared `findInProgressDeployForOverride` (`dashboard/src/features/deploys/lib/override-deploy.ts`), `OverrideDeployConfirmDialog` (`dashboard/src/features/deploys/components/override-deploy-confirm-dialog.tsx`), and `SpecificBuildPicker` (`dashboard/src/features/services/components/specific-build-picker.tsx`); skipped `useServerActions` when `!offersRestart`; and filled the remaining test gaps (image/build-source Override flows, link href assertions, and spent-minutes click-through build deploy).
  - `t002`: instead of adding a Render-divergent modal to `rebuild-and-deploy-dialog.tsx` / `manual-build-menu.tsx` / `build-detail-page.tsx`, implemented Render's Build Source Services tab per-row deploy menu (`ble` / `nue`: `Deploy latest build` and `Deploy a specific build…`) in `BuildSourceServicesTab` (`build-source-service-deploy-menu.tsx` + `use-build-source-service-deploy.ts`) using the shared `OverrideDeployConfirmDialog`, `findInProgressDeployForOverride`, and `SpecificBuildPicker`.
- Render parity (t005): compared against `index-C1TLYQNg.js` (2026-12-14) and recorded in `docs/ADR018/deploys.md` (Trigger a deploy row). No REST, GraphQL, or MCP change needed. Remaining Services tab differences documented on the row: bex does not yet query each row's running build to disable `Deploy latest build` when already running the latest build, checks Override on linked cron jobs as well as servers, and allows deploying succeeded builds of image build sources where Render's `ble` still says "Image builds can't be deployed from here yet."
- Simplify (t006): replaced duplicated `resourceDecision`/`gateAction`/`gateReason` logic with `projectionReason`, shared `deployBlockedMessageKey`/`serviceDeployBlockedReason` in `linked-services.ts` (eliminating duplicate suspension-key table in `rebuild-and-deploy-dialog.tsx`), and moved the tab-level deploy controller into `useBuildSourceServiceDeploy` + `BuildSourceServiceDeployDialogs` so a Build Source with up to 150 linked services mounts one mutation pair and zero idle dialogs while satisfying `react-hooks/refs`.
- Verification (t007): `yarn lint` (typecheck, eslint, knip — 0 errors) and `yarn test` in `dashboard/` (1103 files / 17304 tests passed, including `manual-deploy-button.test.tsx`, `build-source-service-deploy-menu.test.tsx`, `build-source-services-tab.test.tsx`, `build-source-tabs.test.tsx`, and all 1141 i18n locale-parity tests); `bash scripts/docs-links-validate.sh` and `python3 scripts/pm-board-validate.py` exited 0.
