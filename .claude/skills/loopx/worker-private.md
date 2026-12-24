# `/loopx` worker: an item on a private board

An item labelled `.internal/wN/<id>` sits on a private board: gitignored, present only in this checkout, and kept off the public board because it must not be disclosed before it ships. Everything else in [`worker.md`](worker.md) holds, with these differences:

- **Board writes stay local.** Apply every `/pm` write (task status, `done/`, `blocked/`, a gate, the README line, a promote, a new note) under `.internal/wN/` instead of `.pm/<wN>/`, and never stage it (`git add -f` included). An outcome with no code ships nothing, so there is no `docs(pm): …` commit. Your outcome is on `origin/main` once your code is; the move stays local.
- **Nothing you ship names the private board.** Commit messages, PR bodies, code, comments, test names, docs, ADRs and the public `.pm/` board carry no `.internal/` path, no private item or task id (drop the `(wN/mN tNNN)` suffix public commits carry), and no finding number, scan id, report name or severity. The item cites such things for you; never copy them out. The pre-push hook refuses a push that names a `.internal/` path or a private item: reword the unpushed commit, never bypass the hook.
- **Your result block may name it.** It goes to the orchestrator, not to git.

[`worker.md`](worker.md#private-boards)'s rule on a security fix's commit message holds here as on every board.
