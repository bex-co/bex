# w1 · m1204 — A write whose path id names nothing answers as Render does, route by route

**Worker:** worker1 **Goal:** a `PATCH`, `PUT`, `DELETE` or action `POST` on an id that names nothing gets Render's status and sentence, at Render's place among the other checks. **Status:** blocked (the user's leave to send write requests to Render)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read Render's answers to writes on absent and misshapen ids | 1h15m | — |
| [t002](t002.md) | Give each write Render's status and sentence for an id that names nothing | 1h30m | t001 |
| [t003](t003.md) | Look the id up before or after the body checks, as Render does | 1h30m | t001 |
| [t004](t004.md) | Answer an undeclared query parameter on a write as Render does | 45m | t001 |
| [t005](t005.md) | Record the shipped answers in ADR018 and ADR006 | 20m | t002, t003, t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 30m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

## Gate

Blocked on the user's leave for a worker to send write requests to Render, `/unblock w1`: A, a disposable Render test workspace's key in this checkout's `.env` as `RENDER_API_KEY`, with leave to use it for w1/m1204, w1/m1205, w1/m1206 and w1/317 on Free resources that are deleted afterwards; or B, leave to use the reference account's login, which is for read-only checks, only on ids that exist nowhere. The key the user put in another checkout's `.env` on 2026-12-25 (w37/001) is not such a key: its workspace also holds real services (w33/023), and that leave names w37's items only. This checkout's `.env` has none.

B is enough for this milestone: every request goes to an id that exists nowhere.

[w6/m1173](../../../w6/done/m1173/README.md) edits `render_openapi.go` and the same ADR018 section for the reads. It names writes out of scope, so expect a rebase, not a clash.

## Definition of done

1. ADR018 § API contract records Render's answer, with its date, for each write family named in t001.
2. For each of them, a composed-server test sees bex give the same status, sentence and order on an absent and a misshapen id.
3. An undeclared query parameter on those writes answers as Render's does, and a misspelled `dryRun` or `confirm` never runs a write unnoticed.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w1` 2026-12-26, item 2, checked by an independent agent at `e78ea86c49`. Absorbs [w6/347](../../../w6/done/347.md).
- **Goal linkage:** ADR008, Render parity first.
- **Expected outcome:** a cleanup script or Terraform run that meets something already gone gets the answer it gets from Render.
- **Why now:** the reads were matched on 2026-12-22 to 12-26, these writes are what is left of the same tables, and w1/m1205 and w1/m1206 need the order this one reads.
- **Render parity:** included. The milestone changes REST answers.
