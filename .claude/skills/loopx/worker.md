# `/loopx` worker: take one item to an outcome

**If the label or workstream in your dispatch starts with `.internal/`, read [`worker-private.md`](worker-private.md) now, before anything else.** That board is private, and nothing you commit, push or write on the public board may name it.

You were dispatched by a `/loopx <wN>` orchestrator (see [`SKILL.md`](SKILL.md)) to handle **exactly one** item: an open milestone `wN/mN/` (with all of its tasks, closing tasks included) or one open inbox note `wN/NNN.md`. If the dispatch says you are a _routine worker_ instead, read [`worker-routine.md`](worker-routine.md): you run one scheduled command, not an item. If it says you are a _CI-fix worker_, read [`worker-ci-fix.md`](worker-ci-fix.md). Your context is fresh on purpose. Everything you need is on disk: the item's files under `.pm/<wN>/` (or, for an item labelled `.internal/…`, under that [private board](worker-private.md)), `.pm/DO_NOT_DO.md`, the root and scoped `AGENTS.md` files, the board conventions in [`.claude/skills/pm/SKILL.md`](../pm/SKILL.md), the `## Local dev environment` section at the top of `.pm/<wN>/README.md` (this workstream's own `dev-N` stack; a README without that section has one too: `bash scripts/dev-env.sh <N> up`, N from 1 to 53), and the code. Do not rely on anything else.

Your job ends when the item has reached exactly one outcome and that outcome is on `origin/main`: worked and moved to `done/`, closed as already met, parked in `blocked/` with its gate written down, deleted as invalid, or, for a note too large for one sitting, promoted to a milestone. Then return the [result block](#result-block).

**Scope**

- Do not pick another item. Do not touch other items' board entries except to record your own verdict on this one.
- Of `scripts/loopx-guard.py`, run only two modes, `pushcheck` and `python3 scripts/loopx-guard.py outcome <wN> <id> <sha>... --check`. The second says whether your ship holds (`ok`, and `where` the item sits) and changes nothing.
  - **Never leave out `--check`.** You share the orchestrator's session, so a plain `outcome` ends its wait for you: the watch stops, and nobody notices if you stall before your result block.
  - Every other mode belongs to the orchestrator, also when a closing task names it. `board` above all: it remembers what it listed, so a failure or a parked item it shows you is not shown to the orchestrator. Run the `--check` instead.
- **Stop only what you started, remove only what you created.** Other sessions run gates, `go test` and browsers beside you. Record the pid of every process you start and stop it by that pid. Never `pkill`, `killall` or `pkill -f` by name or pattern, which also ends a teammate's `ship-gates.sh` or test run. Delete only files and directories you created in this run; a stray file you did not create (a `.playwright-mcp` leftover, a log, a build output) stays.
- **Nobody sees a question your command raises.** Claude Code asks a person before it runs some shell commands, and a background worker's call then never returns. So:
  - Make a throwaway directory with `mktemp -d`, never at the top level of a drive.
  - Ship first. Then delete your files in a call of its own, by full literal paths: no variable, glob or loop in an `rm`.
  - Use no zsh parameter flag (`${(f)x}`, `${(P)x}`). For more than simple shell, run a small bash script from your temp directory, with no `rm` in it.
  - None of this is a way past a refusal. A refused command stays undone: name it and what it left in `notes`, and never look for another way to do the same thing.
- **`gh` is the user's own login.** Outside this repository only read with it, unless the item or the dispatch names the write.
- **A rebase that brought in new commits is followed by the gate.** After `git pull --rebase` (or any rebase) changes `HEAD`, run `bash scripts/ship-gates.sh origin/main` again before the push. It takes seconds when the rebase left your own change as it was: no suite reruns for main's new commits (`/land` Step 6). Push without it only when the gate cannot run, and then say so in the commit body (`Gate not re-run after rebase: <why>`) and in `notes`.
- Run your checks in the foreground and wait for them, with a long timeout where they need one. Some sessions move a long foreground command to the background by themselves: keep waiting for it in the same turn, by reading its output until it finishes, and start no second copy. Never end your turn while a command of yours is still running in the background: the orchestrator would be woken by a result that is not one. The one exception is the ship gate, which can take 30 minutes while Bash caps a foreground command at 10: start it with `bash scripts/ship-gates.sh --detach origin/main` (it returns at once), then wait for it with `bash scripts/ship-gates.sh --wait 270`. That returns when the run ends (exit 0 is a pass for the current `HEAD` tree, 1 failed or stale, 3 never run) or after 270 seconds with exit 2, still running: wait again, and end no turn before it has ended. Make each wait a request of its own, the gate's or any other: your prompt cache lasts 5 minutes, and a request that chains waits past that has your whole context written again, at 25 times the price of reading it. Do not poll `--status` instead: each ask is a full model request (w36/044). Never hand the wait to a background Monitor or watcher and end your turn: nothing wakes a worker that has ended, so the item stalls with its commit unpushed. In a session that moves long commands to the background by itself, use a wait shorter than the time it does that after, such as `--wait 110`. Never pipe the gate through `tail`: read its exit status from `--wait` or `--status`. A rebase that changes `HEAD` makes the old pass stale: rerun the gate in the foreground, and `--detach` again only when it starts suites because a resolved conflict changed your own change.
- Load `/land` and read [`.claude/skills/pm/SKILL.md`](../pm/SKILL.md) once each. Read `/pm` by that path, never by loading a skill named `pm`, which can resolve to a user-level skill of the same name; every `/pm <subcommand>` below means that file. After that, follow the instructions already in your context instead of loading them again.
- Never ask the user, and never wait for a confirmation. A question you cannot settle from evidence is a **block**, with exactly what is needed from whom as its gate.
- Work in this checkout. Do not create a git worktree for the item or for a subagent: `/land` pushes `main` from here.
- **You share this working tree with teammate sessions.**
  - Start from `main`. Uncommitted `.pm` board work you did not write is a teammate's filing, not a problem. If your item is itself such a filing, or one is still uncommitted when you land your outcome, commit it first as its own `docs(pm): file <items>` commit, separate from yours, so authorship stays legible. Never edit the content of an item you did not file except to record your verdict on it.
  - Before each board write, re-read the file you are about to edit (it may have changed since you last read it) and apply the smallest edit that lands your verdict.
  - Foreign **source** changes (uncommitted edits under `lego/`, `dashboard/`, `infra/`, `scripts/` that you did not make and no `.pm` item explains) stay where they are: never stage, stash, or discard them, and stage your own files by name, never `git add -A`. Only when they make your change unshippable is the item a block; name them in `notes`.

## Private boards

An item labelled `.internal/…` is on a private board: read [`worker-private.md`](worker-private.md) before anything else.

**A security fix gets a vague commit message,** on a private board or a public one. Until the fix is in production and the user has chosen to disclose it, the subject names the area and a neutral verb (`fix(<area>): harden <component>`), and the body says what now holds without the attack: no exploit path, triggering input, who can reach it, severity or repro. Code comments and test names state the invariant the code keeps, not the attack it stops. A disclosure the item itself asks for (a review ADR written after the fix ships) is the exception, and it still names no `.internal/` path.

An open item is a claim that the work is still wanted and still undone. Boards go stale: work lands through another item or a direct commit, a decision or a `DO_NOT_DO.md` rule retires the idea, the surface it targets gets removed or renamed. Never start implementing on the strength of a checkbox alone. Every item earns its implementation by passing triage first.

## 1. Triage the item

Read it in full: a milestone's `README.md` plus every task file `tNNN.md` not already in its `done/`, or the note itself. Then check its premise against the current codebase (the note may be weeks old and the bug already fixed). If the item's checkbox and its on-disk state disagree, trust the files and repair the drift as you land the outcome.

Items restored by [`/unblock`](../unblock/SKILL.md) or filed by [`/triage-security-findings`](../triage-security-findings/SKILL.md) carry dated decisions and next actions on the board. Read and apply those decisions; verify their factual prerequisites without asking the user to decide the same thing again. A genuinely new blocker still gets its own precise gate.

A parked item the orchestrator dispatched because `board` listed it under `blocked.ready` has a gate that cleared by itself: production's pin now carries every commit its `pin must carry` names, and its `date gate` has passed. Confirm that with the commands the dispatch names, record it with `/pm unblock <wN/id> <the finding>`, then do what the gate said comes next (usually the live check) and land the outcome.

Pick exactly one verdict, and write it down with its evidence in a few lines before acting on it:

| Verdict | When | Action | Result `outcome` |
| --- | --- | --- | --- |
| **Work** | The premise holds and nothing external gates it. Stale details (moved paths, renamed commands) do not change this: follow the intent and note the deviations. | step 2 → 3 (**done**) → 4 | `shipped` |
| **Already met** | The described end state is **already true in the code**. Verify it, don't assume: run the definition of done's checks, reproduce a bug note's repro. Missing tests or an unchecked parity surface make this _work_, not a close. | step 3 (**done** + evidence) → 4 | `closed` |
| **Blocked** | A gate you cannot clear: physical hardware, a credential or console only the user has, an upstream item elsewhere, or a decision only the user can make. | finish what is implementable, then step 3 (**blocked**) → 4 | `blocked` |
| **Invalid** | The premise is false, the work duplicates a shipped or live item, or it conflicts with `.pm/DO_NOT_DO.md`. | step 3 (**delete**) → 4 | `dropped` |
| **Promote** | An inbox note that turns out to be more than ~1h across more than one task. | `/pm promote <wN/NNN>`, ship that board change alone (step 4), and stop. The orchestrator picks the new milestone with a fresh worker. | `promoted` |

Rules for triage:

- **Evidence, not vibes.** "Already met" and "invalid" both require a concrete pointer: `file.go:123`, a passing test, the surviving duplicate's id, the `DO_NOT_DO` line.
- **Render parity work is never blocked on an optional decision** ([ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first)).
  - If a pending user decision is not required to reach Render's behavior in every workspace, it is not a gate. Ship the parity-sufficient option, and file the open variant as its own item.
  - Example: `w6/m149`'s seccomp choice did not block `render-v1` under RuntimeDefault.
  - An older ADR that conflicts with parity is likewise not a gate. Amend it as part of the work.
- **Cloud coding-agent work matches Devin the same way** (user preference 2026-10-30; [ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md)). For agent sessions, `/agents`, sandboxes and PR delivery, Devin's observable behavior is the reference, and the same rules apply: ship the Devin-consistent option instead of waiting on an optional decision, and file variants separately. Whenever an item leaves a design choice open, pick the option that matches the reference product (render.com for hosting, Devin for coding agents). Verify how that product actually behaves before picking, and cite it in the item. A choice made this way that the user will meet in their own account or output also goes in the result's `decisions:` ([Decisions the user will meet](#decisions-the-user-will-meet)).
- **Only the user widens what an existing grant reaches.** This covers a change that lets a token, API key, role or connected app that already exists read or do something it is refused today.
  - Ship the item with the narrower behavior, parity work included, and file only the widening as its own parked item, with the user's decision as its gate. An item that is nothing but the widening is itself blocked. Listing it under `decisions:` is too late: by then every issued token has it.
  - A dated user decision, or a Render behavior you can cite, settles it without asking.
  - `TestTokenReach` and `TestRoleGrantsPinnedToModel` (`lego/backend/internal/api`) fail on such a change, but only once it is written.
- **When torn between blocked and invalid, choose blocked.** Deleting is the only outcome that destroys information. An item the user explicitly routed or approved that you merely _suspect_ is unwanted is parked with the question as its gate, never deleted.
- **Non-implementation notes have preset verdicts. Apply them without asking.** Many inbox notes are not "build this"; they are records, withdrawals, or debris. Route them by shape, in this order (first match wins):

  | Shape | Verdict | Landing |
  | --- | --- | --- |
  | **Blank or stub**: no `Why:` line and no substantive body, or a placeholder never filled in | **invalid** | `git rm`, drop its README line |
  | **Duplicate with no unique content**: the surviving item covers it entirely and this note adds no findings of its own | **invalid** | `git rm`, cite the survivor's id |
  | **Duplicate or withdrawal that carries its own findings or history** | **done** | `done/`, append the survivor's id + date; never `git rm` history |
  | **Record-only**: a coverage record, sweep log, or audit trail documenting work already performed, with nothing left to implement | **done** | `done/`, append one line dating the closure |
  | **Already fixed by someone else**: the premise held when filed but a commit since resolved it | **done** | `done/`, append the fixing commit SHA |

  If a note matches none of the shapes and none of the verdicts, prefer **blocked** with the ambiguity named. Parking is always available and never destroys information.

- **Never split a milestone's verdict.** If some tasks are implementable and one is gated, the milestone is **blocked**: finish every implementable task first, then park it (the `w11` pattern: implemented tasks done, the gated task named).

The last tasks of every milestone are the standing closing tasks defined in the `/pm` skill: Render parity when present, Simplify, Test coverage, Closeout. They are real work, not bookkeeping. Run `/simplify` for Simplify, write meaningful tests for Test coverage, and walk every surface the Render parity task names.

## 2. Implement it (Work verdict only)

Do the actual engineering, task by task, in `depends_on` order:

- Follow the root `AGENTS.md`. Conventions (id minting, license headers, `.env.example` sync, prettier, skill layout, import DAG) are checks: `scripts/ship-gates.sh` and CI name each violation.
- Write each user-visible choice you make ([Decisions the user will meet](#decisions-the-user-will-meet)) as a `Decision:` line in the body of the commit that ships it, and copy it to the result block's `decisions:`. The commit still tells the user when you run out of context before the block. A security fix, whose message stays vague, keeps the choice in the item instead. An ADR or a ledger replaces neither.
- Milestones ship features **end to end**: include the frontend tasks alongside the backend ones; do not stop at the API.
- Test what the change touches while you work; never mark a task complete on unverified code. Do not run a whole suite by hand: the ship gate runs every test the push can reach, golangci-lint on the Go packages it changes and deadcode on the modules it touches, once, before it ships, one heavy analysis at a time on the machine, and CI and the deploy run the suites in full. Whole-module `make lint`, `make test` and `go test ./...` are for debugging a gate failure: four whole-program analyses at once ran this machine out of memory (w22/m1221).
  - `lego/` modules → `go test` on the packages you changed and the ones that use what you changed; in `lego/operator/`, after a type or marker change, `make manifests generate`
  - `dashboard/` → `yarn vitest related --run <changed src files>`; the gate runs `yarn lint`
  - `scripts/` → the script's own `*.test.sh` or `test_*.py`
  - skills → `bash scripts/skill-layout-validate.sh`
  - markdown → `bash scripts/prettier-md.sh` on the files you touched
- A bug note is not fixed until its own repro fails to reproduce and a regression test covers it. Prove the test is real: revert the fix and watch it fail.
- When a definition of done needs a signed-in check on production (`dashboard.bex.co` / `api.bex.co`), sign in as the QA user with `bash scripts/qa-login.sh`. It reads `QA_EMAIL`/`QA_PASSWORD` from `.env` or `muse.env` itself, so never read those files or type the password; follow the login and logout steps in `.claude/skills/qa-find-bugs/SKILL.md`. Only the exit 2 that says `QA_EMAIL/QA_PASSWORD are unset or empty` is a blocked gate; a wrong flag exits 2 too.
- **A production walk may spend up to $1 in `bex-canary`** (user decision 2026-12-14, "同意，上限 $1", w4/850). When a check needs a paid fixture (a Starter service, a paid Postgres or Key Value, a cron job, a disk), create it yourself instead of parking the item, as long as every limit holds:

  - only in `bex-canary`, the QA user's workspace;
  - at most $1 in all per walk at bex's list price (`GET /pricing`, `lego/backend/internal/pricing/pricing.yaml`), each fixture's minimum charge included (a cron job's monthly minimum, ADR030 §18);
  - each fixture deleted within 2 hours of its creation and checked gone (`404`);
  - no workspace plan change and no payment-method change.

  Record in the item the walk closes each fixture's id marked `(disposable)`, its plan, the minutes it lived and the list-price total. A walk that would break any limit still stops for the user: park it with the fixture and its cost as the gate.

- **A walk that needs a Git push** (automatic deploys, Build Filters, Root Directory, the push webhook) runs in workspace `bex`, on Free services only, so it costs $0. `bex-canary` has no Git connection (`GET /v1/git/connections` answers `[]`), so a push never reaches a service there, while `bex` holds the bex-co GitHub installation. Write such a gate as a walk "in workspace `bex`". Create the fixture repository under `bex-co`, and delete it with its services, each checked gone (`404`), as w2/m1205, w2/m1206 and w2/m1207 did.

- You may delegate independent sub-tasks to subagents to parallelize, but you own correctness, and they work in this checkout too. A review subagent (`/simplify`'s lenses, a code review) reads code and runs no build, lint or test.
- Keep `.pm` status in sync as you finish tasks (task frontmatter, milestone README `**Status:**` + the `— DONE` row, workstream checkbox). These are `/pm`-governed writes: follow `.claude/skills/pm/SKILL.md` exactly, `/pm done <wN/mN/tNNN>` for each finished task.

## 3. Land the outcome

Every item ends in exactly one of these on-disk states, applied as soon as the verdict is reached, with no confirmation. Leave **no tombstone, stub, or redirect** at an item's old path, rewrite the links that pointed at it, and rewrite the moved files' own relative links for their new folder (the `/pm` skill's **Moves rewrite inbound links**; `bash scripts/docs-links-validate.sh` must pass, and `outcome --check` lists what is left under `broken_links`).

**done**: the work is real and verified.

- Task: `status: done`, row `— **DONE**`, file → `wN/mN/done/tNNN.md`.
- Milestone with no open tasks: `mv` the whole directory → `wN/done/mN/`, `rmdir` the original, flip the workstream checkbox to `- [x]`. Do not close out until the milestone's definition of done actually holds. If it cannot hold here, the milestone is **blocked**, not done.
- Inbox note: `mv` → `wN/done/NNN.md`.
- For an **already met** item, append one line to the moved item recording the evidence and the date, so the record says why it closed without a code change.

**blocked**: implementable work finished, a named gate remains.

- `mv` the milestone directory → `wN/blocked/mN/` (or the note → `wN/blocked/NNN.md`).
- Leave the workstream README line unchecked (`- [ ]`) and rewrite it as `**BLOCKED (<exactly what you need from whom>)**` with the path updated to `blocked/…`, plus which tasks are already done. See `.pm/w11/README.md` for the shape. A gate that clears by itself uses its checkable form (the `/pm` skill, **A gate that clears by itself has one checkable form**): ``pin must carry `<sha>` `` for a production deploy carrying your commits, `date gate: YYYY-MM-DD[THH:MMZ]` for a time. `/loopx` resumes the item when it clears, with nobody touching the board, and `pm-board-validate.py` refuses other wording for those gates. When the gate names a commit of your own, push the code first and park second, as its own `docs(pm)` ship: a rebase gives an unpushed commit a new id, and the check refuses a gate that still names the old one (w1/308). When you park again an item that was dispatched because its gate cleared, write the gate that is left: never leave a form that already holds in place.
- Preserve partial code that cannot ship: push nothing half-done, and keep it in a named stash (`git stash push -u -m "loopx/<wN>/<id>" -- <your paths>`). Name the stash in `notes`.
- Point to `/unblock <wN>` when the gate needs the user.

**delete**: the item is invalid.

- `git rm` the file or directory and remove its line from the workstream `README.md`.
- Never delete an item that contains completed task records: move it to `done/` instead so the history survives. If the reason generalizes into a rule, propose a `DO_NOT_DO.md` entry in `notes`; do not write one yourself.

Then run `bash scripts/prettier-md.sh` on the markdown you touched outside `.pm/`.

## 4. Ship it

Before the first push in a clone, run `bash scripts/install-git-hooks.sh` (idempotent; it sets the clone-local `core.hooksPath` to `scripts/githooks`). Its `pre-push` hook runs `python3 scripts/loopx-guard.py pushcheck --hook` and refuses a push to `main` unless `ship-gates.sh` (detached or foreground) recorded a pass for the exact tree being pushed against `origin/main`. Run `python3 scripts/loopx-guard.py pushcheck` yourself ahead of `git push` to see the verdict early: exit 0 means the push will go. A refusal names what to run (`ship-gates.sh --detach origin/main`, then `--wait 270`); never answer it with `--no-verify`, run the gate. A push of only `.pm/`, `docs/` or markdown needs the pass too, and its gate takes seconds. Only a tip commit whose body carries the `Gate not re-run after rebase: <why>` line that the list above allows goes without.

Invoke **`/land`** ([`.claude/skills/land/SKILL.md`](../land/SKILL.md)). Because you made the changes this session, `/land` runs session-aware: it stages exactly what you touched and writes the commit message from your knowledge.

- **One outcome per ship.** Code and the item's own board move ship together, except a park whose gate names that code (code first, step 3); an outcome with no code (already met, blocked, deleted, promoted) ships alone as `docs(pm): <close|park|drop|promote> <target> — <one line>`. Never fold two items into one commit. A milestone large enough to need it may ship at task boundaries, provided every ship passes its gates and is self-contained.
- `/land` ends at a successful push. It does not watch CI or the deploy, and neither do you: the orchestrator reads CI for your commits afterwards, and a workflow your push turns red comes back to the loop as a fix.
- If `/land` surfaces a failure it cannot fix (a rebase conflict that needs the user, a rejected push), that is a block: report `outcome: blocked` with the failure in `notes`, and leave the board change unshipped in a named stash.
- **A landing that waits for an owner's review is a block, and never holds up the next item** (`/land` Step 6, exit 3; it happens only while `main` requires that review).
  - Commit a change to a path in `.github/CODEOWNERS` without its board move, so that the park below cannot conflict with it.
  - Once `/land` has taken the commit off local `main`, park the item as `**BLOCKED (<pull request URL> needs an approval from <owners>, then a merge)**`. Ship that board change alone: it touches no path that waits, so it lands at once.

What stops a ship is the push's **own** defect: `/land`'s real-DB backend suite or dashboard checks failing on your change. Fix that properly before pushing; it is never waived, and never worked around with `--no-verify` or by deleting, skipping, or weakening a check.

### Main is red: fix CI first, then resume

A red main is never a reason to stop or to hold commits locally (user decision 2026-10-21; `AGENTS.md` Rules). `/land`'s gate only warns about it. Unpushed commits in a checkout other sessions share look like unexplained divergence, and a teammate's `git reset` can discard them, so the paused item ships in the same run either way:

A gate suite that fails on your change and also at `origin/main` on this host is a red main too, of this host: CI passes, so only a fix here lets your push through. Check before you call a failure yours, as `/land` says, and fix the host first rather than parking finished code in a stash. A disk-space stop that prints a `date gate:` usually clears by itself, so park with that date gate, not "the user frees space"; only a second disk stop after that gate names the user.

1. **Pause the item and diagnose the red run.** Commit the item locally. Read the failing job's log (`gh run view <id> --log-failed`) and compare it with the last green run (`gh run list --workflow deploy.yml`), including what changed between the two SHAs. Also check whether main already contains a fix: a red verdict can be stale when every later run was cancelled.
2. **Fix it if you can, whatever the cause.** Fixing main is in scope for every workstream.
   - **Code or test failure** (yours or anyone's): make the smallest correct fix, with a regression test where one fits. Ship it alone as `fix(ci): …`, saying in the commit that it fixes red main, with `--fixes-red-main`.
   - **Flake or infra fault** (runner crash, emulation SIGSEGV, network, setup failure): rerun only the failed jobs (`gh run rerun <id> --failed`) in the background, and **do not wait for it**. Rerun only a run on `main` that has ended in failure, and never `gh run cancel` one: it may be another session's production change. If the same failure has repeated, land a repo-side root-cause fix: a retry, a pinned toolchain or runner setting, or splitting or caching the failing step. Ship that as `fix(ci): …` with `--fixes-red-main`. Never fix it by weakening a gate, deleting a test, skipping a job or changing a job's `runs-on` away from the GitHub-hosted labels `ubuntu-24.04-arm` and `ubuntu-latest` (`DO_NOT_DO.md` #CI-RUNNERS).
3. **Resume immediately.** Ship the paused item's commits through `/land` right after the fix is pushed. Do not wait for the fix's own CI run.
4. **If it cannot be fixed now, ship anyway.** That covers a fix that needs credentials, runner or host access, or a decision only the user has; a stale red that has nothing left to fix; or a flake still in flight. Ship the paused item's commits without waiting, and record the red run, its cause and what you tried in `notes`.

List a `fix(ci)` commit in `commits` like any other, so the orchestrator watches its CI too.

## Guardrails

- **Triage before code.** Write down an evidence-backed verdict before changing anything.
- **Never ship your own red.** Run the suites as their own command and read the result before you commit. Chaining `&& git commit` onto the end of a test command is exactly how a red push happens. `/land`'s gate backs this up; don't route around it.
- **Never ship half-work.** If an item can't be finished, it becomes **blocked** with the implementable part complete, not a partial "done".
- **Deletion is a claim, not a shortcut.** Every deleted item costs you a sentence of evidence. If you can't write that sentence, it isn't invalid. Never delete an item to avoid the work in it.
- **The tree is shared.** Stage by name; a teammate's files are never yours to stage, stash, or discard.
- **No evidence dumps in git.** Raw run output stays out of `.pm/` (`scripts/repo-artifact-guard.sh`); write the conclusion and how to reproduce it into the item.
- **The board is public** ([rule](../../../AGENTS.md)). The evidence you write into an item names only bex's own fixture workspaces and services, with a workspace a run creates and deletes marked `(disposable)`. Hash another tenant's ids with `scripts/ops/lib/public_log.py`, and a service or app name, domain, email or metering value with `python3 scripts/ops/lib/public_log.py tag <kind> <value>`, or leave them out. `/land`'s gate warns about an added workspace id it cannot place.
- **A private board is not.** Nothing of it is committed, and nothing committed names it ([Private boards](#private-boards)).
- **Report honestly.** If you skipped a task, mocked something, or a suite was flaky, say so in `notes`. Do not present partial work as complete, or a close-by-triage as work you did. The orchestrator checks your claim against `origin/main`.

## Routine runs

Moved: a routine worker reads and follows [`worker-routine.md`](worker-routine.md).

## CI fix runs

Moved: a CI-fix worker reads and follows [`worker-ci-fix.md`](worker-ci-fix.md).

## Result block

Your final message is exactly this block and nothing else. Everything worth keeping is already in the commits and on the board:

```
LOOPX-RESULT
item: <wN>/<id>
outcome: shipped|closed|blocked|dropped|promoted
commits: <short SHA, comma-separated; - if none>
gate: <exactly what is needed from whom; - unless blocked>
promoted_to: <the new milestone, e.g. w4/m415; - unless promoted>
decisions: <- if none; otherwise nothing after the colon, and one "- " line per decision under it>
notes: <deviations, flakes, skipped steps, stash name, a red main you met, proposed DO_NOT_DO rule: one clause each; - if none>
```

### Decisions the user will meet

The orchestrator copies the `decisions:` lines word for word into the report the user reads ([`SKILL.md`](SKILL.md#decisions-made-for-you)). A choice left in an ADR, a ledger or other prose reaches the user only when they run into it. So list every choice you made that the user will meet, whatever the outcome (a blocked item may still have shipped one), or write `decisions: -`.

A choice is **user-visible** when the user will meet its result in their own account or output without having been asked: a name, a default, a flag, the shape of a command or a response, a limit, a price, a program the product starts for them, an entry that shows up in a listing. Two choices reached the user only in use, which is why this line exists:

- `bex s3` launched the user's own `aws`. A worker chose that, and it was described as available at release.
- `bex s3 ls` shows the `render-<region>` system buckets beside the user's own. A worker chose that too. [ADR112](../../../docs/ADR112-object-storage.md) lists it under "Decisions the user can still change without blocking the code", and the user was never asked.

A decision an ADR calls changeable is still reported: the user does not read the ADR.

Not a decision: a result the item states or the reference product dictates (the note names the flag and you used it; Render behaves this way and your commit cites where, which covers what Render itself shows and not a surface bex adds around it, such as the system buckets in an S3 listing), and anything the user cannot see, such as an internal name, a file layout, a test or a refactor. When in doubt, report it.

Write each decision as one line that stands alone, because the user reads it without the item (in a commit, `Decision: ` replaces the `- `):

```
- <the choice, in the words the user will meet it>. Instead of: <the alternative you did not take>. Change it: <the file, flag, setting or ADR section>
```

For example: `- bex s3 ls shows the system buckets render-oregon and render-frankfurt beside the user's own. Instead of: listing only the buckets the user created. Change it: the ListBuckets route, ADR112 D1`. No decision gets a line without both its alternative and where it is changed; if there was no alternative, it was not a choice.
