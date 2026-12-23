# w38 · m1064 — A sandbox whose save fails keeps its files and leaves no frozen container behind

**Worker:** worker38 **Goal:** when saving a sandbox's disk times out, fails or is cancelled, the user's files survive and the Pod goes away by itself. **Status:** todo

**Priority: high, because files are lost today.** When a save fails after the sandbox is frozen, everything written since the last good save is deleted with the Pod. It happened to two agent sessions on 2026-12-22.

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Reproduce a cancelled and a timed-out save, and keep the save Job's own log | 1h | — |
| [t002](t002.md) | Decide what happens to the files when a save fails, and amend ADR042 | 45m | t001 |
| [t003](t003.md) | The controller never leaves a frozen container behind | 1h30m | t002 |
| [t004](t004.md) | The committer cleans up a container an earlier attempt froze | 45m | t002 |
| [t005](t005.md) | A session's next message keeps its files when the save runs out of time | 1h15m | t003, t004 |
| [t006](t006.md) | A repository build whose image cannot be saved in time does not retry for hours | 45m | t001 |
| [t007](t007.md) | An alert for a sandbox Pod that outlives its deletion | 30m | t003 |
| [t008](t008.md) | Production check in `bex-canary` | 45m | t003, t004, t005, t006, t007 |
| [t009](t009.md) | Render and Devin parity | 30m | t008 |
| [t010](t010.md) | Simplify | 15m | t009 |
| [t011](t011.md) | Test coverage | 30m | t009 |
| [t012](t012.md) | Closeout | 10m | t010, t011 |

Total: **12 tasks, ~8h40m**.

## Definition of done

1. On a local cluster, a save forced past its timeout, a sandbox deleted during its save and one deleted between two attempts each leave no paused container and no Pod after 1 minute, and the next turn starts in its normal time.
2. After a failed save, the files written since the last good save are still there for the next turn or the next resume. If they cannot be kept, the user is told.
3. On production, a sandbox deleted during its save in `bex-canary` is gone within 1 minute in 5 of 5 runs, and an alert covers a Pod that outlives its deletion by 10 minutes.
4. ADR042 § D5 says what happens to the files in each failure.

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
- **Goal linkage:** cloud coding agents ([ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md)) and sandboxes ([ADR042](../../../docs/ADR042-sandbox-cluster-substrate.md), [ADR104](../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** a failed save costs a short wait, not the user's work, and no Pod holds capacity for hours.
- **Why now:** the loss is silent, and every suspend of a sandbox takes this path. w3-routine/m807 made saves run in the background, after the user is told the sandbox is suspended.
- **Render parity included (t009):** the sandbox's status and the session's timeline change after a failed save.
