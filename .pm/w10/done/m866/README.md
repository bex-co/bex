# w10 · m866 — A cron job's runs use only what its last successful deploy carried, and a command edit reaches the next run without a deploy, as on Render (2026-12-07)

**Worker:** worker10 **Goal:** environment variables, secret files and env group values saved with "Save only" reach a cron job's runs only through its next successful deploy, whatever starts the run (its schedule, Trigger Run or a command edit), and editing a cron job's command applies to the next run without opening a deploy, as Render's 2026-12-07 change made it. **Status:** done (shipped in `a9d7cd19f0`; held on production at pin `64966eb927d6` on 2026-12-09)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's cron contract of 2026-12-07 in `docs/render-artifacts/cron-runs.md` and ADR038: the changelog, the docs paragraph, each command mutation's response shape and Render's REST and MCP treatment of a command change — **DONE** | 45m | — |
| [t002](done/t002.md) | Operator: a command-only change keeps the served release's config snapshot and mints no new release generation — **DONE** | 2h | t001 |
| [t003](done/t003.md) | Backend: a cron command change on GraphQL, REST and MCP reaches the next run as t001 records, with no deploy row and no `undeployedChanges` — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Dashboard: the command-save toast says the next run uses the new command, in eight locales — **DONE** | 40m | t003 |
| [t005](done/t005.md) | Live check on `dev-10`, then on production with a disposable cron job in `bex-canary` — **DONE** | 1h | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t008 |

## Definition of done

1. On production, in a disposable cron job (in `bex-canary`, deleted afterwards) that has a successful deploy, a variable, a secret file and an env group value each changed with **Save only** are absent from (a) the next scheduled run, (b) a Trigger Run and (c) a run after a command edit; after **Save and apply on next run** (or any successful deploy) the next run reads the new values.
2. Editing the cron job's command (the field Render's `updateCronJobCommand` changes, as t001 maps it) opens no deploy row and emits no `deploy_started` on GraphQL; the next run executes the new command. REST `PATCH /v1/services/{id}` and MCP `update_service` do what t001 records for Render's REST and MCP, and read the same on all three surfaces.
3. The dashboard's command-save toast no longer says a deploy applies a native cron's command, in all eight locales. (Amended 2026-12-08 by t001: a Docker or image cron's Docker Command save still deploys, as Render's `updateCronJobDockerCommand` builds, so its toast keeps naming the deploy.)
4. `docs/render-artifacts/cron-runs.md`, `docs/ADR038-cron-jobs.md` and the Cron job row of [`docs/ADR018/services-lifecycle.md`](../../../../docs/ADR018/services-lifecycle.md) record the rule; `docs/render-artifacts/render-changelog.md`'s 2026-12-07 row and `docs/render-artifacts/docs-pages.md`'s `cronjobs` row read `matched` with this milestone named.
5. `make test lint` (operator), `go test ./...` (backend) and `yarn lint && yarn test` (dashboard) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w10` 2026-12-08, item 1, filed by `/pmx them all to w10` at `origin/main` `4ab89f2697`. Render's changelog entry [Cron jobs now require a deploy to apply environment variable changes](https://render.com/changelog/cron-jobs-now-require-a-deploy-to-apply-environment-variable-changes) (2026-12-07): "Previously, environment variable changes that you saved without deploying would also take effect when you triggered a manual run or edited the cron job's command. Now, all types of runs handle environment variable changes identically." Render's [cronjobs](https://render.com/docs/cronjobs) page (hash `be81b622789d`, was `fe8c9f24a28d` in `docs-pages.md`) added: "If you make changes to a cron job's environment variables, those changes are not applied until the cron job's next successful deploy. Until then, all runs continue using the values from the most recent successful deploy." In Render's dashboard bundle (`index-oEQgs4-r.js`, 2026-12-07), `updateCronJobCommand` and `updateCronJobSchedule` return only `...cronJobFields`, while `updateCronJobDockerCommand`, `…Plan`, `…Branch`, `…BuildCommand`, `…BaseDir` and `…DockerfilePath` return `build { id }`: a command edit starts no build.
- **bex today:** a cron job's `Command` is in the operator's release identity (`lego/operator/internal/controller/release_identity.go:88,223`). A dashboard command save goes through `patchFetched` (`lego/backend/internal/apps/service.go:7377`) and opens a `settings_change` deploy row (REST trigger `service_updated`, seen live in [w4/593](../../../w4/done/593.md)). The new release snapshots the env Secret as it stands (`ensureReleaseConfigSnapshot`, `release_config_snapshot.go:228`), so Save-only variables, secret files and env group values reach every later run: the behavior Render just removed. REST `PATCH` and MCP `update_service` run under `rollout.WithSaveOnly` and hold the command for the next deploy instead (w8/m135). The toast `services.cronCommandSaved` says "A deploy is applying the new command; runs after it use it." (`dashboard/src/features/services/locales/en.ts:2822`). Scheduled and manual runs already both start from the served CronJob's template (`reconcileCronJob` `app_controller.go:6135`, `convergeCronRuntime` `:6298`), so (a) and (b) are expected to hold today; (c) is the gap.
- **Relation to w6/m864:** [w6/m864](../../../w6/done/m864/README.md) t001 dispositions the 2026-12-07 changelog entry and t003 re-reads the `cronjobs` page; both name this milestone as the gap's owner instead of filing another item, and this milestone's closeout turns those rows `matched`.
- **Recommendation, not a user decision** (ADR008 Render parity first): bex follows Render's evidence above. If t001 finds Render's command save does start a build or deploy server-side, DoD 2 changes to match Render and t002–t004 narrow to keeping Save-only values out of the run that deploy starts (about 2h less). REST and MCP follow what t001 records for Render's own REST and MCP, not the dashboard bundle.
- **Goal linkage:** ADR008 Render parity first; the Cron job row of [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md) and [ADR038](../../../../docs/ADR038-cron-jobs.md).
- **Expected outcome:** a value saved but not yet deployed (a new secret, a staging URL) never reaches a production cron run because someone edited the command, and a command edit takes effect at the next run without a deploy, as on Render.
- **Why now:** Render changed the rule on 2026-12-07, and bex's command-edit path is exactly the old behavior Render removed: today a Save-only secret goes live on the next command edit. The 2026-12-14 drift run will also report the changelog entry and the `cronjobs` page until this lands.
- **Render parity task included:** the milestone changes what the REST, GraphQL and MCP surfaces and the dashboard do on a cron command save.

## Progress (2026-12-08)

- **Triage: work.** Render's bundle (`cronjob-C8t_DPZ1.js`, read 2026-12-08) answers a native cron's `updateCronJobCommand` with `...cronJobFields` only, while bex's native cron Command save (`SetCommands` into `spec.startCommand`, a build input of a native cron, `release_identity.go:182`) rebuilt the cron and opened a `settings_change` deploy whose snapshot carried every Save-only value into later runs. The premise did not hold for a Docker or image cron: Render's `updateCronJobDockerCommand` answers `build { id }` and its dashboard opens that deploy, so bex keeps deploying there (t001).
- **Shipped (t001–t004, t006–t008):** a native cron's command is operational (`appv1alpha1.CronCommandOperational`): out of the release-v2 fingerprint and `SpecRollsRelease`, written to `spec.command` by every surface, read by each run whatever release serves (held template, view, Restart and rollback), and older fingerprints adopted so the upgrade opens no release. REST and MCP apply it at the next run by recommendation (Render's Update Service says only that nothing deploys). Dashboard toast "The next run uses the new command." in eight locales. Docs: `docs/render-artifacts/cron-runs.md`, ADR038, the ADR018 Cron job and Env vars rows.
- **Shipped in `a9d7cd19f0`** (2026-12-09). Parked until production carries it.
- **Left (t005, t009):** `dev-10` could not run the check: the shared local cluster's API was unreachable on 2026-12-08 (`scripts/dev-env.sh 10 status`: connection refused, no default StorageClass), and a `dev-N` stack reuses the shared cluster's operator, so it cannot run this operator change anyway; the operator half is covered by the reconcile tests. The production check (DoD 1–3 with a disposable cron job in `bex-canary`) waits for a production pin carrying the code commit; then t009 turns the 2026-12-07 row of `docs/render-artifacts/render-changelog.md` and the `cronjobs` row of `docs/render-artifacts/docs-pages.md` `matched` (w6/m864 files them).

## Unblock (2026-12-09)

- **Affected:** w10/m866 t005, t009. **Source:** verified evidence, the gate cleared by itself. Production's newest pin, `chore(deploy): pin platform images to 64966eb927d6` (`4d0e491208` on `origin/main`), carries `a9d7cd19f0` (`git merge-base --is-ancestor a9d7cd19f0 64966eb927d6` exits 0).
- **Next:** t005 on production with a disposable native-runtime cron job in `bex-canary` (DoD 1–3, deleted afterwards), then t009's closeout. No gate remains.

## Production check (2026-12-09, pin `64966eb927d6`)

**Setup.** `bex-api` and `bex-controller-manager` ran `bex-operator@sha256:c45e1e170f5d…`, and the dashboard ran `bex-dashboard@sha256:71f4b6025ad2…`. These are the digests that `chore(deploy): pin platform images to 64966eb927d6` (`4d0e491208`) sets, and both pods started at 14:50–14:51 UTC, before the check. As the QA user in `bex-canary` (`tea-daif693dqjvc73e7as3g`), the check created:

- the env group `qa-20261209-m866-grp` (disposable, `evg-dccmn4lhltsc73842qeg`) with `GRP=one`;
- the native-runtime cron job `qa-20261209-m866-cron` (disposable, `srv-dccmn65hltsc73842qg0`), created over REST: `render-examples/express-hello-world` on `main`, Node, build `yarn`, `*/2 * * * *`, Starter, with `FOO=one` and the secret file `m866.txt` (`file-one`). Its command was `echo "m866 cmd=A FOO=$FOO GRP=$GRP FILE=$(cksum < /etc/secrets/m866.txt)"`, so each run prints the command's letter, the variable, the group value and the file's checksum (`1930909254` for `file-one`, `3051152883` for `file-two`).

Its first deploy `dep-dccmn65hltsc73842qgg` went live. The group was then linked with **Link and apply on next run** (`dep-dccmo7dhltsc73842qjg`), which also went live. Run output was read from `GET /v1/logs`. All times are UTC.

| Step | Run (start) | Printed | Deploys |
| --- | --- | --- | --- |
| Baseline, scheduled | `crr-nqp5vcua1om9tlbd0crd` (14:58:00) | `cmd=A FOO=one GRP=one FILE=1930909254` | 2 |
| **Save only** at 14:58:38: `FOO=two`, `m866.txt` to `file-two`, `GRP=two` (`patchServiceEnvironment` and `patchEnvGroupEnvironment`, `save_only`). Answered `rolledOut: false` with no deploy; the only event was `service_environment_changed` | — | — | 2 |
| (a) next scheduled run | `crr-bfmrsbr7ehid5ge3hvqc` (15:00:00), and `crr-12eb96lk0eej37bmjqpl` (15:02:00) | `cmd=A FOO=one GRP=one FILE=1930909254` | 2 |
| (b) Trigger Run (`POST /v1/cron-jobs/{id}/runs`) | `crr-71b65n52ttepoor7pid6` (15:02:24) | `cmd=A FOO=one GRP=one FILE=1930909254` | 2 |
| (c) dashboard Command row at 15:03:23 (Settings, Edit command, Save changes: `SetStartCommand`) to `cmd=B`. It left Edit with no toast; the only event was `commands_changed`, with no `deploy_started` | `crr-l8frqnutjpsn4p5eath1` (15:04:00, scheduled) | `cmd=B FOO=one GRP=one FILE=1930909254` | 2 |
| REST `PATCH /v1/services/{id}` (`envSpecificDetails.startCommand`) to `cmd=C` at 15:04:25: 200, no `deployId` | `crr-olgqa2m3drei90m2ulpo` (15:04:40, Trigger Run) | `cmd=C FOO=one GRP=one FILE=1930909254` | 2 |
| **Save and apply on next run** at 15:05:12 (`FOO=three`, saveMode `deploy`): `dep-dccmsa5uleqs73958s60`, Config Change, live 15:05:17 | `crr-4ho8lr86e064od444ti4` (15:06:00, scheduled) | `cmd=C FOO=three GRP=two FILE=3051152883` | 3 |
| MCP `update_service` (`startCommand`) to `cmd=D` at 15:06:19, through a run-minted API key | `crr-pmgajmi36gnnpbrifi4u` (15:08:00, scheduled) | `cmd=D FOO=three GRP=two FILE=3051152883` | 3 |

After the MCP edit, the command read `cmd=D` on REST (`envSpecificDetails.startCommand`), on MCP `get_service` (`command` and `startCommand`) and on GraphQL (`command`). `undeployedChanges` read false on all three surfaces: GraphQL answered `false`, and REST and MCP omitted it. GraphQL's `startCommand` kept the start command the build bakes in (`cmd=A`), as t003 designs: a native cron's build keeps its start command, and each run reads `command`. The dashboard's Deploys page said "3 deploys" (the first build, the group link and the Save-and-apply deploy), with no row for any of the three command edits, and its header read "Runs `…cmd=D…` every 2 minutes". (During the REST edit, `undeployedChanges` read true only because of the Save-only values still waiting.)

**Definition of done.**

1. Holds: a variable, a secret file and an env group value saved with Save only stayed out of (a), (b) and (c), and reached the first run after Save and apply on next run.
2. Holds: the command edits opened no deploy row and emitted no `deploy_started`, and the next run ran the new command. This was true on GraphQL (the dashboard), REST and MCP alike, with `undeployedChanges` false.
3. Holds: a native cron's Command save showed no toast, as Render's does (w9-routine/149). `services.cronCommandSaved` names a deploy only for the Docker/image cron's save, which still deploys (t004).
4. Holds: `docs/render-artifacts/cron-runs.md`, ADR038 and the ADR018 Cron job row record the rule. The changelog's 2026-12-07 row and the `cronjobs` row of `docs-pages.md` now read `matched` (t009).
5. Holds on `main`: `test (operator)` passed at `a9d7cd19f0` and `64966eb927`, `test (backend)` at `02dc04f372`, and `test (dashboard)` at `02dc04f372` and `7ddfa34f59`. All of these commits carry `a9d7cd19f0`, and `go lint` passed at `64966eb927`.

**Not walked.**

- The Docker-cron contrast: a second cron job costs another $0.70. `TestDockerCronCommandSaveStillDeploys` covers it.
- The toast in the other seven languages: the native save shows none in any language.
- `dev-10`, for the reason in t005.

**Cost.** One Starter cron job existed for about 15 minutes. That costs bex-canary at least $0.70 (ADR030 §18). Its one build took about two minutes. No plan, billing or payment detail was touched.

**Cleanup.**

- The cron job and the env group were deleted: each `DELETE` answered 204, and a later `GET` answered 404.
- `bex-canary`'s namespace kept no App, CronJob, Job or Pod of the cron job.
- The API key `qa-20261209-78ba88-mcp` was revoked.
- Both QA sessions were logged out (`qa-login.sh --logout`). Their jars, the state file and the fetched kubeconfig were deleted.
