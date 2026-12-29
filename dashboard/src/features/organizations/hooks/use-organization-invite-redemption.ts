import { useEffect, useRef, useState } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import {
  OrganizationInvitePreviewDocument,
  OrganizationsDocument,
} from "@/graphql/definitions";
import { takePendingInvite } from "@/common/lib/invite-token";
import {
  classifyInviteRedemptionError,
  joinErrorOf,
} from "@/features/team/hooks/invite-redemption-error";
import { acceptOrganizationInvite } from "@/features/team/lib/accept-invite";

/**
 * An organization invite's emailed link (w7/083), shown in Render's dialog
 * over the dashboard home (w10/m1115) and joined only by an explicit Join by
 * the invited email (w10/m1104); the joined dialog then offers Go to
 * organization. Join for someone already in the org accepts nothing and calls
 * `onAlreadyMember`, as Render's "cannot invite user that is already part of
 * the organization" dismisses the invite. A committed acceptance is never
 * replayed: if the caller's organizations do not list the org yet, retrying
 * only opens it.
 */
export function useOrganizationInviteRedemption(
  token: string,
  onOpened: (organizationId: string) => void,
  onAlreadyMember: (inviteId: string) => void,
) {
  const client = useApolloClient();
  // Beside the preview read, before Join shows.
  useEffect(() => acceptOrganizationInvite.preload(), []);
  const preview = useQuery(OrganizationInvitePreviewDocument, {
    variables: { token },
    fetchPolicy: "no-cache",
    notifyOnNetworkStatusChange: true,
  });
  const [busy, setBusy] = useState(false);
  const locked = useRef(false);
  const [committed, setCommitted] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [expiredOnJoin, setExpiredOnJoin] = useState(false);
  const details = preview.data?.organizationInvitePreview;

  // Refreshing the caller's organizations also puts the new org in the
  // switcher before its pages load.
  async function memberOf(organizationId: string) {
    const result = await client.query({
      query: OrganizationsDocument,
      fetchPolicy: "network-only",
    });
    return Boolean(
      result.data?.organizations?.some((o) => o.id === organizationId),
    );
  }

  async function openOrganization(organizationId: string) {
    if (!(await memberOf(organizationId))) {
      throw new Error("Organization access is not ready");
    }
    takePendingInvite();
    onOpened(organizationId);
  }

  async function acceptInvitation(organizationId: string, inviteId: string) {
    try {
      const result = await acceptOrganizationInvite.send(client, {
        variables: { token },
      });
      const accepted = result.data?.acceptOrganizationInvite;
      if (!accepted?.organizationId)
        throw new Error("Missing invitation result");
      // In the org already, by another way in since the preview.
      if (accepted.joined === false) {
        onAlreadyMember(inviteId);
        return;
      }
      setCommitted(accepted.organizationId);
      return;
    } catch (error) {
      const failure = classifyInviteRedemptionError(error);
      if (failure === "expired") {
        setExpiredOnJoin(true);
        return;
      }
      if (failure !== "already-accepted") {
        setActionError(joinErrorOf(error));
        return;
      }
    }

    // Another tab joined since the preview: the used invite no longer
    // previews, so the caller's organizations say whether they belong now.
    try {
      if (await memberOf(organizationId)) setCommitted(organizationId);
      else setActionError("invites.used");
    } catch {
      setActionError("invites.retryError");
    }
  }

  async function exclusive(action: () => Promise<void>) {
    if (locked.current) return;
    locked.current = true;
    setBusy(true);
    setActionError(null);
    try {
      await action();
    } finally {
      locked.current = false;
      setBusy(false);
    }
  }

  const accept = () =>
    exclusive(async () => {
      if (!details?.organizationId || committed) return;
      if (details.alreadyMember) {
        onAlreadyMember(details.inviteId);
        return;
      }
      await acceptInvitation(details.organizationId, details.inviteId);
    });

  const open = () =>
    exclusive(async () => {
      if (!committed) return;
      try {
        await openOrganization(committed);
      } catch {
        setActionError("invites.orgAccessPending");
      }
    });

  const previewFailure = preview.error
    ? classifyInviteRedemptionError(preview.error)
    : null;
  return {
    details,
    loading: preview.loading,
    previewFailure,
    expired: expiredOnJoin || previewFailure === "expired",
    errorKey: actionError,
    busy,
    joined: Boolean(committed),
    accept,
    open,
    retry: () => {
      setActionError(null);
      void preview.refetch().catch(() => undefined);
    },
  };
}
