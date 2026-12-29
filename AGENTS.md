# AGENTS.md

bex is the open-source, AI-native Render alternative: Go in `lego/` (workspace modules `types`, `operator`, `backend`, `cli`), the dashboard in `dashboard/`, design records in `docs/ADR*.md` (a record's own **Status:** line is authoritative), the PM board in `.pm/`. Conventions are carried by checks, not prose: `make lint` / `make test` (from `lego/operator/`), `go test ./...` (in `lego/backend`, `lego/cli`), `yarn lint && yarn test` (in `dashboard/`), and `bash scripts/ship-gates.sh`. Read a failing check's message before changing code.

## Rules

- **Render parity first** ([ADR008](docs/ADR008-vision.md#render-parity-first)): every customer-facing behavior matches render.com in every workspace.
  - When an ADR or earlier design conflicts with parity, amend it; never keep the divergence.
  - A divergence stands only when its section file under [docs/ADR018/](docs/ADR018/) records the user's sign-off.
  - Allowlists and canaries are temporary: each needs a dated widen-to-every-workspace task in the same milestone.
  - Never park parity work on an optional decision: ship the parity-sufficient choice and file variants as follow-ups.
  - Auth and security are the exception: use Kratos, Hydra and OpenFGA as configured, and record what they cannot match as a divergence awaiting sign-off instead of building it ([`.pm/DO_NOT_DO.md` `#AUTH-UPSTREAM`](.pm/DO_NOT_DO.md)).
- **Commit or push only when the user runs `/land` (`$land` in Codex), `/loopx`, `/pmx`, `/release` (tags only) or `/qa-find-bugs`, or asks for an `rt-*` routine.** Claude Code's built-in `/ship` and `/steward` authorize nothing here. Honor audit-only or no-ship limits.
- **Work in this checkout, on `main`; avoid `git worktree`.** Read another revision with `git show origin/main:<path>`, and edit only once `main` is up to date. Parallel loops run in separate clones (`/loopx`).
- **Don't commit one-off scripts.** If nothing will run it again, it stays in a temp dir.
- **A red main never blocks you.** Fix it first in a lone `fix(ci): …` commit if you can; otherwise ship anyway and report it.
- **The repository is public.** Never print `.env` or a kubeconfig, and never put another tenant's ids, names or emails in commits, tests, docs or the board.
- **Local dev environments are pre-approved:** `scripts/dev-env.sh <N> …` and `scripts/mock-cluster.sh`, destructive recovery included. Stay inside your own `dev-N`.
- **Production access:** run `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>` before concluding you have none.
