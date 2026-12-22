import type { InviteKind } from "@/common/lib/invite-token";
import type { ViewerInvitesQuery } from "@/graphql/definitions";
import type { InviteDialogInvite } from "./invite-dialog-content";
import { forgetStorageKeys } from "@/common/lib/forget-storage-keys";

/**
 * Which invites this browser dismissed (w10/m1104), kept as Render keeps its
 * `render-team-invite-dismissed-<id>` and `render-org-invite-dismissed-<id>`:
 * Dismiss invite (or closing the dialog) writes the invite's id, so the
 * dialog offers the next pending invite instead; the invite itself stays
 * pending in the admin's list, since Render has no server-side decline.
 * Signing out forgets them, as Render's storage clear does.
 */
const PREFIX: Record<InviteKind, string> = {
  workspace: "bex-team-invite-dismissed-",
  organization: "bex-org-invite-dismissed-",
};

function storage(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

export function inviteDismissed(kind: InviteKind, id: string): boolean {
  try {
    return storage()?.getItem(PREFIX[kind] + id) === "1";
  } catch {
    return false;
  }
}

export function dismissInvite(kind: InviteKind, id: string): void {
  try {
    storage()?.setItem(PREFIX[kind] + id, "1");
  } catch {
    /* a refused write only means the dialog may offer it again */
  }
}

export function forgetInviteDismissals(): void {
  forgetStorageKeys(() => window.localStorage, Object.values(PREFIX));
}

/** The first pending invite of `kind` this browser has not dismissed, oldest
 * first, as the server lists them: that kind's turn in a page load, as each
 * of Render's two invite machines reads `user.orgInvites` or
 * `user.teamInvites` (w10/078). */
export function firstUndismissedInvite(
  kind: InviteKind,
  invites: ViewerInvitesQuery | undefined,
): InviteDialogInvite | null {
  if (kind === "organization") {
    const org = (invites?.viewerOrganizationInvites ?? []).find(
      (i) => !inviteDismissed("organization", i.id),
    );
    return org
      ? {
          kind: "organization",
          id: org.id,
          targetId: org.organizationId,
          name: org.organizationName,
          inviterEmail: org.inviterEmail,
          inviterName: org.inviterName,
        }
      : null;
  }
  const ws = (invites?.viewerWorkspaceInvites ?? []).find(
    (i) => !inviteDismissed("workspace", i.id),
  );
  return ws
    ? {
        kind: "workspace",
        id: ws.id,
        targetId: ws.workspaceId,
        name: ws.workspaceName,
        inviterEmail: ws.inviterEmail,
        inviterName: ws.inviterName,
        avatarUrl: ws.avatarDownload?.url,
      }
    : null;
}
