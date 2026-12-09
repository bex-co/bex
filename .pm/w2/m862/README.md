# w2 · m862 — A Build Source builds a chosen commit and deploys it to the services you pick, as on Render

**Worker:** worker2 **Goal:** a git Build Source builds any commit of its repository, picked from its branch's recent commits or found by SHA, and deploys that build to the linked services the owner chooses, as Render's **Build a specific commit** does; the refusal bex gives a linked service's `commitId` deploy then names a path that works. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `TriggerBuild` builds a chosen commit | 1h30m | — |
| [t002](t002.md) | GraphQL `triggerBuild` takes the commit, as Render's dashboard sends it | 40m | t001 |
| [t003](t003.md) | GraphQL serves Render's `artifactSourceRepoCommits` and `artifactSourceRepoCommit` reads | 30m | t002, w2/m861/t003 |
| [t004](t004.md) | Manual Build menu and the Build a specific commit dialog | 1h30m | t003 |
| [t005](t005.md) | A build's drawer gets Render's Commits tab | 45m | t003 |
| [t006](t006.md) | Ledger rows, ADR097 and a walk on dev-2 | 45m | t004, t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 45m | t007, t008 |
| [t010](t010.md) | Closeout | 15m | t009 |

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
  - Absorbs the Build Source half of [w1/273](../../w1/done/273.md). Its service half is [w2/m861](../blocked/m861/README.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR097](../../../docs/ADR097-build-sources.md) (Build Sources); [ADR018 § Services & lifecycle](../../../docs/ADR018/services-lifecycle.md), Build Sources row.
- **Expected outcome:** a team sharing one build across services can rebuild an earlier commit and roll it to the services it chooses, as on Render, and bex's own refusal message stops pointing at a step that does not exist.
- **Why now:** bex's refusal for a linked service's commit deploy points at this missing step, so a user following it hits a dead end today. t003 reuses w2/m861's commit list and lookup.
- **Decision state:** no divergence is proposed. REST and MCP keep Render's shapes, which carry no commit for a Build Source build; adding one would be a bex extension and is out of scope.
- **Render parity task:** included: GraphQL and the dashboard change, and REST must be shown unchanged.
