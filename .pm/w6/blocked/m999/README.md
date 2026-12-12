# w6 · m999 — A service's One-Off Jobs page lists its jobs, their logs and Cancel, as Render's dashboard does

**Worker:** worker6 **Goal:** web services, private services, background workers and cron jobs have Render's **Manage › One-Off Jobs** page at `/{type}/{id}/jobs`. It lists the service's jobs and shows a job's logs, as Render's does (it has no Cancel). The Free upgrade dialog lists "One-off jobs" as Render's does, which settles w1/204. **Status:** blocked (t001–t004, t007 and t008 done in `dcc0b34841`; t005's production walk waits for production to carry it, then t006 and t009)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Capture Render's One-Off Jobs page from its dashboard bundle and a signed-in walk](done/t001.md) — **DONE** | 45m | — |
| t002 | [The One-Off Jobs page and its sidebar entry for web, private, worker and cron services](done/t002.md) — **DONE** | 1h45m | t001, w6/m998/t003 |
| t003 | [A job's logs and Cancel on the page](done/t003.md) — **DONE** | 1h | t002, w6/m998/t004 |
| t004 | [The Free upgrade dialog and the Free web notice list One-off jobs, as Render's do](done/t004.md) — **DONE** | 30m | t002 |
| t005 | [Walk the page on production, then the dashboard ledgers say what shipped](t005.md) | 45m | t003, t004 |
| t006 | [Render parity](t006.md) | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](t009.md) | 10m | t007, t008 |

## Definition of done

- On production, in a disposable workspace, a Starter web service's, a private service's, a background worker's and a cron job's sidebar has One-Off Jobs under Manage. The page lists the jobs m998's API created, with Render's columns and statuses, and its empty state matches Render's.
- From the page, a job's logs open. The page has no Cancel, as Render's has none (t001's capture); a job is canceled through the API or the CLI and its row reads `canceled`.
- A static site has no One-Off Jobs entry, and its `/static/{id}/jobs` still lands on Events, as on Render.
- A Free service's upgrade dialog lists Zero downtime, Web shell and SSH access, Persistent Disks, One-off jobs and Scaling, as Render's does. The Free web notice carries Render's words.
- The five `jobs` rows of `docs/render-artifacts/dashboard-routes.md` and the `jobs` row of `dashboard-operations.md` read matched, and `render-dashboard-ops` passes.
- `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-10, item 2, filed by the user's `/pm them to w6`.
  - **Render:**
    - [one-off-jobs](https://render.com/docs/one-off-jobs): "You can track a one-off job's progress in the Render Dashboard", with logs "on the base service's One-Off Jobs page".
    - Render's dashboard bundle has a `jobs` query ([dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md)).
    - Its service sidebar's Manage group includes One-Off Jobs ([dashboard-routes.md](../../../../docs/render-artifacts/dashboard-routes.md), and [cron-dashboard.md](../../../../docs/render-artifacts/cron-dashboard.md) for a cron job).
    - Its Free upgrade dialog lists One-off jobs among what Starter adds ([shell-page.md § Free plan](../../../../docs/render-artifacts/shell-page.md#free-plan-w1m693)).
  - **bex at `a2b515b56a`:**
    - `dashboard-routes.md` sends `/web|pserv|worker|cron/:param/jobs` to the service's root as a non-goal;
    - `dashboard/src/features/services/components/service-nav.tsx:42-45` says "Previews and One-Off Jobs remain DO_NOT_DO non-goals";
    - `UPGRADE_INCLUDES` in `dashboard/src/features/services/lib/free-upgrade.ts:57` has no One-off jobs line ([w1/204](../../../w1/done/204.md)).
- **User decision:** w1/204 B (2026-12-10). See [m998](../done/m998/README.md#source--goal-linkage).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a user who runs a job from the CLI follows it, reads its logs and stops it in the dashboard, as on Render. The upgrade dialog no longer omits a Starter feature.
- **Why now:** it follows m998's API directly, and it is where w1/204's own difference, the dialog line, closes.
- **Render parity task included (t006):** the change is the dashboard surface of the jobs API.
