# ADR111 — Repository environment snapshots: sessions boot from a build of the setup steps (phase 2)

**Status:** Accepted, 2026-11-14. Implemented by w9-routine/m407 and verified on production the same day (builds, snapshot boots with the latest code, rebuild on change, phase 1 fallback). Closes [ADR109](ADR109-agent-repo-environment.md) D2's divergence and amends its D3. Amended 2026-12-22 by w22/m1216: every repository a session or automation uses keeps a snapshot, a clone alone when it has no setup steps (D12), and a clone-only snapshot outlives an agent image change (D4). Corrected 2026-12-29: a failed build leaves sessions on the success before it (D4), and a snapshot keeps the programs a step leaves, which later sessions run (D6). Amended 2026-12-31 by w22/m1216: a snapshot boot's checkout rewrites only the files that changed (D4).

**Related decisions:**

- [ADR109](ADR109-agent-repo-environment.md): repository environments, phase 1 (setup steps run at every sandbox's start).
- [ADR104](ADR104-sandbox-render-parity.md) D4 (the privileged commit path), D11 (the workspace sandbox storage cap) and § Images (imported images and where they live).
- [ADR042](ADR042-sandbox-cluster-substrate.md) D5: pause commits a sandbox's root filesystem to an OCI image.
- [ADR098](ADR098-agent-session-secrets.md) D9: which secrets a session receives unnamed.
- [ADR059](ADR059-agent-sandbox-hibernation.md) (superseded): every turn runs in a fresh sandbox.
- [ADR047](ADR047-cloud-coding-agent-sessions.md) § w22/m1172: the session clone's filter and the boot's phases.

## Context

Devin builds each environment into a **snapshot** and boots every session from it ([Blueprints § Builds and sessions](https://docs.devin.ai/onboard-devin/environment/blueprints), [Blueprint reference](https://docs.devin.ai/onboard-devin/environment/blueprint-reference), checked 2026-11-14):

- Builds have the statuses queued, building, success, partial, failed and cancelled. "By default, Devin uses the latest successful build's snapshot."
- A build runs when a blueprint is saved, a repository is added or removed, a repository secret is added, someone clicks "Build snapshot", and "roughly every 24 hours". "Only one build runs at a time"; new triggers "cancel any queued build and start fresh".
- "Individual steps time out after 3 hours."
- "Secrets are injected before every step runs during builds" and "are scrubbed from the snapshot image itself", but files a step writes "will be baked into the snapshot".
- At session start "the latest code is pulled for the relevant repositories"; `maintenance` commands are shown to the agent and not run.

Checked again 2026-12-22 for w22/m1216: "Repositories added here are cloned into Devin's environment during each build", and a repository with no blueprint of its own is "Included: Cloned into the snapshot but has no custom blueprint. Devin can access the code." "Snapshots are what sessions boot from." So every repository Devin works on is in a snapshot, setup steps or not. The page says nothing about snapshots across Devin's own base image upgrades.

bex phase 1 (ADR109 D2) runs the setup steps in every sandbox, so every turn waits for them. Every piece a build needs already exists:

- Agent sandboxes run on the user-sandbox substrate (`internal/sandbox/service.go` `CreateAgentSessionSandbox`), and the repository checkout lives in the container's root filesystem (`/workspace`; the BatchSandbox template mounts no volume).
- Pause commits a sandbox's root filesystem to `snapshots/<ws>-sandbox/<ref>-sandbox:snap-gen<N>` through the OpenSandbox controller's commit Job (ADR042 D5).
- Imported images live at `snapshots/<ws>-sandbox/images/<id>`, and a sandbox create can swap its template image for one (ADR104 § Images).

## Decision

### D1 — A build bakes one repository's setup into an image

A build is an agent sandbox that runs only the checkout and the setup steps, then becomes an image:

1. bex-api starts an agent sandbox from the `agent` template in the driver's **build mode** (`BEX_AGENT_MODE=build`). The sandbox gets the environment (`BEX_REPO_ENVIRONMENT`), the repository (`BEX_AGENT_REPOSITORY`), the build's secrets (D6), and a git proxy URL bound to the build. Through that URL the gateway serves only a clone or fetch of that repository (D11).
2. The driver clones the repository at the default branch's head into `/workspace`, with the session clone's filter (`blob:limit=1m`, ADR047 § w22/m1172): the image holds every commit and every file under 1 MiB, and a session fetches a larger one when it reads it, as from its own clone. It then runs the setup steps in order, as phase 1 does, with output redacted (ADR098 D6). Before it writes anything final, it scrubs its own per-run state: Git credential and auth-header config, the build's proxy as `origin` (replaced by the repository's public GitHub URL), and the driver's own logs. It then writes a status file naming each step's exit, duration and redacted output tail, and waits. The status file is absent until the build ends.
3. bex-api reads the status and deletes the status file (a failed delete fails the build), so no session booted from the image can read a build's verdict as its own. It then pauses the sandbox, which commits its root filesystem. It copies the committed image to `snapshots/<ws>-sandbox/images/<build-id>:image`, records its digest and size, and terminates the builder. The storage meter skips agent sandboxes, so terminating a builder deletes its pause images explicitly.

A repository with no setup steps, a checks-only environment or no environment at all, builds a clone alone: a **clone-only build** (D12). On the larger repository sessions use, a clone is 38 s of a 40 s boot (w22/m1216/t001), so the clone is the snapshot's worth.

### D2 — Statuses and failure codes

A build is `queued`, `building`, `success`, `failed` or `cancelled`. These are Devin's statuses without `partial`: a bex build covers one repository, so it either produced a usable image or it did not.

A failed build carries a `failureCode` and a reason:

- `setup_failed`: a step exited non-zero; the reason names the step and its exit code.
- `step_timeout` and `build_timeout`: a step, or the whole build, passed its limit (D5).
- `checkout_failed`: the clone of the default branch failed.
- `storage_limit_reached`: the image would pass the workspace's storage cap (D9).
- `internal_error`: bex's own side failed (the sandbox, the commit, the copy, or the driver's own scrub). A build that fails this way is retried after 15 minutes, doubled for each such failure in a row up to 4 hours (w38/m1064); a changed environment does not wait.

`cancelled` marks a queued build that a newer trigger replaced, a queued or running build of setup steps whose environment was deleted or lost its last setup step, and a queued build of a repository that no longer keeps a snapshot (D12).

### D3 — Triggers and concurrency

A build is queued for a repository that keeps a snapshot (D12) when:

- its environment is saved and the setup steps changed (D7), clearing them included, which queues a clone-only build;
- a repo-scoped secret for that repository is set, changed, rescoped away or deleted, and it has setup steps (Devin rebuilds when a repository secret changes; a clone-only build runs nothing a secret reaches). Workspace-scoped secrets do not trigger builds, as Devin's organization secrets do not;
- an admin asks for one ("Build now" in the dashboard, the API or MCP);
- a session's sandbox starts on it with no snapshot and no retained disk and the repository never built (`first_use`), as Devin builds when a repository is added. A repository that built before, failed included, waits for the refresh;
- its newest successful build is about 24 hours old (the daily refresh; the scheduler adds jitter so a workspace's refreshes spread out). The refresh also builds a repository that never built, or whose newest build is of an older version because the save's own trigger was refused, and one whose newest success of setup steps ran an older agent image (D4).

Saving an environment never fails because of a build: a refused or failed trigger is logged, and the refresh picks the repository up.

At most one build per repository runs at a time. A newer trigger replaces a queued build (the old one becomes `cancelled`) and never stops a running one. A workspace runs at most two builds at once, and builds share the workspace's concurrent agent sandbox limit with sessions: a build waits in `queued` while sessions hold the slots.

At most 12 builds per repository start in any 24 hours. A trigger past that is refused with `AGENT_REPO_ENVIRONMENT_BUILD_RATE_LIMITED` (429), whose `nextBuildAt` says when the next one may start. The daily refresh never hits the limit, since it runs once a day. Build now on a repository with no setup steps builds a clone alone; `AGENT_REPO_ENVIRONMENT_NOTHING_TO_BUILD`, its refusal until w22/m1216, is retired. Build now on a repository with no environment that keeps no snapshot is refused with `AGENT_REPO_ENVIRONMENT_NOT_FOUND` (404).

### D4 — Sessions boot from the newest matching build

At dispatch, bex-api resolves the newest `success` build whose version equals the environment's current version (D7), whose image still exists, and whose builder ran the session template's current agent image. A build therefore never boots a session into an older driver or toolchain than the template's; the daily refresh rebuilds after an agent image change. The session's sandbox boots from that image, and the driver runs in **prebuilt mode**:

- The driver fetches and checks out the session's branch over the existing checkout, as `ensureRepo` already does for a reused sandbox. The session therefore starts from the latest code, as Devin's do.
- Git compares the checkout's files by whole-second mtime and size only (`core.checkStat=minimal` in the repository's own configuration, which the agent's Git keeps). Unpacking the image gives every file a new inode and change time, which Git's default stat check reads as a change to every file, so the forced checkout rewrote every tracked file: about 16 s of a snapshot boot on the larger repository sessions use, 40,000 files under gVisor (w22/m1216/t007).
- It skips the setup steps. The prompt overlay lists them as already run in the snapshot, so the agent can rerun one when the dependencies changed (Devin shows `maintenance` and does not run it).
- The overlay still lists the checks (ADR109 D6).

A session reads the build it booted from as `environmentBuildId`.

**A clone-only build outlives an agent image change.** Production builds a new agent image on every deploy, 10 from 2026-12-20 to 2026-12-22, and a rebuild after each would send sessions back to cloning for 1 to 3 hours (the refresh's settle and slot). A clone-only build is instead **re-based** onto the new agent image, which is safe because nothing but the clone was written over the old one:

- The commit keeps the agent image's layers and adds the builder's changes as layers on top. The builder checks that the build's image starts with the layers of the agent image it ran, and refuses to re-base one that does not.
- It writes the new agent image's config and layers with the build's own layers on top into the build's repository, under the tag `agent-<the first 16 hex digits of the SHA-256 of the new agent image reference>`, and records it (`agent_repo_environment_build_rebases`). The build's own image is unchanged.
- At dispatch, a build re-based onto the session template's current agent image counts as run on it: the session boots the re-based image as the same build.
- The builder re-bases the newest clone-only build of every repository whose version is still clone-only, once a minute, at most 20 a round; a failed re-base is tried again after 15 minutes. Until one lands, sessions clone. One that is refused waits for the daily refresh.

A build of setup steps is still rebuilt after an agent image change, as above: a step may have written over the agent image's own files, which a newer agent image's layers would then hide or contradict.

With no matching build, the session runs as phase 1, exactly as before. That covers a repository with no successful build yet (its first build still running or failed), an environment changed since its last success, a build of setup steps whose builder ran an older agent image, and an image deleted. A build that fails changes nothing for sessions: they keep booting from the newest success before it, however many builds fail after it, until a newer one succeeds (`NewestAgentRepoEnvironmentBuildImage`; D8 keeps that image). A failed build therefore never blocks sessions, and a broken setup step still fails a phase 1 turn with `AGENT_SESSION_SETUP_FAILED` (ADR109 D5).

### D5 — Time limits

Each build step has Devin's 3-hour limit, which the driver enforces (`step_timeout`), and the whole build has 3 hours, which bex-api enforces by terminating the builder (`build_timeout`). A build runs off any turn's clock, so ADR109 D3's per-turn limits (10 minutes per step, 20 for all) stay only for phase 1's setup at a turn's start.

### D6 — Secrets

A build receives the secrets a session on that repository receives unnamed (ADR098 D9): workspace-scoped secrets and the repository's repo-scoped secrets. It never receives explicit-scope secrets, since no session named them.

- Environment variables are not part of the image: a commit keeps files, not processes or their environment, so the image is free of the injected values, as Devin's are.
- A file a step writes stays in the image, as Devin warns for its snapshots. The dashboard says so beside "Build now".
- **Programs are files too.** Whatever a step installs or leaves, such as a dependency and its scripts, a program in a `PATH` directory or a setting in the checkout's Git configuration, can run in every later session that boots from the image. It runs there beside that session's own secrets, including those the session names and its inline ones (ADR098), and it keeps running after the commit or package that brought it is removed, until a newer build succeeds (D4). The daily refresh (D3) gets there within about a day, or later while builds keep failing. After removing a bad dependency, an Admin presses **Build now**.
- Every session on the repository receives the same secrets unnamed, so an image cannot hand a session a value it would not have received anyway. It can still hand a session code, as above.

**User decision, 2026-12-28:** accepted. Code a setup step leaves in a repository's snapshot runs in later sessions until the next successful build. The behavior stays, and this section records it.

### D7 — The environment's version

An environment's version is the SHA-256 of its setup steps' canonical JSON, stored on every write. Checks are not part of the version: they change the overlay, not the image. A session uses a build only when the versions match, so editing a step switches sessions back to phase 1 until the new build succeeds.

With no setup steps the JSON is `[]`, so a checks-only environment and a repository with no environment share the **clone-only version** `4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945`: saving checks for a repository that has none keeps its clone-only build, and deleting a checks-only environment does too.

### D8 — Retention

A repository keeps the images of its newest successful build and the successful build before it. The older image is the fallback while a newer build is verified. Older images are deleted when a newer build succeeds. A failed or cancelled build leaves no image.

Build records are kept for the repository's last 20 builds, so the dashboard and the API can show history and logs. Retention runs after every build, failed ones included.

Deleting an environment, or saving it with no setup steps, cancels its queued and running builds of setup steps and deletes their images: no session can boot from them. Its clone-only builds stay, since the repository still keeps a snapshot (D12). Once no session or automation has used a repository with no environment for 7 days, its queued builds are cancelled and its images deleted. A build's re-based images (D4) are deleted with its own. Deleting a workspace deletes them with its other sandbox images (ADR104 § Images, Cleanup).

### D9 — Storage and charges

A build's image is at most 10 GB compressed, a cap of its own (`defaultMaxAgentImageBytes`). Until w5/214 (2026-12-10) it was also the imported-image limit, which is now Render's 40 GB of temporary storage per import (ADR104 § Images). It counts toward the workspace's sandbox storage cap (ADR104 D11) as imported images do, and a build that would pass the cap fails with `storage_limit_reached`. A re-based image counts as its build's, whose size it about equals: the agent image's layers and the same layers of its own. Images are not charged, as imported images are not (ADR104 § Images: Render documents no charge for them, and Devin documents none for snapshots). The builder sandbox's compute counts like an agent session's sandbox, a clone-only build's included: about a minute a day per repository in use.

### D10 — Surfaces

Admins (`can_manage`) start builds; members who can start sessions (`can_create`) read them, as they read environments (ADR109 D7). Build now is audited under the target `agent-repo-environment-build`.

- REST: `GET /v1/agent-repo-environments/{owner}/{repo}/builds` (`{ownerId, repo, builds}`), `POST /v1/agent-repo-environments/{owner}/{repo}/builds` (Build now, 202 with the queued build), and `GET /v1/agent-repo-environment-builds/{buildId}`, whose body includes the steps with their redacted output.
- GraphQL: `agentRepoEnvironmentBuilds(ownerId, repo)` (steps omitted in lists), `agentRepoEnvironmentBuild(ownerId, id)`, `buildAgentRepoEnvironment(ownerId, repo)`, and `version` and `latestBuild` on an environment. `sizeBytes` and step `durationMs` are Float, since GraphQL's Int overflows at 2 GB.
- The environments list (REST, GraphQL `agentRepoEnvironments`, MCP `list_agent_repo_environments`) also lists each repository that keeps a snapshot with no environment (D12), with no steps, the clone-only version, its newest build and no `updatedAt`, by name among the others, as Devin lists a repository with no blueprint as Included.
- MCP: `list_agent_repo_environment_builds`, `get_agent_repo_environment_build` and `build_agent_repo_environment`.
- Dashboard: each repository on Agent settings → Repository environments shows its newest build's status and time, its log, and "Build now", with or without setup steps. A repository listed with no environment has no delete; editing it adds one.
- Sessions: `environmentBuildId` on every session read.
- Metrics: `bex_agent_session_boot_seconds{phase,source}` (ADR047 § w22/m1172) labels each boot phase with where the checkout came from, as the driver reports it: `clone`, `snapshot` (a build's image), `disk` (a stopped turn's), `none` (no repository) or `unknown` (a driver from before w22/m1216).

### D11 — Security review of the build path

Builds add two triggers, an environment save and a daily schedule, to the commit Job that the user Suspend verb already reaches. That Job mounts the node's `containerd.sock` (node-root equivalent, ADR104 D4). ADR104 D4's constraints, applied to builds:

- **A build principal can only clone.** The builder is labelled with its build id where a session's id would be, and with a `bex-agent/build-<id>` branch that is never pushed. The git proxy refuses every receive-pack and pull-request request from a build id before admitting it. The credential mint accepts a build only while it is `building`, only from its builder Pod (name and UID), and only for its own repository and build branch. It then mints a GitHub token limited to that one repository with `contents` and `metadata` read. The egress grant admits the running builder, so a workspace's network tier applies to setup as in phase 1. Its Cilium egress policy has the session policy's shape in the `build` phase, with no model endpoint and no model proxy hop; the `bex-api-session-egress` admission policy admits a `build` policy only in that shape (checked against every session and build posture on a throwaway cluster, 2026-11-14).
- **Nothing caller-chosen reaches the Job.** bex-api calls OpenSandbox's pause on a sandbox id it created; the controller derives the Job's image, mounts and arguments from its own flags and the sandbox's pod. A build request carries a repository name and nothing else.
- **Rate limits:** one running build per repository, two per workspace, and 12 starts per repository in 24 hours (D3). Builds and sessions share the workspace's live agent sandbox count, so builds cannot add sandboxes beyond a plan's limit.
- **Size and time:** a 3-hour build limit (D5), the commit Job's existing timeout, the 10 GB image cap, and the workspace storage cap (D9).
- **No privileged Pod left behind:** a build that fails after its pause still terminates its builder. The controller's commit Job carries its own TTL and is confined to `opensandbox-snapshot` (ADR042 D5). The build sweeper fails a build whose worker stopped heartbeating, or one past 3 h 45 m, and terminates its builder. A build's image is deleted from the registry no sooner than 24 hours after retention or an environment delete marks it, so a session that already resolved it, or a sandbox rescheduled onto another node, can still pull it. Builds are claimed under a row lock, so two bex-api replicas never run the same build.
- **Untrusted code in the builder:** setup steps are tenant code running in the tenant's own gVisor sandbox with the session's egress tier, as in phase 1. The image they produce boots only that workspace's sessions, from that workspace's registry namespace, with the namespace's read-only pull secret (ADR104 § Images).

Residual risk: a build makes the commit Job run more often, and a compromised controller remains node-root, as for every pause (ADR042, ADR104 D4). The security review lineage tracks it (docs/AGENTS.md).

### D12 — Every repository in use keeps a snapshot

A repository keeps a snapshot when it has an environment, when a session of the workspace was active on it in the last 7 days, or when an enabled automation of the workspace names it. The daily refresh, `first_use` and Build now build these repositories and no others. A repository that leaves the set keeps nothing (D8). Its next session brings it back, and since it built before, the daily refresh builds it rather than `first_use`. Repositories are named lower-cased, as a session records them (`agentsession.NormalizeRepository`).

Devin builds the repositories an organization added, which bex has no list of; the repositories its sessions and automations use are the closest one. The 7 days bound the cost: a repository nobody used in a week would cost a build a day for no session.

## Consequences

- A repository with setup steps starts each session from an image with its dependencies installed: no setup wait once a build succeeded.
- ADR109 D2's divergence from Devin is closed. Phase 1 remains the fallback whenever no matching build exists.
- Builds use sandbox compute and registry storage that phase 1 did not; the storage cap and rate limits bound both.
- Every session on a repository used in the last week boots from a snapshot once its first build succeeds, through agent image changes, and only fetches the commits since the build (w22/m1216).

## Not adopted

- Pinning a build (Devin's pin) and multi-repository builds.
- Organization-wide blueprints and `post-build` (ADR109 Not adopted).
- Re-basing a build of setup steps onto a newer agent image (D4): a step may have changed the agent image's own files.
- A snapshot of a repository no session or automation used in 7 days with no environment (D12).
