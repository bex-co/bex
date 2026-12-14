import type { MemberView, Role } from "@/features/team/types";

/** bex's members docs, where a role's access is listed. Render's role dialog
 *  links its role to its own Team Members docs. */
export const MEMBER_ROLES_DOCS_URL =
  "https://bex.co/docs/platform/members#roles-and-plan-limits";

/**
 * What choosing `role` in a member's role select does first, as Render's
 * Team page decides it (its WorkspaceSettings bundle's role state machine,
 * read 2026-12-14 for w10/m1106):
 *
 * - `"last-admin"`: the member is the workspace's only Admin, so the change
 *   would leave none. Render shows "Workspaces must have at least one admin"
 *   instead of changing anything (`isLastAdmin`).
 * - `"apply"`: another member to a role below Admin, applied at once
 *   (`isSafeRoleUpdate`).
 * - `"confirm"`: your own row, or a promotion to Admin, asks first.
 *
 * Pure, so the rule is testable without the dialogs.
 */
export type RoleChangeStep = "last-admin" | "apply" | "confirm";

export function roleChangeStep(
  member: MemberView,
  role: Role,
  admins: number,
): RoleChangeStep {
  if (isLastAdmin(member, admins)) return "last-admin";
  if (!member.isSelf && role !== "ADMIN") return "apply";
  return "confirm";
}

/**
 * Whether `member` is the workspace's only Admin, so stepping down, leaving
 * or being removed would leave it with none: Render's `isLastAdmin`, which
 * opens "Workspaces must have at least one admin" instead of the role or
 * Leave dialog (w10/m1106, w10/m1107). The server refuses the same
 * (`LAST_ADMIN`); this only asks first.
 */
export function isLastAdmin(member: MemberView, admins: number): boolean {
  return member.role === "ADMIN" && admins <= 1;
}
