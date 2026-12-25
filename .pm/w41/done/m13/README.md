# w41 · m13 — A pnpm static site gets its dependencies installed before its build command, as on Render

**Worker:** worker41 **Goal:** a pnpm static site whose build command is only `pnpm build` deploys on bex as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A pnpm static site installs its dependencies before the build command — **DONE** | 45m | — |
| [t002](done/t002.md) | The install runs the pnpm version the repository names — **DONE** | 45m | t001 |
| [t003](done/t003.md) | A failed automatic install ends the build, if Render's does — **DONE** | 45m | t001 |
| [t004](done/t004.md) | ADR029 and ADR018 describe pnpm, and say where Bun and Yarn 2+ stand — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Production walk in `bex-canary` — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 4h55m**.

## Definition of done

- **Install.** A static site with `pnpm-lock.yaml` and the build command `pnpm build` goes live on bex's default pnpm, with `==> Installing dependencies with pnpm...` in its log.
- **Rules.** A stale lockfile is refused, devDependencies are installed under `NODE_ENV=production`, and the repository's `packageManager` version runs.
- **Unchanged.** `SKIP_INSTALL_DEPS=true` skips the install, and npm, Yarn Classic and Bundler install as before.
- **Failure.** A failed install does what Render's does, or the difference is on the ADR018 row waiting for sign-off.
- **Records.** ADR029 and ADR018 describe pnpm and say where Bun and Yarn 2+ stand.
- **Live.** The production walk (t008) passes in `bex-canary`.
- **Suites.** `make lint` and `make test` pass from `lego/operator/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-24, item 3), then checked by an independent agent the same day at `37ea2a58c5`, which changed the scope as noted here. The check limited the failure to pnpm 10 and older, added the frozen lockfile and dropped a workaround for pnpm 12, which pnpm has fixed.
- **Render:** [its docs](https://render.com/docs/static-sites#dependency-installation) say a static site's dependencies are detected and installed unless `SKIP_INSTALL_DEPS` is `true`. [A build log](https://github.com/pnpm/pnpm/issues/14553) (2026-09-04) shows the pnpm line and the flag. The linked repository's `render.yaml` has `type: static` and `buildCommand: pnpm run build`.
- **bex:** the step skips pnpm (`lego/operator/internal/build/nativestaticdeps.go`), so on bex's default pnpm the build fails with `command not found`. pnpm 11 and 12 install by themselves, so there the gap is a command that does not go through pnpm, and the log line.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a pnpm static site moves from Render without a changed build command.
- **Why now:** ADR029 left this open for want of evidence, and the evidence now exists.
- **Render parity:** included. The build log and the build result are customer-facing.

## Unblock 2026-12-25: production's pin carries `6acecea8ec`

- **Affects:** [t008](done/t008.md), then [t009](done/t009.md).
- **Source:** verified finding, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `53562fa34a`, pinning `bcce2314e232`, and `git merge-base --is-ancestor 6acecea8ec bcce2314e232` exits 0. `bex-api` and `bex-controller-manager` ran that pin's `ghcr.io/bex-co/bex-operator@sha256:c52a65dd769e…`.
- **Chosen behavior:** none changes. The gate cleared by itself, so the milestone leaves `blocked/` with nothing else open.
- **Next:** t008 walks a pnpm static site, its `SKIP_INSTALL_DEPS=true` redeploy and a stale-lockfile site in `bex-canary`, from a public disposable repository, since `bex-canary` has no GitHub connection. t009 closes the milestone once its definition of done holds.
