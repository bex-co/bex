# `/loopx` worker: an item on a private board

An item labelled `.internal/wN/<id>` or `.internal/<dir>/wN/<id>` sits on a private board: gitignored, present only in this checkout, and kept off the public board because it must not be disclosed before it ships. Everything else in [`worker.md`](worker.md) holds, with these differences. Use the label as you were given it, in `item:` and in `outcome --check`.

- **Board writes stay local.** Apply every `/pm` write (task status, `done/`, `blocked/`, a gate, the README line, a promote, a new note) under the board (the label without its `/<id>`) instead of `.pm/<wN>/`, and never stage it (`git add -f` included). An outcome with no code ships nothing, so there is no `docs(pm): …` commit. Your outcome is on `origin/main` once your code is; the move stays local.
- **Nothing you ship names the private board.** Commit messages, PR bodies, code, comments, test names, docs, ADRs and the public `.pm/` board carry no `.internal/` path, no private item or task id (drop the `(wN/mN tNNN)` suffix public commits carry), and no finding number, scan id, report name or severity. The item cites such things for you; never copy them out. The pre-push hook refuses a push that names a `.internal/` path or a private item: reword the unpushed commit, never bypass the hook.
- **Look for a fix another clone shipped.** A security fix's commit names no item either, so before triage and again after `/land`'s rebase, run `git log --oneline origin/main -- <the item's files>`. A commit since the item was written that already fixes it makes the item **already met** (`worker.md`'s _Already fixed by someone else_), citing that SHA; one that fixes part of it narrows your change to the rest.
- **Your result block may name it.** It goes to the orchestrator, not to git.

[`worker.md`](worker.md#private-boards)'s rule on a security fix's commit message holds here as on every board.
