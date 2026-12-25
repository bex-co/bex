# w41 · m12 — A private repository's Git LFS files reach its build, as on Render

**Worker:** worker41 **Goal:** a private repository with Git LFS files deploys on bex, and a failed LFS download says why. **Status:** blocked (t001 to t007 done in `2c47d11721`; t008 waits for production to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Check that a GitHub App token can download a private repository's LFS files — **DONE** | 30m | — |
| [t002](done/t002.md) | Checkout carries the clone's credential and transport rules, over HTTPS only and within a time limit — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A failed LFS download says why, and only a network fault is retried — **DONE** | 1h | t002 |
| [t004](done/t004.md) | ADR026 and ADR018 say how LFS files reach a build — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](t008.md) | Production walk in `bex-canary` | 45m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h25m**.

## Definition of done

- **Files.** A private LFS repository deploys with its real files as a native service, a Dockerfile service and a direct static site. So does a public one with an SSH URL.
- **Credential.** The helper answers only for HTTPS and `github.com`.
- **Time.** A refused credential or a stalled download ends the clone within its limit.
- **Reasons.** Quota, missing object and refused access each name their cause and are not retried. A network fault is.
- **Records.** ADR026 and ADR018 describe it.
- **Live.** The production walk (t008) passes with a real App token.
- **Suites.** `make lint` and `make test` pass from `lego/operator/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w41` (2026-12-24, item 2), then checked by an independent agent the same day at `37ea2a58c5`, which changed the scope as noted here. The check dropped LFS inside submodules, which already works, and added the SSH URLs, the HTTPS-only helper and the time limit.
- **Render:** it downloads LFS files while cloning. [A community reply](https://community.render.com/t/what-does-this-mean/794) (2021-02, archived copy) says "Filtering content" is printed "during the clone process due to your service's use of git LFS". [Users ask for a way to skip it](https://feedback.render.com/features/p/ignore-lfs-during-git-clone-step) (2022 to 2025). Nothing found speaks of private repositories, so that part is inferred.
- **bex:** the clone image runs git-lfs 3.7.0 with its filters required, and a public repository works. For a private one, checkout has no credential and exits 128. Both real clone scripts reproduce it.
- **Goal linkage:** Render parity first and reliable hosting ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** private repositories that keep models, images or data in LFS deploy without change.
- **Why now:** every such repository fails today, and the failure is retried and not explained.
- **Render parity:** included. The build log and the failure reason are customer-facing.
