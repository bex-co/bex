# Shared Contract for `rt-*` Maintenance Routines

Every `.claude/skills/rt-*/SKILL.md` routine follows this shared contract. Each skill adds only the scope, candidate-finding, proof, and verification rules specific to its defect class.

## Execution & Shipping

- A user request to run a routine authorizes the full cycle: plan, fix, verify, then invoke `$land` (Codex) or `/land` (Claude) directly in the same run. Honor explicit user limits such as audit-only or no-ship. A request to edit a skill does not authorize running the routine.
- Keep a concise execution plan in the conversation and update it as findings are confirmed. Continue into implementation without a planning approval pause. Do not create or file a `.pm` milestone/task as a prerequisite or substitute for fixing; use the board only if the user requests it.
- After verification passes, follow the skill's land phase without asking the user to invoke land separately. Preserve the land skill's branch, conflict-resolution, and safety rules.
- Fix confirmed findings directly in the working tree. If a fix cannot be finished safely in this run, revert only your partial work for that fix and record it under **Deferred** in the report — never leave the tree half-refactored.

## Value Bar & Anti-Noise Discipline

- **A run that ships nothing is a success.** Never pad a run with marginal edits, test-only PRs, or synthetic edge cases just to produce a commit or PR. Zero shipped changes beats a cosmetic or low-signal PR.
- **False-positive discipline:** if a finding is intentional, load-bearing, or ambiguous, skip it with a one-line reason — do not argue it into a change.
- **Never bend production code to appease a flawed test:** when a fix breaks an existing CI/unit test, determine whether the test fixture is stale/flawed (e.g., reusing mutated state across subtests) or whether intent genuinely conflicts. Fix the test fixture or stop and report the conflict — **never** add spurious production behavior (such as emitting audit/activity-feed events on a no-op, or magic-number carve-outs) solely to keep an old test green.
- **Changing what a test pins is a contract change, not a fixture repair.** If your fix needs an existing assertion to change, or a fixture rewritten so the assertion means something else, find who decided the old behavior: `git log -S'<assertion text>' -- <test file>`, then the `.pm` task or ADR that commit names. Example of a rewritten fixture: repeated ids replaced with distinct ones, so a refusal no longer covers repeats. Unless that decision was plainly a mistake, or Render evidence for that exact surface contradicts it, report the finding under **Deferred** and ship nothing for it.
- **Commit hygiene:** use `refactor(...)` / `chore(...)` — never `fix(...)` — for pure refactors or constant deduplications.
- **Value bar (mandatory for tidy/maintenance routines: `rt-unify-duplicates`, `rt-flatten-abstractions`, `rt-normalize-abstractions`, `rt-simplify-logic`, `rt-prune-useless-tests`, `rt-remove-dead-code`):** A finding clears the bar only when it:
  1. fixes or prevents a concrete bug, or
  2. removes a real drift/regression hazard (copies that must change together and can drift apart, a structure that already caused bugs, or a genuinely hollow test/dead symbol sweep), or
  3. makes a unit that is genuinely hard to change clearly safer to change. Never ship on their own: a rename, removing a harmless alias, binding a repeated expression to a local, extracting a single-use helper, moving code without reducing coupling, or deduplicating a few stable lines (especially when a drift test already pins parity).
- **Batch cleanup & minimum PR threshold:** for pure cleanup/refactoring runs (no user-visible bug fix), sweep the full target scope and deliver the findings in **one batched PR/change** instead of opening separate tiny PRs per file. If the entire sweep yields only a single isolated cosmetic/cleanup edit of ≤15 changed lines with no bug risk, skip it and ship nothing.
- **Fix the whole invariant surface:** when fixing a logic invariant (e.g., rounding/total alignment, plan-vs-apply gating, redaction, authz enforcement), inspect **every sibling output, caller, and client consumer** of the same struct/contract in the same run (including `dashboard/`, `mobile/`, CLI, MCP, and sibling auth/validation helpers) so one invariant is fixed completely in one PR instead of split across follow-up PRs. Never copy a sibling pattern without verifying the sibling itself obeys the invariant.

## History & Deduplication (Git-First, No `ledger.md`)

Routine `ledger.md` files are retired — **never create or edit any `.claude/skills/*/ledger.md` file.** Use git history directly so every routine stays stateless, merge-conflict-free, and works in any sandbox (even when `gh` is disabled):

- **Check recent `origin/main` history before picking a target:** run `git log origin/main --since=14.days --author='bex agent' --stat --oneline` (and `git log origin/main --since=7.days --oneline -- <path>` on candidate files). Skip invariants or areas already fixed recently unless the underlying production code changed _after_ that commit.
- **Read what was rejected before picking a target.** A closed, unmerged `bex-agent/*` PR was rejected for a reason, and that reason lives only in its closing comment, not in git. Bex automations have `gh`. List the past 14 days' rejections: `gh pr list --state closed --author app/bex-co --search "closed:>=$(date -u -d '14 days ago' +%F)" --limit 100 --json number,title,mergedAt,files --jq '.[] | select(.mergedAt == null)'`. For any whose files or invariant overlap your candidate, read why: `gh pr view <n> --json comments --jq '.comments[-1].body'`. A rejected approach stays rejected, narrower or wider redos included. Drop the candidate unless your change removes the reason it was closed. Only skip this when `gh` is absent. `scripts/rt-pre-pr-check.sh` enforces it: it fails on any overlap until a commit trailer `Addresses-closed: #<n>` answers it, and the PR body must say how.
- **Rotate across candidates when `$ARGUMENTS` is empty:** because empty runs leave no commit in git history, never deterministically pick the exact same top-ranked unit on every run. Filter out units already touched by `bex agent` in the past 7 days (unless production code changed since), rank the remaining high-risk candidates, and pick across them by UTC time slot (e.g., index `$(date -u +%H) % N`) so consecutive runs audit distinct packages rather than looping on the same clean unit.
- **No persistent Deferred/Skipped files:** if a run produces no qualifying code change, leave the working tree clean, make no commit, open no PR, and list any **Deferred** or **Skipped** findings in the final report commentary only. When you are already shipping a fix and confirm a deliberate design invariant in that file, document it in a concise code comment rather than a rolling ledger.
- **Out-of-class findings:**
  - If you find a **real bug** outside this routine's class (user/caller-observable wrong behavior proved by a failing test), fix it in this run as its own `fix` commit with that test: a proven bug outranks maintenance findings.
  - Otherwise report out-of-class findings under **Deferred** in the final commentary and ship nothing for them.

## Board & Branch Freshness

- **Never work a `.pm` board item.** The board is `/loopx`'s queue, and a routine that takes a board item races the worker it was filed for. Find candidates in the code and git history; if a bug you found is already filed on the board, leave it to that worker and name the item in the report.
- **Check freshness before fixing a candidate:** read the cited lines on `origin/main` and run `git log origin/main --since=24.hours --oneline -- <files>` for the files it names. If it is already fixed or gone, skip it with that reason.
- **Never fold a main CI fix into a routine PR.** A check that fails on `origin/main` without your change is main's failure, not this run's. Per `AGENTS.md`, a main CI fix ships alone as `fix(ci)`, and only after `git log origin/main --since=24.hours --grep='fix(ci)'` confirms nobody already fixed it.

## Default Scope (Whole-Repo Production Code, Not a Fixed Module List)

- **Scope by exclusion, not a closed manifest or module list:** when `$ARGUMENTS` is empty, the default scope is **all production code in the repository** — across every language and directory (Go services/plugins, JS/TS apps/drivers, Python/shell scripts, and any future module or language).
- **Exclude non-production trees:** skip `examples/`, `**/testdata/**`, `**/fixtures/**`, `docs/`, `.pm/`, `.internal/`, `external/`, and generated code unless `$ARGUMENTS` explicitly targets them. Never rely on enumerating `go.mod` / `package.json` files to define scope (that both pulls in example/testdata fixtures and misses script or new-language trees).

## Verification & Pre-PR Gate

Verify every change with targeted checks before shipping, and leave module-wide suites to CI. Run one heavy command at a time — never two in parallel, never the same suite twice.

- **Pre-PR fast gate (required before pushing / opening a PR):** run `bash scripts/rt-pre-pr-check.sh origin/main`. Routines whose job is the tests themselves (`rt-prune-useless-tests`) pass `--allow-test-only`. The gate rejects empty diffs and any retired routine `ledger.md` additions/edits. Without the flag it rejects a diff that changes only tests. It also rejects a diff that overlaps a closed, unmerged `bex-agent/*` PR from the past 14 days, printing that PR's closing reason, until a commit trailer `Addresses-closed: #<n>` answers it. It checks `gofmt -l`, runs `golangci-lint` on touched production Go packages (skipping `examples/` and `testdata/` fixtures; module root discovered via nearest `go.mod` when the pinned binary is present), runs `eslint` on touched production JS/TS packages (nearest `package.json`), runs `shellcheck` on touched shell scripts, checks skill layout on `.claude/skills/` edits, runs `scripts/gitleaks.sh` when `gitleaks` is available, and rejects accidental `Bearer [REDACTED]` agent-redactor artifacts in added production source lines.
- **Go:** `gofmt -l` on touched files; from each touched Go module root (nearest `go.mod`), run `go build`, `go vet`, and `go test -count=1` on touched packages and their importers (`grep -rl '"<import path>"' --include='*.go'`). Run the pinned linter per touched module: `GOWORK=off "$(git rev-parse --show-toplevel)/lego/operator/bin/golangci-lint" run ./<pkg>/...` (`make golangci-lint` in `lego/operator` installs it).
- **JS/TS apps & packages:** from each touched package root (nearest `package.json`), run its targeted test runner (e.g., `yarn vitest related --run <changed files>`), `yarn eslint <changed files>`, and `yarn typecheck` when TypeScript changed.
- **Python / Shell / other languages:** run the touched unit tests (`python3 -m unittest ...`, `bash <script>.test.sh`, `shellcheck`, or the ecosystem's targeted test/lint command).
- **Markdown:** run `bash scripts/prettier-md.sh` on any markdown touched.
- **Leave module-wide suites to the gate** (`make lint`, `make test`, `go test ./...`, full `yarn test` or `yarn lint`): `/land`'s `scripts/ship-gates.sh` runs the affected suites against real Postgres, OpenFGA and OpenBao, and CI runs them on a PR.

## Report Format

Before shipping (or when ending with no changes), summarize in commentary using:

- **Candidates** — every candidate examined, one line each (`file:line`, what it is, verdict — including ones dropped at a glance).
- **Fixed** — `file:line` + what changes for a user or maintainer (never just "cleaner").
- **Deferred** — item + why.
- **Skipped** — finding + reason.
- **Gates** — exact commands run + outcomes.
