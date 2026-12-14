import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { ChangeWorkspaceMemberRoleDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { bumpAccessGeneration } from "@/features/capabilities/lib/access-generation";
import type { MemberView, Role } from "@/features/team/types";

export interface UseChangeRoleResult {
  /** Fires changeWorkspaceMemberRole; resolves true on success. */
  changeRole: (member: MemberView, role: Role) => Promise<boolean>;
  /** The userId currently being changed, or null (disables that row's control). */
  changing: string | null;
}

/**
 * Wires a member row's role select to bex-api's `changeWorkspaceMemberRole`,
 * with Render's toasts: "Your role is now updated to developer." for your own
 * row, "<email> now has a developer role in <workspace>." for another's.
 *
 * Your own change moves what you may do, so it bumps the access generation:
 * the capability gates re-check the workspace at once (w10/m1106) instead of
 * acting on the old role until their next poll.
 *
 * The last-admin refusal is enforced server-side; the Team page asks Render's
 * last-admin dialog first, so LAST_ADMIN here means another Admin stepped
 * down while the page was open.
 */
export function useChangeRole(
  workspaceId: string,
  workspaceName = "",
): UseChangeRoleResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(ChangeWorkspaceMemberRoleDocument);
  const [changing, setChanging] = useState<string | null>(null);

  const changeRole = useCallback(
    async (member: MemberView, role: Role) => {
      setChanging(member.userId);
      try {
        await mutate({
          variables: { workspaceId, userId: member.userId, role },
        });
        if (member.isSelf) bumpAccessGeneration();
        toast.success(
          member.isSelf
            ? t("team.roleChangedSelf", { role: t(`team.roleLower.${role}`) })
            : t("team.roleChangedMember", {
                identity: member.email || member.userId,
                role: t(`team.roleWithArticle.${role}`),
                workspace: workspaceName,
              }),
        );
        return true;
      } catch (e) {
        toast.error(
          hasGraphQLErrorCode(e, "LAST_ADMIN")
            ? t("team.lastAdminError")
            : mutationErrorMessage(
                e,
                t(
                  member.isSelf
                    ? "team.roleChangeErrorSelf"
                    : "team.roleChangeErrorMember",
                ),
              ),
        );
        return false;
      } finally {
        setChanging(null);
      }
    },
    [mutate, workspaceId, workspaceName, t],
  );

  return { changeRole, changing };
}
