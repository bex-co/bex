# w28-routine routines

Routines `/loopx w28-routine` runs on schedule whenever the queue is drained; new board items always go first. A command is run verbatim: a slash command with its arguments, a shell command, or a task in plain words. `when: always` (the default) runs every interval; `when: changed` also waits for one of its `paths` (any path when empty) to change and backs off after empty runs. Edit with `/pm routine`.

Budget: 4 runs/day

| name | command | every | when | paths |
| --- | --- | --- | --- | --- |
| sign-up-qa | `/qa-find-bugs-sign-up w28-routine` | 24h | always |  |
