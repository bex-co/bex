# w35 · m1143 — Slim sidebar and list session payloads, fix empty-workspace 5 s poll loop, deduplicate `/agents` list fetches, and isolate the 1 Hz session-header clock

**Worker:** worker35 **Goal:** drop up to 100 KB/row `agentConfig.task` prompt bloat from every 5 s sidebar and list poll via a lean `AgentSessionSummaryFields` fragment (`taskPreview`), fix the empty-workspace infinite 5 s polling bug in `useAgentSessions`, eliminate duplicate `/agents` composer list queries, and isolate `SessionDetailHeader`'s 1-second clock + index roster lookups so steady-state Cloud Agent UI CPU and bandwidth stay minimal. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add bounded `taskPreview` on `AgentSessionConfig` in GraphQL and switch `AgentSessions` and `AgentSessionTree` onto a lean `AgentSessionSummaryFields` fragment](done/t001.md) — **DONE** | 1h | — |
| t002 | [Fix the empty-list infinite 5 s polling bug in `useAgentSessions` and deduplicate `/agents` composer-mode session list queries](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Extract `SessionDetailHeader`'s 1 s duration tick into a leaf `<SessionDuration />` using `useNow(1_000)`, memoize sidebar `SessionRow`, and `Map`-index roster lookups in `useWorkspaceSubject`](done/t003.md) — **DONE** | 45m | — |
| t004 | [Render parity (Devin check & cross-surface consistency)](done/t004.md) — **DONE** | 20m | t001, t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t005, t006 |

## Definition of done

- `AgentSessions` and `AgentSessionTree` GraphQL queries use `AgentSessionSummaryFields` (selecting bounded `taskPreview` ≤ 240 chars and omitting full 100 KB `task`, `outcome.summary`/`result`, `secretNames`, `deliveryNote`, and `failureReason`), while single-session `AgentSession` detail keeps full `agentConfig.task` so `FailureCallout`'s Retry sends the complete prompt.
- A loaded workspace with 0 sessions (or 0 "Mine" sessions in the sidebar) polls `AgentSessions` at `AGENT_SESSION_IDLE_POLL_MS` (30 s), never at 5 s.
- Visiting `/agents` in composer mode no longer fires two overlapping full `AgentSessions` list queries simultaneously.
- A live `SessionDetailHeader` ticks duration every 1 s inside a leaf component without re-rendering `SessionTerminalSheet`, `SessionFilesButton`, `OpenInZedButton`, `SessionModelCost`, or sibling controls; `useWorkspaceSubject` resolves members in O(1) via a memoized `Map`.
- Backend (`go test ./internal/agentsessions/... ./internal/api/...`) and dashboard (`yarn lint && yarn test`) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w35 diagnoze where we need performance optimization for cloud agent ui` (2026-12-14, item 5), verified at `origin/main@0f1c35c17e` and filed by `/pm them to w35`.
  - `dashboard/src/features/agent-sessions/api/agent-sessions.graphql:11-101` reuses the full `AgentSessionFields` fragment (including full `agentConfig.task` up to 100,000 chars per row, `0081_agent_session_turn_persistence.up.sql:6`) on `AgentSessions` (20 rows polled every 5 s in the sidebar; 50 rows in list/composer) and `AgentSessionTree`, even though every list/sidebar/tree/mention row (`mapper.ts:342-391`) truncates the first line to 80–200 chars and only `failure-callout.tsx:90` on the detail page reads full `task`.
  - Opening `/agents` in composer mode triggers both `AgentSessions(limit: 50, mine: null)` (`agents.tsx:60-76`, `new-session-composer.tsx:125`) and `AgentSessions(limit: 20, mine: true)` (`agent-sessions-nav-section.tsx:105-108`) simultaneously.
  - `dashboard/src/features/agent-sessions/hooks/use-agent-sessions.ts:182-189` sets `anyActive = sessions.length === 0 || sessions.some((s) => !s.isTerminal)`, pinning every empty workspace / empty "Mine" sidebar to 5-second polling forever.
  - `dashboard/src/features/agent-sessions/components/session-detail-header.tsx:159-166` holds a 1-second `setInterval` at the root of the 791-line header component, re-rendering every header dialog, sheet, popover, and button 60 times/minute while live (instead of using `dashboard/src/common/hooks/use-now.ts` in a leaf component as `SandboxWaitStatus` does). `use-workspace-subject-label.ts:42-43` scans `members.find(...)` linearly per row on every render.
- **Goal linkage:** Pillar 1 & Pillar 5 ([ADR008](../../../../docs/ADR008-vision.md)) — lean, scalable navigation and low steady-state CPU/bandwidth across `/agents*`.
- **Expected outcome:** Cuts sidebar/list JSON payloads by orders of magnitude for long-prompt sessions, stops 6× excess polling on empty workspaces, and eliminates 60/min full-header React commits on live session pages.
- **Why now:** Pasting multi-kilobyte logs, specs, and diffs into cloud-agent prompts is routine, and currently every 5 s sidebar poll re-transfers those full prompts across 20 rows while the live header re-renders every second.
- **Render parity task included (t004, Devin / cross-surface consistency):** adds a bounded `taskPreview` field on `AgentSessionConfig` in GraphQL (verify backward compatibility and consistency across REST/GraphQL/MCP, and confirm detail-page Retry still uses full `task`).

## Verification (2026-12-15)

- GraphQL exposes the first nonblank line of a task, capped at 240 Unicode code points, only when selected. The schema diff adds one field. REST and MCP stay unchanged, and the detail read still returns the whole prompt. List and tree queries omit the outcome and other detail fields. They retain the GitHub CLI and automation bindings used for inherited tree settings.
- Running the old and new list operations against the local schema with 20 synthetic sessions, each with a 100,000-character ASCII task and a 200-character title, reduced raw response JSON from 2,022,358 to 19,998 bytes. The detail Retry test submits the entire multiline prompt after a summary write. Detail reads stay fast if the rail sees a terminal state before the matching outcome.
- The shared idle cadence is 25 seconds in this checkout. The original 30-second estimate would race Chrome's 29-second QUIC idle timeout. Empty lists now use that baseline, and an active Mine to Everyone switch retains five-second polling. Checked [Devin's sidebar default](https://docs.devin.ai/release-notes/2024). An empty Mine rail checks for a single session ID across the workspace before showing examples when repositories exist.
- A real Apollo cache and fixture link captured one 20-row request on entry. Opening the mention picker refreshed the 50-row workspace page once. In local Chromium at 1280 and 390 px, repositories stayed available during the delayed read and typing found a match outside the first 20 rows. Tests also exercise history filters, tree settings, PR badges, 140-character row titles and the existing 1,000-character detail tooltip.
- Ten fake-clock ticks updated only the duration. Header, Files, Terminal, Zed and cost checks recorded no extra renders, and settled sessions registered no one-second timer. The member index is shared across rows and refreshes on roster replacement.
- Three simplify reviews covered reuse, quality and efficiency. Go lint, the backend suite with local services, dashboard lint, 17,871 dashboard tests, the production build and seven built-server checks passed.
