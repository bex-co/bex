# w1 · m1206 — Project, environment and environment group writes answer as Render's do

**Worker:** worker1 **Goal:** refused and empty updates, creates and moves of projects, environments and env groups get Render's status and sentence on REST. **Status:** blocked (the user's leave to send write requests to Render)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read Render's answers to project, environment and env group writes | 1h15m | — |
| [t002](t002.md) | Projects and environments answer as read | 1h15m | t001 |
| [t003](t003.md) | Env groups answer as read | 1h | t001 |
| [t004](t004.md) | Record the shipped answers and update the notes they settle | 20m | t002, t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

## Gate

Blocked on the user's leave for a worker to send write requests to Render, `/unblock w1`: A, a disposable Render test workspace's key in this checkout's `.env` as `RENDER_API_KEY`, with leave to use it for w1/m1204, w1/m1205, w1/m1206 and w1/317 on Free resources that are deleted afterwards; or B, leave to use the reference account's login, which is for read-only checks, only on ids that exist nowhere. The key the user put in another checkout's `.env` on 2026-12-25 (w37/001) is not such a key: its workspace also holds real services (w33/023), and that leave names w37's items only. This checkout's `.env` has none.

This milestone needs A: most answers depend on a project, an environment or a group that exists. Estimates after t001 are provisional.

[w1/242](../242.md) and [w1/248](../248.md) stay parked with their own gates until this milestone settles them.

## Definition of done

1. ADR018 records Render's answers to these writes with their date.
2. A composed-server test pins each one that bex serves.
3. w1/242 is closed, and w1/248 and w4/853 say what is left of them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` 2026-12-26, item 5, checked by an independent agent at `e78ea86c49`. Webhooks, registry credentials and notification overrides were dropped: nothing shows a difference from Render there.
- **Goal linkage:** ADR008, Render parity first.
- **Expected outcome:** Terraform and scripts that manage projects and env groups branch on the same answers as on Render.
- **Why now:** two parked notes and a bullet wait on these reads, and one decision clears them all.
- **Render parity:** included. The milestone changes REST answers.
