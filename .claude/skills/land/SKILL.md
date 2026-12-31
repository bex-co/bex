---
name: land
metadata:
  internal: true
description: "Commit pending work and push to origin/main, rebasing and resolving conflicts autonomously. Use when the user runs /land ($land in Codex) or asks to land main. Not Claude Code's built-in /ship, which opens a PR."
allowed-tools: Bash(git status:*), Bash(git pull:*), Bash(git fetch:*), Bash(git diff:*), Bash(git log:*), Bash(git add:*), Bash(git commit:*), Bash(git push:*), Bash(bash scripts/ops/push-main.sh:*), Bash(git branch:*), Bash(git rev-parse:*), Bash(git rebase:*), Bash(git show:*), Bash(git checkout:*), Bash(git reset:*), Bash(bash scripts/ship-gates.sh:*), Bash(gh run view:*), Bash(gh run rerun:*), Read, Edit, Grep, Glob
---

# Task: Land the current main branch

Commit any pending work, rebase onto `origin/main` (Step 4), pass the pre-push gates once (Step 5), and push to `origin/main` (Step 6). A push that loses the race to a newer `main` pulls again, reruns only the seconds-long fast gates and pushes; it never runs the suites again for main's new commits. A successful push is the end of the landing — do not watch CI, do not monitor the deploy, do not chase runs to green. Report the pushed HEAD and stop.

## Conflicts are yours to resolve — do not hand them back

A rebase or merge conflict is a normal part of landing, **not** a reason to stop. When one appears, resolve it yourself using the procedure in Step 4, validate the result, continue the rebase, and push. Never pause at a conflict to ask "how should I resolve this?", never list the conflicted files and wait, and never leave the rebase half-finished for the user to pick up.

The **only** conditions under which /land stops before the push are:

1. Not on `main` (Step 1).
2. Two sides of a conflict encode **materially different behavior** (not just different text), repository evidence — surrounding code, tests, docs, the commits on each side — cannot tell you which one is intended, and picking wrong would ship a real bug. Text-only disagreements, docs, comments, formatting, imports, generated output, lockfiles, and changes that simply coexist are never in this category.
3. Resolution needs credentials, generated artifacts, or external state you cannot produce locally.
4. The only way forward is a destructive action the safety rules forbid without confirmation.

Anything else — including many conflicted files, unfamiliar code, or a long rebase — you work through to completion. When you do stop, stop on exactly one narrow question with the evidence attached, and leave the worktree and rebase state intact.

## Session-aware mode

If you (the agent) made the pending changes yourself earlier in this conversation, you already know what changed and why — do **not** re-derive it from git:

- Skip the `git diff --stat` / `git diff --cached --stat` calls in Step 2. Run only `git status` as a sanity check.
- In Step 3, stage exactly the files you edited this session (by name) and write the commit message from your session knowledge.
- If `git status` shows modified/untracked files you did **not** touch this session, fall back to full inspection for those files (or ask the user) before staging anything beyond your own edits.

Only when the working tree contains changes you didn't make (fresh session, external edits) do the full Step 2 inspection.

## Step 1 — Verify branch

```bash
git branch --show-current
```

If not on `main`, **STOP** and ask the user whether to switch or abort. Do not silently switch branches.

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

If the working tree is clean and there's nothing to commit, skip Step 3: when commits are unpushed, still do Steps 4–6.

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

## Step 4 — Rebase onto `origin/main`

Rebase before the gate, so its one slow run tests your change on the newest `main` and the push only has to absorb what lands while it runs.

```bash
git pull --rebase origin main
```

Git refuses this while a tracked file has an uncommitted edit. If the edit is yours, commit it. If it is a teammate's, run `bash scripts/rebase-keep.sh` instead, here and in Step 6: it rebases your commits without touching an uncommitted file, or refuses and changes nothing. Never use `--autostash`: it can leave the teammate's edits in the stash, where nobody looks for them.

If the pull/rebase has conflicts, resolve them yourself and continue landing:

1. Inspect `git status`, the unmerged-file list (`git diff --name-only --diff-filter=U`), each combined diff, and relevant surrounding code/history. For difficult cases, inspect both index stages (`git show :2:<path>` and `git show :3:<path>`) and the commits being replayed.
2. Infer the intent of both sides and produce the smallest coherent merge that preserves both whenever possible. Follow current repository conventions and update dependent code, tests, generated outputs, or documentation when the combined result requires it. An add/add conflict under `.pm/wN/mN/` is two milestones that took one number, never one milestone to merge: keep main's, and give yours `python3 scripts/pm-next-free.py --worker wN`'s number, with its task ids, workstream line and links.
3. Do not resolve wholesale with `--ours`, `--theirs`, `--strategy=ours`, or by blindly choosing the newer side. Use a side-specific version only when inspection shows that it is the complete intended result for that file.
4. Remove all conflict markers, run the most relevant formatting, generation, and tests that are practical, and review the resolved diff for accidental loss.
5. Stage only the resolved paths explicitly, run `git rebase --continue` (with a non-interactive editor if needed), and repeat until the rebase completes.

Exhaust repository evidence and reasonable repairs before escalating. Escalate only under the stop conditions listed at the top of this skill: competing resolutions would materially change behavior and the intended choice cannot be inferred safely, or resolution requires unavailable credentials/external state. If you escalate, leave the worktree and rebase state intact, name the exact files and the competing semantics, and ask one narrow decision question — never a generic "what should I do?" Do not abort the rebase unless the user directs it.

## Step 5 — Run the pre-push gates once

A cold backend suite outlasts Bash's 10-minute foreground limit, so start the gate detached and wait for it, with Bash's timeout above the wait:

```bash
bash scripts/ship-gates.sh --detach origin/main
bash scripts/ship-gates.sh --wait 270
```

`--wait 270` returns when the run ends, or after 270 seconds. It exits 0 for a pass on the current `HEAD`'s tree, 1 for a failure or a pass for another tree, 2 while running: then run it again, as a request of its own, since a subagent's prompt cache lasts 5 minutes and chained waits outlast it. `--status` answers the same without waiting; do not poll with it, since each ask is a full model request. `--stop` ends a run you no longer want. If this session moves long commands to the background by itself, use a shorter wait, such as `--wait 110`. Read the verdict from that exit status or its `state=` and `exit=` lines, never from a pipeline such as `| tail`, whose exit status is the pipe's. A run on the same `HEAD` always runs fresh, which is how a flake is retried; after a fix commit, a suite whose inputs the fix left identical is reused and the backend reruns only the packages it reaches.

They report main's CI status and gate this push's own code. The code gates run in a detached worktree at `HEAD`, so uncommitted or in-progress edits neither break nor rescue the commit being pushed (the first run in a checkout builds that worktree from scratch):

- **Main is red: a warning, never a stop** (user decision 2026-10-21; see `AGENTS.md` Rules). When the newest completed run on `main` of `deploy (bex via Argo)` or of a test suite (`python3 scripts/ci_test_inputs.py --suites` lists them; each runs on pushes touching its inputs, batched after a pass) failed, the gate names it and still exits 0. Handle it this way, and never wait:
  1. **Fix CI first if you can.** Pause the work in hand, diagnose the red run (`gh run view <id> --log-failed`), and make the smallest correct fix. Commit it alone as `fix(ci): …` saying it fixes red main, run its gate as `bash scripts/ship-gates.sh --fixes-red-main origin/main` (the flag belongs to the gate script, not to `git push`), push it, then resume and land the paused work.
  2. **If it cannot be fixed now, land anyway.** That covers a fix that needs credentials, runner or host access, or a user decision; a red signal that is stale (already fixed, later runs cancelled); or an infra flake (rerun the failed jobs in the background, but do not wait for them). Say in the report what was red and what you tried.
  3. **Never wait for CI and never hold commits locally because main is red.**
- **A stop below that fails at `origin/main` too is this host's red main, not your push's defect.** Before you treat a failing suite as your own, run its failing test once at `origin/main` in a scratch copy (`git archive origin/main | tar -x -C <temp dir>`), never by stashing or switching this shared checkout. If the same test fails there, the host is red, though CI passes: fix it first in a lone `fix(ci): …` commit, as step 1 above says, then land the paused work. Only a host fix you cannot make in this session (a toolchain only the user may change) parks the work, with that fix as the gate.
- **The real-DB backend suite fails: a stop.** For a push touching `lego/backend/**`, `lego/types/**`, the seeded authz model (markdown excluded) or `scripts/backend_gate.py`, the gate runs independent packages in parallel. Packages that need shared services run four at a time against fresh CI-pinned Postgres, OpenFGA, OpenBao and Loki (`scripts/backend-test-deps.sh`), each test binary on a database of its own cloned from a migrated template (`testdb`, w22/m1209). Both groups set `BEX_TEST_REQUIRE_DEPS=1` so missing services fail the run. A failure here is this push's own defect: fix it properly, commit the fix, and run the gate again before pushing. If it cannot be fixed in this session, stop and report it.
- **The dashboard checks fail: a stop.** For a push touching `dashboard/**` (markdown excluded), the backend's GraphQL schema, which the dashboard's types are generated from, or a `VITE_*` build arg of the dashboard's image in `deploy.yml`, the gate runs `yarn lint` (typecheck, eslint, knip) whole and the tests the push can reach: `vitest related` on its changed `src/` files plus every test that reads a file from disk, or the full `yarn test` when it changes config, dependencies or `src/test/` (`scripts/dashboard_test_selection.py`). Unless the push changes only tests, it then runs `yarn build`, with the image's own `VITE_*` settings, and `yarn test:built-server`, the check the dashboard image build fails on (w36/014). About a minute warm, and one more for the build; dashboard-test.yml runs the full suite on `main`. A failure here is this push's own defect, handled like the backend suite (w6/m159).
- **The CLI checks fail: a stop.** For a push touching a path `.github/workflows/cli-test.yml` runs on (read from the workflow, so `lego/cli/**`, `scripts/ops/bex-cli-*.sh`, the two CLI docs and the GraphQL documents and manifests its adapter tests read) that the backend suite does not already run, the gate runs that job's steps with `CI=true`, as a hosted runner sets it and as a plain local `go test` does not: `scripts/ops/bex-cli-validate.sh`, `go test ./...` in `lego/cli` and `go test ./internal/cliauth ./internal/api` in `lego/backend` (left to the backend suite when that runs). About 70 seconds for the CLI suite and 25 for the adapter packages. A failure is this push's own defect, one that shows only under `CI=true` included.
- **The operator tests fail: a stop.** For a push touching a path `.github/workflows/operator-test.yml` runs on (read from the workflow) or `scripts/operator_gate.py`, the gate runs the operator tests the push can reach (`scripts/operator_gate.py`): `internal/controller`'s Ginkgo suite, built once and run as CI's four shards at once, and the other tests of the packages it reaches, with the envtest control plane cached in `~/.cache/bex-envtest`. About 4 minutes with the suite and 1 without; CI keeps the `-race` job and the Docker-backed tests. A failure is this push's own defect. Before any suite, a push touching `lego/types/**`, an operator file with a `+kubebuilder` marker or the generator's settings must pass `make manifests generate` with nothing left to commit (about 3 seconds).
- **Another generated file is stale: a stop.** The gate also generates `lego/go.work.sum`, the authz `model.json`, the emails' `brand_gen.go` and the Kratos courier templates again when a push changes their inputs or the file, and the refusal names the command to run. A copy already stale at the merge base only warns (w34-routine/664).
- **Go lint or dead code fails: a stop.** For a push that changes Go code, a `go.mod`, `go.sum` or `go.work`, or a golangci config, the gate runs the Makefile's pinned golangci-lint on the packages it changes, refusing issues the merge base does not have (on unchanged lines too), and deadcode on the modules it touches (`scripts/go_lint_gate.py`). Heavy analyses on one machine take turns (`scripts/heavy_lock.py`), and a waiting one names what it waits for. deadcode is whole-module: a function this push left without a caller fails it even in a file the push did not change. go-lint.yml runs the full `make lint` after the push (w22/m1221).
- **A GitOps check fails: a stop.** For a push touching `deploy/gitops/`, `dashboard/deploy/`, `lego/operator/config/` or a file `scripts/gitops-validate.sh` reads, the gate runs that script and the alert-rule tests the push can break (`scripts/gitops_gate.py`), in about 40 seconds. The refusal shows the failing check's message and the command that runs it. A failure `main` has too, a tool this machine lacks and a network failure only warn; gitops.yml runs everything after the push (w7/m1099).
- **The mobile checks fail: a stop.** For a push touching a path `.github/workflows/mobile-test.yml` runs on (read from the workflow, markdown excluded), the gate regenerates the app's GraphQL types and refuses a stale result (run `yarn codegen` in `mobile/`), then runs `yarn test`, or only the unit tests when nothing under `mobile/` changed. About a minute and a half. CI bundles the apps.
- **The analytics suites fail: a stop.** For a push touching `scripts/cli-analytics.sql`, `scripts/product-analytics.sql`, `scripts/test_cli_analytics.py`, `scripts/test_product_analytics.py`, the Grafana values or an edited migration, the gate runs both suites as gitops.yml's `cli-analytics` job does, against a Postgres container of its own started from the digest that workflow pins (Docker is needed; about 20 seconds). The container is removed however the gate ends, and every Docker or test step is killed after 15 minutes (`BEX_SHIP_GATES_STEP_TIMEOUT`, in seconds).
- **A suite's trigger paths miss a file its tests read: a stop.** For a push touching a test source, a suite workflow (`python3 scripts/ci_test_inputs.py --suites`), a script one of them runs or `scripts/ci_test_inputs.py`, the gate checks that each suite's `paths` (push and pull_request alike) list every file outside its tree that its tests read. Add the missing path to both lists, or to the suite's `ignored` map in `scripts/ci_test_inputs.py` with the reason when the test only names it in a fixture or a message.
- **A pushed commit looks like it carries a credential: a stop.** Every push runs `scripts/gitleaks.sh` (the pinned gitleaks CLI with `.gitleaks.toml`) over `origin/main..HEAD`, and the findings print redacted. Remove the value from your unpushed commits, as for push protection below, and rotate it if it is real. If its shape is never a credential (an id, a digest, a protocol nonce), allowlist that shape in `.gitleaks.toml` with the reason, scoped to the rule that fired; never a path or a whole rule. A scan that cannot run is also a stop, because the repository is public and an unscanned push cannot be taken back.
- **A pushed commit's message carries a skip-CI marker: a stop.** `[skip ci]`, `[ci skip]`, `[no ci]`, `[skip actions]` or `[actions skip]` anywhere in a message, even quoted in the body, makes GitHub run no workflow for the whole push, so the secret scan and the test suites never see it. Rewrite your unpushed commits without it (for example `git reset --soft origin/main` and commit again).
- **A pushed backend migration numbers at or below `origin/main`'s highest: a stop.** `scripts/migration_order_guard.py` names each one. A rebase over a teammate's newer migration keeps yours at its old number, every fresh database still applies it, and a database already past that number (production) skips it for good (w4/701). Rename your unpushed migration's `.up.sql` above the highest on `origin/main`, update any test that reads it by name, and run the gates again. Never renumber a migration already on `origin/main`: repeat its DDL idempotently in a new, higher migration instead. It also names any `.down.sql`: a migration is its `.up.sql` alone, because the schema only moves forward (w22/m1224); delete the down file.
- **A push leaves an ADR018 divergence or a Render ledger row with no live owner: a stop.** `scripts/adr018-owners.py` and `scripts/render-ledger-owners.py` run at `HEAD` on every push, board-only ones included, and at the merge base when `HEAD` fails. Point each named row at the open or blocked item that owns the rest (file one with `/pm add`), or settle the row. An error the merge base has too is a warning (w1/307).
- **The push repeats a CI fix `main` already has: a warning, never a stop.** `scripts/ci_fix_overlap.py` names a `fix(ci)` commit from the last 12 hours that changes the same file as yours, after a rebase too. Read it: if it fixes the same failure, drop yours.
- **A pushed line names a workspace that is not bex's own: a warning, never a stop.** `scripts/workspace_id_guard.py` lists each `tea-` id the push adds under `.pm/` or `docs/` that `scripts/lib/first_party_workspaces.txt` does not hold and its line does not mark `(disposable)`. The repository is public ([the rule](../../../AGENTS.md)), so before the push mark a disposable QA or drill workspace, add a new bex fixture to the list, or hash or drop another tenant's id in your unpushed commits. Then land.

## Step 6 — Push; on a lost race, pull and push again

```bash
bash scripts/ops/push-main.sh
```

It pushes `HEAD` to `main`, and that is all it does while `main` takes direct pushes. When `main` requires a pull request ([runbook](../../../docs/runbooks/main-owner-review.md)), it opens one from a `land/<sha>` branch and pushes again, so your commits still land at once and keep their ids.

A non-fast-forward rejection means `main` moved while the gate ran. Do not run the suites again for it: pull, rerun the gate in the foreground and push, as one loop, until the push goes. Do not force-push to `main`.

```bash
git pull --rebase origin main && bash scripts/ship-gates.sh origin/main && bash scripts/ops/push-main.sh
```

A rebase that leaves this push's own change (its diff from `origin/main`) as it was reruns no suite: the gate says `this push's own change passed every suite at …`, and only the fast gates run (migration numbering, `.pm` board collisions, gitleaks, skip-CI markers, prettier, gofmt, links), in seconds, with golangci-lint again only for a module whose `.golangci.yml` or pinned version main changed. Main's newer commits are CI's to test, and the deploy tests them again before it builds an image; a clash they cause turns `main` red and is fixed forward, which never blocks a landing (user decision 2026-12-20). A rebase that needed a conflict resolved changes your own change, so the suites it reaches run again: resolve as in Step 4, and let that run finish as in Step 5.

**Exit 3, `WAITS FOR REVIEW`:** the push changes a path whose owners have to approve it (`.github/CODEOWNERS`), and its pull request stays open. Never work around it.

1. Take the waiting commits off local `main`, so that the next landing does not wait with them: `git fetch origin main && git reset --keep origin/main`. The `land/<sha>` branch holds them, and uncommitted edits stay. If Git refuses because such an edit is in the way, leave `main` as it is and say so.
2. Report the pull request and the owners the script names. After one of them approves, `gh pr merge <number> --squash` lands it, under a new commit id.

Everything in one push waits together, so land commits that touch no such path in a push of their own first.

If the clone has run `bash scripts/install-git-hooks.sh` (idempotent), a `pre-push` hook refuses a push to `main` whose tree has no recorded passing gate and says what to run; never `--no-verify`. `python3 scripts/loopx-guard.py pushcheck` shows the verdict ahead of the push.

If the push is rejected by **push protection** (`GH013: Repository rule violations found` naming `GITHUB PUSH PROTECTION` and a secret type, w3-routine/m365), a commit carries a credential in a format GitHub recognizes. Never follow the "allow the secret" URL, and never bypass it any other way.

1. Find the commit and path the refusal names. Do not print the value.
2. Rewrite your **unpushed** commits so the value is gone (for example `git reset --soft origin/main`, remove the value, and commit again). Never rewrite commits that are already on `origin/main`.
3. If the value is a real credential, treat it as exposed: rotate it (ADR019 §Decision 6) and update `.env` and GitHub secrets through `scripts/gh-secrets.sh`.
4. If it is a test fixture or a published test vector, change the fixture so it no longer matches the provider's format.
5. Run the gates and push again.

`main` itself refuses deletion and non-fast-forward pushes (ruleset `main history`). A deliberate history rewrite follows `docs/runbooks/main-history-rewrite.md`; it is never part of a landing.

## Step 7 — Report

Once the push succeeds, the landing is done. Print one line — the landed `HEAD` SHA + subject:

```
Landed: a1b2c3d feat: add tp-backend IDL + CLI
```

For a push that waits (Step 6, exit 3), print `Waiting: <pull request> needs an approval from <owners>` instead.

Do not watch CI runs, monitor the deploy, or report on them.

## Safety rules

- Never `git push --force` to `main`.
- Never `--no-verify` or skip hooks.
- Never `git reset --hard` or `git checkout .` without user confirmation.
- Investigate ambiguity using repository state and history before escalating. For untracked files, divergent history, or unexpected remote state, continue when the safe intent is evident; otherwise stop before destructive action and ask one narrow, evidence-backed question.

## Optional User Context

$ARGUMENTS
