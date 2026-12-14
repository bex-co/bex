import {
  compareText,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import { isValidEmail } from "@/common/lib/utils/email";
import type { InviteView, MemberView, Role } from "@/features/team/types";

// The Team table as Render's dashboard bundle builds it (`WorkspaceSettings-*`
// chunk, read 2026-12-14 for w10/m1107): members and pending invites in one
// list, by email, searched on the email, sortable by Member email or Role
// (Member email ascending first), in pages of 10, 25, 50 or 100 that start
// past ten rows. The lists are read whole, so this runs on the client, as
// Render's does.

/** One row of the Team table: an accepted member or a pending invite. */
export type TeamRow =
  | { kind: "member"; member: MemberView }
  | { kind: "invite"; invite: InviteView };

/** What a row's menu asks the Team page to do. */
export type TeamRowAction = "leave" | "remove" | "resend" | "cancel-invite";

/** The menu actions that end a membership or an invite, each confirmed in
 *  Render's dialog, and the name both the menu item and the dialog's button
 *  give it. */
export type RemovalAction = Exclude<TeamRowAction, "resend">;
export const REMOVAL_ACTION_KEYS: Record<RemovalAction, string> = {
  leave: "team.leaveAction",
  remove: "team.removeAction",
  "cancel-invite": "team.cancelInviteAction",
};

/** The row's menu, as Render's Team table decides it: the caller's own row
 *  may leave, an Admin removes another member and resends (bex's, w1/m33) or
 *  cancels an invite, and with one member no member row has a menu. */
export function rowActions(
  row: TeamRow,
  canManage: boolean,
  soleMember: boolean,
): TeamRowAction[] {
  if (row.kind === "invite") {
    return canManage ? ["resend", "cancel-invite"] : [];
  }
  if (soleMember) return [];
  if (row.member.isSelf) return ["leave"];
  return canManage ? ["remove"] : [];
}

export type TeamSortKey = "email" | "role";

export const DEFAULT_TEAM_SORT: SortState<TeamSortKey> = {
  key: "email",
  direction: "ascending",
};

/** Render's page sizes, 10 first; the bar shows past ten rows. */
export const TEAM_PAGE_SIZES = [10, 25, 50, 100] as const;

/** The name a row goes by: its email, or a member's usr- id when their
 *  email could not be looked up. */
export function rowIdentity(row: TeamRow): string {
  return row.kind === "member"
    ? row.member.email || row.member.userId
    : row.invite.email;
}

export function rowRole(row: TeamRow): Role {
  return row.kind === "member" ? row.member.role : row.invite.role;
}

export function rowKey(row: TeamRow): string {
  return row.kind === "member"
    ? `member:${row.member.userId}`
    : `invite:${row.invite.id}`;
}

/** Members and invites in one list, by email, as Render merges them. */
export function teamRows(
  members: readonly MemberView[],
  invites: readonly InviteView[],
): TeamRow[] {
  const rows: TeamRow[] = [
    ...members.map((member) => ({ kind: "member" as const, member })),
    ...invites.map((invite) => ({ kind: "invite" as const, invite })),
  ];
  return rows.sort((a, b) => compareText(rowIdentity(a), rowIdentity(b)));
}

/** The rows whose email holds the search, any case; a member also matches
 *  on their usr- id. Every row for an empty search. */
export function searchTeamRows(
  rows: readonly TeamRow[],
  query: string,
): readonly TeamRow[] {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return rows;
  return rows.filter((row) =>
    (row.kind === "member"
      ? [row.member.email, row.member.userId]
      : [row.invite.email]
    ).some((value) => value.toLocaleLowerCase().includes(needle)),
  );
}

/**
 * The rows in the order the sort asks: Member email by the email, Role by the
 * role's name as the page shows it (`roleLabel`), as Render sorts its Role
 * column by label. Ties keep email order whichever the direction, as Render's
 * stable sort over its email-ordered list does.
 */
export function sortTeamRows(
  rows: readonly TeamRow[],
  sort: SortState<TeamSortKey>,
  roleLabel: (role: Role) => string,
): TeamRow[] {
  const value = (row: TeamRow) =>
    sort.key === "email" ? rowIdentity(row) : roleLabel(rowRole(row));
  return [...rows].sort((a, b) => {
    const diff = compareText(value(a), value(b));
    if (diff !== 0) return sort.direction === "ascending" ? diff : -diff;
    return compareText(rowIdentity(a), rowIdentity(b));
  });
}

/** Render's `Invite <email>` shortcut: a search that is a whole address. */
export function invitableSearch(query: string): string | null {
  const email = query.trim();
  return isValidEmail(email) ? email : null;
}
