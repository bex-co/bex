import type { KeyboardEvent } from "react";

/** Puts focus back in the search field of the palette `within` is in. */
export function focusSearchField(within: Element) {
  within
    .closest("[cmdk-root]")
    ?.querySelector<HTMLElement>("[cmdk-input]")
    ?.focus();
}

/** cmdk takes these keys from anything inside it: Enter would open the
 *  highlighted result instead of pressing the control that has focus. */
export function keepKeysFromPalette(event: KeyboardEvent) {
  if (["Enter", "Home", "End"].includes(event.key)) event.stopPropagation();
}
