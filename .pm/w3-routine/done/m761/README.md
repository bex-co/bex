# w3-routine · m761 — A sandbox command starts in `/root` on the default image and in the image's `WORKDIR` on a custom one, as Render documents, and relative file paths resolve from the same directory

**Worker:** worker3 **Goal:** a command run in a sandbox, and a file copied to or from a relative path, start where Render's sandbox pages say: `/root` on the default image, the image's `WORKDIR` on an imported one when the image holds that directory, and `/root` otherwise. A sandbox created before the change keeps the directory it has. **Status:** done (t001–t003, t006 and t007 on 2026-12-04; the production check t004, the parity walk t005 and the closeout t008 on 2026-12-05 UTC, at pin `ff009a4e12d5`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The `base` entrypoint decides a sandbox's starting directory at its first boot and records it, and the template stops setting `HOME` — **DONE** | 1h | — |
| [t002](done/t002.md) | Exec and the file gateway start from the recorded directory, and a sandbox without a record keeps `$HOME` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The isolation matrix, the SDK replay, ADR104, ADR018 and the docs-pages rows state the directory that ships — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Live check: the default image, an image with `WORKDIR /app`, one whose `WORKDIR` is missing, and a sandbox created before the change — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 4h25m**.

## Definition of done

Each line holds for a command run through REST `exec`, the connect-token path the CLI and SDKs use, and MCP `sandbox_exec`, and for an upload or download by relative path. They are checked on dev-3 or production, as the note asked; line 3's missing directory is also seen once under gVisor, which only production runs ([what the runtime does](#the-runtime-creates-a-missing-workdir-what-the-note-did-not-see)).

1. **Default image.** In a sandbox created with no image, `pwd` prints `/root` and `echo "$HOME"` prints `/root`. A file uploaded to the relative path `main.py` is read by `cat main.py` and is `/root/main.py`.
2. **An image with a `WORKDIR` it holds.** In a sandbox from an imported image whose config says `WORKDIR /app` and whose filesystem has `/app`, `pwd` prints `/app`, and a relative upload lands in `/app`.
3. **No `WORKDIR`, or one the image does not hold.** A sandbox from an image with no `WORKDIR`, and one from an image whose `WORKDIR` names a directory its filesystem lacks, start commands and resolve relative paths in `/root`. `/root` exists even when the image has none.
4. **Decided once.** A sandbox has the same starting directory after a suspend and a resume as before it, including the sandbox of line 3 whose missing directory the runtime created at its first boot.
5. **Older sandboxes keep theirs.** A sandbox created before the change (its BatchSandbox keeps `HOME=/home/render` and the old entrypoint) still starts commands and resolves relative paths in `/home/render`, before and after a resume.
6. **Agent sessions are unchanged.** An exec into an agent-session sandbox still starts in its checkout, `/workspace` (`TestAgentSessionExecKeepsItsWorkingDirectory`).
7. **The unmodified SDKs.** `scripts/render-sdk-compat.sh` passes its exec and copy steps on both SDKs, "copy_to / copy_from relative path" included, and its imported-image step checks the starting directory of an image that has a `WORKDIR`.
8. **Documented.** [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) D2 "Home" and § Images "What an image needs", [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md) ("How `exec` runs a command"), the `sandboxes-creating`, `sandboxes-executing`, `sandboxes-files` and both SDK rows of `docs/render-artifacts/docs-pages.md`, the `exec` row of `docs/cli-compatibility-checklist.md` and the comment in `deploy/sandbox-base/Dockerfile` state the directory that ships. None names an open owner for the difference.

## What triage found (2026-12-03, `/loopx w3-routine`, at `1a8a81a141`)

- **Render**, read again that day (the docs-pages hashes still hold: `sandboxes-executing` `3f498eb59cc4`, `sandboxes-creating` `b4cf31dd961b`, `sandboxes-files` `26a4a8409ae2`):
  - [Executing](https://render.com/docs/sandboxes-executing) § Starting directory: "Every command you execute starts in a new shell. The shell's initial working directory depends on the base image your sandbox uses". Render's default sandbox image: "Always `/root`". Any custom image: "The image's defined `WORKDIR`, if it exists as a directory during sandbox boot", "Otherwise, `/root`". "Relative file paths also resolve from this directory."
  - [Creating](https://render.com/docs/sandboxes-creating) § Working directory: "If the image sets a `WORKDIR` and that directory exists, all executed commands and relative file paths resolve from that directory. Otherwise, commands and relative paths resolve from `/root` (the default sandbox home directory)."
  - [Files](https://render.com/docs/sandboxes-files) § Sandbox paths says the same of relative paths. Its row in `docs-pages.md` reads `matched`, written when bex's `$HOME` was the home directory the page names; for an image with a `WORKDIR` it is not, so t003 corrects the row.
  - The Python SDK page's example still copies to the absolute path `/home/render/inputs`.
- **bex:** every ordinary sandbox starts commands in `/home/render`.
  - The `base` template sets `HOME=/home/render` and its entrypoint creates the directory (`baseHome` and `baseEntrypoint`, `lego/backend/cmd/api/main.go:104-134`).
  - Exec changes to `$HOME` before the command (`homeExecScript`, `lego/backend/internal/sandbox/exec.go:141`, there since w32/m348; the note calls it `renderExecScript`, a name the code never had).
  - The file gateway resolves a relative path under `$HOME` (`cdParent`, `lego/backend/internal/sshgateway/sandboxfiles/sandboxfiles.go:339-352`).
  - A sandbox from an imported image gets the same template with its image swapped in (`create`, `lego/backend/internal/sandbox/service.go:922-930`), so its `WORKDIR` is never read. The import reads the image's config (`resolveSource`, `images.go:501`) and keeps none of it.
- **Nothing shipped since the note was filed changes this.** `w3-routine/m749` (`da778a7511`), `w1/m757` (`e0dcc8077c`), `0d438fae9f` and `w1/m759` (`c1631b2b00`) edited the sandbox package and left the wrapper's `cd -- "${HOME:-/}"` in place. `w3-routine/m747`, `w3-routine/177`, `w3-routine/178`, `w3-routine/m748` and `w3-routine/m758` do not touch sandboxes' directories.
- **Why a milestone.** The change lands in the template's entrypoint, in bex-api's exec wrapper and in the SSH gateway's file scripts. The weekly isolation matrix asserts `/home/render`, the SDK replay and five documents state it, and the result needs a production check behind a pin. It also has a design question the note did not see, next.

## The runtime creates a missing `WORKDIR`: what the note did not see

The note says the image's `WORKDIR` "has to reach exec and the file gateway", and that "the Pod's own working directory is the image's when the template sets none". The second half is true and settles more than the note expected. OpenSandbox's create body has no working-directory field (`createRequest`, `lego/backend/internal/sandbox/client.go:188-196`), and `deploy/opensandbox/batchsandbox-template.yaml` names no container, so the container runtime gives the entrypoint, and every later pods/exec, the image's `WORKDIR`.

Measured on the local cluster (containerd 2.3.1 with runc, `busybox:1.36`, two throwaway Pods in `dev-3`, 2026-12-04 04:14 UTC), with the Pod's `workingDir` standing in for an image's `WORKDIR` (the kubelet hands the runtime either one as the process's directory):

- **A directory the image lacks is created before the entrypoint runs.** With `/no/such/dir`, the entrypoint's `pwd` printed `/no/such/dir`. The directory and its two missing parents existed, empty, owned by root with mode 0755, and their modification time was the second the container started. The image's own `/root` carried its build's time, 2023-05-18.
- **Every exec starts there too**, before its argv runs. After `rmdir /no/such/dir`, the next exec failed with `chdir to cwd ("/no/such/dir") set in config.json failed: no such file or directory`. So a sandbox whose image `WORKDIR` is removed loses exec and file transfer. That is true today and this milestone does not change it ([Out of scope](#out-of-scope-to-file-as-notes)).
- **A `WORKDIR` that is a file stops the container.** With `/etc/passwd` the Pod ended in `StartError`: `mkdir /etc/passwd: not a directory`. Render falls back to `/root`.
- **`HOME` is `/root` when nothing sets it.** The runtime takes it from the image's `/etc/passwd`, as sandboxes had it before w32/019.

gVisor does the same by its source (`google/gvisor` master, read 2026-12-03): `runsc/boot/vfs.go` calls `MkdirAllAt(procArgs.WorkingDirectory, …, mustBeDir)` before the container's process starts, `kernel.CreateProcess` answers "failed to find initial working directory" for an exec whose directory is gone, and `user.MaybeAddExecUserHome` sets `HOME`. It has not been observed on a gVisor node: the local cluster has no `gvisor` RuntimeClass. t004 observes it on production.

What follows:

- The entrypoint's own directory at boot is the image's `WORKDIR`, and it is `/` for an image that defines none. The default image defines none: the pinned `sandbox-base` image's config has no `WorkingDir`, no `User` and no `HOME` (`skopeo inspect --config` on the `BEX_SANDBOX_IMAGE` default's digest `sha256:014b703a2024…`, 2026-12-03).
- `[ -d "$workdir" ]` in the entrypoint is always true. Render's "if it exists as a directory during sandbox boot" needs another sign that the runtime, not the image, made the directory.
- After the first suspend the made directory is part of the committed root filesystem and looks like any other. The decision therefore has to be taken at the first boot and kept.
- The runtime-made directory must stay in place: pods/exec still starts in it before the wrapper changes directory.

### Candidates

| | mechanism | default image | `WORKDIR /app`, held | `WORKDIR /app`, not held | `WORKDIR /` | `WORKDIR` is a file | builds imported before the change |
| --- | --- | --- | --- | --- | --- | --- | --- |
| A | The entrypoint reads its own directory at first boot, treats `/` and a directory the runtime just made as none, and records the result | `/root` | `/app` | `/root`, by the check below | `/root` (Render's page reads as `/`) | fails to start | covered |
| B | A, plus the import saves the config's `WorkingDir` on the build row and the create passes it to the entrypoint | `/root` | `/app` | `/root`, by the same check | `/` | fails to start | no value: fall back to A |
| C | The Pod's working directory is forced to `/`, so the runtime makes nothing; B's value is tested with `[ -d ]` | `/root` | `/app` | `/root`, exactly | `/` | `/root` | no value: needs a backfill |
| D | The import scans the image's layers for the directory | as B | as B | `/root`, exactly | `/` | `/root` only with C | not covered |

- **The check in A and B.** At first boot, with no record: the directory counts as made by the runtime when it is empty and its modification time is no older than the boot by more than a small margin. An image's own directory carries its build's time, which is earlier than the import, the Pod's scheduling and the image pull. The margin trades two rare mistakes. Too wide, and an empty `WORKDIR` of an image built seconds before its first sandbox reads as missing. Too narrow, and a slow start reads a made directory as the image's. t001 sets it from the gap it measures and tests both sides with fixed times.
- **C costs the most.** `opensandbox-server` is the PyPI package at 0.2.2 with no carried patch (`deploy/opensandbox/requirements.lock`, whose header asks for the gVisor and Cilium matrix on any bump). Forcing the directory needs a server patch or a merge of container fields from the BatchSandbox template that has not been shown to exist. Agent-session exec relies on the image's directory for `/workspace`, so it would need its own `cd`.
- **D reads every layer a second time** (tar headers behind gzip, whiteouts, symlinked ancestors), inside an import whose bounds are already tested (`import_bounds_test.go`), and still leaves the file case to C.

**Decided by t001 (2026-12-04): A**, after reading OpenSandbox 0.2.2 for C and costing B ([t001 § Result](done/t001.md#result-2026-12-04-loopx-w3-routine)). `WORKDIR /` is [w3-routine/195](../../done/195.md) and a `WORKDIR` that is a file [w3-routine/196](../../done/196.md).

**Recommended at triage, for t001 to confirm or replace: A.** It reaches every line of the definition of done with changes in three places, needs no migration, and covers every build already imported. What it leaves differing from Render's page is `WORKDIR /` (B closes it) and a `WORKDIR` that is a file (C closes it). Neither is in the note's definition of done; t005 files each as its own note with its ADR018 line unless t001 takes B.

### Choices this leaves to t001

Each is something the user will meet in a sandbox, so the worker that ships it reports it in the result block's `decisions:`.

- **Whether a new default sandbox still has `/home/render`.** Scripts written for bex since 2026-11-12 may name it absolutely, and Render's Python SDK example copies to `/home/render/inputs`; an upload needs its parent to exist. Recommended: the entrypoint keeps creating it, empty.
- **What `HOME` is.** Recommended: the template sets none, so it is the image's for root (`/root` on the default image), and a caller's `HOME` at create still sets `~` but no longer moves the starting directory, which on Render depends on the image alone.
- **A snapshot taken before the change, restored after it.** It boots with the new entrypoint and has no record, so by the rule its commands start in `/root` while its earlier relative uploads sit in `/home/render`. Recommended: accept that and say so in ADR104, since a restore is a new sandbox. The alternative is a mark the entrypoint could read on such a filesystem.
- **A recorded directory that has since been removed.** Recommended: the wrapper falls back to `/root`, then `/`, as it falls back to `/` today.

## What shipped (2026-12-04, t001 to t003 with t006 and t007)

- **The mechanism:** candidate A. `lego/backend/internal/sandboxdir` holds the two shell snippets. `Decide` runs first in the `base` entrypoint and writes `/etc/bex/start-directory` once; `Resolve` is read by the exec wrapper (`homeExecScript`) and the file gateway's scripts (`cdParent`). The `base` template sets no `HOME`.
- **The margin:** an empty directory modified within 10 seconds of the boot, on either side, was made by the runtime. On runc the gap between the runtime's `mkdir` and the decision measured 21 ms ([t001 § Result](done/t001.md#result-2026-12-04-loopx-w3-routine)). t004 measures it under gVisor.
- **Seen on the local cluster's runc**, with the real entrypoint, the argv bex-api builds and the gateway's file scripts, in Pods shaped as OpenSandbox's: the default image `/root` with `HOME=/root`; `caddy:2-alpine` (`WORKDIR /srv`, held and empty) `/srv`; `alpine/git` (`WORKDIR /git` on a `VOLUME`) `/git`; a missing `WORKDIR` `/root`; the earlier entrypoint with `HOME=/home/render` `/home/render`. A relative upload and download used the same directory each time.
- **Not seen yet:** a sandbox created through bex-api and OpenSandbox with the new entrypoint, and any of it under gVisor. dev-9 holds the local cluster's sandbox leg, so dev-3's bex-api could not create one. Lines 1 to 5 and 7 of the definition of done are t004's, on production.
- **The choices** are in [t001 § Result](done/t001.md#result-2026-12-04-loopx-w3-routine) and ADR104 D2 "Starting directory".
- **For t004:** the fixture image with a held `WORKDIR` can be `docker.io/library/caddy:2-alpine` (`/srv`, which the SDK replay now imports). `scripts/ops/verify-sandbox-isolation.sh` and both SDK scenarios accept `/home/render` beside `/root` until t004 removes it (`before_m761` / `beforeM761` in the scenarios). The push also republished the default image under a new tag that nothing pins, because the Dockerfile's comment and `check.sh` changed.

## Gate cleared, and the production check (2026-12-05 UTC)

- **2026-12-05, `/loopx w3-routine` (verified evidence, no user decision):** the gate, pin must carry `25ac5d6c67`, holds. The newest pin on `origin/main` is `4278f65466` `chore(deploy): pin platform images to ff009a4e12d5`, and `git merge-base --is-ancestor 25ac5d6c67 ff009a4e12d5` exits 0. The `deploy.yml` run that set it, `47428430591`, ran its `deploy` job (21:53 to 22:01 UTC on 2026-12-04) and finished green. No gate remains and none needed a person, so t004, t005 and t008 followed in the same run. Affects t004, t005 and t008.

**What production showed**, in sandboxes created through bex-api in `bex-canary`, each on gVisor ([t004 § Result](done/t004.md#result-2026-12-05-utc-loopx-w3-routine) has the images, digests, times and how to repeat it):

| line of the definition of done | seen |
| --- | --- |
| 1, the default image | `/root` and `HOME=/root` on REST `exec`, `bex sandboxes exec` and MCP `sandbox_exec`; a file copied to `main.py` is `/root/main.py` |
| 2, a `WORKDIR` the image holds | `caddy:2-alpine`: `/srv` on all three, and a relative copy lands in `/srv` |
| 3, no `WORKDIR`, or one the image lacks | an image whose `WORKDIR` its filesystem lacks: `/root` on all three, in two sandboxes; an image with no `WORKDIR` and no `/root`: `/root`, which the entrypoint made |
| 4, decided once | the default, the held and the missing-`WORKDIR` sandbox each print the same directory after a suspend and a resume, with their earlier relative uploads |
| 5, older sandboxes | on a stand-in, not on a sandbox created before the pin: `/home/render` before and after a resume (below) |
| 7, the unmodified SDKs | Python 41 of 41 steps and TypeScript 35 of 35, with `/home/render` no longer accepted; isolation-matrix run `47457014164` green, printing `/root` |

- **The 10-second margin holds under gVisor.** The runtime made the missing `WORKDIR` 129 ms and 283 ms before the entrypoint wrote the record (21 ms on runc). gVisor makes the directory and its missing parents as runc does: empty, owned by root, mode 0755.
- **Line 5 ran on a stand-in.** `bex-canary` held no sandbox created before the pin, and the two on the cluster that predate it belong to other workspaces. A sandbox created with `HOME=/home/render` whose record was replaced by a dangling link has what an older sandbox has for exec and the file gateway: no record, and that `HOME`. The earlier entrypoint itself ran only on the local cluster's runc (above). No sandbox created before 2026-12-04 22:01 UTC was run on production.
- **A removed `WORKDIR` directory ends exec and file transfer under gVisor as on runc**, with 503 "exec failed to start in this sandbox" (`SANDBOX_UNREACHABLE` on MCP), until the sandbox's next resume, when the runtime makes the directory again, empty. Recorded in [w3-routine/196](../../done/196.md).
- **`/home/render` is gone from the checks:** `scripts/ops/verify-sandbox-isolation.sh` asserts `/root`, and both SDK scenarios assert `/root` and the image's `WORKDIR`.
- **One stale assertion fixed on the way.** The Python replay's "snapshots.create runtime kind refused" looked for a bex code that REST no longer carries on a Render operation (w8-routine/411). It reads the refusal's sentence now, in the wording the parked [w3-routine/m765](../../blocked/m765/README.md) holds for the same line, so that change still applies over this one.
- **A lost suspend ([w3-routine/194](../../done/194.md)) was met once**, on a sandbox an exec had resumed 56 s earlier; the same request again went through.
- **Still different from Render, each with its note:** `WORKDIR /` ([w3-routine/195](../../done/195.md)) and a `WORKDIR` that names a file ([w3-routine/196](../../done/196.md)). `USER` and the TLS variables are w3-routine/m765.

## Ship order

1. **t001 to t003 ship together, with t006 and t007.** The change takes effect for sandboxes created after bex-api rolls. The SSH gateway's file scripts roll with the same pin, and they read the record only when it exists, so either order of the two rolls is safe.
2. **The isolation matrix runs against production every Tuesday at 03:41 UTC** (`isolation-matrix.yml`). Its line accepts `/root` and `/home/render` until production runs the change. t004 tightens it to `/root`, so a scheduled run between the push and the pin stays green.
3. **Park for the pin.** t004 needs production to run the commit: park the milestone with a `pin must carry` gate that names it and the check to run. dev-3 can show lines 1 to 5 before the push for exec (its bex-api is built from the tree), but its file transfers go through the shared cluster's `bex-ssh-gateway`, which other workstreams use, and the local cluster runs runc, not gVisor.

## Out of scope, to file as notes

- **Removing the image's `WORKDIR` directory ends exec and file transfer for that sandbox**, on runc as measured above and on gVisor by its source. It is true today for any imported image with a `WORKDIR`. Closing it needs candidate C. t004 confirms it on production and files it.
- **A `WORKDIR` that is a file**, and **`WORKDIR /`** under candidate A, as above.
- **`USER`, the TLS variables and the required utilities of a custom image** are [w3-routine/181](../../done/181.md), promoted to [w3-routine/m765](../../blocked/m765/README.md). It shares `baseEntrypoint` with this milestone: an image with `USER app` runs the entrypoint as `app` today, so its `mkdir` and its record may fail there until w3-routine/181 lands.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/180](../../done/180.md), filed by w3-routine/m746 t006 on 2026-12-03 from Render's rewritten sandbox pages, and promoted the same day by `/loopx w3-routine`.
- **Goal linkage:** Render parity of sandboxes ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR104 D2](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension), [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md)). It amends w32/019, which followed a sentence Render has since removed.
- **Expected outcome:** a script written for a Render sandbox that relies on where a command starts (`python main.py` after uploading `main.py`, a tool run from an image's `WORKDIR`) behaves the same on bex, on the default image and on an imported one.
- **Why now:** Render's pages now name the directory (w3-routine/m746's re-read, 2026-12-03). ADR018's exec row and four docs-pages rows record a difference with no sign-off, which the parity rule does not let stand, and every sandbox created in the meantime adds one that keeps `/home/render` until it is recreated.
- **Render parity included:** the directory decides what REST `exec`, the CLI's `sandboxes exec` and `copy`, both SDKs' `exec`, `copy_to` and `copy_from`, and MCP `sandbox_exec` do with a relative path. t005 walks them. GraphQL has no exec mutation, and the dashboard shows a command's text, not its directory.
- **Fixture images:** lines 2 and 3 need images bex's import can read. An image with a held `WORKDIR` is public (`golang` sets `/go`). One whose `WORKDIR` is not held has to be built (`WORKDIR /app`, then `RUN cd / && rmdir /app`, or go-containerregistry's `mutate.ConfigFile` as `registryread/registrytest` does) and published where the import can reach it. t004 records each image's digest.
