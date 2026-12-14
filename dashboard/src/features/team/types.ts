// bex-native projections of bex-api's workspace membership surface
// (backend/internal/members — w4/m12; docs/ADR012-auth.md role matrix). Roles are
// Render's UPPERCASE enum on the wire; the ladder order matches the FGA model.

export const ROLES = [
  "VIEWER",
  "CONTRIBUTOR",
  "DEVELOPER",
  "ADMIN",
  "BILLING",
] as const;

export type Role = (typeof ROLES)[number];

/** An accepted member. `userId` is the usr- id: the key of a role change or a
 *  removal and of the row (w9/m1016), as Render's `userId`. `email` is the
 *  resolved identity email (w6/m10) and may be empty when the identity
 *  provider is unwired or the lookup misses.
 *  `mfaEnabled` mirrors Render's per-member otpEnabled (w1/m33) — honest-false
 *  on a lookup miss, like email. */
export interface MemberView {
  userId: string;
  email: string;
  role: Role;
  createdAt: string | null;
  mfaEnabled: boolean;
  /** False when Kratos lookup misses; true when resolved or identity reader is unwired (w4/070). */
  identityResolved: boolean;
  /** True on the caller's own row — the server refuses self-removal
   *  (CANNOT_REMOVE_SELF), and the Team page words your own role change as
   *  Render does (w10/m1106). Server-derived so the UI never has to match
   *  subjects against session data itself. */
  isSelf: boolean;
  /** The member's uploaded avatar (w1/m648); null or absent when they show
   *  their Gravatar or monogram. */
  avatarURL?: string | null;
}

/** A pending (unaccepted) invite — Render's pendingInvites shape. */
export interface InviteView {
  id: string;
  email: string;
  role: Role;
  expiresAt: string | null;
}

/** Seat consumption — Render's owner.usage.users {used, limit} (w1/m33).
 *  `used` counts accepted members plus outstanding invites (the same formula
 *  the server's invite cap enforces); `limit` 0 means unlimited.
 *  `assignableRoles` is the roles the workspace's plan lets an invite or a
 *  role change give, in the ladder's order (w10/m1107): both role pickers
 *  offer these and no other, as Render's pickers follow the plan. */
export interface SeatUsage {
  used: number;
  limit: number;
  assignableRoles: readonly Role[];
}

/** Whether a string from the wire is one of the five roles. */
export function isRole(value: unknown): value is Role {
  return (ROLES as readonly unknown[]).includes(value);
}
