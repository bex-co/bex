import { useRootContext } from "@/common/hooks/use-root-context";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";

// Placeholder text with the shapes a member row renders: an email and a Kratos
// identity id, laid out only without a session.
const PLACEHOLDER_EMAIL = "member@example.com";
const PLACEHOLDER_SUBJECT = "00000000-0000-0000-0000-000000000000";

/**
 * The caller's own member row text from the session: the email the row names
 * them by and the identity id a workspace row prints below it (their member
 * `subject`). The Team frame (w7/095) and the org Members frame (w1/185) lay
 * them out invisibly, so the caller's row wraps at phone width as the ready
 * one does; a longer email wraps where the placeholder fits on one line.
 */
export function useOwnIdentity(): { email: string; subject: string } {
  const email = useViewerEmail();
  const subject = useRootContext().session?.identity?.id;
  return {
    email: email || PLACEHOLDER_EMAIL,
    subject: subject || PLACEHOLDER_SUBJECT,
  };
}
