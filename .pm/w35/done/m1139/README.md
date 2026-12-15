# w35 · m1139 — Replace `useChat`'s per-chunk `structuredClone` pipeline with an incremental stream store, virtualized transcript blocks, and memoized streaming rendering

**Worker:** worker35 **Goal:** long multi-turn cloud coding-agent sessions replay and live-stream in O(1) per incoming chunk with bounded DOM size, zero `structuredClone` amplification over prior turns, and memoized historical blocks so the `/agents/$agentSessionId` tab stays responsive at 60 fps. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Replace `useChat`'s per-chunk `structuredClone` single-message state with a structural-sharing SSE UI-message-stream reducer](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [Virtualize `DisplayBlock[]` in `SessionConversationImpl` with `@tanstack/react-virtual`](done/t002.md) — **DONE** | 1h15m | t001 |
| t003 | [Memoize transcript block children and scope `ReasoningBlock`'s `streaming` flag strictly to the active tail block](done/t003.md) — **DONE** | 45m | t001 |
| t004 | [Optimize `MarkdownRenderer` for streaming prose: hoist plugin arrays and split completed leading markdown blocks](done/t004.md) — **DONE** | 45m | — |
| t005 | [Render parity (Devin check)](done/t005.md) — **DONE** | 20m | t002, t003, t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t006, t007 |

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
- **Goal linkage:** Pillar 5 / AI-native cloud coding agents ([ADR008](../../../../docs/ADR008-vision.md), [ADR047 D9](../../../../docs/ADR047-cloud-coding-agent-sessions.md)).
- **Expected outcome:** Long multi-turn cloud agent sessions replay and live-stream smoothly without main-thread freezes, GC pressure, or quadratic CPU degradation as turns grow.
- **Why now:** Every multi-turn session hits quadratic `structuredClone` + `JSON.stringify` + unbounded DOM mounting on every streaming tick; fixing the conversation hot path removes the largest user-perceived bottleneck in the Cloud Agent UI.
- **Render parity task included (t005, Devin reference):** the conversation column's scroll behavior, collapsible activity groups, reasoning disclosures, and live status are customer-facing cloud-agent UI surfaces and must match Devin's unified timeline experience without regressions.

## Verification (2026-12-14)

- The stream store keeps references to settled blocks through 250 deltas. It handles repeated durable prompts, plan snapshots, interleaved tool results, full-output metadata, transient status, partial failures and replacements. The transport still parses AI SDK v1 frames. The store no longer clones or compares message histories.
- The 1,000-part replay test follows 50 separately published tail updates. It counts zero historical user, activity, plan, reasoning or Markdown renders. The only observed clones in that component test were the HTML sanitizer's single-field parser metadata. Streaming Markdown reuses completed prose and fenced blocks and preserves settled markup for lists, tables, references, footnotes and raw HTML.
- Compared the chronological conversation and attachment flow with [Cognition's description of Devin](https://cognition.com/blog/how-cognition-uses-devin-to-build-devin) and [ADR047 D9](../../../../docs/ADR047-cloud-coding-agent-sessions.md). Checked the driver and gateway part shapes against the consumer. The 5,602-event fixture retained every activity, thought and text block.
- In local Chromium at 1280 × 890 and 390 × 890, a 201-turn synthetic SSE fixture initially mounted 21 rows at the tail. Across 50 live updates both widths recorded a 16.7 ms 95th-percentile frame interval and zero long tasks. Checked pinning, reading history, return to latest, activity, reasoning, plan, failed calls, interruption, code copy, a mocked shared attachment, footer, live label and terminal status. Opening a disclosure holds the trigger in place.
- Three simplify reviews covered reuse, quality and efficiency. Dashboard lint passed and 17755 tests passed.
