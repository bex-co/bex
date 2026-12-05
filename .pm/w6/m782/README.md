# w6 · m782 — A deploy with no build command logs Render's `==> Empty build command; skipping build`, and a native service may have one

**Worker:** worker6 **Goal:** a static site that publishes its files as they are, and a native service or static site whose build command is empty, log `==> Empty build command; skipping build` where Render's log has it. bex accepts an empty build command on a native service, as Render does, instead of refusing it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Narration: a direct-published static site logs the line after its clone lines | 35m | — |
| [t002](t002.md) | Operator: a native build with an empty build command runs none and logs the line in its place | 1h | — |
| [t003](t003.md) | bex-api: a native service may have an empty build command (reverse w32/052's build-command half) | 1h15m | t002 |
| [t004](t004.md) | Dashboard: create and the source card accept an empty build command for a native service | 40m | t003 |
| [t005](t005.md) | Render parity | 20m | t001, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 40m | t005, t006 |
| [t008](t008.md) | Production walk: a native service and a static site with no build command in `bex-canary` | 40m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h35m**.

## Definition of done

1. A direct-published static site (no build command, no runtime) logs `==> Empty build command; skipping build` right after `==> Checking out commit … in branch …` once its clone has checked out. It comes before `==> Publish directory <dir> does not exist!` on a failure and before `==> Your site is live 🎉` on success. A clone still running, a fetch failure and a cancel do not log it, and neither does a site built with a build command (backend tests in `lego/backend/internal/logs/`).
2. A native build whose build command is empty runs no command, logs the line after the runtime's version and docs lines and any `==> Installing dependencies with …` output, and goes on to `==> Uploading build...`. A native build with a command still logs `Running build command '…'...` and never the empty line (build tests in `lego/operator/internal/build/`).
3. REST create and `PATCH`, GraphQL, MCP, a Blueprint and the dashboard accept a native web service, private service, worker or static site with an empty build command where Render does. A start command (a cron's command) stays required. A service saved that way deploys instead of failing at dispatch.
4. On production, a disposable native web service and a disposable static site with no build command in `bex-canary` show the line in place on REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs`, and both are deleted.
5. `docs/ADR018/logs.md` (Build logs row) records the line with its 2026 evidence instead of "is not written". `docs/ADR018/services-lifecycle.md` no longer says bex refuses a cleared native build command. `docs/ADR018/` says which form the line is written in and why.

## Source + Goal linkage

- **Source:** inbox note [w6/218](../done/218.md), filed by `/pmx` from `/pm-brainstorm one aspect of render parity for w6` 2026-12-04, item 3. Promoted by `/loopx w6` the same day.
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
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). The line is tenant-facing log text on every log surface, and the refusal is a configuration Render keeps that bex will not save.
- **Expected outcome:** a tenant who leaves the build command empty sees Render's line where Render prints it, on every surface. A native service imported from Render with an empty build command saves and deploys instead of answering 400.
- **Why now:** m771 and m772 put the clone and exit lines in place this week, and this is the next missing line in the same log. A native service with an empty build command cannot be created on bex at all, so no tenant has seen the line there yet.
- **Render parity task included:** the line reaches REST, GraphQL, MCP, the dashboard and the CLI, and t003–t004 change what create and update accept on REST, GraphQL, MCP, Blueprint and the dashboard.
- **Out of scope, file as their own items if t005 confirms them:**
  - Render installs a static site's dependencies even with no build command (S.I.R.E.#24). A direct publish installs nothing.
  - Render's live no-build site writes `==> Uploading build...` before `==> Your site is live 🎉` (YodelingCowboys/First-Yak-Project#1, 2021). A direct publish does not, and ADR018 records the gap.
