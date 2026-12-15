import type { RefAttributes } from "react";
import { createClientChunk } from "@/common/lib/preloadable";
import type {
  InlineMentionEditorProps,
  InlineMentionEditorHandle,
} from "../components/inline-mention-editor";
import type { SessionConversationImplProps } from "../components/session-conversation-impl";
import type { AgentSessionListSearch } from "../types";

// Compile out the import edges entirely from the SSR build.
export const conversationChunk =
  createClientChunk<SessionConversationImplProps>(
    import.meta.env.SSR
      ? undefined
      : () =>
          import("../components/session-conversation-impl").then(
            (m) => m.SessionConversationImpl,
          ),
  );
export const mentionEditorChunk = createClientChunk<
  InlineMentionEditorProps & RefAttributes<InlineMentionEditorHandle>
>(
  import.meta.env.SSR
    ? undefined
    : () =>
        import("../components/inline-mention-editor").then(
          (m) => m.InlineMentionEditor,
        ),
);

export function agentSessionsPageMode({
  archived,
  phase,
  tag,
  prState,
}: AgentSessionListSearch): "composer" | "list" {
  return archived != null || phase != null || tag != null || prState != null
    ? "list"
    : "composer";
}

// Initial hydration reuses the server loader data. Warm the client module
// beside the contextual rail without delaying hydration or attaching a stream.
export function preloadAgentPage(
  matches: readonly { routeId: string; search: object }[],
) {
  for (const match of matches) {
    if (match.routeId === "/agents_/$agentSessionId")
      void conversationChunk.preload();
    if (
      match.routeId === "/agents" &&
      agentSessionsPageMode(match.search) === "composer"
    )
      void mentionEditorChunk.preload();
  }
}
