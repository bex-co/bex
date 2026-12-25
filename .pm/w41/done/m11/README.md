# w41 · m11 — A build command can use git: native and static builds run in a depth-1 checkout, as on Render

**Worker:** worker41 **Goal:** a repository whose build reads its commit from git builds on bex as it does on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record what `.git` a Render build sees, and choose how bex supplies it — **DONE** | 45m | — |
| [t002](done/t002.md) | A native build command runs in a clean depth-1 `.git` — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A static site's build can use git, and no `.git` is ever published — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Submodules and root directories work with `.git` present — **DONE** | 45m | t002 |
| [t005](done/t005.md) | ADR060, ADR029 and ADR018 say what a build's checkout holds — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Production walk in `bex-canary` — **DONE** | 45m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t009 |

Total: **10 tasks, about 6h40m**.

## Definition of done

- **Git works.** In a Node, Python and Go service and a static site, `git rev-parse HEAD` in the build command equals `RENDER_GIT_COMMIT`, and `git rev-parse --is-shallow-repository` prints `true`.
- **Nothing private.** No file under that `.git` holds a credential, a workspace id or a pod name.
- **Nothing published.** No `.git` object is uploaded for any static site, and `/.git/HEAD` answers 404.
- **Nothing breaks.** Go builds pass, including with secret files and submodules, and a source-only rebuild reuses the dependency layers it does today.
- **Records.** ADR060, ADR029 and ADR018 say what the checkout holds and which Render behavior is unmeasured.
- **Live.** The production walk (t009) passes in `bex-canary`.
- **Suites.** `make lint` and `make test` pass from `lego/operator/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-24, item 1), then checked by an independent agent the same day at `37ea2a58c5`, which changed the scope as noted here.
- **Render:** [a user's build log](https://feedback.render.com/features/p/build-with-full-git-history-unshallow-clone) (2022-10-31, a static-site build) prints `true` for `git rev-parse --is-shallow-repository`, and `git fetch --unshallow` changes nothing. [A community reply](https://community.render.com/t/disable-shallow-clone/25973) (2024-10-14, read as an archived copy) says it is "not possible to disable shallow clone". The evidence is good for static sites, indirect for native services and absent for Docker builds.
- **bex:** the clone step removes `.git` (`lego/operator/internal/build/build.go`:2688) and native builds ignore it (`native.go:892`). It arrived with `147b3a09ea` without a stated reason, and it is not a signed divergence. In the pinned clone image, `git rev-parse HEAD` exits 128 after the removal.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a build that stamps its commit works unchanged after a move from Render. A tool that derives a version from tags gets what a depth-1 clone gives, not the real version.
- **Why now:** the failure comes from the tenant's own command, so nothing tells them the platform removed `.git`. Of the checkout gaps this reaches the most repositories.
- **Render parity:** included. Build behavior and the build log are customer-facing.

## Unblock 2026-12-25: production's pin carries `1b19df6d9b`

- **Affects:** [t009](done/t009.md), then [t010](done/t010.md).
- **Source:** verified finding, no user decision. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` is `53562fa34a`, pinning `bcce2314e232`, and `git merge-base --is-ancestor 1b19df6d9b bcce2314e232` exits 0. `bex-api` and `bex-controller-manager` ran that pin's `ghcr.io/bex-co/bex-operator@sha256:c52a65dd769e…`. The pin also carries the two later fixes to the clone step's timer, `2a46c2c4c4` and `b2212b37c1` (`git merge-base --is-ancestor` exits 0 for each).
- **Chosen behavior:** none changes. The gate cleared by itself, so the milestone leaves `blocked/` with nothing else open.
- **Next:** t009 walks a Node, a Python and a Go service and a static site in `bex-canary` and deletes every fixture. t010 closes the milestone once its definition of done holds.
