import type { ApolloClient } from "@apollo/client";
import {
  MobileAcceptOrganizationInviteDocument,
  MobileAcceptWorkspaceInviteDocument,
  MobileWorkspacesDocument,
  type MobileReceivedInvitesQuery,
} from "@/generated-graphql";
import type {
  AcceptedMembership,
  InviteAcceptanceClient,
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

export class ApolloInviteAcceptanceClient implements InviteAcceptanceClient {
  constructor(private readonly client: ApolloClient) {}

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
    let id: string | null | undefined;
    let name: string | null | undefined;
    if (kind === "organization") {
      const { data } = await this.client.mutate({
        mutation: MobileAcceptOrganizationInviteDocument,
        ...options,
      });
      id = data?.acceptOrganizationInvite?.organizationId;
      name = data?.acceptOrganizationInvite?.organizationName;
    } else {
      const { data } = await this.client.mutate({
        mutation: MobileAcceptWorkspaceInviteDocument,
        ...options,
      });
      id = data?.acceptWorkspaceInvite?.workspaceId;
      name = data?.acceptWorkspaceInvite?.workspaceName;
    }
    id = id?.trim();
    if (!id || !membershipIdPattern[kind].test(id)) {
      throw new Error(`invite acceptance returned no ${kind} identifier`);
    }
    return { kind, id, name: name?.trim() || null };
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
      inviter: invite.inviterName || invite.inviterEmail || null,
    })),
    ...(data?.viewerOrganizationInvites ?? []).map((invite) => ({
      kind: "organization" as const,
      id: invite.id,
      name: invite.organizationName || invite.organizationId,
      inviter: invite.inviterName || invite.inviterEmail || null,
    })),
  ];
}

export async function refreshInviteWorkspaces(
  client: ApolloClient,
): Promise<void> {
  await client.query({
    query: MobileWorkspacesDocument,
    fetchPolicy: "network-only",
  });
}
