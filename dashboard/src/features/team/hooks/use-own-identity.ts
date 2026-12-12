import { useViewerEmail } from "@/common/hooks/use-viewer-email";

// Placeholder text with the shapes a member row renders: an email and a usr-
// id (`usr-` and 20 characters), laid out invisibly before the list lands. The
// session carries only the Kratos identity id, which a row no longer prints, so
// the id line is always the placeholder.
const PLACEHOLDER_EMAIL = "member@example.com";
export const PLACEHOLDER_USER_ID = "usr-00000000000000000000";

/**
 * The caller's own member row text: the email the row names them by (from the
 * session) and a usr- id placeholder for the line a workspace row prints below
 * it. The Team frame (w7/095) and the org Members frame (w1/185) lay them out
 * invisibly, so the caller's row wraps at phone width as the ready one does; a
 * longer email wraps where the placeholder fits on one line.
 */
export function useOwnIdentity(): { email: string; userId: string } {
  const email = useViewerEmail();
  return { email: email || PLACEHOLDER_EMAIL, userId: PLACEHOLDER_USER_ID };
}
