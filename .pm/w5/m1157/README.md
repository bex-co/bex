# w5 · m1157 — Links and requests in the mobile app stay inside the chosen workspace and permission

**Worker:** worker5 **Goal:** a link opens only what belongs to the workspace on screen, each request is checked for its own permission, and a bad link disturbs nothing. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A detail screen opens only for the workspace on screen](t001.md) | 1h15m | — |
| t002 | [Prove what a workspace switch does to an open detail screen](t002.md) | 45m | t001 |
| t003 | [The confirmation names the workspace](t003.md) | 30m | t001 |
| t004 | [Every request names the permission it needs](t004.md) | 1h | — |
| t005 | [Reads pause while their permission is unconfirmed](t005.md) | 45m | t004 |
| t006 | [An invalid invite link leaves a waiting invite alone](t006.md) | 30m | — |
| t007 | [The sign-in callback checks the address that arrived, and redeems a code once](t007.md) | 1h15m | — |
| t008 | [Simplify](t008.md) | 30m | t001, t002, t003, t004, t005, t006, t007 |
| t009 | [Test coverage](t009.md) | 45m | t008 |
| t010 | [Closeout](t010.md) | 15m | t009 |

## Definition of done

- A link to another workspace's item shows the generic unavailable screen and offers no action.
- A test settles whether a workspace switch can bring an old detail back, and it cannot.
- The confirmation dialog names the workspace.
- Every operation declares its permission; a new one that does not fails a test.
- No restricted read is sent while its permission is unconfirmed.
- An invalid invite link leaves a stored invite and an acceptance in progress alone.
- One sign-in code is redeemed once, and a callback at the wrong address is refused.

## Source + Goal linkage

- **Source:** a static security scan of `mobile/` that the user supplied on 2026-12-22, triaged the same day against `main` and the backend by reading the source. Nothing was run on a device.
- **Goal linkage:** ADR048 and ADR087 (role views, links and workspace changes).
- **Expected outcome:** nobody acts on an item believing it is in another workspace, and sign-in on Android does not depend on which observer answers first.
- **Why now:** the app already differs from what ADR087 says about foreign links, and t007 must precede the next release's device check.
- **Behavior shown to the user before filing (2026-12-22):** the unavailable screen for another workspace's link, and the permission table for new queries. The user then asked for the items to be filed.
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## Findings from the triage

- All of these are low: the server authorizes every read and action itself.
- The scan's claim that a drawer switch keeps the old detail open looks wrong; t002 settles it.
