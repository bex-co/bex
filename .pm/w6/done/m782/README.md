# w6 · m782 — A deploy with no build command logs Render's `==> Empty build command; skipping build`, and a native service may have one

**Worker:** worker6 **Goal:** a static site that publishes its files as they are, and a native service or static site whose build command is empty, log `==> Empty build command; skipping build` where Render's log has it. bex accepts an empty build command on a native service, as Render does, instead of refusing it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Narration: a direct-published static site logs the line after its clone lines — **DONE** | 35m | — |
| [t002](done/t002.md) | Operator: a native build with an empty build command runs none and logs the line in its place — **DONE** | 1h | — |
| [t003](done/t003.md) | bex-api: a native service may have an empty build command (reverse w32/052's build-command half) — **DONE** | 1h15m | t002 |
| [t004](done/t004.md) | Dashboard: create and the source card accept an empty build command for a native service — **DONE** | 40m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t001, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005, t006 |
| [t008](done/t008.md) | Production walk: a native service and a static site with no build command in `bex-canary` — **DONE** | 40m | t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 5h35m**.

## Definition of done

1. A direct-published static site (no build command, no runtime) logs `==> Empty build command; skipping build` right after `==> Checking out commit … in branch …` once its clone has checked out. It comes before `==> Publish directory <dir> does not exist!` on a failure and before `==> Your site is live 🎉` on success. A clone still running, a fetch failure and a cancel do not log it, and neither does a site built with a build command (backend tests in `lego/backend/internal/logs/`).
2. A native build whose build command is empty runs no command, logs the line after the runtime's version and docs lines and any `==> Installing dependencies with …` output, and goes on to `==> Uploading build...`. A native build with a command still logs `Running build command '…'...` and never the empty line (build tests in `lego/operator/internal/build/`).
3. REST create and `PATCH`, GraphQL, MCP, a Blueprint and the dashboard accept a native web service, private service, worker or static site with an empty build command where Render does. A start command (a cron's command) stays required. A service saved that way deploys instead of failing at dispatch.
4. On production, a disposable native web service and a disposable static site with no build command in `bex-canary` show the line in place on REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs`, and both are deleted.
5. `docs/ADR018/logs.md` (Build logs row) records the line with its 2026 evidence instead of "is not written". `docs/ADR018/services-lifecycle.md` no longer says bex refuses a cleared native build command. `docs/ADR018/` says which form the line is written in and why.

## Source + Goal linkage

- **Source:** inbox note [w6/218](../../done/218.md), filed by `/pmx` from `/pm-brainstorm one aspect of render parity for w6` 2026-12-04, item 3. Promoted by `/loopx w6` the same day.
- **Triage evidence (2026-12-04, `24f5e8e33f`):**
  - **Render writes the line on every deploy with an empty build command.**
    - nickmora38-blip/My-CRM#24 (2026-04-12) is a native Node web service. Its log reads `Downloading cache...`, `Cloning from`, `Checking out commit`, `Downloaded …`, `Using Node.js version 22.22.0 (default)`, the docs line, `==> Empty build command; skipping build`, `Uploading build...`, `Uploaded in …`, `Build successful 🎉`, `Deploying...`, `Running 'npm start'`.
    - kimpoy813/extensiondata#1 (2026-10-26) is a static site with no `package.json`: `==> Empty build command; skipping build`, `==> Publish directory build does not exist!`, `==> Build failed 😞`.
    - Anaxagorius/S.I.R.E.#24 is a static site with a `package.json`: `Cloning from`, `Checking out commit`, `==> Installing dependencies with npm...` and npm's output, then the line, then the publish-directory failure.
    - The Render community thread "Empty Build - The site is not actually building" (community.render.com/t/5065, 2022) shows the line on a web service, followed by the image step. A public README says the line appears when the Build Command field under Settings is left empty or cleared.
  - **Render keeps a native service with an empty build command; bex refuses it.**
    - Render's API schema requires the `buildCommand` key on a native create (`nativeEnvironmentDetailsPOST.required: [buildCommand, startCommand]` in `lego/backend/internal/api/openapi/render-public-api-1.json`) with no `minLength`. `nativeEnvironmentDetailsPATCH` requires nothing.
    - bex refuses the state on create (`resolveBuildStrategy`, `lego/backend/internal/apps/service.go:4246`) and on every update that clears the command (`checkNativeCommandsKept`, `build_strategy.go:116`, from `settings.go:732` and `service.go:5605`, `:5663`). w32/052 added the update refusal on 2026-11-20, because the operator failed every such deploy at dispatch. Its note records Render's own answer to an empty `PATCH` as unobserved.
    - The operator refuses the build: `validateNativeOptions` (`lego/operator/internal/build/native.go:363`). The dashboard blocks create (`nativeCommandsMissing`, `dashboard/src/features/services/lib/create-service-input.ts:376`) and the source card's switch back (`service-source-card.tsx:419`).
    - So the native half of the note cannot be shown on production until bex accepts the state. That is t002–t004.
  - **The static half goes in the deploy log's narration, not the publish Job.** w6/m771 (`b00f1134d4`) found that the log shipper keeps only build and pre-deploy pods, so nothing a direct publish's Job prints (`lego/operator/internal/publish/publish.go`, `cloneContainer`) reaches the build log. m771 writes Render's clone lines for it from the deploy row instead (`sourceLines` → `narratedCloneLines` and `cloneCheckedOut`, `lego/backend/internal/logs/progress.go:559-595`, stamped `status.cloneLines: narration` by `app_controller.go:5406`). t001 adds the line there.
  - **The build plane prints nothing for an empty command** (`lego/operator/internal/build/build.go:280-281`, `if (ENVIRON["BEX_BUILD_COMMAND"] != "")`). It never sees one today, because validation refuses it first.
  - **Order.** Render puts the line after the dependency install. bex's awk filter prints `Running build command` when the RUN step starts (`build.go:279-283`), before the static install script's `==> Installing dependencies with …` (`nativestaticdeps.go:68`) that runs inside the same step. So the empty line has to come from inside the step, after `installStep` (`native.go:529`), not from the filter's step-start branch.
  - **Form.** No capture of Render's log API shows this line's codes. Render's build shell writes it where it would write `Running build command '…'...`, which tretta's capture shows in `renderlog.BuildShell`, and the note asks for that form. `lego/types/renderlog/renderlog.go`'s package comment says a line no capture shows stays `Plain`, so the worker who writes it either amends that rule for a line written in place of a captured one or keeps `Plain`, and records the choice in ADR018 and in the result's `decisions:`.
  - **Sizing:** the narration line, the operator's empty build, reversing a shipped refusal across REST, GraphQL, MCP, Blueprint and the dashboard, ADR018 in two files, the closing tasks and a production walk after a pin move. About 5h35m across 9 tasks, more than one sitting.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The line is tenant-facing log text on every log surface, and the refusal is a configuration Render keeps that bex will not save.
- **Expected outcome:** a tenant who leaves the build command empty sees Render's line where Render prints it, on every surface. A native service imported from Render with an empty build command saves and deploys instead of answering 400.
- **Why now:** m771 and m772 put the clone and exit lines in place this week, and this is the next missing line in the same log. A native service with an empty build command cannot be created on bex at all, so no tenant has seen the line there yet.
- **Render parity task included:** the line reaches REST, GraphQL, MCP, the dashboard and the CLI, and t003–t004 change what create and update accept on REST, GraphQL, MCP, Blueprint and the dashboard.
- **Out of scope, file as their own items if t005 confirms them:**
  - Render installs a static site's dependencies even with no build command (S.I.R.E.#24). A direct publish installs nothing.
  - Render's live no-build site writes `==> Uploading build...` before `==> Your site is live 🎉` (YodelingCowboys/First-Yak-Project#1, 2021). A direct publish does not, and ADR018 records the gap.

## Implementation record (2026-12-04)

- **t001** — `sourceLines` (`lego/backend/internal/logs/progress.go`) writes `==> Empty build command; skipping build` after a direct publish's clone lines once `cloneCheckedOut` holds, at the deploy's start. Guards: `TestProgressLinesFollowHowTheReleaseWasCloned` (live, deactivated, a missing publish directory and an unresolved tip read it; still cloning, a fetch failure, a cancel, a build and an older row do not), `TestDeployProgressReadsEachDeploysCloneRecord`.
- **t002** — `validateNativeOptions` takes an empty build command. Deviation from the task's step 2: the log filter (`nativeLogDisplay`) prints the line, not the RUN, because a step BuildKit serves from its cache replays no output and would have lost it. The filter prints it as the build step ends (done or cached) or ahead of the publish check's line, so it still follows the install's output. With no command, a failure of the step reads `==> Preparing the build failed: …` and its reason `the build step exited with code N` under the build environment step. A blank command reads as an empty one (`BEX_BUILD_COMMAND`). Guards: `nativeemptybuild_test.go`, `TestNativeBuildLogSaysUploadingOnceTheCommandsStepEnds`, `TestNativePublishCheckRunsAfterTheCommand`, `TestBuildOnlyNativeBuildNeedsNoStartCommand`.
- **t003** — the build-command half of the native rule is gone (`nativeStartMissing`, `errNativeStart`, `checkNativeCommandsKept` in `build_strategy.go`); the refusal now reads `native runtime <rt> requires startCommand`. Render's Blueprint schema requires no `buildCommand` and its API schema requires the key with no `minLength`; its answer to an omitted key was not observed, and bex reads an omitted key and `""` alike. A native build source may have none too. Guards: `TestNativeCreateTakesAnEmptyBuildCommand` (REST with `""`, REST with the key omitted, MCP, Blueprint; no start command still 400), `TestClearingANativeStartCommandIsRefused` (REST, GraphQL and MCP clears of the build command save on web, private, worker and cron), `TestKeptCommandsFollowTheImageService`, `TestNativeBuildSourceMayHaveNoBuildCommand`. ADR004 and ADR018 `services-lifecycle.md` amended.
- **t004** — Render's dashboard bundle (`dashboard.render.com` `assets/index-N7T1WV1W.js`, read 2026-12-04) requires a native Build Command on its create form (`Required`), in Settings on every type but a static site (`Cannot be blank`) and in Update Source for a native Git source (`Required`; optional for a static site). So bex's create page and source card keep their checks, and the Settings field, which the server no longer stops, says `Cannot be blank` itself for a non-static service (`build-deploy-section.tsx`, `services.buildCommandBlank` in eight locales, the skeleton's badge to match).
- **t005 Render parity** — log surfaces: the operator's line reaches Loki and the narration's comes from `QueryLogs`, which REST `/v1/logs`, the subscribe stream, GraphQL `logs`, MCP `list_logs` and `bex logs` all read, in `renderlog.BuildShell` (ADR018 `logs.md` records the form choice). Config surfaces: REST create and `PATCH`, GraphQL `setBuildCommand` and `setRepo`, MCP `create_*` and `update_service` and a Blueprint take an empty native build command and refuse a missing start command; the dashboard keeps Render's dashboard's checks. Re-search (2026-12-04): no 2026 log of a live no-build static site shows `==> Uploading build...` before `==> Your site is live 🎉` (only 2021: YodelingCowboys/First-Yak-Project#1 and caian.org's 2021-11-25 post), so nothing filed for it. Filed [w6/221](../../221.md): a static site with no build command installs its dependencies first, as Anaxagorius/S.I.R.E.#24 shows.
- **t006 Simplify** — reviewed the diff; nothing to change.
- **t007 Test coverage** — each fix's tests fail with it reverted (progress narration, operator validation and filter, bex-api rule, dashboard Settings); `TestProgressFollowerEmitsTheEmptyBuildLineOnceTheCloneCheckedOut` covers a live tail. No new test reads a file outside its tree.

## Parked 2026-12-04

t001–t007 shipped in `e1cd0f7e2f`. t008's production walk needs production to run it: the gate is ``pin must carry `e1cd0f7e2f` ``. Next: confirm the pin's `deploy.yml` run deployed, run t008 as written (a disposable native Node web service with an empty build command and a disposable static site with no build command in `bex-canary`, the line read in place on REST, GraphQL, MCP, the dashboard's deploy log and `bex logs`, both deleted and 404 confirmed), record the walk here, then t009.

## Unblocked 2026-12-05

- **Finding (verified evidence):** production pin `34931b9411e2` (`d5946b6034`) carries `e1cd0f7e2f` (`git merge-base --is-ancestor e1cd0f7e2f 34931b9411e2` succeeds). Its `deploy.yml` run 47475877868 succeeded, and the app cluster's `bex-api`, controller and activator run `bex-operator@sha256:3e23c632f84b…`, the dashboard `bex-dashboard@sha256:fb25de853354…`, the pin's digests. No gate remains.
- **Next:** t008's production walk as written, then t009.

## Production check (2026-12-05, t008, pin `34931b9411e2`)

Pin `34931b9411e2` (`d5946b6034`, carries `e1cd0f7e2f`; its `deploy.yml` run 47475877868 succeeded): `bex-api`, the controller and the activator ran `bex-operator@sha256:3e23c632f84b…` and the dashboard `bex-dashboard@sha256:fb25de853354…`. Walked 06:17–06:24 UTC as the QA user (`scripts/qa-login.sh`) with a run-minted key (`scripts/qa-mcp.py`) in `bex-canary`, on two Free services created for it over REST from `bex-co/bex` `main` with `autoDeploy: no` (both disposable):

- `qa-20261205-m782-native` (`srv-dc9qp208a4ks738emha0`, Node, root `examples/hello-node`, `"buildCommand": ""`, start `node main.js`): create answered 201 with `buildCommand: ""`; first deploy `dep-dc9qp208a4ks738emhag` live 06:20:17, the URL answered `hello from bex`.
- `qa-20261205-m782-static` (`srv-dc9qp3g8a4ks738emhd0`, static site, root `examples/static-site`, publish `.`, no build command: the direct publish); first deploy `dep-dc9qp3g8a4ks738emhdg` live 06:18:19, the URL answered the example's page.

| Service | Build log around the line (REST `GET /v1/logs?type=build`, forward) | Verdict |
| --- | --- | --- |
| Native | `Cloning from https://github.com/bex-co/bex` 06:17:47.49, `Checking out commit 7445ff53… in branch main` 06:18:05.41, `Requesting Node.js version >=20`, `Using Node.js version 26.13.1 via …/examples/hello-node/package.json` and the docs line 06:18:11.88, `Empty build command; skipping build` 06:18:54.333, `Uploading build...` 06:18:54.334, `Uploaded in 39.7s…`, `Build successful 🎉` 06:19:49.50, then `Deploying...` and `Your service is live 🎉`; no `Running build command` line | holds |
| Static | `Build queued` 06:17:50.89, then `Cloning from https://github.com/bex-co/bex`, `Checking out commit 7445ff53… in branch main` and `Empty build command; skipping build`, all three at the row's start 06:17:53.582849 (w6/225's shared instant), then `Your site is live 🎉` 06:18:19.61 | holds |

The line carried `renderlog.BuildShell`'s bytes (`\x1b[34m\x1b[1m==>\x1b(B\x1b[m \x1b[1mEmpty build command; skipping build\x1b(B\x1b[m`) on both services.

- **Surfaces:** the same lines, order and bytes on REST `GET /v1/logs` (forward), GraphQL `logs` (`type: "build"`, forward), MCP `list_logs` (`type: ["build"]`, forward), `bex` v0.9.0 (the signed release, checksum and sigstore bundle verified; `logs -r <id> --type build --direction forward -o text`, raw bytes to a file) and the dashboard's deploy page at 1440 px (headless Chrome: the native log's row between the docs line and `Uploading build...`, the static log's between `Checking out commit` and `Your site is live 🎉`, its `==>` blue `oklch(0.488 0.243 264.376)` and the text weight 600, as the other build shell lines).
- **Config (DoD 3):** on the native service a REST `PATCH` to `"buildCommand": "echo m782"` and back to `""` answered 200 and read `""`, and a `PATCH` clearing `startCommand` answered `400 bad request: native runtime node requires startCommand`.

**Cleanup:** both services were deleted by id (`DELETE` 204 at 06:22:39–40, by-id `GET` 404), and by 06:23:58 the cluster held no App, Deployment or Pod of them. The run's key was revoked, both QA sessions were logged out, and their jars, the storage state, the CLI's temporary config and the kubeconfig were deleted.

## Closeout (2026-12-05, t009)

DoD 1–2: t001 and t002's guards pass at `e1cd0f7e2f`, and production shows both orders above. DoD 3: t003–t004's guards, plus production's 201 create with `""`, its live deploy, the 200 clear and the 400 start-command refusal. DoD 4: the production check above. DoD 5: `docs/ADR018/logs.md` (Build logs) records the line, its 2026 evidence, its `BuildShell` form and why, and now the production check; `docs/ADR018/services-lifecycle.md` records that a native service may have an empty build command. Follow-up filed by t005: [w6/221](../../221.md).
