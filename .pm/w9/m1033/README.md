# w9 · m1033 — Old agent sessions whose creator is recoverable are listed under that creator

**Worker:** worker9 **Goal:** the sessions a person's API key started before w9/m1018 appear under that person in the creator filter, without guessing any author. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Count the old sessions that read empty, by cause | 30m | — |
| [t002](t002.md) | A migration rewrites the exactly recoverable rows to their creator | 60m | t001 |
| [t003](t003.md) | Render parity | 20m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 30m | t003 |
| [t006](t006.md) | Closeout | 20m | t004, t005 |

## Definition of done

- The README records production counts per cause before and after, and every row whose key still names its creator lists under that creator's `usr-` filter.
- Rows without a recorded creator are unchanged.
- `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** w9/m1018's live check (2026-12-12): about 99 of 971 sessions read empty under the `usr-` filter, which m1018 recorded as a deviation (filter matches only rows stored under the person's subject). Raised again in the end-of-run report of `/pmx them to w9`.
- **Goal linkage:** ADR008 Render parity first, with Devin as the reference for sessions: "sessions you started" shows all of them.
- **Expected outcome:** the Mine filter and `userId` filters stop hiding a person's older sessions where the author is knowable.
- **Why now:** m1018 shipped the filter, and every day adds sessions that will stay unrecoverable if the keys are deleted first.
