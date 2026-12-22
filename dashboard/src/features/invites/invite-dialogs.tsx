import { useCallback, useEffect, useState } from "react";
import { useQuery } from "@apollo/client/react";
import { ViewerInvitesDocument } from "@/graphql/definitions";
import {
  type InviteKind,
  type PendingInvite,
  peekPendingInvite,
} from "@/common/lib/invite-token";
import { firstUndismissedInvite } from "./invite-dismissal";
import { LinkInviteDialog } from "./link-invite-dialog";
import { PendingInviteDialog } from "./pending-invite-dialog";

/** Render's root modal picker shows an organization invite before a team
 * invite. */
const TURNS: readonly InviteKind[] = ["organization", "workspace"];

/**
 * Render's invite dialogs over the dashboard and the payment wall. Render runs
 * an organization and a team invite machine side by side, and its root shows
 * the organization's dialog first, so one page load offers at most one invite
 * of each kind: the organization's, then the workspace's once it closes
 * (w10/078). An emailed link's invite (w10/m1115) takes its own kind's turn;
 * a link with nothing to offer (unknown, revoked, used) leaves that turn to
 * the kind's first pending invite, as Render falls back to `user.orgInvites`
 * (`user.teamInvites`) when the link's code answers nothing. The pending
 * invites are read once per load (w10/m1104).
 */
export function InviteDialogs() {
  // Tab storage is the browser's: the server and the hydrating client render
  // no link, and the link is read once mounted.
  const [link, setLink] = useState<PendingInvite | null | undefined>();
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- tab storage exists only in the browser, after hydration.
    setLink(peekPendingInvite());
  }, []);
  const invites = useQuery(ViewerInvitesDocument, {
    fetchPolicy: "network-only",
    errorPolicy: "all",
    skip: link === undefined,
  });
  // How the link's dialog ended: `false` when it opened nothing, `true` once
  // a dialog it opened was answered.
  const [linkOpened, setLinkOpened] = useState<boolean | null>(null);
  const linkDone = useCallback((opened: boolean) => setLinkOpened(opened), []);
  // The kinds whose pending invite was offered and answered this load.
  const [answered, setAnswered] = useState<readonly InviteKind[]>([]);
  const answer = useCallback(
    (kind: InviteKind) => setAnswered((kinds) => [...kinds, kind]),
    [],
  );

  if (link === undefined) return null;
  for (const kind of TURNS) {
    if (link?.kind === kind && linkOpened === null)
      return (
        <LinkInviteDialog
          key={`${link.kind}:${link.token}`}
          invite={link}
          onDone={linkDone}
        />
      );
    // An answered link was its kind's turn; one that opened nothing leaves
    // the turn to that kind's pending invites.
    if (link?.kind === kind && linkOpened) continue;
    if (answered.includes(kind)) continue;
    // A later turn waits until this one knows whether it has an invite.
    if (invites.loading) return null;
    const invite = firstUndismissedInvite(kind, invites.data);
    if (invite)
      return (
        <PendingInviteDialog
          key={kind}
          invite={invite}
          onDone={() => answer(kind)}
        />
      );
  }
  return null;
}
