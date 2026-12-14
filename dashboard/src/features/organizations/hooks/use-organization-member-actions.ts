import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  ChangeOrganizationMemberRoleDocument,
  InviteOrganizationMembersDocument,
  RemoveOrganizationMemberDocument,
  RevokeOrganizationInviteDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { useKeyedOrganizationAction } from "@/features/organizations/hooks/use-organization-action";
import { organizationErrorMessage } from "@/features/organizations/lib/organization-errors";
import {
  ORGANIZATION_ROLE_LABEL_KEYS,
  type OrganizationRole,
} from "@/features/organizations/types";
import {
  readInviteAnswer,
  type InviteProblem,
  type InviteResult,
} from "@/features/team/lib/invite-outcome";

/** The member list and the pending invites, refetched where mounted. */
const MEMBER_QUERIES = {
  refetchQueries: ["OrganizationMembers", "OrganizationInvites"],
  awaitRefetchQueries: true,
};

export interface InviteOrganizationMemberResult {
  /** Invites every address with one org role (inviteOrganizationMembers). */
  invite: (emails: string[], role: OrganizationRole) => Promise<InviteResult>;
  busy: boolean;
  /** Why the last Send did not close the dialog, or null. */
  problem: InviteProblem | null;
  /** Clear `problem` (when the addresses or the role change). */
  clearProblem: () => void;
}

/**
 * An Owner invites people to the org itself, as Owner or Member (ADR115 D4),
 * several at once as on Render (w10/m1105). The answer reads by Render's rule
 * (`inviteOutcome`) in its org sentences: nothing sent says "already members
 * of your organization", else "already invited", else the server's own
 * sentences. A request-wide refusal is worded by `organizationErrorMessage`.
 */
export function useInviteOrganizationMember(
  organizationId: string,
): InviteOrganizationMemberResult {
  const { t } = useTranslations();
  // Only an invite that went out changes the pending list; a refused one
  // changes nothing.
  const [mutate, { loading }] = useMutation(InviteOrganizationMembersDocument, {
    refetchQueries: ({ data }) =>
      data?.inviteOrganizationMembers.success.length
        ? ["OrganizationInvites"]
        : [],
    awaitRefetchQueries: true,
  });
  const [problem, setProblem] = useState<InviteProblem | null>(null);
  const clearProblem = useCallback(() => setProblem(null), []);

  const invite = useCallback(
    async (emails: string[], role: OrganizationRole): Promise<InviteResult> => {
      setProblem(null);
      const failed = t("organizations.inviteFailed");
      try {
        const { data } = await mutate({
          variables: { organizationId, emails, role },
        });
        const read = readInviteAnswer(data?.inviteOrganizationMembers, {
          alreadyMemberCode: "ORGANIZATION_ALREADY_MEMBER",
          alreadyMembers: t("organizations.inviteAlreadyMembers"),
          alreadyInvited: t("organizations.inviteAlreadyInvited"),
          partial: (list) => t("organizations.invitePartial", { emails: list }),
          failed,
        });
        if (read.result === "sent")
          toast.success(t("organizations.inviteSent"));
        setProblem(read.problem);
        return read.result;
      } catch (err) {
        setProblem({
          at: "alert",
          lines: [organizationErrorMessage(err, t, failed)],
        });
        return "failed";
      }
    },
    [mutate, organizationId, t],
  );

  return { invite, busy: loading, problem, clearProblem };
}

export interface OrganizationMemberActionsResult {
  changeRole: (
    userId: string,
    identity: string,
    role: OrganizationRole,
  ) => Promise<boolean>;
  remove: (userId: string, identity: string) => Promise<boolean>;
  revokeInvite: (inviteId: string, email: string) => Promise<boolean>;
  /** The userId or invite id an action is in flight for, or null. */
  busy: string | null;
}

/**
 * An Owner's member controls: change someone's org role, remove them from the
 * org (and so from every org workspace), revoke a pending invite. Each refusal
 * is a toast in the user's words; ORGANIZATION_MEMBER_LAST_ADMIN names the
 * workspace through `workspaceName`.
 */
export function useOrganizationMemberActions(
  organizationId: string,
  workspaceName: (id: string) => string | undefined,
): OrganizationMemberActionsResult {
  const { t } = useTranslations();
  const [changeRoleMutation] = useMutation(
    ChangeOrganizationMemberRoleDocument,
    MEMBER_QUERIES,
  );
  const [removeMutation] = useMutation(
    RemoveOrganizationMemberDocument,
    MEMBER_QUERIES,
  );
  const [revokeMutation] = useMutation(
    RevokeOrganizationInviteDocument,
    MEMBER_QUERIES,
  );
  const { busy, run } = useKeyedOrganizationAction(workspaceName);

  const changeRole = useCallback(
    (userId: string, identity: string, role: OrganizationRole) =>
      run(
        userId,
        () =>
          changeRoleMutation({
            variables: { organizationId, userId, role },
          }),
        t("organizations.roleChanged", {
          identity,
          role: t(ORGANIZATION_ROLE_LABEL_KEYS[role]),
        }),
        t("organizations.roleChangeFailed"),
      ),
    [run, changeRoleMutation, organizationId, t],
  );

  const remove = useCallback(
    (userId: string, identity: string) =>
      run(
        userId,
        () => removeMutation({ variables: { organizationId, userId } }),
        t("organizations.removed", { identity }),
        t("organizations.removeFailed", { identity }),
      ),
    [run, removeMutation, organizationId, t],
  );

  const revokeInvite = useCallback(
    (inviteId: string, email: string) =>
      run(
        inviteId,
        () => revokeMutation({ variables: { organizationId, inviteId } }),
        t("organizations.inviteRevoked", { email }),
        t("organizations.revokeFailed"),
      ),
    [run, revokeMutation, organizationId, t],
  );

  return { changeRole, remove, revokeInvite, busy };
}
