import { useMemo } from "react";
import { useRouterState } from "@tanstack/react-router";
import type { HistoryState } from "@tanstack/history";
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
     * The variables a service's Create environment group opens New
     * Environment Group with, handed over in the navigation's state as
     * Render's are, so no value is ever in the URL (w4/m739).
     */
    envGroupVariables?: DotenvEntry[];
    /**
     * The secret files the Environment page's own Create environment group
     * hands over beside them; its Export menu item hands none (w6/211).
     */
    envGroupSecretFiles?: HandedSecretFile[];
  }
}

/** What a navigation hands to New Environment Group. */
export interface HandedEnvGroupContents {
  envVars: DotenvEntry[];
  secretFiles: HandedSecretFile[];
}

/**
 * Where Render's createEnvironmentGroup goes, from a service's Export menu
 * (the variables) or its Environment page (the variables and the secret
 * files): New Environment Group at `/new/env-group`, with the contents in the
 * navigation's state. The page links no service.
 */
export function newEnvGroupWith({
  envVars,
  secretFiles,
}: {
  envVars: DotenvEntry[];
  secretFiles?: HandedSecretFile[];
}) {
  return {
    to: "/new/env-group" as const,
    state: { envGroupVariables: envVars, envGroupSecretFiles: secretFiles },
  };
}

function isEntry(value: unknown): value is DotenvEntry {
  if (typeof value !== "object" || value === null) return false;
  const { key, value: text } = value as Record<string, unknown>;
  return typeof key === "string" && typeof text === "string";
}

function isFile(value: unknown): value is HandedSecretFile {
  if (typeof value !== "object" || value === null) return false;
  const { name, content } = value as Record<string, unknown>;
  return typeof name === "string" && typeof content === "string";
}

/**
 * The contents a navigation handed over, or null when there are none: a
 * pasted link, or a history entry another build wrote.
 */
function readHandedEnvGroupContents(
  state: HistoryState | undefined,
): HandedEnvGroupContents | null {
  const variables = state?.envGroupVariables as unknown;
  const files = state?.envGroupSecretFiles as unknown;
  const envVars = Array.isArray(variables)
    ? variables.filter(isEntry).map(({ key, value }) => ({ key, value }))
    : [];
  const secretFiles = Array.isArray(files)
    ? files.filter(isFile).map(({ name, content }) => ({ name, content }))
    : [];
  return envVars.length > 0 || secretFiles.length > 0
    ? { envVars, secretFiles }
    : null;
}

/**
 * The contents handed to New Environment Group. The state lives in the
 * browser's history, which the server render cannot see, so until the page has
 * hydrated it is `undefined` (not yet known); after, the contents or null.
 */
export function useHandedEnvGroupContents():
  HandedEnvGroupContents | null | undefined {
  const hydrated = useIsHydrated();
  const variables = useRouterState({
    select: (s) => s.location.state.envGroupVariables,
  });
  const files = useRouterState({
    select: (s) => s.location.state.envGroupSecretFiles,
  });
  const handed = useMemo(
    () =>
      readHandedEnvGroupContents({
        envGroupVariables: variables,
        envGroupSecretFiles: files,
      }),
    [variables, files],
  );
  return hydrated ? handed : undefined;
}
