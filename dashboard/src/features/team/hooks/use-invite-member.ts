import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { InviteWorkspaceMembersDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  isPaymentRequiredError,
  mutationErrorMessage,
  planLimitExtensions,
} from "@/common/lib/graphql-error";
import {
  readInviteAnswer,
  type InviteProblem,
  type InviteResult,
} from "@/features/team/lib/invite-outcome";
import type { Role } from "@/features/team/types";

export interface UseInviteMemberResult {
  /** Invites every address with one role (inviteWorkspaceMembers). */
  invite: (emails: string[], role: Role) => Promise<InviteResult>;
  busy: boolean;
  /** Why the last Send did not close the dialog, or null. */
  problem: InviteProblem | null;
  /** Clear `problem` (when the addresses or the role change). */
  clearProblem: () => void;
}

/** Render's "needs payment info": no payment method on a paid plan, or
 *  billing enforcement holding the workspace. */
function needsPaymentInfo(err: unknown): boolean {
  return (
    isPaymentRequiredError(err) || hasGraphQLErrorCode(err, "BILLING_ENFORCED")
  );
}

/**
 * Wires the invite dialog to bex-api's `inviteWorkspaceMembers` (w10/m1105),
 * Render's inviteUsersToTeam, and reads its answer by Render's rule
 * (`inviteOutcome`): all sent (a pending invite counts) is a toast; a partial
 * send names the addresses not invited; nothing sent says why, Render's
 * "already part of the workspace" first, then the server's sentences.
 *
 * A request-wide refusal is a GraphQL error. Its PLAN_LIMIT code (never its
 * English) picks the plan wall's sentence: the seat cap (limit > 0) in
 * Render's words, a role the plan does not offer (limit 0) with the plan's
 * name. A workspace that needs payment info (no payment method on a paid plan,
 * or billing enforcement) gets Render's sentence under the addresses, where
 * Render puts it (w10/071). Another refusal shows its own reason inline.
 */
export function useInviteMember(workspaceId: string): UseInviteMemberResult {
  const { t } = useTranslations();
  const [mutate, { loading }] = useMutation(InviteWorkspaceMembersDocument);
  const [problem, setProblem] = useState<InviteProblem | null>(null);
  const clearProblem = useCallback(() => setProblem(null), []);

  const invite = useCallback(
    async (emails: string[], role: Role): Promise<InviteResult> => {
      setProblem(null);
      const failed = t("team.inviteFailed");
      try {
        const { data } = await mutate({
          variables: { workspaceId, emails, role },
        });
        const read = readInviteAnswer(data?.inviteWorkspaceMembers, {
          alreadyMemberCode: "MEMBER_ALREADY_EXISTS",
          alreadyMembers: t("team.inviteAlreadyMembers"),
          partial: (list) => t("team.invitePartial", { emails: list }),
          failed,
        });
        if (read.result === "sent") toast.success(t("team.inviteSent"));
        setProblem(read.problem);
        return read.result;
      } catch (err) {
        const params = planLimitExtensions(err);
        setProblem(
          params
            ? {
                at: "plan",
                message:
                  params.limit > 0
                    ? t("team.inviteSeatLimit")
                    : t("team.inviteErrorPlanLimitRole", { plan: params.plan }),
              }
            : needsPaymentInfo(err)
              ? { at: "field", message: t("team.invitePaymentInfo") }
              : { at: "alert", lines: [mutationErrorMessage(err, failed)] },
        );
        return "failed";
      }
    },
    [mutate, workspaceId, t],
  );

  return { invite, busy: loading, problem, clearProblem };
}
