# w4 · m1190 — A service's Environment editor adds a datastore's URL from Add variable › Datastore URL, as Render's does

**Worker:** worker4 **Goal:** while editing a web service's, private service's, background worker's or cron job's Environment Variables, a member picks a Postgres or Key Value from Render's **Datastore URL** item and gets a `DATABASE_URL` or `REDIS_URL` row holding its internal URL in the same region and its external URL otherwise, with the same permissions and audit as revealing that URL **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record the reopening in ADR018 and the Render-source ledgers | 20m | — |
| [t002](t002.md) | The editor can list the datastores a member may link, in Render's order | 1h | t001 |
| [t003](t003.md) | Add variable › Datastore URL: the picker, its groups and states, and the row it adds | 1h15m | t002 |
| [t004](t004.md) | Walk it on a dev stack and on production | 30m | t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

8 tasks, 265m (4h25m).

## Definition of done

1. A web service's, private service's, background worker's and cron job's Environment Variables editor (not Secret Files, not an environment group, not a static site) shows **Datastore URL** in the Add variable menu when the service has a region, as Render's does.
2. Its picker, "Select a datastore", searches by name, environment and project, groups results under "Same region (internal URL)" and "Cross-region (external URL)", shows each datastore's icon, name and project / environment, says "Searching datastores..." while loading, and shows Render's empty state.
3. It lists a datastore only where the member may read its connection URL: in a protected environment, Admins only (w4/m594); from a service in an isolated environment, only that environment's datastores; otherwise those outside any environment or in unisolated ones.
4. Choosing one adds a plain `DATABASE_URL` (Postgres, replicas included) or `REDIS_URL` (Key Value) row with the internal URL in the same region and the external URL otherwise, saved by the editor's usual Save, and records the same audited read as revealing that URL (w4/m321); no link is kept.
5. All copy is in eight locales, the item and picker match at 1440 and 390 px, and it is walked on production in `bex-canary`.

## Source + Goal linkage

- **Source:** [w1/154](../../w1/done/154.md), promoted 2026-12-14 by `/pm them to w4` after the user lifted [`.pm/DO_NOT_DO.md`](../../DO_NOT_DO.md)'s "Link database to service" line (`/pm-brainstorm one aspect of render parity`, item 4: "取消这一行，构建").
  - Render (public dashboard bundle read 2026-11-26 for w1/154, chunk `VariablesActionButtons`, no flag): the Add variable split button's dropdown holds **Datastore URL**, **Generated secret** and **Import from .env**; Datastore URL shows when the service has a region, the editor is Environment Variables, and the service is not a static site. The operations are `servicesForOwnerToLinkSearch` then `databasePassword` or `redisConnection`; the editor keeps only databases (replicas included) and Key Value instances, sorted by region (same, then cross), then project, environment and name. Render's docs and changelog do not describe it.
  - bex: `AddVariableMenu` (`dashboard/src/features/services/components/service-environment-editor.tsx`) offers Generated secret and Import from .env only. A datastore's page reveals and copies both URLs through the audited read (w4/m321), Admin-only in a protected environment (w4/m594).
  - Same file as [w1/m699](../../w1/m699/README.md) (the External URL warning in this editor, unparked 2026-12-14); rebase on whichever lands first.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): every Render workspace has this item, and no ADR018 section records a sign-off for its absence.
- **Expected outcome:** someone moving from Render connects a service to its database from the editor in two clicks, as on Render, instead of copying the URL from the database's page.
- **Why now:** the only reason for not building it was a DO_NOT_DO line whose premise Render no longer holds, and the user lifted it on 2026-12-14.
- **Render parity task:** included, because the milestone changes the dashboard and may add a GraphQL read.
