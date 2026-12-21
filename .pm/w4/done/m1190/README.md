# w4 · m1190 — A service's Environment editor adds a datastore's URL from Add variable › Datastore URL, as Render's does

**Worker:** worker4 **Goal:** while editing a web service's, private service's, background worker's or cron job's Environment Variables, a member picks a Postgres or Key Value from Render's **Datastore URL** item and gets a `DATABASE_URL` or `REDIS_URL` row holding its internal URL in the same region and its external URL otherwise, with the same permissions and audit as revealing that URL **Status:** done (2026-12-21: walked on production at pin `0d34442c686a`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record the reopening in ADR018 and the Render-source ledgers — **DONE** | 20m | — |
| [t002](done/t002.md) | The editor can list the datastores a member may link, in Render's order — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Add variable › Datastore URL: the picker, its groups and states, and the row it adds — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Walk it on a dev stack and on production — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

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

## Unblocked 2026-12-20 (`/loopx w4`)

- **Affected:** t004, then t008.
- **Source:** verified evidence. Production pin `391bac72e236` (`03a110d488`, `chore(deploy): pin platform images to 391bac72e236`) carries `4a9cc90b45`: `git merge-base --is-ancestor 4a9cc90b45 391bac72e236` exits 0, and `dashboard.bex.co`'s bundle `index-BRym-m7U.js` holds "Datastore URL", "Select a datastore" and `DatastoreUrlOptions`.
- **Next:** t004's production walk, below. The dev-stack walk stays skipped: dev-4's kubeconfig is still refused by the shared cluster, and `mock-cluster.sh` rebuilds the cluster every workstream's stack shares.

## Production walk 2026-12-20 (t004, pin `391bac72e236`)

As the QA user in `bex-canary`, on three Free fixtures in Oregon, all `(disposable)`, created 23:58Z and deleted 00:23Z (about 25 minutes, $0 at list price), each `404` afterwards: the web service `qa-20261220-m1190-web` `srv-dck6n3dqrc1c738m0g2g` (disposable) (image `docker.io/library/busybox:1.36`, whose Docker Command logs the host part of `DATABASE_URL` and `REDIS_URL` and serves `httpd`), the Postgres `qa-20261220-m1190-pg` `dpg-dck6n1tqrc1c738m0g00` (disposable) and the Key Value `qa-20261220-m1190-kv` `red-dck6n25qrc1c738m0g10` (disposable). The run's API key was revoked and its session logged out.

- **Held (DoD 1–4, and DoD 5's locales and widths):** the Add variable menu reads Datastore URL, Generated secret, Import from .env, in that order, in all eight locales at 1440 and 390 px. The picker ("Select a datastore") lists both fixtures under "Same data center (internal URL)", inside the viewport at both widths and with no sideways scroll (500 px wide at 1440, 358 px at 390). Its search narrows to the Postgres by name, and a query with no match shows Render's empty state ("No results for …", "Your datastore might be:", Suspended, In an isolated and/or protected environment). Back returns to the menu and Close closes both. Choosing the Postgres added `DATABASE_URL` = `postgresql://…@dpg-dck6n1tqrc1c738m0g00-a:5432/dpg_dck6n1tqrc1c738m0g00`, and choosing the Key Value added `REDIS_URL` = `redis://red-dck6n25qrc1c738m0g10:6379`, both internal URLs. The workspace audit log shows one `ViewConnectionInfoEvent` per choice (00:05:44Z for the database, 00:05:55Z for the Key Value). Save and deploy stored both variables (`GET /v1/services/{id}/env-vars`), and deploy `dep-dck6qsrvdbkc73c7gtgg` (`service_updated`, live 00:06:18Z) logged both hosts, where the first deploy had logged them empty.
- **Failed: a mouse click on Datastore URL.** The picker opened and closed within 200 ms, and the focus ended on the menu's chevron. This happened by mouse, and also by keyboard while the pointer rested over the menu. A focus trace with stacks showed the cause. Radix's MenuItem runs `onSelect` inside `flushSync`, so the picker mounted over the still-open menu and covered the item under the pointer. The item's pointer leave (`onItemLeave`) focused the menu, and the picker closed on losing the focus. With the pointer away from the menu, the keyboard path held, so every check above used it. jsdom does no hit testing, which is why t007's tests passed.
- **Fixed in `182681de6d`:** the item marks the picker to open, and the menu's `onCloseAutoFocus` opens it once the menu is gone. The regression test (`datastore-url-picker.test.tsx`, by click and by keyboard) requires the menu's removal before the picker appears, and fails on the old code. In Chrome against `dashboard/scripts/local-bex.mjs` at 1440 and 390 px, the old code closed the picker on a click; the fixed code keeps it open with the focus on Back, and Back, choosing again and Close still work.
- **Seen in passing:** the picker also listed a Starter Key Value that an earlier QA run left in `bex-canary`. This walk did not create it and left it alone.

## Parked 2026-12-20 (`/loopx w4`)

Pin must carry `182681de6d`. Then t004 clicks Datastore URL with the mouse on production at 1440 and 390 px, on a disposable Free web service with a disposable Free Postgres or Key Value: the picker must stay open with the focus on Back, and choosing adds the row. After that, flip the ADR018 row's UI cell to ✅ and `dashboard-operations.md`'s `servicesForOwnerToLinkSearch` to `matched`, and close with t008.

## Unblocked 2026-12-21, second time (`/loopx w4`)

- **Affected:** t004, then t008.
- **Source:** verified evidence. Production pin `0d34442c686a` (`c7f5635c2a`, `chore(deploy): pin platform images to 0d34442c686a`, the newest pin on `origin/main`) carries `182681de6d`: `git merge-base --is-ancestor 182681de6d 0d34442c686a` exits 0.
- **Next:** t004 clicks Add variable › Datastore URL with the mouse on production at 1440 and 390 px on disposable Free fixtures in `bex-canary`; the picker must stay open with the focus on Back, and choosing a datastore must add its row. Then flip the ADR018 row's UI cell to ✅ and `servicesForOwnerToLinkSearch` to `matched`, and close with t008.

## Production walk 2026-12-21 (t004, pin `0d34442c686a`)

As the QA user in `bex-canary`, on two Free fixtures in Oregon, both `(disposable)`, created 07:36Z and deleted 07:38Z (about 2 minutes, $0 at list price), each `404` afterwards: the web service `qa-20261221-m1190-web` `srv-dckde2gublqs73f99u3g` (disposable) (image `docker.io/library/busybox:1.36`) and the Key Value `qa-20261221-m1190-kv` `red-dckde1e71iis738ch69g` (disposable). The run's session was logged out.

- **Held, at 1440 and at 390 px:** the pointer pressed the menu's chevron, moved onto Datastore URL and clicked it, then stayed where the item had been. The menu closed, and "Select a datastore" opened by 300 ms and was still open at 2.5 s with the focus on Back (1440: under the Add variable button; 390: 358 px wide, 16 px from each edge, no sideways scroll). Clicking the Key Value added `REDIS_URL` = `redis://red-dckde1e71iis738ch69g:6379`, its internal URL. At 390 px, Back returned to the menu and Close closed the picker, both by mouse.
- **Seen in passing:** the Starter Key Value an earlier QA run left in `bex-canary` is still listed (noted on 2026-12-20); this walk left it alone.

