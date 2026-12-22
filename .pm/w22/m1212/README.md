# w22 · m1212 — A caller with no access is refused before its arguments are judged, on every write operation

**Worker:** worker22 **Goal:** one sweep calls every non-read REST route, GraphQL mutation and MCP tool as a caller who may do nothing, and fails when any answers about the arguments first. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Sweep every write operation as a caller with no access | 50m | — |
| [t002](t002.md) | Add the bad values a placeholder does not reach | 35m | t001 |
| [t003](t003.md) | Authorize first in the services and Blueprint writes | 50m | t002 |
| [t004](t004.md) | Authorize first in agent sessions and automations | 40m | t002 |
| [t005](t005.md) | Authorize first in the remaining writes the sweep found | 45m | t002 |
| [t006](t006.md) | Answer a missing target before its arguments | 25m | t002 |
| [t007](t007.md) | Delete the write-order tests the sweep replaces, and close the fixed notes | 40m | t003, t004, t005, t006 |
| [t008](t008.md) | Render parity | 25m | t007 |
| [t009](t009.md) | Simplify | 15m | t008 |
| [t010](t010.md) | Test coverage | 30m | t008 |
| [t011](t011.md) | Closeout | 10m | t009, t010 |

Total: **11 tasks, ~6h05m**.

## Definition of done

1. The sweep covers every non-read operation in `classifiedOps`: refused, or listed with a reason. A stale exemption fails, and so does reaching fewer operations than the recorded count.
2. Every open case below is fixed, and an authorized caller still gets the same 400s.
3. Moving an authorization call below validation in any swept verb fails the sweep, shown for one verb per package touched.

## What verification found (2026-12-21)

- The matrix has 1,244 operations, 746 of them non-read. A throwaway deny-all probe swept the writes in about a second and found 10 violations, four in no note: `triggerDeploy`, `triggerBuild`, `setDatabaseIpAllowList` and `setKeyValueIpAllowList`.
- `api/held_audit_rows_test.go:334` already drives every REST route, GraphQL root field and MCP tool: extend it. `TestAuthzGuardsEveryVerb` covers service verbs, not the adapters where the order slips.
- The probe misses cases that need one specific bad value, and services its fixture does not build; t002 covers those.
- Exempt body decoding, GraphQL type checks and MCP schema checks. w37/m971 deliberately answers some MCP argument errors first when no workspace is selected.
- Still open, by note: w34-routine/204 (`apps/rest.go:2075`, `apps/graphql.go:2664`, `sandbox/graphql.go:326`), 206 (`apps/rest.go:1438`, `631`, `635`), 208 (`api/object_storage_admin.go:198`, `apps/graphql.go:2312`), 232 (`agentsessions/wait.go:122`), 233 (`webhooks/service.go:1036`, `apikeys/service.go:829`), 294 (`agentsessions/mcp.go:366`, `rest.go:185`), 308 (`apps/blueprint.go:1390`), 389 (`agentsessions/automations_graphql.go:409`, `421`, `graphql.go:1119`, `1142`, `sandbox/snapshots_surfaces.go:188`).
- Already fixed at `3e176b613e`, to close: w34-routine/203, 262, 320 and 431. For 224, 226 and 278 only the order is fixed; their echoes are w22/m1214's.
- Credential-class gates were proposed here and dropped: [ADR012 § 7](../../../docs/ADR012-auth.md) decided several of them, so w34-routine/258, 264, 269, 270, 345, 348 and 349 stay where they are.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 2 (ordering half), checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** one refusal order on every surface, with denied calls audited ([ADR006](../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** a new route that judges arguments first fails its own push, not a later QA run.
- **Why now:** about 37 commit subjects since 2026-12-02 fix this order one entry point at a time, 57 test files pin it one by one, and a one-second probe still found unknown cases.
- **Render parity:** included: which error a refused caller reads changes on REST, GraphQL and MCP.
