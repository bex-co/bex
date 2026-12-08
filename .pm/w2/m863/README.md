# w2 · m863 — A typed or pasted branch is checked against the repository's branches, as Render's forms do

**Worker:** worker2 **Goal:** every dashboard form that takes a branch looks it up in the repository, saves the repository's own spelling and refuses a branch the repository lacks with Render's sentence, and a pasted `…/tree/<ref>` link fills Branch with the longest prefix that is a real branch, so a typo or a branch with a `/` fails in the form, not at checkout. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | bex-api looks a branch up, trying Render's spellings | 1h | — |
| [t002](t002.md) | bex-api answers which prefixes of a `/tree/` ref are branches | 40m | t001 |
| [t003](t003.md) | GraphQL serves Render's `gitRepoBranchesNamed` and `gitRepoRefBranches` reads | 30m | t001, t002 |
| [t004](t004.md) | Every Branch field checks the branch, with Render's sentences | 1h30m | t003 |
| [t005](t005.md) | A pasted `/tree/` link fills Branch with the longest real branch | 45m | t003 |
| [t006](t006.md) | Ledger rows and a walk on dev-2 | 30m | t004, t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 45m | t007, t008 |
| [t010](t010.md) | Closeout | 15m | t009 |

## Definition of done

- The new-service forms (GitHub and Public Git), New Build Source, a service's Update Source, Build Source Settings and the service and cron job Settings Branch editors each refuse a branch the repository lacks with "Branch not found in this repository. Choose another branch.", and show "Couldn't check that branch. Try again." when the lookup fails.
- A branch typed in another case (`Main` for `main`) is found and saved in the repository's spelling, as Render tries the lower, upper and capitalized forms.
- A pasted `https://github.com/<owner>/<repo>/tree/feature/x/dir` fills Branch `feature/x` and Root Directory `dir` when `feature/x` is a branch, in the new-service form and on New Blueprint.
- A repository bex cannot read still takes the typed name, as today.
- Blueprint Settings' existing refusal (w3-routine/m679) is unchanged.
- `gitRepoBranchesNamed` and `gitRepoRefBranches` read `matched` in `docs/render-artifacts/dashboard-operations.md`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-07; aspect: choosing the Git commit and branch a deploy or build uses), item 3, filed by `/pm them to w2`, read against `origin/main@e66ce89af2` and re-read at `b475cc27a4`.
  - Render's dashboard bundle (entry `index-oEQgs4-r.js`, read 2026-12-07 by w1/257 with no sign-in): the new-service forms and the Branch editors on a service's, cron job's, Blueprint's and Build Source's Settings look the name up (`gitRepoBranchesNamed`), also in lower, upper and capitalized spellings, take the repository's spelling, and refuse an unknown one. For `…/tree/<ref>`, `gitRepoRefBranches` asks which prefixes of `<ref>` are branches (up to 20) and fills Branch with the longest.
  - bex: only Blueprint Settings refuses a missing branch (w3-routine/m679). The new-service Public Git field takes a `/tree/` page's first segment as the branch (`parseGitHubPage`, `dashboard/src/common/lib/utils/git-url.ts`, w4/576), and New Blueprint's deploy link takes everything after `/tree/` (`dashboard/src/features/blueprints/lib/deploy-link.ts`). bex-api's `ListBranches` (`lego/backend/internal/github/service.go`) and the public Git ref advertisement (`public_git.go`) already read a repository's branches.
  - Absorbs [w1/274](../../w1/done/274.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md), Git connections row.
- **Expected outcome:** a mistyped branch, or a branch with a `/` pasted as a link, is caught in the form instead of costing a failed build and its pipeline minutes.
- **Why now:** independent of w2/m861 and w2/m862, so it runs beside them on the same idle workstream; every form it touches already exists.
- **Decision state:** the brainstorm's **assumption**, not a user decision: the check is a dashboard behavior, as on Render. What Render's REST and MCP answer for an unknown branch is uncaptured (it needs a Render account, the same gate as `w34-routine/001`), so REST and MCP are unchanged and no divergence is proposed.
- **Render parity task:** included: GraphQL and the dashboard change.
