# w36 · m1149 — Navigation waterfalls & wasted loader prefetches: honor primed cache safely, defer closed switcher lists, and prefetch `RelCanView` settings & recovery routes

**Worker:** worker36 **Goal:** stop already-prefetched route families from immediately refetching warm Apollo cache via `cache-and-network` (without introducing stale data on unprimed non-polling callers), defer closed `Services`/`Blueprints` breadcrumb switcher lists and ungrouped `Projects` reads (keeping grouped `Projects`/`Environments` eager so labels never blank), prefetch `WorkspacesDocument` and ONLY `RelCanView`-safe queries on `/workspace/settings` and `databases.$databaseId.recovery` (zero audited RBAC `403` refusals), and lock in an allowlist-backed static prefetch-policy invariant. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                       | est   | depends_on                     |
| ---- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ------------------------------ |
| t001 | [Honor loader-primed cache safely across prefetched hooks (`PRIMED_FETCH_POLICY` / per-caller opt-in) and add `/agents` sidebar prefetch](done/t001.md) — **DONE**          | 1h15m | —                              |
| t002 | [Defer closed `Services` & `Blueprints` breadcrumb switcher lists (and remove `ServicesDocument` from `warmServiceBreadcrumbs`), skip ungrouped `Projects`](done/t002.md) — **DONE** | 45m   | —                              |
| t003 | [Prefetch `WorkspacesDocument` (auth-gated) plus ONLY `RelCanView`-safe loaders on `/workspace/settings` and `databases.$databaseId.recovery`](done/t003.md) — **DONE**     | 1h30m | —                              |
| t004 | [Add allowlist-backed static prefetch-policy invariant test + variable-key parity unit tests for `/agents`, `/workspace/settings`, and `recovery`](done/t004.md) — **DONE** | 35m   | w36/m1149/t001, w36/m1149/t003 |
| t005 | [Simplify](done/t005.md) — **DONE**                                                                                                                                         | 20m   | w36/m1149/t002, w36/m1149/t004 |
| t006 | [Test coverage](done/t006.md) — **DONE**                                                                                                                                    | 30m   | w36/m1149/t002, w36/m1149/t004 |
| t007 | [Closeout](done/t007.md) — **DONE**                                                                                                                                         | 10m   | w36/m1149/t005, w36/m1149/t006 |

## Definition of done

- Hover-intent or SSR navigation into `/`, `/sandbox-groups`, `/sandbox-groups/$id`, `/observability`, `/build-sources`, `/build-sources/$id`, `/build-sources/$id/builds/$buildId`, `/agents`, and create routes produces **0** duplicate mount-time network requests for loader-primed queries (verified via Apollo link spy tests), while **unprimed non-polling callers** (`/project/$projectId`, `⌘K`, Service Settings, DB Info, `/settings` `ConnectGithubCard`, revisited Deploy Detail) retain freshness with zero silent staleness regressions.
- Mounting a service or blueprint detail page fires **0** workspace-wide `Services` or `Blueprints` list fetches until the breadcrumb switcher is hovered/focused/opened (`warmServiceBreadcrumbs` no longer fetches `ServicesDocument`, `BlueprintBreadcrumbs` preserves cached name fallback per `blueprint-breadcrumbs.test.tsx:281-301`), ungrouped resources skip `useProjects`, and grouped resources still render parent `ProjectMenu`/`EnvironmentMenu` breadcrumb labels immediately without blanking.
- Cold load / navigation into `/workspace/settings` prefetches `WorkspacesDocument` (strictly behind `requireAuth()` / `verified && chrome`, preserving `w6/078` + `w6/079` zero-`/graphql` for signed-out/unverified sessions) and ONLY the **6 `RelCanView` queries** (zero RBAC-gated `RelCanManage` / `RelCanViewBilling` / `RelCanCreate` / `RelCanViewSensitive` audited `403`s for Viewer, Billing, or Developer roles); `databases.$databaseId.recovery` prefetches `DatabaseRecoveryInfoDocument` alone (never `DatabaseExports` or `DatabaseStorage`).
- An allowlist-backed static prefetch-policy invariant test passes in `yarn test` and rejects new unallowlisted `cache-and-network`/`network-only` mismatches against `titleLoaderFetchPolicy` / `network-only` route loaders.
- `cd dashboard && yarn lint && yarn test` passes.

## Results

Verified 2026-12-21 on the shipped tree:

- **Primed pages send nothing on mount.** `primed-reads.test.tsx` runs each route's own loader over a real Apollo client and a fake bex-api that records every request, then mounts the page's hooks. Each of these mounts with 0 further requests:
  - `/sandbox-groups`, and the overview's sandbox groups (`/`, `/services`, `*`);
  - `/sandbox-groups/$id`;
  - `/observability` (metrics stream and log streams);
  - `/build-sources`, `/build-sources/$id` and `/build-sources/$id/builds/$buildId`;
  - a create page's source picker (all three Git connection readers);
  - `/agents` (the rail, whose page the composer shares);
  - `/workspace/settings` and `/databases/$id/recovery`.
- **Unprimed callers still read afresh.** Each of these sends its read on mount, even over a cache a loader just filled:
  - a project's environment cards (`/project/$projectId`);
  - a service's or a datastore's log stream settings;
  - ⌘K's Build Sources;
  - a service's linked Build Source (Service Settings, Deploy Detail);
  - Settings' Connect GitHub card;
  - a service's notifications row;
  - the composer's agent environment.

  A primed workspace read (`PRIMED_WORKSPACE_READ`) reads again when the workspace is switched in place, where the loader's `stay` re-run answers from the cache. `deploy-page-prefetch.test.tsx` passes, with its reads unchanged.
- **A refused prefetch caches nothing.** The loaders this milestone touched read with `errorPolicy: "none"`, so the page's own hook asks again and surfaces the refusal ("a prefetch caches no refused answer").
- **Breadcrumbs.** `breadcrumb-switcher-reads.test.tsx` uses real hooks over a real client:
  - A service page's and a Blueprint page's trail send 0 `Services` or `Blueprints` requests until the crumb is hovered or focused, then one, and opening the menu lists every entry.
  - A service or a Postgres in no project sends no `Projects` read.
  - One in a project names its project and environment without a hover.

  `warmServiceBreadcrumbs` no longer reads `Services` (`service-detail-loader.test.ts`). `blueprint-breadcrumbs.test.tsx`'s "reads the cached list name while the single-Blueprint read loads" passes.
- **Workspace Settings.** The loader reads `Workspaces` cache-first, then exactly `WorkspaceOverlappingDeployPolicy`, `WorkspaceMembers`, `OwnerNotificationSettings`, `NotificationOverrides`, `AgentEnvironment` and `RegistryCredentialsWithCreators`, for the workspace WorkspaceProvider selects (`selectedWorkspaceId`).
  - It reads none of `AuditLogs`, `WorkspaceInvites`, `PipelineSettings`, `AgentSecrets`, `AgentRepoEnvironments`, `AgentSkills`, `UserOtpEnabled` or `SessionHasGoogleLogin`.
  - Without a verified session it reads nothing; a signed-out or `aal2Required` session never reaches it, since `requireAuth` redirects first.
  - `capabilities-startup.test.tsx` and `workspace-shape-hydration.test.tsx` pass.
- **Recovery.** The loader reads `DatabaseRecoveryInfo` alone, never `DatabaseExports` or `DatabaseStorage`, and `useRecovery` mounts from it.
- **Guard.** `prefetch-policy-invariant.test.ts` passes with 18 `ALLOWED` entries, each with its reason. Reverting `useMetricsStream`, `useSandboxGroup` or `useRecovery` to `cache-and-network` fails it, naming the file and line.
- **Mutation checks.** Eleven reverts each fail their test, among them `cache-and-network` on a primed read, no refresh on a workspace switch, an extra read in the settings loader, `errorPolicy: "all"` on a prefetch, and an eager switcher or projects read in the trail.
- **Suites.** `cd dashboard && yarn lint && yarn test` passes.

Deviations, each recorded in the guard's `ALLOWED` or here:

- `/agents`: since w35/m1143 the composer shares the rail's `{ limit: 20, mine }` page, and the composer page's loader read nothing. The loader now warms the rail's page on every `/agents` page, cache-first: the rail stays mounted across `/agents*` and polls it.
- `useSandboxDetails` keeps `cache-and-network`: a drawer opened in the page has no loader read. The Version Upgrade page's recovery read keeps it too: that route has no loader read of it.
- The prefetches of loaders this milestone did not touch (Blueprints, Environment Groups, Notifications, Webhooks, organizations, Network Access, Billing) still read with `errorPolicy: "all"`, which caches a refused answer's null for their cache-first hooks.

## Source + Goal linkage

- **Source:** `/pm-brainstorm diagnoze where we need performance optimization for dashboard` (2026-12-14, item 4), independently verified and reshaped by adversarial verifier at `0f1c35c17e` (eliminating staleness bugs on 5 multi-caller non-polling hooks, preserving grouped `Projects`/`Environments` breadcrumb labels, and dropping 4 unsafe/cache-missing routes — `services.$serviceId.metrics`, `services.$serviceId.events`, `databases.$databaseId.info`, and `DatabaseExports` — that had millisecond `Date.now()` keys or `w9-routine/m621` / `RelCanViewSensitive` audited-`403` hazards):
  - Full-repo scan: **14 of 51** loader-prefetched documents still have `cache-and-network`/`network-only` consumers (`use-sandbox-groups.ts:19-69`, `use-log-streams.ts:28-78`, `use-metrics-stream.ts:15-37`, `use-build-sources-list.ts:32-138`, `use-build-source.ts:17-43`, `use-build-source-builds.ts:142-183`, `use-git-connection.ts:51-85`, `use-group-pages.ts` `SandboxDetails`); `/agents` (`routes/agents.tsx:56-77`) warms `{ limit: 50, mine: null }` (hit by `NewSessionComposer` and `SessionListSection`) while `AgentSessionsNavSection` (`agent-sessions-nav-section.tsx:105-108`) misses with `{ limit: 20, mine }`.
  - `dashboard/src/common/components/dashboard-layout/dashboard-breadcrumbs.tsx:204,588,764` + `dashboard/src/features/services/lib/service-detail-loader.ts:42-49` eagerly fetch `Services` and `Blueprints` lists for closed dropdown switchers and `Projects` even when `projectId === null`.
  - `dashboard/src/routes/workspace.settings.tsx:193-317` blocks all 14 cards on `currentWorkspace` (`WorkspacesDocument`) on cold load and has no loader for its 6 `RelCanView` queries; `dashboard/src/routes/databases.$databaseId.recovery.tsx` has no loader for `DatabaseRecoveryInfoDocument` (`RelCanView`).
- **Goal linkage:** `docs/ADR008-vision.md` — fulfills `w9-routine/m68`'s hover-to-data promise on routes added since August 2026 and cuts redundant GraphQL reads on `bex-api`.
- **Expected outcome:** Instant cache-hit transitions on newly added routes, fewer wasted workspace-wide breadcrumb list queries, faster `/workspace/settings` and `recovery` cold/SPA loads, and zero RBAC 403 or staleness regressions.
- **Why now:** 14 loader-prefetched documents currently pay double network cost on every navigation; fixing them alongside a static guard stops further drift as new routes land.
- **Render parity:** Omitted — changes only when existing queries fire and reuse the Apollo cache; rendered UI, error shapes, and RBAC gates are unchanged (same precedent as `w9-routine/done/m68`).
