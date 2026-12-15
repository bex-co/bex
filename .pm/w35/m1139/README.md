# w35 · m1139 — Replace `useChat`'s per-chunk `structuredClone` pipeline with an incremental stream store, virtualized transcript blocks, and memoized streaming rendering

**Worker:** worker35 **Goal:** long multi-turn cloud coding-agent sessions replay and live-stream in O(1) per incoming chunk with bounded DOM size, zero `structuredClone` amplification over prior turns, and memoized historical blocks so the `/agents/$agentSessionId` tab stays responsive at 60 fps. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Replace `useChat`'s per-chunk `structuredClone` single-message state with a structural-sharing SSE UI-message-stream reducer](t001.md) | 1h30m | — |
| t002 | [Virtualize `DisplayBlock[]` in `SessionConversationImpl` with `@tanstack/react-virtual`](t002.md) | 1h15m | t001 |
| t003 | [Memoize transcript block children and scope `ReasoningBlock`'s `streaming` flag strictly to the active tail block](t003.md) | 45m | t001 |
| t004 | [Optimize `MarkdownRenderer` for streaming prose: hoist plugin arrays and split completed leading markdown blocks](t004.md) | 45m | — |
| t005 | [Render parity (Devin check)](t005.md) | 20m | t002, t003, t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 15m | t006, t007 |

## Definition of done

- Replaying and live-tailing a 1,000-part multi-turn transcript in `SessionConversationImpl` performs zero `structuredClone` calls over prior parts, re-renders 0 historical `ActivityGroup`, `DurableUserTurn`, `ReasoningBlock`, `PlanBlock`, or `MarkdownRenderer` blocks per incoming tail chunk, and mounts only the visible viewport + overscan window of blocks in the DOM.
- Expanding or collapsing `ActivityGroup`, `ReasoningBlock`, and `PlanBlock` inside the virtualized scroll container dynamically remeasures without scroll jump; sticky auto-scroll, the floating scroll-to-bottom button, `footer`, and `TerminalStatusLine` behave as before.
- Streaming a multi-paragraph Markdown response with code fences re-parses only the trailing active block on each 50 ms flush while earlier paragraphs remain memoized.
- `yarn lint` and `yarn test` in `dashboard/` pass cleanly.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w35 diagnoze where we need performance optimization for cloud agent ui` (2026-12-14, item 1), verified at `origin/main@0f1c35c17e` and filed by `/pm them to w35`.
  - `lego/backend/internal/sshgateway/agentattach/agentattach.go:583-588` packs an entire multi-turn session into one synthetic assistant message (`durable-<sessionId>`).
  - `ai` (`node_modules/ai/dist/index.mjs:14010-14021`) calls `state.replaceMessage` on every SSE chunk, and `@ai-sdk/react` (`node_modules/@ai-sdk/react/dist/index.mjs:55-64`) executes `structuredClone(message)` unthrottled on every chunk (`experimental_throttle` only throttles React subscriber callbacks).
  - Because `structuredClone` creates fresh part references on every tick, `signatureCache = new WeakMap()` (`dashboard/src/features/agent-sessions/lib/collapse-doubled-parts.ts:62`) has a 0% hit rate, causing `keepLastReplay` to deep-strip and `JSON.stringify` every part in the session every 50 ms, and `blockCache` (`session-conversation-impl.tsx:400-418`) rebuilds every `DisplayBlock` from scratch.
  - `INITIAL_WINDOW = 200` (`session-conversation-impl.tsx:168,492-493`) is a no-op because `rendered.length === 1`, leaving the entire transcript unvirtualized even though `@tanstack/react-virtual` is already installed (`dashboard/src/features/logs/components/log-line-list.tsx`).
  - `SteeringComposer` (`steering-composer.tsx:48-50`) no longer sends turns via `useChat.sendMessage`; every send goes via GraphQL `steerAgentSession` (ADR047 D12).
- **Goal linkage:** Pillar 5 / AI-native cloud coding agents ([ADR008](../../../docs/ADR008-vision.md), [ADR047 D9](../../../docs/ADR047-cloud-coding-agent-sessions.md)).
- **Expected outcome:** Long multi-turn cloud agent sessions replay and live-stream smoothly without main-thread freezes, GC pressure, or quadratic CPU degradation as turns grow.
- **Why now:** Every multi-turn session hits quadratic `structuredClone` + `JSON.stringify` + unbounded DOM mounting on every streaming tick; fixing the conversation hot path removes the largest user-perceived bottleneck in the Cloud Agent UI.
- **Render parity task included (t005, Devin reference):** the conversation column's scroll behavior, collapsible activity groups, reasoning disclosures, and live status are customer-facing cloud-agent UI surfaces and must match Devin's unified timeline experience without regressions.
