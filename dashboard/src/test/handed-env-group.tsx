import { renderHook } from "@testing-library/react";
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterContextProvider,
} from "@tanstack/react-router";
import type { HistoryState } from "@tanstack/history";
import { useHandedEnvGroupContents } from "@/features/env-groups/hooks/use-handed-env-group-contents";

/** What New Environment Group reads when opened with a navigation's `state`. */
export function handedFor(state: HistoryState) {
  const history = createMemoryHistory();
  history.replace("/new/env-group", state);
  const router = createRouter({ routeTree: createRootRoute(), history });
  return renderHook(() => useHandedEnvGroupContents(), {
    wrapper: ({ children }) => (
      <RouterContextProvider router={router}>{children}</RouterContextProvider>
    ),
  }).result.current;
}
