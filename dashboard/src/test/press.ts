import { act } from "@testing-library/react";
import type userEvent from "@testing-library/user-event";

/** Presses a button as someone who tabbed to it does: a click by pointer would
 *  not say where the keyboard was, nor where it goes next (w3-routine/327). */
export async function press(
  user: ReturnType<typeof userEvent.setup>,
  button: HTMLElement,
) {
  act(() => button.focus());
  await user.keyboard("{Enter}");
  leaveDisabled();
}

/** Takes the focus from a button that turned off while it had it, as a browser
 *  does by the next frame. jsdom leaves it there, and its `blur()` skips a
 *  disabled button (w3-routine/331). */
export function leaveDisabled() {
  const focused = document.activeElement;
  if (!(focused instanceof HTMLButtonElement) || !focused.disabled) return;
  focused.disabled = false;
  act(() => focused.blur());
  focused.disabled = true;
}

/** Presses a Load more by keyboard. Its hook is mocked: `reads` draws the list
 *  while the page is on its way, and `arrives` draws it answered
 *  (w3-routine/343). */
export async function pressLoadMore(
  user: ReturnType<typeof userEvent.setup>,
  button: HTMLElement,
  { reads, arrives }: { reads: () => void; arrives: () => void },
) {
  await press(user, button);
  reads();
  leaveDisabled();
  arrives();
}
