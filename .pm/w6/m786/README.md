# w6 · m786 — A static site with no build command installs its dependencies before publishing, as Render's does

**Worker:** worker6 **Goal:** a static site with no build command whose root directory holds a `package.json` installs its dependencies and logs `==> Installing dependencies with npm...` and the install's output before `==> Empty build command; skipping build`, on every log surface, as Render's does. A site with no dependency manifest keeps today's direct publish and its lines. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Operator: a direct publish whose root directory has a dependency manifest hands the release to the native static build | 1h30m | — |
| [t002](t002.md) | Deploy log and row: a handed-over release reads the build's own lines once, and its build window starts at the first clone | 45m | t001 |
| [t003](t003.md) | The install line reads Render's `==> Installing dependencies with npm...` | 40m | — |
| [t004](t004.md) | ADR029 and ADR018 record the install for a site with no build command | 25m | t001, t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 40m | t005, t006 |
| [t008](t008.md) | Production walk: two static sites with no build command in `bex-canary`, with and without a `package.json` | 40m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h25m**.

## Definition of done

1. A repo-backed static site with no build command, no runtime and a publish directory that is not its root directory, whose root directory holds a `package.json` (or a `Gemfile`, which the native static install also handles), builds through the native static build with an empty command. Its build log reads `==> Cloning from`, `==> Checking out commit … in branch …`, `==> Installing dependencies with npm...` and the install's output, `==> Empty build command; skipping build`, then `==> Publish directory <dir> does not exist!` and `==> Build failed 😞` when the directory is missing, or the upload and `==> Your site is live 🎉` when it is there. No clone line appears twice. Operator tests in `lego/operator/internal/publish/` and `lego/operator/internal/controller/` and log tests in `lego/backend/internal/logs/` cover it.
2. A static site with no manifest, and a site that publishes its root directory, keep the direct publish: the narrated clone lines and the empty-command line alone, as m782 left them (tests).
3. The npm install line reads `==> Installing dependencies with npm...`, in the form ADR018 records for it. The Yarn and Bundler lines follow whatever public Render logs show for them, or stay as they are with the gap recorded.
4. On production, a disposable static site with a `package.json` and one without, both with no build command, in `bex-canary`, show those orders on REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs`, and both are deleted.
5. `docs/ADR029-static-sites.md` no longer says buildless raw publication is unchanged by the automatic install. `docs/ADR018/` records the behavior and the install line's wording with the S.I.R.E.#24 evidence.

## Source + Goal linkage

- **Source:** inbox note [w6/221](../done/221.md), filed by w6/m782 t005 2026-12-04, promoted by `/loopx w6` 2026-12-05 at `59eeabba62`.
- **Triage evidence (2026-12-05, `59eeabba62`):**
  - **Render installs with no build command.** [Anaxagorius/S.I.R.E.#24](https://github.com/Anaxagorius/S.I.R.E./issues/24) (a Render static site, publish directory `build`, a Vite `package.json`) logs `==> Cloning from`, `==> Checking out commit … in branch main`, `==> Installing dependencies with npm...`, npm's output (`added 168 packages…`, then a second run's `up to date, audited 169 packages`), `==> Empty build command; skipping build`, `==> Publish directory build does not exist!`, `==> Build failed 😞`. It shows no Node version line. [kimpoy813/extensiondata#1](https://github.com/kimpoy813/extensiondata/issues/1) (no `package.json`) logs only the empty-command line before the publish failure. [Render's static-site docs](https://render.com/docs/static-sites#dependency-installation): "By default, Render automatically attempts to detect and install your static site's dependencies", unless `SKIP_INSTALL_DEPS=true`.
  - **bex's direct publish cannot install.** `directStaticPublish` (`lego/operator/internal/controller/app_controller.go:1949`) sends every no-command, no-runtime static site to the publish Job (dispatch at `:1208`). Its `clone` step (`lego/operator/internal/publish/publish.go:835`, `alpine/git`) clones, enters the root and publish directories (`cloneDirectoryChecks`, `:817`) and copies. It has no Node, no tenant environment (so no `SKIP_INSTALL_DEPS`, no `.npmrc` secret files), and the log shipper does not ship its output (w6/m771). The deploy log narrates its clone lines and the empty-command line instead (`sourceLines`, `lego/backend/internal/logs/progress.go:562`, stamped `CloneLinesNarration` at `app_controller.go:5413`).
  - **The native static build already does what Render does.** With `Runtime: node` and an empty command it runs the install step (`nativeStaticInstalls`, `lego/operator/internal/build/nativestaticdeps.go:142`), prints the empty-command line after the install's output, then the publish-directory check (`TestNativeStaticSiteWithAnEmptyCommandSaysSoAfterItsInstall`, `nativeemptybuild_test.go`). It skips the install for a site that publishes its root directory, because the installed modules would be published (ADR029 § Automatic dependency installation). No public Render log shows whether Render publishes a root directory's `node_modules`, so this milestone keeps that rule.
  - **Neither the operator nor bex-api can see the manifest before the clone.** The operator does not read repository contents, and repositories need not be on GitHub. Teaching the publish Job to install would run tenant code (npm lifecycle scripts) with the tenant's env and secret files on the publish plane and ship its output. That needs its own security review. So **the chosen design is a hand-over**: the direct publish's clone step, after the root-directory check and before the publish-directory check (Render installs before it reports the publish directory), exits with a dedicated code when the root directory holds a manifest and the publish path is not the root. It uploads nothing. The operator then builds that release natively with an empty command, as a static site pinned to Node builds today. A site with no manifest pays nothing new. A manifest site pays one extra shallow clone.
  - **The install line's wording differs.** bex prints `==> Installing dependencies with npm (package-lock.json)` (`nativestaticdeps.go:68`, the signals in parentheses), and Render prints `==> Installing dependencies with npm...`. No ADR018 row records the difference.
  - **Sizing:** the operator hand-over, the deploy log and row across two writers, the install line, two ADRs, the closing tasks and a production walk behind a pin gate come to about 5h25m across 9 tasks. That is more than one sitting.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Tenants see the install in their build log, and npm lifecycle scripts (`postinstall`, `prepare`) can change what a no-build site publishes.
- **Expected outcome:** a static site imported from Render with no build command and a `package.json` builds and logs the way it did on Render, on every log surface.
- **Why now:** m771 and m782 put the clone lines and the empty-command line in place this week. This is the next gap in the same log, found by m782's parity task.
- **Render parity task included:** the change reaches every log surface (REST, GraphQL, MCP, the dashboard, `bex logs`) and changes how a tenant's static site builds.
- **Out of scope:** an automatic install for pnpm, Bun or Yarn 2+ projects (ADR029 records those as follow-up work). Render's `==> Uploading build...` before `==> Your site is live 🎉` on a direct publish (ADR018 records that gap, and m782 t005 found no 2026 log for it). The double npm run S.I.R.E.#24 shows: record it in t004 only if a second log confirms it.
