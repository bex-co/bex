# w1 · m700 — The Environment page's save button offers Render's choices for each kind of service

**Worker:** worker1 **Goal:** every kind of service, the build source and the environment group save their variables with Render's choices, in Render's order and with Render's default. **Status:** done (closed 2026-12-15: t006's paid walk of a repository-built Starter cron job, a Starter private service and a Starter background worker held on production at pin `e65ee82b85b8`, [§ Paid walk](#paid-walk-t006-2026-12-15-pin-e65ee82b85b8))

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's save choices per kind in `docs/render-artifacts/service-environment-page.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | Each kind of service offers Render's save choices — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The main button follows auto-deploy, as Render's does — **DONE** | 1h | t002 |
| [t004](done/t004.md) | A build source saves with "Save and rebuild" or "Save only" — **DONE** | 2h | t001 |
| [t005](done/t005.md) | A suspended service shows one plain "Save" — **DONE** | 20m | t002 |
| [t006](done/t006.md) | Locales, and a walk of each kind on dev-1 and production — **DONE** | 1h | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 7h35m**.

## Definition of done

1. A web service, private service or background worker built from a repository offers "Save, rebuild, and deploy", "Save and deploy" and "Save only". One that is image-backed, or built from a build source, offers "Save and deploy" and "Save only".
2. A static site offers "Save and deploy" (which rebuilds the site, as it does today) and "Save only". A cron job offers "Save, rebuild, and apply on next run" (only when built from a repository), "Save and apply on next run" and "Save only".
3. A build source's Environment tab offers "Save and rebuild" and "Save only". "Save and rebuild" saves and starts one build of the build source, through REST, GraphQL and MCP as well as the dashboard.
4. The main button runs the first choice when the service has auto-deploy on, and "Save only" when it is off. A build source's main button is "Save only". An environment group's main button is its first choice when any linked service that is not suspended has auto-deploy on, and "Save only" otherwise.
5. A suspended service shows one plain "Save" button with no menu.
6. All of the above walked on production at 1440 and 390 px, in all eight locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w1` (2026-11-26), item 1 (a service's Environment page), verified before filing.
  - Render's public dashboard bundle was read 2026-11-26 without sign-in (entry `index-D5V4ZgbE.js`, 459 chunks). Chunk hashes change with every Render deploy, so find the code by the names and strings quoted here.
  - In the `VariablesActionButtons` chunk, `xt({service, allowDeployOnSave})` builds the choices:
    - A suspended service (`state==="Suspended"`) gets none, so the split button is one plain "Save".
    - An `ArtifactSource` (Render's Build Source) gets "Save and rebuild" / "Save only".
    - A static site gets "Save and deploy" / "Save only".
    - A cron job gets "Save, rebuild, and apply on next run" when buildable, then "Save and apply on next run" / "Save only".
    - Every other service gets "Save, rebuild, and deploy" when buildable, then "Save and deploy" / "Save only".
    - Buildable means not image-backed (`env.id!=="image"`) and no `artifactSourceID`.
  - `St` picks the default: `autoDeploy ? options[0].id : "no-deploy"`. The service page passes `autoDeploy: t.autoDeploy===true`. A build source's fragment has no `autoDeploy`, so it defaults to "Save only". `EditableEnvGroup` offers all three choices and defaults to the first when any linked, non-suspended service has auto-deploy on.
  - A workflow's "Save, rebuild, and register" is left out: `.pm/DO_NOT_DO.md` rules workflows out.
  - No flag gates this path. Render's docs list only the three generic choices, which does not contradict the bundle.
- **bex today (checked 2026-11-26):**
  - `dashboard/src/features/services/components/service-environment-editor.tsx` has one `SaveChoice` (`:125`) and one menu (`:1192-1253`) for every kind. The main button is "Save and deploy" unless the service is suspended (w4/m234). The `dockerBuild` prop (`:160-171`) only changes the secret-file dialog's text.
  - On an image-backed service, "Save, rebuild, and deploy" calls `deploys.Service.Rebuild` (`lego/backend/internal/deploys/service.go:723`), which pulls the saved image again and builds nothing. On a service built from a build source it redeploys the build source's build.
  - A static site's "Save and deploy" already rebuilds (`ServedArtifact`, `lego/backend/internal/rollout/served_image.go:128-133`), so its two deploying choices do the same thing.
  - A cron job already applies new values on its next run. Only the labels differ.
  - The build source's tab saves only (`dashboard/src/features/build-sources/components/build-source-environment-tab.tsx:110-118`). The backend refuses every other mode (`lego/backend/internal/secrets/batch.go:114-117`), and its comment says that matches Render, which the bundle contradicts.
  - The editor already has the service's `autoDeploy`, `imagePath` and `buildSourceId` from `useServer`.
- **Not a duplicate of:**
  - w5/m44, which built the editor and its three choices.
  - w4/m234 (saves on a suspended service) and w4/m180 (what a configuration-only deploy reruns).
  - ADR018's env-vars row ([environment-config.md](../../../../docs/ADR018/environment-config.md)), which claims "the three Render save choices" without Render's rule per kind.
  - [w10/m375](../../../w10/blocked/m375/README.md) (auto-deploy reads what will actually happen) is adjacent: this milestone's default reads the same `autoDeploy`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the save button never offers a choice that does not apply to the service, and a service whose owner turned auto-deploy off saves without deploying unless the owner picks a deploy, as on Render.
- **Why now:** bex's main button deploys a service whose owner turned auto-deploy off, where Render's only saves. That changes what one of the dashboard's most-used buttons does, not only its label. The rebuild on an image-backed service and the two identical static-site choices mislead today.
- **Render parity task:** included (t007). The dashboard's save button changes, and the build source's save gains a rebuild mode on REST, GraphQL and MCP.

## Progress (2026-12-03, `/loopx w1`)

Triage against `main` at `6cc21b35ee`: the premise held. Every kind offered the same three choices with "Save and deploy" on the main button, and bex-api refused any build source save but `save_only` (`secrets/batch.go`). A fresh read of Render's public bundle (entry `index-cUtRrPdm.js`, 453 chunks) found `xt`, `St`, `Ot` and `kt` as filed, with no flag on them; Build Sources are behind `artifact_reuse`, a documented staged rollout bex already shows everyone, so the build source part was built too. [service-environment-page.md § Save choices](../../../../docs/render-artifacts/service-environment-page.md#save-choices-read-2026-12-03-w1m700) has the rules and what bex does.

- **Dashboard.** `saveChoices`, `defaultSaveChoice`, `saveModeOf` and `groupDeploysOnChange` in `deploy-choices.ts` (the Link control's builder, with Render's "Save" words) pick each kind's choices, order and main button; a menu pick runs at once and stays on the button. A suspended service, and a service whose read has not arrived, get one plain "Save". The build source's tab offers "Save and rebuild" / "Save only" and its note says what each does. The services list selects `autoDeploy` for an environment group's default. Long labels wrap inside the button on a phone, and the menu keeps inside the page's gutter.
- **bex-api.** `saveMode: "rebuild"` on a build source saves as `save_only`, then starts one build through `TriggerBuild` (can_operate, billing, audit, the overlapping-deploy policy; an API key also needs the Build sources write permission). A refused build keeps the save and answers `rolloutError`; an empty `rebuild` patch retries only the build. `deploy` is refused, and `rebuild` on an image-backed build source, before anything is written. REST gains `PATCH /v1/build-sources/{buildSourceId}/environment`; GraphQL `patchServiceEnvironment` and MCP `patch_service_environment` take the `bds-` id as before. Render's MCP `update_environment_variables` refuses a build source's id.
- **Tests.** `deploy-choices.test.ts`, `service-environment-editor.test.tsx` § Render's save choices, `env-group-editors.test.tsx` § save choices, `build-source-tabs.test.tsx`, and in Go `secrets/build_source_rebuild_test.go` (one build after the save, the retry, a refused build, a key without the build permission, deploy and an image source refused before writing) and `api/build_source_rebuild_save_test.go` (a member who may edit variables but not run builds saves and starts no build; the route reaches only build sources).
- **Docs.** ADR018 (environment-config, services-lifecycle), ADR097, ADR004 § Saves on a suspended service, ADR006 § Coherent Environment save.
- **Follow-ups filed (t007):** [w1/208](../208.md) (open what a save started) and [w1/209](../209.md) (Render's menu icons). The toast words are [w4/793](../../../w4/done/793.md). The Link control already matches (w4/m740).

### Local walk (t006, simulated)

On the dashboard's offline stub (`dashboard/scripts/local-bex.mjs`, a scratch copy with one service of each kind added: a repository-built web service with Auto-Deploy on and one with it off, an image-backed web service, a suspended one, an image-backed and a repository-built cron job, and the static site), fake values only. This is not a production result. In all eight languages at 1440 and 390 px:

- Each kind showed Render's choices in Render's order and the main button its rule picks; the suspended service one plain Save.
- Save bar (112 runs, each after a real hover of the menu button, no refused or retried run): nothing scrolled sideways, and every menu sat inside the 16 px gutter with no label cut. At 1440 px every label fit on one line. At 390 px a long label wraps inside its button: the longest, the Russian repository-built cron job's "Save, rebuild, and apply on next run", takes five lines and a 170 px bar (106 px for one line); twelve label and language pairs need two or more lines.
- Loading frame (224 runs: every kind, eight languages, 1440 and 390 px, on a direct load and after a real hover of the Environment link, each sampled while the variable reads were confirmed held before and after the sample; two runs that timed out were redone). The page frame is the editor's read state, which this milestone does not change. For the fixture whose variable and file counts match the skeleton's rows (two variables, one file), the Environment Variables and Secret Files cards match the finished page to the pixel at both widths. For the added fixtures, with one variable and no file, the variables card ends 61 px (1440) or 105 px (390) shorter than its frame and the files card moves up with it, the skeleton's representative row count. On every kind the Linked Environment Groups card grows by 82 to 382 px once its groups load. Neither the frame nor these cards are in this milestone's diff; no window scrolled sideways.
- Not walked on the stub, which serves neither: the build source's tab and an environment group's page. Their save bars are the same component; component tests cover their choices and defaults.


## Production walk (t006)

**Gate (cleared 2026-12-03, [Unblock](#unblock-2026-12-03-pin-6b838aba67fc-the-pin-gate-only)):** pin must carry `1af6bf7388`, the commit that shipped t001–t005 and t007–t009. Production's pin was `97dadfd94331` when it landed, which does not carry it.

**Before:** production must serve the commit. Check that the newest `chore(deploy): pin platform images to <sha>` on `origin/main` contains it, that the `deploy.yml` run which put that pin there ran its `deploy` job and finished, and that the assets `dashboard.bex.co` serves are that image's. Record the pin before and after the walk, tie every result to it, and redo the walk if it moves.

**Free only.** In `bex-canary`, every fixture `(disposable)` and named `qa-YYYYMMDD-m700-…`: a Free web service built from a public repository, a Free image-backed web service, a Free static site, a git build source, and an environment group. No plan, billing, payment or role change. A build source's build uses the workspace's included pipeline minutes; if the workspace has none left, skip its rebuild and say so. Use fake values (`FAKE_FLAG=…`) only, and never read another resource's variables.

**As the QA user in `bex-canary`** (`scripts/qa-login.sh`), loading pages one at a time, stopping at the first `429` or `AUTH_OVERLOADED` for 10 minutes, and redoing any run that met a refusal:

1. Create the fixtures above and record each id. Wait until each service's first deploy is live and the build source's first build has finished.
2. On each Environment page, Edit and change `FAKE_FLAG`, then check the choices, their order and the main button at 1440 and 390 px in all eight languages:
   - the repository-built web service with Auto-Deploy on: "Save, rebuild, and deploy" leads, then "Save and deploy", "Save only"; with Auto-Deploy turned off: "Save only" leads;
   - the image-backed one: "Save and deploy", "Save only", "Save and deploy" leading;
   - the static site: "Save and deploy", "Save only";
   - the build source: "Save and rebuild", "Save only", "Save only" leading, and its note;
   - the environment group, linked to the repository-built service: "Save, rebuild, and deploy" leading while that service has Auto-Deploy on, "Save only" once it is off or suspended;
   - the repository-built service suspended: one plain "Save" and no menu.
3. Saves: with Auto-Deploy off, the main button's "Save only" starts no deploy (the Events list gains none). On the build source, "Save and rebuild" starts exactly one build (its Builds list gains one), and "Save only" none. On the image-backed service, "Save and deploy" starts exactly one deploy.
4. Layout, after a real hover and with `EnvVarKeys` held, and on a direct load: the loading frame matches the finished page, the bar and menu move nothing, the window never scrolls sideways, and the menu's labels fit at 390 px in every language (§ Local walk measured the same on the stub).
5. Delete every fixture by its recorded id after a name check, and confirm each answers 404. Log out, and confirm a read answers 401.

**Cron jobs are paid** (ADR030 §7, and §18's $0.70 monthly minimum per cron job). The local walk covered both cron kinds; walking a disposable Starter cron job on production would cost at least $0.70 and needs the user's go-ahead (`/unblock w1`).

Then t010 closes the milestone.

### Run (2026-12-03, pin `6b838aba67fc`)

**Where:** production, as the QA user (an Admin) in `bex-canary` (Scale; its Overlapping Deploy Policy is Wait), in headless Chromium, 14:33–15:54Z. w1/m699 and w1/m693 are on the same pin; neither was walked here.

**One pin.** The newest pin on `origin/main` was `6b838aba67fc` at all 17 reads, from 14:33Z to 15:54Z: before the walk, before and after every sweep and phase, and before the cleanup. No deploy ran: the `deploy.yml` runs in that time, for `e95359800e`, `575a24bad5`, `457a59ad0f` and `901624fd2b`, skipped their `build` and `deploy` jobs. At each read the live sign-in page's 11 script and style files were byte for byte those of the pinned dashboard image (`bex-dashboard@sha256:51ff2a2d…`, its 297 asset files read again from its amd64 layers at 14:33Z), and after each sweep so were all the files its browser had loaded: 46 across the walk, 52 with the sign-in page's, 48 of them not in the previous pin's image.

**At no cost.** Before the first build `bex-canary` had used 15 of its 5,000 included pipeline minutes this month, and 19.4 after the last build (the walk's twelve builds took about four of them), so no build was charged. The web services are Free and the static site is free; a build source and an environment group cost nothing. No cron job and nothing paid was created, no plan, billing, spend or role was touched, and no payment detail was entered.

**The fixtures,** all disposable and named `qa-20261203-m700-…`:

- `qa-20261203-m700-repo` (`srv-dc8ns8oa165c73emeoq0`): a Free web service built from `github.com/bex-co/bex` (`examples/hello-go`, Docker), Auto-Deploy on, with a build filter on that directory so a push elsewhere would not deploy it. One variable, `FAKE_FLAG`.
- `qa-20261203-m700-image` (`srv-dc8ns90a165c73emeos0`): a Free web service from `docker.io/traefik/whoami:v1.10.3`, with two variables and one secret file, the Environment frame's own counts. The second variable and the file were added with `save_only`, and its one deploy stayed one.
- `qa-20261203-m700-static` (`srv-dc8ns98a165c73emeou0`): a Free static site from `examples/static-site`, Auto-Deploy on, with the same kind of build filter. One variable.
- `qa-20261203-m700-bs` (`bds-dc8ns9ga165c73emeovg`): a git build source from `examples/hello-go` (Docker), with a build filter. One variable.
- `qa-20261203-m700-group` (`evg-dc8nsbf2i91s73faomq0`): an environment group with one variable, `FAKE_GROUP_FLAG`, linked to the repository-built service when it was created.
- `qa-20261203-m700-linked` (`srv-dc8okt72i91s73faoq5g`): a Free web service built from that build source, created at 15:27:48Z after the build source's own saves, so their builds did not deploy it. Auto-Deploy on, one variable. Its first deploy failed with "image registry credential is not active yet", filed as [w1/215](../215.md); it is not m700's, and its Environment page does not depend on it.

Every value was a fake (`fake-…`), and no other resource's variables were read.

1. **Step 1 holds.** The fixtures were created 14:35:16–14:35:27Z. By 14:39:21Z every first deploy was live and the build source's first build had succeeded: the image-backed service's in 16 s, the static site's in 28 s, the repository-built service's build in 2 min 18 s. Linking the group at its creation queued one more deploy of that service (`service_updated`, live at 14:39:17Z): the link's own deploy (w4/m740), not a save's.
2. **Step 2 holds: every kind it lists offered Render's choices, in Render's order, with Render's main button, in all eight languages at 1440 and 390 px. DoD 1's third kind, a service built from a build source, did too with its Auto-Deploy on, but not with it off: the defect below.** Each run opened the page, pressed Edit, typed a fake value into the first variable, read the main button, opened the menu after a real hover of its button, read the items, then pressed Escape and Cancel. Nothing was saved, and no run sent a mutation or a write. Each label was compared with the pinned commit's locale file for the page's language.
   - **Auto-Deploy on (sweep 1, 160 runs: five pages, eight languages, two widths, a direct load and a hover each):** the repository-built service offered "Save, rebuild, and deploy", "Save and deploy", "Save only", the first leading. The image-backed service offered "Save and deploy", "Save only", "Save and deploy" leading (bex reads its Auto-Deploy as on). The static site offered "Save and deploy", "Save only", "Save and deploy" leading. The build source offered "Save and rebuild", "Save only", "Save only" leading, with its note "Save only applies changes on the next build. Save and rebuild starts one now." in the page's language. The group offered "Save, rebuild, and deploy", "Save and deploy", "Save only", the first leading. The 155 accepted runs and the five redone ones matched, in every language at both widths.
   - **A service built from the build source (sweep 4, 32 runs; sweep 5, 16 runs):** with Auto-Deploy on it offered "Save and deploy", "Save only", "Save and deploy" leading, in all 32 runs, as DoD 1 asks. **With its Auto-Deploy turned off, the main button still read "Save and deploy" in all 16 runs (every language, both widths), where Render's leads with "Save only".** That is a defect of m700's own, fixed below ([§ A defect of m700's own](#a-defect-of-m700s-own-fixed-in-b67bf326e7)); a save from that main button started a deploy (3 → 4).
   - **The repository-built service with Auto-Deploy turned off (sweep 2, 32 runs, direct loads, no read held):** it led with "Save only", with the same three choices in the menu, and the group, linked to it alone, led with "Save only" too, in every language at both widths. With its Link face then "Link only", its page no longer scrolled sideways at 390 px either (w1/213).
   - **The repository-built service suspended (sweep 3, 48 runs; its Auto-Deploy still off):** its page showed one plain "Save" beside Cancel and no menu in all 32 runs (eight languages, two widths, a direct load and a hover), and the group led with "Save only" (16 runs). **Suspended with its Auto-Deploy turned back on (sweep 6, 32 runs, direct loads):** the service still showed one plain "Save", and the group still led with "Save only", since its only linked service is suspended, in every language at both widths.
3. **Step 3 holds: each save started exactly what it says, counted through bex-api.** Each save was made with the dashboard's own buttons, in English at 1440 px, on a freshly loaded page: Edit, a new fake value in the first variable, then the main button or, after a real hover, a menu item. The fixture's deploys (REST `GET /v1/services/{id}/deploys`, and the `deploy_started`/`build_started` events of `GET /v1/services/{id}/events`) or the build source's builds (`GET /v1/build-sources/{id}/builds`) were counted before and after each one, and a deploying save was followed until what it started had finished. The request's operation and `saveMode` were read from the request, never its values.

   | Saved | Button | Request | Count before → after | Started |
   | --- | --- | --- | --- | --- |
   | repository-built service, Auto-Deploy on | "Save, rebuild, and deploy" (main) | `PatchServiceEnvironment` `rebuild` | 2 → 3 deploys | one, built and live |
   | the same | "Save and deploy" (menu) | `deploy` | 3 → 4 | one, live |
   | the same | "Save only" (menu) | `save_only` | 4 → 4 | none |
   | image-backed service | "Save and deploy" (main) | `deploy` | 1 → 2 | one, live |
   | the same | "Save only" (menu) | `save_only` | 2 → 2 | none |
   | static site | "Save and deploy" (main) | `deploy` (its deploy rebuilds) | 1 → 2 | one, built and live |
   | the same | "Save only" (menu) | `save_only` | 2 → 2 | none |
   | build source | "Save only" (main) | `save_only` | 1 → 1 builds | none |
   | the same | "Save and rebuild" (menu) | `rebuild` | 1 → 2 builds | one, succeeded |
   | group, its service on | "Save, rebuild, and deploy" (main) | `PatchEnvGroupEnvironment` `rebuild` | 4 → 5 of the service's deploys | one, built and live |
   | the same | "Save and deploy" (menu) | `deploy` | 5 → 6 | one, live |
   | the same | "Save only" (menu) | `save_only` | 6 → 6 | none |
   | service built from the build source, Auto-Deploy on (its two deploys before: the failed first one and one manual deploy) | "Save and deploy" (main) | `deploy` | 2 → 3 | one, live |
   | the same | "Save only" (menu) | `save_only` | 3 → 3 | none |
   | the same, Auto-Deploy off (the defect) | "Save and deploy" (main) | `deploy` | 3 → 4 | one, live |
   | repository-built service, Auto-Deploy off | "Save only" (main) | `save_only` | 8 → 8 | none |
   | group, its service off | "Save only" (main) | `PatchEnvGroupEnvironment` `save_only` | 8 → 8 | none |
   | repository-built service, suspended | "Save" (the only button, no menu) | `save_only` | 8 → 8 | none |
   | group, its service suspended | "Save only" (main) | `save_only` | 8 → 8 | none |
   | the same | "Save and deploy" (menu) | `deploy` | 8 → 8 | none: the service is listed pending, and the toast says nothing was deployed |

   - **Events:** each deploying save added its deploy's `deploy_started` (a rebuild also its `build_started`) to the service's Events, and no "Save only" or plain "Save" added either.
   - **Overlapping deploys (the workspace's Wait policy):** on the repository-built service, a "Save, rebuild, and deploy" started a deploy, and while it was still building a second save from the same page, "Save and deploy" from the menu, added exactly one more, which waited (`queued`) and went live after the first had; the first was not cancelled: it finished, and is now `deactivated` behind the second. 6 → 8 deploys. On the build source, "Save and rebuild" from the menu started a build, and while it ran a second save from the same page, whose main button now read "Save and rebuild" (a menu pick stays on the button), started exactly one more (`created`, waiting); both succeeded. 2 → 4 builds.
   - **Through REST and MCP (DoD 3):** with the QA session, the build source's REST `PATCH /v1/build-sources/{id}/environment` and MCP `patch_service_environment` (its `bds-` id, `https://api.bex.co/mcp`) each saved with `save_only` and started no build (4 → 4, 5 → 5), and with `rebuild` answered `rolledOut: true` and started exactly one build, which succeeded (4 → 5 through REST, 5 → 6 through MCP). The dashboard's own save above is GraphQL `patchServiceEnvironment`.
   - **Someone who may not run builds (real, through an API key):** this run's own key, granted only "Build-source environment variables and secret files: write" (no Build sources write, so no Trigger builds), was refused its own build trigger (403, "this API key is not granted the permission this request needs: Trigger builds"). Its REST save with `rebuild` answered 200 with `rolledOut: false` and that refusal as `rolloutError`, and the save stood (the new fake key `FAKE_KEY_PROBE` was listed); with `deploy` it was refused before writing (400, "a build source has nothing to deploy"; its key was not listed). Builds 6 → 6 → 6. The key was revoked by its id (204), was no longer listed, and its next read answered 401. A member role that may edit but not build was simulated only (below).
4. **Step 4 holds for the save bar and its menu. The frames show w1/210 and w1/211, now measured on production, and a new frame gap on the group's page (w1/214). On a phone, the repository-built service's page scrolls sideways in three languages because of the Link button, which is not m700's (w1/213).**
   - **How each frame run went:** a direct load with the variables read held (`EnvVarKeys`; on the group's page its `EnvGroup` read), or a real hover of the Environment link from the page's Settings tab (the group's row on the Environment Groups list), until the browser had fetched the route's code or read, then a click with the same read held. The dashboard batches its reads, so a hold also held what was sent with it, the groups read among them. The sample was taken on a visible page with the read confirmed held before and after it; then the read was released and the finished page measured once nothing was in flight. Each card was compared by its top, from the column's top, and its height. Then came the bar and menu run above.
   - **The bar and the menu move nothing (sweep 1's 155 accepted runs, its five redone ones, and the sweeps below):** typing a value, opening the menu and Cancel moved no card by a pixel. After the finished page, the layout-shift score, leaving out shifts that follow a click or a key, was 0 in every run. (Entering edit mode makes the variables card 16 to 100 px taller at 390 px (none at 1440); that follows the click on Edit and is the editor's rows, not the bar.)
   - **The menu fits at 390 px:** in every run it sat inside the 16 px gutter (its right edge 37 px from the window's, its left at least 67 px in), no item was cut, and neither the main button nor its row overflowed. A long main label wraps inside its button, as m700 designed it: the face is 36 px tall at 1440 in every language, and 44 to 70 px at 390 (three lines for "Save, rebuild, and deploy" in Spanish, Portuguese, Russian and German).
   - **The frame against the finished page,** separately from movement after mounting:
     - The variables and files cards ([w1/211](../211.md), measured on production there): one variable and no file end 61 px (1440) or 105 to 113 px (390) shorter than the frame's two rows, and the empty files card is 67 px (1440) or 52 px (390; 28 px for the repository-built service in English) taller than its one frame row, on the repository-built service, the static site and the build source. With the frame's own counts (two variables, one file) the image-backed service's two cards matched to the pixel in all 32 runs.
     - The groups card ([w1/210](../210.md), measured on production there): it grows when the groups load, by 168 to 221 px at 1440 and 218 to 273 px at 390 on the services, and the build source's own groups card by 201 px and 249 to 341 px.
     - The group's page ([w1/214](../214.md), new): after a hover, the route's frame matched the Group Metadata and Environment cards to the pixel, and the Linked Services card was 12 px taller on the finished page at 1440 px in every language, and at 390 px 16 px taller in English and Chinese and 4 px shorter in the six others: the frame draws the empty "no linked services" box, the finished card the linked service's row. On a direct load, 11 of 16 runs arrived drawn by the server: the browser read the group again, and with that read held the sampled page matched the finished one to 0 px. In the other five (Korean, Spanish, Portuguese and Russian at 1440, Portuguese at 390) the group arrived but the services list did not, so there was no group read to hold; redone with the services read (`Services`) held, the Linked Services card was 52 px (1440) or 68 px (390) shorter than on the finished page.
     - None of these gaps is in m700's diff: m700 changed the save bar, which only appears once the page is finished and Edit is pressed.
   - **Movement after mounting:** the layout-shift score from the sample to the finished page was the frame gaps above landing (at most 0.05); after the finished page it was 0, as above.
   - **Sideways:** no frame and no finished page scrolled sideways, except the repository-built service's finished page at 390 px in Portuguese (10 px), Russian (22 px) and German (3 px), on both ways in and before Edit: the page's scroller (`[data-page-scroll]`), not the window, is wider than the window because the Link button of a group in "Available to link", "Link, rebuild, and deploy" in those languages, does not wrap. That is the Link control (w4/m740), which m700 did not change, filed as [w1/213](../213.md). The save bar never widened the page.
5. **Step 5 holds.** After a check of each one's id, name and workspace, every fixture was deleted by its recorded id between 15:54:10 and 15:54:20Z: the four services (REST `DELETE /v1/services/{id}`), then the build source and the environment group, each answering 204. Each then answered REST `GET` with 404, and the workspace's lists named none of them. The API key had been revoked at 15:27:18Z (204, no longer listed, its next read 401). No project or environment was created. The QA session was logged out (`qa-login.sh --logout`), and Kratos `whoami`, REST and GraphQL then answered 401 to its old cookie. The account's language was not touched: each run set its language in its own browser context only.

**Refusals and runs that did not count.** No request was refused: no `429` and no `AUTH_OVERLOADED` in any run. Not counted: ten trial runs in English before the sweeps, four diagnostic loads, and a first pass of sweep 1 stopped after 51 clean runs, because it recorded sideways scrolling for the edit stage only (the whole sweep was run again). Five of the group's direct loads met no group read to hold (above); they were redone, first without a hold (not counted as frames) and then with the services read held. One save's page load timed out in the network (`net::ERR_TIMED_OUT`, the build source's "Save and rebuild"), before anything was sent; it was redone. The first "Save and deploy" on the service built from the build source came before it had a live release ([w1/215](../215.md)): it started no deploy, the editor stayed open, and it was redone after one manual deploy.

**Not checked on production:**

- **The cron job,** both kinds: a cron job costs at least $0.70 (ADR030 §18), and walking one is the user's decision. The stub walk (§ Local walk) and the component tests (`service-environment-editor.test.tsx` § Render's save choices, `deploy-choices.test.ts`) cover its choices.
- **A private service or background worker:** neither can be Free on bex, so none was made. They take the web service's rule, which the component tests cover.
- **A member whose role may edit variables but not run builds:** the walk may not change a member's role, so this is simulated: `TestBuildSourceRebuildSaveIsAuthorizedAsABuild` (`lego/backend/internal/api/build_source_rebuild_save_test.go`, with fakes) passed at `575a24bad5` on this machine, as in CI: the save stands, the build is refused as forbidden, and no build starts. The API key above is the real path.
- **A scoped API key on GraphQL or MCP:** both gate the coherent save on the wrong permission, already filed as [w34-routine/050](../../../w34-routine/done/050.md); a key that may not run deploys rebuilding a service is [w34-routine/078](../../../w34-routine/done/078.md). Neither is m700's. The REST route the build source gained checks the build-source permissions, as the key test shows.
- **The pipeline-minutes notice** on a rebuilding choice (the workspace had minutes left), **a refused rebuild's retry** (an empty `rebuild` patch), and **saves in the seven other languages** (the choices were read in all eight; the saves ran in English).
- **Opening what a save started:** not built yet ([w1/208](../208.md)).

### A defect of m700's own, fixed in `b67bf326e7`

**What the walk found.** `qa-20261203-m700-linked` (disposable), a Free web service built from the walk's build source, reports no repository and its own Auto-Deploy (`autoDeploy: true` when created). With Auto-Deploy on, its Environment page offered "Save and deploy", "Save only" with "Save and deploy" leading, as it should (sweep 4, 32 runs). After `setAutoDeploy(false)` the main button still read "Save and deploy" in all eight languages at 1440 and 390 px (sweep 5, 16 runs), and a click on it started a deploy (3 → 4 deploys, `saveMode: deploy`). Render's `St` leads with "Save only" there (`autoDeploy: service.autoDeploy === true`), and DoD 4 asks the same.

**Why.** `deploysOnChange` (`dashboard/src/features/services/lib/deploy-choices.ts`) read every service with no repository as image-backed, whose Auto-Deploy `false` is bex's default for want of a branch. A service built from a build source has no repository either (`linkBuildSourceSpec` clears it), but its Auto-Deploy is its owner's choice, which its build source's builds honor (ADR097 § Carrier rebuild & fan-out), and Render's `St` leads with "Save only" when it is off. The services list did not select `buildSourceId`, so an environment group's main button had the same blind spot. The Link control reads the same rule (w4/m740), so it started such a service on "Link and deploy" too.

**The fix (`b67bf326e7`).** `deploysOnChange` counts Auto-Deploy off on a service with a `buildSourceId`, and the services list selects `buildSourceId`. With Auto-Deploy on, nothing changes. Component tests cover the save button, the Link control and the group's rule for such a service with Auto-Deploy on and off; the off cases fail on the old rule. The artifacts (`service-environment-page.md` § Save choices, `env-groups-live-parity.md`) and ADR018's env-vars row say so.

**Rerun once production carries `b67bf326e7`** (as the QA user in `bex-canary`, at no cost): create a Free web service built from a disposable git build source (if its first deploy fails with "image registry credential is not active yet", [w1/215](../215.md), deploy it once by hand), turn its Auto-Deploy off, and check on its Environment page, in all eight languages at 1440 and 390 px, that the main button reads "Save only" with "Save and deploy", "Save only" in the menu, that its main button starts no deploy (counted through bex-api), and that its Link control in Linked Environment Groups starts on "Link only"; with Auto-Deploy on, "Save and deploy" leads. Link an environment group to it alone and check the group's main button reads "Save only". Delete the fixtures by id and log out.

**Done 2026-12-03 at pin `818bc30a9576`: the fix held** ([§ Rerun of the fix's check](#rerun-of-the-fixs-check-2026-12-03-pin-818bc30a9576)).

### Rerun of the fix's check (2026-12-03, pin `818bc30a9576`)

**Where:** production, as the QA user (an Admin) in `bex-canary` (Scale), in headless Chromium, 21:10–21:23Z. w1/m701 and w1/m755 are on the same pin; neither was walked or touched here.

**One pin.** The newest pin on `origin/main` was `818bc30a9576` (`d5e9a3e0f3`) at all seven reads, from 21:09Z to 21:23Z: before the fixtures, before the first sweep, after the second, before the saves, after the last sweep, and after the cleanup, so every result falls between two reads that agree. No deploy ran in that time: no `deploy.yml` run started between 21:05Z and the end. At each read the live sign-in page's 11 script and style files were byte for byte those of the pinned dashboard image (`bex-dashboard@sha256:7047522e…`), and after each sweep so were all the files its browser had loaded: 27 across the rerun with the sign-in page's, 24 of them not in the previous pin's image.

**At no cost.** `bex-canary` had used 19.4 of its 5,000 included pipeline minutes this month at 21:13Z, after the build source's one build, and 19.4 at 21:22Z, so no build was charged. The web service is Free; a build source and an environment group cost nothing. No cron job and nothing paid was created, no plan, billing, spend or role was touched, and no payment detail was entered.

**The fixtures,** all disposable and named `qa-20261203-m700-rerun-…`, each with one fake variable:

- `qa-20261203-m700-rerun-bs` (`bds-dc8tlmvsch0s73918fjg`): a git build source from `examples/hello-go` (Docker), with a build filter on that directory. Its first build succeeded by 21:11:59Z.
- `qa-20261203-m700-rerun-svc` (`srv-dc8tmg2vhsas73d4f6pg`): a Free web service built from that build source, created at 21:12:32Z after that build, reporting no repository and `autoDeploy: true`. Its first deploy failed at once with "image registry credential is not active yet": [w1/215](../215.md) again, on this pin. One manual deploy (REST `POST /v1/services/{id}/deploys`) was live by 21:13:53Z, and every check below came after that live release.
- `qa-20261203-m700-rerun-group` (`evg-dc8tmjavhsas73d4f6r0`): an environment group created linked to nothing, so it sat in the service's "Available to link".

Each sweep run loaded the service's Environment page, or the group's page, directly in its own browser context with the page's language set. On the service's page it read the group's Link control in "Available to link" and opened its menu after a real hover. On both it then pressed Edit, typed a fake value into the first variable, read the save bar's main button, opened its menu after a real hover, read the items, and pressed Escape and Cancel. Nothing was saved and no sweep run sent a mutation or a write. Each label was compared with the pinned commit's locale file for the page's language.

1. **Auto-Deploy on (16 runs, eight languages, 1440 and 390 px):** the main button read "Save and deploy", its menu "Save and deploy", "Save only", and the group's Link control "Link and deploy" with "Link and deploy", "Link only", in every run. The menu sat inside the 16 px gutter and no page scrolled sideways.
2. **Auto-Deploy off** (GraphQL `setAutoDeploy(enabled: false)`, deploys 2 → 2), **16 runs:** the main button read "Save only", its menu still "Save and deploy", "Save only", and the group's Link control "Link only" with "Link and deploy", "Link only", in every language at both widths: the defect is gone. At pin `6b838aba67fc` the same service led with "Save and deploy" in all 16 such runs. The menu sat inside the 16 px gutter and no page scrolled sideways.
3. **"Save only" starts no deploy (English, 1440 px, the dashboard's own main button):** on a freshly loaded page, Edit, a new fake value in `FAKE_FLAG`, then the main button, which read "Save only". It sent GraphQL `PatchServiceEnvironment` with `saveMode: save_only` (its operation and mode were read from the request, never its values) and answered `rolledOut: false`, and the toast read "Environment saved without a deploy. Use a standard deploy to apply any pending changes." The service's deploys (REST `GET /v1/services/{id}/deploys`) stayed 2 → 2, and its `deploy_started`/`build_started` events (`GET /v1/services/{id}/events`) 2 → 2; the save added one event of another kind and no deploy start. The save stood: the stored `FAKE_FLAG` equalled the typed fake value (compared in the script, never printed). At pin `6b838aba67fc` the same click, then reading "Save and deploy", started a deploy (3 → 4).
4. **"Link only" starts no deploy:** on the service's freshly loaded Environment page, the group's Link control in "Available to link" read "Link only"; its main button sent `LinkEnvGroup` with `deployMode: NO_DEPLOY`, answered no `deployId` or `buildId`, and the group then listed the service among its links. Deploys 2 → 2, start events 2 → 2 (the link added one event of another kind).
5. **The group, linked to that service alone (16 runs, eight languages, 1440 and 390 px):** the group's page led with "Save only", with "Save, rebuild, and deploy", "Save and deploy", "Save only" in its menu, in every language at both widths: its only linked service, built from the build source, has Auto-Deploy off, and Render's `kt` leads with "Save only" when no linked service that is not suspended deploys on a change. The menu sat inside the 16 px gutter and no page scrolled sideways.
6. **Cleanup:** after a check of each one's id, name and workspace, the service, the build source and the group were deleted by their recorded ids between 21:22:49 and 21:22:53Z, each answering 204. Each then answered REST `GET` with 404, and a name-filtered list of `bex-canary` named none of them (21:23:04Z). The QA session was logged out at 21:23:07Z (`qa-login.sh --logout`), and Kratos `whoami`, REST and GraphQL then answered 401 to its old cookie. The account's language was not touched: each run set its language in its own browser context only.

**Refusals and runs that did not count.** No request was refused: no `429` and no `AUTH_OVERLOADED` in any run, and no run was redone. Not counted: one trial run in English at 1440 px before the sweeps, with Auto-Deploy on (it matched).

**Not checked on this rerun:** a way in by hovering a link (every run was a direct load; the fix changes which choice leads, not how the page loads), the loading frame, saves in the seven other languages (the choices were read in all eight; the save and the link ran in English), "Save and deploy" from the menu with Auto-Deploy off, and such a service suspended. The cron job is still the user's decision (§ Production walk).

## Unblock (2026-12-03, pin `6b838aba67fc`): the pin gate only

- **Affected:** w1/m700 t006 (§ Production walk) and t010.
- **Source:** verified evidence for the pin. The user has not said whether a worker may walk a paid cron job on production, and nothing here assumes an answer.
  - **The pin carries m700.** Production's newest pin, `chore(deploy): pin platform images to 6b838aba67fc` (`eacbda8178`, 2026-12-03 13:12:04Z), carries `1af6bf7388` (`git merge-base --is-ancestor 1af6bf7388 6b838aba67fc` exits 0).
  - **Its `deploy.yml` run (47107812823) deployed it.** The `deploy` job ran 13:10:39–13:19:00Z and succeeded. The seven `deploy.yml` runs since, up to `457a59ad0f`, skipped their `build` and `deploy` jobs.
  - **Production serves this pin's dashboard.** At 14:33Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:51ff2a2d…`, its 297 asset files read again from its amd64 layers), 8 of them not in the previous pin's image.
- **Next:** § Production walk as the QA user in `bex-canary`, with disposable free fixtures only, every result tied to one pin. No cron job and nothing else that costs money. Then close the milestone if the definition of done holds without the cron job, or park it again with the user's cron job decision as the only gate.
- **Outcome (2026-12-03):** every free step held at pin `6b838aba67fc` except one, a defect of m700's own: a service built from a build source led with "Save and deploy" with its Auto-Deploy off ([Run](#run-2026-12-03-pin-6b838aba67fc), [§ A defect of m700's own](#a-defect-of-m700s-own-fixed-in-b67bf326e7)). It is fixed in `b67bf326e7`, so the milestone is parked again on that commit's deploy and a rerun of the fix's check, and on the user's cron job decision, which this run did not take. t006 and t010 stay open.

## Unblock (2026-12-03, pin `818bc30a9576`): the fix's pin gate only

- **Affected:** w1/m700 t006 (the rerun of [§ A defect of m700's own](#a-defect-of-m700s-own-fixed-in-b67bf326e7)) and t010.
- **Source:** verified evidence for the pin. The user has still not said whether a worker may walk a paid cron job on production, and nothing here assumes an answer.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to 818bc30a9576` (`d5e9a3e0f3`, 2026-12-03 19:46:37Z), carries `b67bf326e7` (`git merge-base --is-ancestor b67bf326e7 818bc30a9576` exits 0).
  - **Its `deploy.yml` run (47182854463) deployed it.** The `build` job ran 19:15:38–19:45:13Z and the `deploy` job 19:45:20–19:52:58Z, both successful. The six `deploy.yml` runs since, up to `2ef5f1fe3c`, skipped their `build` and `deploy` jobs.
  - **Production serves this pin's dashboard.** At 21:09Z the live sign-in page's 11 script and style files were byte for byte those of the pinned image (`bex-dashboard@sha256:7047522e…`, its 297 asset files read from its amd64 layers), 8 of them not in the previous pin's image.
- **Next:** the rerun of § A defect of m700's own as the QA user in `bex-canary`, at no cost: a disposable Free git build source, a Free web service built from it and an environment group, every result tied to one pin. No cron job and nothing else that costs money. If the fix holds, park the milestone again with the user's cron job decision as its only gate; if it does not, fix it and park on the new commit's pin.
- **Outcome (2026-12-03):** the fix held at pin `818bc30a9576` ([§ Rerun of the fix's check](#rerun-of-the-fixs-check-2026-12-03-pin-818bc30a9576)): a Free service built from a build source, with its Auto-Deploy off, led with "Save only" and its Link control with "Link only" in all eight languages at 1440 and 390 px, its "Save only" and "Link only" started no deploy (2 → 2, counted through bex-api), and a group linked to it alone led with "Save only"; with its Auto-Deploy on it still led with "Save and deploy". The milestone is parked again with the user's cron job decision as its only gate. t006 (its cron job line) and t010 stay open.

## Unblock (2026-12-14, `/pm`): the user's paid-walk decision

- **Affected:** t006 (the cron job), then t010.
- **Source:** explicit user decision, 2026-12-14, answering `/pm-brainstorm one aspect of render parity` item 1 ("同意，上限 $1"): a worker may create disposable paid resources for a production walk only in `bex-canary`, at most $1 in all at list price per walk (a cron job's minimum month charge included), deleted within 2 hours and each checked gone (`404`), with no workspace plan or payment-method change. [w4/850](../../../w4/done/850.md) writes the rule into `.claude/skills/loopx/worker.md`.
- **Chosen:** option A: one disposable Starter cron job built from a repository in `bex-canary` ($0.70, its minimum month charge under ADR030 §18), its Environment save choices walked at 1440 and 390 px in eight languages with its builds counted before and after each save, then deletion. Only the repository-built one: an image-backed second one would take the walk past $1.
- **Remaining gates:** none that needs a person; production already carries the code and its fix (`1af6bf7388`, `b67bf326e7`).
- **Next:** the worker runs the walk as written, records each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total under the public-board rules, and closes the milestone when its definition of done holds.

- **Outcome (2026-12-15):** the walk held ([§ Paid walk](#paid-walk-t006-2026-12-15-pin-e65ee82b85b8)): the cron job, and a Starter private service and background worker that the same $1 also covered, and the milestone closed.

## Paid walk (t006, 2026-12-15, pin `e65ee82b85b8`)

**Where:** production, as the QA user (an Admin) in `bex-canary`, in headless Chromium, 12:22–13:08Z, under the paid-walk rule ([w4/850](../../../w4/done/850.md)) and option A of [§ Unblock (2026-12-14)](#unblock-2026-12-14-pm-the-users-paid-walk-decision). Option A named the cron job. DoD 1's private service and background worker, never walked because neither can be Free, fit in the same $1 for less than a cent, so they were walked too.

**One pin.** The newest pin on `origin/main` was `e65ee82b85b8` (`02e4a6c9e7`, 10:00:11Z) at 12:22Z, 12:27Z, 12:34Z and 13:08Z. It carries `1af6bf7388`, `b67bf326e7`, w1/208's `3327e3b1b6` and w4/793's `109ae0955f`. The cluster ran its images throughout: the dashboard on `bex-dashboard@sha256:cc677e70…` and bex-api on `bex-operator@sha256:f2672a87…`, the digests the pin commit names. That includes the pods that replaced those lost with a node at 12:44Z (below). Every label was compared with that pin's locale files.

**Render, re-read.** [w9-routine/m872](../../../w9-routine/done/m872/README.md) asked that the cron labels be checked again after Render's 2026-12-07 change to which values a cron run uses. Render's dashboard as served on 2026-12-15 (entry `index-DIMk472h.js`, chunk `VariablesActionButtons-Aqlspsff.js`, sha256 `350dc0e55c7f86d4…`) still builds a cron job's choices in `xt` as "Save, rebuild, and apply on next run" (only when it builds its own repository), then "Save and apply on next run" and "Save only". `St` still leads with the first choice when `autoDeploy` is on and with "Save only" when it is off. DoD 2 stands as filed.

**The fixtures,** each created over REST from `github.com/bex-co/bex` (branch `main`, Docker), Auto-Deploy on, a build filter on its own directory, one variable `FAKE_FLAG` holding fake values only:

- `qa-20261215-m700-cron` (`crn-dcgj2o5ca1ms739n5kp0`) (disposable): a Starter cron job from `examples/cron-demo`, schedule `0 0 1 1 *`, so no run fell within its life. It was created at 12:24:00Z, its first build and deploy were live at 12:25:35Z, and it was deleted at 12:33:18Z. It lived 9 minutes.
- `qa-20261215-m700-pserv` (`srv-dcgj8gi44obc73foohe0`) (disposable): a Starter private service from `examples/hello-go`. It was created at 12:36:18Z, live at 12:38:22Z, and deleted at 13:07:07Z, with its pod gone by 13:08:30Z. It lived 32 minutes.
- `qa-20261215-m700-worker` (`srv-dcgj8h5ca1ms739n62ng`) (disposable): a Starter background worker from `examples/hello-go`. It was created at 12:36:20Z, live at 12:38:04Z, and deleted at 13:07:07Z, with its pod gone by 13:08:30Z. It lived 32 minutes.

**Cost:** at most $0.73 at list price (`pricing.yaml`), inside the $1.

- The cron job's monthly minimum is $0.70 (ADR030 §18: owed once by a cron job the hourly sweep saw active, not prorated). Its run charge is $0, since it never ran.
- The private service and the worker were Starter at $4.90 a month, counted until their pods were gone: 1,932 s and 1,930 s, $0.0072 together.
- Four builds drew on the workspace's included pipeline minutes. Their deploys took 6.2 minutes in all, which would be $0.0215 at $0.0035 a minute if any had been charged.
- No fixture lived 2 hours, and no plan, payment method or role changed.

**How each sweep run went:** a direct load of the service's Environment page in its own browser context, with that context's language cookie (the page's `lang` matched in every run). The run pressed Edit on the Environment Variables card and revealed the walk's own `FAKE_FLAG`, whose saved value is read-only until revealed. It typed a fake value, read the main button, opened the menu after a real hover of its button, and read the items. Then it pressed Escape and Cancel. No sweep run sent a GraphQL mutation or a REST write.

1. **The cron job, Auto-Deploy on (16 runs, 12:27–12:28Z, eight languages at 1440 and 390 px):** the main button read "Save, rebuild, and apply on next run". The menu read "Save, rebuild, and apply on next run", "Save and apply on next run" and "Save only", in each language's words, in every run.
2. **Its saves, counted through bex-api** (English, 1440 px, the dashboard's own buttons on a freshly loaded page; REST deploys and `deploy_started`/`build_started` events before and after; the operation and `saveMode` read from the request, never its values; the stored `FAKE_FLAG` compared with the typed value in the script, never printed):

   | Saved | Button | Request | Deploys | Starts | What followed |
   | --- | --- | --- | --- | --- | --- |
   | Auto-Deploy on | "Save, rebuild, and apply on next run" (main) | `PatchServiceEnvironment` `rebuild` | 1 → 2 | one build, one deploy | the toast "Updated environment variables for this cron job. Triggering a build.", and the page opened the deploy, live 46 s later |
   | the same | "Save and apply on next run" (menu) | `deploy` | 2 → 3 | one deploy, no build | the toast title alone, as Render's names neither; the page stayed; live in 2 s |
   | the same | "Save only" (menu) | `save_only` | 3 → 3 | none | the toast title alone |
   | Auto-Deploy off | "Save only" (main) | `save_only` | 3 → 3 | none | the same |
   | suspended, Auto-Deploy on | "Save" (the only button) | `save_only` | 3 → 3 | none | the same |

   Each save stood: the stored value equalled the one typed.

3. **The cron job, Auto-Deploy off** (REST `autoDeploy: "no"` at 12:30:04Z, deploys 3 → 3; **16 runs**, 12:30–12:31Z): the main button read "Save only", with the same three choices in the menu, in every language at both widths.
4. **The cron job, suspended with its Auto-Deploy turned back on** (12:31:40Z; **16 runs**, 12:31–12:33Z): one plain "Save" beside Cancel and no menu button, in every language at both widths.
5. **The background worker and the private service, Auto-Deploy on (16 runs each):** each read "Save, rebuild, and deploy" on the main button, with "Save, rebuild, and deploy", "Save and deploy" and "Save only" in the menu. **With Auto-Deploy off** (13:04:05Z; **16 runs each**), each led with "Save only", with the same menu, in every language at both widths. On the private service, the main button's "Save only" sent `save_only`, and its deploys stayed 1 → 1, with no start events, while the save stood. The toast read "Updated environment variables for this private service."
6. **Layout, in all 112 counted sweep runs:** the menu sat inside the 16 px gutter. At 390 px its right edge was 16 px from the window's for the cron job's long labels in German, Spanish, Portuguese and Russian, and 37 px otherwise; at 1440 px it was 45 px. No item was cut, and neither the window nor the page's scroller scrolled sideways. The main button is 36 px tall at 1440 px in every language. At 390 px the cron job's "Save, rebuild, and apply on next run" wraps to 51 px (English, Korean, Chinese), 70 px (Japanese, Portuguese), 89 px (German, Spanish) or 108 px (Russian). "Save, rebuild, and deploy" takes 44 to 70 px, and "Save only" 44 px (51 px in Russian).
7. **Cleanup.** Each fixture's name, workspace and plan were checked before it was deleted by its id (`DELETE`, 204 each). Each then answered `GET` with 404, `bex-canary`'s name-filtered list named none, and the cluster held none of their objects (the cron job's CronJob by 12:33:37Z, the other two's pods by 13:08:30Z). The QA session was logged out (`qa-login.sh --logout`, 12:33:41Z and 13:07:41Z), and REST, GraphQL and Kratos `whoami` then answered 401 to its cookie. Each run set its language in its own browser context, so the account's language was not touched.

**Refusals and runs that did not count.** There was no `429` and no `AUTH_OVERLOADED` in any run. One trial run (English, 1440 px, the cron job with Auto-Deploy on) came before the sweeps and was not counted. Four runs met production's outage of 12:39–13:02Z (below): the worker's first in English at 1440 px (a 503 on the page), and the private service's Russian 390 px run and both Chinese runs (a click timeout, a 502 and a 503, then Kratos 500s). Each was redone. The private service's three were tried once more at 12:46Z, while Kratos still answered 500, and those tries were not counted either. Every run redone after 13:02Z held.

**Production outage during the walk (not m700's).** At 12:39Z the dashboard's only pod began failing its probes. At about 12:44Z the platform node it ran on, `bex-platform-8wptv-ngtxz`, went NotReady. It was Ready again by 12:47Z.

- The dashboard answered 503 until its replacement pod served at 12:46:13Z.
- That node held `auth/kratos-db`'s primary, so sign-in failed: Kratos answered 500 and sessions read as 401.
- CloudNativePG's failover stalled with `targetPrimary: pending`, "Waiting for all WAL receivers to be down to elect a new primary". The surviving replica's walreceiver (started at 12:43:28Z, `tcp_user_timeout=5000`, `wal_receiver_timeout` 5 s) still read `streaming` over an ESTABLISHED socket to the dead primary, with no message since 12:43:29Z, 18 minutes later.
- At 13:02:05Z this walk sent SIGTERM to that one walreceiver, and nothing else. The postmaster restarted it, the Service's empty endpoints refused it, and CNPG promoted `kratos-db-2` at 13:02:29Z. The cluster was healthy with two instances at 13:03:22Z, and the walk's session, created at 12:35Z, was still valid.
- Why the walreceiver ignored both timeouts is not known. It is left for an owner as a follow-up.

**Not checked on production:**

- An image-backed cron job: a second cron job's $0.70 minimum would take the walk past $1 (§ Unblock (2026-12-14)). The component tests and the stub walk cover its two choices.
- An environment group linked to a cron job.
- A way in by hovering a link, and the loading frame: every run was a direct load, and m700 changes the save bar, not the frame.
- Saves in the seven other languages: the choices were read in all eight, and the saves ran in English.
- The Secret Files card's own save bar: the fixtures held no file. Since [w35/m1085](../../../w35/done/m1085/README.md) it builds its choices with the same `saveChoices`.
