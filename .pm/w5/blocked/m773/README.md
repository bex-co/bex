# w5 · m773 — A resume comes back through a new deploy, as on Render

**Worker:** worker5 **Goal:** resuming a suspended service on REST, GraphQL, MCP or the dashboard brings it back as Render's API does: a service built from a Git repo comes back through a new deploy of the latest commit on its branch (saved changes apply), it serves again only once that deploy is live, and a service on the free plan resumes without a deploy. **Status:** blocked (t001–t006, t009 and t010 done and shipped in `5f27ba08ba`; t007's production check waits for production's pin to carry it, then t008 and t011)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Amend ADR018's Suspend / Resume row with what Render's resume deploys — **DONE** | 30m | — |
| [t002](done/t002.md) | A resume opens a `service_resumed` deploy of the branch's latest commit, or of an image service's saved image reference — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A Free web service resumes without a deploy — **DONE** | 30m | t002 |
| [t004](done/t004.md) | A resumed service serves again only once its resume deploy is live — **DONE** | 1h | t002 |
| [t005](done/t005.md) | GraphQL, the dashboard and cron jobs follow the resume's deploy — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | REST and MCP descriptions and the resume's events say what a resume deploys — **DONE** | 30m | t005 |
| [t007](t007.md) | Production check: a Git service with a commit pushed while suspended, a Free web service, an image service | 45m | t006 |
| [t008](t008.md) | Render parity | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008, t009 |
| [t011](t011.md) | Closeout | 10m | t010 |

Total: **11 tasks, about 6h15m**.

## Definition of done

1. On production, resuming a suspended paid Git-backed service (REST `POST /v1/services/{id}/resume`, GraphQL `resumeService`, MCP `resume_service`, the dashboard's Resume Service) opens a deploy with trigger `service_resumed` that builds the latest commit on its branch, including one pushed while it was suspended, and applies saved changes; `undeployedChanges` reads false once it is live.
2. The service answers no traffic until that deploy is live; a failed resume deploy leaves it suspended with the failed deploy as its latest.
3. Resuming a Free web service opens no deploy and the service serves again from its last release.
4. An image-backed service resumes through a new deploy of its saved image reference, so a moved tag resolves to its current digest.
5. ADR018's Suspend / Resume row cites #291 and no longer lists the resume deploy among "bex's choices where Render is unverified".
6. `cd lego/backend && go test ./...`, `make test` (operator), `make lint` and `dashboard` `yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, service suspend & resume, item 1), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03): `resume_service`'s description (`pkg/service/tools.go`), the `resume_started` message (`pkg/service/repo.go`) and the commit message, which says the API behavior was read from Render's API source at `f9b84d6ff5`, not observed live. bex: `deploys.Service.ResumeRelease` (`lego/backend/internal/deploys/rollback_config.go:335-403`, wired at `lego/backend/internal/api/server.go:1343`) re-releases the serving release "so nothing builds and saved changes wait for the next deploy", and opens one for a Free web service too; [ADR018's Suspend / Resume row](../../../../docs/ADR018/services-lifecycle.md) records that as bex's choice "where Render is unverified" (w3/m643).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): customer-facing behavior matches render.com, and an earlier choice is amended once Render's behavior is known.
- **Expected outcome:** a user who pushes a fix while a service is suspended gets it on resume, as on Render; a Free web service is back at once; an agent that follows Render's advice ("follow it with list_deploys") finds the deploy.
- **Why now:** the ledger's only reason for the divergence ("Render unverified") went away on 2026-12-03. The resume half of [w31/074](../../../w31/074.md) (stale image digest after a resume) stops applying once this ships; its restart half stays with w31/074.
- **Recommendations recorded (not user decisions):** Render does not say what happens when the resume's deploy fails: the tasks keep the service suspended with the failed deploy shown, the literal reading of "not serving again until that deploy is live". Render's text names only Git-built services: an image-backed service taking the new-deploy path is the proposal's reading of "most services come back through a new deploy". Both rest on ADR008 Render parity first and are recorded in ADR018 by t001 as bex's choices where Render is silent.
- **Render parity:** included (t008): the change touches REST, GraphQL, MCP and the dashboard.
