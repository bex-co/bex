import { useCallback, useEffect, useState } from "react";
import {
  type PendingInvite,
  peekPendingInvite,
} from "@/common/lib/invite-token";
import { LinkInviteDialog } from "./link-invite-dialog";
import { PendingInviteDialog } from "./pending-invite-dialog";

/**
 * Render's invite dialogs over the dashboard and the payment wall: one invite
 * per page load (w10/m1115). An emailed link's invite comes first; while it
 * is pending the pending-invites dialog waits. A link that opened a dialog
 * ends the load's offer; a link with nothing to offer (unknown, revoked,
 * used) leaves the first pending invite to open, as Render falls back to
 * `user.teamInvites` when the link's code answers nothing.
 */
export function InviteDialogs() {
  // Tab storage is the browser's: the server and the hydrating client render
  // no link, and the link is read once mounted.
  const [link, setLink] = useState<PendingInvite | null | undefined>();
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- tab storage exists only in the browser, after hydration.
    setLink(peekPendingInvite());
  }, []);
  const [opened, setOpened] = useState<boolean | null>(null);
  const done = useCallback((answer: boolean) => setOpened(answer), []);

  if (link === undefined) return null;
  if (link && opened === null)
    return (
      <LinkInviteDialog
        key={`${link.kind}:${link.token}`}
        invite={link}
        onDone={done}
      />
    );
  if (opened) return null;
  return <PendingInviteDialog />;
}
