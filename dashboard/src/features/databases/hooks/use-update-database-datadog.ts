import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateDatabaseDatadogDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

export interface UseUpdateDatabaseDatadogResult {
  /**
   * Render's Add Datadog API Key: sets the key and site, which restarts the
   * database. Resolves null once saved, else the refusal the dialog shows (it
   * toasts nothing, as Render's does not). The key is sent once and never
   * read back.
   */
  add: (id: string, apiKey: string, site: string) => Promise<string | null>;
  /**
   * Render's Remove Datadog API key: an empty key and site, as Render's
   * dashboard sends them. Toasts either way and resolves whether it removed.
   */
  remove: (id: string) => Promise<boolean>;
  busy: boolean;
}

export function useUpdateDatabaseDatadog(): UseUpdateDatabaseDatadogResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(UpdateDatabaseDatadogDocument);
  const [busy, setBusy] = useState(false);

  const send = useCallback(
    async (id: string, datadogAPIKey: string, datadogSite: string) => {
      setBusy(true);
      try {
        await mutate({ variables: { id, datadogAPIKey, datadogSite } });
      } finally {
        setBusy(false);
      }
    },
    [mutate],
  );

  const add = useCallback(
    async (id: string, apiKey: string, site: string) => {
      try {
        await send(id, apiKey, site);
        return null;
      } catch (error) {
        return mutationErrorMessage(error, t("databases.datadogAddError"));
      }
    },
    [send, t],
  );

  const remove = useCallback(
    async (id: string) => {
      try {
        await send(id, "", "");
        toast.success(t("databases.datadogRemoved"));
        return true;
      } catch (error) {
        toast.error(
          mutationErrorMessage(error, t("databases.datadogRemoveError")),
        );
        return false;
      }
    },
    [send, t],
  );

  return { add, remove, busy };
}
