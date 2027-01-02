import { useState } from "react";
import { flushSync } from "react-dom";
import { goToField } from "@/common/lib/go-to-field";

/**
 * The press of a create form's button, which can be pressed while a field is
 * empty or wrong, as on Render (w3-routine/m836). Such a press sends nothing:
 * it marks every such field and goes to the first. `complete` says that there
 * is none. The push settings' Save is pressed the same way (w3-routine/399).
 *
 * The fields to fix are the ones the page marks with `aria-invalid`, in the
 * order they stand on it, so the page keeps no list of them beside its marks.
 */
export function useCreatePress(complete: boolean) {
  const [pressed, setPressed] = useState(false);
  return {
    /** The form was pressed: an empty field is marked from now on, and its
     *  mark follows the typing. */
    pressed,
    /** It was pressed and a field is still to be fixed: the bar says so. */
    failed: pressed && !complete,
    /** Whether the press may go on. */
    admits(form: HTMLElement): boolean {
      // Marked before the first mark is looked for, which also opens the card
      // that holds the field.
      flushSync(() => setPressed(true));
      if (!complete) {
        goToField(form.querySelector<HTMLElement>('[aria-invalid="true"]'));
      }
      return complete;
    },
    /** Another source starts the form afresh. */
    reset: () => setPressed(false),
  };
}
