import { useEffect, useMemo, useRef, useState } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import {
  AcceptOrganizationInviteDocument,
  AcceptWorkspaceInviteDocument,
  OrganizationsDocument,
  ViewerInvitesDocument,
  WorkspacesDocument,
} from "@/graphql/definitions";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { useSignOut } from "@/common/hooks/use-sign-out";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  classifyInviteRedemptionError,
  joinErrorOf,
} from "@/features/team/hooks/invite-redemption-error";
import {
  type InviteDialogInvite,
  type InviteJoinError,
  InviteDialogAccount,
  InviteDialogActions,
  InviteDialogAvatar,
  InviteDialogBodyText,
  InviteDialogError,
  InviteDialogTitleText,
  InviteJoinedActions,
  InviteJoinedText,
} from "./invite-dialog-content";
import { dismissInvite, firstUndismissedInvite } from "./invite-dismissal";

/**
 * Render's invite dialog after sign-in (w10/m1104): signing in joins nothing,
 * so the first pending invite sent to the signed-in email that this browser
 * has not dismissed opens here, and the person joins by clicking Join. Dismiss
 * invite (or closing it) hides that invite in this browser only; Switch
 * accounts signs out. Like Render's, it offers one invite per page load:
 * once answered it stays closed until the next.
 */
export function PendingInviteDialog() {
  const client = useApolloClient();
  const navigate = useNavigate();
  const email = useViewerEmail();
  const { workspaces, setCurrentWorkspaceId } = useWorkspace();
  const { signOut, signingOut } = useSignOut();
  const invites = useQuery(ViewerInvitesDocument, {
    fetchPolicy: "network-only",
    errorPolicy: "all",
  });
  const [acceptWorkspace] = useMutation(AcceptWorkspaceInviteDocument);
  const [acceptOrganization] = useMutation(AcceptOrganizationInviteDocument);
  const [closed, setClosed] = useState(false);
  // The invite the person joined, kept for the joined dialog whatever the
  // lists say afterwards.
  const [joined, setJoined] = useState<InviteDialogInvite | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<InviteJoinError | null>(null);
  const [opening, setOpening] = useState(false);

  const workspaceList = invites.data?.viewerWorkspaceInvites;
  const organizationList = invites.data?.viewerOrganizationInvites;
  const pending = useMemo(
    () =>
      invites.loading
        ? null
        : firstUndismissedInvite(workspaceList ?? [], organizationList ?? []),
    [invites.loading, workspaceList, organizationList],
  );
  const invite = joined ?? pending;

  // Go to workspace selects it only once the switcher lists it; selecting
  // sooner lets the provider fall back to the personal workspace.
  const arrived =
    opening &&
    invite?.kind === "workspace" &&
    workspaces.some((w) => w.id === invite.targetId);
  const went = useRef(false);
  useEffect(() => {
    if (!arrived || !invite || went.current) return;
    went.current = true;
    setCurrentWorkspaceId(invite.targetId);
    void navigate({ to: "/" });
  }, [arrived, invite, setCurrentWorkspaceId, navigate]);

  if (!invite || closed || arrived) return null;

  const dismiss = () => {
    dismissInvite(invite.kind, invite.id);
    setClosed(true);
  };

  async function refreshMemberships() {
    await client.query({
      query:
        invite?.kind === "organization"
          ? OrganizationsDocument
          : WorkspacesDocument,
      fetchPolicy: "network-only",
    });
  }

  async function join() {
    if (busy || !invite) return;
    setBusy(true);
    setError(null);
    try {
      if (invite.kind === "organization")
        await acceptOrganization({ variables: { inviteId: invite.id } });
      else await acceptWorkspace({ variables: { inviteId: invite.id } });
    } catch (err) {
      // Joined meanwhile (another tab, the emailed link): Render treats an
      // existing membership as joined.
      if (classifyInviteRedemptionError(err) !== "already-accepted") {
        setError(joinErrorOf(err));
        setBusy(false);
        return;
      }
    }
    try {
      await refreshMemberships();
    } catch {
      /* the joined dialog's Go still refreshes on its own */
    }
    setJoined(invite);
    setBusy(false);
  }

  function go() {
    if (!invite) return;
    if (invite.kind === "organization") {
      setClosed(true);
      void navigate({
        to: "/org/$orgId/workspaces",
        params: { orgId: invite.targetId },
      });
      return;
    }
    setOpening(true);
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (open) return;
        if (joined) setClosed(true);
        else dismiss();
      }}
    >
      <DialogContent data-testid="pending-invite-dialog">
        {joined ? (
          <>
            <DialogHeader>
              <DialogTitle className="text-xl font-semibold">
                <InviteJoinedText name={invite.name} />
              </DialogTitle>
              <DialogDescription className="sr-only">
                {invite.name}
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <InviteJoinedActions
                kind={invite.kind}
                busy={opening}
                onClose={() => setClosed(true)}
                onGo={go}
              />
            </DialogFooter>
          </>
        ) : (
          <>
            <DialogHeader className="space-y-3">
              <InviteDialogAvatar invite={invite} />
              <DialogTitle className="text-base font-normal">
                <InviteDialogTitleText invite={invite} />
              </DialogTitle>
              <DialogDescription>
                <InviteDialogBodyText invite={invite} />
              </DialogDescription>
            </DialogHeader>
            <InviteDialogAccount
              email={email}
              disabled={busy || signingOut}
              onSwitchAccounts={signOut}
            />
            <InviteDialogError kind={invite.kind} error={error} />
            <DialogFooter>
              <InviteDialogActions
                kind={invite.kind}
                busy={busy}
                onDismiss={dismiss}
                onJoin={() => void join()}
              />
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
