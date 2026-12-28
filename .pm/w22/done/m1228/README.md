# w22 · m1228 — Six bex-only aliases are retired: each operation keeps one name on REST, GraphQL and MCP

**Worker:** worker22 **Goal:** an agent that lists bex's tools, or a developer who reads the schema, finds one name for each operation. **Status:** done (t001 to t005 in `b268eaec69`, t006 to t009 in `bef457ad54`, t010 read the definition of done on production on 2026-12-28)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Count the calls once more — **DONE** | 10m | — |
| [t002](done/t002.md) | Delete the MCP tool `list_service_events` — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Delete the singular Git connection reads — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Delete GraphQL `setIdleTimeout` and `Service.idleTTLSeconds` — **DONE** | 20m | t001 |
| [t005](done/t005.md) | The dashboard stops reading `instanceCountFrom` and `instanceCountTo` — **DONE** | 15m | — |
| [t006](done/t006.md) | Delete the two event fields once production's dashboard no longer asks for them — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t002, t003, t004, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 10m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 20m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 15m | t008, t009 |

Total: **10 tasks, ~4h**.

## Definition of done

1. MCP `tools/list` has neither `list_service_events` nor `get_git_connection`.
2. The GraphQL schema has none of `gitConnection`, `setIdleTimeout`, `Service.idleTTLSeconds`, `instanceCountFrom` and `instanceCountTo`.
3. `GET` and `DELETE /v1/git/connection` answer 404.
4. `get_datastore_metrics` is still served, and REST and MCP `idleTTLSeconds` still answer 0 with success and any other value with the fixed-window sentence.
5. The backend, dashboard, mobile and CLI suites pass, and no document names a retired alias as available.
6. Points 1 to 4 hold on production.

## What verification found (2026-12-26, at `d6f5f347ab`)

| Name | Surface | Replacement | Calls on production, to 2026-12-27T15:43Z (t001) |
| --- | --- | --- | --- |
| `list_service_events` | MCP | `list_events` | 64 in 7 days, 156 in 30 on 16 of the 30 days; the last on 2026-12-26 |
| `get_git_connection` | MCP | `list_git_connections` | 13 in 7 days, 23 in 30; the last on 2026-12-25 |
| `gitConnection` | GraphQL | `gitConnections` | 0 in 30 days |
| `/v1/git/connection` | REST | `/v1/git/connections` | 3 GET in 7 days, 4 in 30; 0 DELETE in 30 |
| `setIdleTimeout`, `Service.idleTTLSeconds` | GraphQL | none; the window is fixed | mutation 0 in 7 days, 6 in 30 (on 2026-12-11 and 2026-12-15); field not measurable |
| `instanceCountFrom`, `instanceCountTo` | GraphQL | `fromInstances`, `toInstances` | not measurable; the dashboard asks for them |

- No caller in the dashboard, mobile, CLI, plugins or skill packs, except the last row. 15 `bex-cli` tags and the one `bex-mobile` tag were searched: only CLI test data names one.
- The proposal also listed `get_datastore_metrics` and every `idleTTLSeconds`. Both were wrong and stay: see t004 and t007.
- In a trial the deletions broke a wide set of tests. Moving them is most of the work.

## Triage (2026-12-26, at `6e4eb844d6`)

The premise holds, so this is work, but it was parked before any code: the dispatch found 15 GiB free on worker22's host, and a Go or dashboard change cannot pass the pre-push gate there. t001 was not run either: its counts are meant to be fresh on the day of the deletion.

- Every name is still served: `list_service_events` at `internal/events/mcp.go:166`, `get_git_connection` at `internal/github/mcp.go:78`, `gitConnection` at `internal/github/graphql.go:84`, `GET` and `DELETE /v1/git/connection` at `internal/github/rest.go:242, 251`, `Service.idleTTLSeconds` and `setIdleTimeout` at `internal/apps/graphql.go:432, 2254`, `instanceCountFrom` and `instanceCountTo` at `internal/events/graphql.go:358, 359`. The schema golden and `token_reach.txt` list each.
- The keepers are where the tasks say: `Service.GetConnection` at `internal/github/service.go:816`, read at `agentsessions/service.go:1252`; `get_datastore_metrics` at `internal/metrics/mcp.go:706`; `IdleTTLFixedMessage` at `settings_check.go:254`.
- The dashboard still asks for and reads the two event fields at the lines t005 names, and `local-bex.mjs:2433` still mocks `gitConnection`. Nothing in `lego/cli`, `mobile` or `plugins` names any of the six.
- 20 test files under `lego/backend` name `list_service_events`. `internal/apps/idle_ttl_validation_test.go:199, 226` calls `setIdleTimeout` too, which t004 does not list.
- Line numbers in the tasks moved a little: `rest.go:239` is 242, ADR012:690 is 699 and ADR012:219 is 221. The rest hold.

### Plan on resume

1. Check `df -h /System/Volumes/Data` shows more than 20 GiB free. If not, park again with the same gate.
2. Run t001 that day, then t002 to t005 in order. Test with `go test` on `./internal/events/`, `./internal/github/`, `./internal/apps/` and `./internal/api/` (regenerate the schema golden there), and `yarn vitest related --run` on the dashboard files t005 touches, after regenerating its types.
3. Ship t002 to t005 with their board moves through the gate. t006 waits for production to run t005: park again with ``pin must carry `<sha>` `` naming the pushed commit and a `date gate:` one day later, as its own `docs(pm)` ship.
4. On resume after that gate, t006, then t007 to t010 as written. t007 checks the shipped `bex-cli` and `bex-mobile` tags against the new schema.

## Unblock (2026-12-27, at `cef903af5d`)

- **Source:** verified finding. `df -h /System/Volumes/Data` on worker22's host shows 61 GiB free, above the 20 GiB the gate asked for; the user freed the space. Every task is affected, and no decision changes: the plan on resume stands.
- **The triage's facts at `cef903af5d`:** every name is still served and every keeper is where it was. Lines moved: `setIdleTimeout` is at `apps/graphql.go:2267`, the two event fields at `events/graphql.go:360, 361`, the events page reads them at `service-events-page.tsx:1021` (w7/m1095 split `EventRow`), and agent sessions read `GetConnection` at `agentsessions/service.go:1257`. 20 backend test files still name `list_service_events`.
- **w22/m1227** (`84d53cc139`) removed `api mcp-stdio`. It touched none of the six names. It reworded ADR006's MCP transport paragraph and ADR018/surface-pins-and-corrections.md, which t002 edits, so those lines are read fresh there.
- **Next:** t001 today, then t002 to t005 in one ship. t006 then parks the milestone on that ship's pin and a day for open tabs.

## Parked (2026-12-27, after `b268eaec69`)

- t001 to t005 shipped in `b268eaec69`: the seven names are gone from REST, GraphQL and MCP, and the dashboard no longer asks for `instanceCountFrom` and `instanceCountTo`.
- **Gate:** pin must carry `b268eaec69`, and date gate: 2026-12-28T17:00Z. A dashboard tab opened before production ran that pin still asks for the two fields, and deleting them would fail its whole events query; a day gives such tabs time to reload.
- **On resume:** check production's pin carries `b268eaec69` and has for a day, then t006, then t007 to t010 as written. t009's test already exists (`retired_aliases_test.go`); t006 adds its two fields to it.

## Unblock (2026-12-28, at `ff3fa3051b`)

- **Source:** verified finding; the gate cleared by itself. Production's pin `eb53e34e2499` (rolled by `d62aa7a5f3`, 2026-12-28T16:15Z) carries `b268eaec69`, as every pin since `0b50592a0e70` (2026-12-27T19:07Z) has, and the date gate 2026-12-28T17:00Z has passed. `bex-api` and `dashboard` on production run that pin's digests.
- **Open tabs:** none of the 501 chunks production's dashboard serves names `instanceCountFrom` or `instanceCountTo`; four name `fromInstances`. No decision changes. It affects t006 to t010.
- **Next:** t006, then t007 to t010 as written. t010 reads the two fields' absence on production, so if production has not run t006 by then, the milestone parks once more on t006's pin.

## Parked (2026-12-28, after `bef457ad54`)

- t006 to t009 shipped in `bef457ad54`: GraphQL `ServiceEventDetails` no longer serves `instanceCountFrom` and `instanceCountTo`, and `retired_aliases_test.go` holds the nine retired names and the kept ones. The ship also filed w22/151, the released mobile app's metrics query, which predates this milestone.
- **Gate:** pin must carry `bef457ad54`. Point 2 of the definition of done names the two fields, so t010 reads production only once it runs that commit. No open-tab wait applies: no dashboard bundle since pin `0b50592a0e70` asks for them.
- **On resume:** t010 as written, signed in as the QA user (`bash scripts/qa-login.sh`; an unsigned request to `/v1/git/connection`, `/v1/git/connections` or `/mcp` answers 401): `tools/list`, the schema's `ServiceEventDetails`, `Query`, `Mutation` and `Service`, `GET` and `DELETE /v1/git/connection` against an unknown route's 404, `get_datastore_metrics`, and `update_service` with `idleTTLSeconds` 0 (dry run) and 600.

## Unblock (2026-12-28, at `986c3b0afb`)

- **Source:** verified finding; the gate cleared by itself. Production's pin `84d77a001cb5` (rolled by `c1b6ae666d`, 2026-12-28T23:33Z) carries `bef457ad54` (`git merge-base --is-ancestor bef457ad54 84d77a001cb5`). `bex-api` runs that pin's controller digest `e96b1548b1cc` (both pods up since 23:37Z), and `dashboard` its digest `60175979bb59`.
- **No decision changes.** It affects w22/m1228/t010 alone, the one open task.
- **Next:** t010 as written. It read every point of the definition of done on production the same day and closed the milestone ([its result](done/t010.md#result-2026-12-28-on-pin-84d77a001cb5)).

## Not in this milestone

- `fromCount` and `toCount`, which the released mobile app reads.
- The older argument names of `get_metrics` and `create_postgres` (`resource`, `quantile`, `diskSizeGB`), which w2/m91's alias policy covers.

## Source + Goal linkage

- **Source:** `/pm-brainstorm deletion and cleanup, simplification opportunities` 2026-12-26, item 3, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)): the names that stay are Render's where Render has the operation. It is the second round of w1/m55, which retired the first aliases on 2026-07-27.
- **Expected outcome:** two fewer tools in every agent's context, and seven fewer deprecated entries to keep working through each change of events, Git and services.
- **Why now:** most of today's calls look like bex's own QA. Each week of outside use makes a removal dearer, and ADR078 calls the Git one "ours to schedule".
- **Render parity:** included; REST, GraphQL and MCP all change.
