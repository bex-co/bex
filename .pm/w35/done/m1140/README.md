# w35 · m1140 — Incremental SSE stream resume (`Last-Event-ID` cursor) and skipping redundant full-transcript re-downloads on turn/phase transitions

**Worker:** worker35 **Goal:** reconnecting to a live or multi-turn agent session transfers only durable transcript parts strictly after the client's last received cursor (`Last-Event-ID`), skips redundant post-`[DONE]` re-attaches when `isTerminal` settles cleanly, and narrows `AttachAgentSession` ticket mints so multi-turn sessions stop re-downloading up to 64 MiB per transition. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Emit durable SSE `id:` cursors in `agentattach.go`, allow `Last-Event-ID` in CORS, and seek `durableReplay` directly in Postgres](done/t001.md) — **DONE** | 1h15m | — |
| t002 | [Track the last durable SSE `id:` in `AgentSessionTransport` and send `Last-Event-ID` on reconnect / `attachSignal` re-attach](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Skip redundant re-attach when `isTerminal` flips `false → true` after a clean `[DONE]` for the current turn](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Narrow `AttachAgentSession` GraphQL selection to `id` + `AgentSessionMintFields`](done/t004.md) — **DONE** | 30m | — |
| t005 | [Render parity (Devin check & cross-surface compatibility)](done/t005.md) — **DONE** | 20m | t003, t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t006, t007 |

## Definition of done

- `GET /v1/agent-sessions/{id}/stream` emits SSE `id:` cursors for durable prompts and completed transcript items, admits `Last-Event-ID` via CORS (`Access-Control-Allow-Headers`), seeks `durableReplay` directly past that cursor in Postgres, still replays upgraded completions for any trailing partial item, and remains byte-compatible when `Last-Event-ID` is omitted.
- On the dashboard, steering to turn 2, reconnecting after a cut stream, or swapping sandboxes sends `Last-Event-ID` and appends only the new delta without re-downloading prior turns or duplicating transcript blocks.
- When a live stream ends cleanly with `[DONE]` for turn N and `session.isTerminal` flips `false → true` for that same turn, the dashboard issues zero redundant `AttachAgentSession` or `GET /stream` requests.
- `AttachAgentSession` GraphQL mutation selects only `id` and `...AgentSessionMintFields` (never `agentConfig.task` or `outcome`).
- Backend (`go test ./internal/sshgateway/agentattach/... ./internal/agentsessions/...`) and dashboard (`yarn lint && yarn test`) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w35 diagnoze where we need performance optimization for cloud agent ui` (2026-12-14, item 2), verified at `origin/main@0f1c35c17e` and filed by `/pm them to w35`.
  - `lego/backend/internal/sshgateway/agentattach/agentattach.go:578-579` always initializes `replay.after = store.TranscriptStart` (`{-1, -1}`), even though `PGStore.AgentSessionTranscriptReplay` (`lego/backend/internal/store/agentsessions.go:1677-1683`) already keyset-paginates by `(turn, part_index) > ($2, $3)` over `UNIQUE (session_id, turn, part_index)` (`0081_agent_session_turn_persistence.up.sql:42-44`).
  - `agentattach.go:1116` omits `Last-Event-ID` from `Access-Control-Allow-Headers`, and `agentSSE` emits no SSE `id:` frames.
  - `dashboard/src/features/agent-sessions/components/session-chat-column.tsx:148` and `session-conversation-impl.tsx:315-339` trigger a full stream abort + ticket mint + byte-0 replay on every change to `attachSignal = "${turns}:${sandboxId}:${isTerminal}"` (including right after a clean `[DONE]`), re-downloading up to 64 MiB per transition.
  - `dashboard/src/features/agent-sessions/api/agent-sessions.graphql:322-327` selects full `...AgentSessionFields` on `AttachAgentSession`, although `session-conversation.tsx:85-91` consumes only `ticket` and `streamUrl`.
- **Goal linkage:** Pillar 5 / AI-native cloud coding agents ([ADR008](../../../../docs/ADR008-vision.md), [ADR047 D9](../../../../docs/ADR047-cloud-coding-agent-sessions.md), [ADR051](../../../../docs/ADR051-agent-session-transcript.md)).
- **Expected outcome:** Cuts network egress, Postgres replay I/O, gateway memory churn, and UI re-parse stalls across multi-turn steering and stream reconnects by ~90–100%.
- **Why now:** Every follow-up steer, turn settle, and cut retry currently replays the entire cumulative transcript from byte 0; pairs directly with `w35/m1139` so multi-turn sessions stay fast across turns.
- **Render parity task included (t005, Devin / cross-surface consistency):** modifies the gateway SSE framing (`id:`, `Last-Event-ID` CORS/resume) and dashboard `AttachAgentSession` selection; verify CLI (`bex agent chat`) and mobile remain unaffected and Devin's seamless multi-turn continuity holds.

## Verification (2026-12-14)

- The gateway emits `t:<turn>` and `p:<turn>:<part_index>` on durable boundaries and echoes an accepted `Last-Event-ID` on start. PostgreSQL tests cover prompt filtering, prefix byte accounting, sparse owners, an earlier gap filled after the checkpoint, partial rows and missing anchors. Gateway tests cover CORS, malformed cursors, prompt-only and cross-turn seeks, an upgraded partial, the v1 marker and live splicing.
- The dashboard keeps a single durable checkpoint across cuts and sandbox transitions. An already open transcript stays visible while a replacement sandbox starts. A clean settlement or idle release costs zero extra tickets or GETs. Turn metadata still refreshes interruption, retention and truncation notes. Tests cover partial and errored streams, older gateways and rejected cursors. The attach mutation requests only the ID and mint fragment.
- In local Chromium at widths 1280 and 390, a synthetic 200-turn replay transferred 103,829 bytes. Steering after idle release, including a provisioning interval, transferred 272 bytes. Recovering a cut reply at settlement transferred 271 bytes. The replacement removed the draft and preserved one copy of each visible prompt. These are fixture sizes.
- Compared the flow with [Devin cloud session continuity](https://docs.devin.ai/cli/cloud) and [ADR047 D9](../../../../docs/ADR047-cloud-coding-agent-sessions.md). The CLI test renders the same transcript with SSE IDs. Mobile reads GraphQL. The REST, GraphQL server and MCP attach contracts are unchanged.
- Three simplify reviews covered reuse, quality and efficiency. Go lint, the backend suite with local services, the CLI suite, dashboard lint and 17773 dashboard tests passed.
