// A deliberately permissive address check for form gating: it rejects what is
// obviously not an address (no `@`, no domain dot, whitespace) without trying to
// out-parse RFC 5322 — the server stays authoritative, so a false NEGATIVE here
// would block a legitimate address for no reason, while a false positive merely
// costs the round trip that already existed. Mirrors the shape Go's
// mail.ParseAddress accepts for a bare address (bex-api's invite verb).
const PLAIN_ADDRESS = /^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$/;

/** Whether value is plausibly an email address (form gating, not validation). */
export function isValidEmail(value: string): boolean {
  return PLAIN_ADDRESS.test(value.trim());
}

/** Render's invite field splits on commas and whitespace, typed or pasted. */
export const EMAIL_SEPARATORS = /[\s,]+/;

/** The addresses in typed or pasted text, split on commas and whitespace. */
export function splitEmails(text: string): string[] {
  return text.split(EMAIL_SEPARATORS).filter(Boolean);
}

/**
 * `emails` with each of `added` appended, less any address already there
 * (case-insensitively, as the server folds them): a repeat would be one
 * address counted twice against the seats.
 */
export function addEmails(
  emails: readonly string[],
  added: readonly string[],
): string[] {
  const seen = new Set(emails.map((email) => email.toLowerCase()));
  const next = [...emails];
  for (const email of added) {
    const key = email.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    next.push(email);
  }
  return next;
}
