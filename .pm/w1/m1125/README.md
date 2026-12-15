# w1 · m1125 — A service's Settings sections are Render's, in Render's order

**Worker:** worker1 **Goal:** each service type's Settings page and its index list Render's sections, with Render's titles and in Render's order: Build and Deploy apart, Registry Credential inside Build, one Delete or suspend section, and a cron job laid out as Render's. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's Settings sections per service type in `docs/render-artifacts/service-settings-page.md` | 45m | — |
| [t002](t002.md) | `serviceSettingsSections` follows Render's order, with Build and Deploy as two sections for a repo-backed service | 1h15m | t001 |
| [t003](t003.md) | Registry Credential becomes a row of Build; Suspend and Delete become one "Delete or suspend" section | 1h | t002 |
| [t004](t004.md) | A cron job: Render's order, Auto-Deploy in Deploy, "Cron Job Notifications", and no Deploy Hook section | 45m | t002 |
| [t005](t005.md) | Index, loading frames, anchors and eight locales | 45m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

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
- **Not a duplicate of:** [w5/m52](../../w5/done/m52/README.md) and [w5/m124](../../w5/done/m124/README.md) (2026-07/08) matched an older Render layout with one "Build & Deploy" section; [w35/m1083](../../w35/done/m1083/README.md) added the `#deploy` anchor inside Build. `/pm-search` finds no open item for the order.
- **Left out:** PR Previews (`.pm/DO_NOT_DO.md`), Authentication ([w1/148](../done/148.md)), and Render's Git Credentials row (`#GIT-WORKSPACE-OWNED`). A static site's Redirects/Rewrites and Headers, which Render keeps on their own pages, are not this milestone.
- **Recommendation recorded in place of an open decision (not a user decision):** remove the cron job's Deploy Hook section, as Render's page has none, and keep its endpoint answering until the user decides (t006 files it), under [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): the parity-sufficient change ships, the variant is filed.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** someone moving from Render finds every setting where Render puts it.
- **Why now:** Render has since split Build from Deploy, and [w1/m1124](../blocked/m1124/README.md), [w1/m1126](../m1126/README.md)–[w1/m1128](../m1128/README.md) rework the same page; one ordering pass avoids reworking the frames five times.
- **Render parity:** included: the dashboard changes; no API change.
