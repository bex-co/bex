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
  /** Invites every address as a Member (inviteOrganizationMembers). */
  invite: (emails: string[]) => Promise<InviteResult>;
  busy: boolean;
  /** Why the last Send did not close the dialog, or null. */
  problem: InviteProblem | null;
  /** Clear `problem` (when the addresses change). */
  clearProblem: () => void;
}

/**
 * An Owner invites people to the org itself (ADR115 D4), several at once and
 * with no role, as on Render: each joins as a Member, and an Owner promotes
 * them afterwards (w10/m1105, w10/072). The answer reads by Render's rule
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
    async (emails: string[]): Promise<InviteResult> => {
      setProblem(null);
      const failed = t("organizations.inviteFailed");
      try {
        const { data } = await mutate({
          variables: { organizationId, emails },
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

/**
 * A row menu's change of someone's org role: Render's Promote to owner and
 * Demote from owner (its `updateMemberRole` actions, which make an Owner or a
 * Member), and bex's own Make guest and Make member (Render's Guests come
 * from its identity provider, which bex has not).
 */
export type OrganizationRoleChange = "promote" | "demote" | "guest" | "member";

/** Each change's role, and the keys of its toast and its failure. */
const ROLE_CHANGES: Record<
  OrganizationRoleChange,
  { role: OrganizationRole; success: string; failure: string }
> = {
  promote: {
    role: "OWNER",
    success: "organizations.promoted",
    failure: "organizations.promoteFailed",
  },
  demote: {
    role: "MEMBER",
    success: "organizations.demoted",
    failure: "organizations.demoteFailed",
  },
  guest: {
    role: "GUEST",
    success: "organizations.roleChanged",
    failure: "organizations.roleChangeFailed",
  },
  member: {
    role: "MEMBER",
    success: "organizations.roleChanged",
    failure: "organizations.roleChangeFailed",
  },
};

export interface OrganizationMemberActionsResult {
  changeRole: (
    userId: string,
    identity: string,
    change: OrganizationRoleChange,
  ) => Promise<boolean>;
  /** Null once removed, else the refusal, which the dialog shows. */
  remove: (userId: string, identity: string) => Promise<string | null>;
  /** Null once cancelled, else the refusal, which the dialog shows. */
  cancelInvite: (inviteId: string, email: string) => Promise<string | null>;
  /** The userId or invite id an action is in flight for, or null. */
  busy: string | null;
}

/**
 * An Owner's member controls: change someone's org role, remove them from the
 * org (and so from every org workspace), cancel a pending invite, each worded
 * as Render's Members page words it. A role change's refusal is a toast; a
 * removal's or a cancellation's comes back for its dialog.
 * ORGANIZATION_MEMBER_LAST_ADMIN names the workspace through `workspaceName`.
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
  const { busy, run, attempt } = useKeyedOrganizationAction(workspaceName);

  const changeRole = useCallback(
    (userId: string, identity: string, change: OrganizationRoleChange) => {
      const { role, success, failure } = ROLE_CHANGES[change];
      const values = {
        identity,
        role: t(ORGANIZATION_ROLE_LABEL_KEYS[role]),
      };
      return run(
        userId,
        () =>
          changeRoleMutation({
            variables: { organizationId, userId, role },
          }),
        t(success, values),
        t(failure, values),
      );
    },
    [run, changeRoleMutation, organizationId, t],
  );

  const remove = useCallback(
    (userId: string, identity: string) =>
      attempt(
        userId,
        () => removeMutation({ variables: { organizationId, userId } }),
        t("organizations.removed", { identity }),
        t("organizations.removeFailed", { identity }),
      ),
    [attempt, removeMutation, organizationId, t],
  );

  const cancelInvite = useCallback(
    (inviteId: string, email: string) =>
      attempt(
        inviteId,
        () => revokeMutation({ variables: { organizationId, inviteId } }),
        t("organizations.inviteCanceled", { email }),
        t("organizations.cancelInviteFailed", { email }),
      ),
    [attempt, revokeMutation, organizationId, t],
  );

  return { changeRole, remove, cancelInvite, busy };
}
