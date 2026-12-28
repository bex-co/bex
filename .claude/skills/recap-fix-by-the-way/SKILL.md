---
name: recap-fix-by-the-way
metadata:
  internal: true
description: "Recap the current session and list the high-value fixes to bex itself (product, tests, CI, docs; not the local dev environment) it surfaced in passing: verified on origin/main, deduped against the board, ranked. Use for /recap-fix-by-the-way; it lists only and files nothing."
disable-model-invocation: true
---

# Recap: what is worth fixing by the way

`/recap-fix-by-the-way [focus]` (Codex: `$recap-fix-by-the-way`). Look back over this session and list every high-value fix to bex it surfaced beside its main task: bugs seen in passing, wrong behavior worked around, checks that miss or misreport a fault, docs that are wrong about bex, promised follow-ups. The output is a ranked list in the reply. Write, commit and file nothing during the recap; the user picks what happens next.

With `[focus]` (e.g. `ci`, `dashboard`, `billing`), keep to that area.

## Scope: is bex correct?

The question for every candidate is: **what is wrong in bex for a customer, an operator of bex, or whoever trusts its tests, docs and board?**

- **In:** the shipped code (`lego/`, `dashboard/`, migrations, deploy manifests and production configuration); tests and CI that pass on broken code or fail on correct code; ADRs, docs and board items that state something untrue about bex.
- **Out:** this machine and the comfort of working on it: disk, memory, inotify limits, ports, caches, installed tools, sandbox or permission prompts, slow local builds, `dev-env.sh` and mock-cluster trouble, agent and skill ergonomics.
- **A local symptom can have a cause in bex.** Judge the cause: a test that fails only on a busy machine because it races is in; one that fails because the disk is full is out.

A `[focus]` that names an out-of-scope area (e.g. `skills`, `dev-env`) brings it in for that run.

## 1. Harvest from the session

The conversation is the primary evidence. Walk it from the start and collect candidates from:

- **What went wrong:** errors, failed or retried commands, flaky or red tests and CI, timeouts, and what each says about bex; then how it was got past: a retry, a manual step, a workaround, a skipped gate.
- **What was set aside:** anything called unrelated, pre-existing, out of scope, a TODO, or "separately"; review findings marked nit, pre-existing or skipped.
- **What misled:** an ADR, doc, board item, API error, log line, alert or check that was wrong or stale about how bex behaves.
- **What the work left open:** a path left untested, a Render parity gap noticed, a follow-up promised in a commit message or report but not filed. Read `git log` and `git diff` for what this session landed.
- **What the user corrected:** each correction about bex's behavior is a candidate for a test or check that keeps it right ([AGENTS.md](../../../AGENTS.md): conventions are carried by checks, not prose).

## 2. Verify each candidate

- **In scope:** name the wrong behavior or false statement in bex. If the only harm is to this machine or this session, drop it.
- **Still real:** `git fetch origin main`, then read the code at `origin/main`. Drop what is already fixed. Cite `path:line` at that SHA.
- **Not already owned:** `python3 scripts/pm-search.py --all --open-only <terms>` (without `--all`, any one word matches). An open or blocked item that covers it drops the candidate, unless the session adds evidence that item lacks; then list it as "add evidence to wN/…".
- **Not an anti-goal:** check `.pm/DO_NOT_DO.md`. A divergence from render.com is a parity fix, not a preference ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Reproduced cheaply when possible,** with read-only commands. Otherwise mark it unverified and say what would confirm it.

Do not pad: no speculative refactors, style preferences, or problems the session's own task already fixed.

## 3. Rank by value

Value is impact times the chance it recurs, over the cost to fix. In order:

1. Customer-visible bugs, data loss, security holes, Render parity gaps.
2. Faults not yet visible to customers: races, wrong state after a failed write, missing alerts, unsafe migrations or production configuration.
3. Tests and CI that hide or invent faults, and a guard that turns a user correction into a check.
4. ADRs, docs and board items that are wrong about bex.

Drop the rest, and say in one line how many were dropped and why, counting the local-environment ones separately.

## 4. Report

Lead with the list, highest value first. Per item:

- **N. Title**: what is wrong in one sentence, and the moment in the session that surfaced it.
- **Evidence**: `path:line` at the SHA, a command's output, or a board id. Verified or unverified.
- **Why it is worth it**: who gets a wrong result, and when.
- **Fix**: the gist and where; size (~minutes, ~hours, or milestone-sized); the workstream it fits.

Close with a **Summary (priority order)**, one line each: `N. <title> (wN, ~size) — one-line outcome`. Then the hand-off: `/pm add wN <note>` per item, `/pm-brainstorm <title>` for a milestone-sized one, or `/pmx 1,3 to wN` to file, land and drain in one step. The user may instead say "fix 1 and 2" here; fixing commits nothing until they run `/land`.

If nothing survives verification, say so plainly.

## Limits

- Read-only until the user picks: no edits, board writes, commits, deploys or remote writes.
- The repository is public and the list may reach the board: no secrets, and no other tenant's ids, names or emails.
