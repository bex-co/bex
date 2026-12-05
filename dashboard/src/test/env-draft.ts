import { expect } from "vitest";
import { waitFor } from "@testing-library/react";
import type userEvent from "@testing-library/user-event";

type User = ReturnType<typeof userEvent.setup>;

/**
 * Loads a saved variable's value in an Environment editor's Edit: the value is
 * masked, and read-only, until a click loads and shows it, as in Render's
 * editor (w1/207).
 */
export async function loadSavedValue(user: User, field: HTMLElement) {
  await user.click(field);
  await waitFor(() => expect(field).not.toHaveAttribute("readonly"));
}

/** Loads a saved variable's value, then replaces it with `text`. */
export async function replaceSavedValue(
  user: User,
  field: HTMLElement,
  text: string,
) {
  await loadSavedValue(user, field);
  await user.clear(field);
  await user.type(field, text);
}
