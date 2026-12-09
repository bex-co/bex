# w10 · m866 — A cron job's runs use only what its last successful deploy carried, and a command edit reaches the next run without a deploy, as on Render (2026-12-07)

**Worker:** worker10 **Goal:** environment variables, secret files and env group values saved with "Save only" reach a cron job's runs only through its next successful deploy, whatever starts the run (its schedule, Trigger Run or a command edit), and editing a cron job's command applies to the next run without opening a deploy, as Render's 2026-12-07 change made it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's cron contract of 2026-12-07 in `docs/render-artifacts/cron-runs.md` and ADR038: the changelog, the docs paragraph, each command mutation's response shape and Render's REST and MCP treatment of a command change | 45m | — |
| [t002](t002.md) | Operator: a command-only change keeps the served release's config snapshot and mints no new release generation | 2h | t001 |
| [t003](t003.md) | Backend: a cron command change on GraphQL, REST and MCP reaches the next run as t001 records, with no deploy row and no `undeployedChanges` | 1h30m | t002 |
| [t004](t004.md) | Dashboard: the command-save toast says the next run uses the new command, in eight locales | 40m | t003 |
| [t005](t005.md) | Live check on `dev-10`, then on production with a disposable cron job in `bex-canary` | 1h | t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 45m | t006, t007 |
| [t009](t009.md) | Closeout | 15m | t008 |

## Definition of done

1. On production, in a disposable cron job (in `bex-canary`, deleted afterwards) that has a successful deploy, a variable, a secret file and an env group value each changed with **Save only** are absent from (a) the next scheduled run, (b) a Trigger Run and (c) a run after a command edit; after **Save and apply on next run** (or any successful deploy) the next run reads the new values.
2. Editing the cron job's command (the field Render's `updateCronJobCommand` changes, as t001 maps it) opens no deploy row and emits no `deploy_started` on GraphQL; the next run executes the new command. REST `PATCH /v1/services/{id}` and MCP `update_service` do what t001 records for Render's REST and MCP, and read the same on all three surfaces.
3. The dashboard's command-save toast no longer says a deploy applies the command, in all eight locales.
4. `docs/render-artifacts/cron-runs.md`, `docs/ADR038-cron-jobs.md` and the Cron job row of [`docs/ADR018/services-lifecycle.md`](../../../docs/ADR018/services-lifecycle.md) record the rule; `docs/render-artifacts/render-changelog.md`'s 2026-12-07 row and `docs/render-artifacts/docs-pages.md`'s `cronjobs` row read `matched` with this milestone named.
5. `make test lint` (operator), `go test ./...` (backend) and `yarn lint && yarn test` (dashboard) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w10` 2026-12-08, item 1, filed by `/pmx them all to w10` at `origin/main` `4ab89f2697`. Render's changelog entry [Cron jobs now require a deploy to apply environment variable changes](https://render.com/changelog/cron-jobs-now-require-a-deploy-to-apply-environment-variable-changes) (2026-12-07): "Previously, environment variable changes that you saved without deploying would also take effect when you triggered a manual run or edited the cron job's command. Now, all types of runs handle environment variable changes identically." Render's [cronjobs](https://render.com/docs/cronjobs) page (hash `be81b622789d`, was `fe8c9f24a28d` in `docs-pages.md`) added: "If you make changes to a cron job's environment variables, those changes are not applied until the cron job's next successful deploy. Until then, all runs continue using the values from the most recent successful deploy." In Render's dashboard bundle (`index-oEQgs4-r.js`, 2026-12-07), `updateCronJobCommand` and `updateCronJobSchedule` return only `...cronJobFields`, while `updateCronJobDockerCommand`, `…Plan`, `…Branch`, `…BuildCommand`, `…BaseDir` and `…DockerfilePath` return `build { id }`: a command edit starts no build.
- **bex today:** a cron job's `Command` is in the operator's release identity (`lego/operator/internal/controller/release_identity.go:88,223`). A dashboard command save goes through `patchFetched` (`lego/backend/internal/apps/service.go:7377`) and opens a `settings_change` deploy row (REST trigger `service_updated`, seen live in [w4/593](../../w4/done/593.md)). The new release snapshots the env Secret as it stands (`ensureReleaseConfigSnapshot`, `release_config_snapshot.go:228`), so Save-only variables, secret files and env group values reach every later run: the behavior Render just removed. REST `PATCH` and MCP `update_service` run under `rollout.WithSaveOnly` and hold the command for the next deploy instead (w8/m135). The toast `services.cronCommandSaved` says "A deploy is applying the new command; runs after it use it." (`dashboard/src/features/services/locales/en.ts:2822`). Scheduled and manual runs already both start from the served CronJob's template (`reconcileCronJob` `app_controller.go:6135`, `convergeCronRuntime` `:6298`), so (a) and (b) are expected to hold today; (c) is the gap.
- **Relation to w6/m864:** [w6/m864](../../w6/m864/README.md) t001 dispositions the 2026-12-07 changelog entry and t003 re-reads the `cronjobs` page; both name this milestone as the gap's owner instead of filing another item, and this milestone's closeout turns those rows `matched`.
- **Recommendation, not a user decision** (ADR008 Render parity first): bex follows Render's evidence above. If t001 finds Render's command save does start a build or deploy server-side, DoD 2 changes to match Render and t002–t004 narrow to keeping Save-only values out of the run that deploy starts (about 2h less). REST and MCP follow what t001 records for Render's own REST and MCP, not the dashboard bundle.
- **Goal linkage:** ADR008 Render parity first; the Cron job row of [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md) and [ADR038](../../../docs/ADR038-cron-jobs.md).
- **Expected outcome:** a value saved but not yet deployed (a new secret, a staging URL) never reaches a production cron run because someone edited the command, and a command edit takes effect at the next run without a deploy, as on Render.
- **Why now:** Render changed the rule on 2026-12-07, and bex's command-edit path is exactly the old behavior Render removed: today a Save-only secret goes live on the next command edit. The 2026-12-14 drift run will also report the changelog entry and the `cronjobs` page until this lands.
- **Render parity task included:** the milestone changes what the REST, GraphQL and MCP surfaces and the dashboard do on a cron command save.
