# w9 · m872 — A cron job's runs keep its last successful deploy's environment until the next deploy, command edits included

**Worker:** worker9 **Goal:** every run of a cron job (scheduled, Trigger Run, and the runs after a command edit) uses the environment variables, secret files and linked environment groups of its most recent successful deploy, and Save-only changes reach its runs only through its next successful deploy, as Render's cron jobs do since 2026-12-07 **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Record Render's cron contract after 2026-12-07: whether a command save deploys, the cron save, Link and Unlink labels, the docs sentences | 45m | — |
| [t002](t002.md) | A cron command edit applies the new command over the serving release's recorded configuration, with no build | 2h | t001 |
| [t003](t003.md) | `undeployedChanges`, deploy rows and events after a command edit, alike on REST, GraphQL and MCP | 1h | t002 |
| [t004](t004.md) | Dashboard: the command-save toast and the cron save, Link and Unlink labels follow t001, in all eight locales | 1h | t001 |
| [t005](t005.md) | Docs: ADR038 § Environment variables, ADR004's cron bullet, ADR018's cron and environment rows, w1/m700's DoD | 30m | t003, t004 |
| [t006](t006.md) | Production check on a disposable Starter cron job in `bex-canary` | 45m | t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 15m | t008, t009 |

## Definition of done

- On production, a disposable Starter cron job in `bex-canary` deployed with `A=1`, whose `A` is then changed to `2` with Save only, prints `A=1` from a scheduled run, from a Trigger Run, and from the first run after a dashboard command edit, which runs the new command. After a Manual Deploy it prints `A=2`. A secret file and a linked environment group's variable behave the same way.
- Between the Save only and that deploy, REST `GET /v1/services/{id}`, GraphQL `service { undeployedChanges }` and MCP `get_service` report undeployed changes, a command edit included.
- A command edit opens a deploy row only if t001 records that Render's does, and the toast it shows matches Render's.
- The cron job's Environment save choices and its Link and Unlink choices read as Render's bundle does in t001's record, in all eight dashboard languages.
- `docs/ADR038-cron-jobs.md`, `docs/ADR004-app-deployment.md` and the ADR018 Cron job and Env vars rows state the rule with t001's evidence.
- **If t001 finds that Render's command save is itself a deploy that applies saved values**, bex already matches: t002 and t003 close as not needed with that evidence, and the command-edit clause of the first bullet reads "prints `A=2`, as Render's does".

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-07), filed by `/pm` 2026-12-08. Evidence:
  - Render's changelog of 2026-12-07, "Cron jobs now require a deploy to apply environment variable changes", and [render.com/docs/cronjobs](https://render.com/docs/cronjobs) (read 2026-12-07): "If you make changes to a cron job's environment variables, those changes are not applied until the cron job's next successful deploy. Until then, all runs continue using the values from the most recent successful deploy." The changelog adds that undeployed variable changes used to apply to manual runs and command edits too, and that every run type now handles them the same way.
  - Already matching: a Save-only change reaches neither a scheduled run nor a Trigger Run. Each release snapshots its configuration (w1/m152, [ADR004 § Per-release configuration snapshots](../../../docs/ADR004-app-deployment.md), "Cron jobs follow the same rules"), `cronPodSpec` (`lego/operator/internal/controller/app_controller.go:7014`) builds both the CronJob's template and a manual Job's, and `stageEnvWrite` (`lego/backend/internal/secrets/staged.go`) updates the editable Secret while leaving the App's references alone.
  - The divergence: `SetCronJob` (`lego/backend/internal/apps/service.go:6445`, GraphQL `updateCronJob` and the dashboard's Command save) patches `spec.command` onto the App. The command is part of the release fingerprint, so the operator cuts a release, which snapshots the **saved** variables, secret files and linked groups. [w4/593](../../w4/done/593.md) saw on production that a command save opens a `service_updated` deploy.
  - The cron labels in `dashboard/src/features/services/lib/deploy-choices.ts` ("Save and apply on next run", "Link, rebuild, and apply on next run" and the like) come from Render's bundle of 2026-12-03 ([w1/m700](../../w1/blocked/m700/README.md), w4/m740), read before the change.
  - Production on 2026-12-07 had no cron jobs and no App with environment variables serving a release from before snapshots, so nothing live changes and nothing needs migrating.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first): every customer-facing behavior matches render.com. Closes the gap on the ADR018 Cron job row (`docs/ADR018/services-lifecycle.md`) and the Env vars row (`docs/ADR018/environment-config.md`).
- **Expected outcome:** a cron job's configuration changes only when a deploy changes it. A command edit never applies Save-only secrets or variables as a side effect, and every surface reports them as undeployed until the next successful deploy.
- **Why now:** Render changed the rule on 2026-12-07. w1/m700's cron labels, still awaiting their production walk, encode the old rule, so they need the new record before that walk. Production has no cron job yet, so the change reaches no live run. w22/m847 and m848, the other cron work, have shipped, so no open milestone edits the same cron code.
- **Render parity task:** included. The milestone changes what GraphQL `updateCronJob`, REST and MCP report after a command edit, and the dashboard's toast and labels.
- **Related:** [w1/m700](../../w1/blocked/m700/README.md) is blocked on a paid cron walk. t006's disposable cron job in `bex-canary` (a `billing_excluded` workspace, per w9/m448's record) can serve that walk too.
