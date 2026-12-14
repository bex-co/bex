import {
  compareNullable,
  compareText,
  parseTimestamp,
  type SortState,
} from "@/features/projects/lib/resource-sort";

// The org Pending invites table's order, as Render's Members page sorts it
// (`Members-*` chunk, read 2026-12-14 for w10/m1108): by email first, or by
// Invite expiry, either way round.

export type InviteSortKey = "email" | "expiry";

export const DEFAULT_INVITE_SORT: SortState<InviteSortKey> = {
  key: "email",
  direction: "ascending",
};

/** The invites in the sort's order: an invite with no expiry last whichever
 *  the direction, as Render's DataTable puts a missing value, and ties by
 *  email. */
export function sortInvites<
  I extends { email: string; expiresAt?: string | null },
>(invites: readonly I[], sort: SortState<InviteSortKey>): I[] {
  return [...invites].sort((a, b) => {
    const diff =
      sort.key === "email"
        ? (sort.direction === "ascending" ? 1 : -1) *
          compareText(a.email, b.email)
        : compareNullable(
            parseTimestamp(a.expiresAt),
            parseTimestamp(b.expiresAt),
            sort.direction,
            (x, y) => x - y,
          );
    return diff !== 0 ? diff : compareText(a.email, b.email);
  });
}
