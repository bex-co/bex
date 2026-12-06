# w4 · m738 — During a native or static-site build, secret files are in the app's root directory, as Render's are

**Worker:** worker4 **Goal:** a build command finds each secret file in the service's root directory as well as at `/etc/secrets/<name>`, so a repository that builds on Render with a secret `.npmrc` or `.env` builds on bex unchanged. **Status:** done (t001–t004 and t006–t008 shipped in `c55ed85495`; t005's live check passed on production pin `40fa363c7696` in `bex-canary` on 2026-12-02)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's Secret Files card for each kind of service — **DONE** | 30m | — |
| [t002](done/t002.md) | A native build's command finds each secret file in the service root — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A static-site build does the same, and the published site never carries the files — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The Secret Files card says what Render's says for each kind of service — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Live: a secret `.npmrc` and a secret `.env` work at build time in `bex-canary`; amend ADR013 and ADR018 — **DONE** | 45m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 5h50m**.

## Definition of done

In `bex-canary`, on disposable fixtures: a native Node web service whose build command runs in the service root reads a secret file `.npmrc` there during `npm install` (`npm config get` answers the secret's setting), and a Vite static site inlines a `VITE_` value from a secret file `.env` at build time. The static site's published files contain neither secret file. A Docker build and an image service behave as before. The Secret Files card reads Render's text for each kind of service. ADR013 and ADR018 describe the result.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: environment variables, secret files and environment groups, as Render's docs and its dashboard bundle `index-cUtRrPdm.js` read on 2026-12-01 describe). Three parallel research agents compared each claim with the code; every quote, bundle snippet and `file:line` below was re-checked by hand at `origin/main` `79274c81dc` before filing, and the board (with `done/` and `blocked/`) was searched for an owner. Filed by `/pm` on the user's request.
- **Evidence (re-checked 2026-12-01):** Render's Secret Files card (`ih` in `index-cUtRrPdm.js`) has three kinds: the default, for native and repository-built services, "Access during builds and at runtime from your app's root, or from `/etc/secrets/<filename>`"; `build-time-only` for a static site ("during builds"); `run-time-only` for an image service ("at runtime"). Render staff say the same on community.render.com (`/t/898`, `/t/20531`). bex mounts each file only at `/etc/secrets/<name>` for the build command (`lego/operator/internal/build/native.go:129-150`); the service-root links are added after the build (`:542`, `nativeSecretFileLinks`), and a static site returns at `:537` before any link. w8-routine/m154 chose runtime-only root links from the docs page alone, with no sign-off in ADR018.
- **Goal linkage:** ADR008 Render parity first: a repository that builds on Render builds on bex.
- **Expected outcome:** builds that read `.npmrc`, `.env` or another secret file from the working directory stop failing on bex.
- **Why now:** the failure is silent (a failed install or an empty build-time variable), and Render's own dashboard text now contradicts w8-routine/m154's reading.
- **Render parity:** included (runtime behavior and dashboard copy change).

## Unblock record (2026-12-02, verified evidence)

- **Affected:** t005, t009.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to <sha>` on `origin/main` (`c8bba19706`) pins `40fa363c7696`, and `git merge-base --is-ancestor c55ed85495 40fa363c7696` exits 0, so production runs the change.
- **Remaining gates:** none.
- **Next:** t005 as its steps say (the QA user, `bex-canary`, disposable Free fixtures deleted afterwards), then t009.
