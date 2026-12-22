# w9-routine · m1033 — Old agent sessions whose creator is recoverable are listed under that creator

**Worker:** worker9 **Goal:** the sessions a person's API key started before w9-routine/m1018 appear under that person in the creator filter, without guessing any author. **Status:** done (2026-12-12: closed as already met; no row is exactly recoverable)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Count the old sessions that read empty, by cause — **DONE** | 30m | — |
| [t002](done/t002.md) | A migration rewrites the exactly recoverable rows to their creator — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

## Definition of done

- The README records production counts per cause before and after, and every row whose key still names its creator lists under that creator's `usr-` filter.
- Rows without a recorded creator are unchanged.
- `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** w9-routine/m1018's live check (2026-12-12): about 99 of 971 sessions read empty under the `usr-` filter, which m1018 recorded as a deviation (filter matches only rows stored under the person's subject). Raised again in the end-of-run report of `/pmx them to w9-routine`.
- **Goal linkage:** ADR008 Render parity first, with Devin as the reference for sessions: "sessions you started" shows all of them.
- **Expected outcome:** the Mine filter and `userId` filters stop hiding a person's older sessions where the author is knowable.
- **Why now:** m1018 shipped the filter, and every day adds sessions that will stay unrecoverable if the keys are deleted first.

## Outcome

Closed as already met on 2026-12-12: no production row is exactly recoverable, so there is nothing for a migration to rewrite.

Read-only counts on production's platform database (counts only, no ids or names), 992 agent sessions in all:

| cause | sessions | recoverable without guessing |
| --- | --- | --- |
| `created_by` holds a person's subject (a `tenant_members` row of kind `user`) | 893 | already listed under that person's `usr-` filter |
| `created_by` holds an API key's client id (a `machine` member row) | 0 | n/a |
| `created_by` is empty | 99 | no |

- The 99 empty rows date from 2026-08-03 to 2026-10-31, before `created_by` existed (0212). None has an automation, a parent or a root session, so 0218's exact backfill and lineage cannot name an author. The `agentsessions.Create` audit events (from 2026-10-23) carry no session id, so matching them by time would guess a person, which this milestone rules out. The queued-message table is empty.
- The 99 "empty" rows m1018 saw are these rows: they read empty because nothing recorded their author, not because they hold a client id.
- Before and after are the same (nothing written): 893 listed under a creator, 99 unrecorded. Tasks t002 to t006 were not needed and no code changed.
- Also checked: a key's creator lives in Hydra's client metadata and the key's member row, not in a join a SQL migration could do, so a rewrite would have had to be a Go startup pass (as `BackfillSkillVersionContent`). Should a key-client-id session ever appear, file that pass then.
