import { inviteRouteAddress } from "@/features/invites/invite-link-bootstrap";

/** Expo Router asks this for the route of every address the OS delivers. */
export function redirectSystemPath({ path }: { path: string }): string {
  return inviteRouteAddress(path);
}
