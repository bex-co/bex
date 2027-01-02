---
name: pm
metadata:
  internal: true
description: "Read or change the .pm board: status, workstreams, inbox notes, milestones, tasks, routines. Use for board status or a board mutation (create, promote, add, complete, schedule)."
allowed-tools: Read, Write, Edit, Bash(ls:*), Bash(find:*), Bash(cat:*), Bash(mv:*), Bash(git rm:*), Bash(git fetch:*), Bash(git ls-tree:*), Bash(bash scripts/prettier-md.sh:*), Bash(python3 scripts/pm-board-validate.py:*), Bash(bash scripts/docs-links-validate.sh:*), Bash(python3 scripts/loopx-guard.py routine-due:*), Bash(python3 scripts/pm-roll-closed.py:*)
---

# Task: Arrange the `.pm` board

`/pm` is the only skill that files and schedules board items: workstreams, notes, milestones, tasks and routines. A `/loopx` worker also lands an item's outcome (done, `blocked/`, or delete) under these same conventions ([`../loopx/worker.md`](../loopx/worker.md#3-land-the-outcome)). No other skill writes to `.pm/`. `/pm` arranges milestones and tasks under the conventions below. `/pm-brainstorm` proposes; `/pm` materializes. This file is the **canonical** definition of the board conventions — hierarchy, sizing rule, quality gate, standing closing tasks, templates — with [`unblock.md`](unblock.md) and [`routine.md`](routine.md) beside it, each read when a step needs it. `/pm-brainstorm` reads it at runtime and must not restate or diverge from it. Parse the subcommand from `$ARGUMENTS` (default = `status`).

## The `.pm` hierarchy

| Level | Path | Meaning | Effort |
| --- | --- | --- | --- |
| Workstream | `wN/` (`w1`, `w2`, `w3`, …) | a general-purpose worker queue; `README.md` + inbox notes | — |
| Inbox note | `wN/NNN.md` (`w1/005.md`) | one idea or a **sub-hour** unit of work, plain markdown | ≤ ~1h |
| Milestone | `wN/mN/` (`m1`, `m2`, …) | a shippable chunk: `README.md` + task files | **> ~1h**, multiple tasks |
| Task | `wN/mN/tNNN.md` | a single unit | tens of minutes |
| Routine list | `wN/routine/README.md` | scheduled commands `/loopx <wN>` runs when the queue is drained | — |

## Rules (enforce every time)

- **Respect the anti-goals.** Read `.pm/DO_NOT_DO.md` before proposing or materializing work. Do not create milestones/tasks that conflict with it.
- **The board is public.** Anyone can read `bex-co/bex`, every `.pm/` file (`done/` and `blocked/` included) and `docs/`, and git keeps a line after it is edited ([the root `AGENTS.md` rule](../../../AGENTS.md)).
  - Name only bex's own fixture workspaces and services: those in `scripts/lib/first_party_workspaces.txt`, plus the disposable QA and drill workspaces a run creates and deletes, each marked `(disposable)` on the line that names it.
  - Hash other tenants' ids (pipe the text through `scripts/ops/lib/public_log.py`), and each service or app name, domain, email and metering value (`python3 scripts/ops/lib/public_log.py tag <kind> <value>`, since the filter leaves those as they are), or leave them out. Neutral words work too ("a Scale customer workspace", "customer workspace 3 of 11"). The full detail stays in your own local notes.
  - `scripts/ship-gates.sh` warns about an added `tea-` id that is neither listed nor marked. The warning never stops a ship.
- **A private board follows the same conventions in its own place.** `.internal/wN` or `.internal/<dir>/wN` ([`/loopx` § Private boards](../loopx/SKILL.md#private-boards)) holds work that must not be disclosed before it ships. Write its files there instead of `.pm/wN/`, take its numbers from `python3 scripts/pm-next-free.py --worker .internal/wN`, which continues above a public `.pm/wN` of the same name so that the push check can tell their ids apart, and format them with `bash scripts/prettier-md.sh <path>`. Nothing on it is staged or committed, and nothing that is names it. `scripts/pm-board-validate.py` reads only `.pm/`: `python3 scripts/loopx-guard.py board .internal/wN` is the check that parses a private board, for the session that files on it and never for a task a `/loopx` worker runs (see Closeout below).
- **Workers are general-purpose.** Every `wN` may take work anywhere in the bex project. Workstream placement records scheduling and history, not a permanent mission, specialty, component boundary, or ownership claim. Do not assign themes or missions to workstreams, and do not use prior milestones to reject otherwise appropriate work.
- **Sizing rule.** A milestone must be **> ~1 hour of work across more than one task**. If a chunk is ≤ ~1h (tens of minutes, a task or two), do **NOT** create an `mN/` directory — record it as a loose inbox note `wN/NNN.md`. Tasks take tens of minutes; milestones take hours.
- **A gate that clears by itself has one checkable form.** A parked item's gate lives in its workstream line's `**BLOCKED (…)**`. When it waits for production to run some commits, it names them as ``pin must carry `<sha>`[, `<sha>`…]``: commits on `main`, full or abbreviated (for "the second deploy after X", name the pin commit of the first). When it waits for a time, it says `date gate: YYYY-MM-DD` or `date gate: YYYY-MM-DDTHH:MMZ` (a bare date means 00:00Z). A gate can carry both, and free text around them says what the worker does next. `python3 scripts/pm-board-validate.py` refuses a BLOCKED summary that waits for a production pin, deploy or roll, or names a date gate, without its form, or whose pin gate names a commit the pushed head does not carry (an id a rebase replaced). `python3 scripts/loopx-guard.py board <wN>` lists the item under `blocked.ready` once the newest `chore(deploy): pin platform images to <sha>` on `origin/main` whose `deploy.yml` `deploy` job rolled it contains every named commit and the date has passed, and `/loopx` resumes it with no board change (`scripts/pm_gates.py` reads both forms). Gates that need a person (a decision, a credential, hardware) stay free text. When the pin part of such a gate already holds, record it as a fact ("production already carries `<sha>`") instead.
- **IDs must match the path.** A task's `id: wN/mN/tNNN` frontmatter must equal the directory it lives in. Never create a milestone dir whose path disagrees with the IDs inside it; if you find existing drift, flag and repair it.
- **Keep status in sync** across all three places it lives: the workstream `README.md` milestone checkbox, the milestone `README.md` `**Status:**` line + the `— DONE` marker in the task table, and each task's `status:` frontmatter.
- **Numbering:** every number counts within its parent: inbox notes (`NNN`, zero-padded) and milestones (`mN`) per workstream, `done/` and `blocked/` included, tasks (`tNNN`) per milestone; `wN` across the board. `w1/m5` and `w2/m5` are two milestones, so every reference names its workstream: `wN/mN`, `wN/mN/tNNN`, `wN/NNN`, in commit messages, the board, docs and code comments. Only a milestone's own files may write its tasks as a bare `tNNN`, and a workstream README its `**mN**` index entries; `scripts/board_ref_guard.py` (ship gate 21) refuses any other bare `mN` or `tNNN` a push adds. Every worker has its own checkout, so take numbers from `python3 scripts/pm-next-free.py --worker wN`, which fetches `origin/main` and prints that workstream's next free `mN` and `NNN` (its uncommitted and untracked files counted too). For `tNNN`, take the next number within the milestone; don't reuse a number. `python3 scripts/pm-board-validate.py` fails a change that adds a milestone number its own workstream already uses. Re-homing a milestone to another workstream takes the target's next free number when its own is taken there.
- **Re-check a filing between `/land`'s rebase and its push.** For each new item, run `python3 scripts/pm-search.py --all --open-only <its title's key terms>`, which now reads the rebased `origin/main`. If an item another session filed meanwhile covers it, drop or merge yours and say so in the commit.
- **Moves rewrite inbound links.** Any move (`done`, a milestone closeout, `blocked/`, `unblock`) leaves nothing pointing at the old path: search `docs/`, every `AGENTS.md` and `README.md`, `.pm/*.md`, every `.pm/*/README.md` and every `.pm/*/done/closed-*.md` for the old relative path and rewrite each link to the new one. Rewrite the moved files' own relative links too, for the folder they now sit in (`done/` and `blocked/` are one level deeper): `python3 scripts/loopx-guard.py outcome <wN> <id> --check` lists under `broken_links` each one an item's move into `done/` or `blocked/` broke. A file that is gone for good (purged evidence, a removed item) is written as plain text with its id, never as a link; report any link that can be neither rewritten nor made plain text. `bash scripts/docs-links-validate.sh` must exit 0 afterwards (it runs in CI, `.github/workflows/references.yml`), and it reads each workstream's own `.pm/wN/README.md` and its `done/closed-*.md` as well as `docs/`, every `AGENTS.md`/`README.md` and `.pm/*.md`.
- **A workstream README holds open work; its closed lines roll into `done/`.** A closed `- [x]` line stays in the README when it is checked. Once the README passes 384 KiB, roll it with `python3 scripts/pm-roll-closed.py <wN>`. This keeps it clear of the markdown size guard, which warns at 512 KiB and refuses at 768 KiB (`scripts/repo-artifact-guard.sh`, which names the command when it warns about a workstream README). The script moves every top-level `- [x]` line, with the indented lines under it, into new `wN/done/closed-K.md` files, each under 256 KiB. Each file keeps the README sections and order the lines had, and the script rewrites their relative links for `done/` and lists each file under the README's `## Closed items`. Open and parked lines, headings and prose stay, so `scripts/loopx-guard.py board`, `scripts/pm_gates.py` and `scripts/pm-board-validate.py` read the README as before. Nothing is appended to a `closed-K.md` later: the next roll writes the next K (counting `origin/main`). Ship the roll as its own `docs(pm): roll <wN>'s closed lines into done/` commit. If it conflicts on rebase, take main's README, delete the new `closed-K.md` files and run the script again. Never raise the size limit or exempt a file from it instead.
- Use `worker: worker1` unless the workstream README names another worker.
- **An item owns a firing alert only by saying so.** An item that works on an alert's firing, or waits for what will end it, carries ``**Owns alert:** `<alertname>` `` on a line of its own, with nothing else on it. The daily `alert-triage` routine lists the alert until an open or parked item does ([ADR010](../../../docs/ADR010-observability.md#three-tiers-critical-pages-warning-is-a-daily-digest-info-never-pages), "A mention is not an owner"). Keep the line when a note is promoted, and never add it for an alert the item only mentions.
- **Milestones must be meaningful.** Every milestone must include direct project-goal linkage, an observable expected outcome, and why this work matters now (dependency/risk/sequence rationale).
- **Every board item briefly explains why.** Milestones carry it in the milestone `README.md` (`## Source + Goal linkage`). Single tasks — inbox notes `wN/NNN.md` — carry it in the note itself: a one-line `Why: …` directly under the title (a sentence on the motivation/payoff is enough).
- **Every milestone ends with standing closing tasks**, appended after the implementation tasks whenever a milestone is materialized:

  1. **Render parity** — _only when the milestone is feature development or a fix that touches a user/tenant-facing surface._ Check that the change is consistent across every surface it exposes: REST, GraphQL, and MCP in `lego/backend/` (same fields, semantics, error shapes — bex-api is meant to be Render-compatible, see `docs/ADR006-bex-api.md`) and the `dashboard/` UI. Compare against the equivalent render.com behavior/API and flag any drift as follow-up work rather than silently diverging. For cloud coding-agent surfaces (agent sessions, `/agents`, sandboxes, PR delivery; `docs/ADR047-cloud-coding-agent-sessions.md`), the reference product is **Devin** instead of render.com, and the same check applies against Devin's observable behavior. Omit this task only for milestones with no REST/GraphQL/MCP/UI surface change (pure infra, operator-internal mechanism, docs, etc.) — note why it was omitted in the milestone's `## Source + Goal linkage`.
  2. **Simplify** — run `/simplify` over the code this milestone changed (reuse / simplification / efficiency; behavior-preserving).
  3. **Test coverage** — add meaningful tests for the behavior this milestone shipped. Tests must assert real behavior and failure modes; never game coverage with trivial, tautological, or snapshot-everything tests.
  4. **Closeout** — the final task, added last. When the milestone's other tasks are all complete **and its definition of done is actually met**, close the milestone: set every remaining task's `status: done`, move each `tNNN.md` to `wN/mN/done/`, mark every row `— **DONE**` and set `**Status:** done` in the milestone `README.md`, move the whole `wN/mN/` directory to `wN/done/mN/`, and check `- [x]` in the workstream `README.md`, then rewrite the links that pointed at the old paths (see **Moves rewrite inbound links**). Completing this task _is_ the move — running `/pm done <wN/mN/tNNN>` on it last triggers the milestone move (the `done` subcommand's step 4). Do **not** run it until the DoD holds: a milestone lands in `done/` when its observable end state is real, not merely when the code is written. When its steps name a check that the move landed, that check is `python3 scripts/loopx-guard.py outcome <wN> <mN> --check` on a public or a private board, never `board`, which is the `/loopx` orchestrator's.

  Each `depends_on` the last implementation task(s) (Simplify and Test coverage depend on Render parity when it's present; Closeout depends on Test coverage) and all count toward the `(N tasks)` total. `add-task` inserts new work **before** these (before Closeout) and updates their `depends_on`.

- After editing any `.md`, run `bash scripts/prettier-md.sh` (repo rule).

## Subcommands

### `status` (default)

Read the tree (`find .pm -type f -name '*.md'`, skipping `done/`) and `.pm/DO_NOT_DO.md`. Print, per open workstream: its milestones with `**Status:**`, and the **next actionable task** per milestone — the first non-done task whose `depends_on` are all satisfied. Also list open inbox notes, and the rows of the workstream's routine list when it has one. Then run a lightweight validation pass and flag:

- items conflicting with `.pm/DO_NOT_DO.md`,
- milestones missing `## Source + Goal linkage`,
- milestones whose definition of done is vague/non-testable,
- inbox notes missing a `Why:` line.

Touch no files.

### `new workstream`

Create the next free `wN/` with a role-neutral `README.md` from the workstream template below.

### `add <wN> <idea…>`

Create the next free inbox note `wN/NNN.md` with the idea as plain terse markdown (no frontmatter), with a one-line `Why: …` directly under the title. This is the default home for **sub-hour** work.

### `promote <wN/NNN>` / `new milestone <wN> <title>`

Apply the **sizing rule first.**

- If the work is **> ~1h and splits into more than one task**: create `wN/mN/` with `README.md` (milestone template) + one `tNNN.md` per task (task template) **+ the standing closing tasks (Render parity when it's feature dev/a fix touching REST/GraphQL/MCP/UI, then Simplify, then Test coverage, then Closeout)**, add the `- [ ] **mN** — …` line to the workstream `README.md`, and fill `## Source + Goal linkage` with source + goal linkage + expected outcome + why-now rationale (note there why Render parity was included or omitted).
- If it is **≤ ~1h**: do NOT create a milestone. Keep/append it as an inbox note `wN/NNN.md` (with its one-line `Why: …`) and tell the user why (too small for a milestone).

### `add-task <wN/mN> <title>`

Create the next `tNNN.md` from the task template and add its row to the milestone `README.md` table **before the standing closing tasks**, updating their `depends_on` to include it. Update the `(N tasks)` count in the workstream README.

### `done <wN/mN/tNNN>`

1. Set the task's frontmatter `status: done`.
2. In the milestone `README.md`: mark the row `— **DONE**` and update the `**Status:**` line (e.g. `todo (t001 done)`).
3. **Move** the file to `wN/mN/done/tNNN.md`.
4. If no open tasks remain in the milestone, **move the whole milestone** to `wN/done/mN/` and check its box (`- [x]`) in the workstream `README.md`.
5. **Rewrite inbound links** to every path this moved (the task file, and the milestone directory when it moved), and the moved files' own relative links, as **Moves rewrite inbound links** says, then run `bash scripts/docs-links-validate.sh`.

Show the intended moves before mutating if the user passed `DRY_RUN=1`.

### `unblock <wN/mN|wN/NNN> <decision or verified finding>`

Read [`unblock.md`](unblock.md) before you run it: how an outcome is recorded on a parked item, how the item goes back to the open tree, and what happens to one that turns out obsolete. These rules hold for it, and for anyone who touches a parked item:

- If both blocked and active copies exist, inspect and reconcile their history before moving anything; never overwrite one with the other.
- Preserve prior decisions and evidence; do not attribute a recommendation or silence to the user.
- Do not store secrets.
- A scope change needs an explicit basis; never remove an unmet DoD merely to clear a blocker. Verify gates before moving: a plan to grant access is not working access. If any necessary gate remains, keep the item in `blocked/` and update the workstream's BLOCKED summary with the precise remaining action.
- A deployed version is not proof that its live DoD passed: ready-for-QA work returns as pending verification.
- Implementation and verification belong to `/loopx <wN>` after the board is ready; this subcommand does not start a worker or grant commit/push permission.

### `routine <wN> add <name> <every> [always|changed] [paths] -- <command>` / `routine <wN> remove <name>` / `routine <wN> budget <N>`

Read [`routine.md`](routine.md) before you change a routine list: the format, the checks and the template. A row is a standing request to run the command, and to ship what it produces, every interval while `/loopx <wN>` runs. Add one only when the user asks for it, and write limits such as `DRY_RUN=1` or "report only" into the command itself.

## Templates

### Workstream `README.md`

```markdown
# wN — project workstream (<worker>)

**Worker:** <worker>. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [ ] **mN** — <title> (<N> tasks) ← from <source>
```

### Milestone `README.md`

```markdown
# wN · mN — <name>

**Worker:** <worker> **Goal:** <what shipping this achieves> **Status:** todo

## Tasks (in order)

| id   | title   | est | depends_on |
| ---- | ------- | --- | ---------- |
| t001 | <title> | 30m | —          |

## Definition of done

<observable, testable end state>

## Source + Goal linkage

- **Source:** <pointer to the inbox note / brainstorm / docs this came from>
- **Goal linkage:** <which project goal / pillar this advances>
- **Expected outcome:** <observable impact after shipping>
- **Why now:** <dependency / risk / sequence rationale>
```

### Task `tNNN.md`

```markdown
---
id: wN/mN/tNNN
title: <title>
worker: <worker>
status: todo
estimate: 30m
depends_on: [wN/mN/tMMM]
---

## Objective

<one paragraph>

## Context

- <concrete paths / k8s resources / facts>

## Steps

1. <step>

## Files

- <paths to touch>

## Acceptance criteria

- [ ] <testable check>

## Out of scope

- <deferred adjacent work>
```

### Inbox note `wN/NNN.md`

Plain terse markdown, no frontmatter — one idea or a sub-hour unit of work. Opens with, directly under the title:

```markdown
Why: <one sentence — motivation / payoff>
```

### Routine list `wN/routine/README.md`

Moved: [`routine.md`](routine.md#routine-list-wnroutinereadmemd).

## Arguments

$ARGUMENTS
