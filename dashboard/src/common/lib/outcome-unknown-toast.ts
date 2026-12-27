import { isValidElement } from "react";
import { toast, type ToastT } from "sonner";
import type { OryToastProps } from "@ory/elements-react";
import { outcomeUnknownMessage } from "@/common/lib/graphql-error";
import { SUBMIT_UNANSWERED_MESSAGE_ID } from "@/common/lib/ory/submit-unanswered";

/**
 * "Couldn't confirm this change" asks the person to refresh the page and check
 * before trying again, which sonner's 4 seconds are too short to read. So it
 * stays until it is dismissed, as Render's own failures do, or until a later
 * answer: it names no change, so beside "Settings updated" it would seem to be
 * about that one.
 *
 * Every surface raises it with its own `toast` call, and Ory's settings card
 * with this app's `OryToast`. `<AppToaster />` shows them all, so the rule is
 * applied there, to the toasts that say these words.
 */

/** Render's warnings and failures stay until dismissed (`autoDismiss: false`). */
export const UNTIL_DISMISSED = {
  duration: Infinity,
  closeButton: true,
} as const;

function saysOutcomeUnknown({ title, description, jsx }: ToastT): boolean {
  if (isValidElement<Partial<OryToastProps>>(jsx)) {
    return jsx.props.message?.id === SUBMIT_UNANSWERED_MESSAGE_ID;
  }
  const words = outcomeUnknownMessage();
  return title === words || description === words;
}

/** Whether a toast tells how a change went; Ory's (`jsx`) always do. */
function isAnswer({ type, jsx }: ToastT): boolean {
  return (
    Boolean(jsx) || type === "success" || type === "error" || type === "warning"
  );
}

/** Raised again under its id, a toast keeps what the call leaves out. */
function keepUntilDismissed({ id, type, title, jsx }: ToastT): void {
  const options = { id, ...UNTIL_DISMISSED };
  if (isValidElement(jsx)) toast.custom(() => jsx, options);
  else if (type === "warning") toast.warning(title, options);
  else toast.error(title, options);
}

/** Applies the rule above to the toasts on the page, newest first. */
export function settleOutcomeUnknown(toasts: readonly ToastT[]): void {
  let answeredSince = false;
  for (const item of toasts) {
    if (saysOutcomeUnknown(item)) {
      if (answeredSince) toast.dismiss(item.id);
      else if (item.duration !== Infinity) keepUntilDismissed(item);
    }
    answeredSince ||= isAnswer(item);
  }
}

/** For an answer that raises no toast: a dialog closes, a field says why not. */
export function dismissOutcomeUnknown(): void {
  for (const item of toast.getToasts()) {
    if (!("dismiss" in item) && saysOutcomeUnknown(item)) {
      toast.dismiss(item.id);
    }
  }
}
