import { getLinkingURL } from "expo-linking";
import { inviteRouteAddress } from "@/features/invites/invite-link-bootstrap";

/**
 * Expo Router asks this for the route of every address the OS delivers.
 * `initial` is the app's start, or its screens built again. Android can deliver
 * the link that brought the app back before the router listens. expo-linking has
 * that one, and bex-launcher makes it forget what was opened earlier.
 */
export function redirectSystemPath({
  path,
  initial,
}: {
  path: string;
  initial: boolean;
}): string {
  return inviteRouteAddress((initial && getLinkingURL()) || path);
}
