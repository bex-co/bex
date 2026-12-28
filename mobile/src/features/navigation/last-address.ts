import { getLinkingURL } from "expo-linking";

/** The last address the router was given. */
let given: string | null = null;

/**
 * The address to open for the one the router was told of. Android starts an app
 * that it has ended with the intent of the app's first start, and delivers the
 * link that brought the app back before React Native listens. The router then
 * starts without that link, and a sign-in approved in the browser would lead
 * nowhere. expo-linking has it. One that the router was given before is not
 * opened again: Android can also build the screen anew in a running app.
 */
export function lastAddress(address: string, initial: boolean): string {
  const last = initial ? getLinkingURL() : address;
  if (last === null || last === given) return address;
  given = last;
  return last;
}
