import { useCallback, useLayoutEffect, useRef } from "react";

/**
 * A handler with one identity for the component's life that runs the latest
 * render's code, so passing it to a memoized child does not re-render the
 * child. Call it only from events, never while rendering.
 */
export function useStableHandler<A extends unknown[], R>(
  handler: (...args: A) => R,
): (...args: A) => R {
  const latest = useRef(handler);
  useLayoutEffect(() => {
    latest.current = handler;
  });
  return useCallback((...args: A) => latest.current(...args), []);
}
