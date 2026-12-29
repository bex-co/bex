---
name: loopx
metadata:
  internal: true
description: "Drain a .pm workstream: one fresh worker per open milestone or inbox note, then its routines, then listen on origin/main (--no-listen exits). Use for /loopx wN or a request to drain a workstream's backlog."
---

# Task: Drain a `.pm` workstream, then listen for more

Usage: `/loopx <wN> [--no-listen] [--from N] [--no-routines]`

`/loopx <wN>` repeats one cycle until an exit: pick the next **actionable open item** in workstream `<wN>`, hand it to a **worker** with a fresh context, verify the outcome it claims against `origin/main`, and continue. An item is an open **milestone** `wN/mN/` (with all of its tasks) or an open **inbox note** `wN/NNN.md` (a sub-hour task). When nothing is actionable, the loop does not end. Next it runs any due [routine](#routines) from the workstream's schedule, returning to the board after each one. When no routine is due, it **listens**: a background process polls `origin/main` with exponential backoff, costs no model tokens, and wakes the loop when new items land or when the next routine is due. After 24 idle hours with no routine scheduled it stops. With `--no-listen`, drained means done. Before every pick it also checks whether one of its own pushes turned CI red, and fixes that first.

This session is the **orchestrator**. It owns the queue, the guard, the listener, and the verification. It does not read code or implement anything. Every item's triage, implementation, board moves, and `/land` belong to the worker, whose full contract is [`worker.md`](worker.md). The inbox notes the orchestrator files itself (`/pm add`) follow [`.claude/skills/pm/SKILL.md`](../pm/SKILL.md): read that file instead of loading a skill named `pm`, which can resolve to a user-level skill of the same name. The split exists because each item needs its own context: a milestone's history is noise to the next one, and a session cannot clear itself. Fresh workers keep the orchestrator small, so it stays cheap even after a long idle wait has expired the prompt cache.

Parse the workstream and the optional flags from `$ARGUMENTS` (e.g. `w1`, `w1 --no-listen`, `w1 --from 552 --no-routines`, or a [private board](#private-boards) such as `.internal/w1`). If no workstream is given, **STOP** and ask which one to drain. Never guess. A limit given in words is one of these flags: "only from 552.md on" is `--from 552`, "tasks only" is `--no-routines`.

- `--no-listen`: end when drained. No routine runs either.
- `--from N`: take only the items numbered N and up, whether ready, parked with a cleared gate, or parked and under review. N applies to notes and milestones alike, although each has its own numbering: on `w4`, `--from 552` leaves out `w4/m53` as well as `w4/089`. So a note in range can be promoted to a milestone below N, which this run then leaves out: name it in the next report.
- `--no-routines`: take board work only, and leave the workstream's [routines](#routines) out.

No flag leaves out a CI failure of the loop's own.

Invoking `/loopx` is the user's explicit request to ship what the loop lands: every worker's outcome, the routines the workstream schedules, and the fixes for CI the loop broke (`AGENTS.md` Rules).

## Preconditions (verify once, up front)

1. `git branch --show-current` is `main`. If not, STOP and ask (same rule as `/land`).
2. `git status`: note pre-existing uncommitted changes, then keep going. Teammate sessions share this working tree.
   - **Uncommitted `.pm` board work is never a reason to stop.** A teammate filing milestones and notes into the workstream mid-run is a queue refresh, not a dirty tree: `board` reads the working tree, so those items are picked like any other.
   - Only genuinely foreign **source** changes are worth surfacing: uncommitted edits under `lego/`, `dashboard/`, `infra/`, `scripts/` that no `.pm` item explains. Say what they are, leave them alone, and drain around them. `dispatch` records what is already uncommitted, so a worker is never blamed for it.
3. The workstream `.pm/<wN>/README.md` exists (for a private board, `<wN>/README.md`). If not, STOP and report.
4. Read `.pm/DO_NOT_DO.md` once, so you recognize an item that conflicts with it when you pick it.
5. Arm the loop guard: `python3 scripts/loopx-guard.py start <wN>`, with the flags you were given. It keeps them in this session's mark, where `board`, `wait` and the `Stop` hook read them, so no later command repeats them. Run every guard command from the repository root. In Claude Code it is a `Stop` hook bound to this session. It refuses to let the turn end while `<wN>` has a ready item, unless a dispatched worker is still running; and when nothing is ready, unless a listener is running or `--no-listen` was given. Other sessions in the checkout are never held to your loop, `start` warns if another session already loops on `<wN>`, says when each last touched its mark and prints the `--session <id> end` that clears one whose session has ended, and the mark is dropped when your session ends or after 26 hours untouched (a listener touches it on every poll). Non-Claude harnesses have no `Stop` hook, but Antigravity's `ANTIGRAVITY_CONVERSATION_ID` is picked up automatically and any harness can pass `--session <id>` (before or after the subcommand) or set `LOOPX_SESSION_ID` to track dispatch baselines. There, pass the same id to every guard command: without one, `start` refuses `--from` and `--no-routines`, and `board` and `wait` do not see them. The exit rules below are still the only enforcement.

## The loop

### 1. Pick the next step

Run:

```
python3 scripts/loopx-guard.py board <wN>
```

It prints the facts for this pick as JSON, read from the working tree. Do not read the workstream `README.md` or list its directories yourself: that costs thousands of tokens per pick and adds nothing.

- `ci.own_failures`: workflows on `main` that one of this loop's pushes turned red, or may have. See [Own CI failures](#own-ci-failures). `ci.checked: false` means CI was not read (nothing pushed yet, or no working `gh`); carry its `reason` into your next report.
- `ready`: actionable items in pick order: milestones first, lowest number first, then inbox notes. A milestone is ready when one of its open tasks has every written `depends_on` done. Items a teammate filed here and has not committed yet are included.
- `waiting`: milestones whose tasks all wait on unfinished work, with what each waits on. They need nothing from you. They become ready by themselves once that work is done, and the listener wakes for it.
- `blocked.ready`: parked items whose checkable gate cleared with no board change (the `/pm` skill, **A gate that clears by itself has one checkable form**): the production pin `blocked.pin` (the newest pin whose `deploy` job rolled it; `blocked.pin_note` names newer pins that did not, or says `gh` could not tell) contains every commit their ``pin must carry `<sha>` `` names, and their `date gate` has passed. They come before `ready`. `blocked.problems` names gates that can never clear as written (a commit that is not on `origin/main`); file one inbox note for them with `/pm add`. An item dispatched with a gate is not listed again until its line changes.
- `blocked.review`: other parked items whose files changed since they were last listed, which is every parked item on the first call of a run and once a day after that. Do not open them. One `grep -n 'BLOCKED' .pm/<wN>/README.md` shows each gate. Act only on a gate that a read-only command or two can settle right now and the guard does not read: a dependency that is now done, an upstream release that shipped, production nodes that were replaced. If it holds, dispatch that item and tell its worker to start with `/pm unblock` and the finding. A gate that waits on the user's decision, a credential or hardware is [`/unblock`](../unblock/SKILL.md)'s, not yours. Parked items that are not listed are unchanged: do not reread them.
- `routine`: the routine that is due, if any.
- `limits`: what this run is limited to, when it is: `from`, `routines: false`, and under `left_out` how many open and parked items are below `from`. No other field lists those items, and they are not yours to pick.
- `next`: the default next step in the standing order: an own CI failure, then the first `blocked.ready` item, then the first ready item, then the due routine, otherwise nothing.

Follow `next` unless you can state a reason not to: a security or data-loss item pulled ahead, a note a milestone depends on, or a parked item under review whose gate now holds. Name the reason in one line and take it. Never stop to ask which item to work first: the user can reorder by interrupting. Announce what you picked. A ready item that you believe cannot proceed, for a reason no `depends_on` records, still goes to a worker: its triage parks it with the gate written down, which is the only way it leaves the open tree.

If `next` is a routine, go to **Routines**. If it is empty, go to **Listen**.

### 2. Dispatch it to a worker

One worker at a time, strictly in sequence. Every worker ships to `main` from this checkout, so two at once would race on the tree and the rebase.

- **Claude Code:** use the Agent tool with `subagent_type: "general-purpose"`, no `model` (the worker runs on the session's model) and no worktree isolation (it must ship from this checkout). The prompt is short, because everything else is on disk:

  > You are a `/loopx` worker for `<wN>/<id>` in this repository. Read `.claude/skills/loopx/worker.md` and follow it exactly for this one item. <Add only what the pick step learned, e.g. for a `blocked.ready` item: "its gate cleared: production pin `<blocked.pin>` carries the commits its gate names (`git merge-base --is-ancestor <sha> <pin>`), and its date gate has passed; start with `/pm unblock`".> End with the LOOPX-RESULT block.

  For an item on a [private board](#private-boards), add: "Its board is private: read `.claude/skills/loopx/worker-private.md` before anything else."

  Run `python3 scripts/loopx-guard.py dispatch <wN>/<id>` **first**, then launch the worker, then start its watch as a background command (`run_in_background`) with the output file the Agent tool returned: `python3 scripts/loopx-guard.py watch <wN>/<id> <output file>`. Then end the turn. The worker runs in the background. The mark tells the Stop hook that this loop is waiting, so idle turns are not handed straight back, and it is how the hook knows not to ask for a second worker. Let the worker's completion notification wake you: do not poll or sleep, and do nothing else until the result arrives. If the launch itself fails, run `python3 scripts/loopx-guard.py settle`.

  The watch is what wakes you when no notification ever will: a worker that ended its turn while its own background work ran is never woken again. It reads only the transcript's modification time, so none of it enters your context. It exits `0` once the item is no longer in flight (nothing to do), `7` when the transcript has not changed for 90 minutes while no ship gate runs, or for 15 once the item has shipped to `done/` or `blocked/` (`--idle MIN` replaces both), and `9` when the mark is past its limit. On `7` or `9`, run `outcome` for the item. When it holds, the worker finished: ask it for the missing result block alone (not one that ran out of context: step 3), leave its cleanup undone, and name what it left in your next report. Otherwise send that worker one follow-up naming what is left (step 3), or launch a fresh worker when it cannot be resumed. After a `7`, stop the worker (TaskStop) before you write to it: its last command may be waiting for an approval that nobody sees, and it reads no message until that returns.

  A notification with no result block, in which the worker says it is waiting on its own background work, is not a result. End the turn again and keep waiting: its watch wakes you if the worker never writes again. Do not send a follow-up, and do not settle. A worker that ended on an API or transport error is different: step 3 checks what it left and hands the item to a fresh worker, or, after a usage limit, back to the same one.

- **Codex, or any agent without a subagent tool:** run [`worker.md`](worker.md) inline for this one item, then continue from step 3. Context then accumulates in this session; every other loop rule still applies.

### 3. Verify the outcome

A worker's summary is a claim, not evidence. Check it, passing every commit the worker listed:

```
python3 scripts/loopx-guard.py outcome <wN> <id> <sha>...
```

It fetches and prints JSON:

- `where`: where the item sits on `origin/main` (`open`, `done`, `blocked`, or `absent`). `open_here` says whether it is still open in this checkout, and `open_paths` names what keeps it open: a worker's scratch file left beside the board as `<id>-<anything>` counts, so a follow-up names the path to move into the item.
- `missing_commits`: listed commits that are not on `origin/main`.
- `pushed`: nothing in this checkout is unpushed. Another loop pushing in the meantime does not make this false.
- `clean`: nothing is uncommitted that was not already there at `dispatch`. Files a teammate added during the run count too, so `clean: false` is not by itself a worker fault: read `leftover` against what the worker wrote. `leftover` lists what is, file by file (the first 50; `leftover_count` is the total).
- `broken_links`: relative links in the item's own files that its move into `done/` or `blocked/` broke, each with the rewrite that fixes it. The worker rewrites them; a follow-up names any left.
- `ok`: all of the above hold, `broken_links` is empty, and the item is no longer open, on `origin/main` or here.
- `decisions`: the `Decision:` lines in the commits you listed and in those made in this checkout since `dispatch`, so a worker that ended with no result block still tells the user its choices.

The outcome is verified when `ok` is true and `where` matches the claim:

- `shipped` or `closed` → `where: done`
- `blocked` → `where: blocked`
- `dropped` → `where: absent`
- `promoted` → `where: done` or `absent`, and the next `board` lists the milestone the worker named. It is picked like any other item, by a fresh worker.

A verified outcome clears the in-flight mark (`mark_cleared: true`; it says only that this call removed the in-flight mark, which it does when `ok` is true, and not that the work is done) and remembers the commits for the CI check. Only this call of yours does: a worker checks its own ship with `outcome … --check`, which changes nothing, so the mark, the watch and the `Stop` hook go on waiting until its result is in. If `fetched` is false the network failed: run it again before judging the worker.

A worker that ended on an API or transport error instead of a result block (a watchdog stall, `ECONNRESET`, `ENOTFOUND`, an overloaded or 5xx API) lost its connection, not its item. Run `outcome` with the commits it named, if any. When it shows `where: open`, `clean: true`, `pushed: true` and no `missing_commits`, the worker left nothing behind: dispatch the same item to a fresh worker (step 2), with no follow-up to the dead one and no `settle` first, so that `outcome` still counts from the first dispatch. Park it only if that fresh worker ends on a transport error too, the way a worker that still fails is parked below, with both errors in the gate. A worker that left anything behind (`clean: false`, unpushed commits, the item moved) gets the follow-up below like any other failed check.

A usage limit (`You've hit your weekly limit · resets …`, `You've hit your 5-hour limit · resets …`, a 429 `rate_limit_error`) is not a transport error: a fresh worker would meet it at once, and its follow-up would park the item. Stop the item's watch (TaskStop), since its `7` would come first, and run `sleep` in the background until the reset the error names. A reset more than a day away is a hard stop (**Exit**). When it wakes you, run `dispatch` for the label again (it keeps the baseline and restarts the in-flight clock), resume that same worker with SendMessage, and start its watch again.

A worker that ran out of context (it ended on `Prompt is too long` or another context-limit error) cannot answer, so send it no follow-up. Run `outcome` with the commits `git log` shows for the item, so that their CI is read too. When it holds, the item is finished without a result block. Otherwise dispatch the item to a fresh worker, again with no `settle` first, and add to its prompt what the first one left: the `leftover` paths and the unpushed commits (`git log --oneline origin/main..HEAD`), less any you know to be a teammate's, as "left by this item's first worker, so yours to check, finish and ship". Park it only if the fresh worker runs out too, the way a worker that still fails is parked below, with a gate that says the item needs splitting.

If the check fails for any other worker, or its result block is missing, send the **same** worker one follow-up (SendMessage in Claude Code) that states exactly what does not match, and verify again. If the only thing still wrong is `leftover` paths that a teammate put there during the run (the worker did not write them), the outcome stands: leave those files where they are, run `python3 scripts/loopx-guard.py settle`, and name them in your next report.

If it still fails, stop trusting the worker. Keep the changes it left in a named stash (`git stash push -u -m "loopx/<wN>/<id>" -- <leftover paths>`); never stash, stage, or discard a teammate's files. Park the item yourself the way [`worker.md`](worker.md#3-land-the-outcome) lands a **blocked** outcome, with the gate `worker did not reach a verified outcome: <what is wrong>; needs <the concrete fix>`. Ship that move alone with `/land`, then run `python3 scripts/loopx-guard.py settle`. If the item ended up shipped but red or half-done, record the commits in the gate; do not revert them yourself.

Record one line per item: id, verified outcome, SHAs, and for parked items the gate. That run-local list is all the orchestrator keeps, together with the decisions below. Do not paste worker reports into the conversation.

Also keep the worker's decisions, as their own run-local list: every `- ` line under the result's `decisions:`, and every one of `outcome`'s `decisions` that the block does not repeat. A `decisions: -` adds nothing to it. Copy each line into the list **word for word**, each prefixed with the item's id (`<wN>/<id>: <the worker's line>`). Do not shorten, merge or reword a line, and do not drop its `Instead of:` or `Change it:` part, because the user reads these lines without the item. Keep the lines of every worker, whatever the outcome: an item that was parked, by its worker or by you, or promoted may still have shipped a choice, and a CI-fix worker's count as any other. A security fix's commit carries no `Decision:` line, so when its block is missing, read them in the item. A block with no `decisions:` line, or commits with no `Decision:` line (a worker briefed from an older `worker.md`), count as `-`: neither is a reason to hold the outcome or to send a follow-up. [Decisions made for you](#decisions-made-for-you) says when the list is printed.

### 4. Continue

Return to step 1 **immediately**. Do not end the turn, ask the user to resume, or wait for another `/loopx` invocation while step 1 would still find an actionable item. A long queue, a long session, or several items already shipped are not reasons to stop.

Between items, write one sentence: what was verified and the id you are picking next.

When an item is parked, keep going. Milestones that depend on it show up under `waiting`, not `ready`, so the next `board` call already skips them: if `m2` is parked and `m3` depends on it but `m4` is independent, `next` is `m4`. Revisit a parked item only when `blocked.review` lists it.

## Own CI failures

`/land` ends at the push. Its gate names a red `deploy` or test suite at the _next_ ship, but nothing reads CI for the commit a worker just pushed, and nothing reads it at all while the loop idles. The guard does: it records the commits of every verified worker and asks `gh` about them, on each `board` call and on each poll while listening. A cancelled run tests nothing, and neither does one that `scripts/suite_due.py` batched, although it concludes success. So the guard follows the jobs that fail in the newest red run: from the run they first failed on it goes back to the last run in which one of them passed, and reports the workflow to every loop with a push in between. A deploy that was already red for another reason therefore starts a new entry when it breaks a second time. An entry's `jobs` are those jobs, `range` is `<that pass>..<since>` (`null` when no such pass is in reach), `pushes` the head commit of each run in it, and `ours` those this loop pushed. A push is watched for 10 hours, because it can wait 6 for a deploy to test it. Red that none of this loop's pushes can have caused is not listed here. A worker meets it at ship time and handles it under [`worker.md`](worker.md#main-is-red-fix-ci-first-then-resume): fix it if it can, ship either way, never wait.

CI takes ten minutes to an hour, and the loop never waits for it. A failure therefore surfaces one or two items after the push that caused it. When `board` lists one, it comes before any board item:

1. `dispatch <label>` with the entry's `label` (for example `ci:test-backend`), then launch a worker with this prompt:

   > You are a `/loopx` CI-fix worker in this repository. Workflow `<workflow>` on `main` has failed in `<jobs>` since `<since>`: <url>. Any push since one of those jobs last passed may have broken it: `<pushes>` (range `<range>`), of which this loop pushed `<ours>`. Read `.claude/skills/loopx/worker.md` and `.claude/skills/loopx/worker-ci-fix.md` and follow them. End with the LOOPX-RESULT block.

2. Verify with `outcome <wN> <label> <sha>...`. The fix's commits are remembered like any other push, so the next `board` reports the workflow again, with `attempt: 2`, if the fix did not turn it green.
3. After a second failed attempt, stop dispatching fixes for that workflow. File one inbox note with `/pm add <wN> …` that names the workflow, the run URL, and both attempts, ship it, and carry on. `ci.still_red` keeps listing the workflow until a push run passes or fails only for another loop's reason.

When `gh` cannot list the runs, `ci.checked` is `false`, `ci.reason` gives its error, and the loop runs without this check. Say so in the drained report instead of implying CI is green.

## Routines

When step 1 finds nothing actionable, run any due routine **before** listening. With `--no-routines`, `board` never names one: go straight to **Listen**. With `--no-listen` no routine runs either: go to **Exit**.

A workstream can list routines in `.pm/<wN>/routine/README.md` (format in [`.claude/skills/pm/routine.md`](../pm/routine.md#routine-list-wnroutinereadmemd)). Each row has a `name`, the **command** to run, an interval, and optionally `when` and `paths`. The command can be anything a worker can carry out: a slash command with its arguments (`/rt-remove-dead-code go`, `/qa-find-bugs-cli w4`, `/simplify`), a shell command, or a task in plain words ("re-check the items under `.pm/w32/blocked/` that wait only on the production deploy, and close the ones whose acceptance now holds"). Neither the guard nor the orchestrator interprets it; the row carries every argument the command needs. A row is on the board because the user scheduled it through `/pm routine`, so running it, and shipping what it produces, is part of what `/loopx <wN>` was asked to do.

- `always` (the default): runs on its schedule, every interval, whatever changed.
- `changed`: an opt-in token saver. The row also waits for one of its `paths` (any path when it lists none) to change since its last run, and its interval doubles after a run that ships nothing.

The guard decides which routine is due, not the model: `board` names it in `routine.due`, from the list on `origin/main`. A row is due when all of these hold:

- its interval has passed;
- for `when: changed` rows, its `paths` have commits since its last run;
- the day's routine budget is not spent (default 4 runs per rolling 24 h; a `Budget: N runs/day` line in the list overrides it).

Run state (last run, last SHA, current interval) lives in `.git/loopx/`, never on the board.

**Board work always comes first.** A routine never starts while a board item is actionable. After every routine, the loop returns to step 1 before considering the next routine. A routine already running is not interrupted, because it may be mid-ship, but anything that arrived meanwhile is picked as soon as it finishes.

To run one:

1. Run it only when `board` just returned it as `next`. That is the proof that no own CI failure and no ready item comes first.
2. `dispatch routine:<name>`, then launch a fresh worker the same way as for an item (step 2), with this prompt, quoting the row's command verbatim:

   > You are a `/loopx` routine worker for routine `<name>` in workstream `<wN>` of this repository. Read `.claude/skills/loopx/worker.md` and `.claude/skills/loopx/worker-routine.md` and run this command under them: `<command>`. End with the LOOPX-ROUTINE block.

   A command that files board items itself (through `/pm`, as the QA skills do) lands its findings in the workstream it names, and the next pick works them like any other item.

3. Verify with `python3 scripts/loopx-guard.py outcome <wN> routine:<name> <sha>...`, passing the commits it listed. If `ok` is false, send the same worker one follow-up. If the second check also fails, keep its leftovers in a named stash (`loopx/<wN>/routine-<name>`) and record the run as `failed`, with the fault noted in your run log. A routine is not a board item, so there is nothing to park.
4. Record the run: `python3 scripts/loopx-guard.py routine-done <wN> <name> found|empty|failed`. Use `found` when the run shipped at least one commit (code, or board items it filed or extended), `empty` when it ran and had nothing to ship, and `failed` when the command could not run at all (missing credentials, a tool or service that is down) or its result could not be verified. A `changed` row's interval doubles after an empty run (up to 14 days) and resets after a found run. An `always` row keeps its fixed interval. A failed run changes neither, but after three in a row the guard drops the row to one try a day until a run succeeds, and tells you to file one inbox note about it (`/pm add <wN> …`, then ship it).
5. If the worker reported `followups` (work the command surfaced but did not file or fix itself: a STOP that needs a person, a finding outside the command's scope, a candidate too large for one run), file each as an inbox note with `/pm add <wN> …`, then ship those additions as one board commit (`docs(pm): file <wN>/<ids> — follow-ups from routine <name>`). They become board work, and board work comes first on the next pick.
6. Write one line (routine name, result, SHAs, follow-ups filed), then `git pull --ff-only origin main` (if it refuses, see [A refused pull](#a-refused-pull)) and go back to **step 1**, not to the next routine. Recording the run already cleared the in-flight mark. Items that arrived while the routine ran, including anything the routine just filed, are picked before any further routine.

## Private boards

`<wN>` can name a board under the gitignored `.internal/`: `.internal/wN`, or one directory deeper (`.internal/<dir>/wN`). It holds work that must not be disclosed before it ships. Pass it to every guard command where this file says `<wN>`; labels then read `<that board>/<id>`, such as `.internal/wN/<id>` or `.internal/<dir>/wN/<id>`. The guard reads such a board from the working tree and refuses one that git does not ignore. What changes:

- **The board never reaches git.** Its moves, gates and notes stay uncommitted in this checkout; only the code a worker ships goes to `origin/main`. `outcome` reads `where` from the working tree. An outcome with no code (closed, parked, dropped, promoted) ships nothing, the fallback park in step 3 included.
- **Nothing that reaches git names it.** Commits, PR bodies, code, tests, docs, ADRs and the public `.pm/` board carry no `.internal/` path, no private item id, and nothing from the finding, scan or report behind an item. Notes the loop files itself (gate problems, CI notes, routine follow-ups) go to the private board, uncommitted. The pre-push hook (`pushcheck`) refuses a push that names a `.internal/` path or an item that exists only on a private board in this checkout.
- **Reports may name it.** The drained and exit reports and the decisions list stay in this session, so they use the private ids as usual.
- **Run it in this checkout.** A fresh clone has no `.internal/`.

## Decisions made for you

Workers make choices the user will meet in their own account or output (a name, a default, a flag, a limit, an entry in a listing), and a choice recorded only in an ADR or a commit reaches the user in use. So every report the user reads, the drained report and every Exit report (the hard stop included), carries a **Decisions made for you** section ahead of its item groups, the shipped list first among them (`/pmx`'s filing header, when the run has one, still comes before it). [`worker.md`](worker.md#decisions-the-user-will-meet) defines what counts as one.

- **Print the heading only when the run-local decisions list holds at least one line.** With no line, print neither the heading nor an empty section nor "none": a run whose workers all wrote `decisions: -` shows nothing.
- **Copy each kept line verbatim,** as one bullet, in the order the outcomes were verified: `- <wN>/<id>: <the worker's line, unchanged>`. Its alternative (`Instead of:`) and the place to change it (`Change it:`) are the worker's words, so the user sees the line exactly as the worker wrote it. Do not summarize, group or soften it. A line that lacks its alternative or its place to change it is printed as it is, with the gap: do not fill it in from memory.
- **Print each line once,** in the first report after it was kept, then drop it from the list. A later drained report lists only lines kept since the last one.
- A decision is reported even when its ADR calls it changeable, and even when its item went to `done/`: the section is the only place the user is told.

## Listen

When the board is drained and no routine is due:

1. Write the **drained report**: first **Decisions made for you** ([above](#decisions-made-for-you)), then every item and routine this run handled with its verified outcome, grouped: shipped (SHAs), closed as already met (evidence), parked in `blocked/` (each gate and who clears it), deleted (each reason), promoted. Then what is still parked, with a pointer to `/unblock <wN>` for the gates that need the user. The user reads this one while the loop idles, so it is the full report, not a teaser. On a run with limits, name them and the `left_out` counts, so that a drained range does not read as a drained workstream. If nothing happened since the last drained report, one line is enough.
2. Confirm nothing of this loop's is uncommitted or unpushed. A leftover or an unpushed commit here is a fault: resolve it the way step 3 does before listening. A teammate's files stay where they are.
3. Start the listener: `python3 scripts/loopx-guard.py wait <wN>`. It fetches `origin/main` every 2 minutes at first, doubling up to 30 minutes with jitter. Each poll checks this loop's own pushes on CI, then the board (on `origin/main`, and in this checkout for an item a teammate filed and has not pushed), then the parked items' pin and date gates, then the routine schedule. It never sleeps past the next routine's due time, so a routine runs on schedule even while the board poll is backed off, and it polls at least every five minutes while one of this loop's pushes is still running CI, or while CI cannot be read: it then prints the reason, which belongs in your next report. It follows the run's limits. Its 24-hour idle window, measured on the wall clock, applies only when no routine is scheduled or `--no-routines` was given. A network outage does not end it: it keeps backing off, and gives up only after fetch has failed for two hours straight.
   - **Claude Code:** run it as a background command (`run_in_background`), then end the turn. The Stop hook lets the turn end because the listener is alive, and the harness wakes this session when the command exits. Waiting costs nothing.
   - **Codex:** run it in the foreground with `--chunk 600` and call it again each time it exits `10`. Pass the `--session <id>` you armed with, so each poll keeps your mark fresh.
4. When it exits, run `git pull --ff-only origin main` (if it refuses, see [A refused pull](#a-refused-pull)), then:
   - `0`: new board work, or a parked item whose gate cleared. Go to step 1.
   - `5`: a routine is due. Go to step 1. Board work still comes first; if the board is drained, step 1 leads to **Routines**.
   - `6`: one of this loop's pushes turned CI red, or may have. Go to step 1: `board` lists it first.
   - `3`: idle for 24 hours with no routine to wait for. Call `board` once more: it lists every parked item again. Go to step 1 if one's gate now holds, otherwise to **Exit** (Done).
   - `4`: `git fetch` failed for two hours straight. Go to **Exit** (hard stop) and report the fetch failure.
   - `2`: the guard refused the command, so nothing is listening; its message says why. Correct a mistyped `<wN>` or flag and run it again. If the board itself is gone, go to **Exit** (hard stop) and report it.
   - `10`: the Codex chunk elapsed. Run it again.
   - `11`: a listener is already running for this workstream with the same limits (loops with different limits each have their own). Do not start another: end the turn, and that one wakes you. If the message names another session, it wakes that session's loop, which takes the same items: say so in the report, then end the turn.

Listening also covers a workstream whose remaining items are all parked or waiting. When the owner clears a gate (`/unblock` records it through `/pm unblock`, and the item moves back to the open tree), the item wakes the loop: at once if it was written in this checkout, otherwise when it reaches `origin/main`. A waiting milestone wakes it as soon as the work it depends on is done, in whichever workstream that work lives.

A gate that clears without any board change wakes the loop too when it is written in its checkable form: on each poll the listener checks every parked item's ``pin must carry `<sha>` `` against the newest production pin on `origin/main` that rolled, and its `date gate` against the clock (it never sleeps past the next date gate). A gate the guard cannot read, such as an upstream release, wakes nothing: it comes back under `blocked.review` once a day, or sooner through a routine that re-checks it.

### A refused pull

The loop has nothing unpushed when it pulls, so a fast-forward is enough, and it leaves a teammate's uncommitted files where they are. It refuses, and changes nothing, when it would overwrite one of those files or when a teammate's commit here is not on `origin/main`. Never stash, discard, commit or rebase them to get past it:

1. Go to step 1. `board` reads what is checked out, so the teammate's own filing is on it. Add to the worker's prompt that this checkout is behind `origin/main` and which paths or commits git named. The worker lands under [`worker.md`](worker.md)'s shared-tree rules, and its `/land` brings `main` in.
2. When `board` has nothing to dispatch, pull once more. If it still refuses, that is a hard stop (**Exit**): report the paths or commits git named.

## Exit

Stop the loop and give a final summary **only** when one of these holds:

- **Done:** nothing actionable remains in `<wN>`, and either `--no-listen` was given or the listener's 24-hour idle window ran out with no due routine. An item the run's limits leave out is not actionable for it: report the limits and the `left_out` counts. Report what happened since the last drained report, or the full per-item report if there was none. Open it with **Decisions made for you** ([the rules](#decisions-made-for-you)) whenever the list still holds a line.
- **Blocked (`--no-listen` only):** open items remain, but every one waits on parked work, directly or transitively. Report **Decisions made for you** first ([the rules](#decisions-made-for-you)), then items shipped this run (with SHAs), each gate and what is needed to clear it, the waiting dependents, and where partial work was preserved. Without `--no-listen`, this state listens instead.
- **Hard stop only:** the user explicitly interrupts, or the runtime forces a stop (session or tool limit, killed process, a listener that exited `4`, or `2` because its board is gone, a rebase conflict that needs the user, a [refused pull](#a-refused-pull) with nothing left to dispatch, lost push access that blocks every remaining ship). Report progress (**Decisions made for you** first, then verified, in-flight, parked, **next actionable pick**) so a later `/loopx <wN>` can resume; the decisions go first because a later session cannot recover them. **Never** choose this exit yourself while step 1 still has a known next item.

**Not an exit:** "checkpoint", "budget", "long enough", "several items shipped already", "the queue is empty for now" (that is **Listen**), "resume with `/loopx <wN>` to pick up at NNN" while actionable items remain, a red main or a slow CI, new work arriving while you drain, a peer session busy on the same workstream, or a queue that grows faster than you drain it. Listing parked gates in a report is a reminder, never a reason to stop: they are parked precisely so the loop continues past them. If you can name the next pick, dispatch it and continue.

When one of the three exits genuinely holds, clear the guard with `python3 scripts/loopx-guard.py end`, then give the final report. Until you run that, the `Stop` hook keeps handing the turn back with the next pick, or with the instruction to start the listener. That is the intended behaviour, not a fault to work around. Never clear it to end a run that has an actionable item left. (The guard clears itself when the listener gives up after 24 hours.)

## Guardrails

- **Keep going when the next item is known.** Knowing that `226` (or any later note or milestone) is next is a reason to dispatch it now, not to stop and tell the user to re-invoke `/loopx`.
- **Orchestrate, don't implement.** The orchestrator picks, dispatches, verifies, records, and listens. Item bodies, code, triage evidence, board moves, and ships are the worker's. The exceptions are the fallback park in step 3 and Codex's inline run.
- **Verify, don't trust.** An outcome counts only after `outcome` confirms it on `origin/main`.
- **Facts come from the guard.** `board` says what is ready, waiting, changed, due, and red. Do not re-derive them by reading the board yourself, and do not second-guess `waiting`.
- **Own red first.** A workflow this loop's push turned red, or may have, is fixed before any board item. Red that only others can have caused is met at ship time, where the worker fixes it if it can and ships either way. The loop never waits for CI.
- **Board, then routines, then listening.** Never run a routine while a board item is actionable, return to step 1 after every routine, and never run a routine that `board` did not return as `next`. Routines spend tokens on purpose; their interval and the daily budget (plus `when: changed` where opted in) are what bound that spending.
- **Mark the wait, and launch once.** `dispatch` before launching any worker, and never launch a second worker for a label that is already in flight. A verified `outcome` or a recorded routine run clears the mark; `settle` is for the fallback park, a teammate's leftovers, and a launch that failed.
- **Every item ends somewhere.** Shipped, `done/`, `blocked/`, deleted, or promoted. An item left open and untouched because it looked hard is not an outcome: it is a block, and it needs a written gate.
- **One worker, one item, one board outcome per ship.** Never run two workers at once, and never let one worker take two items. Parallel loops run in separate clones, not in worktrees of this one.
- **The tree is shared.** Never stash, stage, discard, or rewrite a teammate's uncommitted work.
- **Stay in `<wN>`, and in the run's limits.** Only pick items from the requested workstream that `board` lists. Fixing a red main is the one piece of work that is in scope for every workstream.
- **A private board stays private.** Nothing from `.internal/` is committed or named in anything that is ([Private boards](#private-boards)).
- **Report honestly.** Relay what workers flagged (skipped steps, mocks, flakes) in the drained and final reports, and every line of their `decisions:` word for word under **Decisions made for you**. Do not present a close-by-triage as implemented work, or a fallback park as the worker's.

## Arguments

$ARGUMENTS
