import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { LeaveWorkspaceDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

export interface UseLeaveWorkspaceResult {
  /** Leaves the workspace and, on success, lands the caller in one they kept:
   *  null once left, else the reason to show. A refusal moves nothing. */
  leave: () => Promise<string | null>;
  busy: boolean;
}

/**
 * Wires Leave workspace on the caller's own Team row (w5/m102, w10/m1107) to
 * bex-api's `leaveWorkspace`. The mutation carries no subject: the server acts
 * on the calling identity, so there is no argument this hook could get wrong.
 * The last admin's refusal comes back coded; the Team page shows Render's
 * last-Admin dialog first, so reaching it here means the membership changed
 * under the open page, and Render's Leave dialog shows the reason in place.
 *
 * On success Render's "You have left <workspace>." toast, and the caller lands
 * in a workspace they still belong to, chosen from the PRE-leave list (the
 * left workspace is already gone from anything a refetch would return):
 * selecting from a list that has not caught up yet is what blanks the
 * switcher. With none left, the overview is still the destination, since
 * onboarding mints a personal workspace on the next authenticated request.
 */
export function useLeaveWorkspace(
  workspaceId: string,
): UseLeaveWorkspaceResult {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { workspaces, setCurrentWorkspaceId, refetch } = useWorkspace();
  const [leaveMut] = useMutation(LeaveWorkspaceDocument);
  const [busy, setBusy] = useState(false);

  const leave = useCallback(async () => {
    if (!workspaceId || busy) return null;
    const left = workspaces.find((w) => w.id === workspaceId);
    const fallback = workspaces.find((w) => w.id !== workspaceId);
    setBusy(true);
    try {
      await leaveMut({ variables: { workspaceId } });
    } catch (e) {
      return mutationErrorMessage(e, t("team.leaveError"));
    } finally {
      setBusy(false);
    }
    toast.success(t("team.leaveSuccess", { workspace: left?.name ?? "" }));
    void refetch();
    if (fallback) setCurrentWorkspaceId(fallback.id);
    void navigate({ to: "/", replace: true });
    return null;
  }, [
    leaveMut,
    workspaceId,
    busy,
    workspaces,
    setCurrentWorkspaceId,
    refetch,
    navigate,
    t,
  ]);

  return { leave, busy };
}
