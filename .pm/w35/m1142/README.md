# w35 · m1142 — Cut cold-load and navigation waterfalls on `/agents` and `/agents/$agentSessionId`

**Worker:** worker35 **Goal:** eliminate the 4-hop serial waterfall on `/agents/$agentSessionId`, strip 80+ KB of `zod` v4 bundled solely for `z.unknown()` out of `session-conversation-impl`, stop external GitHub API calls in `Repos` from head-of-line blocking the `/agents` composer GraphQL batch, and preload `AgentSessionsNavSection` before hydration so the sessions sidebar never flashes blank. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Replace `zod`'s `z.unknown()` in `acp-parts.ts` with a Standard Schema v1 passthrough and remove unused `zod` from `dashboard/package.json`](t001.md) | 45m | — |
| t002 | [Preload `session-conversation-impl` and `inline-mention-editor` chunks from client route loaders and parallelize the initial `attach(sessionId)` ticket mint with chunk download](t002.md) | 1h15m | — |
| t003 | [Unbatch `Repos` from `BatchHttpLink` so external GitHub REST latency never stalls `AgentSessionCapabilities`, `AgentEnvironment`, or sidebar `AgentSessions`](t003.md) | 45m | — |
| t004 | [Register `AgentSessionsNavSection` with `createPreloadableRail` in `contextual-rails.tsx` so `/agents*` SSR hydration paints the rail synchronously without a blank frame](t004.md) | 1h | — |
| t005 | [Simplify](t005.md) | 20m | t001, t002, t003, t004 |
| t006 | [Test coverage](t006.md) | 45m | t001, t002, t003, t004 |
| t007 | [Closeout](t007.md) | 15m | t005, t006 |

## Definition of done

- `yarn build` in `dashboard/` bundles zero `zod` modules into `session-conversation-impl-*.js` (saving ~80+ KB raw / ~25+ KB gzip), and `yarn lint` (including `knip`) and `yarn test:built-server` pass.
- Hovering/navigating to `/agents/$agentSessionId` or `/agents` kicks off client-side preloading of `session-conversation-impl` / `inline-mention-editor` without pulling client-only libraries into the SSR bundle, and `SessionConversation` starts `attach(sessionId)` concurrently with the dynamic chunk import instead of waiting for the chunk to resolve first.
- `Repos` executes on its own unbatched HTTP request (`factory.client.ts` / `use-repos.ts`), while `AgentSessionCapabilities`, `AgentEnvironment`, and `AgentSessions` continue batching normally without waiting for GitHub's REST API.
- `preloadContextualRailForMatches("/agents", ...)` and `preloadContextualRailForMatches("/agents/ags-...", ...)` preload `AgentSessionsNavSection` before hydration so the server-rendered sidebar never flashes `<Suspense fallback={null}>`.
- `yarn lint && yarn test && yarn build && yarn test:built-server` in `dashboard/` pass cleanly.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w35 diagnoze where we need performance optimization for cloud agent ui` (2026-12-14, item 4), verified at `origin/main@0f1c35c17e` and filed by `/pm them to w35`.
  - In `dashboard/.output/public/assets/`, `session-conversation-impl-*.js` is **539 KB raw / 159 KB gzip** and `inline-mention-editor-*.js` is **387 KB raw / 122 KB gzip** — the 3rd and 4th largest chunks in the dashboard.
  - `dashboard/src/features/agent-sessions/lib/acp-parts.ts:1,22` (`export const acpDataSchema = z.unknown()`) is the sole `zod` import in `dashboard/src/`, pulling ~80+ KB raw of `zod` v4 into `session-conversation-impl` even though `@ai-sdk/provider-utils` natively accepts a 5-line Standard Schema v1 validator.
  - `dashboard/src/features/agent-sessions/components/session-conversation.tsx:70-80` waits until after route-loader completion and client hydration to start `import("session-conversation-impl")`, and only after that chunk mounts does `SessionConversationImpl` fire `AttachAgentSession`, creating a 4-hop serial waterfall before `GET /stream` opens.
  - On `/agents`, `new-session-composer.tsx:124-141` batches `useRepos()` (which calls external GitHub REST API `MintInstallationToken` + paginated `/installation/repositories?per_page=100` in `lego/backend/internal/github/client.go:927-954`) into `BatchHttpLink` alongside `AgentSessionCapabilities` and `AgentSessions`. Because `lego/backend/internal/api/server.go:2527-2538` runs batch members serially, GitHub latency stalls the composer's Submit readiness and sidebar — the exact head-of-line class `w22/m1090` ([w22/m1090](../../w22/blocked/m1090/README.md)) fixed for `STRIPE_READS`.
  - `dashboard/src/common/components/dashboard-layout/dashboard-sidebar.tsx:26-30` loads `AgentSessionsNavSection` via plain `React.lazy` with `<Suspense fallback={null}>`, omitting it from `createPreloadableRail` (`contextual-rails.tsx`, `w3/170`).
- **Goal linkage:** Pillar 1 & Pillar 5 ([ADR008](../../../docs/ADR008-vision.md)) — fast interactive paint and hover-to-open transitions on `/agents` and `/agents/$agentSessionId`.
- **Expected outcome:** Removes hundreds of ms to >1 s of serial cold-load and navigation latency on Cloud Agent routes, trims ~80+ KB raw from the conversation chunk, and eliminates sidebar hydration flicker.
- **Why now:** Builds directly on `w22/m1090` (unbatching external-API reads) and `w3/170` (preloadable contextual rails) to clear the remaining serial hops on Cloud Agent entry routes.
- **Render parity task omitted:** pure client bundle trimming, chunk/ticket preloading, HTTP batch scheduling, and hydration-stability engineering with zero REST, GraphQL, MCP, or visible UX contract changes.
