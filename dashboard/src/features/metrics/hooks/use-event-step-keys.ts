import { useEffect } from "react";

/** Where a key belongs to what has focus, not to the timeline. */
const KEYS_ELSEWHERE =
  'input, textarea, select, [contenteditable="true"], [role="menu"], [role="listbox"], [role="dialog"]';

/**
 * Render's keys while an event timeline shows one event (w37/006, w37/m1007):
 * Escape goes back to the list, ← or p shows the older event and → or n the
 * newer, Home and End the newest and the oldest. A key typed into a field,
 * a menu or a dialog stays there.
 */
export function useEventStepKeys<E>({
  ordered,
  older,
  newer,
  onSelect,
  onBack,
}: {
  /** The events Home and End reach, newest first. */
  ordered: readonly E[];
  older: E | undefined;
  newer: E | undefined;
  onSelect: (event: E) => void;
  onBack: () => void;
}) {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey) return;
      if (e.target instanceof Element && e.target.closest(KEYS_ELSEWHERE)) {
        return;
      }
      const to =
        e.key === "ArrowLeft" || e.key === "p"
          ? older
          : e.key === "ArrowRight" || e.key === "n"
            ? newer
            : e.key === "Home"
              ? ordered[0]
              : e.key === "End"
                ? ordered.at(-1)
                : undefined;
      if (e.key === "Escape") onBack();
      else if (to) onSelect(to);
      else return;
      e.preventDefault();
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [older, newer, ordered, onBack, onSelect]);
}
