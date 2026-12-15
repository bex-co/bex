# w1 · m1125 — A service's Settings sections are Render's, in Render's order

**Worker:** worker1 **Goal:** each service type's Settings page and its index list Render's sections, with Render's titles and in Render's order: Build and Deploy apart, Registry Credential inside Build, one Delete or suspend section, and a cron job laid out as Render's. **Status:** done (t001–t004 and t006–t008 in `2d8a3a750e`; t005's frame fixes in `c699a9fce7` and `58ac6dad61`, walked on production pin `6891292baf61` in eight locales at 1440 and 390 px on 2026-12-15)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's Settings sections per service type in `docs/render-artifacts/service-settings-page.md` — **DONE** | 45m | — |
| [t002](done/t002.md) | `serviceSettingsSections` follows Render's order, with Build and Deploy as two sections for a repo-backed service — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Registry Credential becomes a row of Build; Suspend and Delete become one "Delete or suspend" section — **DONE** | 1h | t002 |
| [t004](done/t004.md) | A cron job: Render's order, Auto-Deploy in Deploy, "Cron Job Notifications", and no Deploy Hook section — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Index, loading frames, anchors and eight locales — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 5h45m**.

## Definition of done

1. Each service type's Settings index and page list Render's sections in Render's order (`docs/render-artifacts/service-settings-page.md`): Build and Deploy are separate sections for a repo-backed service, Registry Credential is a row of Build, and every type ends with one "Delete or suspend" section.
2. A cron job's Settings lists General, Compute, Build, Deploy (with Auto-Deploy), Log Stream (when the plan allows), Notifications and Delete or suspend, with no Deploy Hook section, and its notification row reads "Cron Job Notifications" with Render's help text.
3. Old anchors (`#deploy`, `#source`, `#registry-credential`, `#suspend`, `#danger-zone`) still land on the right place.
4. Each type's loading frame matches its page at 1440 and 390 px in all eight locales, walked on dev-1 and, for a Free web service and a static site, on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` (2026-12-14: a service's Settings page), verified against Render's bundle and docs and bex's `main` at `39c9e63788`, filed by `/pmx them to w1`. Item 2.
- **Evidence (2026-12-14):** Render's public dashboard bundle, read 2026-12-14 without sign-in (entry `index-CyDLP_q0.js`, 504 chunks; the Settings page is in `index-C1TLYQNg.js`). Chunk hashes and minified names change with every Render deploy, so find the code by the strings quoted here.
  - Server Settings `items`: General; Build (or Image); Deploy; Custom Domains; PR Previews; Networking (web and static); Authentication (`oauth_proxy` flag); Edge Caching (web); Notifications; Log Stream (not static); Health Checks; Maintenance Mode (web); "Delete or suspend". A reader without update permission sees one card titled "Build & Deploy" (or "Deploy" for an image) in place of each of Build and Deploy.
  - Cron Settings: General, Compute, Build (or Image), Deploy, Log Stream, Notifications, Delete or suspend. No Deploy Hook; `cronJobFields` has no `deployKey`. Notification label "Cron Job Notifications".
  - bex at `39c9e63788`: `dashboard/src/features/services/lib/settings-sections.ts` puts Deploy inside Build ("Build & Deploy" in the index), Registry Credential and Suspend as their own sections, Notifications before Health Checks, Log Stream last, and a cron job's hook as its own section.
- **Not a duplicate of:** [w5/m52](../../../w5/done/m52/README.md) and [w5/m124](../../../w5/done/m124/README.md) (2026-07/08) matched an older Render layout with one "Build & Deploy" section; [w35/m1083](../../../w35/done/m1083/README.md) added the `#deploy` anchor inside Build. `/pm-search` finds no open item for the order.
- **Left out:** PR Previews (`.pm/DO_NOT_DO.md`), Authentication ([w1/148](../148.md)), and Render's Git Credentials row (`#GIT-WORKSPACE-OWNED`). A static site's Redirects/Rewrites and Headers, which Render keeps on their own pages, are not this milestone.
- **Recommendation recorded in place of an open decision (not a user decision):** remove the cron job's Deploy Hook section, as Render's page has none, and keep its endpoint answering until the user decides (t006 files it), under [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): the parity-sufficient change ships, the variant is filed.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** someone moving from Render finds every setting where Render puts it.
- **Why now:** Render has since split Build from Deploy, and [w1/m1124](../m1124/README.md), [w1/m1126](../m1126/README.md)–[w1/m1128](../../m1128/README.md) rework the same page; one ordering pass avoids reworking the frames five times.
- **Render parity:** included: the dashboard changes; no API change.

## Triage (2026-12-14, `/loopx w1`)

**Work.** The premise held on `main` at `5006fd1d27`: `settings-sections.ts` still put Deploy inside Build ("Build & Deploy" in the index), Registry Credential, Suspend and the cron job's Deploy Hook in sections of their own, Notifications before Health Checks and Log Stream last. Render's bundle, read again the same day under the entry `index-DIMk472h.js`, still has the order t001 records. DoD 4's production walk needs these commits on production, so the milestone parks on the pin once the rest has shipped.

## Unblock (2026-12-15, `/loopx w1`)

- **Affected:** t005 (its production walk) and t009.
- **Source:** verified evidence, no user decision. The newest pin on `origin/main` is `02e4a6c9e7` (`chore(deploy): pin platform images to e65ee82b85b8`), and `git merge-base --is-ancestor c699a9fce7 e65ee82b85b8` succeeds. Production's `dashboard` Deployment has rolled out the image that pin names (`bex-dashboard@sha256:cc677e70a5c8…`).
- **Remaining gates:** none. The production walk may create only Free fixtures, so it spends nothing; t005's rule against creating a cron job on production stands.
- **Next:** t005's production walk as written (a disposable Free web service and a disposable static site in `bex-canary`, eight locales at 1440 and 390 px, and an existing first-party cron job if `bex-canary` has one), then t009 closes the milestone when DoD 4 holds.
- **Outcome (same day):** the walk ran on pin `e65ee82b85b8` and parked again. In `bex-canary`, a Scale workspace, the frames left out Log Stream and drew Networking's below-Scale view, so DoD 4 did not hold; `58ac6dad61` fixes both, checked on dev-1 on Scale, Pro and Hobby ([t005](t005.md)). The gate is now ``pin must carry `58ac6dad61` ``.

## Unblock again (2026-12-15, `/loopx w1`)

- **Affected:** t005 (its second production walk) and t009.
- **Source:** verified evidence, no user decision. The newest pin on `origin/main` is `196bbabe0e` (`chore(deploy): pin platform images to 6891292baf61`), and `git merge-base --is-ancestor 58ac6dad61 6891292baf61` succeeds. Production's `dashboard` Deployment has rolled out the image that pin names (`bex-dashboard@sha256:a79a8c6e262f…`), and `bex-api` runs the pinned `bex-operator@sha256:3cd3a89186aa…`.
- **Production has changed the same page since:** that pin also carries [w1/m1128](../../blocked/m1128/README.md) (`efdea073fa`: no Port section, no Max shutdown delay row) and [w1/m1200](../../blocked/m1200/README.md) (`732a442d2f`, `6891292baf`: Delete or suspend as Render's bare button group, Publish Directory as a row of Build, no Static Site section). The walk judges this milestone's definition of done against the page as it now stands, and names any difference that belongs to those milestones rather than to this one.
- **Remaining gates:** none. The walk creates only Free fixtures, so it spends nothing; t005's rule against creating a cron job on production stands.
- **Next:** t005's production walk (a disposable Free web service and a disposable static site in `bex-canary`, eight locales at 1440 and 390 px, and the old anchors), then t009 closes the milestone when DoD 4 holds.
- **Outcome (same day):** the walk held in all 32 runs and on every old anchor ([t005](done/t005.md)): on the Free web service and the static site, each section and the index were Render's, in Render's order, in eight locales, and each frame matched its page at 1440 and 390 px, Log Stream and Scale's rule editor included. w1/m1128 and w1/m1200 had since removed the Port and Static Site sections and made Delete or suspend a bare button group; none of them left a difference between frame and page. The definition of done holds, and the milestone closed.
