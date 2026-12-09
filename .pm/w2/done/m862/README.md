# w2 · m862 — A Build Source builds a chosen commit and deploys it to the services you pick, as on Render

**Worker:** worker2 **Goal:** a git Build Source builds any commit of its repository, picked from its branch's recent commits or found by SHA, and deploys that build to the linked services the owner chooses, as Render's **Build a specific commit** does; the refusal bex gives a linked service's `commitId` deploy then names a path that works. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `TriggerBuild` builds a chosen commit — **DONE** | 1h30m | — |
| [t002](done/t002.md) | GraphQL `triggerBuild` takes the commit, as Render's dashboard sends it — **DONE** | 40m | t001 |
| [t003](done/t003.md) | GraphQL serves Render's `artifactSourceRepoCommits` and `artifactSourceRepoCommit` reads — **DONE** | 30m | t002, w2/m861/t003 |
| [t004](done/t004.md) | Manual Build menu and the Build a specific commit dialog — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | A build's drawer gets Render's Commits tab — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Ledger rows, ADR097 and a walk on dev-2 — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007, t008 |
| [t010](done/t010.md) | Closeout — **DONE** | 15m | t009 |

## Definition of done

- On dev-2, a git Build Source with two linked services builds an older commit chosen in **Build a specific commit**. The build and the deploy it starts carry that commit's full SHA, only the service chosen in the dialog deploys it, and the other keeps its live deploy.
- The Build Source's Manual Build menu has Render's three entries: Build latest commit, Build a specific commit, Clear build cache & build. The dialog has Render's "Clear build cache" checkbox and a Next step that picks the linked services.
- A build's drawer has a **Commits** tab listing its branch's latest 25 commits.
- An image-backed Build Source refuses a commit by name. REST `POST /v1/build-sources/{id}/builds` keeps Render's `clearCache` / `deploy` body, unchanged.
- The refusal of a linked service's `commitId` deploy (`lego/backend/internal/deploys/service.go`, "build the commit on the build source and deploy with buildId") describes a path the dashboard and GraphQL now offer.
- `artifactSourceRepoCommit` and `artifactSourceRepoCommits` read `matched` in `docs/render-artifacts/dashboard-operations.md`, and ADR097 records the shipped behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-07; aspect: choosing the Git commit and branch a deploy or build uses), item 2, filed by `/pm them to w2`, read against `origin/main@e66ce89af2` and re-read at `b475cc27a4`.
  - Render's dashboard bundle (entry `index-oEQgs4-r.js`, read 2026-12-07 by w1/257 with no sign-in): a Build Source's Manual Build menu offers Build latest commit, Build a specific commit and Clear build cache & build. The commit dialog has a "Clear build cache" checkbox, then Next picks the linked services to deploy it to. A build's drawer has a **Commits** tab with the branch's latest 25.
  - Render's pinned OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`): `POST /build-sources/{buildSourceId}/builds` takes `clearCache` and `deploy` only, so the commit is a dashboard (GraphQL) capability on Render.
  - bex: `TriggerBuild` (`lego/backend/internal/deploys/build_sources.go`) takes no commit on any surface, while `deploys/service.go` refuses a linked service's `commitId` deploy with "build the commit on the build source and deploy with buildId", a step bex does not offer.
  - Absorbs the Build Source half of [w1/273](../../../w1/done/273.md). Its service half is [w2/m861](../../blocked/m861/README.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR097](../../../../docs/ADR097-build-sources.md) (Build Sources); [ADR018 § Services & lifecycle](../../../../docs/ADR018/services-lifecycle.md), Build Sources row.
- **Expected outcome:** a team sharing one build across services can rebuild an earlier commit and roll it to the services it chooses, as on Render, and bex's own refusal message stops pointing at a step that does not exist.
- **Why now:** bex's refusal for a linked service's commit deploy points at this missing step, so a user following it hits a dead end today. t003 reuses w2/m861's commit list and lookup.
- **Decision state:** no divergence is proposed. REST and MCP keep Render's shapes, which carry no commit for a Build Source build; adding one would be a bex extension and is out of scope.
- **Render parity task:** included: GraphQL and the dashboard change, and REST must be shown unchanged.

## Evidence (2026-12-08, `/loopx w2`)

- **Render, read from its bundle** (entry chunk `index-BY2z2jnX.js` and `ArtifactDrawer-*.js`, no sign-in): the Manual Build menu (`Gce`) holds Build latest commit (`buildArtifactSourceV2` with `{clearCache: false}`), Build a specific commit (shown while the source has a branch) and Clear build cache & build. The commit dialog (`Hce`) reads "Choose a commit from any branch. Then choose the linked services to deploy it to.", shows the service picker (`artifactSourceRepoCommits` / `artifactSourceRepoCommit`, `commitFields`) and a "Clear build cache" checkbox, and Next opens `BuildAndDeployLinkedServices` (`fD`) with nothing selected, `allowBuildOnly`, "Build commit" or "Build and deploy to N services", Back, and `input: {commitId, clearCache, deploy: none | custom}`; once started it opens the build. The drawer's Commits tab reads 25 commits with `createdAt`, a "Search commits…" box, "Couldn't load commits" (with "Something went wrong. Please try again." or "Commits on <branch> couldn't be fetched from your git provider. Please try again.") and "No commits found / Recent commits on <branch> will appear here.". t005's planned strings ("Couldn't load the latest commits.", "No commits on <branch> yet.") are the picker's, so the tab takes the drawer's.
- **t001–t003.** `deploys.BuildRequest{ClearCache, Deploy, CommitID}`: a commit build resolves the ref before any write, pins `spec.buildCommit` to the full SHA, records it on the build and every deploy it opens, refuses an unknown commit with the 404 `commit_not_found` ("… was not found in the build source's repository") and leaves the source's auto-build alone. GraphQL `triggerBuild(commitId)`; REST and MCP unchanged. `BuildSource.repoCommits(branch, num)` / `BuildSource.repoCommit(ref)` share `apps.RepoCommits` / `RepoCommit` with the service's under `core.WithBuildSources`; an image-backed source is refused by name; `GitCommit.createdAt` added.
- **t004–t005.** `manual-build-menu.tsx` (menu, the commit step with m861's picker, the shared linked-services step from `rebuild-and-deploy-dialog.tsx`), `use-build-latest-commit.ts`, `build-commits.tsx` (the build page's last section: bex's build is a page, not Render's drawer). The old Trigger Build dialog and its strings are gone; the Builds tab's empty state starts Build latest commit. Eight locales.
- **t006, dev-2** (bex-api rebuilt from this change; workspace `tea-dccaba1jg4rbapc516eg` (disposable)): a Docker Build Source on `github.com/render-examples/bun-docker` with two linked web services, both live on `aa1de85` (`bld-dccabmpjg4rbapc516m0`). At 1440 px the Manual Build menu listed the three entries; Build a specific commit listed the branch's commits, `40f69b4` (second newest) was chosen, Next showed both services unselected with "Build commit", one was ticked and "Build and deploy to 1 service" opened `bld-dccaeb9jg4rbapc51730`, which built `40f69b4b1bd60864017b783724843cef085cb9bf`. Its service's `dep-dccaeb9jg4rbapc5173g` went live with that SHA and build; the other service kept `dep-dccabt1jg4rbapc516rg` live on `aa1de85`. The build page's Commits listed the branch's 11 commits at 1440 and 390 px, and the commit dialog fit at 390 px. An image-backed source refused `triggerBuild(commitId)` and `repoCommits` by name, `commitId: "deadbee"` answered `commit_not_found`, and REST refused a `commitId` body field as unknown. A native Node source's builds failed on dev-2's runtime image download, as m861 saw. Everything was deleted afterwards.
- **t007, Render parity.** GraphQL `triggerBuild(commitId)` is `buildArtifactSourceV2`'s `input.commitId`; the reads nest on `BuildSource` as a service's do (Render: `artifactSource.buildConfig.repoNode.repo`). REST `POST /v1/build-sources/{id}/builds` and `GET …/builds/{buildId}` and MCP keep Render's shapes (pinned OpenAPI: `clearCache`, `deploy` only; Render's MCP has no Build Source tools). Drift found and filed: a build's page never lists the deploys it started ([w2/091](../../091.md)).
- **t008.** `/simplify` over the diff: the typed-SHA fallback moved into `useCommitPicker` and `DeployCommitPicker` (its `chosen`), so the service and Build Source dialogs share it; Commits reads through `useLatestCommits` (a count, `createdAt`) and `PanelCenteredState`, keeps cached commits on screen while it re-reads and matches a full SHA; the menu holds one dialog state and the services step takes one union prop. Kept as Render has them: Back and Next re-read the linked services, and a build opens only after the builds list is re-read.
- **t009.** `deploys/build_commit_test.go`, the build source cases of `apps/repocommits_test.go`, `manual-build-menu.test.tsx`, `build-commits.test.tsx`, the build source cases of `use-repo-commits.test.ts`, the Build latest commit cases of `use-build-sources-mutations.test.tsx` and the menu case of `build-source-layout.test.tsx`.
