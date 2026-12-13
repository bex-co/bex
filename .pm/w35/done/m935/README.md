# w35 · m935 — Cron dashboard: Render's Command, Docker Command and Schedule fields, and Render's cron Logs

**Worker:** worker35 **Goal:** a cron job's create form, Settings and Logs present its command, Docker command and schedule the way Render's dashboard does **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | New Cron Job: Render's Command field, and Docker Command under Advanced — **DONE** | 60m | — |
| [t002](done/t002.md) | Settings → Deploy: Render's Command and Docker Command labels and help — **DONE** | 30m | — |
| [t003](done/t003.md) | Schedule field: Render's help, placeholder and the header's wording — **DONE** | 45m | — |
| [t004](done/t004.md) | Cron Logs: no instance tags and no instance filter — **DONE** | 45m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- New Cron Job: a native cron shows Render's "Command" field; a Docker/image cron shows Docker Command under Advanced only.
- Settings → Deploy uses Render's Command / Docker Command labels and help.
- The schedule field on both pages shows Render's help and placeholder and previews every schedule in the header's words.
- Cron Logs show no instance tag or instance filter.
- All copy is present in the 8 dashboard locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** creating and editing a cron job reads like Render's dashboard.
- **Why now:** these are the first screens every cron creator sees, and the schedule field's blank preview contradicts the header m643 already aligned.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render bundle (public, read 2026-12-10, re-verified 2026-12-13): `NewServiceSourceCode-DzghuzBJ.js` (`Bn` native Command field `{id:"command", label:"Command", labelHelp:"The command to run periodically.", mono:true, prefix:"$", pillText:Ie(rootDir)}`), `index-CyDLP_q0.js` (`Fw` Schedule field with `Nw="*/5 * * * *"`, Wikipedia link `https://en.wikipedia.org/wiki/Cron#Cron_expression`, and `tte(s)` preview; `Z5` Docker Command; `yw` Settings native Command; `Iw` CronJob Settings Deploy switch), `AuthContext-D8N-7b9j.js` (`tte` cronstrue formatter), `CronJobLogs-Cy3NxEEX.js` / `CronJobDeployContainer-5LgZbsvl.js` (`shouldDisplayInstanceId:!1`).
- Deferred, needs a signed-in Render walk: cron Settings' section order and whether Render's cron Settings has a Deploy Hook (Render's deploy-hook docs say every service has one; the bundle suggests the cron page does not).

## Render parity audit (t005, 2026-12-13)

| Surface | Checked against Render (public bundle re-verified 2026-12-13 & `render.com/docs/cronjobs`) | Result |
| --- | --- | --- |
| Dashboard New Cron Job (`new-service-page.tsx`, `create-service-input.ts`, `create-form.tsx`) | Native cron (Git native runtimes & native Build Sources) renders `"Command"` with `"The command to run periodically."` and `$` (`<rootDir>/ $`) prefix; Docker Git, Existing Image, and container Build Source crons omit the main command field and expose `"Docker Command"` under Advanced with Render's Dockerfile `CMD`/`ENTRYPOINT` help, submitting `dockerCommand` | Parity (`create-service-input.test.ts`, `services.new.test.tsx`) |
| Dashboard Settings → Deploy (`cron-deploy-section.tsx`, `service-settings-skeleton.tsx`, `runtime.ts`) | Native cron shows `"Command"` with `"The command to run periodically."` and `$` / `<rootDir>/ $` prefix; Docker and image crons show `"Docker Command"` with `"Optionally override your Dockerfile's CMD and ENTRYPOINT instructions with a different command to start your service."` and `"Edit Docker Command"`. Operational-vs-deploy save path split for Build-Source-linked native crons (`ab6ebb3ab6`) preserved | Parity (`cron-deploy-section.test.tsx`, `services.$serviceId.settings.test.tsx`, `route-skeletons.test.tsx`) |
| Dashboard Schedule field (`cron-schedule-help.tsx`, `cron.ts`, `cron-schedule-words.ts`, 8 locales) | Both New Cron Job and Settings → Deploy show `"The schedule for the command as a cron expression."` linking `"cron expression."` to `https://en.wikipedia.org/wiki/Cron#Cron_expression`, placeholder `*/5 * * * *`, and `describeCronRun` preview matching the header (`w3-routine/m643`); retired shape-limited `describeCron` and 17 unused locale keys across all 8 locales | Parity (`cron.test.ts`, `services.new.test.tsx`, `cron-deploy-section.test.tsx`, `i18n/__tests__/`) |
| Dashboard Cron Logs & deploy logs (`service-type.ts`, `log-viewer.tsx`, `log-filter-bar.tsx`, `deploy-log-panel.tsx`, `deploy-detail-page.tsx`, `services.$serviceId.logs.tsx`) | Matches Render's `shouldDisplayInstanceId: false` in `CronJobLogs` and `CronJobDeployContainer`: hides `[instance]` tags, omits `instance:` from Add a filter and Instance from the Filters popover (offering `level:` alone), skips `instance` label discovery, and treats typed `instance:...` as literal text; web services keep both | Parity (`service-logs-shell.test.tsx`, `log-filter-bar.test.tsx`, `deploy-log-panel.test.tsx`, `deploy-detail-page.test.tsx`) |
| REST, GraphQL & MCP APIs (`lego/backend/internal/apps/graphql.go`, `build_strategy.go`, `service.go`) | Confirmed no backend change needed: GraphQL `createService` already accepts `dockerCommand` for Docker Git, Existing Image, and container Build Source crons and resolves it onto `spec.Command` / `spec.StartCommand`; REST and MCP cron and log contracts are unaffected | No change needed |

## Simplify pass (t006, 2026-12-13)

- Extracted `isNativeCronCommand(runtime, builder)` in `dashboard/src/features/services/lib/runtime.ts` so `isCronCommandOperational`, `CronDeploySection`, and `CronDeployCardSkeleton` share one canonical runtime-kind predicate.
- Removed redundant `showImageCommand` and `showBuildSourceDockerCommand` aliases from `BuildShape` in `dashboard/src/features/services/lib/create-service-input.ts`, reusing `isImageSource` and `isContainerBuildSource` directly for both crons and non-cron services.
