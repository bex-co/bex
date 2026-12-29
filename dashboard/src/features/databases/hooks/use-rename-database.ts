import { shownName } from "@/common/lib/utils/shown-name";
import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  DatabaseDocument,
  RenameDatabaseDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  isNameConflictError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";

export interface UseRenameDatabaseResult {
  rename: (id: string, name: string) => Promise<boolean>;
  busy: boolean;
  /**
   * A read replica's last refusal, which its Name shows under the field as
   * Render's does; null otherwise, and always for a primary, whose refusals
   * are toasts.
   */
  error: string | null;
  clearError: () => void;
}

/**
 * Renames a database, or a read replica by its own id (w6/m1160). A
 * replica's rename also re-reads its Postgres, whose Read Replicas field
 * lists it by name: the result updates only the replica's own cached view.
 */
export function useRenameDatabase({
  primaryId = null,
}: {
  /** The renamed read replica's Postgres; null for a primary. */
  primaryId?: string | null;
} = {}): UseRenameDatabaseResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(RenameDatabaseDocument);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const clearError = useCallback(() => setError(null), []);

  const rename = useCallback(
    async (id: string, name: string) => {
      setBusy(true);
      setError(null);
      try {
        await mutate({
          variables: { id, name },
          ...(primaryId
            ? {
                refetchQueries: [
                  { query: DatabaseDocument, variables: { id: primaryId } },
                ],
              }
            : {}),
        });
        toast.success(
          t("databases.nameSuccess", { name: shownName(name, id) }),
        );
        return true;
      } catch (err) {
        const message = isNameConflictError(err)
          ? t(
              primaryId
                ? "databases.replicaNameConflict"
                : "databases.nameConflict",
            )
          : primaryId && hasGraphQLErrorCode(err, "RESOURCE_NAME_INVALID")
            ? t("databases.nameInvalid")
            : mutationErrorMessage(err, t("databases.nameError"));
        if (primaryId) setError(message);
        else toast.error(message);
        return false;
      } finally {
        setBusy(false);
      }
    },
    [mutate, primaryId, t],
  );

  return { rename, busy, error, clearError };
}
