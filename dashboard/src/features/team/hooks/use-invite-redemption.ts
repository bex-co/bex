import { useEffect, useRef, useState } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import {
  AcceptWorkspaceInviteDocument,
  WorkspaceInvitePreviewDocument,
  WorkspacesDocument,
  ViewerCapabilitiesDocument,
} from "@/graphql/definitions";
import { takePendingInvite } from "@/common/lib/invite-token";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  classifyInviteRedemptionError,
  invitationErrorKey,
  joinErrorOf,
} from "./invite-redemption-error";

/** Token acceptance is always an explicit action: Join, as in Render's invite
 * dialog (w10/m1104), which then shows the joined dialog; Go to workspace
 * opens it. A committed acceptance is never replayed if refreshing workspace
 * access fails; retry only opens it. */
export function useInviteRedemption(token: string, onOpened: () => void) {
  const client = useApolloClient();
  const { workspaces, setCurrentWorkspaceId } = useWorkspace();
  const [acceptMut] = useMutation(AcceptWorkspaceInviteDocument);
  const preview = useQuery(WorkspaceInvitePreviewDocument, {
    variables: { token },
    fetchPolicy: "no-cache",
    notifyOnNetworkStatusChange: true,
  });
  const [busy, setBusy] = useState(false);
  const locked = useRef(false);
  const [committedWorkspace, setCommittedWorkspace] = useState<string | null>(
    null,
  );
  const [readyToOpen, setReadyToOpen] = useState<string | null>(null);
  const opened = useRef(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [expiredOnJoin, setExpiredOnJoin] = useState(false);
  const details = preview.data?.workspaceInvitePreview;

  async function openWorkspace(workspaceId: string) {
    const result = await client.query({
      query: WorkspacesDocument,
      fetchPolicy: "network-only",
    });
    if (!result.data?.workspaces?.some((w) => w?.id === workspaceId)) {
      throw new Error("Workspace access is not ready");
    }
    const access = await client.query({
      query: ViewerCapabilitiesDocument,
      variables: { ownerId: workspaceId },
      fetchPolicy: "network-only",
    });
    if (!access.data?.viewerCapabilities?.canView) {
      throw new Error("Workspace authorization is not ready");
    }
    setReadyToOpen(workspaceId);
  }

  // The query promise resolves before WorkspaceProvider necessarily receives
  // its cache notification. Selecting sooner lets its stale-list fallback
  // immediately switch back to the personal workspace. Wait for that provider
  // to observe the new membership before selecting and leaving review.
  useEffect(() => {
    if (
      !readyToOpen ||
      opened.current ||
      !workspaces.some((w) => w.id === readyToOpen)
    )
      return;
    opened.current = true;
    setCurrentWorkspaceId(readyToOpen);
    takePendingInvite();
    onOpened();
  }, [readyToOpen, workspaces, setCurrentWorkspaceId, onOpened]);

  async function acceptInvitation() {
    try {
      const result = await acceptMut({ variables: { token } });
      const workspaceId = result.data?.acceptWorkspaceInvite?.workspaceId;
      if (!workspaceId) throw new Error("Missing invitation result");
      setCommittedWorkspace(workspaceId);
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

    // Another tab may have joined since preview. Refresh authoritative
    // membership before offering Go to workspace.
    try {
      const refreshed = await preview.refetch();
      const membership = refreshed.data?.workspaceInvitePreview;
      if (!membership?.alreadyMember || !membership.workspaceId) {
        setActionError("invites.used");
        return;
      }
      setCommittedWorkspace(membership.workspaceId);
    } catch (error) {
      setActionError(invitationErrorKey(error));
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

  const joined = Boolean(committedWorkspace || details?.alreadyMember);

  const accept = () =>
    exclusive(async () => {
      if (!details?.workspaceId || joined) return;
      await acceptInvitation();
    });

  const open = () =>
    exclusive(async () => {
      const destination =
        committedWorkspace ??
        (details?.alreadyMember ? details.workspaceId : null);
      if (!destination) return;
      try {
        await openWorkspace(destination);
      } catch {
        setActionError("invites.accessPending");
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
      actionError ?? (preview.error ? invitationErrorKey(preview.error) : null),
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
