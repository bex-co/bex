import { useEffect, useRef, type FormEvent } from "react";
import { useOryFormBusy } from "@ory/elements-react";
import { focusRefusedField } from "@/common/lib/focus-refused-field";

const KEY = "bex.settings-save";

/** The field or button of a section that a Save was sent from. */
type Sender = {
  section: string;
  name: string;
  /** A button's value, which tells two of one name apart. */
  value?: string;
};

const FIELD = 'input:not([type="hidden"], [readonly])';

function keepSender(sender: Sender) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(sender));
  } catch {
    // Without storage the focus stays where the browser puts it.
  }
}

function keptSender(section: string): Sender | null {
  try {
    const kept = JSON.parse(
      sessionStorage.getItem(KEY) ?? "null",
    ) as Sender | null;
    return kept?.section === section ? kept : null;
  } catch {
    return null;
  }
}

/** The field Enter was pressed in, else the button; a section's own Save
 *  button (`method`) stands for its field, the first that can be typed in: the
 *  authenticator's secret, shown above its code, is always disabled. */
function senderOf(event: FormEvent<HTMLFormElement>, section: string) {
  const form = event.currentTarget;
  const button = (event.nativeEvent as SubmitEvent)
    .submitter as HTMLButtonElement | null;
  const field =
    form.querySelector<HTMLInputElement>("input:focus") ??
    (button?.name === "method"
      ? form.querySelector<HTMLInputElement>(`${FIELD}:enabled`)
      : null);
  if (field) return { section, name: field.name };
  return button && { section, name: button.name, value: button.value };
}

/**
 * Puts the keyboard back in an Account Settings section when its Save is
 * answered (w28-routine/011). Ory disables the fields while one runs, and a
 * browser takes the focus from a disabled field. A Save that worked loads the
 * page again as well, so what it was sent from is kept in the tab.
 *
 * The focus goes to the refused field, else to what the Save was sent from.
 * When that is gone, as the button of an account just disconnected, it goes to
 * the section's heading, not to the button now in that place, which the next
 * Enter would press.
 */
export function useFocusAfterSave(section: string) {
  const busy = useOryFormBusy();
  const ref = useRef<HTMLFormElement>(null);
  const submitted = useRef<Sender>(null);
  const focusedAtSubmit = useRef<Element>(null);

  // After every render: Ory enables some buttons one render after the answer.
  useEffect(() => {
    if (busy === "submitting" && submitted.current) {
      keepSender(submitted.current);
      submitted.current = null;
    }
    const form = ref.current;
    const kept = busy ? null : keptSender(section);
    if (!form || !kept) return;

    const controls = form.querySelectorAll<
      HTMLInputElement | HTMLButtonElement
    >("input, button");
    const sender = [...controls].find(
      ({ name, value }) =>
        name === kept.name && value === (kept.value ?? value),
    );
    if (sender?.disabled) return;
    sessionStorage.removeItem(KEY);

    const heading = form.querySelector("h3");
    if (heading) heading.tabIndex = -1;
    focusRefusedField(
      form.querySelector<HTMLElement>(`${FIELD}[aria-invalid="true"]`) ??
        sender ??
        heading,
      focusedAtSubmit.current,
    );
  });

  return {
    ref,
    noteSubmit(event: FormEvent<HTMLFormElement>) {
      submitted.current = senderOf(event, section);
      focusedAtSubmit.current = document.activeElement;
    },
  };
}
