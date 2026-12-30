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
}
