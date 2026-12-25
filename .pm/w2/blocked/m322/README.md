# w2 · m322 — Idle-suspended sandboxes keep their memory and running processes, as on Render

**Worker:** worker2 **Goal:** when a sandbox idle-suspends (w2/m278), its memory, running processes and `/tmp` survive alongside its filesystem, and the next exec resumes them where they stopped, as Render's runtime snapshot does. A customer's dev server or REPL is still running after the resume. **Status:** blocked — t001 done: upstream gVisor/containerd cannot checkpoint a Kubernetes pod yet; the user decides whether bex carries a patched runsc shim or waits for upstream

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| t001 | Feasibility on the production substrate: checkpoint and restore a gVisor sandbox pod — **DONE** (no upstream route; only a patched shim) | 2h | — |
| t002 | Design record: where memory images live, how resume restores them, failure fallback | 45m | t001 |
| t003 | Idle suspension takes a runtime checkpoint, and resume restores it | 2h | t002 |
| t004 | ADR018/ADR042 record the result; the temporary difference left by w2/m278 closes | 20m | t003 |
| t005 | Production walk: a process started before the suspension is still running after the exec resumes it | 30m | t004 |
| t006 | Render parity | 20m | t005 |
| t007 | Simplify | 15m | t006 |
| t008 | Test coverage | 30m | t007 |
| t009 | Closeout | 10m | t008 |

## Definition of done

- On production, a sandbox runs a background process that holds state in memory (e.g. a counter in a long-running process) and is left idle past its timeout. It goes `suspended`, and `bex sandboxes exec` resumes it. The process is still running with its in-memory state intact, and `/tmp` and the filesystem are unchanged.
- A failed restore falls back to the filesystem-only resume of w2/m278 rather than losing the sandbox, and says so in the sandbox's events.
- ADR018's sandbox idle row no longer lists the memory/process difference, and ADR042 D5 records the mechanism.
- **If t001 shows the substrate cannot checkpoint gVisor pods** on any route that the platform can carry, stop and bring the evidence back to the user. Do not ship a partial mechanism.

## Source + Goal linkage

- **Source:** `/unblock w2` 2026-11-11, user decision D1=A on w2/m278 ("投入做内存快照"). w2/m278 shipped filesystem-preserving idle suspension, and memory/processes/`/tmp` are lost on suspend.
- **Render:** an idle sandbox "resumes when your agent sends its next command, with its files, memory, and running processes intact". The default runtime snapshot "saves memory and running processes" ([Render Sandboxes](https://render.com/sandboxes), [creating & configuring](https://render.com/docs/sandboxes-creating), [snapshots](https://render.com/docs/sandboxes-snapshots), fetched 2026-11-11).
- **bex today:** ADR042 D5. The OpenSandbox k8s BatchSandbox pause commits the rootfs to an OCI image in a confined `opensandbox-snapshot` Job, and resume recreates the pod from it. Memory hibernation was a "watch item" (containerd checkpoint/restore / CRIU; for gVisor, `runsc checkpoint`/`restore`).
- **Goal linkage:** ADR047 cloud coding-agent sessions and ADR008 parity. Agents rely on long-lived processes (dev servers, language servers) between turns.
- **Expected outcome:** suspending an idle sandbox no longer kills a customer's running processes, so idle suspension stops being a reason to set `--idle-timeout 0` (which keeps billing).
- **Why now:** w2/m278 turned idle suspension on by default (900 s), so every customer sandbox now loses its processes after 15 idle minutes. w32/m285 (`--kind runtime` snapshots, Render's default) also waits on this mechanism.
- **Render parity included:** sandbox behavior on REST/GraphQL/MCP/CLI.

## Blocked: carry a patched gVisor shim, or wait for upstream (2026-11-11, `/loopx w2`)

- **What the customer sees today:**
  - A sandbox idle for 15 minutes suspends.
  - On the next exec its files are back, but a dev server or REPL it was running is gone, and the agent must restart it.
  - On Render the same process is still running.
- **Why the worker cannot continue alone:** t001 found no upstream route (ADR042 D5). Kubernetes reaches gVisor only through `containerd-shim-runsc-v1`, which does not implement checkpoint. The fix upstream, [gvisor#14760](https://github.com/google/gvisor/pull/14760), has been open since 2026-09-15.
- **Decision needed (user):**

  | Option | What it takes | Ongoing cost |
  | --- | --- | --- |
  | **(A, recommended: reaches Render's behavior soonest)** Carry a bex-built runsc shim with gvisor#14760 applied, on the sandbox node image | First prove it on a disposable gVisor kind cluster. Then bake it into the sandbox nodes, wire pause to checkpoint and resume to restore, and fall back to the files-only resume on failure. | Rebuild the patched shim on every gVisor upgrade. Keep every gVisor build that wrote a live checkpoint installed (up to 30 days of resumable sandboxes). Pin sandbox nodes to one CPU type, because restore checks CPU features. |
  | (B) Wait for upstream | Watch gvisor#14760 (and containerd#12280) monthly. Adopt the release that ships it. | None until then. The temporary ADR018 difference stays, and customers keep losing processes on idle suspend. |

- **After the answer:**
  - (A): the worker rewrites t002–t003 around the patched shim, starts with the disposable-cluster proof, and only then touches the sandbox node image.
  - (B): the worker records a dated watch (next check 2026-12-11) and parks m322 on it.
- **Unblock:** `/unblock w2`.

## Watch check and refreshed decision (2026-12-25)

- **Source:** verified finding, not a user decision. It comes from `/pm-brainstorm one aspect of render parity for w2` (2026-12-24, item 1). An independent agent re-checked it on 2026-12-25 at `origin/main` `d7740559dd` and upstream master `88a10c9fe5`, and `/pmx to w2` recorded it here. The 2026-12-11 watch check (B) promised was never made; this is it.
- **Upstream, as of 2026-12-25:**
  - [gvisor/gvisor#14760](https://github.com/gvisor/gvisor/pull/14760) was closed by its author on 2026-12-12 without a merge or a comment. No successor PR or equivalent commit is on master. The upstream tracker is [gvisor#11810](https://github.com/gvisor/gvisor/issues/11810) ("Support checkpoint in the containerd-shim"), still open.
  - On master, `runscService.Checkpoint` still returns `errdefs.ErrNotImplemented` (`pkg/shim/v1/runsc/service.go:559`). `Create` ignores `CreateTaskRequest.Checkpoint`. `Restore` (`:566`) takes gVisor's `extension.RestoreRequest`, and no ttrpc service exposes it, so neither CRI nor the kubelet reaches it.
  - [containerd#12280](https://github.com/containerd/containerd/issues/12280) is a feature request, not a PR: open, marked stale on 2026-08-13. CRI's `CheckpointContainer` already calls the shim's `task.Checkpoint`, and that is the call that fails. ADR042 D5 (lines 283–294) and [t001](done/t001.md) still call #14760 open and say CRI is unimplemented for runsc; t004 corrects both.
  - [gvisor/gvisor#17998](https://github.com/gvisor/gvisor/issues/17998) has been open since 2026-11-26 with no reply. It shows a CRI restore of a container-scoped checkpoint failing once the replacement pod's sandbox has started (`runsc/boot/controller.go:655`). gVisor checkpoints a whole sandbox, so the restore has to happen when the replacement pod's sandbox starts, not when its container is created.
  - A third-party fork, `eaucoin/gvisor`, carries #14760 and an unsubmitted commit, "pkg/shim/v1: implement the containerd task service's Checkpoint" (`229141e7c870`). This is the only public code for the checkpoint leg.
- **bex today:** bex builds, digest-pins and probes its own `containerd-shim-runsc-v1` from `bex-co/gvisor`.
  - The sandbox pool has run `release-20261102.0-bex.1` since 2026-12-25 (`infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml:274`, shim checked at `:312`). It rolled with 0 sandboxes ended (w9-routine/m1116 t003).
  - Four CI probes guard each build: `sandbox-runsc-{pty,sfs,docker,tmp}.yml`.
  - No bex patch has touched shim source yet. Every earlier patch is in the sentry, devpts or gofer.
- **What this changes:**
  - **(B) wait for upstream** has nothing to wait for. Its PR is closed and nobody is working on the tracker.
  - **(A) carry a bex shim patch** is the only route to Render's behavior. It costs more than the 2026-11-11 table said. It ports the abandoned #14760 past task v3 (#17887) and 26 later shim commits, implements `Checkpoint` (possibly from `229141e7c870`), and restores when the pod sandbox starts.
  - The release pipeline for a bex-built shim is already paid. Two costs are not: keeping every gVisor build that wrote a live checkpoint installed for 30 days (the pool installs one archive into `/usr/local/bin`), and pinning sandbox nodes to one CPU type (`sandbox-pool.yaml:16-19` plans to go back from cpx42 to cx43).
  - **Alternative to weigh in t002:** a node agent could checkpoint through runsc's existing hibernate server (`gvisor.task.TaskService`, behind `enable_hibernate_server`) without a shim change. The restore leg would still need the sandbox-start restore.
  - The production roll is no longer a separate gate: the pool rolled a new build on 2026-12-25.
- **Recommendation (the proposal's, not a user decision):** (A). The basis is ADR008 Render parity first, and the AGENTS.md rule that parity work is not parked on an optional decision. With (B) empty, (A) is the parity-sufficient choice. The DoD still says to bring the evidence back before a partial mechanism ships, so this milestone stays parked on the user's answer.
- **Remaining gate:** the user chooses (A), or declines memory survival until upstream ships it. Declining would make the idle-suspend difference a divergence that needs sign-off in ADR018. Use `/unblock w2`.
- **If (A), the worker replaces t002–t003 with:**

  | id | title | est | depends_on |
  | --- | --- | --- | --- |
  | t002 | Design record (ADR042 D5): checkpoint the whole sandbox; the bex shim restores it from an annotated checkpoint image when the replacement pod's sandbox starts; image storage, CPU pinning, 30-day build retention, fallback; the hibernate-server alternative weighed | 1h | t001 |
  | t003a | In `bex-co/gvisor`, implement the shim's `Checkpoint` and the sandbox-start restore, and release a new `-bex.N`. Add a checkpoint probe like `scripts/sandbox-runsc-docker-check.sh`: a process holding a counter in memory keeps it across checkpoint and restore | 3h | t002 |
  | t003b | Idle suspension takes the runtime checkpoint and resume restores it. A failed restore falls back to w2/m278's filesystem-only resume and records a sandbox event | 2h | t003a |
