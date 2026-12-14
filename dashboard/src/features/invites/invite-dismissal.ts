import type { InviteKind } from "@/common/lib/invite-token";
import type { InviteDialogInvite } from "./invite-dialog-content";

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
  const store = storage();
  if (!store) return;
  try {
    const keys = Array.from({ length: store.length }, (_, i) => store.key(i));
    for (const key of keys) {
      if (key && Object.values(PREFIX).some((prefix) => key.startsWith(prefix)))
        store.removeItem(key);
    }
  } catch {
    /* nothing to forget */
  }
}

/** The first pending invite this browser has not dismissed: workspaces first,
 * then organizations, each oldest first, as the server lists them. */
export function firstUndismissedInvite(
  workspaces: readonly {
    id: string;
    workspaceId: string;
    workspaceName: string;
    inviterEmail?: string | null;
    inviterName?: string | null;
    avatarDownload?: { url: string } | null;
  }[],
  organizations: readonly {
    id: string;
    organizationId: string;
    organizationName: string;
    inviterEmail?: string | null;
    inviterName?: string | null;
  }[],
): InviteDialogInvite | null {
  const ws = workspaces.find((i) => !inviteDismissed("workspace", i.id));
  if (ws)
    return {
      kind: "workspace",
      id: ws.id,
      targetId: ws.workspaceId,
      name: ws.workspaceName,
      inviterEmail: ws.inviterEmail,
      inviterName: ws.inviterName,
      avatarUrl: ws.avatarDownload?.url,
    };
  const org = organizations.find((i) => !inviteDismissed("organization", i.id));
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
