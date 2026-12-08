# w2 · m861 — Deploy a specific commit picks from the branch's recent commits, as on Render

**Worker:** worker2 **Goal:** a service's Manual Deploy → **Deploy a specific commit** lists the linked branch's recent commits and finds an older one by SHA or commit URL, as Render's picker does, instead of taking a typed SHA alone. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | bex-api lists a branch's recent commits | 1h | — |
| [t002](t002.md) | Look a commit up by short SHA, full SHA or commit URL | 40m | t001 |
| [t003](t003.md) | GraphQL serves Render's `queryServerRepoCommits` and `queryServerRepoCommit` reads | 45m | t001, t002 |
| [t004](t004.md) | The Deploy a specific commit dialog becomes Render's commit picker | 1h15m | t003 |
| [t005](t005.md) | Ledger rows and a walk on dev-2 and production | 40m | t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 45m | t006, t007 |
| [t009](t009.md) | Closeout | 15m | t008 |

## Definition of done

- On a web service connected through the GitHub App, Manual Deploy → **Deploy a specific commit** lists the linked branch's latest 10 commits (short SHA, message, author time), and typing filters them.
- Pasting an older commit's short or full SHA, or a GitHub commit URL, finds it. A link that is not a commit reads "That link isn't a commit. Paste a commit URL.".
- Render's other states read as Render's: "No recent commit on `<branch>` matches “x”. Search a SHA to find an older commit.", "No commit matches x.", "Couldn't load the latest commits." (a typed SHA still deploys) and "No commits on `<branch>` yet.".
- A repository bex cannot list (a public repository on a host other than GitHub) keeps the typed-SHA field.
- **Deploy Commit** deploys the chosen commit and turns auto-deploy off, as today (`disableAutoDeploy: true`).
- `queryServerRepoCommit` and `queryServerRepoCommits` read `matched` in `docs/render-artifacts/dashboard-operations.md`, and a walk on a first-party service in `bex-canary` deploys a commit chosen from the list.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-07; aspect: choosing the Git commit and branch a deploy or build uses), item 1, filed by `/pm them to w2`, read against `origin/main@e66ce89af2` and re-read at `b475cc27a4`.
  - Render's docs ([deploys § Deploying a specific commit](https://render.com/docs/deploys#deploying-a-specific-commit), read 2026-12-07): "select a commit from the list. You can also paste a commit SHA into the text field."
  - Render's dashboard bundle (entry `index-oEQgs4-r.js`, read 2026-12-07 by w1/257 with no sign-in): one picker serves a service's Deploy a specific commit and a Build Source's Build a specific commit. It lists the branch's latest 10 commits, filters them as you type and looks up a SHA or commit URL that is not among them.
  - bex: the dialog is a SHA field alone (`dashboard/src/features/services/components/manual-deploy-button.tsx`). bex-api has no commit list (`lego/backend/internal/github/`), though `BranchCheckHistory` (`feedback.go`) already pages `/commits?sha=<branch>` and `commitSource.ResolveCommit` (`service.go`) resolves a ref.
  - Absorbs the service half of [w1/273](../../w1/done/273.md). Its Build Source half is [w2/m862](../m862/README.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deploys](../../../docs/ADR018/deploys.md), Trigger a deploy row.
- **Expected outcome:** an owner rolls a service to an earlier commit from the dashboard without copying its SHA from GitHub, as on Render.
- **Why now:** w2/m862 builds on t001's list and t002's lookup. Every open w2 item before this filing was BLOCKED, so w2 has the capacity, and w1 has 20 queued notes ahead of w1/273.
- **Decision state:** no divergence is proposed. Render has no REST or MCP operation that lists commits, so REST and MCP stay unchanged; adding one would be a bex extension and is out of scope.
- **Render parity task:** included: GraphQL and the dashboard change.
