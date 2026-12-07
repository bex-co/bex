# w3-routine · m721 — The resource table reads Service Name beside a type icon and the Blueprint badge, sorts, and its row menu offers Metrics and Settings, as Render's does

**Worker:** worker3 **Goal:** Unify bex's resource table (Overview, project environments, Blueprint Resources), row menus, and Env Groups count columns with Render's `ServicesTable` (`eL`), row menu (`yxe`), and `EnvGroupsTable` (`JI`) across all eight locales while keeping every page's pending frame matched at 1440 and 390. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture Render's `ServicesTable`, row menu and Env Groups table contract — **DONE** | 30m | — |
| [t002](done/t002.md) | Select `blueprintId` and unify `ResourceTable` columns: type icon, Service Name, Blueprint badge and Runtime pill — **DONE** | 50m | t001 |
| [t003](done/t003.md) | Add column sorting with remembered preference to `ResourceTable` — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Rework resource row menus: Metrics and Settings first, Move, Generate Blueprint, Suspend/Resume — **DONE** | 55m | t001 |
| [t005](done/t005.md) | Conditionally omit unused Env Groups count columns and align every pending frame at 1440 and 390 — **DONE** | 50m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

Total: **9 tasks, about 5h55m**.

## Definition of done

1. The Overview's (`/`), every project environment's (`/project/<id>`), and every Blueprint's Resources (`/blueprints/<id>/resources`) resource tables render Render's unified `ServicesTable` layout: an icon column with the resource/service type as its tooltip, **Service Name** (linked) with the **Blueprint** badge beside any Blueprint-managed resource (`blueprintId`), **Status**, **Runtime** as a pill, **Region**, **Updated**, and the row menu.
2. Every column in the resource table is sortable with accessible `aria-sort` state, and the chosen sort column and direction are remembered across visits.
3. Each service, Postgres, and Key Value row menu opens **Metrics** and **Settings** first, followed by **Move** (omitted on a Blueprint's Resources page), **Generate Blueprint**, and **Suspend** or **Resume** (matching Render's `yxe` behavior and permission gates), in all eight locales (`en`, `de`, `es`, `ja`, `ko`, `pt`, `ru`, `zh`).
4. Both the Env Groups table (`EnvGroupsTable` on `/env-groups` and Blueprint Resources) and an environment section's env groups table omit **Env Vars** when no listed group has any env vars and omit **Secret Files** when no listed group has any secret files (and sort where Render's `JI` does).
5. Every affected page's pending frame (Overview, project environment, Blueprint Resources, and Env Groups) still matches its ready state at 1440 and 390 px, verified in headless Chromium against `local-bex` or `dev-3`.
6. Dashboard tests pin each behavior (type icon tooltip, Service Name + Blueprint badge, Runtime pill, sorting and persisted sort state, row menu ordering/navigation/permissions/Move omission, Env Groups conditional count columns, all eight locales, and pending-vs-ready skeletons), `yarn lint` and `yarn test` pass, and `docs/render-artifacts/service-list-bulk-actions.md`, `docs/render-artifacts/blueprint-pages.md`, and `docs/ADR018/` reflect the shipped state.

## Source + Goal linkage

- **Source:** promoted from [w3-routine/144](../144.md) on 2026-11-29 by `/loopx w3-routine`. Filed by [w3-routine/m680 t007](../m680/done/t007.md) on 2026-11-27.
- **Evidence (`origin/main` `58fab17393` and Render bundle `index-D5V4ZgbE.js`):**
  - Render's `ServicesTable` (`eL`) draws one sortable resource table on the Overview, a project environment, and a Blueprint's Resources page: type icon with tooltip, **Service Name** with the Blueprint badge, **Status**, **Runtime** as a pill, **Region**, **Updated**, and row menu (`yxe`: Metrics, Settings, Move [omitted on Blueprint Resources], Generate Blueprint, Suspend/Resume). Its Env Groups table (`JI`) hides Env Vars or Secret Files when no group has any.
  - Backend GraphQL already populates and exposes `blueprintId` on `Service` (`lego/backend/internal/apps/graphql.go:445`, `apps/service.go:1347`), `Database` (`postgres/graphql.go:90`, `postgres/service.go:703`), and `KeyValue` (`keyvalue/graphql.go:66`, `keyvalue/service.go:375`); no backend changes are required.
  - Today bex's list queries (`dashboard/src/features/{services,databases,keyvalue}/api/*.graphql`) do not select `blueprintId`, `ResourceTable` (`dashboard/src/features/projects/components/resource-table.tsx`) reads Name with a stacked type badge (or a separate Type column on Overview where `projectMetadata` is `false`), has no Blueprint badge, no Runtime pill, and no sorting; `service-row-actions.tsx`, `database-row-actions.tsx`, and `key-value-row-actions.tsx` (all three called exclusively by `ResourceTable`) lack Metrics and Settings (and Postgres/Key Value row menus lack Suspend/Resume); `env-groups-table.tsx` and `ResourceTable`'s `envGroupColumns` mode always render both count columns; and `OverviewPopulatedSkeleton` / `BlueprintResourceTableFrame` reserve the old stacked row heights.
- **Goal linkage:** Render parity first ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)) — aligns the core resource table shared by Overview, project environments, and Blueprint Resources with Render's `ServicesTable`, row menu, and `EnvGroupsTable`.
- **Expected outcome:** navigating between Overview, project environments, Blueprint Resources, and Env Groups shows one consistent, sortable, Render-shaped resource table with Blueprint ownership badges, Metrics/Settings row shortcuts, and matched loading frames.
- **Why now:** `w3-routine/m680`, `w3-routine/m681`, `w3-routine/142`, `w3-routine/143`, and `w3-routine/m719` brought Blueprint Resources and Syncs to Render parity; `w3-routine/144` is the remaining shared resource-table gap across Overview, environments, and Blueprint Resources.
- **Render parity task:** included (`t006`): modifies GraphQL list query selections (`blueprintId`) and four user-facing dashboard surfaces (Overview, project environments, Blueprint Resources, Env Groups) across all eight locales.
