import { useMemo } from "react";
import { useRouterState } from "@tanstack/react-router";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import type { DotenvEntry } from "@/features/services/lib/dotenv-import";

/** A secret file handed to New Environment Group. */
interface HandedSecretFile {
  name: string;
  content: string;
}

declare module "@tanstack/history" {
  interface HistoryState {
    /**
     * Names the contents handed to New Environment Group (`handedContents`).
     * Only the name goes into the navigation's state: the browser keeps that
     * with the history entry, where a value would outlive a sign-out.
     */
    envGroupHandoff?: string;
  }
}

/** What a navigation hands to New Environment Group. */
export interface HandedEnvGroupContents {
  envVars: DotenvEntry[];
  secretFiles: HandedSecretFile[];
}

/**
 * The contents handed over in this document, by the name each navigation's
 * state carries. In memory only: Back and Forward find them again, and a
 * reload, a sign-out or another account in the tab leaves a blank form.
 */
const handedContents = new Map<string, HandedEnvGroupContents>();

/** Forget every handed content (sign-out, or another account in the tab). */
export function forgetHandedEnvGroupContents(): void {
  handedContents.clear();
}

/**
 * Where Render's createEnvironmentGroup goes, from a service's Export menu
 * (the variables) or its Environment page (the variables and the secret
 * files): New Environment Group at `/new/env-group`, with the contents kept
 * for it under a name in the navigation's state. The page links no service.
 */
export function newEnvGroupWith({
  envVars,
  secretFiles = [],
}: {
  envVars: DotenvEntry[];
  secretFiles?: HandedSecretFile[];
}) {
  const envGroupHandoff = crypto.randomUUID();
  handedContents.set(envGroupHandoff, { envVars, secretFiles });
  return { to: "/new/env-group" as const, state: { envGroupHandoff } };
}

/**
 * The contents handed to New Environment Group, or null when there are none: a
 * pasted link, a reload, or contents since forgotten. The state lives in the
 * browser's history, which the server render cannot see, so until the page has
 * hydrated it is `undefined` (not yet known).
 */
export function useHandedEnvGroupContents():
  HandedEnvGroupContents | null | undefined {
  const hydrated = useIsHydrated();
  const handoff = useRouterState({
    select: (s) => s.location.state.envGroupHandoff,
  });
  const handed = useMemo(() => {
    const contents = handoff ? handedContents.get(handoff) : undefined;
    return contents && contents.envVars.length + contents.secretFiles.length > 0
      ? contents
      : null;
  }, [handoff]);
  return hydrated ? handed : undefined;
}
