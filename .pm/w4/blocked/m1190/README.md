# w4 · m1190 — A service's Environment editor adds a datastore's URL from Add variable › Datastore URL, as Render's does

**Worker:** worker4 **Goal:** while editing a web service's, private service's, background worker's or cron job's Environment Variables, a member picks a Postgres or Key Value from Render's **Datastore URL** item and gets a `DATABASE_URL` or `REDIS_URL` row holding its internal URL in the same region and its external URL otherwise, with the same permissions and audit as revealing that URL **Status:** blocked — pin must carry `4a9cc90b45`; then t004 walks Add variable › Datastore URL on production as the QA user in `bex-canary` with a disposable Free web service, Free Postgres and Free Key Value (each marked `(disposable)` and deleted afterwards, 404): the item leads the menu at 1440 and 390 px in eight locales, the picker lists both datastores under "Same data center (internal URL)", choosing each adds `DATABASE_URL` / `REDIS_URL` with the internal URL, the workspace audit log shows one `ViewConnectionInfoEvent` per choice, Save puts the variables on the service and a deploy reads them; then flip the ADR018 row's UI cell to ✅ and `servicesForOwnerToLinkSearch` to `matched`, and close with t008 (t001–t003 and t005–t007 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record the reopening in ADR018 and the Render-source ledgers — **DONE** | 20m | — |
| [t002](done/t002.md) | The editor can list the datastores a member may link, in Render's order — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Add variable › Datastore URL: the picker, its groups and states, and the row it adds — **DONE** | 1h15m | t002 |
| [t004](t004.md) | Walk it on a dev stack and on production | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

8 tasks, 265m (4h25m).

## Definition of done

1. A web service's, private service's, background worker's and cron job's Environment Variables editor (not Secret Files, not an environment group, not a static site) shows **Datastore URL** in the Add variable menu when the service has a region, as Render's does.
2. Its picker, "Select a datastore", searches by name, environment and project, groups results under "Same region (internal URL)" and "Cross-region (external URL)", shows each datastore's icon, name and project / environment, says "Searching datastores..." while loading, and shows Render's empty state.
3. It lists a datastore only where the member may read its connection URL: in a protected environment, Admins only (w4/m594); from a service in an isolated environment, only that environment's datastores; otherwise those outside any environment or in unisolated ones.
4. Choosing one adds a plain `DATABASE_URL` (Postgres, replicas included) or `REDIS_URL` (Key Value) row with the internal URL in the same region and the external URL otherwise, saved by the editor's usual Save, and records the same audited read as revealing that URL (w4/m321); no link is kept.
5. All copy is in eight locales, the item and picker match at 1440 and 390 px, and it is walked on production in `bex-canary`.

## Source + Goal linkage

- **Source:** [w1/154](../../../w1/done/154.md), promoted 2026-12-14 by `/pm them to w4` after the user lifted [`.pm/DO_NOT_DO.md`](../../../DO_NOT_DO.md)'s "Link database to service" line (`/pm-brainstorm one aspect of render parity`, item 4: "取消这一行，构建").
  - Render (public dashboard bundle read 2026-11-26 for w1/154, chunk `VariablesActionButtons`, no flag): the Add variable split button's dropdown holds **Datastore URL**, **Generated secret** and **Import from .env**; Datastore URL shows when the service has a region, the editor is Environment Variables, and the service is not a static site. The operations are `servicesForOwnerToLinkSearch` then `databasePassword` or `redisConnection`; the editor keeps only databases (replicas included) and Key Value instances, sorted by region (same, then cross), then project, environment and name. Render's docs and changelog do not describe it.
  - bex: `AddVariableMenu` (`dashboard/src/features/services/components/service-environment-editor.tsx`) offers Generated secret and Import from .env only. A datastore's page reveals and copies both URLs through the audited read (w4/m321), Admin-only in a protected environment (w4/m594).
  - Same file as [w1/m699](../../../w1/done/m699/README.md) (the External URL warning in this editor, unparked 2026-12-14); rebase on whichever lands first.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): every Render workspace has this item, and no ADR018 section records a sign-off for its absence.
- **Expected outcome:** someone moving from Render connects a service to its database from the editor in two clicks, as on Render, instead of copying the URL from the database's page.
- **Why now:** the only reason for not building it was a DO_NOT_DO line whose premise Render no longer holds, and the user lifted it on 2026-12-14.
- **Render parity task:** included, because the milestone changes the dashboard and may add a GraphQL read.

## Progress 2026-12-14 (`/loopx w4`)

- **Shipped:** Add variable › Datastore URL on a service's Environment Variables editor (web, private, worker and cron services with a region; never a static site, an environment group or a build source), the picker with Render's words, groups, order, loading and empty states in eight locales, and the `DATABASE_URL` / `REDIS_URL` row read once through the audited connection-info read. No GraphQL field or query was added: one dashboard document, `DatastoreUrlOptions`, reads lists bex already served (t002 records the deviation from its "Go tests" line).
- **Render parity (t005):** matched except two recorded differences. The groups compare data centers ("Same data center (internal URL)", "Other data center (external URL)") under ADR128 D5 and D7, the user's decision of 2026-12-11, so every datastore is in the first group today. The search keeps in-order matches that Render's fuzzysort threshold (0.4) drops, filed as [w4/858](../../858.md). Evidence: [t005](done/t005.md), [service-environment-page.md § Datastore URL](../../../../docs/render-artifacts/service-environment-page.md#datastore-url-read-2026-12-14-w4m1190), the ADR018 row.
- **t004 is left.** The dev-stack walk did not run: dev-4's kubeconfig is refused by the shared local cluster (`x509: certificate signed by unknown authority` on `127.0.0.1:55067`), and `dev-env.sh 4 status` names `mock-cluster.sh`, which rebuilds the cluster every workstream's stack shares. The component and route tests above cover each DoD clause the walk checks locally; the production walk in `bex-canary` (DoD 5, and DoD 1–4 live) needs production to run this change.
