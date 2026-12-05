import { trackOwnDelete } from "@/common/lib/own-delete";
import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { DeleteProjectDocument } from "@/graphql/definitions";
import { DELETED_RESOURCE_QUERIES } from "@/features/environments/lib/refresh-environments";
import { DEFAULT_SANDBOX_GROUP_CODE } from "@/features/environments/hooks/use-delete-environment";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";

export interface UseDeleteProjectResult {
  /** Fires deleteProject; resolves true on success (toasted either way). */
  remove: (id: string, name: string) => Promise<boolean>;
  /** The id currently being deleted, or null (disables that project's control). */
  deleting: string | null;
}

/**
 * Wires the project "•••" menu's Delete action to bex-api's `deleteProject` —
 * its services, databases and key value stores are deleted with it, as Render's
 * dashboard does; env groups become unassigned (w6/m290). A project whose
 * environments hold the workspace's default sandbox group is refused (w22/030).
 */
export function useDeleteProject(): UseDeleteProjectResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(DeleteProjectDocument, {
    refetchQueries: DELETED_RESOURCE_QUERIES,
  });
  const [deleting, setDeleting] = useState<string | null>(null);

  const remove = useCallback(
    async (id: string, name: string) => {
      setDeleting(id);
      try {
        await trackOwnDelete(() => mutate({ variables: { id } }));
        toast.success(t("projects.deleteSuccess", { name }));
        return true;
      } catch (err) {
        // Render's dashboard reads its server's refusal as this sentence.
        toast.error(
          hasGraphQLErrorCode(err, DEFAULT_SANDBOX_GROUP_CODE)
            ? t("projects.deleteDefaultSandboxGroupRefused")
            : mutationErrorMessage(err, t("projects.deleteError", { name })),
        );
        return false;
      } finally {
        setDeleting(null);
      }
    },
    [mutate, t],
  );

  return { remove, deleting };
}
