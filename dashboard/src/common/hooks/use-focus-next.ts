import { useCallback, useEffect, useReducer, useRef } from "react";

/** Finds the control to focus: null while it is not on the page yet. */
type FindControl = () => HTMLElement | null | undefined;

/** The focused control left the page or was turned off. A browser then has the
 *  focus on `body`, at once or by the next frame. */
function focusLost(): boolean {
  const focused = document.activeElement;
  return !focused || focused === document.body || focused.matches(":disabled");
}

/**
 * Keeps the keyboard in a card whose buttons replace each other
 * (w3-routine/327). Edit, Cancel, Save and a row's own button leave the page or
 * turn off once pressed, and the next Tab would start at the top of the page.
 *
 * Call the returned function when the button is pressed, or when its save is
 * answered, with the control that follows it. That control gets the focus once
 * it is on the page and enabled, unless the person has moved the focus
 * elsewhere by then. Nothing else moves the focus: no load and no refresh. The
 * hook looks after each render of its own component, so call it in the one
 * whose state or props turn that control on.
 *
 * `opening` is for a component that a press put on the page: its first control.
 */
export function useFocusNext(opening?: FindControl) {
  const next = useRef<FindControl | null>(opening ?? null);
  const [, renderAgain] = useReducer((renders: number) => renders + 1, 0);

  // After every render: the control may come with a later one than the press's.
  useEffect(() => {
    const control = next.current?.();
    if (!control || control.matches(":disabled")) return;
    next.current = null;
    if (focusLost()) control.focus();
  });

  return useCallback((find: FindControl) => {
    next.current = find;
    renderAgain();
  }, []);
}

/** The `data-row-button` of the row now at `index` in `list`, or of the last
 *  row: where the keyboard goes when the row that was there is gone. */
export function rowButton(
  list: HTMLElement | null,
  index: number,
): HTMLElement | undefined {
  const buttons = list?.querySelectorAll<HTMLElement>("[data-row-button]");
  return buttons?.[Math.min(index, buttons.length - 1)];
}
