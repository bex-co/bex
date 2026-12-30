import { entryState, writeEntryState } from "@/common/lib/history-entry";

/**
 * The flow a page can go on with, in the page's own entry of the browser's
 * history: one that waits for a code, emailed or an authenticator's, and what a
 * reset opened (use-ory-flow.ts).
 *
 * Getting the code means leaving the browser, which a phone may end meanwhile
 * (history-entry.ts). A sign-in that an app began and an ordinary one each have
 * an entry of their own, so neither can get the other's flow.
 *
 * It names the flow and nothing else. Kratos gives a flow only to the browser
 * that began it, and only while it lasts.
 */
interface FlowInEntry {
  kind: string;
  id: string;
}

/** In place of a flow's id, here and in `?flow=`: the one that the page showed is
 *  over, and the form starts over (submit-unanswered.ts). */
export const FLOW_OVER = "expired";

declare module "@tanstack/history" {
  interface HistoryState {
    /** See flow-in-entry.ts. */
    oryFlow?: FlowInEntry;
  }
}

export function flowInEntry(kind: string): string | null {
  const known = entryState()?.oryFlow;
  return known?.kind === kind ? known.id : null;
}

/** As much of a flow as says whether it waits for a code. */
type CodeFlow = { id?: string; state?: string; requested_aal?: string };

const waitsForCode = ({ state, requested_aal }: CodeFlow) =>
  state === "sent_email" || requested_aal === "aal2";

/** Has this entry go on with `flow`, if that waits for a code. */
export function keepInEntry(kind: string, flow: CodeFlow) {
  if (!flow.id || !waitsForCode(flow)) return;
  if (flowInEntry(kind) !== flow.id)
    writeEntryState({ oryFlow: { kind, id: flow.id } });
}

export function dropFromEntry(kind: string) {
  if (flowInEntry(kind)) writeEntryState({ oryFlow: undefined });
}
