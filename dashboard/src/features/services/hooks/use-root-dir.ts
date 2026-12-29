import { SetRootDirDocument } from "@/graphql/definitions";
import { useFieldMutation } from "@/features/services/hooks/use-field-mutation";

/**
 * Root-relative settings reviewed alongside Root Directory in Render's Verify
 * Settings dialog (w35/m1081). Omitted fields stay untouched on the server.
 */
export interface RootDirSettingsInput {
  buildCommand?: string;
  startCommand?: string;
  command?: string;
  dockerCommand?: string;
  publishPath?: string;
  dockerfilePath?: string;
  dockerContext?: string;
}

export interface UseRootDirResult {
  /**
   * Fires setRootDir (with optional root-relative companion fields); resolves
   * true on success (toasted either way).
   */
  setRootDir: (
    id: string,
    rootDir: string,
    fields?: RootDirSettingsInput,
  ) => Promise<boolean>;
  busy: boolean;
}

/**
 * Wires the Settings Build & Deploy section's Root Directory control to
 * bex-api's `setRootDir` (w1/m18, w35/m1081) — Render's Root Directory setting
 * and Verify Settings multi-field save. The mutation validates and writes
 * `spec.rootDir` together with the reviewed commands/paths in one patch and
 * opens at most one deploy, whose page then opens wherever the owner is by
 * then, as on Render (w7/120).
 */
export function useRootDir(): UseRootDirResult {
  const { run, busy } = useFieldMutation(
    SetRootDirDocument,
    (id: string, rootDir: string, fields?: RootDirSettingsInput) => ({
      id,
      rootDir,
      ...fields,
    }),
    {
      success: "services.buildDeploySuccess",
      error: "services.buildDeployError",
    },
    (data) => data.setRootDir,
    true,
  );

  return { setRootDir: run, busy };
}
