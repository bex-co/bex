import { useRef, useState } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import {
  AcceptOrganizationInviteDocument,
  OrganizationInvitePreviewDocument,
  OrganizationsDocument,
} from "@/graphql/definitions";
import { takePendingInvite } from "@/common/lib/invite-token";
import {
  classifyInviteRedemptionError,
  invitationErrorKey,
  joinErrorOf,
} from "@/features/team/hooks/invite-redemption-error";

/**
 * An organization invite's emailed link (w7/083), reviewed first and joined
 * only by an explicit Join by the invited email (w10/m1104); the joined dialog
 * then offers Go to organization. A committed acceptance is never replayed:
 * if the caller's organizations do not list the org yet, retrying only opens
 * it.
 */
export function useOrganizationInviteRedemption(
  token: string,
  onOpened: (organizationId: string) => void,
) {
  const client = useApolloClient();
  const [acceptMut] = useMutation(AcceptOrganizationInviteDocument);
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
  async function openOrganization(organizationId: string) {
    const result = await client.query({
      query: OrganizationsDocument,
      fetchPolicy: "network-only",
    });
    if (!result.data?.organizations?.some((o) => o.id === organizationId)) {
      throw new Error("Organization access is not ready");
    }
    takePendingInvite();
    onOpened(organizationId);
  }

  async function acceptInvitation() {
    try {
      const result = await acceptMut({ variables: { token } });
      const organizationId =
        result.data?.acceptOrganizationInvite?.organizationId;
      if (!organizationId) throw new Error("Missing invitation result");
      setCommitted(organizationId);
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

    // Another tab may have joined since the preview. Ask again before
    // offering Go to organization.
    try {
      const refreshed = await preview.refetch();
      const membership = refreshed.data?.organizationInvitePreview;
      if (!membership?.alreadyMember) {
        setActionError("invites.used");
        return;
      }
      setCommitted(membership.organizationId);
    } catch (error) {
      setActionError(invitationErrorKey(error, "organization"));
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

  const joined = Boolean(committed || details?.alreadyMember);

  const accept = () =>
    exclusive(async () => {
      if (!details?.organizationId || joined) return;
      await acceptInvitation();
    });

  const open = () =>
    exclusive(async () => {
      const destination =
        committed ?? (details?.alreadyMember ? details.organizationId : null);
      if (!destination) return;
      try {
        await openOrganization(destination);
      } catch {
        setActionError("invites.orgAccessPending");
      }
    });

  const terminalAction = actionError === "invites.used";
  return {
    details: terminalAction ? null : details,
    loading: preview.loading,
    expired:
      expiredOnJoin ||
      (Boolean(preview.error) &&
        classifyInviteRedemptionError(preview.error) === "expired"),
    errorKey:
      actionError ??
      (preview.error
        ? invitationErrorKey(preview.error, "organization")
        : null),
    retryable:
      !terminalAction &&
      (!preview.error ||
        classifyInviteRedemptionError(preview.error) === "ambiguous"),
    busy,
    joined,
    accept,
    open,
    retry: () => {
      setActionError(null);
      void preview.refetch().catch(() => undefined);
    },
  };
}
