import { screen } from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import { expect, type Mock } from "vitest";

/** Render's line by the button of most create forms. */
const ERRORS_ABOVE = "There are errors above. Please fix them to continue.";

const marked = () => document.querySelectorAll('[aria-invalid="true"]');

/**
 * A create form with empty or wrong fields can be pressed, by Enter in one of
 * them and on its button: nothing is sent, each of them is marked and no other,
 * the first has the focus, and a line by the button says so. Each mark goes as
 * its field is filled, and the line with the last (w3-routine/m836).
 */
export async function expectPressMarksFields({
  user,
  button,
  create,
  fields,
  from = Object.keys(fields).at(-1)!,
  line = ERRORS_ABOVE,
}: {
  user: UserEvent;
  button: () => HTMLElement;
  create: Mock;
  /** By label, in page order: what the field says once the form was pressed,
   *  and what fills it. */
  fields: Record<string, { says: string; fill: string }>;
  /** The label of the field that Enter is pressed in. */
  from?: string;
  /** Null where Render has no line. */
  line?: string | null;
}) {
  const calls = create.mock.calls.length;
  const labels = Object.keys(fields);
  for (const press of [
    () => user.type(screen.getByLabelText(from), "{Enter}"),
    () => user.click(button()),
  ]) {
    await press();
    for (const label of labels) {
      const field = screen.getByLabelText(label);
      expect(field).toHaveAttribute("aria-invalid", "true");
      expect(field).toHaveAccessibleDescription(
        expect.stringContaining(fields[label].says),
      );
    }
    expect(marked()).toHaveLength(labels.length);
    expect(screen.getByLabelText(labels[0])).toHaveFocus();
    if (line) expect(screen.getByText(line)).toHaveAttribute("role", "alert");
    // It can be pressed again, so it gives no reason why not.
    expect(button()).toBeEnabled();
    expect(button()).not.toHaveAccessibleDescription();
    expect(create).toHaveBeenCalledTimes(calls);
  }

  for (const [index, label] of labels.entries()) {
    const field = screen.getByLabelText(label);
    await user.clear(field);
    await user.type(field, fields[label].fill);
    expect(marked()).toHaveLength(labels.length - index - 1);
  }
  if (line) expect(screen.queryByText(line)).not.toBeInTheDocument();
  expect(create).toHaveBeenCalledTimes(calls);
}
