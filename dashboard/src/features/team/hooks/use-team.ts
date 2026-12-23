import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { isTransientReadError } from "@/common/lib/resource-read-state";
import { useKeptAnswer, useLastAnswer } from "@/common/hooks/use-last-answer";
import {
  WorkspaceMembersDocument,
  WorkspaceInvitesDocument,
  type WorkspaceMembersQuery,
  type WorkspaceInvitesQuery,
} from "@/graphql/definitions";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import {
  workspaceReadPolicy,
  type PrimedOption,
} from "@/common/lib/fetch-policy";
import {
  isRole,
  type MemberView,
  type InviteView,
  type Role,
  type SeatUsage,
} from "@/features/team/types";

function toMembers(
  raw: WorkspaceMembersQuery["workspaceMembers"] | undefined,
): MemberView[] {
  return (raw ?? [])
    .filter((m): m is NonNullable<typeof m> => !!m?.userId)
    .map((m) => ({
      userId: m.userId as string,
      email: m.email ?? "",
      role: (m.role as Role) ?? "VIEWER",
      createdAt: m.createdAt,
      mfaEnabled: m.mfaEnabled ?? false,
      identityResolved: m.identityResolved ?? true,
      isSelf: m.isSelf ?? false,
      avatarURL: m.avatarDownload?.url ?? null,
    }));
}

function toInvites(
  raw: WorkspaceInvitesQuery["workspaceInvites"] | undefined,
): InviteView[] {
  return (raw ?? [])
    .filter((i): i is NonNullable<typeof i> => !!i?.id)
    .map((i) => ({
      id: i.id as string,
      email: i.email ?? "",
      role: (i.role as Role) ?? "VIEWER",
      expiresAt: i.expiresAt,
    }));
}

/** The roles Render's pickers offer on a plan they do not know (its
 *  member-roles chunk's default), offered here until the plan's own list
 *  arrives with the seats. */
const UNKNOWN_PLAN_ROLES: readonly Role[] = ["DEVELOPER", "ADMIN"];

const NO_MEMBERS: MemberView[] = [];

export interface UseTeamResult {
  members: MemberView[];
  invites: InviteView[];
  /** Seat consumption (w1/m33) — null until the query resolves. */
  seats: SeatUsage | null;
  /** The roles the plan lets an invite or a role change give (w10/m1107). */
  assignableRoles: readonly Role[];
  loading: boolean;
  error: Error | undefined;
  /** Whether the caller may manage members (invites query succeeds only for
   *  admins, so a forbidden invites read is the signal the caller is read-only). */
  canManage: boolean;
  refetch: () => Promise<unknown>;
}

/**
 * Reads a workspace's members and pending invites from bex-api. The members
 * query is viewer-and-up; the invites query is admin-only, so its authorization
 * error (surfaced, not thrown, via `errorPolicy: "all"`) is how the UI learns
 * the caller can only view — it hides the invite/role/remove controls.
 *
 * `primed` on Workspace Settings, whose loader reads the members (w36/m1149):
 * every role may read them. It never reads the invites, which only admins may.
 */
export function useTeam(
  workspaceId: string | null,
  { primed = false }: PrimedOption = {},
): UseTeamResult {
  const skip = !workspaceId;
  const variables = { workspaceId: workspaceId ?? "" };

  const membersQ = useQuery(WorkspaceMembersDocument, {
    variables,
    skip,
    ...workspaceReadPolicy(primed),
    errorPolicy: "all",
    pollInterval: RESOURCE_POLL_INTERVAL_MS,
    skipPollAttempt: skipPollWhenHidden,
  });
  const invitesQ = useKeptAnswer(
    useQuery(WorkspaceInvitesDocument, {
      variables,
      skip,
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const read = useMemo(
    () => toMembers(membersQ.data?.workspaceMembers),
    [membersQ.data],
  );
  // "all", so a seat count that cannot be read leaves the members: their last
  // answer is kept here (w39/m1), and a refusal empties it.
  const refused =
    membersQ.error !== undefined && !isTransientReadError(membersQ.error);
  const members =
    useLastAnswer(
      workspaceId ?? "",
      membersQ.data?.workspaceMembers || refused ? read : null,
    ) ?? NO_MEMBERS;
  const invites = useMemo(
    () => toInvites(invitesQ.data?.workspaceInvites),
    [invitesQ.data],
  );
  // Seat usage rides the members document (one request, both viewer-and-up).
  const rawSeats = membersQ.data?.workspaceSeatUsage;
  const seats = useMemo<SeatUsage | null>(
    () =>
      rawSeats && typeof rawSeats.used === "number"
        ? {
            used: rawSeats.used,
            limit: rawSeats.limit ?? 0,
            assignableRoles: (rawSeats.assignableRoles ?? []).filter(isRole),
          }
        : null,
    [rawSeats],
  );

  const canManage = (!invitesQ.error || invitesQ.stale) && !skip;

  async function refetch() {
    await Promise.all([membersQ.refetch(), invitesQ.refetch()]);
  }

  return {
    members,
    invites,
    seats,
    assignableRoles: seats?.assignableRoles.length
      ? seats.assignableRoles
      : UNKNOWN_PLAN_ROLES,
    // A skipped query reports loading:false, so an unresolved workspace would
    // otherwise read as "loaded, zero members" and flash the empty state.
    loading: skip || membersQ.loading,
    error: membersQ.error,
    canManage,
    refetch,
  };
}
