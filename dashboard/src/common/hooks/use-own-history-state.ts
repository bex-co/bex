import { useRouterState } from "@tanstack/react-router";
import type { HistoryState } from "@tanstack/history";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";

/**
 * The history state of the page at `pathname`, for that page to read what the
 * navigation that opened it handed over. The router's `location` is the next
 * page's as soon as a link is followed, while this page stays on screen until
 * that one has loaded, so from then on the state comes from the location last
 * shown. `undefined` means not known, never that nothing was handed over: the
 * server render cannot see the browser's history, so it is that until the page
 * has hydrated.
 */
export function useOwnHistoryState(pathname: string): HistoryState | undefined {
  const hydrated = useIsHydrated();
  const state = useRouterState({
    select: ({ location, resolvedLocation }) =>
      [location, resolvedLocation].find((shown) => shown?.pathname === pathname)
        ?.state,
  });
  return hydrated ? state : undefined;
}
