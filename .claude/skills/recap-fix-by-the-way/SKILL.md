---
name: recap-fix-by-the-way
metadata:
  internal: true
description: "Recap the current session and list the high-value fixes it surfaced in passing: verified on origin/main, deduped against the board, ranked. Use for /recap-fix-by-the-way; it lists only and files nothing."
disable-model-invocation: true
---

# Recap: what is worth fixing by the way

`/recap-fix-by-the-way [focus]` (Codex: `$recap-fix-by-the-way`). Look back over this session and list every high-value fix it surfaced beside its main task: bugs seen in passing, workarounds, friction, misleading docs or checks, promised follow-ups. The output is a ranked list in the reply. Write, commit and file nothing during the recap; the user picks what happens next.

With `[focus]` (e.g. `ci`, `dashboard`, `skills`), keep to that area.

## 1. Harvest from the session

The conversation is the primary evidence. Walk it from the start and collect candidates from:

- **What went wrong:** errors, failed or retried commands, flaky or red tests and CI, timeouts, and how each was got past: a retry, a manual step, a workaround, a skipped gate.
- **What was set aside:** anything called unrelated, pre-existing, out of scope, a TODO, or "separately"; review findings marked nit, pre-existing or skipped.
- **What misled:** an AGENTS.md rule, skill step, ADR, doc, script message or check that was wrong or stale, or that took several attempts to follow.
- **What the work left open:** a path left untested, a Render parity gap noticed, a follow-up promised in a commit message or report but not filed. Read `git log` and `git diff` for what this session landed.
- **What the user corrected:** each correction is a candidate for a check, test or skill fix so the next session does not repeat it ([AGENTS.md](../../../AGENTS.md): conventions are carried by checks, not prose).

## 2. Verify each candidate

- **Still real:** `git fetch origin main`, then read the code at `origin/main`. Drop what is already fixed. Cite `path:line` at that SHA.
- **Not already owned:** `python3 scripts/pm-search.py --all --open-only <terms>` (without `--all`, any one word matches). An open or blocked item that covers it drops the candidate, unless the session adds evidence that item lacks; then list it as "add evidence to wN/…".
- **Not an anti-goal:** check `.pm/DO_NOT_DO.md`. A divergence from render.com is a parity fix, not a preference ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Reproduced cheaply when possible,** with read-only commands. Otherwise mark it unverified and say what would confirm it.

Do not pad: no speculative refactors, style preferences, or problems the session's own task already fixed.

## 3. Rank by value

Value is impact times the chance it recurs, over the cost to fix. In order:

1. Customer-visible bugs, data loss, security holes, Render parity gaps.
2. Traps for the next session: wrong docs, skills or check messages, flaky gates, broken scripts agents run.
3. A guard that turns a user correction into a check.
4. Cleanups that take minutes and are clearly positive.

Drop the rest, and say in one line how many were dropped and why.

## 4. Report

Lead with the list, highest value first. Per item:

- **N. Title**: what is wrong in one sentence, and the moment in the session that surfaced it.
- **Evidence**: `path:line` at the SHA, a command's output, or a board id. Verified or unverified.
- **Why it is worth it**: who hits it next, and how.
- **Fix**: the gist and where; size (~minutes, ~hours, or milestone-sized); the workstream it fits.

Close with a **Summary (priority order)**, one line each: `N. <title> (wN, ~size) — one-line outcome`. Then the hand-off: `/pm add wN <note>` per item, `/pm-brainstorm <title>` for a milestone-sized one, or `/pmx 1,3 to wN` to file, land and drain in one step. The user may instead say "fix 1 and 2" here; fixing commits nothing until they run `/land`.

If nothing survives verification, say so plainly.

## Limits

- Read-only until the user picks: no edits, board writes, commits, deploys or remote writes.
- The repository is public and the list may reach the board: no secrets, and no other tenant's ids, names or emails.
