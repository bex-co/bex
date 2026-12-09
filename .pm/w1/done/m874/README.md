# w1 · m874 — Make sandbox lifecycle, snapshot, and command events inspectable

**Worker:** worker1
**Goal:** Help members trace a sandbox's lifecycle, snapshots, and commands directly from its Events drawer.
**Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [`t001`](done/t001.md) | Supply sandbox lifecycle event facts — **DONE** | 2h | — |
| [`t002`](done/t002.md) | Expand lifecycle and snapshot events into detail cards — **DONE** | 1h30m | `t001` |
| [`t003`](done/t003.md) | Unify sandbox timeline rows and the loading frame — **DONE** | 1h30m | `t001`, `t002` |
| [`t004`](done/t004.md) | Highlight Bash commands in execution cards — **DONE** | 1h | `t002` |
| [`t005`](done/t005.md) | Verify Render parity across the sandbox Events surfaces — **DONE** | 45m | `t003`, `t004` |
| [`t006`](done/t006.md) | Simplify — **DONE** | 20m | `t005` |
| [`t007`](done/t007.md) | Test coverage — **DONE** | 35m | `t005` |
| [`t008`](done/t008.md) | Closeout — **DONE** | 15m | `t006`, `t007` |

## Definition of done

Lifecycle and snapshot events open into detail cards wherever facts are available. The timeline shows elapsed and absolute times, chronological day groups, and Resumed events. Full command text is highlighted as Bash. Loading rows align with ready rows at 1440 and 390 px in all eight locales. Any remaining difference requires the user's sign-off in [ADR018](../../../../docs/ADR018/render-operation-omissions.md).

## Source + Goal linkage

- **Source.** [w1/265](../265.md), found by [w1/225](../225.md) on 2026-12-06 and promoted by `/loopx w1` on 2026-12-09.
- **Goal linkage.** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for the hosting product's Sandbox Groups dashboard. The closing check covers its dashboard and corresponding API surfaces.
- **Expected outcome.** Members can identify what caused a transition, review snapshot details and failures, and inspect or copy the full command from the drawer.
- **Why now.** w1/225 made execution details expandable. Lifecycle and snapshot rows still show facts inline, and completing the timeline requires lifecycle facts that the current GraphQL response does not carry.
