# w1 · m1205 — Service, Postgres and Key Value updates answer the refusals read on Render

**Worker:** worker1 **Goal:** a `PATCH` that Render refuses is refused by bex with the same status and sentence. **Status:** blocked (the user's leave to send write requests to Render)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read Render's refusals of the three updates | 1h | — |
| [t002](t002.md) | A service update answers Render's refusals | 1h15m | t001 |
| [t003](t003.md) | Postgres and Key Value updates answer Render's refusals | 1h15m | t001 |
| [t004](t004.md) | A blank service name on an update, on every surface | 1h | t001 |
| [t005](t005.md) | Record the shipped answers in ADR018 and ADR006 | 20m | t002, t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 30m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

## Gate

Blocked on the user's leave for a worker to send write requests to Render, `/unblock w1`: A, a disposable Render test workspace's key in this checkout's `.env` as `RENDER_API_KEY`, with leave to use it for w1/m1204, w1/m1205, w1/m1206 and w1/317 on Free resources that are deleted afterwards; or B, leave to use the reference account's login, which is for read-only checks, only on ids that exist nowhere. The key the user put in another checkout's `.env` on 2026-12-25 (w37/001) is not such a key: its workspace also holds real services (w33/023), and that leave names w37's items only. This checkout's `.env` has none.

This milestone needs A: B's absent ids may answer 404 before the refusal is reached.

## Definition of done

1. ADR018 records Render's refusals of the three updates with their date.
2. A composed-server test pins each one that bex serves, and its order wherever t001 could read one.
3. A refused update writes nothing, also when only one of several fields is bad.
4. A blank service name behaves the same on REST, GraphQL and MCP, as Render's answer decides.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` 2026-12-26, item 3, checked by an independent agent at `e78ea86c49`.
- **Goal linkage:** ADR008, Render parity first; one core behind every surface (ADR006).
- **Expected outcome:** a client that handles Render's refusal of an update handles bex's unchanged.
- **Why now:** w6/m1169 has just added the create sentences these updates may share.
- **Render parity:** included. The milestone changes REST answers.
