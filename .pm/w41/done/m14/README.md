# w41 · m14 — A buildpack service's Git LFS files and submodules reach its build, as a native build's do

**Worker:** worker41 **Goal:** a `builder: buildpack` service builds from the same checkout as a native, static or Dockerfile build: its Git LFS files and submodules arrive, and a failed LFS download says why. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prove the gap and the mechanism on kind — **DONE** | 45m | — |
| [t002](done/t002.md) | A buildpack build's source comes from the build clone — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | kpack builds the source image, and a clone failure is the build's — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The source image takes no rollback target's place and is metered once — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Kind matrix — **DONE** | 45m | t004 |
| [t006](done/t006.md) | ADR026 and ADR018 say a buildpack build fetches through the build clone — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](done/t010.md) | Production walk — **DONE** | 45m | t008, t009 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

Total: **11 tasks, about 7h55m**.

## Definition of done

- **Files.** A `builder: buildpack` service from a private repository deploys with its LFS file byte for byte and its submodule's files. So does one from a public repository written `git@github.com:…`.
- **Reasons.** A commit whose LFS object GitHub does not hold, a repository over its LFS quota, refused access and an unreadable submodule fail the build once, in the words a native build uses (ADR026 §6). A network fault is retried.
- **Credential.** kpack's service account no longer holds the clone token. The token stays in the build clone's container.
- **Retention.** A buildpack build's source image never takes a rollback target's place in the registry, and an App's builds are metered once.
- **Records.** ADR026 §6 and the ADR018 Git connections row no longer list the buildpack path as not covered.
- **Live.** The production walk (t010) passes.
- **Suites.** `make lint` and `make test` pass from `lego/operator/`.

## Source + Goal linkage

- **Source:** [w41/024](../../done/024.md), found by [w41/m12](../../done/m12/README.md) (2026-12-25). It was promoted 2026-12-25 by `/loopx w41` at `47a42eaa90`, after the gap was confirmed in kpack's source at the pinned v0.18.0.
- **bex:** `KpackImage` (`lego/operator/internal/build/kpack.go`) hands kpack `source.git`. kpack's build-init fetches it with go-git v5.16.4 (`pkg/git/fetch.go`, called from `cmd/build-init/main.go`), which has no Git LFS support and runs no smudge filter, so an LFS file arrives as its pointer text. `KpackImage` sets no `initializeSubmodules` either, so a submodule's files never arrive (ADR026 §6, "Not covered" under Git submodules).
- **Render:** it has no buildpack builder. Its builds download LFS files while cloning and clone the submodules a root `.gitmodules` names ([ADR026 §6](../../../../docs/ADR026-github-integration.md#6-private-repo-clone--a-token-in-a-secret-the-operator-stays-github-free-w2m9)). A user who picks bex's buildpack extension expects the same checkout.
- **Mechanism:** kpack v0.18.0 also builds from a registry image (`source.registry`, `pkg/registry/fetch.go`), whose layers it extracts into the app directory. The build clone already gets the LFS files and submodules (`checkoutGit`, `execution.GitLFSCheckout`, `execution.GitSubmoduleUpdate`). Pushing that checkout as a one-layer image and handing kpack its digest gives the buildpack path the same source. t001 proves this on kind before anything else is built on it.
- **Goal linkage:** Render parity first and reliable hosting ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** a repository that keeps models, images or data in LFS, or code in submodules, builds on the buildpack builder without change, as it already does on the native and Dockerfile builders.
- **Why now:** w41/m12 closed the gap for every other builder the same day. The buildpack path is the last one that builds from LFS pointers and builds without submodules, and nothing fails to tell the user.
- **Render parity:** included. The build's failure reason and build log are customer-facing.
- **Re-plan after t001 (2026-12-25):** kpack's registry fetch keeps only a layer's directories and regular files, so a symbolic link would vanish from the build. t002's pack step makes each link a copy of what it points to in the repository and leaves out one that points outside it or nowhere, saying how many in the build log. t001 records the evidence; the rest of the plan stood.

## Unblock and close (2026-12-26)

- **Gate cleared, verified evidence.** Production's pin `86912a58e32f` (`50ad679e85`) carries `1eb2b130f0` (`git merge-base --is-ancestor 1eb2b130f0 86912a58e32f` succeeds), and `bex-api` and `bex-controller-manager` ran that pin's `bex-operator@sha256:241f9a951485…`. No decision was needed: the gate was the pin alone.
- **Next action taken.** t010 walked production the same day: a private repository with an LFS file and a private submodule, and the same repository public and written `git@github.com:…`, reached Free `builder: buildpack` services byte for byte, with every source Job in a user namespace; a missing LFS object failed once, naming the file, and REST, GraphQL, MCP and the dashboard read it as a native build's. Every fixture is gone. t011 closed the milestone.
