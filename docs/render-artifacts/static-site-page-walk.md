# Static-site page walk — bex vs Render `/static/<id>` (w5/m57/t004)

Live side-by-side of bex's static-site dashboard page against Render's `dashboard.render.com/static/<id>`, confirming the m57 parity work (canonical `/static/<id>` URL, Events-first IA, Region-free Settings). bex side captured 2026-07-30 driving the offline dashboard (`yarn dev:local`, the `docs-site` `static_site` fixture in `scripts/local-bex.mjs`, which carries `region: "fsn1"` so the Region-gating is actually exercised). Render side from the 2026-07-28 live capture referenced by the milestone + `docs/render-artifacts/dashboard-routes.md`. Screenshot: `.playwright-mcp/m57-static-events-landing.png`.

**Amended 2026-12-11 (w4/841): Render now leads a static site with Deploys.** Render's public dashboard bundle (entry `index-srwP8GAU.js`, read 2026-12-11) builds one service sidebar for every type, a static site's included (`KW`; find it by ``title:UW[`/deploys`]``): Deploys, selected on the bare URL, a deploy's page and its Confirm Rollback, then Settings; Monitor: Events, Logs (not for a static site), Metrics; Manage: Compute (not for a static site), Environment, Shell (not for a static site), Previews, Disk (not for a static site), One-Off Jobs (behind a type check), and a static site's Redirects/Rewrites and Headers. Its service tree's `*` route draws the Deploys list (`BW`, "Search deploys and commits") on the bare `/static/<id>`, with no static-site check, and replaces any path it does not route with that bare URL. No signed-in walk of a Render static site was possible, so the rows below follow the bundle. bex now gives a static site Deploys, Settings | Monitor: Events, Metrics | Manage: Environment, Redirects/Rewrites, Headers, and lands `/static/<id>` on `/static/<id>/deploys`. The Events-first rows below are the 2026-07-30 record, corrected in place.

## Surfaces

| Surface | Render `/static/<id>` | bex `/static/<id>` | Verdict |
| --- | --- | --- | --- |
| URL scheme | `/static/<id>` + `/{events,settings,metrics,env,...}` | `/static/docs-site/{events,settings,metrics,env,redirects,headers}` | match |
| Reverse alias | n/a (Render has one scheme) | `/services/<static-id>` → `/static/<id>/deploys` (loop-free canonicalize; `/events` until w4/841) | match¹ |
| Bare-URL land | Deploys, drawn at the bare URL (Events in the 2026-07-28 capture) | `/static/docs-site` → `/static/docs-site/deploys` (w4/841; `/events` until then) | match |
| Sidebar top | Deploys, Settings (Events, Settings in the 2026-07-28 capture) | Deploys, Settings (w4/841) | match |
| Sidebar Monitor | Events, Metrics (no Logs — static has no runtime) | Events, Metrics (w4/841) | match |
| Sidebar Manage | Environment, Redirects/Rewrites, Headers | Environment, Redirects/Rewrites, Headers | match |
| Deploys tab | Deploys lists the site's deploys and stays selected on a deploy's page (the 2026-07-28 capture had no Deploys tab) | Deploys at `/static/<id>/deploys`, selected on `/static/<id>/deploys/<dep>` (w4/841) | match |
| No runtime nav | no Shell / Scaling | no Shell / Scaling / Plan (Plan is bex-only, gated out for static) | match |
| Settings | General (name), Build, Deploy, Static (publish + edge rules), Custom Domains, Networking, Notifications, Suspend, Danger | same sections; **no Region row**, **no Instance Type row** | match |
| Header | type eyebrow + name + status; no instance/plan chip | "Static Site" eyebrow + name + Running; Manual Deploy; **no Connect button** | match² |

¹ bex extension over Render — bex keeps `/services/<id>` resolving for every type so old links/bookmarks land; a static id bounces to its canonical `/static` base.

² **Drift found + fixed in this milestone (t005):** the shared service header rendered a "Free" instance-type/plan chip linking to `/services/<id>/plan`. For a static service that link canonicalizes to `/static/<id>/plan`, which has no route → 404 ("Page not found"). Render's static header has no plan/instance concept, and `service-detail-header.tsx`'s own comment already said the chip should render "only for compute types" — the `!isStaticSite` gate was simply missing. Gated in t005.

## Intentional exclusions (not drift)

- **Previews / PR Previews** — DO_NOT_DO #27; absent by design on both the sidebar and Settings.
- **Plan tab** — bex-only (Render folds instance type into scaling/settings); gated out of the static sidebar and, now, the static header chip.

## Console noise (not a defect)

The offline walk logs Apollo `Missing field 'internalAddress'/'displayName'/…` cache warnings and TanStack router-devtools errors — both are `local-bex` fixture / devtools artifacts, not app behavior. A hard load of any real route (Settings, Redirects, Headers, Metrics) renders 0 app errors.
