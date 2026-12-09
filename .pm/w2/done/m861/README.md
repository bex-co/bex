# w2 · m861 — Deploy a specific commit picks from the branch's recent commits, as on Render

**Worker:** worker2 **Goal:** a service's Manual Deploy → **Deploy a specific commit** lists the linked branch's recent commits and finds an older one by SHA or commit URL, as Render's picker does, instead of taking a typed SHA alone. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api lists a branch's recent commits — **DONE** | 1h | — |
| [t002](done/t002.md) | Look a commit up by short SHA, full SHA or commit URL — **DONE** | 40m | t001 |
| [t003](done/t003.md) | GraphQL serves Render's `queryServerRepoCommits` and `queryServerRepoCommit` reads — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | The Deploy a specific commit dialog becomes Render's commit picker — **DONE** | 1h15m | t003 |
| [t005](done/t005.md) | Ledger rows and a walk on dev-2 and production — **DONE** | 40m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t008 |

## Definition of done

- On a web service connected through the GitHub App, Manual Deploy → **Deploy a specific commit** lists the linked branch's latest 10 commits (the short SHA, linking to the commit, and the message's first line; amended 2026-12-08: Render's `commitFields` and its picker's two columns carry no time), and typing filters them.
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
  - Absorbs the service half of [w1/273](../../../w1/done/273.md). Its Build Source half is [w2/m862](../m862/README.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deploys](../../../../docs/ADR018/deploys.md), Trigger a deploy row.
- **Expected outcome:** an owner rolls a service to an earlier commit from the dashboard without copying its SHA from GitHub, as on Render.
- **Why now:** w2/m862 builds on t001's list and t002's lookup. Every open w2 item before this filing was BLOCKED, so w2 has the capacity, and w1 has 20 queued notes ahead of w1/273.
- **Decision state:** no divergence is proposed. Render has no REST or MCP operation that lists commits, so REST and MCP stay unchanged; adding one would be a bex extension and is out of scope.
- **Render parity task:** included: GraphQL and the dashboard change.

## Evidence (2026-12-08, `/loopx w2`)

- **Render's picker, read from its bundle** (entry chunk `index-C1TLYQNg.js`, no sign-in): `queryServerRepoCommits($id, $branch, $num)` reads `server.repo.commits(branch, num)` and `queryServerRepoCommit($id, $ref)` reads `server.repo.commit(ref)`, both as `commitFields` (`id`, `message`, `shortId`, `url`). The picker opens on 10 commits (`cache-and-network`, read again on focus after 15 s), filters them by SHA prefix or message words, reads a commit URL's SHA in the browser (`/commits?/<7–40 hex>`), and looks up a SHA, that SHA or a ref after 500 ms (`no-cache`). Columns Commit and Message; Deploy commit stays disabled until a shown commit is chosen.
- **t001–t003.** `github.Client.ListCommits` and `Service.recentCommits` (installation token for the repository's account, else anonymous; another host answers `REPO_COMMITS_UNLISTABLE`; a 404 is an empty list only when the repository itself is visible; 10 s cache per workspace, repository, branch and size). GraphQL `Service.repoCommits(branch, num)` and `Service.repoCommit(ref)` nest on the service, because bex's `Service.repo` is the repository URL; both need `can_view`, refuse a cron job, an image-backed service and a Build Source-linked service by name, and `num` outside 1–100. t002's commit-URL parsing lives in the dashboard, as on Render, so a URL for another repository looks its SHA up in this one and answers "No commit matches".
- **t004.** `dashboard/src/features/services/components/deploy-commit-picker.tsx` with `hooks/use-commit-picker.ts`, `hooks/use-repo-commits.ts` and `lib/commit-query.ts`: Render's description, the Auto-Deploy warning while it is on, the search, ten rows in a fixed-height list, and Render's six states (could not load, no commits on the branch, could not look up, no match, not a commit, no recent match), in eight languages. A repository bex cannot list keeps the typed-SHA field.
- **t005, dev-2** (bex-api rebuilt from this change; workspace `tea-dcc6ltpjg4r7l50439dg` (disposable)): a web service on `github.com/render-examples/express-hello-world` listed its 10 latest commits at 1440 px; `5cbf2d3` (the 13th) was found by short SHA and deployed (`dep-dcc901hjg4r29rfohaa0`, commit `5cbf2d39423f…`, auto-deploy turned off); at 390 px words with no match showed Render's sentence, Reset search cleared it, and a listed commit deployed (`dep-dcc908hjg4r29rfohabg`, `aa449532ec7b…`). A missing branch read an empty list, `deadbee` no match, `num: 500` a refusal. The service was deleted afterwards. The builds themselves failed on dev-2's runtime image download, which is the environment's, not the picker's.
- **t006, Render parity.** Render has no REST or MCP read of a service's commits, so REST and MCP are unchanged; REST `commitId`, MCP `trigger_deploy` and the deploy hook keep their tests. Render's names nest under `server.repo`; bex's are `Service.repoCommits` and `Service.repoCommit` (ADR018 § Deploys: Trigger a deploy). The ledger rows read `matched`.
- **t007.** `/simplify`: `blueprintToken` reuses the new `connectionToken`; nothing else to change.
- **t008.** `internal/github/recent_commits_test.go`, `internal/apps/repocommits_test.go`, `commit-query.test.ts`, `use-repo-commits.test.ts` and the commit cases of `manual-deploy-button.test.tsx`.
- **Unlistable host, dev-2:** a web service on `gitlab.com/render-examples/flask-hello-world` answered `repoCommits` with `REPO_COMMITS_UNLISTABLE` (the dashboard keeps the typed-SHA field) and `repoCommit(ref: "d832d0d")` its full SHA, message and GitLab commit URL; the service was deleted afterwards.
- **Shipped** in `515b7e696e` (2026-12-08).
- **Left (parked 2026-12-08):** t005's production walk once production carries `515b7e696e`: on a disposable `bex-canary` service, deploy a commit chosen from the list, record the pin and the deploy id here, delete the service, then t009.
- **Unblocked 2026-12-09** (`/loopx w2`, verified evidence): production's pin `6836912b0336` (`a8d9e9aa3f`, `chore(deploy): pin platform images to 6836912b0336`, the newest pin on `origin/main`) carries `515b7e696e` (`git merge-base --is-ancestor 515b7e696e 6836912b0336` succeeds), so the gate cleared by itself. Next: t005's walk on a disposable `bex-canary` service (deploy a commit chosen from the list, record the pin and deploy id, delete the service), then t009.
- **t005, production** (2026-12-09): production pin `6836912b0336` (`a8d9e9aa3f`); `bex-api` 2/2 and `bex-controller-manager` ran its `bex-operator@sha256:e632414fbf1e…` and the dashboard its `bex-dashboard@sha256:3f8338d059b0…`. In `bex-canary` (`tea-daif693dqjvc73e7as3g`), web service `qa-20261209-m861-4fe918` (`srv-dcciueetmb5s73e8lra0`, disposable) on the public Git URL `https://github.com/render-examples/express-hello-world` (`bex-canary` has no GitHub connection) went live on `039c347` (`dep-dcciueetmb5s73e8lrag`).
  - At 1440 px, Manual Deploy → **Deploy a specific commit** showed Render's Auto-Deploy warning and listed the branch's 10 latest commits, `039c347` to `566a40b`, in the order GitHub's `/commits?sha=main` gives. Typing `express` narrowed them to 2. **`aa44953` was chosen from the list**, and Deploy commit opened `dep-dccj0h6tmb5s73e8lrig`, which checked out `aa449532ec7bab4a8eb539b2eaea34e6ba2f4217` and went live in 2m 48s. Auto-Deploy read Off afterwards, and the dialog opened again without the warning.
  - At 390 px: `9cc6e22` (the 12th commit) was found by short SHA, and `5a8be63`'s commit URL found that commit. A `/pulls` link read "That link isn't a commit. Paste a commit URL.", `purple elephant` read "No recent commit on `main` matches “purple elephant”. Search a SHA to find an older commit." and a single unknown word read "No commit matches …".
  - The service was deleted ("Service not found"; its pods terminated) and the QA sessions were logged out. Screenshots `qa-m861-picker-1440.png`, `qa-m861-picker-1440-chosen.png` and `qa-m861-picker-390-sha.png` stay local in `.playwright-mcp/`.
  - **GitHub App path** (read-only): on a web service in the `bex` workspace whose repository is private (GitHub's API answers 404 without a token, so the list can only come through the App installation), the dialog listed 10 commits and was cancelled without deploying.
  - `bash scripts/render-dashboard-ops.sh` reports nothing for `queryServerRepoCommit` or `queryServerRepoCommits` (both `matched`). Its other findings come from Render's 2026-12-09 bundle and are outside this milestone.
- **Closed 2026-12-09** (t009): every DoD line holds: the list, the lookups and the states on production, the typed-SHA field for an unlistable host on dev-2, `disableAutoDeploy` on Deploy commit, and the ledger rows `matched`.
