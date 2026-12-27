# w22 · m1228 — Six bex-only aliases are retired: each operation keeps one name on REST, GraphQL and MCP

**Worker:** worker22 **Goal:** an agent that lists bex's tools, or a developer who reads the schema, finds one name for each operation. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Count the calls once more | 10m | — |
| [t002](t002.md) | Delete the MCP tool `list_service_events` | 1h15m | t001 |
| [t003](t003.md) | Delete the singular Git connection reads | 45m | t001 |
| [t004](t004.md) | Delete GraphQL `setIdleTimeout` and `Service.idleTTLSeconds` | 20m | t001 |
| [t005](t005.md) | The dashboard stops reading `instanceCountFrom` and `instanceCountTo` | 15m | — |
| [t006](t006.md) | Delete the two event fields once production's dashboard no longer asks for them | 10m | t005 |
| [t007](t007.md) | Render parity | 20m | t002, t003, t004, t006 |
| [t008](t008.md) | Simplify | 10m | t007 |
| [t009](t009.md) | Test coverage | 20m | t007 |
| [t010](t010.md) | Closeout | 15m | t008, t009 |

Total: **10 tasks, ~4h**.

## Definition of done

1. MCP `tools/list` has neither `list_service_events` nor `get_git_connection`.
2. The GraphQL schema has none of `gitConnection`, `setIdleTimeout`, `Service.idleTTLSeconds`, `instanceCountFrom` and `instanceCountTo`.
3. `GET` and `DELETE /v1/git/connection` answer 404.
4. `get_datastore_metrics` is still served, and REST and MCP `idleTTLSeconds` still answer 0 with success and any other value with the fixed-window sentence.
5. The backend, dashboard, mobile and CLI suites pass, and no document names a retired alias as available.
6. Points 1 to 4 hold on production.

## What verification found (2026-12-26, at `d6f5f347ab`)

| Name | Surface | Replacement | Calls on production |
| --- | --- | --- | --- |
| `list_service_events` | MCP | `list_events` | 64 in 7 days |
| `get_git_connection` | MCP | `list_git_connections` | 13 in 7 days |
| `gitConnection` | GraphQL | `gitConnections` | 0 in 10 days |
| `/v1/git/connection` | REST | `/v1/git/connections` | 5 GET in 30 days, 0 DELETE in 10 |
| `setIdleTimeout`, `Service.idleTTLSeconds` | GraphQL | none; the window is fixed | mutation 0 in 10 days, field not measurable |
| `instanceCountFrom`, `instanceCountTo` | GraphQL | `fromInstances`, `toInstances` | not measurable; the dashboard asks for them |

- No caller in the dashboard, mobile, CLI, plugins or skill packs, except the last row. 15 `bex-cli` tags and the one `bex-mobile` tag were searched: only CLI test data names one.
- The proposal also listed `get_datastore_metrics` and every `idleTTLSeconds`. Both were wrong and stay: see t004 and t007.
- In a trial the deletions broke a wide set of tests. Moving them is most of the work.

## Not in this milestone

- `fromCount` and `toCount`, which the released mobile app reads.
- The older argument names of `get_metrics` and `create_postgres` (`resource`, `quantile`, `diskSizeGB`), which w2/m91's alias policy covers.

## Source + Goal linkage

- **Source:** `/pm-brainstorm deletion and cleanup, simplification opportunities` 2026-12-26, item 3, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)): the names that stay are Render's where Render has the operation. It is the second round of w1/m55, which retired the first aliases on 2026-07-27.
- **Expected outcome:** two fewer tools in every agent's context, and seven fewer deprecated entries to keep working through each change of events, Git and services.
- **Why now:** most of today's calls look like bex's own QA. Each week of outside use makes a removal dearer, and ADR078 calls the Git one "ours to schedule".
- **Render parity:** included; REST, GraphQL and MCP all change.
