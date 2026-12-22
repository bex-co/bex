# w5 · m1152 — Opening the app waits for four server answers in a row, not six

**Worker:** worker5 **Goal:** a returning user reaches the Status screen after fewer network waits, with the same access checks. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Test the order and number of startup requests](done/t001.md) — **DONE** | 45m | w42-routine/m2/t003 |
| t002 | [Keep the validated OAuth discovery document between launches](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Read workspaces and the saved workspace's access in one request](done/t003.md) — **DONE** | 2h | t001 |
| t004 | [Use the combined read when returning to the app](done/t004.md) — **DONE** | 45m | t003 |
| t005 | [Show one loading screen until access is known](done/t005.md) — **DONE** | 45m | t003 |
| t006 | [Simplify](done/t006.md) — **DONE** | 30m | t001, t002, t003, t004, t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t006 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t007 |

## Definition of done

- A cold start with a valid saved workspace makes 4 waits in a row, and a return to the app 2, proven by the request-order test.
- A first sign-in or a refused saved workspace falls back to separate reads and still opens.
- Every cold start rotates the refresh token and confirms the subject with UserInfo.
- No failure of a stored discovery document signs out a valid session.
- No protected query runs before fresh grants.

## Source + Goal linkage

- **Source:** `/pm-brainstorm performance improvement for mobile` (2026-12-21), then an adversarial check by independent agents the same day, which corrected the proposal; the text here is the corrected version. Filed to w5 at the user's request.
- **Goal linkage:** ADR048: checking on workloads quickly from a phone.
- **Expected outcome:** two fewer network waits on each launch and one fewer on each return.
- **Why now:** w42-routine/m2/t003 rewrites the same access state first, so this milestone waits for it and builds on it.
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## Findings from the check

- Six waits confirmed by running the real providers; no time on a phone was measured, so none is promised.
- The combined read saves a round trip, not server work: the root fields resolve one after the other.
- `#AUTH-UPSTREAM` in `.pm/DO_NOT_DO.md` is not touched: no auth mechanism is added.

## Result (2026-12-22)

`mobile/scripts/startup-requests-tests.js` launches the real app layout, session manager, OAuth transport and Apollo client over a fake network that answers every request in flight together, so it counts waits instead of milliseconds. Against the code before this milestone it counts 6 waits on a cold start and 3 on a return; now 4 and 2. No time on a phone was measured. A user meets this only after the next mobile release.

| Definition of done | Evidence (test) |
| --- | --- |
| 4 waits cold, 2 on a return | "a cold start waits four times in a row and a return twice" |
| A first sign-in or a refused saved workspace still opens | "a first sign-in reads a fresh document…", "a saved workspace the person was removed from never shows, and another opens" |
| Every cold start rotates and confirms the subject | the first test starts with a valid access token and still rotates; "another subject from UserInfo ends the session before anything protected" |
| No stored discovery document signs anyone out | "a stored discovery document that is wrong costs a wait, never the session" (9 cases), "a refused refresh token signs out at once; any other error keeps the session" |
| No protected query before fresh grants | the order in the tests above, and in `access-recovery-tests.js` the discarded answers: workspace switch, sign-out, a boundary reset, and a read asked before the app was left |

22 single changes to the new code were tried, each in a copy. 21 made a test fail. The other one, dropping an unconfirmed token from memory at sign-out, has no visible effect.

- The first launch after the update has no stored document yet, so it takes 5 waits.
- A rotated token that UserInfo cannot confirm is kept in memory only. If the app is closed before Retry succeeds, the next launch presents the replaced refresh token, as before this milestone: Hydra accepts it for 60 s, then asks for a new sign-in.
- A refresh token request refused for another OAuth reason, or answered by a page, shows the same "session expired" screen with Retry as before.
