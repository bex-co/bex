# w36 · m953 — A sync's page and Approve answer only for the plan Render would approve, in sanitized words

**Worker:** worker36 **Goal:** a superseded or expired planned sync reads as gone on its page, sync history keeps only public error text, and Approve refuses malformed `manualEnvVars` as Render's MCP does without repeating caller text. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `blueprintSync` answers a superseded or expired planned sync as not found — **DONE** | 25m | — |
| [t002](done/t002.md) | Sync history keeps only public error text — **DONE** | 25m | — |
| [t003](done/t003.md) | Approve refuses malformed `manualEnvVars` as Render's MCP does, and repeats no caller text — **DONE** | 35m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

7 tasks, 160m (2h40m).

## Definition of done

- After a re-plan, the earlier plan's page (GraphQL `blueprintSync`) shows the not-found state and stops polling, as an expired one does; the newest plan opens with Approve.
- No `blueprint_syncs.error_message` or action reason holds a Kubernetes or pgx error; each reads `internal error` on every surface, and coded refusals keep their messages.
- MCP `approve_blueprint` with an empty `serviceName`/`key` or duplicate `manualEnvVars` gets the pinned Render MCP refusal, and no approve refusal on REST, GraphQL or MCP repeats a caller-supplied string.
- `cd lego/backend && go test ./internal/apps/... ./internal/api/...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` (2026-12-10, Blueprints / `render.yaml`), re-verified against Render's docs and bex's code at `origin/main` `933fe620c7` (local `f3dbab39f2`) and filed by `/pm`; item 5. Absorbs [w34-routine/245](source-245.md), [w34-routine/528](source-528.md), [w34-routine/330](source-330.md), [w34-routine/439](source-439.md) and [w34-routine/448](source-448.md), moved here as evidence and re-read at the checked revision (245's expiry half is mostly covered by the one-minute sweep; its superseded half is open).
- **Render evidence:** Render's approve takes the newest `created` sync and deletes a planned sync not approved within 24 hours (pinned CLI, [ADR049](../../../../docs/ADR049-render-yaml-parity.md) § Expiry); its sync page reads `created` as a plan waiting for Approve ([blueprint-pages.md](../../../../docs/render-artifacts/blueprint-pages.md) § Sync states); pinned `render-mcp-server@b9c331b` `pkg/blueprint/approve.go:39-67` refuses malformed `manualEnvVars` without values. 330, 439 and 448 are bex's own redaction and non-echo rules, fixed on the same lines; no Render behavior contradicts them.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the ADR018 row Blueprint / `render.yaml` IaC (◐ on every surface) in [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md); [ADR049](../../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** every link to a sync leads to a page that settles, and sync history and approve refusals expose nothing internal.
- **Why now:** the `dashboardUrl` that `create_blueprint` and `plan_blueprint` hand out polls forever and offers an Approve that cannot succeed after any re-plan, and raw internal errors in sync history are visible to every Viewer.
- **Render parity task:** included (t004): sync reads, approve answers and the sync page change on REST, GraphQL, MCP and the dashboard.

## Closeout (2026-12-10)

Every task done; the definition of done holds in `go test ./...` (`lego/backend`, real-DB suite included), golangci-lint over `lego/backend`, and `yarn lint && yarn test` (`dashboard/`), and each new test fails with its fix reverted. Recorded on the ADR018 Blueprint row and in ADR049 § Blueprint onboarding. Deviations:

- t001: the page's not-found copy (`blueprints.syncNotFound`, all eight locales) now names a replaced plan beside an expired one: "A planned sync is deleted once a newer plan replaces it, or if it isn't approved within 24 hours."
- t002: two failures that are bex's own sentences, not internal errors, became public errors so history keeps them: a fetch failure's `<reason>: <sentence>` now wraps the refusal a create answers (`blueprintFetchRefusal`), and an automatic sync's "source advanced before apply" line is a `ConflictSentence`. `TestFailedSyncRecordsPerActionStatesPG` injected `errors.New("service quota reached …")`, which now reads `internal error`; it injects a plan-limit refusal for the case that keeps its words and a Kubernetes error for the one that does not.
- t003: REST and GraphQL keep bex's own index sentences (`manualEnvVars[1] is not an environment variable this sync requires`, `bad request: manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key`); only MCP has a pinned Render sentence. `BLUEPRINT_PLAN_CHANGED` for a `syncId` that is no sync id reads "the reviewed sync is no longer this Blueprint's newest plan (exe-… is)" with no `reviewedSyncId`. `renderManualEnvVarsRefusal` moved from `api` to `apps.ManualEnvVarsRefusal`, which the handler and the schema-refusal path share.
