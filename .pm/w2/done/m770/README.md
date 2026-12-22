# w2 · m770 — Dashboard Edge Caching Settings UX & save-only plan parity: enable confirmation dialog, running-plan purge/pending state, and recent cache events

**Worker:** worker2 **Goal:** the dashboard's Settings → Edge Caching section matches Render's confirmation UX and honest save-only plan semantics: enabling or widening caching requires an explicit confirmation notice, operators can still purge a live cache after saving a Free downgrade, a saved profile on a Free-running service awaiting a paid-plan deploy shows honestly instead of snapping back to "None", Free services link to Compute, recent edge-cache activity is visible inline, and the Settings preloading skeleton + all 8 locales match. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Expose running-plan / saved-cache-profile state on GraphQL `Service` from `AppView` so the UI never mis-gates save-only plan changes — **DONE** | 45m | — |
| [t002](done/t002.md) | Add Render's enable/widen confirmation dialog in `EdgeCachingSection` and fix running-plan Purge + pending-deploy notice — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Add Free-plan link to Compute/Instance Type and compact recent edge-cache activity strip (`edge_cache_enabled`/`disabled`/`purged` via `serviceEvents`) — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Update `service-settings-skeleton.tsx` to match ready geometry (desktop + mobile), translate all 8 locale files, and update `edge-caching-section.test.tsx` + `docs/ADR018/services-lifecycle.md` L42 — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Cross-surface Render parity check (t005, 2026-12-04)

| Surface | Behavior verified | Render parity notes |
| --- | --- | --- |
| **REST** | `GET /v1/services/{id}` (`serviceDetails.cache.profile`, `serviceDetails.plan`), `PATCH /v1/services/{id}`, `POST /v1/services/{id}/cache/purge` unchanged and OpenAPI-validated (`TestGraphQLRunningPlanAndSavedCacheProfileAcrossPlanTransitions`, `TestSavedPlanLeavesTheCacheProfileViewOnTheRunningPlan`). | Matches Render's pinned OpenAPI spec (`runningPlan` and `savedCacheProfile` never leak into REST `serviceDetails`). |
| **GraphQL** | `Service.runningPlan` (`App.RunningTier`) and `Service.savedCacheProfile` (`spec.tier` + `spec.cacheProfile`) added alongside `plan` and `cacheProfile`; `setCacheProfile` and `purgeServiceCache` return all four fields so Apollo updates both active and saved state in place; `EdgeCacheEvents` queries `serviceEvents(type: "edge_cache_enabled,edge_cache_disabled,edge_cache_purged", limit: 5)`. | Additive GraphQL fields matching `serverCacheProfileQuery` / `serverCacheEvents` in `docs/render-artifacts/dashboard-operations.md`; schema golden updated and validated (`TestGraphQLSchemaMatchesTheGolden`, `schema-validity.test.ts`). |
| **MCP** | Unchanged (`—`). | Matches Render's official MCP server, which exposes no edge-caching tool. |
| **Dashboard Settings UI** | Confirmation dialog required before enabling (`no-cache` → `origin-controlled` / `origin-controlled-all`) or widening (`origin-controlled` → `origin-controlled-all`) caching, summarizing Render's `Cache-Control` and deploy-purge notices; disabling and narrowing save without the enable dialog. Paid-running + saved-Free keeps **Purge cache** enabled (including for `canOperate` Contributors; denied for Viewers) with a pending-stop notice; Free-running + saved-paid keeps `savedCacheProfile` visible with a pending-deploy notice; Free services link to `/services/$serviceId/compute`; recent `edge_cache_*` events display inline (up to 3 rows) with a link to `/services/$serviceId/events?et=EdgeCacheEnabled,EdgeCacheDisabled,EdgeCachePurged`; shared `edgeCachePlanState` keeps `EdgeCachingCardSkeleton` in exact parity across all 4 plan transitions and all 8 locales. | Follows live `render.com/docs/web-service-caching.md` § Setup step 3 and `dashboard-operations.md`; exact Render dialog wording and `serverCacheEvents` table columns remain uncaptured (`w10/blocked/002`), and global CDN delivery stays tracked in `w4/742`. |

## Definition of done

- Selecting `origin-controlled` or `origin-controlled-all` from `no-cache` (or widening from `origin-controlled` to `origin-controlled-all`) opens a confirmation dialog before calling `setCacheProfile`; dismissing it sends no mutation. Switching to `no-cache` (or narrowing `origin-controlled-all` → `origin-controlled`) saves cleanly without the enable warning.
- A paid-running service with a saved downgrade to Free keeps **Purge cache** enabled while `RunsEdgeCache` is true and shows that caching will stop on the next deploy; a Free-running service with a saved upgrade to a paid plan shows the saved profile as pending the next deploy instead of silently snapping back to "None".
- Free services display a link to the service's Instance Type / Compute page; services with edge-cache events show the latest purge/toggle status inline.
- `dashboard/src/features/services/components/service-settings-skeleton.tsx` matches the ready card geometry at desktop and narrow-mobile widths; all 8 locale files (`en`, `zh`, `de`, `es`, `ja`, `ko`, `pt`, `ru`) pass completeness checks; `cd dashboard && yarn lint && yarn test` and `cd lego/backend && go test ./internal/apps/... ./internal/api/...` pass; `docs/ADR018/services-lifecycle.md` L42 is updated.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-04, Web Service Edge Caching parity, item 5). Verified on `origin/main` `18ad748480`:
  - Render's live `https://render.com/docs/web-service-caching.md` § Setup step 3 specifies: *"After you select an option, a confirmation dialog appears. Review and Confirm the notices, then click Save changes."* `dashboard/src/features/services/components/edge-caching-section.tsx:149-160` had no enable confirmation dialog.
  - `dashboard/src/routes/services.$serviceId.settings.tsx:424-429` passed saved `service.plan` (`a.Spec.Tier` from `lego/backend/internal/apps/service.go:1236`), and `edge-caching-section.tsx:77,167` gated both editing and **Purge cache** on `plan !== "free"`, contradicting `lego/backend/internal/apps/edge_cache.go:35-50,120` (`w6/m609`, `TestSavedPlanLeavesTheCacheProfileViewOnTheRunningPlan`): a paid-running service with a saved Free downgrade locked operators out of purging a live cache, while a Free-running service with a saved paid upgrade saved and snapped back to "None".
  - `docs/render-artifacts/dashboard-operations.md:122-123` records `serverCacheEvents` beside `serverCacheProfileQuery`; bex already emits `edge_cache_enabled`, `edge_cache_disabled`, and `edge_cache_purged` (`w9-routine/m345`).
- **Goal linkage:** ADR008 § Render parity first, [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) (`Edge caching (serviceDetails.cache.profile)`), and `AGENTS.md` preloading-skeleton parity rule.
- **Evidence boundary:** Render's exact confirmation-dialog wording and `serverCacheEvents` columns are uncaptured (`w10/blocked/002`), so copy follows `web-service-caching.md`'s documented notices (cache-control responsibility for dynamic content, purge on successful deploy, paid-plan requirement) and reuses existing `serviceEvents` (`edge_cache_*`) data.
- **Expected outcome:** Enabling or widening edge caching requires explicit review/confirmation; services mid-way through a save-only plan change can still purge an active cache and see honest pending-deploy state; Free services get a direct upgrade link; recent cache activity is visible inline; and the Settings skeleton matches the ready card.
- **Why now:** Fixes a live operator lockout bug (cannot purge a live cache after saving a Free downgrade) and brings Edge Caching up to the confirmation UX standard `w4/m696` set for Scaling.
- **Render parity included:** updates GraphQL `Service` fields, Settings → Edge Caching UI, preloading skeleton, all 8 locales, and ADR018 L42.
