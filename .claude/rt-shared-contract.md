# Shared Contract for `rt-*` Maintenance Routines

Every `.claude/skills/rt-*/SKILL.md` routine follows this shared contract. Each skill adds only the scope, candidate-finding, proof, and verification rules specific to its defect class.

## Execution & Shipping

- A user request to run a routine authorizes the full cycle: plan, fix, verify, then invoke `$land` (Codex) or `/land` (Claude) directly in the same run. Honor explicit user limits such as audit-only or no-ship. A request to edit a skill does not authorize running the routine.
- **In a bex cloud agent session** (an automation's run, whose pushes reach only its own `bex-agent/*` branch), deliver through the session's pull request, as the platform's instructions say, instead of `/land`. Below, "PR" means that pull request; a run that lands on `main` has none, so what this file asks of the PR body goes in the commit message.
- Keep a concise execution plan in the conversation and update it as findings are confirmed. Continue into implementation without a planning approval pause. Do not create or file a `.pm` milestone/task as a prerequisite or substitute for fixing; use the board only if the user requests it.
- After verification passes, follow the skill's land phase without asking the user to invoke land separately. Preserve the land skill's branch, conflict-resolution, and safety rules.
- Fix confirmed findings directly in the working tree. If a fix cannot be finished safely in this run, revert only your partial work for that fix and record it under **Deferred** in the report — never leave the tree half-refactored.

## Value Bar & Anti-Noise Discipline

- **A run that ships nothing is a success.** Never pad a run with marginal edits, test-only PRs (a [class guard](#class-guards) is not one), or synthetic edge cases just to produce a commit or PR. Zero shipped changes beats a cosmetic or low-signal PR.
- **False-positive discipline:** if a finding is intentional, load-bearing, or ambiguous, skip it with a one-line reason — do not argue it into a change.
- **Never bend production code to appease a flawed test:** when a fix breaks an existing CI/unit test, determine whether the test fixture is stale/flawed (e.g., reusing mutated state across subtests) or whether intent genuinely conflicts. Fix the test fixture or stop and report the conflict — **never** add spurious production behavior (such as emitting audit/activity-feed events on a no-op, or magic-number carve-outs) solely to keep an old test green.
- **Changing what a test pins is a contract change, not a fixture repair.** If your fix needs an existing assertion to change, or a fixture rewritten so the assertion means something else, find who decided the old behavior: `git log -S'<assertion text>' -- <test file>`, then the `.pm` task or ADR that commit names. Example of a rewritten fixture: repeated ids replaced with distinct ones, so a refusal no longer covers repeats. Unless that decision was plainly a mistake, or Render evidence for that exact surface contradicts it, report the finding under **Deferred** and ship nothing for it. Triage closed #426, #544 and #548 for exactly this.
- **Commit hygiene:** use `refactor(...)` / `chore(...)` — never `fix(...)` — for pure refactors or constant deduplications.
- **Value bar (mandatory for tidy/maintenance routines: `rt-unify-duplicates`, `rt-flatten-abstractions`, `rt-normalize-abstractions`, `rt-simplify-logic`, `rt-prune-useless-tests`, `rt-remove-dead-code`):** A finding clears the bar only when it:
  1. fixes or prevents a concrete bug, or
  2. removes a real drift/regression hazard (copies that must change together and can drift apart, a structure that already caused bugs, or a genuinely hollow test/dead symbol sweep), or
  3. makes a unit that is genuinely hard to change clearly safer to change. Never ship on their own: a rename, removing a harmless alias, binding a repeated expression to a local, extracting a single-use helper, moving code without reducing coupling, or deduplicating a few stable lines (especially when a drift test already pins parity).
- **Batch cleanup & minimum PR threshold:** for pure cleanup/refactoring runs (no user-visible bug fix), sweep the full target scope and deliver the findings in **one batched PR/change** instead of opening separate tiny PRs per file. If the entire sweep yields only a single isolated cosmetic/cleanup edit of ≤15 changed lines with no bug risk, skip it and ship nothing.
- **Fix the whole invariant surface:** when fixing a logic invariant (e.g., rounding/total alignment, plan-vs-apply gating, redaction, authz enforcement), inspect **every sibling output, caller, and client consumer** of the same struct/contract in the same run (including `dashboard/`, `mobile/`, CLI, MCP, and sibling auth/validation helpers) so one invariant is fixed completely in one PR instead of split across follow-up PRs. Never copy a sibling pattern without verifying the sibling itself obeys the invariant.
- **One invariant per PR:** the whole surface of that invariant, and nothing beside it. A second behavior change riding along (a copy or display rule on another surface) is triage's to untangle and usually costs the whole PR (#538, #541). This governs fix runs: a tidy routine's cleanup sweep still batches its findings into one PR (the batch rule above), and a real bug found on the way rides along as its own `fix` commit with its test (Out-of-class findings), as #601 did.

### Class guards

Reading for every other place misses some: twelve PRs in four days each fixed one more text Postgres cannot store. So the third fix of one kind of bug, and each later one, brings a **class guard**: a test that lists every place of that kind and fails on one nobody has handled (`TestFreeTextColumnsAreClassified` in `lego/backend/internal/store` is one).

- `bash scripts/rt-pre-pr-check.sh --chains` prints the kinds fixed three times or more in the past 14 days: landed fixes whose summaries name each other's `#N`. Run it before picking a target.
- Name the earlier fixes of the same kind by `#N` in your commit message. When two or more have landed, the gate asks a `fix` commit for a line `Class-guard: <path of the test>`, and the diff must change that file.
- `Class-guard: none — <why>` passes too: a test already finds every place (name it), none can be written, or the fix is of another kind. Repeat the line in the PR body, where triage reads it.
- A guard may ship without a fix, and it is the one test-only PR this contract allows: for a printed kind that has no guard yet, name one of its `#N` and add the `Class-guard:` line. Look for an existing guard first, since a person may have written it.

## History & Deduplication (Git-First, No `ledger.md`)

Routine `ledger.md` files are retired — **never create or edit any `.claude/skills/*/ledger.md` file.** Use git history directly so every routine stays stateless, merge-conflict-free, and works in any sandbox (even when `gh` is disabled):

- **Check recent `origin/main` history before picking a target:** run `git log origin/main --since=14.days --author=bex-co --stat --oneline` (GitHub writes a merged session PR as `bex-co[bot]`; and `git log origin/main --since=7.days --oneline -- <path>` on candidate files). Skip invariants or areas already fixed recently unless the underlying production code changed _after_ that commit.
- **Read what was rejected before picking a target.** A closed, unmerged `bex-agent/*` PR was rejected for a reason, and that reason lives only in its closing comment, not in git. Bex automations have `gh`. List the past 14 days' rejections: `gh pr list --state closed --author app/bex-co --search "closed:>=$(date -u -d '14 days ago' +%F)" --limit 100 --json number,title,mergedAt,files --jq '.[] | select(.mergedAt == null)'`. For any whose files or invariant overlap your candidate, read why: `gh pr view <n> --json comments --jq '.comments[-1].body'`. A rejected approach stays rejected, narrower or wider redos included. Drop the candidate unless your change removes the reason it was closed. Only skip this when `gh` is absent. `scripts/rt-pre-pr-check.sh` enforces it: it fails on any overlap until a commit trailer `Addresses-closed: #<n>` answers it, and the PR body must say how.
- **Check open `bex-agent/*` PRs before picking a target.** `gh pr list --state open --author app/bex-co --json number,title,headRefName,files`. If one already changes your candidate's production files or invariant, it is triage's: pick another target or ship nothing. Several runs on one vein while the first PR waits produce duplicates (#539 beside #546) and stacked follow-ups. A genuinely different finding in the same files carries a commit trailer `Overlaps-open: #<n>`, and the PR body says why it is distinct. The gate enforces it for production files; tests, fixtures and locale catalogs don't count.
- **A bug hunt rotates across candidates when `$ARGUMENTS` is empty** (`rt-fix-logic-bugs`, `rt-fix-prod-crashes`; a tidy routine sweeps its whole scope instead, as the batch rule above says): because empty runs leave no commit in git history, never deterministically pick the exact same top-ranked unit on every run. Filter out units that command shows touched in the past 7 days (unless production code changed since), rank the remaining high-risk candidates, and pick across them by UTC time slot (e.g., index `$(date -u +%H) % N`) so consecutive runs audit distinct packages rather than looping on the same clean unit.
- **No persistent Deferred/Skipped files:** if a run produces no qualifying code change, leave the working tree clean, make no commit, open no PR, and list any **Deferred** or **Skipped** findings in the final report commentary only. When you are already shipping a fix and confirm a deliberate design invariant in that file, document it in a concise code comment rather than a rolling ledger.
- **Out-of-class findings:**
  - If you find a **real bug** outside this routine's class (user/caller-observable wrong behavior proved by a failing test), fix it in this run as its own `fix` commit with that test: a proven bug outranks maintenance findings.
  - Otherwise report out-of-class findings under **Deferred** in the final commentary and ship nothing for them.

## Board & Branch Freshness

- **Never work a `.pm` board item.** The board is `/loopx`'s queue, and a routine that takes a board item races the worker it was filed for. Find candidates in the code and git history; if a bug you found is already filed on the board, leave it to that worker and name the item in the report.
- **Check freshness before fixing a candidate:** read the cited lines on `origin/main` and run `git log origin/main --since=24.hours --oneline -- <files>` for the files it names. If it is already fixed or gone, skip it with that reason.
- **Ship from a fresh rebase:** `git fetch origin && git rebase origin/main` right before the gate, and never merge `main` into the branch. Every commit in the range must be this run's own work on top of the current base. A merge of main, or a base main later reverted, carries commits that are not the change under review (#530, #551). The gate refuses merge commits and a branch not based on its base. To update your own open PR after `main` moved, rebase and `git push --force-with-lease` to its `bex-agent/*` branch. That is this repository's one exception to the platform's "do not force-push", because the gate refuses a stale base; never force-push `main`.
- **Never fold a main CI fix into a routine PR.** A check that fails on `origin/main` without your change is main's failure, not this run's. Per `AGENTS.md`, a main CI fix ships alone as `fix(ci)`, and only after `git log origin/main --since=24.hours --grep='fix(ci)'` confirms nobody already fixed it.

## Settled Decisions — Do Not Reopen Without New Evidence

Each of these has already cost one or more PRs in triage. A candidate that reopens one needs evidence the earlier decision lacked (a Render artifact for that exact surface, a reachable caller path, a production report), named in the PR body. Otherwise skip it.

- **Error ladder:** authorization, then pure request validation, then plan and billing gates, then lookups and writes. Moving a gate ahead of authorization, or ahead of a pure check `main` judges first, is a reject (#428, #434, #549). Deferring only a lookup behind the gates qualifies (#569).
- **Untiered services:** the dashboard has no such state (w27/015). Every service bex-api creates stores a tier (`TestEveryCreateStoresATier`), and an App without one is a hand-applied manifest that no workspace shows, so `""` for a loaded service's plan is not reachable input. A dashboard branch, text or test for it is a reject. `null` or `undefined` means "not loaded yet", and the create form's `""` means "none picked yet": keep both. bex-api still reads an empty tier as not paid (`core.PaidPlan`) and its view still omits the plan; do not change either to answer `free`.
- **Inbound IP allow lists:** only an entry that masks to `0.0.0.0/0` opens a list. `::/0` never opens it for members reached over IPv4 (#554 closed, #555, #559). Non-canonical CIDR spellings in dashboard mirrors are below the bar unless a real client or stored rule produces them and a user-visible outcome is wrong (#560).
- **Unreachable input:** a field the CRD fixes by enum, or a case that needs more than the plan allows (101 web services in a Hobby project, which caps at 25), is not reachable input. A guard for it is a reject (#415, #453, #521).
- **Sandbox shared-filesystem mounts:** `/opt`, `/tmp` and `/var` are accepted, as Render accepts them. Only `/` and paths inside a system directory such as `/proc`, `/etc` or `/usr` are refused (#413, #523, #525).
- **Hobby billing email:** every write is refused on Hobby, whatever the address (ADR030 §9, #544).
- **Mobile resource actions:** mobile hides every non-allowed action, so a reason-only `KNOWN_REASONS` entry changes nothing (#565). Freshness work on the resource-action hook must keep the last fresh answer through a same-binding re-ask, and stamp an answer by the binding it was fetched for, never cached data under a new binding (#568, #574).
- **Postgres read-replica ids (`<primary>-ro-<key>`):** authorize on the primary (`resolveLiveTarget`). Then a read of the primary's shared spec or status answers the primary's state: allow list, users, credentials, parameters, exports, recovery (#557, #567, #614). A per-node read dials the replica itself, never the primary under the replica's name: insights, SQL queries, extensions, logs (#585, #590, #595, #605). Every primary-only write refuses a replica id with `POSTGRES_REPLICA_PRIMARY_ONLY` after authorization.
- **GitOps promotion:** the production branch was dropped (ADR132 revert). Promotion-guard fixes stay closed unless a promotion design returns to `main` (#550).

## Default Scope (Whole-Repo Production Code, Not a Fixed Module List)

- **Scope by exclusion, not a closed manifest or module list:** when `$ARGUMENTS` is empty, the default scope is **all production code in the repository** — across every language and directory (Go services/plugins, JS/TS apps/drivers, Python/shell scripts, and any future module or language).
- **Exclude non-production trees:** skip `examples/`, `**/testdata/**`, `**/fixtures/**`, `docs/`, `.pm/`, `.internal/`, `external/`, and generated code unless `$ARGUMENTS` explicitly targets them. Never rely on enumerating `go.mod` / `package.json` files to define scope (that both pulls in example/testdata fixtures and misses script or new-language trees).

## Verification & Pre-PR Gate

Verify every change with targeted checks before shipping, and leave module-wide suites to CI. Run one heavy command at a time — never two in parallel, never the same suite twice.

- **Pre-PR fast gate (required before pushing / opening a PR):** run `bash scripts/rt-pre-pr-check.sh origin/main`. Routines whose job is the tests themselves (`rt-prune-useless-tests`) pass `--allow-test-only`. The gate rejects empty diffs and any retired routine `ledger.md` additions/edits. Without the flag it rejects a diff that changes only tests, except a [class guard](#class-guards). It asks the third and later fix of one kind of bug for a `Class-guard:` line. It rejects merge commits in the range and a branch not based on the base. It also rejects a diff that overlaps a closed, unmerged `bex-agent/*` PR from the past 14 days, printing that PR's closing reason, until a commit trailer `Addresses-closed: #<n>` answers it, and a diff whose production files an open `bex-agent/*` PR already changes, until a trailer `Overlaps-open: #<n>` answers it. It checks `gofmt -l`, runs `golangci-lint` on touched production Go packages (skipping `examples/` and `testdata/` fixtures; module root discovered via nearest `go.mod` when the pinned binary is present), runs `eslint` on touched production JS/TS packages (nearest `package.json`), runs `shellcheck` on touched shell scripts, checks skill layout on `.claude/skills/` edits, runs `scripts/gitleaks.sh` when `gitleaks` is available, and rejects accidental `Bearer [REDACTED]` agent-redactor artifacts in added production source lines.
- **Go:** `gofmt -l` on touched files; from each touched Go module root (nearest `go.mod`), run `go build`, `go vet`, and `go test -count=1` on touched packages and their importers (`grep -rl '"<import path>"' --include='*.go'`). Run the pinned linter per touched module: `GOWORK=off "$(git rev-parse --show-toplevel)/lego/operator/bin/golangci-lint" run ./<pkg>/...` (`make golangci-lint` in `lego/operator` installs it).
- **JS/TS apps & packages:** from each touched package root (nearest `package.json`), run its targeted test runner (e.g., `yarn vitest related --run <changed files>`), `yarn eslint <changed files>`, and `yarn typecheck` when TypeScript changed.
- **Python / Shell / other languages:** run the touched unit tests (`python3 -m unittest ...`, `bash <script>.test.sh`, `shellcheck`, or the ecosystem's targeted test/lint command).
- **Markdown:** run `bash scripts/prettier-md.sh` on any markdown touched.
- **Leave module-wide suites to the gate** (`make lint`, `make test`, `go test ./...`, full `yarn test` or `yarn lint`): `/land`'s `scripts/ship-gates.sh` runs the affected suites against real Postgres, OpenFGA, OpenBao and Loki, and CI runs them on a PR and after a push to `main`.

## Report Format

Before shipping (or when ending with no changes), summarize in commentary using:

- **Candidates** — every candidate examined, one line each (`file:line`, what it is, verdict — including ones dropped at a glance).
- **Fixed** — `file:line` + what changes for a user or maintainer (never just "cleaner").
- **Deferred** — item + why.
- **Skipped** — finding + reason.
- **Gates** — exact commands run + outcomes.
