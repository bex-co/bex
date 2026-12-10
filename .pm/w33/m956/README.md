# w33 · m956 — Exposed sandbox ports follow Render's lifecycle rules

**Worker:** worker33 **Goal:** an exposed port behaves across suspend, resume, snapshot restore, termination and idle time as Render documents. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Suspend keeps a sandbox's ports, and changes made while suspended apply on resume | 45m | w33/m955/t008 |
| [t002](t002.md) | A sandbox restored from a snapshot starts without the source's ports | 30m | w33/m955/t008 |
| [t003](t003.md) | Terminating a sandbox removes its routes | 30m | w33/m955/t008 |
| [t004](t004.md) | Port traffic never resets the idle timer or wakes a sandbox | 30m | w33/m955/t008 |
| [t005](t005.md) | Replay each rule on production | 30m | t001, t002, t003, t004 |
| [t006](t006.md) | Render parity | 15m | t005 |
| [t007](t007.md) | Simplify | 10m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Nine tasks, 230m (3h50m).

## Definition of done

On production, in `bex-canary`, with disposable sandboxes, on REST, GraphQL, MCP and the Render SDK:

- A suspended sandbox keeps its `exposedPorts`, its URLs answer `503`, and after resume they serve again. A port exposed or hidden while it was suspended takes effect on resume.
- A sandbox created from a snapshot has no exposed ports unless its create lists `exposedPorts`, and then has exactly those.
- After termination, the sandbox's URLs no longer reach anything.
- Requests to an exposed port neither reset the idle timer nor resume a suspended sandbox: a sandbox receiving only port traffic is suspended at its idle timeout.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (Render Sandbox exposed ports), item 3, 2026-12-10, verified the same day.
  - [sandboxes-creating](https://render.com/docs/sandboxes-creating) § Considerations for exposed ports (read 2026-12-10): requests "do not reset the sandbox's idle timeout or resume a suspended sandbox"; "Requests to any URL of a suspended sandbox receive a 503 response"; restoring from a snapshot "does _not_ preserve the source sandbox's exposed ports"; "A suspended sandbox _does_ preserve its exposed ports on resume". Its idle-timeout section adds that "requests to an exposed port do not keep a sandbox active".
  - [sandboxes-snapshots](https://render.com/docs/sandboxes-snapshots): "Exposed ports: Not preserved." SDK `ports.expose`: "If the specified sandbox is currently suspended, this change takes effect when the sandbox resumes."
  - bex's idle sweeper counts bex-api's brokered exec and file activity only (`lego/backend/internal/sandbox/idle.go`, [ADR014](../../../docs/ADR014-sandboxes.md)), so port traffic should not count; this milestone pins it.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a sandbox URL behaves predictably through the sandbox's whole life, as on Render.
- **Why now:** without it, m955's URLs break or survive in the wrong places as soon as a sandbox suspends, restores or ends.
- **Render parity:** included, because each rule is visible on REST, GraphQL, MCP and through the SDK.
