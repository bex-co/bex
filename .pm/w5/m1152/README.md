# w5 · m1152 — Opening the app waits for four server answers in a row, not six

**Worker:** worker5 **Goal:** a returning user reaches the Status screen after fewer network waits, with the same access checks. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Test the order and number of startup requests](t001.md) | 45m | w42-routine/m2/t003 |
| t002 | [Keep the validated OAuth discovery document between launches](t002.md) | 1h30m | t001 |
| t003 | [Read workspaces and the saved workspace's access in one request](t003.md) | 2h | t001 |
| t004 | [Use the combined read when returning to the app](t004.md) | 45m | t003 |
| t005 | [Show one loading screen until access is known](t005.md) | 45m | t003 |
| t006 | [Simplify](t006.md) | 30m | t001, t002, t003, t004, t005 |
| t007 | [Test coverage](t007.md) | 45m | t006 |
| t008 | [Closeout](t008.md) | 15m | t007 |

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
