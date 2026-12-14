import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  RemoveWorkspaceMemberDocument,
  RevokeWorkspaceInviteDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import type { InviteView, MemberView } from "@/features/team/types";

export interface UseRemoveMemberResult {
  /** Removes an accepted member: null once removed, else the reason to show. */
  removeMember: (member: MemberView) => Promise<string | null>;
  /** Cancels a pending invite: null once cancelled, else the reason to show. */
  revokeInvite: (invite: InviteView) => Promise<string | null>;
  /** The userId/invite currently being removed, or null. */
  removing: string | null;
}

/**
 * Wires the Team page's Remove team member and Cancel invite to bex-api
 * (`removeWorkspaceMember`, `revokeWorkspaceInvite`), with Render's toasts on
 * success ("<email> has been removed from <workspace>.", "The invite for
 * <email> to join <workspace> has been canceled.", w10/m1107). A failure is
 * returned for Render's dialog to show in place, the server's reason when it
 * gives one, else Render's apology. Removing the last admin is refused
 * server-side (`LAST_ADMIN`). No optimistic update: a failed remove leaves the
 * row.
 */
export function useRemoveMember(
  workspaceId: string,
  workspaceName = "",
): UseRemoveMemberResult {
  const { t } = useTranslations();
  const [removeMut] = useMutation(RemoveWorkspaceMemberDocument);
  const [revokeMut] = useMutation(RevokeWorkspaceInviteDocument);
  const [removing, setRemoving] = useState<string | null>(null);

  const removeMember = useCallback(
    async (member: MemberView) => {
      setRemoving(member.userId);
      try {
        await removeMut({ variables: { workspaceId, userId: member.userId } });
        toast.success(
          t("team.removeSuccess", {
            identity: member.email || member.userId,
            workspace: workspaceName,
          }),
        );
        return null;
      } catch (e) {
        return hasGraphQLErrorCode(e, "LAST_ADMIN")
          ? t("team.lastAdminError")
          : mutationErrorMessage(e, t("team.removeError"));
      } finally {
        setRemoving(null);
      }
    },
    [removeMut, workspaceId, workspaceName, t],
  );

  const revokeInvite = useCallback(
    async (invite: InviteView) => {
      setRemoving(invite.id);
      try {
        await revokeMut({ variables: { workspaceId, inviteId: invite.id } });
        toast.success(
          t("team.cancelInviteSuccess", {
            email: invite.email,
            workspace: workspaceName,
          }),
        );
        return null;
      } catch (err) {
        return mutationErrorMessage(err, t("team.cancelInviteError"));
      } finally {
        setRemoving(null);
      }
    },
    [revokeMut, workspaceId, workspaceName, t],
  );

  return { removeMember, revokeInvite, removing };
}
