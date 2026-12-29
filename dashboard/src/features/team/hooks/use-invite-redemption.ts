import { useEffect, useRef, useState } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import {
  WorkspaceInvitePreviewDocument,
  WorkspacesDocument,
  ViewerCapabilitiesDocument,
} from "@/graphql/definitions";
import { takePendingInvite } from "@/common/lib/invite-token";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  classifyInviteRedemptionError,
  joinErrorOf,
} from "./invite-redemption-error";
import { acceptWorkspaceInvite } from "../lib/accept-invite";

/** The emailed link's workspace invite (w10/m1115), for Render's dialog over
 * the dashboard home. Acceptance is always an explicit action: Join, which
 * then shows the joined dialog; Go to workspace opens it. An invitee already
 * in the workspace is joined without accepting, as Render's dialog treats its
 * "already part of the team" answer. A committed acceptance is never replayed
 * if refreshing workspace access fails; retry only opens it. */
export function useInviteRedemption(token: string, onOpened: () => void) {
  const client = useApolloClient();
  const { workspaces, setCurrentWorkspaceId } = useWorkspace();
  // Beside the preview read, before Join shows.
  useEffect(() => acceptWorkspaceInvite.preload(), []);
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

  async function memberOf(workspaceId: string) {
    const result = await client.query({
      query: WorkspacesDocument,
      fetchPolicy: "network-only",
    });
    return Boolean(result.data?.workspaces?.some((w) => w?.id === workspaceId));
  }

  async function openWorkspace(workspaceId: string) {
    if (!(await memberOf(workspaceId))) {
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
  // to observe the new membership before selecting and leaving the dialog.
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

  async function acceptInvitation(workspaceId: string) {
    try {
      const result = await acceptWorkspaceInvite.send(client, {
        variables: { token },
      });
      const joined = result.data?.acceptWorkspaceInvite?.workspaceId;
      if (!joined) throw new Error("Missing invitation result");
      setCommittedWorkspace(joined);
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
    // previews, so the caller's workspaces say whether they belong now.
    try {
      if (await memberOf(workspaceId)) setCommittedWorkspace(workspaceId);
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
      if (!details?.workspaceId || committedWorkspace) return;
      if (details.alreadyMember) {
        setCommittedWorkspace(details.workspaceId);
        return;
      }
      await acceptInvitation(details.workspaceId);
    });

  const open = () =>
    exclusive(async () => {
      if (!committedWorkspace) return;
      try {
        await openWorkspace(committedWorkspace);
      } catch {
        setActionError("invites.accessPending");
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
    joined: Boolean(committedWorkspace),
    accept,
    open,
    retry: () => {
      setActionError(null);
      void preview.refetch().catch(() => undefined);
    },
  };
}
