import {
  compareText,
  type SortState,
} from "@/features/projects/lib/resource-sort";

// The org Members tab's table as Render's Members page builds it (`Members-*`
// chunk, read 2026-12-14 for w10/075): Member email and Workspaces (how many
// of the org's workspaces the member is in), sortable, Member email ascending
// first, under a "Search members" field on the email. The list is read whole,
// so this runs on the client, as Render's does.

export type MemberSortKey = "email" | "workspaces";

export const DEFAULT_MEMBER_SORT: SortState<MemberSortKey> = {
  key: "email",
  direction: "ascending",
};

interface SortableMember {
  email: string | null;
  userId: string;
  workspaces: readonly string[];
}

/** The name a member goes by: their email, or their usr- id when it could
 *  not be looked up. */
export function memberIdentity(member: {
  email: string | null;
  userId: string;
}): string {
  return member.email || member.userId;
}

/** The members whose name holds the search, any case; everyone for an empty
 *  search. */
export function searchMembers<M extends SortableMember>(
  members: readonly M[],
  query: string,
): readonly M[] {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return members;
  return members.filter((member) =>
    memberIdentity(member).toLocaleLowerCase().includes(needle),
  );
}

/** The members in the sort's order: by name, or by how many workspaces each
 *  is in; ties by name whichever the direction. */
export function sortMembers<M extends SortableMember>(
  members: readonly M[],
  sort: SortState<MemberSortKey>,
): M[] {
  const sign = sort.direction === "ascending" ? 1 : -1;
  return [...members].sort((a, b) => {
    const diff =
      sort.key === "email"
        ? compareText(memberIdentity(a), memberIdentity(b))
        : a.workspaces.length - b.workspaces.length;
    return diff !== 0
      ? sign * diff
      : compareText(memberIdentity(a), memberIdentity(b));
  });
}
