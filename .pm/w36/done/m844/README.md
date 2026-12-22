# w36 · m844 — Audit and archive already-shipped, superseded, and duplicate open notes in `.pm/w34-routine/`

**Worker:** worker36 **Goal:** Audit the 400+ open inbox notes in `.pm/w34-routine/` against `origin/main` to identify and archive already-shipped, superseded, and duplicate notes with exact commit evidence so future `/pm-brainstorm` and `/loopx` runs do not re-triage stale findings. **Status:** done

## Tasks (in order)

| id                     | title                                                                                                                            | est   | depends_on |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------- | ----- | ---------- |
| [t001](done/t001.md)   | Inventory `.pm/w34-routine/` open notes for duplicate titles/symbols and commits that already touched cited targets — **DONE**   | 45m   | —          |
| [t002](done/t002.md)   | Verify high-confidence already-shipped, superseded, and duplicate notes against `origin/main` and archive to `done/` — **DONE**  | 1h15m | t001       |
| [t003](done/t003.md)   | Rewrite inbound links, roll closed lines in `.pm/w34-routine/README.md` if over 384 KiB, and validate board & links — **DONE**   | 30m   | t002       |
| [t004](done/t004.md)   | Simplify — **DONE**                                                                                                              | 15m   | t003       |
| [t005](done/t005.md)   | Test coverage — **DONE**                                                                                                         | 15m   | t003, t004 |
| [t006](done/t006.md)   | Closeout — **DONE**                                                                                                              | 15m   | t005       |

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

## Closeout (2026-12-08)

Audited 372 auditable open notes in `.pm/w34-routine/` against `origin/main` (`e881c9c26f`), skipping 48 notes with concurrent peer-session edits:

- **Archived 22 proven notes to `.pm/w34-routine/done/`:**
  - **Already fixed (13):** `075` (`9fb200446c`, `155de076c1`, `1be62176c3`), `168` (`ab5d8a1ac3`, `9eb56cca6b`), `177` (`7c6e684743`, `0a7327c37d`), `181` (`4eda062ec3`), `197` (`b660b56ba8`), `306` (`bf95b56f42`), `321` (`c8acc7a740`, dup of `034`/`w31/425`), `367` (`72b141aa3e`), `376` (`d3fcef9509`), `377` (`d3fcef9509`), `379` (`484da8c30e`), `415` (`679361433c`), `421` (`362777311a`).
  - **Resolved / superseded by Render-parity verification (2):** `390` (`484da8c30e` / `w6/m795`), `407` (`w33/m803` / `w9-routine/109`).
  - **Superseded exact duplicates / strict subsumptions (7):** `164` → `475`, `213` → `423`, `230` → `506`, `243` → `135`, `319` → `282`, `332` → `248`, `426` → `551`.
- **Annotated 21 partially-fixed or overlapping open notes with dated `## Scope note (2026-12-08)` entries:** `122`, `142`, `149`, `158`, `165`, `196`, `203`, `226`, `260`, `265`, `278`, `289`, `338`, `342`, `368`, `396`, `439`, `490`, `506`, `514`, `520`.
- **Links & size:** Rewrote 4 inbound links (`.pm/w1/done/m760/README.md`, `.pm/w36/done/m835/README.md`, `.pm/w5/done/m776/README.md`, `.pm/w5/done/m776/done/t006.md`) and fixed 2 stale links in `226.md`; `.pm/w34-routine/README.md` is ~202 KiB (under the 384 KiB roll threshold, so no roll needed).
- **Verification:** Prettier, `python3 scripts/pm-board-validate.py`, `bash scripts/docs-links-validate.sh`, and `bash scripts/ship-gates.sh origin/main` all pass on the landed commit.
