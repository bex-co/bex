import { useCallback, useMemo } from "react";
import { useAccountId } from "@/common/hooks/use-account-id";
import { createWorkspaceLocalStore } from "@/features/onboarding/lib/workspace-local-store";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/** Render remembers this many. */
export const RECENT_SEARCHES_LIMIT = 10;

const NONE = "[]";
// The stored text itself, which keeps the hook's snapshot stable.
const store = createWorkspaceLocalStore<string>(
  "bex.recentSearches",
  NONE,
  (raw) => raw ?? NONE,
);

/** The first ten distinct names of a stored list; anything else holds none. */
function decode(raw: string): string[] {
  try {
    const stored: unknown = JSON.parse(raw);
    if (!Array.isArray(stored)) return [];
    const names = stored.filter(
      (name): name is string => typeof name === "string" && name !== "",
    );
    return [...new Set(names)].slice(0, RECENT_SEARCHES_LIMIT);
  } catch {
    return [];
  }
}

/**
 * The names of the search results opened last, newest first, as Render keeps
 * them: per workspace, in this browser, through a sign-out. bex also keeps
 * them per account, so whoever signs in here next is not shown them.
 */
export function useRecentSearches() {
  const account = useAccountId();
  const { currentWorkspaceId } = useWorkspace();
  const owner =
    account && currentWorkspaceId ? `${account}.${currentWorkspaceId}` : null;
  const raw = store.useValue(owner);
  const names = useMemo(() => decode(raw), [raw]);

  // Each change starts from what is stored now, which another tab may have
  // changed, and writes the exact new list: Render merges the old one back in,
  // so what was removed there returns.
  const change = useCallback(
    (next: (names: string[]) => string[]) =>
      store.write(
        owner,
        JSON.stringify(
          next(decode(store.read(owner))).slice(0, RECENT_SEARCHES_LIMIT),
        ),
      ),
    [owner],
  );
  const remember = useCallback(
    (name: string) =>
      change((names) => [name, ...names.filter((other) => other !== name)]),
    [change],
  );
  const forget = useCallback(
    (name: string) =>
      change((names) => names.filter((other) => other !== name)),
    [change],
  );
  const clear = useCallback(() => change(() => []), [change]);

  return { names, remember, forget, clear };
}
