import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateDatabaseDatadogDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

export interface UseUpdateDatabaseDatadogResult {
  /**
   * Sets the database's Datadog key and site, or stops the monitoring with an
   * empty key (Render's "Pass empty string to remove"). Resolves whether it
   * saved; the key is sent once and never read back.
   */
  update: (
    id: string,
    input: { apiKey?: string; site?: string },
  ) => Promise<boolean>;
  busy: boolean;
}

export function useUpdateDatabaseDatadog(): UseUpdateDatabaseDatadogResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(UpdateDatabaseDatadogDocument);
  const [busy, setBusy] = useState(false);

  const update = useCallback(
    async (id: string, input: { apiKey?: string; site?: string }) => {
      setBusy(true);
      try {
        await mutate({
          variables: {
            id,
            datadogAPIKey: input.apiKey,
            datadogSite: input.site,
          },
        });
        toast.success(
          t(
            input.apiKey === ""
              ? "databases.datadogRemoved"
              : "databases.datadogSaved",
          ),
        );
        return true;
      } catch (error) {
        toast.error(
          mutationErrorMessage(error, t("databases.datadogSaveError")),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [mutate, t],
  );

  return { update, busy };
}
