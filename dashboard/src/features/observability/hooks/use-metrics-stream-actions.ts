import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  CreateOtelIntegrationDocument,
  DeleteOtelIntegrationDocument,
  OtelIntegrationDocument,
  UpdateOtelIntegrationDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface MetricsStreamWrite {
  provider: string;
  url: string;
  /** A new token. Left out on an edit, bex-api keeps the stored one (unless the provider or URL changed, which drops it). */
  token?: string;
}

export interface UseMetricsStreamActionsResult {
  /** Each resolves null once done (toasted), else the reason, which the dialog shows in itself. */
  add: (write: MetricsStreamWrite) => Promise<string | null>;
  edit: (write: MetricsStreamWrite) => Promise<string | null>;
  remove: () => Promise<string | null>;
  busy: boolean;
}

function writeVariables(ownerId: string | null, w: MetricsStreamWrite) {
  return {
    ownerId,
    provider: w.provider,
    url: w.url,
    token: w.token?.trim() || undefined,
  };
}

/**
 * Writes the workspace's metrics stream through bex-api's create, update and
 * deleteOtelIntegration (w6/m1003), then reads it again. The token only ever
 * goes out as an argument here.
 */
export function useMetricsStreamActions(): UseMetricsStreamActionsResult {
  const { currentWorkspaceId } = useWorkspace();
  const { t } = useTranslations();
  const refetch = {
    refetchQueries: [OtelIntegrationDocument],
    awaitRefetchQueries: true,
  };
  const [create] = useMutation(CreateOtelIntegrationDocument, refetch);
  const [update] = useMutation(UpdateOtelIntegrationDocument, refetch);
  const [destroy] = useMutation(DeleteOtelIntegrationDocument, refetch);
  const [busy, setBusy] = useState(false);

  const run = useCallback(
    async (
      work: () => Promise<unknown>,
      success: string,
      failure: string,
    ): Promise<string | null> => {
      setBusy(true);
      try {
        await work();
        toast.success(success);
        return null;
      } catch (err) {
        return mutationErrorMessage(err, failure);
      } finally {
        setBusy(false);
      }
    },
    [],
  );

  const add = useCallback(
    (w: MetricsStreamWrite) =>
      run(
        () => create({ variables: writeVariables(currentWorkspaceId, w) }),
        t("observability.metricsAdded"),
        t("observability.metricsSaveError"),
      ),
    [run, create, currentWorkspaceId, t],
  );
  const edit = useCallback(
    (w: MetricsStreamWrite) =>
      run(
        () => update({ variables: writeVariables(currentWorkspaceId, w) }),
        t("observability.metricsUpdated"),
        t("observability.metricsSaveError"),
      ),
    [run, update, currentWorkspaceId, t],
  );
  const remove = useCallback(
    () =>
      run(
        () => destroy({ variables: { ownerId: currentWorkspaceId } }),
        t("observability.metricsRemoved"),
        t("observability.metricsDeleteError"),
      ),
    [run, destroy, currentWorkspaceId, t],
  );

  return { add, edit, remove, busy };
}
