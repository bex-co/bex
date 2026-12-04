---
name: prune-agent-docs
metadata:
  internal: "true"
description: >-
  Audit agent-facing docs, rules, and skills; replace enforceable prose with code, lints, and tests, then prove empirically which text earns its context window via a blinded ablation eval.
---

# Prune Agent Docs

Audit all unstructured agent-facing text in this repo (`AGENTS.md`, skills, cursor rules, architecture/spec markdown docs) and replace as much of it as possible with executable code, types, lints, and tests. Then prove empirically what text actually earns its context window.

## Phase 1: Inventory

List every doc, rule, and skill file with its byte size. Classify each claim into exactly one bucket:

- **Restates code or types** — delete the prose; the code is the source of truth.
- **Mechanically enforceable** — convert into a linter, compiler check, typed API, or test, then delete the prose.
- **Irreducible judgment call** — candidate to keep, only if concise. Long rationale is not concise; compress or delete it.

Produce the inventory as a table: file, byte size, claim, bucket. Do not prune before the inventory is complete.

## Phase 2: Prune and enforce

1. Move enforceable rules into CI/lints/tests FIRST, and verify the new checks actually fire (a check that never fails proves nothing — confirm each one fails without the fix and passes with it).
2. Only then delete the dead prose.
3. Shrink root instructions (`AGENTS.md` and equivalents) to only what automated checks cannot catch.

Turn any recurring failure mode you find into a test or lint, not new prose.

## Phase 3: Blinded ablation eval

Before keeping any remaining instructions/skills, run a blinded ablation eval:

1. Pick 1 to 2 representative real tasks from this repo with an objective rubric and stress tests.
2. Pre-register a prune rule BEFORE running (for example: drop the larger text set unless its median beats the smaller set by at least 2 points). Do not move the threshold after seeing results.
3. Run 3 fresh isolated replicates per condition, on clean commits that differ ONLY in the text under test:
   - **A**: full current instructions/skills
   - **B**: domain-only instructions
   - **C**: minimal root instructions only (0 skills/extra docs)
4. Audit transcripts for leaks — verify which files were actually opened vs just sitting in the system prompt. A doc that was never opened cannot claim credit for a good run.
5. Grade blinded diffs + built artifacts only (strip branch names, SHAs, and notes) using a separate judge model plus automated probe tests.

## Phase 4: Report and delete

Report the scorecard: per-condition scores, which docs/skills were never opened, and where extra text hurt or helped. Delete everything that fails the pre-registered prune rule. Convert any recurring failure modes the eval exposed into tests or lints, not new prose.
