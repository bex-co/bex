# w38 · m1064 — A sandbox whose save fails keeps its files and leaves no frozen container behind

**Worker:** worker38 **Goal:** when saving a sandbox's disk times out, fails or is cancelled, the user's files survive and the Pod goes away by itself. **Status:** done

**Priority: high, because files are lost today.** When a save fails after the sandbox is frozen, everything written since the last good save is deleted with the Pod. It happened to two agent sessions on 2026-12-22.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce a cancelled and a timed-out save, and keep the save Job's own log — **DONE** | 1h | — |
| [t002](done/t002.md) | Decide what happens to the files when a save fails, and amend ADR042 — **DONE** | 45m | t001 |
| [t003](done/t003.md) | The controller never leaves a frozen container behind — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The committer cleans up a container an earlier attempt froze — **DONE** | 45m | t002 |
| [t005](done/t005.md) | A session's next message keeps its files when the save runs out of time — **DONE** | 1h15m | t003, t004 |
| [t006](done/t006.md) | A repository build whose image cannot be saved in time does not retry for hours — **DONE** | 45m | t001 |
| [t007](done/t007.md) | An alert for a sandbox Pod that outlives its deletion — **DONE** | 30m | t003 |
| [t008](done/t008.md) | Production check in `bex-canary` — **DONE** | 45m | t003, t004, t005, t006, t007 |
| [t009](done/t009.md) | Render and Devin parity — **DONE** | 30m | t008 |
| [t010](done/t010.md) | Simplify — **DONE** | 15m | t009 |
| [t011](done/t011.md) | Test coverage — **DONE** | 30m | t009 |
| [t012](done/t012.md) | Closeout — **DONE** | 10m | t010, t011 |

Total: **12 tasks, ~8h40m**.

## Definition of done

1. On a local cluster, a save forced past its timeout, a sandbox deleted during its save and one deleted between two attempts each leave no paused container and no Pod after 1 minute, and the next turn starts in its normal time.
2. After a failed save, the files written since the last good save are still there for the next turn or the next resume. If they cannot be kept, the user is told.
3. On production, a sandbox deleted during its save in `bex-canary` is gone within 1 minute in 5 of 5 runs, and an alert covers a Pod that outlives its deletion by 10 minutes.
4. ADR042 § D5 says what happens to the files in each failure.

## Shipped in `de865c595a` (2026-12-24)

**What happens now.** A save that fails thaws the container and the sandbox reads `running` again in the same Pod. Only a deleted sandbox's container is ended, and the controller waits for that. A session's save is tried again for up to 22 minutes; a message never replaces a sandbox that holds the only copy of the work. The table is in [ADR042 § D5, "When a save fails"](../../../../docs/ADR042-sandbox-cluster-substrate.md), the session's rules in ADR047 D12.

**Rechecked against the code first.** URL wake, lifecycle events and group credentials (w8-routine/m990, w8-routine/m992, w8-routine/m989) changed nothing here: a resume waits for a save as before, and a failed one completes it on the old Pod.

**Found on production, read-only, 2026-12-24.**

- A Pod was stuck again, in a workspace of bex's own: a repository builder deleted at 12:05:15Z, still there at 01:27Z. Its save had **succeeded**. bex-api deletes a builder as soon as its image is in the registry, seconds before the commit Job's last step ends the container, and the deletion stopped that step midway. This third path is the likeliest cause of 2026-12-22 as well, but that Pod's logs do not prove it. The builder's image is saved, so the Pod holds nobody's unsaved work. It was left alone: this item may touch only its own sandboxes. The new controller cannot clear it, since its `SandboxSnapshot` is gone, and `SandboxPodOutlivesDeletion` will fire for it with the way to clear it.
- 33 more builds failed to save, all at the 10-minute limit. Builds that succeeded saved 2.4 to 3.2 GB, and 6.1 GB in 9 min 42 s to 9 min 45 s.

**Proof on a local cluster of our own** (real API server, Job controller, garbage collector, containerd 2.3.1, gVisor 20260622.0 and nerdctl 2.4.3; a small script stood in for the kubelet, because this host's inotify limit leaves no room for one):

| Case | Before | After |
| --- | --- | --- |
| a save past its limit | sandbox `Failed`, file lost | `running` 21 to 22 s after the freeze at a 20 s limit, same checksum; suspended again, saved and resumed with the same checksum |
| a resume asked for during a save that fails | not run | `running`, file there |
| deleted during its save | Pod gone in 3 s | Pod gone in 2 to 4 s |
| deleted between two attempts | Pod still there after 60 s, container paused | gone in 3 s |
| deleted as its image lands | Pod still there after 60 s, container paused | gone in 2 s |

"No Pod after 1 minute" in the definition of done holds for a deleted sandbox. After a save that ran out of time the Pod stays on purpose, running: it is where the files are.

**How the roll treats sandboxes** (the controller and committer images change; no sandbox Pod is touched). Rolled locally from the old controller to the new one with one of each:

- **Running:** nothing happens to it.
- **Paused:** nothing happens to it; it resumed with its file.
- **Being saved:** its commit Job goes on under the old committer and the old 10-minute limit, and the new controller takes up the result; it resumed with its file. If that one Job runs out of time, the old committer still ends the container, so those files are lost as they were before, once, and the sandbox now says so. Jobs started after the roll follow the new rules.
- The lifecycle server is one replica: its new image makes sandbox calls answer 503 for its restart, as on any deploy that rebuilds it.

**Left for production** (needs the deploy): w38/m1064/t001's log in Loki, w38/m1064/t006's measured time of the largest image (10 GB, limit 20 min; the last 10 GiB save took 9 min 12 s, 3 min 41 s of it a second commit that no longer happens), and w38/m1064/t008. `/simplify` ran over the change and the tests cover every row of the table; w38/m1064/t010 and w38/m1064/t011 close after w38/m1064/t009.

## Unblocked 2026-12-25 (verified evidence, not a user decision)

The pin `46118435a76a` (2026-12-25T07:51Z) carries `de865c595a`. The controller has run its new image since 07:54Z, the lifecycle server since 07:55Z and bex-api since 07:57Z, each at the pinned digest. Next: w38/m1064/t008 to w38/m1064/t012 on disposable sandboxes in `bex-canary`, at most $1, each deleted within 2 hours.

**Production resources of this walk**, all in `bex-canary`:

| sandbox | plan | created to terminated (2026-12-25, UTC) | used for |
| --- | --- | --- | --- |
| `sbx-dcn2fbui05ec73bu0jp0` (disposable) | `1c-2g` | 08:22:07 to 08:29:59 | suspend and resume, then deleted during its second save |
| `sbx-dcn2h7ui05ec73bu0k2g` (disposable) | `1c-2g` | 08:26:07 to 08:26:43 | deleted during its save |
| `sbx-dcn2h9ui05ec73bu0k4g` (disposable) | `1c-2g` | 08:26:15 to 08:27:12 | deleted during its save |
| `sbx-dcn2hbvp6kks7399hvc0` (disposable) | `1c-2g` | 08:26:23 to 08:28:10 | deleted during its save |
| `sbx-dcn2hdmi05ec73bu0k70` (disposable) | `1c-2g` | 08:26:30 to 08:29:21 | deleted as its image landed |
| `sbx-dcn2j6ei05ec73bu0kl0` (disposable) | `1c-2g` | 08:30:17 to 08:42:00 | a 10 GiB save |

All six read `terminated`, and their Pods, save Jobs and `SandboxSnapshot`s are gone. 26 minutes in all, at most $0.05 at list price ($0.0133 per GiB-hour of memory, $0.084 per CPU-hour with the CPU counted as fully used). No API key was made, and the QA session was signed out.

## Production check (2026-12-25, pin `46118435a76a`)

**No harm found since the roll, on little traffic.** No save ran from the roll at 07:54Z until this walk began at 08:22Z, and at 08:19Z production had no sandbox Pod. bex-api logged no failed or held save up to 08:42Z, no sandbox Pod in any workspace was past its deletion, and neither new alert was firing.

**Deleted during its save: 5 of 5 Pods gone within 8 seconds**, each with 1 to 1.5 GB of new files:

| The delete came | The Pod was gone after |
| --- | --- |
| 1 s after the suspend request, still `suspending` | 7.2 s |
| 15 s after, during the commit | 7.2 s |
| 25 s after, during the second save of a resumed sandbox | 7.1 s |
| 42 s after, during the push | 7.5 s |
| as the image landed | 2.2 s |

The sixth sandbox was deleted while it ran: gone after 2.2 s.

**Files.** 1.5 GiB: `suspended` in 3.5 s, saved in 61 s, `running` 2.8 s after the resume, same SHA-256. 10 GiB: `suspended` in 2.8 s, `running` 3.7 s after the resume, same SHA-256.

**The 10 GiB save took 8 min 37 s of its 20 minutes.** Its log, read in Loki after the Job was gone, says where: the commit 3 min 31 s; two pushes of 2 min 6 s and 2 min 12 s that each ended on the registry's late answer; 40 s of waiting between them; and a third push of 2 s that found everything there. One commit, where the old committer made two. The data was one incompressible file. A builder image of many small files is slower: 6.1 GB took 9 min 45 s under the old committer, which puts 10 GB at about 16 minutes, by calculation. No repository build had been saved between the roll and this walk.

**Found and fixed: a slow push flooded the log.** Those two failed pushes printed 31,000 lines of progress bars (4.6 MB), because a failed push prints its output. The committer now pushes with `--quiet`. Shown by a test and by nerdctl 2.4.3's own flag, not yet by a production save.

**The stuck builder Pod of 2026-12-24 is gone, and nobody cleared it by hand here.** `SandboxPodOutlivesDeletion` was pending at 02:44Z and firing at 02:45Z, as soon as its metric was collected. In the same minute the Pod left with its node, `bex-sandbox-2rntg-bpsxw`, which a new one had replaced. Whether the alert's notification went out was not checked.

**What was not shown on production:** a save that fails or times out, which this item forbids forcing there. That row rests on the local cluster's runs and the tests.

**Parity.** Read in the code, since no failed save may be forced on production. REST, GraphQL, MCP, the CLI and the dashboard take a sandbox's status from the same record, so all read `running` after a failed save, and a refusal for a lost one carries the same sentence everywhere. The timeline exists only on GraphQL, for the dashboard, as Render has it; it reads Resumed, by bex. A session's held message is an ordinary failed turn with its reason, on every surface. Neither Render nor Devin documents a failed save (ADR042 § D5), so there is no drift to file.

**Tests.** 15 parts of the fix were undone one at a time (8 in the controller, 2 in the committer, 5 in bex-api), and each made at least one test fail.

## What is known (production, read-only, 2026-12-23)

**Files can be lost, and were.**

- On 2026-12-22 at 15:54Z, bex-api logged "the disk was not kept … reason=save_failed" for two agent sessions. A session's disk is saved only when its checkout holds undelivered work.
- The code does this on purpose. bex-api ends a sandbox whose save failed after the pause (`RetainAgentSessionSandbox`, `lego/backend/internal/sandbox/agent_build.go`), and the controller deletes the Pod of a sandbox whose background save failed (`failBackgroundPause`, `controller-fast-pause.patch`). A `/v1/sandboxes` suspend takes the second path, so a customer's sandbox can lose files the same way.
- The last good save is not touched.

**Nobody is stuck now.** At 22:33Z production had 0 sandbox Pods, so none was stuck. There were 79 over the previous 24 hours. Every sandbox Pod and every save from 2026-12-22 to 2026-12-23 was in bex's own workspaces, so no customer's save failed in that time. The controller's logs before 2026-12-21 are gone, so earlier saves were not checked.

**The stuck Pod of 2026-12-22 was a cancelled save, not a timed-out one.**

- The save started at 15:49:16Z. bex-api gave up at its own 5-minute limit, half the save Job's 10, and deleted the sandbox at 15:54:16Z. That is also the 5 minutes the next turn waited.
- The Pod stayed until 21:38Z, 5 h 44 min later. A second sandbox, cancelled in the same second, was gone within a minute.
- Both saves were on their second attempt: a second Job Pod appeared about 3 minutes in.
- On 2026-12-23, 21 saves ran past the Job's 10 minutes and 1 ran out of retries. All 22 were repository builds, and their Pods were gone within about a minute.

**Two gaps can each leave the container frozen.** Both were reproduced with throwaway tests on the pinned upstream commit plus bex's patches:

1. Deleting a sandbox during its save starts no `stop` Job. Deleting it just after a failed save also deletes the `stop` Job that the failure had started. gVisor refuses to signal a paused container, so the Pod then cannot end.
2. A second save attempt that is told to stop before its own pause step leaves the container that the first attempt froze.

**Not known:** which of the two gaps held the Pod of 2026-12-22, and why those saves were slow. The save Job's log is not collected (t001).

**If a Pod is stuck before this ships:** run the committer's `stop` command for that Pod's containers in `opensandbox-snapshot`, on the Pod's node. It thaws and kills the container, so the Pod's unsaved files go with it. Force-deleting the Pod does not end the container.

## Source + Goal linkage

- **Source:** a stuck sandbox Pod in `bex-canary` on 2026-12-22, and the read-only investigation of 2026-12-23 above.
- **Goal linkage:** cloud coding agents ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)) and sandboxes ([ADR042](../../../../docs/ADR042-sandbox-cluster-substrate.md), [ADR104](../../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** a failed save costs a short wait, not the user's work, and no Pod holds capacity for hours.
- **Why now:** the loss is silent, and every suspend of a sandbox takes this path. w3-routine/m807 made saves run in the background, after the user is told the sandbox is suspended.
- **Render parity included (t009):** the sandbox's status and the session's timeline change after a failed save.
