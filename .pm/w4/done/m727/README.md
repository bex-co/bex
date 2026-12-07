# w4 · m727 — A Free web service's Events, Deploys and Settings pages and the plan pickers say what Free means, as Render's do

**Worker:** worker4 **Goal:** a Free web service's owner sees, where Render shows it, that the service sleeps when idle, where its free usage stands, and what Free does not include. **Status:** done (2026-12-01: all 10 tasks; walked on dev-4 and on production pin `fe6c44514c5c` at 1440 and 390 px)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's three Free surfaces and pick each link's bex target — **DONE** | 30m | — |
| [t002](done/t002.md) | Events and Deploys show Render's spin-down notice on a Free web service — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Settings → General points a Free service at its remaining free usage — **DONE** | 30m | t001 |
| [t004](done/t004.md) | The plan pickers say what Free means for a web service and a Postgres database — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Eight locales — **DONE** | 45m | t002, t003, t004 |
| [t006](done/t006.md) | Walk a Free and a paid web service on dev-4 and production — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 5h45m**.

## Definition of done

1. A Free web service that is not suspended shows "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more." with **Upgrade now** (to Compute) on its Events and Deploys pages; a paid or suspended service does not.
2. A Free service's Settings → General shows "See remaining free usage, or learn about free service limits." with working links (or the Usage link alone, as t001 records).
3. The web service plan pickers and the Postgres create page show Render's Free notes (web without "one-off jobs").
4. All eight locales; loading frames match the ready state; walked at 1440 and 390 px (t006).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-11-30 (the aspect: the Free compute plan — what Render refuses, tells and withholds on a Free instance, as [render.com/docs/free](https://render.com/docs/free) and Render's public dashboard bundle, entry `index-D5V4ZgbE.js` read 2026-11-30 without sign-in, show), filed by `/pmx them to w4` at `origin/main` `3cf8c29a61`, item 3.
- **Evidence:** Render's bundle (`qN`, the Settings General notice and `Zj`, quoted in t001). None of the strings exists in bex's dashboard; `w8-routine/178` quotes the spin-down notice only as evidence for the activator hold.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a Free user learns that the service sleeps and how much Free usage is left before either surprises them.
- **Why now:** signup is open (2026-11-21); Free users are the largest new group and today get no such notice.
- **Divergence for the user's sign-off:** the web note leaves out "one-off jobs" because they are an anti-goal ([`.pm/DO_NOT_DO.md`](../../../DO_NOT_DO.md)), the same choice `w1/m693` records. The Render parity task records it in ADR018.
- **Not a duplicate of:** `w1/m693` (the Shell and Disk upgrade dialog), `w3-routine/125` (the suspended notices), `w8-routine/m126` (free database expiry notices).
- **Render parity task:** included (t007): dashboard pages change; REST, GraphQL and MCP do not.

## Render's three Free surfaces and their bex targets (t001, 2026-12-01)

Read again from Render's public bundle (`index-D5V4ZgbE.js` and its `freeTierPlans`, `suspension` and `urls` chunks) on 2026-12-01.

1. **Events and Deploys** (`qN`): when `Tg(plan.name)` (the plan is named `Free`) and not `qg(service)` (the service has no suspender), an inline informative notice "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more." with the inline action **Upgrade now** to `${servicePath}/plan`. It opens the Events page and both Deploys lists (and a cron job's, which is never Free). **bex target:** the service's Compute page, where bex changes a web service's plan (Render's `/plan` of a web service is its Compute page too).
2. **Settings → General**: under the Instance Type row of a non-static service whose plan is Free, with no suspension check, an inline informative notice "See [remaining free usage], or learn about [free service limits]." The first link is `/billing#free-usage`, the second `render.com/docs/free` in a new tab. **bex targets:** `/billing#free-usage`, which the Billing page already maps to its included usage and the Free instance hours card (`usage-page.tsx` `BILLING_HASH_ALIASES`). bex's docs have no Free page (`bex.co/docs/free`, `/docs/platform/free`, `/docs/platform/free-tier` and `/docs/platform/plans` answered 404 on 2026-12-01, and no page has a Free section), so the second half is left out: bex shows "See remaining free usage."
3. **Plan pickers** (`Zj`, the picker's `freePlanNotice`, shown as an informative notice above the rows while the selected plan is Free): web services "Free instances spin down after periods of inactivity. They do not support SSH access, scaling, one-off jobs, or persistent disks." on the create page and the Compute page; Postgres "Free databases expire after 30 days and are intended for testing and prototyping." on New Postgres and a database's compute section; none for Key Value, cron jobs or builds. **bex:** the web sentence without "one-off jobs" (create answers 410, `.pm/DO_NOT_DO.md`), under the rows as the Key Value note is (w4/m726).

## What shipped (t002–t005, t007–t009)

- **Spin-down notice:** `FreeSpinDownNotice` (`dashboard/src/features/services/components/free-service-notices.tsx`) opens the Events feed and the Deploys history of a web service on Free that is not suspended (`showsFreeSpinDownNotice`, `idle-timeout.ts`), above the auto-deploy-off banner, with Upgrade now to `/services/<id>/compute`. A hibernated service is not suspended, so it keeps the notice. Both pages' loading frames (the route's and the service layout's) draw it when the cached service, its own read or the services list, is a Free web service (`useCachedFreeSpinDown`).
- **Settings → General:** `FreeUsageNotice` under a Free service's Compute Plan row, its link to `/billing#free-usage`; the Settings loading frame reserves its box (`FreeUsageNoticeSkeleton`).
- **Plan pickers:** the web create page shows the web note under the plan rows while Free is chosen (and while the catalog first loads, Free being preselected); the Compute page's Free group opens on it beside the SMTP rule. New Postgres, a database's Plan page and their loading frames show the Postgres note while Free is selected. `FreePlanNote` (`dashboard/src/common/components/free-plan-note.tsx`) replaces `FreeKeyValueNote` for all three.
- **Locales:** five `services.*` keys and `databases.planPickerFree` in en, zh, de, es, pt, ru, ja and ko.
- **Parity (t007):** the new row "Free instance notices (dashboard)" in [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) records what matches and differences (a) the missing Free docs link, (b) no "one-off jobs", (c) the note under the rows, for the user's sign-off; the `free` row of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) points at it. REST, GraphQL and MCP do not change: Render shows these only in its dashboard.
- **Simplify (t008):** `/simplify` ran; it put the inline notice box in one place (`lib/inline-notice.ts`, shared with the suspended notice), made one Free note component, and dropped two unrelated reformatting hunks.
- **Bare-URL frame (t006's production walk):** the service layout's pending frame at `/services/<id>` names the tab it lands on (`serviceRootLandingLabelKey`), so a Free service's notice no longer drops 52 px when Deploys replaces the frame.
- **Tests (t009):** the spin-down predicate, the cached decision, the Events and Deploys pages and their frames (route and layout), Settings and its frame, the web create page, New Postgres and its frame, a database's Plan page and its pending card, and the Compute page's Free group. Each of 17 guarded lines was reverted in turn and its test failed.

## Walk on dev-4 (t006, 2026-12-01, 11:00–11:20 UTC)

The tree's dashboard (`yarn dev --port 50040`) against dev-4's bex-api, signed in as a throwaway Kratos identity created through dev-4's Kratos admin API, in its workspace `tea-dc7aid9jg4r6h1ravblg` (disposable). A Free web service `m727-free` and a Starter one `m727-paid`, both `docker.io/traefik/whoami:v1.10.1`, were created from the create page and deleted after the walk. Headless Chromium, at 1440 and 390 px:

- **Create page:** Free preselected, the web note under the rows; Starter took it away; Free brought it back. New Postgres opened on Free with the Postgres note under the rows, at both widths.
- **Free service:** Events and Deploys opened on the spin-down notice (1136 × 44 px at 1440, one line; 358 × 74 px at 390, the text wrapping beside the icon with Upgrade now ending it), Upgrade now `href` `/services/<id>/compute`. Settings → General showed "See remaining free usage." under the Compute Plan row, its link `/billing#free-usage`. The Compute page's Free group opened on the web note beside the SMTP rule.
- **Paid service:** no spin-down notice on Events or Deploys and no usage notice on Settings; its Compute page's Free group still carries the note, which describes the Free group.
- **Suspended Free service** (suspended through GraphQL, then resumed): Events and Deploys showed the suspended notice and no spin-down notice, Settings kept the usage notice as Render's does; after the resume the spin-down notice was back.
- **Pending frame:** with every GraphQL request held 5 s, a click from the project page into the Free service drew the Deploys frame with the spin-down notice (44 px) in the place the ready page puts it.

**Production half:** recorded below (§ Walk on production).

## Unblocked 2026-12-01 (loopx w4)

- **Affected:** w4/m727/t006 (production half), w4/m727/t010.
- **Source:** verified evidence. The newest pin on `origin/main` is `b09178fd07` (`chore(deploy): pin platform images to fe6c44514c5c`, 2026-12-01 13:49 UTC), and `git merge-base --is-ancestor 8b2cb9b34a fe6c44514c5c` succeeds. `dashboard.bex.co`'s main bundle (`/_assets/index-CuIGwaKn.js`, fetched 14:25 UTC) carries "Your free instance will spin down with inactivity", `services.freeUsageNoticeLink` "remaining free usage", the web note without "one-off jobs" and the Postgres note.
- **Gate left:** none. bex-canary bills as `operator_excluded`, and short-lived Starter fixtures there are approved (w4/306 D3, 2026-10-31), so the paid web service costs nothing.
- **Next:** walk t006's production half as the QA user in `bex-canary` on a disposable Free and a disposable Starter web service at 1440 and 390 px, record it below, delete both, then close with t010.

## Walk on production (t006, 2026-12-01, 14:20–15:00 UTC)

Production pin `fe6c44514c5c`, signed in as the QA user (`scripts/qa-login.sh`, session revoked afterwards) in `bex-canary`. A Free web service `qa-20261201-m727-free` (`srv-dc7dgmk1picc73ecbg80`, disposable) and a Starter one `qa-20261201-m727-paid` (`srv-dc7dgmim2ujc73di09ug`, disposable), both `docker.io/traefik/whoami:v1.10.1`, were created through GraphQL and deleted after the walk; the canary's own services were not touched. Headless Chromium, at 1440 and 390 px:

- **Free service:** Events and Deploys opened on "Your free instance will spin down with inactivity, which can delay requests by 50 seconds or more. Upgrade now" (1136 × 44 px at 1440; 358 × 74 px at 390, wrapping beside the icon), above the event count and the deploy list. Upgrade now led from both pages to `/services/<id>/compute`. Settings → General showed "See remaining free usage." under the Compute Plan row ("Free | 0.1 CPU 512 MB"), and its link opened `/billing#free-usage` on Included usage with "23.9 of 750 Free instance hours used this month" in view. The Compute page's Edit opened the picker on the Free group's note, "Free instances spin down after periods of inactivity. They do not support SSH access, scaling, or persistent disks." beside the SMTP rule. No page scrolled sideways at 390.
- **Paid service:** no spin-down notice on Events or Deploys and no usage notice on Settings, at both widths; its Compute picker's Free group carries the same note.
- **Suspended Free service** (`suspendService`, then `resumeService`): Events and Deploys showed "Manually suspended" and no spin-down notice, and Settings kept the usage notice, at both widths; after the resume the notice was back on both pages.
- **Create page** (`/web/new`, Existing Image `docker.io/traefik/whoami:v1.10.1`): Free preselected with the web note under the rows; Starter took it away and Free brought it back, at both widths. **New Postgres** (`/new/database`) opened on Free with "Free databases expire after 30 days and are intended for testing and prototyping." under the rows; Basic 256MB took it away and Free brought it back, at both widths.
- **Pending frame:** with every GraphQL request held 5 s, a click from the dashboard's Ungrouped Resources into the Free service drew the frame with the spin-down notice, but 52 px above the ready page's (y 217 against 269 at 1440, 283 against 335 at 390). The link opens the bare URL `/services/<id>`, which redirects to Deploys, and the frame there had no "Deploys" heading because the heading came from the pathname alone. Fixed with this close: `serviceRootLandingLabelKey` (`service-nav.tsx`) names the tab a bare URL lands on (Deploys, a cron job's Runs, a static site's Events) as `ServiceRouteContentSkeleton` previews it, and the layout uses it when the path names no tab. Every service's frame at its bare URL now carries its heading. The tree's dashboard on dev-4 (a throwaway Kratos identity and a Free service `m727-frame-free`, both deleted afterwards) put the frame's heading and notice where the ready page puts them: Deploys at y 217 and the notice at 269 at 1440, 283 and 335 at 390. Tests: `service-nav.test.ts` and three cases in `services.$serviceId.test.tsx` (the frame at `/services/app` for an unknown type on Free, a web service and a cron job), which fail with the fallback removed.
