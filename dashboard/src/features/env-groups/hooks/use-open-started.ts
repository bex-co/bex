import { useCallback } from "react";
import { useRouter } from "@tanstack/react-router";
import type { StartedLocation } from "@/features/services/lib/deploy-choices";

/**
 * Called as a link or unlink is sent, it returns the opener for what the
 * change started: Render's `captureStartPath` and `isSamePath` around its
 * Environment page's link (w4/773), so the deploy opens only while the owner
 * is still on the page they chose it from.
 */
export type OpenStarted = () => (to: StartedLocation) => void;

/** The router's OpenStarted, for useEnvGroupMutations' `openStarted`. */
export function useOpenStarted(): OpenStarted {
  const router = useRouter();
  return useCallback(() => {
    const from = router.state.location.pathname;
    return (to) => {
      if (router.state.location.pathname !== from) return;
      void router.navigate(to);
    };
  }, [router]);
}
