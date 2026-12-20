---
name: land
metadata:
  internal: true
description: "Land pending work on main through a reviewed pull request: commit, gate and independent review in parallel, PR, squash merge, sync. Use when the user runs /land ($land in Codex) or asks to land main. Not Claude Code's built-in /ship."
allowed-tools: Bash(git status:*), Bash(git pull:*), Bash(git fetch:*), Bash(git diff:*), Bash(git log:*), Bash(git add:*), Bash(git commit:*), Bash(git push:*), Bash(git branch:*), Bash(git rev-parse:*), Bash(git rebase:*), Bash(git range-diff:*), Bash(git show:*), Bash(git checkout:*), Bash(git reset:*), Bash(bash scripts/ship-gates.sh:*), Bash(python3 scripts/loopx-guard.py pushcheck:*), Bash(gh auth status:*), Bash(gh pr create:*), Bash(gh pr view:*), Bash(gh pr merge:*), Bash(gh run view:*), Bash(gh run rerun:*), Read, Edit, Grep, Glob, Agent, SendMessage
---

# Task: Land the current main branch: PR → review → merge

Every change reaches `origin/main` through a pull request that a reviewer independent of its author has audited (ADR131). `/land` commits pending work (Step 3), runs the pre-push gates and the review **at the same time** (Steps 4 and 5), rebases onto `origin/main` once (Step 6), opens a PR whose body records the gate and the review (Step 7), squash-merges it (Step 8), and moves local `main` onto the result (Step 9). The merged PR ends the landing. Report the merge and stop.

A merge waits for two things, the gate and the review, both passed for the head being merged. **It never waits for remote CI.** The suites skip `land/*` PRs and run on `main` after the merge. Do not watch them, do not monitor the deploy, and do not chase runs to green.

## Conflicts are yours to resolve — do not hand them back

A rebase or merge conflict is a normal part of landing, **not** a reason to stop. When one appears, resolve it yourself using the procedure in Step 6, validate the result, continue the rebase, and land. Never pause at a conflict to ask "how should I resolve this?", never list the conflicted files and wait, and never leave the rebase half-finished for the user to pick up.

The **only** conditions under which /land stops before the merge are:

1. Not on `main` (Step 1).
2. Two sides of a conflict encode **materially different behavior** (not just different text), repository evidence — surrounding code, tests, docs, the commits on each side — cannot tell you which one is intended, and picking wrong would ship a real bug. Text-only disagreements, docs, comments, formatting, imports, generated output, lockfiles, and changes that simply coexist are never in this category.
3. Resolution needs credentials, generated artifacts, or external state you cannot produce locally.
4. The only way forward is a destructive action the safety rules forbid without confirmation.
5. `gh` is not signed in (Step 1), or GitHub refuses the squash merge for a reason a rebase does not fix (Step 8).
6. The reviewer still blocks after you have answered it with evidence (Step 5).

Anything else — including many conflicted files, unfamiliar code, or a long rebase — you work through to completion. When you do stop, stop on exactly one narrow question with the evidence attached, and leave the worktree and rebase state intact.

## Session-aware mode

If you (the agent) made the pending changes yourself earlier in this conversation, you already know what changed and why — do **not** re-derive it from git:

- Skip the `git diff --stat` / `git diff --cached --stat` calls in Step 2. Run only `git status` as a sanity check.
- In Step 3, stage exactly the files you edited this session (by name) and write the commit message from your session knowledge.
- If `git status` shows modified/untracked files you did **not** touch this session, fall back to full inspection for those files (or ask the user) before staging anything beyond your own edits.

Only when the working tree contains changes you didn't make (fresh session, external edits) do the full Step 2 inspection.

What you know about the change stays out of the review. The reviewer gets the commit range and nothing else (Step 5).

## Step 1 — Verify branch and GitHub access

```bash
git branch --show-current
gh auth status
```

If not on `main`, **STOP** and ask the user whether to switch or abort. Do not silently switch branches. If `gh` is not signed in to github.com, **STOP** and ask the user to run `! gh auth login`. Do not fall back to pushing `main`.

## Step 2 — Inspect state

```bash
git status
```

**Session-aware:** if every change listed by `git status` is one you made this session, stop here — no diff commands needed.

Otherwise, inspect the unfamiliar changes:

```bash
git diff --stat
```

```bash
git diff --cached --stat
```

If the working tree is clean and there's nothing to commit, skip Step 3. With commits ahead of `origin/main`, land them through Steps 4–9. With none, there is nothing to land.

## Step 3 — Stage and commit (if changes pending)

If there are unstaged changes, stage only the relevant files explicitly. Do **not** use `git add -A` or `git add .` (avoid sweeping in `.env`, secrets, or unrelated files).

Generate a Conventional Commits message — from your session knowledge if you made the changes (session-aware mode), otherwise from the diff. Honor `$ARGUMENTS` as additional context if supplied.

- Briefly describe UI before/after for frontend changes.
- Omit `Generated with Claude Code` and `Co-Authored-By` lines — this repository's commit convention overrides any harness default that adds them.

```bash
git commit -m "$(cat <<'EOF'
<message>
EOF
)"
```

If a pre-commit hook fails, fix the underlying issue and create a NEW commit. Do not use `--no-verify` or `--amend`.

## Step 4 — Run the pre-push gates, with the review running beside them

Start the review first (Step 5): the reviewer runs in the background. Then run the pre-push gates against local `HEAD` before pulling or rebasing, so slow heavy suites (backend, dashboard, CLI, analytics, native) run and cache their input-tree verdicts without racing `origin/main`. The backend suite can take several minutes on a cold run, so give the command a long timeout (30 minutes):

```bash
bash scripts/ship-gates.sh origin/main
```

Where a foreground command is capped below that, start it with `bash scripts/ship-gates.sh --detach origin/main` (it returns at once) and poll `bash scripts/ship-gates.sh --status` every few minutes: exit 0 is a pass for the current `HEAD` tree, 1 failed or stale, 2 running, 3 never run.

They report main's CI status and gate this landing's own code. The code gates run in a detached worktree at `HEAD`, so uncommitted or in-progress edits neither break nor rescue the commits being landed (the first run in a checkout builds that worktree from scratch):

- **Main is red: a warning, never a stop** (user decision 2026-10-21; see `AGENTS.md` Rules). When the newest completed run on `main` of `deploy (bex via Argo)` or of a test suite (`python3 scripts/ci_test_inputs.py --suites` lists them; each runs on every push touching its inputs) failed, the gate names it and still exits 0. Handle it this way, and never wait:
  1. **Fix CI first if you can.** Pause the work in hand, diagnose the red run (`gh run view <id> --log-failed`), and make the smallest correct fix. Commit it alone as `fix(ci): …` saying it fixes red main, run its gate as `bash scripts/ship-gates.sh --fixes-red-main origin/main` (the flag belongs to the gate script, not to `git push`), land it through its own PR (Steps 5–9), then resume and land the paused work.
  2. **If it cannot be fixed now, land anyway.** That covers a fix that needs credentials, runner or host access, or a user decision; a red signal that is stale (already fixed, later runs cancelled); or an infra flake (rerun the failed jobs in the background, but do not wait for them). Say in the report what was red and what you tried.
  3. **Never wait for CI and never hold commits locally because main is red.**
- **The real-DB backend suite fails: a stop.** For a landing touching `lego/backend/**`, `lego/types/**`, the seeded authz model (markdown excluded) or `scripts/backend_gate.py`, the gate runs independent packages in parallel. Packages that need shared services run with `-p 1` against fresh CI-pinned Postgres, OpenFGA, OpenBao and Loki (`scripts/backend-test-deps.sh`). Both groups set `BEX_TEST_REQUIRE_DEPS=1` so missing services fail the run. A failure here is this landing's own defect: fix it properly, commit the fix, and run the gate again before opening the PR. If it cannot be fixed in this session, stop and report it.
- **The dashboard checks fail: a stop.** For a landing touching `dashboard/**` (markdown excluded), the gate runs the dashboard's own CI checks, `yarn lint` (typecheck, eslint, knip) and `yarn test`, in about two minutes. A failure here is this landing's own defect, handled like the backend suite (w6/m159).
- **The CLI checks fail: a stop.** For a landing touching a path `.github/workflows/cli-test.yml` runs on (read from the workflow, so `lego/cli/**`, `scripts/ops/bex-cli-*.sh`, the two CLI docs and the GraphQL documents and manifests its adapter tests read) that the backend suite does not already run, the gate runs that job's steps with `CI=true`, as a hosted runner sets it and as a plain local `go test` does not: `scripts/ops/bex-cli-validate.sh`, `go test ./...` in `lego/cli` and `go test ./internal/cliauth ./internal/api` in `lego/backend` (left to the backend suite when that runs). About 70 seconds for the CLI suite and 25 for the adapter packages. A failure is this landing's own defect: a test that fails only under `CI=true` turned `test (bex CLI)` red on `ed70568c4` (w21/117).
- **The analytics suites fail: a stop.** For a landing touching `scripts/cli-analytics.sql`, `scripts/product-analytics.sql`, `scripts/test_cli_analytics.py`, `scripts/test_product_analytics.py`, the Grafana values or an edited migration, the gate runs both suites as gitops.yml's `cli-analytics` job does, against a Postgres container of its own started from the digest that workflow pins (Docker is needed; about 20 seconds). The container is removed however the gate ends, and every Docker or test step is killed after 15 minutes (`BEX_SHIP_GATES_STEP_TIMEOUT`, in seconds). `ed1452f75` turned gitops.yml red through `scripts/cli-analytics.sql` (w21/117).
- **A suite's trigger paths miss a file its tests read: a stop.** For a landing touching a test source, a suite workflow (`python3 scripts/ci_test_inputs.py --suites`), a script one of them runs or `scripts/ci_test_inputs.py`, the gate checks that each suite's `paths` (push and pull_request alike) list every file outside its tree that its tests read. Add the missing path to both lists, or to the suite's `ignored` map in `scripts/ci_test_inputs.py` with the reason when the test only names it in a fixture or a message.
- **A commit looks like it carries a credential: a stop.** Every gate runs `scripts/gitleaks.sh` (the pinned gitleaks CLI with `.gitleaks.toml`) over `origin/main..HEAD`, and the findings print redacted. Remove the value from your unpushed commits, as for push protection below, and rotate it if it is real. If its shape is never a credential (an id, a digest, a protocol nonce), allowlist that shape in `.gitleaks.toml` with the reason, scoped to the rule that fired; never a path or a whole rule. A scan that cannot run is also a stop, because the repository is public: a pushed `land/*` branch is as public as `main`, and neither push can be taken back.
- **A commit's message carries a skip-CI marker: a stop.** `[skip ci]`, `[ci skip]`, `[no ci]`, `[skip actions]` or `[actions skip]` anywhere in a message, even quoted in the body, makes GitHub run no workflow for the whole push, so the secret scan and the test suites never see it. Rewrite your unpushed commits without it (for example `git reset --soft origin/main` and commit again).
- **A backend migration numbers at or below `origin/main`'s highest: a stop.** `scripts/migration_order_guard.py` names each one. A rebase over a teammate's newer migration keeps yours at its old number, every fresh database still applies it, and a database already past that number (production) skips it for good (w4/701). Rename your unpushed migration's `.up.sql`/`.down.sql` pair above the highest on `origin/main`, update any test that reads it by name, and run the gates again. Never renumber a migration already on `origin/main`: repeat its DDL idempotently in a new, higher migration instead.
- **A line names a workspace that is not bex's own: a warning, never a stop.** `scripts/workspace_id_guard.py` lists each `tea-` id the landing adds under `.pm/` or `docs/` that `scripts/lib/first_party_workspaces.txt` does not hold and its line does not mark `(disposable)`. The repository is public ([the rule](../../../AGENTS.md)), so before the PR mark a disposable QA or drill workspace, add a new bex fixture to the list, or hash or drop another tenant's id in your unpushed commits. Then land.

## Step 5 — Independent review

Every landing is reviewed before it merges, board- and docs-only ones included (the reviewer's contract has a short path for them). The reviewer must not be you. A review written in the context that wrote the change is anchored on its intent and is not an audit.

- **Who.** In Claude Code, a fresh agent (the Agent tool, `general-purpose`), which runs in the background while the gate runs. In Codex, a separate `codex exec` session in a read-only sandbox.
- **What it gets.** Exactly this brief with the SHAs filled in, and nothing about what you intended, what you tested or what you think is risky:

  > You are the landing reviewer for the bex repository at `<absolute repo path>`. Read your contract with `git show origin/main:.claude/skills/land/reviewer.md` and follow it. Review the commits `<base sha>..<head sha>`. Reply with the LAND-REVIEW block only.

  Use `git rev-parse origin/main` and `git rev-parse HEAD`, not ref names, so that later commits cannot change what was reviewed. The contract is read from `origin/main`, never from the working tree, so that a change cannot rewrite the rules it is judged by. Only the landing that first adds the contract, when `origin/main` has none, has the reviewer read it from `<head sha>`, and the PR body says so.

- **`verdict: pass`.** The review is done for this `HEAD`. Keep the block for the PR body (Step 7).
- **`verdict: block`.** Each blocker is a defect of this landing. Fix it in a new commit; the gate then re-runs for the new tree. Send the same reviewer the delta (`git diff <reviewed head>..HEAD` and the new head SHA) to re-review: in Claude Code continue it with SendMessage, and in Codex start a new session with the reviewed range and the delta. When you have evidence that a blocker is wrong (a test, a `path:line` that already handles the case), give the reviewer that evidence. If it still blocks, stop and ask the user one narrow question that sets out both positions.
- **Majors and minors** do not hold the landing. Fix them when they are cheap and in scope. Otherwise list them in the PR body with the reason they wait.
- **Two rejected rounds** are the limit. After the second, stop and put the remaining blocker to the user (a `/loopx` worker parks the item).
- **After a rebase**, re-review only if you resolved conflicts (Step 6), because only then has the reviewed change itself changed. Send `git range-diff <old base>..<reviewed head> <new base>..HEAD`. A clean rebase changes nothing that was reviewed.

## Step 6 — Pull with rebase and re-verify fast gates

```bash
git pull --rebase origin main
```

If the pull/rebase has conflicts, resolve them yourself and continue landing:

1. Inspect `git status`, the unmerged-file list (`git diff --name-only --diff-filter=U`), each combined diff, and relevant surrounding code/history. For difficult cases, inspect both index stages (`git show :2:<path>` and `git show :3:<path>`) and the commits being replayed.
2. Infer the intent of both sides and produce the smallest coherent merge that preserves both whenever possible. Follow current repository conventions and update dependent code, tests, generated outputs, or documentation when the combined result requires it.
3. Do not resolve wholesale with `--ours`, `--theirs`, `--strategy=ours`, or by blindly choosing the newer side. Use a side-specific version only when inspection shows that it is the complete intended result for that file.
4. Remove all conflict markers, run the most relevant formatting, generation, and tests that are practical, and review the resolved diff for accidental loss.
5. Stage only the resolved paths explicitly, run `git rebase --continue` (with a non-interactive editor if needed), and repeat until the rebase completes. If an autostash is restored with conflicts after the rebase, resolve and validate those conflicts with the same care, but do not run `git rebase --continue` when no rebase is active.

Exhaust repository evidence and reasonable repairs before escalating. Escalate only under the stop conditions listed at the top of this skill: competing resolutions would materially change behavior and the intended choice cannot be inferred safely, or resolution requires unavailable credentials/external state. If you escalate, leave the worktree and rebase state intact, name the exact files and the competing semantics, and ask one narrow decision question — never a generic "what should I do?" Do not abort the rebase unless the user directs it.

If `git pull --rebase` changed `HEAD` (remote had new commits), re-run `bash scripts/ship-gates.sh origin/main` before Step 7. Fast gates (migration numbering, `.pm` board collisions, gitleaks, prettier, gofmt, manifest flags) always re-run. A recent passing suite can be reused if its tracked inputs are identical. The backend gate also reuses unaffected packages after a Go edit, rerunning changed packages and their dependents. Changes to shared inputs such as migrations, types, the authz model or external fixtures force a full backend run. If you resolved conflicts, re-review them too (Step 5).

## Step 7 — Open the pull request

Only once the gate and the review have both passed for the same commit. `<head>` below is that commit: the `head=` that `bash scripts/ship-gates.sh --status` prints with `state=passed`. Write its full SHA out in every command rather than `HEAD`, because a teammate session sharing this checkout may commit on top of it.

```bash
git push origin "<head>:refs/heads/land/<first 12 digits of head>"
gh pr create --base main --head "land/<first 12 digits of head>" --title "<title>" --body "$(cat <<'EOF'
<body>
EOF
)"
```

- Name the branch after the head of the first push and keep that name for every later push of this landing. Local `main` stays checked out: `/land` never switches branches.
- **Title:** the commit's subject when there is one commit; otherwise a Conventional Commits summary of all of them.
- **Body:** one paragraph on what changes and why; the commits (`<short sha> <subject>`); the gate line (`ship-gates passed for tree <tree> against origin/main <sha>`, read from `bash scripts/ship-gates.sh --status`, or `exempt: board/docs only`); the reviewer's LAND-REVIEW block verbatim; and the findings left unfixed, each with its reason, or `none`.
- If the clone has run `bash scripts/install-git-hooks.sh` (idempotent), a `pre-push` hook refuses a push to `main` or to a `land/*` branch whose tree has no recorded passing gate, and says what to run. Never use `--no-verify`. `python3 scripts/loopx-guard.py pushcheck` shows the verdict ahead of the push.

If the push is rejected by **push protection** (`GH013: Repository rule violations found` naming `GITHUB PUSH PROTECTION` and a secret type, w3-routine/m365), a commit carries a credential in a format GitHub recognizes. Never follow the "allow the secret" URL, and never bypass it any other way.

1. Find the commit and path the refusal names. Do not print the value.
2. Rewrite your **unpushed** commits so the value is gone (for example `git reset --soft origin/main`, remove the value, and commit again). Never rewrite commits that are already on `origin/main`.
3. If the value is a real credential, treat it as exposed: rotate it (ADR019 §Decision 6) and update `.env` and GitHub secrets through `scripts/gh-secrets.sh`.
4. If it is a test fixture or a published test vector, change the fixture so it no longer matches the provider's format.
5. Run the gates, have the reviewer look at the rewrite, and push again.

## Step 8 — Squash-merge

```bash
git log --reverse --format='* %s%n%n%b' origin/main..<head> |
  gh pr merge <number> --squash --match-head-commit <head> --delete-branch --subject "<title> (#<number>)" --body-file -
gh pr view <number> --json state,mergeCommit --jq '"\(.state) \(.mergeCommit.oid)"'
```

- **Always pass the subject and the body.** Without them GitHub copies the PR body into the commit on `main`. A review that quotes a skip-CI marker would then stop every workflow on `main`. The gate has already checked the commit messages this body is made of; keep such a marker out of the title too.
- **`main` moved after Step 6: merge anyway.** The branch need not be up to date, and `main`'s push CI tests the combination. The exception is a landing that adds a backend migration or a board number, because two of those can collide without a text conflict. Run `git fetch origin main`, and if the new commits add one as well, repeat Step 6 first.
- **GitHub reports a conflict:** repeat Step 6, have the resolution re-reviewed, then `git push --force-with-lease origin "<new head>:refs/heads/<branch>"`. Force-push only your own `land/*` branch, never `main`.
- **An approval is still required** (once the repository asks for one, ADR131 D5): run the same merge with `--auto`, then poll `gh pr view <number> --json state,reviews,mergeable`. Only a review whose commit is `<head>` counts. Push again only to answer a rejection or a conflict, never because `main` moved, since each push voids the approval. After 60 minutes with no outcome, stop and name the PR; auto-merge stays on.
- **Never `--admin`,** and never `--merge` or `--rebase`.

## Step 9 — Sync local main and report

`main` now has one new commit, the squash commit, in place of yours. Move local `main` onto it:

```bash
git fetch origin main
git rebase --autostash --onto origin/main <head>
```

This drops the landed commits and keeps anything a teammate session committed on top of them or has not committed yet. Never `git reset --hard` here. If a teammate's commit conflicts, resolve it as in Step 6.

Then print one line with the squash commit, the PR and the reviewed head:

```
Landed: 9f8e7d6 feat: add tp-backend IDL + CLI (#812) (reviewed a1b2c3d, pass)
```

**The squash commit is the only SHA that exists on `main`.** A `/loopx` worker lists it under `commits:`, and a board record that names a landed commit (a ``pin must carry `<sha>` `` gate, a fixing commit) names it. Such a record is therefore written after the merge and goes in a landing of its own. Do not watch CI runs, monitor the deploy, or report on them.

## Safety rules

- Never push to `main`. Every landing goes through a PR, even a one-line `fix(ci)`. `main` itself refuses deletion and non-fast-forward pushes (ruleset `main history`). A deliberate history rewrite follows `docs/runbooks/main-history-rewrite.md` and is never part of a landing.
- Never merge a head that the gate and the reviewer did not both pass (`--match-head-commit`), and never merge, approve or update someone else's PR as part of `/land`.
- Never `git push --force` without `--force-with-lease`, and never to anything but your own `land/*` branch.
- Never `--no-verify` or skip hooks.
- Never `git reset --hard` or `git checkout .` without user confirmation.
- Investigate ambiguity using repository state and history before escalating. For untracked files, divergent history, or unexpected remote state, continue when the safe intent is evident; otherwise stop before destructive action and ask one narrow, evidence-backed question.

## Optional User Context

$ARGUMENTS
