import { useState } from "react";
import { addEmails, isValidEmail, splitEmails } from "@/common/lib/utils/email";

/**
 * The address field of an invite dialog (w10/m1105): the chips, the text typed
 * after them, and whether Send found no address. `onEdit` runs on every change
 * (the dialog clears its last problem).
 */
export function useInviteAddresses(onEdit: () => void) {
  const [emails, setEmails] = useState<string[]>([]);
  const [draft, setDraft] = useState("");
  const [missing, setMissing] = useState(false);

  function edited() {
    setMissing(false);
    onEdit();
  }

  return {
    emails,
    draft,
    missing,
    malformed: emails.some((email) => !isValidEmail(email)),
    onEmailsChange(next: string[]) {
      setEmails(next);
      edited();
    },
    onDraftChange(next: string) {
      setDraft(next);
      edited();
    },
    /** The addresses to send, the typed text included, or null when there
     *  is none or one is malformed (the field then says why). */
    take(): string[] | null {
      const all = addEmails(emails, splitEmails(draft));
      setEmails(all);
      setDraft("");
      if (all.length === 0) {
        setMissing(true);
        return null;
      }
      return all.some((email) => !isValidEmail(email)) ? null : all;
    },
    reset() {
      setEmails([]);
      setDraft("");
      edited();
    },
    /** Starts the field with `addresses` as chips (Render's `Invite <email>`
     *  from the Team search, w10/m1107). */
    seed(addresses: readonly string[]) {
      setEmails([...addresses]);
      setDraft("");
      edited();
    },
  };
}
