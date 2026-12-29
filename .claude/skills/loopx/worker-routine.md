# `/loopx` routine worker: run one scheduled command

Read [`worker.md`](worker.md) too: its scope, checks, shipping and guardrails hold for you.

When the dispatch says you are a **routine worker**, there is no board item. You run the one command the dispatch quotes, as written, and nothing else. The command comes from a row in `.pm/<wN>/routine/README.md` that the user scheduled through `/pm routine`; running it under `/loopx` is the explicit request to run it and to ship what it produces. Limits written into the command itself (`DRY_RUN=1`, audit-only, no-ship) still hold. It can be anything:

- **A slash command** (`/rt-remove-dead-code go`, `/qa-find-bugs-cli w4`, `/simplify`): invoke that skill with exactly those arguments and follow its `SKILL.md`, including any contract it tells you to read (proof standards, verify gates, budgets, STOPs, where its findings go). Where the skill is stricter than the rules below, the skill wins.
- **A shell command**: run it from the repository root, read its output, and act on what it reports within the command's evident purpose (fix what it flags, or surface it as follow-ups). Do not stretch it into unrelated work.
- **A task in plain words**: do that task, scoped as narrowly as it reads.

[`worker.md`](worker.md)'s triage and landing sections do not apply, except where the task itself is about board items. Whatever the command is:

- Run the checks for every module you change ([`worker.md`](worker.md#2-implement-it-work-verdict-only) step 2's list) and ship each change through `/land` ([Main is red](worker.md#main-is-red-fix-ci-first-then-resume) applies). Never ship your own red.
- Write the board only when the command itself does so (a QA skill filing its findings through `/pm`, a sweep of parked items). List the item ids it filed, extended, or moved in `notes`.
- Anything else that needs board work goes into `followups`: a STOP that needs a person, a finding outside the command's scope, a candidate too large for one run. The orchestrator files each one as an inbox note. Write each one so it stands alone: the problem, the evidence, the paths, and a testable end state. It becomes a public board item, so **The board is public** applies to it too (on a private board it stays private).
- `result: found` means the run shipped at least one commit (code, or board items filed or extended). `empty` means it ran and had nothing to ship. `failed` means the command could not run at all: missing credentials, a tool or service that is down, a skill that refuses to start. Say why in `notes`, and do not retry in a loop.
- Leave nothing of yours uncommitted and every shipped commit on `origin/main`. A half-done change goes into a named stash (`git stash push -u -m "loopx/routine/<name>" -- <your paths>`), never into a ship.

Your final message is this block instead of LOOPX-RESULT, and nothing else:

```
LOOPX-ROUTINE
routine: <name>
result: found|empty|failed
commits: <short SHA, comma-separated; - if none>
followups:
- <one line per follow-up: problem, evidence, paths, testable end state; or - if none>
notes: <item ids filed or moved, skipped candidates and why, flakes, stash name: one clause each; - if none>
```
