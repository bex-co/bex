import { useCallback } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import {
  KeyValuePersistenceModeDocument,
  SetKeyValuePersistenceModeDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { persistenceModeToUi } from "@/features/keyvalue/lib/labels";
import { settleKeyValueDetailReads } from "@/features/keyvalue/lib/settle-detail-reads";

export interface UseSetKeyValuePersistenceModeResult {
  mode: string;
  loading: boolean;
  saving: boolean;
  save: (mode: string) => Promise<boolean>;
}

/**
 * Reads + edits a Key Value store's persistence mode — sibling of
 * useSetKeyValueMaxmemoryPolicy (w4/066 / w6/m127).
 */
export function useSetKeyValuePersistenceMode(
  id: string,
  onSaved?: () => void,
): UseSetKeyValuePersistenceModeResult {
  const { t } = useTranslations();
  const client = useApolloClient();

  const modeQuery = useKeptAnswer(
    useQuery(KeyValuePersistenceModeDocument, {
      variables: { id },
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
    }),
  );
  const [setModeMut, { loading: saving }] = useMutation(
    SetKeyValuePersistenceModeDocument,
  );

  const mode = persistenceModeToUi(
    modeQuery.data?.keyValue?.persistenceMode ?? "",
  );

  const save = useCallback(
    async (next: string): Promise<boolean> => {
      try {
        const result = await setModeMut({
          variables: { id, persistenceMode: next },
        });
        await settleKeyValueDetailReads(client, id);
        const saved = result.data?.setKeyValuePersistenceMode;
        if (saved) {
          client.writeQuery({
            query: KeyValuePersistenceModeDocument,
            variables: { id },
            data: { keyValue: saved },
          });
        }
        toast.success(t("keyvalue.persistenceSuccess", { mode: next }));
        void modeQuery.refetch();
        // Saving restarts the store: let the page watch it happen (w4/m137).
        onSaved?.();
        return true;
      } catch (err) {
        toast.error(mutationErrorMessage(err, t("keyvalue.persistenceError")));
        return false;
      }
    },
    [onSaved, setModeMut, modeQuery, client, id, t],
  );

  return { mode, loading: modeQuery.loading, saving, save };
}
