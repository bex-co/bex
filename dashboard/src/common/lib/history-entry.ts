import type { HistoryState } from "@tanstack/history";

/**
 * What the page keeps in its own entry of the browser's history.
 *
 * A phone short of memory ends the browser while the person is in another app.
 * Chrome on Android then opens the address again with its history state and
 * without `sessionStorage` (seen: Chrome 133 on Android 16). The entry is also
 * exactly one visit, so no other visit of the tab finds what it holds.
 */
export const entryState = () => window.history.state as HistoryState | null;

export function writeEntryState(state: Partial<HistoryState>): void {
  // The router puts its own `replaceState` on `window.history`, which loads the
  // page's route again. Nothing on the page changes here.
  History.prototype.replaceState.call(
    window.history,
    { ...entryState(), ...state },
    "",
  );
}
