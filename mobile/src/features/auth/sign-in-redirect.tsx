import { useCallback } from "react";
import { useFocusEffect, useRouter } from "expo-router";

/**
 * Sends a signed-out person to the sign-in screen. One that is open further back
 * comes to the front, so a link opened over it leaves no second one behind the
 * app, which Back would open. Without one, the screen takes this one's place.
 */
export function SignInRedirect() {
  const router = useRouter();
  useFocusEffect(
    useCallback(() => {
      router.dismissTo("/sign-in");
    }, [router]),
  );
  return null;
}
