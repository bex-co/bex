import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { CreateProjectDocument } from "@/graphql/definitions";
import type { TakenName } from "@/common/hooks/use-taken-name";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  isNameConflictError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";

export interface UseCreateProjectResult {
  /** Fires createProject; resolves the new id on success, null on failure. */
  create: (name: string, environmentName: string) => Promise<string | null>;
  busy: boolean;
  /** The last create's name, when another project has it: its field says so
   *  (`useTakenName`), and no toast. */
  takenName: TakenName | null;
}

export interface UseCreateProjectOptions {
  /** Skip the standalone "Project created" toast when the caller chains a move toast (w2/m814). */
  silentSuccessToast?: boolean;
}

/**
 * Wires the "New Project" dialog to bex-api's `createProject` (w1/m31, bex
 * extension). Creates the first environment in the same transaction, as
 * Render does (w4/m264). Scoped to the switcher's selected workspace, mirroring
 * useCreateDatabase/useCreateKeyValue.
 */
export function useCreateProject(
  options?: UseCreateProjectOptions,
): UseCreateProjectResult {
  const silentSuccessToast = options?.silentSuccessToast ?? false;
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [mutate] = useMutation(CreateProjectDocument);
  const [busy, setBusy] = useState(false);
  const [takenName, setTakenName] = useState<TakenName | null>(null);

  const create = useCallback(
    async (name: string, environmentName: string) => {
      if (currentWorkspaceId == null) {
        toast.error(t("projects.createError", { name }));
        return null;
      }
      setBusy(true);
      setTakenName(null);
      try {
        const res = await mutate({
          variables: {
            name,
            ownerId: currentWorkspaceId,
            environments: [{ name: environmentName }],
          },
        });
        const id = res.data?.createProject?.id;
        if (!id) throw new Error("createProject returned no id");
        if (!silentSuccessToast) {
          toast.success(t("projects.createSuccess", { name }));
        }
        return id;
      } catch (err) {
        if (isNameConflictError(err)) {
          setTakenName({ name });
        } else {
          toast.error(
            mutationErrorMessage(err, t("projects.createError", { name })),
          );
        }
        return null;
      } finally {
        setBusy(false);
      }
    },
    [mutate, t, currentWorkspaceId, silentSuccessToast],
  );

  return { create, busy, takenName };
}
