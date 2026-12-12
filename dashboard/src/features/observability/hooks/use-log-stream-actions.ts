import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  DeleteLogStreamSettingDocument,
  LogStreamSettingsDocument,
  UpdateLogStreamDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export interface LogStreamWrite {
  endpoint: string;
  /** A new token. Left out, bex-api keeps the stored one (unless the endpoint changed, which drops it). */
  token?: string;
}

export interface UseLogStreamActionsResult {
  /** Each resolves null once done (toasted), else the reason, which the dialog shows in itself. */
  saveDefault: (
    write: LogStreamWrite,
    preview: string,
  ) => Promise<string | null>;
  removeDefault: () => Promise<string | null>;
  saveOverride: (
    resourceId: string,
    write: { setting: "send" | "drop" } & Partial<LogStreamWrite>,
  ) => Promise<string | null>;
  resetOverride: (resourceId: string) => Promise<string | null>;
  busy: boolean;
}

/**
 * Writes the workspace's default stream and its per-service overrides through
 * bex-api's `updateLogStream` and `deleteLogStreamSetting` (w6/m1002), then
 * reads the settings again so the page shows what was stored. The token only
 * ever goes out as an argument here.
 */
export function useLogStreamActions(): UseLogStreamActionsResult {
  const { currentWorkspaceId } = useWorkspace();
  const { t } = useTranslations();
  const [update] = useMutation(UpdateLogStreamDocument, {
    refetchQueries: [LogStreamSettingsDocument],
    awaitRefetchQueries: true,
  });
  const [remove] = useMutation(DeleteLogStreamSettingDocument, {
    refetchQueries: [LogStreamSettingsDocument],
    awaitRefetchQueries: true,
  });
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

  const saveDefault = useCallback(
    (write: LogStreamWrite, preview: string) =>
      run(
        () =>
          update({
            variables: {
              ownerId: currentWorkspaceId,
              endpoint: write.endpoint.trim(),
              token: write.token?.trim() || undefined,
              preview,
            },
          }),
        t("observability.defaultSaved"),
        t("observability.defaultSaveError"),
      ),
    [run, update, currentWorkspaceId, t],
  );

  const removeDefault = useCallback(
    () =>
      run(
        () => remove({ variables: { ownerId: currentWorkspaceId } }),
        t("observability.defaultDeleted"),
        t("observability.defaultDeleteError"),
      ),
    [run, remove, currentWorkspaceId, t],
  );

  const saveOverride = useCallback(
    (
      resourceId: string,
      write: { setting: "send" | "drop" } & Partial<LogStreamWrite>,
    ) =>
      run(
        () =>
          update({
            variables: {
              ownerId: currentWorkspaceId,
              resourceId,
              setting: write.setting,
              endpoint:
                write.setting === "send" ? write.endpoint?.trim() : undefined,
              token:
                write.setting === "send"
                  ? write.token?.trim() || undefined
                  : undefined,
            },
          }),
        t("observability.overrideSaved"),
        t("observability.overrideSaveError"),
      ),
    [run, update, currentWorkspaceId, t],
  );

  const resetOverride = useCallback(
    (resourceId: string) =>
      run(
        () =>
          remove({ variables: { ownerId: currentWorkspaceId, resourceId } }),
        t("observability.overrideReset"),
        t("observability.overrideResetError"),
      ),
    [run, remove, currentWorkspaceId, t],
  );

  return { saveDefault, removeDefault, saveOverride, resetOverride, busy };
}
