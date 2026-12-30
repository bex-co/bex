import type { HistoryState } from "@tanstack/history";

/**
 * The flow a page can go on with, in the page's own entry of the browser's
 * history: one that waits for a code, emailed or an authenticator's.
 *
 * Getting the code means leaving the browser, and a phone short of memory ends
 * it meanwhile. Chrome on Android then opens the address again with its
 * history state and without `sessionStorage` (seen: Chrome 133 on Android 16).
 * The entry is also exactly one visit. A sign-in that an app began and an
 * ordinary one each have their own, so neither can get the other's flow.
 *
 * It names the flow and nothing else. Kratos gives a flow only to the browser
 * that began it, and only while it lasts.
 */
interface FlowInEntry {
  kind: string;
  id: string;
}

declare module "@tanstack/history" {
  interface HistoryState {
    /** See flow-in-entry.ts. */
    oryFlow?: FlowInEntry;
  }
}

const entryState = () => window.history.state as HistoryState | null;

export function flowInEntry(kind: string): string | null {
  const known = entryState()?.oryFlow;
  return known?.kind === kind ? known.id : null;
}

function writeEntry(oryFlow: FlowInEntry | undefined) {
  // The router puts its own `replaceState` on `window.history`, which loads the
  // page's route again. Nothing on the page changes here.
  History.prototype.replaceState.call(
    window.history,
    { ...entryState(), oryFlow },
    "",
  );
}

/** As much of a flow as says whether it waits for a code. */
type CodeFlow = { id?: string; state?: string; requested_aal?: string };

const waitsForCode = ({ state, requested_aal }: CodeFlow) =>
  state === "sent_email" || requested_aal === "aal2";

/** Has this entry go on with `flow`, if that waits for a code. */
export function keepInEntry(kind: string, flow: CodeFlow) {
  if (!flow.id || !waitsForCode(flow)) return;
  if (flowInEntry(kind) !== flow.id) writeEntry({ kind, id: flow.id });
}

export function dropFromEntry(kind: string) {
  if (flowInEntry(kind)) writeEntry(undefined);
}
