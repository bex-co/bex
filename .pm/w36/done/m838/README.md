# w36 · m838 — Dashboard Build Source Services tab: multi-select `Link services` modal with eligibility reasons, Protected Environment warning, 150-service cap, and auto-deploy on link

**Worker:** worker36 **Goal:** Promote `w3-routine/200` and upgrade the Build Source Services tab from a single-service dropdown (`deploy: false`) to Render's searchable multi-select **Link services** modal with per-service eligibility classification, Protected Environment warning banner, 150-linked-services cap, and auto-deploy-on-link batch orchestration, closing the last three `partial` Build Sources operations in `docs/render-artifacts/dashboard-operations.md`. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                        | est   | depends_on |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----- | ---------- |
| t001 | Enforce Render's 150-linked-services cap per Build Source in backend link paths and expose required GraphQL eligibility fields — **DONE**                    | 45m   | —          |
| t002 | Implement client eligibility classifier and searchable multi-select `LinkServicesModal` (`Service`, `Environment`, `Auto-deploy`) with 150-cap UI — **DONE** | 1h15m | t001       |
| t003 | Wire Protected Environment warning banner, footer deploy count, and Render's batch auto-deploy-on-link orchestration — **DONE**                              | 1h    | t002       |
| t004 | Add 8-locale translations, `build-source-services-tab.test.tsx` coverage, and flip `dashboard-operations.md` rows to `matched` — **DONE**                    | 45m   | t003       |
| t005 | Render parity — **DONE**                                                                                                                                     | 25m   | t004       |
| t006 | Simplify — **DONE**                                                                                                                                          | 20m   | t005       |
| t007 | Test coverage — **DONE**                                                                                                                                     | 35m   | t005, t006 |
| t008 | Closeout — **DONE**                                                                                                                                          | 15m   | t007       |

## Definition of done

- Backend link paths (`LinkBuildSource`, `CreateBuildSource`, Blueprint sync) enforce Render's 150-linked-services ceiling per Build Source consistently across REST, GraphQL, and MCP.
- The Build Source Services tab's **Link services** button is disabled with Render's tooltip (`"A Build Source can have at most 150 linked services."`) when `serviceLinks.length >= 150` or lacking permission to manage the Build Source.
- Opening **Link services** renders Render's searchable multi-select table (`Service`, `Environment`, `Auto-deploy`): unsearched shows linkable services plus a summary sentence (`Not seeing a service? …`) counting each ineligible reason; searching includes disabled ineligible rows with per-row tooltip reasons (`Already linked to this Build Source`, `Already linked to a different Build Source`, `In a different project`, `Not in a project`, `In a different region` for Git sources, `Uses a different runtime than this Build Source`, `Has no start command`, `Static sites can't link to a Build Source`, `You don't have permission to change this service`).
- Selecting any service in a Protected Environment renders Render's inline warning banner naming the affected protected environment(s).
- Footer shows `N services will deploy right away` for selected non-suspended auto-deploy-on services; submitting links Servers and CronJobs in batch (on a Git source, linking one auto-deploying service first so one shared build starts before fanning out the rest up to 6 concurrent) with `deploy: svc.autoDeploy && !svc.suspended` instead of hardcoded `false`, surfacing per-service errors and linked/auto-deploy-off/suspended counts.
- All 8 dashboard locales carry the new strings, `yarn lint && yarn test` (`dashboard/`) and `go test ./internal/apps/...` (`lego/backend/`) pass, and `LinkableServices`, `LinkServerToBuildSource`, and `LinkCronJobToBuildSource` flip from `partial` to `matched` in `docs/render-artifacts/dashboard-operations.md`.

## Source + Goal linkage

- **Source:** Promotes [`w3-routine/200`](../../../w3-routine/done/200.md) (captured from Render's `index-C1TLYQNg.js` bundle, 2026-12-06); closes the last three `partial` Build Sources rows in [docs/render-artifacts/dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md) and [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and dashboard UX parity.
- **Expected outcome:** Users migrating multiple services onto a shared Build Source can search, see exact eligibility reasons and Protected Environment warnings, and batch-link + deploy in one Render-parity flow.
- **Why now:** Render shipped these three operations in its 2026-12-03 bundle; they are the only remaining `partial` Build Sources entries in `dashboard-operations.md`.
- **Open recommendation (not user sign-off):** Omit Render's `Pull request previews are on` ineligible bucket because PR previews are a signed-off non-goal (`.pm/DO_NOT_DO.md`); keep every applicable Render eligibility rule verbatim.
- **Render parity task:** Included (`t005`) because this milestone changes backend link limits, GraphQL/UI flows, and `dashboard-operations.md` parity rows.
