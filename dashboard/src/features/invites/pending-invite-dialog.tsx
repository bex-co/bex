import { useEffect, useRef, useState } from "react";
import { useApolloClient } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import {
  OrganizationsDocument,
  WorkspacesDocument,
} from "@/graphql/definitions";
import { useSignOut } from "@/common/hooks/use-sign-out";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  classifyInviteRedemptionError,
  joinErrorOf,
} from "@/features/team/hooks/invite-redemption-error";
import {
  acceptOrganizationInvite,
  acceptWorkspaceInvite,
} from "@/features/team/lib/accept-invite";
import {
  type InviteDialogInvite,
  type InviteJoinError,
  InviteModal,
} from "./invite-dialog-content";
import { dismissInvite } from "./invite-dismissal";

/**
 * Render's invite dialog after sign-in (w10/m1104): signing in joins nothing,
 * so a pending invite sent to the signed-in email that this browser has not
 * dismissed opens here (`InviteDialogs` picks it), and the person joins by
 * clicking Join. Dismiss invite (or closing it) hides that invite in this
 * browser only; Switch accounts signs out. Join on an organization invite for
 * someone already in the org dismisses it, as Render's "already part of the
 * organization" does (w10/m1115). Once answered it stays closed and calls
 * `onDone`, which ends its kind's turn for the page load.
 */
export function PendingInviteDialog({
  invite: pending,
  onDone,
}: {
  invite: InviteDialogInvite;
  onDone: () => void;
}) {
  const client = useApolloClient();
  const navigate = useNavigate();
  const email = useViewerEmail();
  const { workspaces, setCurrentWorkspaceId } = useWorkspace();
  const { signOut, signingOut } = useSignOut();
  const [closed, setClosed] = useState(false);
  // The invite the person joined, kept for the joined dialog whatever the
  // lists say afterwards.
  const [joined, setJoined] = useState<InviteDialogInvite | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<InviteJoinError | null>(null);
  const [opening, setOpening] = useState(false);

  const invite = joined ?? pending;
  const { kind } = pending;
  useEffect(() => {
    if (kind === "organization") acceptOrganizationInvite.preload();
    else acceptWorkspaceInvite.preload();
  }, [kind]);

  // Go to workspace selects it only once the switcher lists it; selecting
  // sooner lets the provider fall back to the personal workspace.
  const arrived =
    opening &&
    invite.kind === "workspace" &&
    workspaces.some((w) => w.id === invite.targetId);
  const went = useRef(false);
  useEffect(() => {
    if (!arrived || went.current) return;
    went.current = true;
    setCurrentWorkspaceId(invite.targetId);
    void navigate({ to: "/" });
    onDone();
  }, [arrived, invite, setCurrentWorkspaceId, navigate, onDone]);

  if (closed || arrived) return null;

  const close = () => {
    setClosed(true);
    onDone();
  };
  const dismiss = () => {
    dismissInvite(invite.kind, invite.id);
    close();
  };

  async function refreshMemberships() {
    await client.query({
      query:
        invite.kind === "organization"
          ? OrganizationsDocument
          : WorkspacesDocument,
      fetchPolicy: "network-only",
    });
  }

  async function join() {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      if (invite.kind === "organization") {
        const result = await acceptOrganizationInvite.send(client, {
          variables: { inviteId: invite.id },
        });
        if (result.data?.acceptOrganizationInvite?.joined === false) {
          // Already in the org: Render dismisses the invite and closes.
          dismiss();
          return;
        }
      } else
        await acceptWorkspaceInvite.send(client, {
          variables: { inviteId: invite.id },
        });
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
    if (invite.kind === "organization") {
      close();
      void navigate({
        to: "/org/$orgId/workspaces",
        params: { orgId: invite.targetId },
      });
      return;
    }
    setOpening(true);
  }

  return (
    <InviteModal
      view={joined ? "joined" : "invite"}
      invite={invite}
      email={email}
      busy={joined ? opening : busy}
      signingOut={signingOut}
      error={joined ? null : error}
      onSwitchAccounts={signOut}
      onDismiss={dismiss}
      onJoin={() => void join()}
      onClose={close}
      onGo={go}
    />
  );
}
