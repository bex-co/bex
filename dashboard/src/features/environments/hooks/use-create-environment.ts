import { useCallback, useState } from "react";
import { useApolloClient, useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { CreateEnvironmentDocument } from "@/graphql/definitions";
import type { TakenName } from "@/common/hooks/use-taken-name";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  isNameConflictError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import {
  publishEnvironments,
  refreshEnvironments,
} from "@/features/environments/lib/refresh-environments";

export interface UseCreateEnvironmentOptions {
  /** Skip the standalone "Environment created" toast when chaining a move toast (w2/m814). */
  silentSuccessToast?: boolean;
}

export interface UseCreateEnvironmentResult {
  /**
   * Fires createEnvironment exactly once. Resolves the new id when the server
   * created it — even if the follow-up list refresh failed, which is reported
   * separately and never retries the write — and null when it refused.
   */
  create: (name: string) => Promise<string | null>;
  /** True from submit until the new environment is listed (or its refresh failed). */
  busy: boolean;
  /** The last create's name, when another environment of the project has it:
   *  its field says so (`useTakenName`), and no toast. */
  takenName: TakenName | null;
}

/**
 * Wires the "New Environment" dialog to bex-api's `createEnvironment` (w1/m32,
 * bex extension). Scoped to a project — the workspace is inherited from the
 * project server-side, so the caller only supplies the name.
 */
export function useCreateEnvironment(
  projectId: string,
  options?: UseCreateEnvironmentOptions,
): UseCreateEnvironmentResult {
  const silentSuccessToast = options?.silentSuccessToast ?? false;
  const { t } = useTranslations();
  const client = useApolloClient();
  const [mutate] = useMutation(CreateEnvironmentDocument);
  const [busy, setBusy] = useState(false);
  const [takenName, setTakenName] = useState<TakenName | null>(null);

  const publish = useCallback(
    async (name: string) => {
      if (silentSuccessToast) {
        try {
          await refreshEnvironments(client, projectId);
        } catch {
          // Chained move reads fresh placement and handles its own refresh warning.
        }
        return;
      }
      await publishEnvironments(client, projectId, {
        succeeded: t("environments.createSuccess", { name }),
        refreshFailed: t("environments.createRefreshFailed", { name }),
        tryAgain: t("common.tryAgain"),
      });
    },
    [client, projectId, silentSuccessToast, t],
  );

  const create = useCallback(
    async (name: string) => {
      setBusy(true);
      setTakenName(null);
      try {
        let id: string | null | undefined;
        try {
          const res = await mutate({ variables: { name, projectId } });
          id = res.data?.createEnvironment?.id;
          if (!id) throw new Error("createEnvironment returned no id");
        } catch (err) {
          if (isNameConflictError(err)) {
            setTakenName({ name });
          } else {
            toast.error(
              mutationErrorMessage(
                err,
                t("environments.createError", { name }),
              ),
            );
          }
          return null;
        }
        await publish(name);
        return id;
      } finally {
        setBusy(false);
      }
    },
    [mutate, publish, t, projectId],
  );

  return { create, busy, takenName };
}
