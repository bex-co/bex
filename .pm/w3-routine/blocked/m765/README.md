# w3-routine · m765 — A sandbox from a custom image runs as Render documents: `USER` ignored, the eight TLS variables set, and Render's six utilities enough to start it and run a command

**Worker:** worker3 **Goal:** a sandbox created from an imported image behaves as Render's "Image runtime behavior" and "Image requirements" sections say. Its commands run as `root` whatever the image's `USER`, the eight TLS variables Render names point at the bundle that trusts bex's credential broker, and an image that holds only the six utilities Render requires starts and runs a command. **Status:** blocked (the code of t001–t004, t007 and t008 is complete, and was gated green, but is not on `main`: see [Where the code is](#where-the-code-is-and-how-to-land-it-2026-12-04); the production check t005, the parity walk t006 and the closeout t009 follow it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A sandbox from an imported image runs its commands as `root`, whatever the image's `USER` — **DONE** | 1h15m | — |
| [t002](done/t002.md) | The four missing TLS variables are set wherever the first four are, under a caller's own value — **DONE** | 30m | — |
| [t003](done/t003.md) | An image holding only Render's six utilities starts a sandbox and runs a command — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The SDK replay imports an image with a `USER`, and ADR104, ADR122 and the docs-pages row state what ships — **DONE** | 35m | t001, t003 |
| [t005](t005.md) | Live check under gVisor: an image with a `USER`, the eight variables, a build imported before the change, and the six-utility image | 45m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h20m**.

**DONE above means done in a working copy, not on `main`:** see [Where the code is, and how to land it](#where-the-code-is-and-how-to-land-it-2026-12-04). The documents the done tasks say they changed (ADR104, ADR122, ADR018, the SDK checklist, the docs-pages row) are in that working copy too.

## Definition of done

Each line holds for a command run through REST `exec`, the connect-token path the CLI and SDKs use, and MCP `sandbox_exec`. Lines 1, 2 and 4 are seen once on production, under gVisor ([t005](t005.md)). So is line 5 when its image can be imported there; otherwise it is seen on the local cluster's runc, with its wait seen under gVisor by [t003](done/t003.md)'s first step.

1. **Root.** In a sandbox from an imported image whose config names a non-root `USER`, `id -u` prints `0`, before and after a suspend and a resume. The entrypoint's own writes succeed there: `/etc/bex/start-directory` exists, and so do the broker's CA files when the sandbox's egress is brokered.
2. **Builds imported before the change.** A sandbox created after the change from a build imported before it runs as `root` too.
3. **Agent sessions are unchanged.** An agent-session sandbox still runs as uid `10001`, the agent image's own `USER` (`lego/agent-image/Dockerfile:423`).
4. **Eight variables.** In a sandbox whose egress is brokered, `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`, `AWS_CA_BUNDLE`, `PIP_CERT`, `DENO_CERT` and `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` are all set to a file that exists and holds the broker's CA. An image's own value for any of them is replaced, and a value given at creation wins. A `deny-all` sandbox gets none of them, as today.
5. **Six utilities.** A sandbox from an image whose only programs are `/bin/sh`, `cat`, `mkdir`, `mount`, `pivot_root` and `umount` reaches `running` and stays there without using a CPU. `echo ok` prints `ok` with exit code 0, `exit 7` reports 7, and terminating the sandbox ends its Pod without waiting out the grace period. With brokered egress the CA files exist.
6. **Images that have `sleep` start as they do today.** The default image and every image that holds `sleep` still end their entrypoint in `sleep infinity`.
7. **Tested.** Each of lines 1 to 6 has a test that fails without it: the stored image's config for line 1 (`lego/backend/internal/sandbox`), the environment for line 4 (`broker_wiring_test.go`), and the entrypoint, the broker's CA script and the exec wrapper run in a real shell whose `PATH` holds only the six utilities for line 5 (`lego/backend/cmd/api/main_test.go`, `broker_wiring_test.go`, `exec_shell_test.go`).
8. **Documented.** [ADR104 § Images](../../../../docs/ADR104-sandbox-render-parity.md#images-w2m358) says who a sandbox's commands run as, lists the eight variables and replaces "an image must have `/bin/sh`, `mkdir` and `sleep`" with Render's six. [ADR122](../../../../docs/ADR122-sandbox-credential-brokering.md) D6 lists the eight. The `sandboxes-creating` row of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) names no open owner for these three statements.

## What triage found (2026-12-04, `/loopx w3-routine`, at `23a1d2aabc`)

- **Render**, read again that day: [`sandboxes-creating`](https://render.com/docs/sandboxes-creating) still hashes to `b4cf31dd961b` (`bash scripts/render-docs-drift.sh hashes sandboxes-creating`), and its two sections read as the note quotes them.
  - § Image runtime behavior, User: "An image's `USER` instruction is ignored. All commands you execute in a sandbox start as `root` (those commands can reduce their own privileges or run subprocesses as other users)."
  - § Image runtime behavior, Environment variables: the sandbox inherits the image's `ENV`, except that variables given at creation "override any matching values in the image", and "Render overrides the following TLS-related environment variables during sandbox boot, _after_ applying your image": `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`, `AWS_CA_BUNDLE`, `PIP_CERT`, `DENO_CERT`, `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH`. "If you need to customize one of these values, provide it during creation."
  - § Image requirements: platform `linux/amd64`, and "Custom images must include the following": `/bin/sh`, `cat`, `mkdir`, `mount`, `pivot_root`, `umount`. "To use a minimal ("distroless") image, ensure that it includes the shell and utilities listed above."
- **bex, `USER`:** nothing sets a sandbox Pod's user, so the container runtime takes the image's.
  - `deploy/opensandbox/batchsandbox-template.yaml` has no `securityContext`.
  - `opensandbox-server` 0.2.2 (the wheel `deploy/opensandbox/requirements.lock` pins, sha256 `08de41d2…fc3ef3`) builds the sandbox container with capabilities or `privileged` at most and no user (`_build_main_container`, `services/k8s/provider_common.py:158`). Its create request has no field for one (`CreateSandboxRequest`, `api/schema.py:391`).
  - The import reads the image's config and keeps none of it (`resolveSource`, `lego/backend/internal/sandbox/images.go:501`), and writes the image as the source served it (`copy`, `images.go:990`).
  - Not yet tried through bex-api. As uid 1000 in a throwaway Pod on the local cluster (runc, `debian:bookworm-slim`, 2026-12-04), the entrypoint's `mkdir -p -- /root /home/render "$HOME"` (`lego/backend/cmd/api/main.go:116`) failed on `/home/render`, `mkdir -p /etc/bex` failed, and the starting directory's record could not be written. The entrypoint has no `set -e`, so it goes on to `sleep infinity`: the sandbox would start, and every command would run as the image's user.
- **bex, TLS variables:** `BrokerConfig.Inject` sets `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE` and `CURL_CA_BUNDLE` to the combined bundle and `NODE_EXTRA_CA_CERTS` to the broker's certificate, under the caller's own values (`lego/backend/internal/sandbox/broker_wiring.go:298-308`). It is the one place (`createWithID`, `service.go:993`), and it applies to `allow-all` and `allow-list` sandboxes when the broker is configured. The Pod's environment overrides the image's `ENV`, so an image's own value for one of those four is already replaced. `AWS_CA_BUNDLE`, `PIP_CERT`, `DENO_CERT` and `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` are not set anywhere in `lego/`.
- **bex, utilities:** an image with Render's six and no `sleep` does not start.
  - The `base` entrypoint ends in `exec sleep infinity` (`lego/backend/cmd/api/main.go:117`). In the same Pod, with a `PATH` holding only copies of the six: `exec: sleep: not found`, exit 127. OpenSandbox's `bootstrap.sh` waits on the entrypoint and exits with its status, so the container ends.
  - The broker's CA script uses `mv` and `cp` (`broker_wiring.go:334-357`), which are not among the six. Without them neither CA file reaches its path, and the variables above name files that do not exist.
  - The exec wrapper needs `/bin/sh` and `mkdir` only. Its log copy already checks for its tools and runs the command uncopied (`logCopyStart`, `exec.go`). Its end-of-command record uses `date`, `stat` or `wc`, `mv` and `rm` behind `2>/dev/null` (`commandEnd`, `commands.go:79-83`): the command's exit code still reaches the stream, the `exits` line has no time, and the `.run` file stays.
  - OpenSandbox's own `bootstrap.sh` (execd `v1.0.16`, read from the pinned image) is a `#!/bin/sh` script that calls `tr`, `dirname` and `touch`. Each failure is a warning or an unmatched `case`, so it reaches `"$@" &` and `wait` without them.
- **Nothing shipped since the note was filed changes this.** `w3-routine/m761` (`25ac5d6c67`) rewrote the entrypoint's start and kept `exec sleep infinity`; its `sandboxdir.Decide` already notes that an image whose `USER` is not root leaves no record. `w3-routine/m749` (`da778a7511`) added the stop of a command. `w3-routine/m747`, `w3-routine/177`, `w3-routine/178`, `w3-routine/m748` and `w3-routine/m758` do not touch a sandbox's user, environment or entrypoint.
- **Why a milestone.** Three mechanisms change (the import or the Pod for `USER`, the create's environment, and three shell scripts for the utilities), one of them is a choice the note did not see, and the result needs a check under gVisor, which only production runs.

## `USER`: where to ignore it (what the note did not see)

The note expects a setting on the Pod. The one place a Pod setting can go is shared with agent sessions, which must not run as root.

| Candidate | What it does | Agent sessions | Builds imported before | Cost |
| --- | --- | --- | --- | --- |
| A | The import writes the stored image with its config's `User` emptied | untouched | still carry `User` until rewritten (config and manifest only; the layers stay) | the stored digest differs from the source's, which the build row already keeps apart (`image_digest`, `source_digest`) |
| B | `securityContext.runAsUser: 0` on the Pod, in `deploy/opensandbox/batchsandbox-template.yaml` | **run as root too** | covered | one template serves every sandbox Pod |
| C | A carried `opensandbox-server` patch that takes a user per create | untouched | covered | a patch on a PyPI package, and the gVisor and Cilium matrix its lock file asks for |
| D | A mutating admission policy on Pods of the `base` template | untouched | covered | a cluster feature not known to be on, and a second place that decides what a sandbox Pod is |

- **B is out.** The template's Pod-level keys do survive the server's merge (`_deep_merge`, `services/k8s/template_manager.py:92`, merges dictionaries and replaces lists). But the server has one `batchsandbox_template_file`, and the agent image is built `USER 10001:10001` with `/workspace` and `/home/bex` owned by that user (`lego/agent-image/Dockerfile:385-423`). A Pod-level user overrides the image's, so every agent session would run as root.
- **An entrypoint cannot do it.** A process that is not root cannot become root without a setuid helper the image would have to hold, and `pods/exec` has no user field.
- **Recommendation: A**, for t001 to confirm or replace. `go-containerregistry`'s `mutate` package is already in the module (tests and `internal/registryread/registrytest`). The import already resolves the image and writes it under bex's own repository and tag, and a create pins the stored digest (`createImage`, `images.go:766-810`). What a read shows is the source's digest (`sourceDigest`), which does not change, and an id still names one stored image for good, as Render's page says of an import's ID ("the exact image digest that was assigned this ID at import time").
- **What A must still settle (t001):** the builds already imported (definition of done, line 2), and whether a suspend's committed image and a snapshot's keep the emptied `User` (the image-committer writes the root filesystem; what it does with the config has not been read).

## Keeping a sandbox running without `sleep`

The six utilities include no program that waits. Measured on the local cluster (runc, `dash` as `/bin/sh`, 2026-12-04), with a `PATH` holding only copies of the six:

- `: | cat 0<>/proc/self/fd/0` blocks. `cat` reads a pipe it holds open for writing itself, so it never sees the end of it: state `S`, 0 ticks of user and system time after 4 seconds, and `SIGTERM` ends it (exit 143).
- It needs `/proc`, which every sandbox has, and the kernel's reopening of a pipe through `/proc/self/fd`. gVisor's handling of that has not been seen. It needs none of this milestone's code to check: t003 first runs the same line in a default sandbox on production, and chooses its fallback from what it sees.
- The entrypoint keeps `exec sleep infinity` wherever the image has `sleep`, so no existing image changes (definition of done, line 6). t003 may pick another fallback if it finds a better one; the requirement is the definition of done's line 5.

## Unblocked (2026-12-29, `/loopx w3-routine`)

- **The gate held for "the user's ruling on whether a worker may push after a clean rebase", and that ruling exists.** The user decision of 2026-12-20 is recorded in [the land skill](../../../../.claude/skills/land/SKILL.md), Step 6, and `scripts/ship-gates.sh` implements it: a rebase that leaves the push's own change as it was reruns only the fast gates, in seconds. `w3-routine/192`, `197` and `202` shipped that way.
- **What stays gated:** t005, t006 and t009 need production to run the change, so the milestone stays in `blocked/` and is parked again on the pushed commit.

## Where the code is, and how to land it (2026-12-04)

**Nothing of this milestone's code is on `main`.** The tasks marked done below are done in a working copy: built, tested and gated, and never pushed.

- **Where:** a git stash named `loopx/w3/m765` in the loop's checkout (`/Volumes/nvme4tbfish/projects/bex3`, `git stash list`): the backend code and tests, migration `0363_sandbox_build_user_ignored`, the SDK replay scenarios and the documents (ADR104, ADR122, ADR018's two rows, the SDK checklist, the docs-pages row, `lego/backend/AGENTS.md`). The task records and this README are on the board; everything else is in the stash.
- **Why it is not pushed.** The land skill runs the pre-push gate on the commit that is pushed, and again after every rebase. For a backend change that gate took 12 to 50 minutes on the loop's machine on 2026-12-04 (host load 20 to 125), and `main` moved every 3 to 15 minutes. Thirteen gate runs were started in two sessions, and none ended with `main` where it began. The gate was green twice on the whole change (the runs that ended at about 14:40 and 15:10 local time, on rebased commits that never reached `main`), before a teammate's migration took number `0362`. With the migration renumbered, `internal/store` (which applies every migration to a fresh database), `internal/sandbox` and `cmd/api` pass by themselves against the gate's real dependencies and the migration-order guard passes; no full gate run has ended on that content. On `main` as of 16:26, which carries w5/m773's backend change, it builds and vets and was not tested again.
- **What the runs met on the way:** a teammate's migration took `0362` while this one was unpushed, so it is `0363` now (the gate's migration-order guard is what catches that, and a rebase that "applied cleanly" had left two `0362`s); one rebase conflicted in `docs/ADR018/render-operation-omissions.md` with w22/m447's close and was resolved keeping both rows; three runs went red under load, on Go's 10-minute package watchdog in `internal/agentsessions` (twice) and `internal/store` (once), one of them also on a timing test in `internal/s3gw`; `agentsessions` and `s3gw` passed by themselves afterwards, and `store` had passed by itself on the same content an hour before.
- **Go's test cache does not shorten a re-gate.** `scripts/backend-test-deps.sh up` lets Docker pick new host ports on every run, so `BEX_TEST_DB_URI` and the other dependency variables differ each time and every package that reads them runs again; only the pure unit packages answer `(cached)`.
- **How to land it:** `git fetch && git pull --rebase origin main`, `git stash pop` that stash, check that the migration still numbers above `origin/main`'s highest (rename the pair if not), commit it as `feat(sandbox): … (w3-routine/m765)` (its message can be written from "What is built" below), run `bash scripts/ship-gates.sh origin/main` and push the moment it is green, rebasing and gating again if the push is refused. Then park the milestone again on the pushed commit, in the checkable form, for t005.
- **What clears this block:** a `main` that stays still for one gate run, or the user's ruling on whether a worker may push after a clean rebase once the gate was green on the same change (`/unblock w3-routine`). The orchestrator declined to rule on 2026-12-04 and passed the question on.

## What is built (2026-12-04, `/loopx w3-routine`)

t001 to t004, the simplify pass and the tests are one change; the three open tasks need production to run it. Each task's file has its result.

- **`USER`: candidate A, as recommended, after weighing it again** ([t001](done/t001.md)). The import stores the image with its config's `User` emptied, and a build imported before is rewritten by the first sandbox created from it (`sandbox_builds.user_ignored`, migration 0363). The image-committer's `nerdctl commit` carries the base image's config, so a suspend, a resume and a snapshot keep the emptied `User`. Agent sessions are untouched: their images never pass through the import.
- **The eight variables** ([t002](done/t002.md)): six name the combined bundle; `NODE_EXTRA_CA_CERTS` and `DENO_CERT` name the broker's certificate alone, because Node and Deno add it to their own roots.
- **The six utilities** ([t003](done/t003.md)): `sleep infinity` where the image has `sleep`; otherwise a `cat` on a pipe it holds open itself, under a shell that hands on SIGTERM. The CA script copies with `cat`, and the exec record takes its time from `/proc`, empties its entry and reads its log with the shell where `date`, `rm` and `awk` are missing.
- **The premise, seen on production through bex-api** (pin `3c628aa47aea`): a sandbox from `docker.io/curlimages/curl:8.11.1` ran as uid 100, had no `/etc/bex`, and its `curl` failed on a CA file that did not exist (exit 77).
- **Seen before the pin:** the wait and the new scripts under gVisor, in a default sandbox with a `PATH` of only the six; the rewritten curl image and a six-utility image on the local cluster's runc, in Pods shaped as OpenSandbox's. **Not seen yet:** an import through the real registry, a custom image's sandbox through bex-api after the change, its suspend and resume, and a six-utility image as a sandbox. Those are [t005](t005.md)'s.
- **Left on production for t005:** the build `qa-20261204-m765-before` (`sbb-dc9h3m1fkllc73alpoe0`) in `bex-canary`'s Default group, imported before the change. Every sandbox made for these checks was terminated, the run's API key revoked and the QA session logged out.
- **Choices a user will meet** (each is in the run's `decisions:`): the first create from a build imported before answers 503 when the registry cannot serve its image, where it used to start as the image's user; a sandbox created before the change keeps the image's user until it is recreated; `DENO_CERT` and `NODE_EXTRA_CA_CERTS` name the single certificate and the other six the bundle; a `deny-all` sandbox still gets none of the eight; an image with no CA bundle gets a bundle of the broker's certificate alone; an image without `sleep` shows a `cat` as its idle process.

## Fixture images

- **A `USER` and a TLS variable of its own:** `docker.io/curlimages/curl:8.11.1`. Its config (read with `skopeo inspect --config`, 2026-12-04) says `User: curl_user`, `WorkingDir: /home/curl_user` and `ENV CURL_CA_BUNDLE=/cacert.pem`. It is Alpine, so it has `sleep`.
- **Only the six utilities:** no public image is known to hold a shell and no `sleep`. Build one from `debian:bookworm-slim`: its `dash` as `/bin/sh`, `cat`, `mkdir`, `mount`, `pivot_root` and `umount`, and the shared libraries they load, on `scratch`. The probe above copied those six binaries into one directory and ran with `PATH` naming only it. The local cluster can run it from a node's image store. Importing it on production needs it in a public registry: bex's images are tags of the public `ghcr.io/bex-co/bex-operator` package (`.github/workflows/sandbox-base-image.yml`), and `docker` hangs on `ghcr.io` on the loop's machine, where earlier workers used `skopeo`.

## Ship order

1. t001 to t004 ship together or at task boundaries, each with its tests green.
2. The milestone then parks on `pin must carry <that commit>` for t005, as [m761](../../done/m761/README.md) did. bex-api rolls with the pin; the entrypoint and the import both live in it.
3. t005, t006 and t009 follow the pin. t007 and t008 can be done before it.

## Out of scope

- **File transfer on an image with only the six utilities.** The file gateway's scripts call `tar`, `wc`, `tr`, `chmod`, `mv` and `rm` (`lego/backend/internal/sshgateway/sandboxfiles/sandboxfiles.go:396-431`, `:575-578`). Render lists no utility for it. t006 files it with what the check shows.
- **Refusing an image that lacks a required utility at the import**, with Render's `missing_boot_tools`: [w22/032](../../../w22/done/032.md).
- **An image's `WORKDIR` of `/`, or one that names a file:** [w3-routine/195](../../done/195.md) and [w3-routine/196](../../done/196.md). 195 reads the same image config at the import that candidate A rewrites.
- **Interception without `HTTPS_PROXY`.** A client that ignores the proxy variables is the open divergence ADR104 § Images already records under Credentials.
- **Agent-session sandboxes.** They follow Devin and keep their own user, entrypoint and environment ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)).

## Source + Goal linkage

- **Source:** inbox note [w3-routine/181](../../done/181.md), filed by w3-routine/m746 t006 on 2026-12-03 from Render's rewritten `sandboxes-creating` page, and promoted on 2026-12-04 by `/loopx w3-routine`.
- **Goal linkage:** Render parity is the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)), and [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) grades bex's sandboxes against Render's documented contract row by row. An image built for Render's sandboxes should start and behave the same on bex.
- **Expected outcome:** an image with a non-root `USER` gets a working sandbox whose commands are root, as its author expects from Render's page. Tools that read `AWS_CA_BUNDLE`, `PIP_CERT`, `DENO_CERT` or `GRPC_DEFAULT_SSL_ROOTS_FILE_PATH` trust the credential broker even when the image set its own bundle. A minimal image built to Render's list starts.
- **Why now:** Render's rewritten sandbox page states these three things (found by w3-routine/m746's re-read of 2026-12-03), and `docs-pages.md` marks the page `partial` on them. Today an image with a non-root `USER` starts a sandbox whose entrypoint cannot write, so with brokered egress its HTTPS clients are pointed at CA files that were never created. [m761](../../done/m761/README.md) just rewrote the same entrypoint, so its tests and its Pod-shaped check are fresh.
- **Render parity task:** included (t006). The change has no new field on REST, GraphQL, MCP or the dashboard, but it changes what every one of those surfaces' sandboxes do.
