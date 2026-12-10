# w36 · m953 — A sync's page and Approve answer only for the plan Render would approve, in sanitized words

**Worker:** worker36 **Goal:** a superseded or expired planned sync reads as gone on its page, sync history keeps only public error text, and Approve refuses malformed `manualEnvVars` as Render's MCP does without repeating caller text. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `blueprintSync` answers a superseded or expired planned sync as not found | 25m | — |
| [t002](t002.md) | Sync history keeps only public error text | 25m | — |
| [t003](t003.md) | Approve refuses malformed `manualEnvVars` as Render's MCP does, and repeats no caller text | 35m | — |
| [t004](t004.md) | Render parity | 20m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

7 tasks, 160m (2h40m).

## Definition of done

- After a re-plan, the earlier plan's page (GraphQL `blueprintSync`) shows the not-found state and stops polling, as an expired one does; the newest plan opens with Approve.
- No `blueprint_syncs.error_message` or action reason holds a Kubernetes or pgx error; each reads `internal error` on every surface, and coded refusals keep their messages.
- MCP `approve_blueprint` with an empty `serviceName`/`key` or duplicate `manualEnvVars` gets the pinned Render MCP refusal, and no approve refusal on REST, GraphQL or MCP repeats a caller-supplied string.
- `cd lego/backend && go test ./internal/apps/... ./internal/api/...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w36` (2026-12-10, Blueprints / `render.yaml`), re-verified against Render's docs and bex's code at `origin/main` `933fe620c7` (local `f3dbab39f2`) and filed by `/pm`; item 5. Absorbs [w34-routine/245](source-245.md), [w34-routine/528](source-528.md), [w34-routine/330](source-330.md), [w34-routine/439](source-439.md) and [w34-routine/448](source-448.md), moved here as evidence and re-read at the checked revision (245's expiry half is mostly covered by the one-minute sweep; its superseded half is open).
- **Render evidence:** Render's approve takes the newest `created` sync and deletes a planned sync not approved within 24 hours (pinned CLI, [ADR049](../../../docs/ADR049-render-yaml-parity.md) § Expiry); its sync page reads `created` as a plan waiting for Approve ([blueprint-pages.md](../../../docs/render-artifacts/blueprint-pages.md) § Sync states); pinned `render-mcp-server@b9c331b` `pkg/blueprint/approve.go:39-67` refuses malformed `manualEnvVars` without values. 330, 439 and 448 are bex's own redaction and non-echo rules, fixed on the same lines; no Render behavior contradicts them.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); the ADR018 row Blueprint / `render.yaml` IaC (◐ on every surface) in [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md); [ADR049](../../../docs/ADR049-render-yaml-parity.md).
- **Expected outcome:** every link to a sync leads to a page that settles, and sync history and approve refusals expose nothing internal.
- **Why now:** the `dashboardUrl` that `create_blueprint` and `plan_blueprint` hand out polls forever and offers an Approve that cannot succeed after any re-plan, and raw internal errors in sync history are visible to every Viewer.
- **Render parity task:** included (t004): sync reads, approve answers and the sync page change on REST, GraphQL, MCP and the dashboard.
