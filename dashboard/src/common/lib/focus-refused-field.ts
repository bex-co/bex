/**
 * Puts the keyboard in the field a refused submit wants corrected. A submit
 * disables what it was sent from, and the browser takes the focus from a
 * disabled element, so what is typed next would arrive nowhere.
 *
 * `focusedAtSubmit` is `document.activeElement` when the submit was sent: an
 * element the person has moved to since keeps the focus.
 */
export function focusRefusedField(
  field: HTMLElement | null,
  focusedAtSubmit: Element | null,
): void {
  const focused = document.activeElement;
  if (focused && focused !== document.body && focused !== focusedAtSubmit)
    return;
  field?.focus();
  // Nobody can correct a password they cannot read, and what they type would
  // be added to the refused one, so it replaces it.
  if (field instanceof HTMLInputElement && field.type === "password")
    field.select();
}
