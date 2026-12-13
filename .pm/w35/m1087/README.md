# w35 · m1087 — `deployMode: deploy_only` redeploys the last successful build on any service, as Render's API does

**Worker:** worker35 **Goal:** a `deploy_only` trigger on REST, GraphQL and MCP ships the build a service already serves, without a rebuild, on every service type that builds, as Render's create-deploy contract says **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Release the served build for `deploy_only` on Git-backed services, queued triggers included | 75m | — |
| [t002](t002.md) | `deploy_only` on build-source-linked services and static sites | 45m | t001 |
| [t003](t003.md) | Say so on MCP and GraphQL, and amend the ledger | 30m | t002 |
| [t004](t004.md) | Render parity | 20m | t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 15m | t005, t006 |

## Definition of done

- REST `POST /v1/services/{id}/deploys`, GraphQL `triggerDeploy` and MCP `trigger_deploy` with `deployMode: "deploy_only"` on a Git-backed web service open a deploy that runs the live deploy's image digest, start no build Job and record no pipeline minutes.
- The same holds for a build-source-linked service (its served build) and a static site (its last published build).
- `deploy_only` with `commitId`, `imageUrl` or `clearCache: clear` still answers 400 on every surface; a service with no successful build answers 400 that says so and opens no deploy.
- `docs/ADR018/deploys.md` no longer records the repo-backed refusal.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of the pinned OpenAPI, render-mcp-server `11c519d`, render-oss/cli `87602d9`, terraform-provider-render `49d7c48` and render-oss/sdk `ede1be76`, re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); bex-api is Render-API-compatible ([ADR006](../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** Render SDK, REST and agent callers redeploy a service without a rebuild instead of getting a 400.
- **Why now:** the highest-impact deploy gap found: a documented mode is refused while the ledger marks the row ✅ with no sign-off, and the release path already exists (an environment group's DEPLOY_ONLY link), so this is wiring, not a new mechanism.
- **Related:** w34-routine/545 (open) adds enum validation of `deployMode` to the same `validateTrigger` and keeps `deploy_only` valid, so the two do not conflict; whichever lands second rebases.
- **Open decisions:** accepting `deploy_only` on static sites, and answering 400 when there is no successful build, are this milestone's recommendations, not user decisions; Render's live answers are unmeasured.
- **Render parity task:** included, because REST, GraphQL and MCP behavior changes.

## Evidence

- Render: pinned `lego/backend/internal/api/openapi/render-public-api-1.json` `components.schemas.DeployMode`: "`deploy_only`: Deploy the last successful build without rebuilding (minimizes downtime)" and "`deploy_only` cannot be combined with `commitId`, `imageUrl`, or `clearCache`, as those are build related fields"; the live spec fetched 2026-12-10 is identical for the deploy operations.
- bex: `lego/backend/internal/deploys/service.go:978-980` (build-source refusal), `:990-996` (repo-backed refusal), `:730-736` (doc comment).
