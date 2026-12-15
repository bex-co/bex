# w35 · m1141 — Eliminate the session detail page's GraphQL polling storm, redundant `s.Get` 1 MiB tail scans, and `agentSessionTranscript` cache collision

**Worker:** worker35 **Goal:** cut an open `/agents/$agentSessionId` tab's steady-state GraphQL traffic by >60%, stop every 5 s `AgentSession` and `AgentSessionQueue` poll from executing unused 1 MiB transcript tail scans and attachment reads in `s.Get`, fix the `AgentSessionTurnResults`/`AgentSessionTurnSkills` Apollo cache-clobber bug, and skip standalone tree and eager per-turn cost queries. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Resolve costly `AgentSession` GraphQL sub-fields (`outcome.summary`, `outcome.files`, `outcome.cost`, `turnOrigins`) lazily only when selected, and drop unused `outcome.summary` from dashboard `AgentSessionFields`](done/t001.md) — **DONE** | 1h15m | — |
| t002 | [Consolidate `AgentSessionTurnResults`, `AgentSessionTurnSkills`, and `AgentSessionTurnInterrupts` into one shared `AgentSessionTurnMeta` query and fix the `limit: 1` Apollo cache collision](done/t002.md) — **DONE** | 1h | — |
| t003 | [Expose `childCount` on `AgentSession` and gate `useAgentSessionTree` so standalone sessions skip tree polling (and fix empty-tree 5 s poll cadence)](done/t003.md) — **DONE** | 45m | — |
| t004 | [Gate `useAgentSessionQueue` polling/fetching off `session.pendingMessages > 0 \|\| !session.isTerminal`](done/t004.md) — **DONE** | 45m | t001 |
| t005 | [Defer `useAgentSessionModelCost` per-turn fetch until the `SessionModelCost` popover opens when `session.outcome.cost` already supplies the total](done/t005.md) — **DONE** | 45m | — |
| t006 | [Render parity (Devin check & cross-surface consistency)](done/t006.md) — **DONE** | 20m | t001, t002, t003, t004, t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 15m | t007, t008 |

## Definition of done

- Backend GraphQL tests prove that querying `agentSession(id) { id pendingMessages queuedMessages { id } }` or the dashboard's `AgentSession` query runs zero `AgentSessionTurnTail` (1 MiB) reads and zero `ListAgentSessionAttachments` reads, while REST/MCP `Get` and GraphQL callers that explicitly select `outcome { summary files }` still receive identical results.
- Opening a standalone terminal session fires 1 unified turn-metadata query (0 `AgentSessionTree`, 0 `AgentSessionQueue` when `pendingMessages === 0`, 0 `AgentSessionModelCost` until the cost popover opens) and never clobbers `skills` vs `result` in Apollo cache.
- Opening a live standalone session drops steady-state 5 s polling from 5–6 overlapping GraphQL queries down to 2 lean reads.
- Backend (`go test ./internal/agentsessions/... ./internal/api/...`) and dashboard (`yarn lint && yarn test`) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w35 diagnoze where we need performance optimization for cloud agent ui` (2026-12-14, item 3), verified at `origin/main@0f1c35c17e` and filed by `/pm them to w35`.
  - Both `AgentSession` and `AgentSessionQueue` (`dashboard/src/features/agent-sessions/api/agent-sessions.graphql:201-249`) execute `s.Get` (`lego/backend/internal/agentsessions/graphql.go:948`, `service.go:1809-1826`), which unconditionally calls `fillOutcome` (`outcome.go:43-64`) — executing `AgentSessionTurns`, `AgentSessionModelUsage`, `AgentSessionSandboxUsage`, `AgentSessionTurnTail` (up to 1 MiB / 40 transcript items for `outcome.summary`, which the dashboard never renders), `ListAgentSessionAttachments` (for `outcome.files`, omitted from `AgentSessionFields`), `turnOrigins`, and `fillQueueCount` twice every 5 s.
  - `AgentSessionTurnResults` (`afterSeq: 2147483647, limit: 1`, 5 s poll), `AgentSessionTurnSkills` (`afterSeq: 2147483647, limit: 1`, `cache-and-network` inside every `DurableUserTurn`), and `AgentSessionTurnInterrupts` (`afterSeq: 2147483647, limit: 2`) hit `service.go:1614-1643` three separate times per session; worse, `TurnResults` and `TurnSkills` share the exact same Apollo cache key with disjoint fields on `turns` and no `keyFields` in `dashboard/src/common/apollo/cache.ts`, causing polls to clobber `skills` and mounted turns to clobber `result`/`resultFinal`.
  - `useAgentSessionTree` (`use-agent-session-tree.ts:24-45`) polls `agentSessionTree` every 5 s while active (and 30 s once terminal) even for standalone sessions with `parentSessionId == null && depth === 0` and 0 children, and stays on 5 s polling if `sessions.length === 0`.
  - `SessionModelCost` (`session-model-cost.tsx:29-36`) fires an eager `cache-and-network` `AgentSessionModelCost` query on every session open even though `session.outcome.cost` already holds the header total and per-turn details only render inside a closed `Popover`.
- **Goal linkage:** Pillar 1 & Pillar 5 ([ADR008](../../../../docs/ADR008-vision.md)) — reduces `bex-api`, Postgres, and OpenFGA load per open tab and eliminates serialized GraphQL batch amplification (`lego/backend/internal/api/server.go:2527-2538`).
- **Expected outcome:** >60% fewer GraphQL operations per session tab, zero wasted 1 MiB transcript tail reads on every 5 s poll, faster serialized GraphQL batches, and a clean fix for the `TurnSkills`/`TurnResults` cache collision.
- **Why now:** Every open live session tab currently multiplies Postgres and OpenFGA reads ~5× and actively clobbers cached turn skills/results every 5 s.
- **Render parity task included (t006, Devin / cross-surface consistency):** adjusts GraphQL field resolvers and adds `childCount` on `AgentSession`; verify REST, GraphQL, and MCP remain consistent and backward-compatible.

## Verification (2026-12-15)

- GraphQL resolves the selected detail fields once per object, including aliases. The dashboard and queue selections read no transcript tails or output attachments. Restoring an eager summary read in a Go overlay made the store-call test fail with one tail read. The detail result now reads the current final value and last completed turn number. The header aggregates model event counts and prices directly. PostgreSQL tests compare this total to the per-turn breakdown.
- REST, GraphQL and MCP agree on direct child counts through creation, settlement and deletion. [ADR102 D8](../../../../docs/ADR102-agent-child-sessions.md) describes the single-session count. The six mobile and 28 dashboard GraphQL definitions validate against the schema. Checked [Devin cloud sessions](https://docs.devin.ai/cli/cloud) and [subagents](https://docs.devin.ai/cli/subagents) for continuity and parent navigation.
- Live detail polls include the queue fields to meet the two-read budget. The queue hook subscribes to these fields, fetches missing data when used alone and polls independently while a settled session has messages. A departure refreshes that session immediately. A first child activates the tree. An empty tree returns to the dashboard baseline of 25 seconds.
- The old Apollo operations reproduced both cache losses. The shared turn selection retained skills, results and retention over repeated writes. In local Chromium at widths 1280 and 390, a 200-turn synthetic stream and fixture Apollo link recorded one detail read and one metadata read on mount, two per five-second tick while live and zero on the first settled tick. Opening the priced header fetched one per-turn breakdown. The 30-second fake-clock test recorded just one idle detail refresh after mount.
- Three simplify reviews covered reuse, quality and efficiency. Go lint, the backend suite with local services, the CLI suite, dashboard lint and 17841 dashboard tests passed.
