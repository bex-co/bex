import type { ApolloClient } from "@apollo/client";
import {
  MobileAcceptOrganizationInviteDocument,
  MobileAcceptWorkspaceInviteDocument,
  MobileOrganizationInvitePreviewDocument,
  MobileWorkspaceInvitePreviewDocument,
  type MobileReceivedInvitesQuery,
} from "@/generated-graphql";
import type {
  AcceptedMembership,
  InviteClient,
  InvitePreview,
} from "./invite-controller";
import type { InviteKind, PendingInvite } from "./invite-token";

const membershipIdPattern: Record<InviteKind, RegExp> = {
  workspace: /^tea-[a-z0-9]+$/,
  organization: /^org-[a-z0-9]+$/,
};

/** An invite addressed to the signed-in person's own email. It has no bearer:
 * the invitee accepts it by id. */
export type ReceivedInvite = {
  kind: InviteKind;
  id: string;
  name: string;
  inviter: string | null;
};

type InviteVariables = { token: string } | { inviteId: string };

/** A membership that bex-api names, or an error for one without a usable id. */
function membershipOf(
  kind: InviteKind,
  id: string | null | undefined,
  name: string | null | undefined,
): AcceptedMembership {
  id = id?.trim();
  if (!id || !membershipIdPattern[kind].test(id)) {
    throw new Error(`invite answer has no ${kind} identifier`);
  }
  return { kind, id, name: name?.trim() || null };
}

type Invited = { inviterName: string | null; inviterEmail: string | null };

const inviterOf = (invite: Invited) =>
  invite.inviterName || invite.inviterEmail || null;

function previewOf(
  membership: AcceptedMembership,
  invite: Invited & { alreadyMember: boolean },
): InvitePreview {
  return {
    membership,
    inviter: inviterOf(invite),
    alreadyMember: invite.alreadyMember,
  };
}

export class ApolloInviteClient implements InviteClient {
  constructor(private readonly client: ApolloClient) {}

  async preview(
    { kind, token }: PendingInvite,
    signal: AbortSignal,
  ): Promise<InvitePreview> {
    const options = {
      variables: { token },
      fetchPolicy: "no-cache" as const,
      // A read of the same link that was given up must not answer this one.
      context: { fetchOptions: { signal }, queryDeduplication: false },
    };
    if (kind === "organization") {
      const { data } = await this.client.query({
        query: MobileOrganizationInvitePreviewDocument,
        ...options,
      });
      const invite = data?.organizationInvitePreview;
      if (!invite) throw new Error("no invite preview");
      return previewOf(
        membershipOf(kind, invite.organizationId, invite.organizationName),
        invite,
      );
    }
    const { data } = await this.client.query({
      query: MobileWorkspaceInvitePreviewDocument,
      ...options,
    });
    const invite = data?.workspaceInvitePreview;
    if (!invite) throw new Error("no invite preview");
    return previewOf(
      membershipOf(kind, invite.workspaceId, invite.workspaceName),
      invite,
    );
  }

  accept(
    invite: PendingInvite,
    signal: AbortSignal,
  ): Promise<AcceptedMembership> {
    return this.redeem(invite.kind, { token: invite.token }, signal);
  }

  acceptReceived(
    invite: ReceivedInvite,
    signal: AbortSignal,
  ): Promise<AcceptedMembership> {
    return this.redeem(invite.kind, { inviteId: invite.id }, signal);
  }

  private async redeem(
    kind: InviteKind,
    variables: InviteVariables,
    signal: AbortSignal,
  ): Promise<AcceptedMembership> {
    const options = {
      variables,
      fetchPolicy: "no-cache" as const,
      context: { fetchOptions: { signal } },
    };
    if (kind === "organization") {
      const { data } = await this.client.mutate({
        mutation: MobileAcceptOrganizationInviteDocument,
        ...options,
      });
      const joined = data?.acceptOrganizationInvite;
      return membershipOf(
        kind,
        joined?.organizationId,
        joined?.organizationName,
      );
    }
    const { data } = await this.client.mutate({
      mutation: MobileAcceptWorkspaceInviteDocument,
      ...options,
    });
    const joined = data?.acceptWorkspaceInvite;
    return membershipOf(kind, joined?.workspaceId, joined?.workspaceName);
  }
}

export function receivedInvites(
  data: MobileReceivedInvitesQuery | undefined,
): ReceivedInvite[] {
  return [
    ...(data?.viewerWorkspaceInvites ?? []).map((invite) => ({
      kind: "workspace" as const,
      id: invite.id,
      name: invite.workspaceName || invite.workspaceId,
      inviter: inviterOf(invite),
    })),
    ...(data?.viewerOrganizationInvites ?? []).map((invite) => ({
      kind: "organization" as const,
      id: invite.id,
      name: invite.organizationName || invite.organizationId,
      inviter: inviterOf(invite),
    })),
  ];
}
