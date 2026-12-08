# w36 · m844 — Audit and archive already-shipped, superseded, and duplicate open notes in `.pm/w34-routine/`

**Worker:** worker36 **Goal:** Audit the 400+ open inbox notes in `.pm/w34-routine/` against `origin/main` to identify and archive already-shipped, superseded, and duplicate notes with exact commit evidence so future `/pm-brainstorm` and `/loopx` runs do not re-triage stale findings. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                                | est   | depends_on |
| ---- | -------------------------------------------------------------------------------------------------------------------- | ----- | ---------- |
| t001 | Inventory `.pm/w34-routine/` open notes for duplicate titles/symbols and commits that already touched cited targets  | 45m   | —          |
| t002 | Verify high-confidence already-shipped, superseded, and duplicate notes against `origin/main` and archive to `done/` | 1h15m | t001       |
| t003 | Rewrite inbound links, roll closed lines in `.pm/w34-routine/README.md` if over 384 KiB, and validate board & links  | 30m   | t002       |
| t004 | Simplify                                                                                                             | 15m   | t003       |
| t005 | Test coverage                                                                                                        | 15m   | t003, t004 |
| t006 | Closeout                                                                                                             | 15m   | t005       |

## Definition of done

- Every confirmed duplicate, superseded, or already-fixed note in `.pm/w34-routine/` discovered in the audit is moved to `.pm/w34-routine/done/` with a dated disposition citing the exact commit SHA / surviving board item and verified code evidence on `origin/main` (never archiving uncertain items — only proven obsolete/duplicate ones).
- All inbound links across `.pm/` and `docs/` to moved notes are rewritten cleanly; `.pm/w34-routine/README.md` is kept under 384 KiB (using `python3 scripts/pm-roll-closed.py w34-routine` if needed).
- `npx prettier@3.4.2 --write` (on modified markdown), `python3 scripts/pm-board-validate.py`, and `bash scripts/docs-links-validate.sh` all exit 0.

## Source + Goal linkage

- **Source:** Observed during `w36/m834`–`m838` Build Sources audit (2026-12-07), where `w34-routine/047` conflicted with `540` after `1af6bf7388`, `048` duplicated `480`, and half of `311` had already landed in `4eb4106684`.
- **Goal linkage:** Keep the `.pm` board accurate and actionable so `/pm-brainstorm` and `/loopx` workers spend tokens on real open parity gaps rather than stale/duplicated QA notes.
- **Expected outcome:** Removes confirmed stale/duplicate noise from `.pm/w34-routine/` with an auditable commit trail.
- **Why now:** `.pm/w34-routine/` holds 400+ open notes accumulated before dozens of recent parity milestones (`w2/m810`–`m814`, `w22/m829`–`m832`, `w35/m823`–`m827`, `w36/m834`–`m838`) landed, creating growing false-positive triage overhead.
- **Render parity task:** Omitted because this milestone is pure `.pm/` board maintenance with zero REST, GraphQL, MCP, CLI, or dashboard surface changes.
