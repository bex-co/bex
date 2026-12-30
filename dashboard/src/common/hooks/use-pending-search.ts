import { useRouter } from "@tanstack/react-router";

/**
 * The search of the page a loading frame stands in for, so the frame can hold
 * the choices the URL names. Empty in a frame rendered without a router, as
 * its tests do.
 */
export function usePendingSearch(): Record<string, unknown> {
  return useRouter({ warn: false })?.state.location.search ?? {};
}
