# w33 · m956 — Exposed sandbox ports follow Render's lifecycle rules

**Worker:** worker33 **Goal:** an exposed port behaves across suspend, resume, snapshot restore, termination and idle time as Render documents. **Status:** blocked (pin must carry `5cce7315d4`, then t005's production replay and t009; t001–t004 and t006–t008 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Suspend keeps a sandbox's ports, and changes made while suspended apply on resume — **DONE** | 45m | w22/m939/t002 |
| [t002](done/t002.md) | A sandbox restored from a snapshot starts without the source's ports — **DONE** | 30m | w22/m939/t002 |
| [t003](done/t003.md) | Terminating a sandbox removes its routes — **DONE** | 30m | w22/m939/t002 |
| [t004](done/t004.md) | Port traffic never resets the idle timer or wakes a sandbox — **DONE** | 30m | w22/m937/t002 |
| [t005](t005.md) | Replay on production the lifecycle lines no other walk covers | 30m | t001, t002, t003, t004, w22/m939/t003 |
| [t006](done/t006.md) | Render parity — **DONE** | 15m | t001, t002, t003, t004 |
| [t007](done/t007.md) | Simplify — **DONE** | 10m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t005, t007, t008 |

Nine tasks, 230m (3h50m).

## Definition of done

On production, in `bex-canary`, with disposable sandboxes, over REST and the public URL (narrowed 2026-12-10, see § Triage):

- An expose and a hide made while a sandbox is suspended take effect on resume: the exposed port serves and the hidden one answers 404.
- A sandbox restored from a snapshot with `exposedPorts` listed has exactly those ports, and its source keeps its own.
- A sandbox receiving only port traffic is suspended at its idle timeout, and its URL then answers 503 without resuming it.

The rest of the original definition of done has owners: a suspended sandbox's 503, that a request leaves it suspended, and the resume are w9/153's production walk; a restore without ports and the URL after a terminate are w22/m939 t006's; the rules themselves are tested here and in w22/m939 (t001–t004).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (Render Sandbox exposed ports), item 3, 2026-12-10, verified the same day.
  - [sandboxes-creating](https://render.com/docs/sandboxes-creating) § Considerations for exposed ports (read 2026-12-10): requests "do not reset the sandbox's idle timeout or resume a suspended sandbox"; "Requests to any URL of a suspended sandbox receive a 503 response"; restoring from a snapshot "does _not_ preserve the source sandbox's exposed ports"; "A suspended sandbox _does_ preserve its exposed ports on resume". Its idle-timeout section adds that "requests to an exposed port do not keep a sandbox active".
  - [sandboxes-snapshots](https://render.com/docs/sandboxes-snapshots): "Exposed ports: Not preserved." SDK `ports.expose`: "If the specified sandbox is currently suspended, this change takes effect when the sandbox resumes."
  - bex's idle sweeper counts bex-api's brokered exec and file activity only (`lego/backend/internal/sandbox/idle.go`, [ADR014](../../../../docs/ADR014-sandboxes.md)), so port traffic should not count; this milestone pins it.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a sandbox URL behaves predictably through the sandbox's whole life, as on Render.
- **Why now:** without it, sandbox URLs (w22/m937 and w22/m939; this milestone's siblings m954 and m955 were dropped as their duplicates) break or survive in the wrong places as soon as a sandbox suspends, restores or ends.
- **Render parity:** included, because each rule is visible on REST, GraphQL, MCP and through the SDK.

## Triage 2026-12-10 (w33 `/loopx` worker)

Checked task by task on `main` at `1c63a79a21` against w22's sandbox-ports items. The behavior was already built: w22/m939 t002's Core (`lego/backend/internal/sandbox/exposed_ports.go`) keeps the exposed set through suspend and resume, takes an expose and a hide on a suspended sandbox, gives a restore none of its source's ports, and drops the set on every termination path, and w22/m937's resolve (`ports.go`) never touches activity and never resumes. ADR018's ports row and ADR104 § Ports and public URLs already record each rule as matched (w22/m939 t007). The original `depends_on` named `w33/m955/t008`, gone since m955 was dropped as a duplicate of w22/m939 (`1c63a79a21`), and now name the w22 tasks that shipped the code.

What no item held, kept here:

- **Tests.** The acceptance criteria of t001 (a hide while suspended), t002 (a restore that lists ports) and t003 (a group delete) had no test. `TestPortChangesWhileSuspendedApplyOnResume`, `TestARestoreExposesOnlyThePortsItLists` and `TestDeleteGroupEndsItsSandboxesPorts` add them, each shown to fail with its behavior reverted.
- **Three production lines** (t005): the changes made while suspended, the restore that lists ports, and an idle timeout under port traffic alone. w22/m939 t006 and w9/153 walk the rest. Production's pin `58b9a011d998` does not carry `5cce7315d4` yet, so t005 waits for it and needs nothing from the user.
