# w1 · m700 — The Environment page's save button offers Render's choices for each kind of service

**Worker:** worker1 **Goal:** every kind of service, the build source and the environment group save their variables with Render's choices, in Render's order and with Render's default. **Status:** blocked (pin must carry `1af6bf7388`; t001–t005 and t007–t009 done; t006 waits for the production walk, then t010)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's save choices per kind in `docs/render-artifacts/service-environment-page.md` — **DONE** | 30m | — |
| [t002](done/t002.md) | Each kind of service offers Render's save choices — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The main button follows auto-deploy, as Render's does — **DONE** | 1h | t002 |
| [t004](done/t004.md) | A build source saves with "Save and rebuild" or "Save only" — **DONE** | 2h | t001 |
| [t005](done/t005.md) | A suspended service shows one plain "Save" — **DONE** | 20m | t002 |
| [t006](t006.md) | Locales, and a walk of each kind on dev-1 and production | 1h | t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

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
- **Follow-ups filed (t007):** [w1/208](../../208.md) (open what a save started) and [w1/209](../../209.md) (Render's menu icons). The toast words are [w4/793](../../../w4/793.md). The Link control already matches (w4/m740).

### Local walk (t006, simulated)

On the dashboard's offline stub (`dashboard/scripts/local-bex.mjs`, a scratch copy with one service of each kind added: a repository-built web service with Auto-Deploy on and one with it off, an image-backed web service, a suspended one, an image-backed and a repository-built cron job, and the static site), fake values only. This is not a production result. In all eight languages at 1440 and 390 px:

- Each kind showed Render's choices in Render's order and the main button its rule picks; the suspended service one plain Save.
- Save bar (112 runs, each after a real hover of the menu button, no refused or retried run): nothing scrolled sideways, and every menu sat inside the 16 px gutter with no label cut. At 1440 px every label fit on one line. At 390 px a long label wraps inside its button: the longest, the Russian repository-built cron job's "Save, rebuild, and apply on next run", takes five lines and a 170 px bar (106 px for one line); twelve label and language pairs need two or more lines.
- Loading frame (224 runs: every kind, eight languages, 1440 and 390 px, on a direct load and after a real hover of the Environment link, each sampled while the variable reads were confirmed held before and after the sample; two runs that timed out were redone). The page frame is the editor's read state, which this milestone does not change. For the fixture whose variable and file counts match the skeleton's rows (two variables, one file), the Environment Variables and Secret Files cards match the finished page to the pixel at both widths. For the added fixtures, with one variable and no file, the variables card ends 61 px (1440) or 105 px (390) shorter than its frame and the files card moves up with it, the skeleton's representative row count. On every kind the Linked Environment Groups card grows by 82 to 382 px once its groups load. Neither the frame nor these cards are in this milestone's diff; no window scrolled sideways.
- Not walked on the stub, which serves neither: the build source's tab and an environment group's page. Their save bars are the same component; component tests cover their choices and defaults.


## Production walk (t006, not run yet)

**Gate:** pin must carry `1af6bf7388`, the commit that shipped t001–t005 and t007–t009. Production's pin was `97dadfd94331` when it landed, which does not carry it.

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
