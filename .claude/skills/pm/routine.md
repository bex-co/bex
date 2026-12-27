# `/pm routine`: edit a workstream's routine list

The rule that stands under [`routine` in `SKILL.md`](SKILL.md#routine-wn-add-name-every-alwayschanged-paths----command--routine-wn-remove-name--routine-wn-budget-n) holds here.

Edit the workstream's routine list, `wN/routine/README.md` ([template below](#routine-list-wnroutinereadmemd)). `/loopx <wN>` runs the listed routines only when the queue is drained. `scripts/loopx-guard.py` schedules them: each row runs on its own interval, and new board items always go first. The list holds configuration only: it is not an item and never moves to `done/`. Run history stays out of the board, in `.git/loopx/`.

- `add`: everything after `--` is the `<command>`, stored verbatim. It can be any command a `/loopx` worker can carry out: a slash command with all of its arguments (`/rt-remove-dead-code go`, `/qa-find-bugs-cli w4`, `/simplify`), a shell command, or a task in plain words. Nothing is appended at run time, so spell out every argument (a QA skill needs its target workstream to file into this one).
  - Refuse unless `<name>` is a unique lowercase slug (letters, digits, dashes; it keys the run state), `<every>` is an interval like `30m`, `24h`, `3d`, or `1w`, and the command contains no `|` (wrap a pipeline in a script). When the command is a slash command for a repository skill, confirm `.claude/skills/<skill>/SKILL.md` exists.
  - `when` defaults to `always` (run every interval). `changed` is an opt-in token saver: run only after one of the comma-separated repository-relative `paths` changed (any path when none are given), and double the interval after a run that ships nothing.
  - Pair a short interval with a matching `budget`, or the default of 4 runs/day caps it. Create the file from the template if it does not exist (git does not track an empty `routine/` directory).
- `remove`: delete the row with that name. Keep the file even when the table is empty: an empty table means no routines.
- `budget`: set the `Budget: N runs/day` line (default 4 when absent).
- **Verify before returning:** run `python3 scripts/loopx-guard.py routine-due <wN>` and confirm the reply lists no `problems` for the rows you touched. It reads `origin/main`, so it shows the change only after it ships; before that, check the rows by hand against the template.

## Routine list `wN/routine/README.md`

```markdown
# wN routines

Routines `/loopx wN` runs on schedule whenever the queue is drained; new board items always go first. A command is run verbatim: a slash command with its arguments, a shell command, or a task in plain words. `when: always` (the default) runs every interval; `when: changed` also waits for one of its `paths` (any path when empty) to change and backs off after empty runs. Edit with `/pm routine`.

Budget: 4 runs/day

| name         | command                   | every | when    | paths |
| ------------ | ------------------------- | ----- | ------- | ----- |
| go-dead-code | `/rt-remove-dead-code go` | 24h   | changed | lego  |
```
