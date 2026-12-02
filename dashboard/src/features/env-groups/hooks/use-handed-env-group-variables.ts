import { useMemo } from "react";
import { useRouterState } from "@tanstack/react-router";
import type { HistoryState } from "@tanstack/history";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import type { DotenvEntry } from "@/features/services/lib/dotenv-import";

declare module "@tanstack/history" {
  interface HistoryState {
    /**
     * The variables a service's Export → Create environment group opens New
     * Environment Group with, handed over in the navigation's state as
     * Render's are, so no value is ever in the URL (w4/m739).
     */
    envGroupVariables?: DotenvEntry[];
  }
}

function isEntry(value: unknown): value is DotenvEntry {
  if (typeof value !== "object" || value === null) return false;
  const { key, value: text } = value as Record<string, unknown>;
  return typeof key === "string" && typeof text === "string";
}

/**
 * The variables a navigation handed over, or null when there are none: a
 * pasted link, or a history entry another build wrote.
 */
export function readHandedEnvGroupVariables(
  state: HistoryState | undefined,
): DotenvEntry[] | null {
  const handed = state?.envGroupVariables as unknown;
  if (!Array.isArray(handed)) return null;
  const kept = handed.filter(isEntry).map(({ key, value }) => ({ key, value }));
  return kept.length > 0 ? kept : null;
}

/**
 * The variables handed to New Environment Group. The state lives in the
 * browser's history, which the server render cannot see, so until the page has
 * hydrated it is `undefined` (not yet known); after, the variables or null.
 */
export function useHandedEnvGroupVariables(): DotenvEntry[] | null | undefined {
  const hydrated = useIsHydrated();
  const raw = useRouterState({
    select: (s) => s.location.state.envGroupVariables,
  });
  const handed = useMemo(
    () => readHandedEnvGroupVariables({ envGroupVariables: raw }),
    [raw],
  );
  return hydrated ? handed : undefined;
}
