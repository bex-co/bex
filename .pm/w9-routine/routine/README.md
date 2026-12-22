# w9-routine routines

Routines `/loopx w9-routine` runs on schedule whenever the queue is drained; new board items always go first. A command is run verbatim: a slash command with its arguments, a shell command, or a task in plain words. `when: always` (the default) runs every interval; `when: changed` also waits for one of its `paths` (any path when empty) to change and backs off after empty runs. Edit with `/pm routine`.

Budget: 4 runs/day

The `alert-triage` row was added on 2026-12-15 by [w9-routine/m1171](../blocked/m1171/README.md) t003, at the user's request of 2026-12-14 (`/pm them to w9-routine`) that a warning firing with no board item owning it becomes one ([ADR130](../../../docs/ADR130-registry-storage-ownership-and-capacity.md) D5).

| name | command | every | when | paths |
| --- | --- | --- | --- | --- |
| alert-triage | Fetch production's kubeconfig with `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>` and run `git fetch origin`, then run `KUBECONFIG=<that path> bash scripts/alerts-unowned.sh`. For each alert it prints, `/pm add w9-routine` one note naming the alert, its labels with any non-bex ids hashed, when it started, and the runbook its annotation names; ship the notes as one board commit. | 24h | always | |
