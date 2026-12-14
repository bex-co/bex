import {
  peekPendingInvite,
  stashInviteTokenFromURL,
} from "@/common/lib/invite-token";

/** Run at the authentication boundary before dashboard route loaders. An
 * emailed link's invite opens Render's dialog over the dashboard home
 * (w10/m1115), so a verified session with a pending token on any other
 * dashboard route goes to `/`. The bearer is tab-scoped, so SSR cannot inspect
 * it: ordinary SSR keeps its route-shaped shell, and initial browser loading
 * checks intent before proceeding. Preloading a link must never capture
 * intent or change the current URL. The payment wall is not eligible: it
 * shows the same dialog over itself, and `/` would send an unpaid workspace
 * straight back to it. */
export function pendingInvitationDestination({
  authenticated,
  eligible,
  preload,
  pathname,
}: {
  authenticated: boolean;
  eligible: boolean;
  preload: boolean;
  /** The destination's path. */
  pathname: string;
}) {
  if (typeof window === "undefined" || !authenticated || !eligible || preload)
    return;
  stashInviteTokenFromURL();
  if (!peekPendingInvite() || pathname === "/") return;
  return "/" as const;
}
