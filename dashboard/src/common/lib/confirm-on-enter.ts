import { createContext, type KeyboardEvent } from "react";

/**
 * Presses the confirm button of the ConfirmDialog around a phrase field. It
 * is undefined outside one, where the field's owner says what Enter runs.
 */
export const PressConfirmContext = createContext<(() => void) | undefined>(
  undefined,
);

/** Enter, unless it accepts the text an input method is composing (229 in Safari). */
export function isEnterPress(event: KeyboardEvent): boolean {
  return (
    event.key === "Enter" &&
    !event.nativeEvent.isComposing &&
    event.keyCode !== 229
  );
}

/**
 * Enter in a typed confirmation's field confirms, as it submits Render's
 * (w6/471, its ConfirmDeleteModal read 2026-12-28). Render wraps the dialog
 * in a form. bex handles the key on the phrase field alone, because in a form
 * Enter in a dialog's other fields, and any button there without a type,
 * would confirm too.
 */
export function confirmOnEnter(
  event: KeyboardEvent,
  confirm: (() => void) | undefined,
) {
  if (!confirm || !isEnterPress(event)) return;
  // Handled here, so a form around the field does not submit on it too.
  event.preventDefault();
  // A held key repeats, and one press confirms once.
  if (!event.repeat) confirm();
}
