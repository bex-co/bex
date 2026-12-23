import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  type InviteKind,
  type PendingInvite,
  INVITE_LINK_PATHS,
  takePendingInvite,
} from "@/common/lib/invite-token";
import { useSignOut } from "@/common/hooks/use-sign-out";
import { useViewerEmail } from "@/common/hooks/use-viewer-email";
import { useInviteRedemption } from "@/features/team/hooks/use-invite-redemption";
import { useOrganizationInviteRedemption } from "@/features/organizations/hooks/use-organization-invite-redemption";
import type { InviteRedemptionFailure } from "@/features/team/hooks/invite-redemption-error";
import {
  type InviteDialogInvite,
  type InviteModalView,
  InviteModal,
} from "./invite-dialog-content";
import { dismissInvite } from "./invite-dismissal";

/** How the link dialog ended: `false` when the link opened nothing (unknown,
 * malformed, revoked or used), `true` once a dialog it opened was answered. */
type LinkDone = (opened: boolean) => void;

/**
 * Render's invite dialog for an emailed link (w10/m1115), as a modal over the
 * dashboard home: `/invite` stored the link's token in this tab and replaced
 * itself with `/`, and this dialog previews it. A valid invite opens the
 * invite dialog, a lapsed one the expired dialog, and one with nothing to
 * offer opens nothing, as Render's `/team-invite/<code>` does. Dismiss invite
 * and ✕ store the dismissal; every outcome drops the token, so the link opens
 * once.
 */
export function LinkInviteDialog({
  invite,
  onDone,
}: {
  invite: PendingInvite;
  onDone: LinkDone;
}) {
  // One answer per link: once it is given the dialog stays closed.
  const [closed, setClosed] = useState(false);
  const finish = useCallback(
    (opened: boolean) => {
      setClosed(true);
      onDone(opened);
    },
    [onDone],
  );
  if (closed) return null;
  return invite.kind === "organization" ? (
    <OrganizationLinkDialog token={invite.token} onDone={finish} />
  ) : (
    <WorkspaceLinkDialog token={invite.token} onDone={finish} />
  );
}

function WorkspaceLinkDialog({
  token,
  onDone,
}: {
  token: string;
  onDone: LinkDone;
}) {
  const navigate = useNavigate();
  const opened = useCallback(() => {
    onDone(true);
    void navigate({ to: "/" });
  }, [onDone, navigate]);
  const state = useInviteRedemption(token, opened);
  const details = state.details;
  return (
    <LinkDialogView
      kind="workspace"
      state={state}
      invite={
        details?.workspaceId
          ? {
              kind: "workspace",
              id: details.inviteId ?? "",
              targetId: details.workspaceId,
              name: details.workspaceName ?? "",
              inviterEmail: details.inviterEmail,
              inviterName: details.inviterName,
            }
          : null
      }
      onDone={onDone}
    />
  );
}

function OrganizationLinkDialog({
  token,
  onDone,
}: {
  token: string;
  onDone: LinkDone;
}) {
  const navigate = useNavigate();
  const opened = useCallback(
    (organizationId: string) => {
      onDone(true);
      void navigate({
        to: "/org/$orgId/workspaces",
        params: { orgId: organizationId },
      });
    },
    [onDone, navigate],
  );
  const state = useOrganizationInviteRedemption(token, opened, (inviteId) => {
    // Already in the org: Render dismisses the invite and closes.
    dismissInvite("organization", inviteId);
    takePendingInvite();
    onDone(true);
  });
  const details = state.details;
  return (
    <LinkDialogView
      kind="organization"
      state={state}
      invite={
        details
          ? {
              kind: "organization",
              id: details.inviteId,
              targetId: details.organizationId,
              name: details.organizationName,
              inviterEmail: details.inviterEmail,
              inviterName: details.inviterName,
            }
          : null
      }
      onDone={onDone}
    />
  );
}

function LinkDialogView({
  kind,
  state,
  invite,
  onDone,
}: {
  kind: InviteKind;
  state: {
    loading: boolean;
    previewFailure: InviteRedemptionFailure | null;
    expired: boolean;
    errorKey: string | null;
    busy: boolean;
    joined: boolean;
    accept: () => Promise<void>;
    open: () => Promise<void>;
    retry: () => void;
  };
  invite: InviteDialogInvite | null;
  onDone: LinkDone;
}) {
  const email = useViewerEmail();
  // Switch accounts returns to the link's path once signed in. The token waits
  // in this tab, not in `next`, which Kratos stores with the sign-in flow.
  const { signOut, signingOut } = useSignOut(INVITE_LINK_PATHS[kind]);
  // Unknown, malformed, revoked or used: the token is spent and nothing
  // opens. A failure that may be passing (offline, a timeout) offers a retry.
  const nothing =
    !state.loading &&
    !state.expired &&
    !invite &&
    state.previewFailure !== "ambiguous";
  useEffect(() => {
    if (!nothing) return;
    takePendingInvite();
    onDone(false);
  }, [nothing, onDone]);
  if (state.loading || nothing) return null;

  const close = () => {
    takePendingInvite();
    onDone(true);
  };
  const view: InviteModalView = state.expired
    ? "expired"
    : !invite
      ? "unavailable"
      : state.joined
        ? "joined"
        : "invite";
  return (
    <InviteModal
      view={view}
      invite={invite}
      email={email}
      busy={state.busy}
      signingOut={signingOut}
      error={state.errorKey}
      onSwitchAccounts={signOut}
      onDismiss={() => {
        if (invite?.id) dismissInvite(kind, invite.id);
        close();
      }}
      onJoin={() => void state.accept()}
      onClose={close}
      onGo={() => void state.open()}
      onRetry={state.retry}
    />
  );
}
