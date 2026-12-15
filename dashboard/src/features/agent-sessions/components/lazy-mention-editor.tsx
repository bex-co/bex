import { mentionEditorChunk } from "@/features/agent-sessions/lib/client-chunks";
import { forwardRef, useImperativeHandle, useRef } from "react";
import type {
  InlineMentionEditorHandle,
  InlineMentionEditorProps,
} from "@/features/agent-sessions/components/inline-mention-editor";

export type { InlineMentionEditorHandle, InlineMentionEditorProps };

// Client navigation can use the editor warmed by the composer route.
export const InlineMentionEditor = forwardRef<
  InlineMentionEditorHandle,
  InlineMentionEditorProps
>(function InlineMentionEditor(props, ref) {
  const innerRef = useRef<InlineMentionEditorHandle | null>(null);

  // The composer's @ toolbar button can fire before the impl chunk resolves;
  // bridge the handle so the call lands on the real editor once it has.
  useImperativeHandle(ref, () => ({
    openMention: () => innerRef.current?.openMention(),
    insertPrompt: (text: string) => innerRef.current?.insertPrompt(text),
  }));

  return (
    <mentionEditorChunk.Component
      {...props}
      ref={innerRef}
      fallback={
        <div
          className="text-muted-foreground min-h-28 px-3 py-3 text-sm"
          data-testid="agent-composer-editor"
        >
          {props.placeholder}
        </div>
      }
    />
  );
});
