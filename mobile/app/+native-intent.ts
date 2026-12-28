import { inviteRouteAddress } from "@/features/invites/invite-link-bootstrap";
import { lastAddress } from "@/features/navigation/last-address";

/**
 * Expo Router asks this for the route of every address the OS delivers.
 * `initial` is the app's start, or its screens built again.
 */
export function redirectSystemPath({
  path,
  initial,
}: {
  path: string;
  initial: boolean;
}): string {
  return inviteRouteAddress(lastAddress(path, initial));
}
